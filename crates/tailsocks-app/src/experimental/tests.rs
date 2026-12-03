use std::sync::Arc;

use serde_json::{json, to_value};
use tailsocks_backend::protocol::{
    Agents, ByeDpi, DriveProxy, Lan, Managed, ManagedEvent, Settings, Sharing, Tailcat, TailcatTunnel,
};
use tailsocks_backend::{Error, Node, Snapshot, View};

use super::*;
use crate::i18n::I18n;
use crate::screens::nodes::testing::{Window, account, node};

/// What there is of every group.
#[derive(Clone, Copy, Debug, PartialEq)]
enum Is {
    Nothing,
    InUse,
    /// The layer is too old, or fails.
    Unknown,
}

const ALL_OFF: Switches = Switches([false; COUNT]);

fn serve_entry() -> Value {
    json!({
        "address": "https://pc.example.ts.net/", "listen": "https", "kind": "proxy", "port": 443,
        "target": "http://localhost:3000", "host": "pc.example.ts.net", "path": "/",
    })
}

fn answer(is: Is, call: &Call) -> Option<Result<Value, Error>> {
    let used = is == Is::InUse;
    let entries = if used { vec![serve_entry()] } else { vec![] };
    let profiles = if used { json!([{"id": "p1", "name": "One", "kind": "headscale"}]) } else { json!([]) };
    let value = match call {
        Call::Exposure { .. } => json!({"serve": {
            "host": "pc.example.ts.net", "https": true, "entries": entries, "funnel": {},
            "services": {"list": []},
        }}),
        Call::NodeOptions { .. } => json!({
            "profile": true, "exit_node": false, "routes": [], "app_connector": false, "tags": [], "posture": false,
            "ssh": used, "can_ssh": true, "can_posture": true, "known": true,
        }),
        Call::AdminProfiles {} => json!({ "profiles": profiles }),
        Call::DriveShares { .. } if used => json!({"on": false, "known": true, "shares": [
            {"name": "docs", "path": "/home/alice/docs", "state": "off", "access": {}},
        ]}),
        Call::DriveShares { .. } => json!({"on": false, "known": true, "shares": []}),
        Call::RemoteList { .. } if used => json!({"devices": [{"node": "nTV", "class": "owner"}]}),
        Call::RemoteList { .. } => json!({"devices": []}),
        // A stopped service is installed. Without one there is no socket.
        Call::TunStatus {} => json!({"service": "absent", "installed": used}),
        _ => return None,
    };
    let failed = || Error { reason_code: String::new(), code: "failed".into(), message: "it failed".into() };
    Some(if is == Is::Unknown { Err(failed()) } else { Ok(value) })
}

fn window(is: Is) -> Window {
    let byedpi = ByeDpi { state: "stopped".into(), ..ByeDpi::default() };
    let mut a = Account { byedpi: (is != Is::Unknown).then_some(byedpi), ..account(1) };
    a.options.byedpi = is == Is::InUse;
    let webdav = DriveProxy { on: is == Is::InUse, state: "off".into(), ..DriveProxy::default() };
    a.drive_proxy = (is != Is::Unknown).then_some(webdav);
    a.settings = (is != Is::Unknown).then(Settings::default);
    a.lan = (is == Is::InUse).then(Lan::default);
    a.lan_known = is != Is::Unknown;
    a.sharing = (is != Is::Unknown).then(Sharing::default);
    let managed = Managed { state: "off".into(), paired: u32::from(is == Is::InUse), ..Managed::default() };
    a.managed = (is != Is::Unknown).then_some(managed);
    a.peers.push(Node { app: "tailsocks".into(), ..node("nTV", "tv", "linux", 7, true) });
    let mut window = Window::new(vec![a]);
    window.size = eframe::egui::vec2(670.0, 2600.0);
    let tunnels = if is == Is::InUse { vec![TailcatTunnel::default()] } else { vec![] };
    let tailcat = (is != Is::Unknown).then(|| Tailcat { tunnels, ..Tailcat::default() });
    let fake = Arc::get_mut(&mut window.fake).expect("it is new");
    fake.answer = Some(Box::new(move |call| answer(is, call)));
    fake.capabilities.lock().unwrap().push(tailsocks_backend::protocol::TUN_PREVIEW.into());
    let agents = Agents { tokens: u32::from(is == Is::InUse), ..Agents::default() };
    let agents = (is != Is::Unknown).then_some(agents);
    with_snapshot(&window, |snapshot| (snapshot.tailcat, snapshot.agents) = (tailcat, agents));
    window
}

fn with_snapshot(window: &Window, change: impl FnOnce(&mut Snapshot)) {
    let mut view = window.fake.view.lock().unwrap();
    let mut snapshot = (*view.snapshot).clone();
    change(&mut snapshot);
    *view = View { link: view.link.clone(), snapshot: Arc::new(snapshot) };
}

/// What a function says in one frame. `None` publishes nothing.
fn look<T>(window: &mut Window, published: Option<(Switches, bool)>, mut f: impl FnMut(&Ui, &Cx) -> T) -> T {
    let mut found = None;
    window.frame(vec![], &mut |ui, cx| {
        match published {
            Some((switches, all)) => publish(ui.ctx(), switches, all),
            None => ui.data_mut(|data| data.remove::<Published>(published_id())),
        }
        found = Some(f(ui, cx));
    });
    found.expect("a frame was drawn")
}

fn is_shown(window: &mut Window, feature: Feature) -> bool {
    look(window, Some((ALL_OFF, false)), |ui, cx| shown(ui, cx, feature, false))
}

fn used(window: &mut Window, feature: Feature) -> There {
    look(window, Some((ALL_OFF, false)), |ui, cx| in_use(ui, cx, feature))
}

#[test]
fn the_table_is_complete() {
    for (n, group) in GROUPS.iter().enumerate() {
        assert_eq!(group.feature as usize, n, "{}: it is in another place", group.id);
        assert_eq!((SETTINGS[n].title, SETTINGS[n].info), (group.title, group.info));
        let same = |other: &&Group| other.id == group.id || other.title == group.title;
        assert_eq!(GROUPS.iter().filter(same).count(), 1, "{}", group.id);
        for place in group.places {
            let known = table::category_of(place).is_some() || table::all().any(|category| category.title == *place);
            assert!(known, "{}: nothing has the title {place}", group.id);
        }
        let exported = crate::backup::fields::APP.iter().any(|field| field.title == group.title);
        assert_eq!(exported, group.ready, "{}: its switch in the export", group.id);
        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            let texts = [group.title.to_owned(), group.info.to_owned(), format!("{}-line", group.title)];
            assert!(texts.iter().all(|text| i18n.has(text)), "{texts:?}");
        }
    }
    assert_eq!(serde_json::from_value::<Switches>(to_value(ALL_OFF).unwrap()).unwrap(), ALL_OFF);
}

#[test]
fn all_are_off_and_hidden_until_they_are_turned_on() {
    for group in GROUPS.iter() {
        let (feature, id) = (group.feature, group.id);
        let mut window = window(Is::Nothing);
        let published = look(&mut window, None, |ui, cx| shown(ui, cx, feature, false));
        assert!(!published && !Switches::default().is_on(feature), "{id}: without switches");
        assert!(!is_shown(&mut window, feature), "{id}");
        assert_eq!(used(&mut window, feature), There::No, "{id}");
        for other in GROUPS.iter() {
            let mut switches = ALL_OFF;
            switches.set(other.feature, true);
            let on = look(&mut window, Some((switches, false)), |ui, cx| shown(ui, cx, feature, false));
            assert_eq!(on, group.ready && other.feature == feature, "{id} with {}", other.id);
        }
        let in_demo = look(&mut window, Some((ALL_OFF, true)), |ui, cx| shown(ui, cx, feature, false));
        let open = look(&mut window, Some((ALL_OFF, false)), |ui, cx| shown(ui, cx, feature, true));
        assert_eq!((in_demo, open), (group.ready, group.ready), "{id}");
        let only_looks = |call: &Call| answer(Is::Nothing, call).is_some();
        assert!(window.fake.calls.lock().unwrap().iter().all(only_looks), "{id}: it only looks");
    }
}

/// Whatever is in use or not known stays. Only what can always be seen
/// elsewhere, and what leaves nothing behind, needs its switch.
#[test]
fn nothing_that_is_in_use_or_unknown_is_hidden() {
    for group in GROUPS.iter() {
        let stays = !matches!(group.known, Known::Never);
        for (is, there) in [(Is::InUse, There::Yes), (Is::Unknown, There::Unknown)] {
            let mut window = window(is);
            let at = format!("{}, {is:?}", group.id);
            assert_eq!(used(&mut window, group.feature), if stays { there } else { There::No }, "{at}");
            assert_eq!(is_shown(&mut window, group.feature), stays && !group.only_new, "{at}");
        }
        // The last state may not be true any more.
        let mut window = window(Is::Nothing);
        assert!(!is_shown(&mut window, group.feature), "{}", group.id);
        window.fake.view.lock().unwrap().link = Link::Connecting;
        assert_eq!(used(&mut window, group.feature) == There::Unknown, stays, "{}", group.id);
        assert_eq!(is_shown(&mut window, group.feature), stays && !group.only_new, "{}", group.id);
    }
    let never: Vec<_> = GROUPS.iter().filter(|group| matches!(group.known, Known::Never)).map(|g| g.id).collect();
    assert_eq!(never, ["lock_sign", "extra_args", "tv"]);
    let only_new: Vec<_> = GROUPS.iter().filter(|group| group.only_new).map(|group| group.id).collect();
    assert_eq!(only_new, ["share", "lock_sign"]);
}

#[test]
fn every_kind_of_use_counts() {
    let says = |feature: Feature, value: Value| {
        let mut window = window(Is::Nothing);
        let fake = Arc::get_mut(&mut window.fake).unwrap();
        fake.answer = Some(Box::new(move |_| Some(Ok(value.clone()))));
        used(&mut window, feature)
    };
    let nothing = answer(Is::Nothing, &Call::NodeOptions { id: "a1".into() }).unwrap().unwrap();
    for (name, value) in [
        ("exit_node", json!(true)),
        ("routes", json!(["10.0.0.0/8"])),
        ("learned", json!(1)),
        ("app_connector", json!(true)),
        ("relay", json!(0)),
        ("relay_addresses", json!(["192.0.2.1:1"])),
        ("tags", json!(["tag:a"])),
        ("posture", json!(true)),
        ("ssh", json!(true)),
    ] {
        let mut options = nothing.clone();
        options[name] = value;
        assert_eq!(says(Feature::Offer, options), There::Yes, "{name}");
    }
    let shared = |name: &str, value: Value| {
        let mut all = answer(Is::Nothing, &Call::Exposure { id: "a1".into() }).unwrap().unwrap();
        all["serve"][name] = value;
        says(Feature::Share, all)
    };
    assert_eq!(shared("paused", json!([{"id": "1", "entry": serve_entry()}])), There::Yes);
    assert_eq!(shared("fixed", json!("config")), There::Yes);
    assert_eq!(shared("paused_problem", json!("it cannot be read")), There::Unknown);
    assert_eq!(says(Feature::Share, json!({"serve_problem": "no answer"})), There::Unknown);
    assert_eq!(says(Feature::Remote, json!({"devices": [], "problem": "damaged"})), There::Unknown);
    assert_eq!(says(Feature::Admin, json!({"new": 1})), There::Unknown, "an answer that is not understood");

    let mut window = window(Is::Nothing);
    window.change(|a| a.remote_paired = 1);
    assert_eq!(used(&mut window, Feature::Remote), There::Yes);
    window.change(|a| a.process = Process::Stopped);
    assert_eq!(used(&mut window, Feature::Offer), There::Unknown, "nobody can be asked");
    for (state, there) in [
        ("running", There::Yes),
        ("waiting", There::Yes),
        ("failed", There::Yes),
        ("unknown", There::Unknown),
        ("something new", There::Unknown),
        ("stopped", There::No),
    ] {
        window.change(|a| a.byedpi.as_mut().unwrap().state = state.into());
        assert_eq!(used(&mut window, Feature::ByeDpi), there, "{state}");
    }
    let off = DriveProxy { state: "off".into(), ..DriveProxy::default() };
    for (proxy, there) in [
        (off.clone(), There::No),
        (DriveProxy { on: true, ..off.clone() }, There::Yes),
        (DriveProxy { addr: "127.0.0.1:20001".into(), ..off.clone() }, There::Yes),
        (DriveProxy { read_only: true, ..off.clone() }, There::Yes),
        (DriveProxy { allow_redirects: true, ..off.clone() }, There::Yes),
        (DriveProxy { allow_any_pages: true, ..off.clone() }, There::Yes),
        (DriveProxy { state: "starting".into(), ..off.clone() }, There::Yes),
        (DriveProxy { state: "open".into(), ..off.clone() }, There::Yes),
        (DriveProxy { state: "failed".into(), ..off.clone() }, There::Yes),
        (DriveProxy { state: "something new".into(), ..off }, There::Unknown),
    ] {
        window.change(|a| a.drive_proxy = Some(proxy.clone()));
        assert_eq!(used(&mut window, Feature::WebDav), there, "{proxy:?}");
    }
    let off = Managed { state: "off".into(), ..Managed::default() };
    let state = |state: &str| Managed { state: state.into(), ..Managed::default() };
    for (managed, there) in [
        (off.clone(), There::No),
        (Managed { on: true, ..off.clone() }, There::Yes),
        (Managed { paired: 1, ..off.clone() }, There::Yes),
        (Managed { code: true, ..off.clone() }, There::Yes),
        (Managed { problem: "it was not recorded".into(), ..off.clone() }, There::Yes),
        (Managed { unsaved: "no space".into(), ..off.clone() }, There::Yes),
        (Managed { notices: vec![ManagedEvent::default()], ..off }, There::Yes),
        (state("waiting"), There::Yes),
        (state("starting"), There::Yes),
        (state("open"), There::Yes),
        (state("failed"), There::Yes),
        (state("something new"), There::Unknown),
        (Managed { on: true, ..state("something new") }, There::Yes),
    ] {
        window.change(|a| a.managed = Some(managed.clone()));
        assert_eq!(used(&mut window, Feature::Managed), there, "{managed:?}");
    }
    let none = Sharing::default();
    for (sharing, there) in [
        (Some(none.clone()), There::No),
        (Some(Sharing { on: true, ..none.clone() }), There::Yes),
        (Some(Sharing { served: 1, ..none.clone() }), There::Yes),
        (Some(Sharing { problem: "share_root".into(), ..none.clone() }), There::Yes),
        (None, There::Unknown),
    ] {
        window.change(|a| (a.process, a.sharing) = (Process::Running, sharing.clone()));
        assert_eq!(used(&mut window, Feature::Folders), there, "{sharing:?}");
    }
    // Unknown, still running or not saved is never "nothing", also without a
    // tailscaled, and also if only the list says it.
    for (problem, listed) in
        [("share_consent", There::Unknown), ("share_running", There::Yes), ("share_unsaved", There::Yes)]
    {
        for process in [Process::Running, Process::Stopped] {
            window.change(|a| {
                (a.process, a.sharing) = (process, Some(Sharing { problem: problem.into(), ..none.clone() }))
            });
            assert_eq!(used(&mut window, Feature::Folders), There::Yes, "{problem}");
            assert!(is_shown(&mut window, Feature::Folders), "{problem}");
        }
        for known in [true, false] {
            let value = json!({"on": false, "known": known, "shares": [], "problem": problem, "reason": "x"});
            assert_eq!(says(Feature::Folders, value), listed, "{problem}, {known}");
        }
    }
    let silent = json!([{"name": "docs", "path": "/lost", "state": "silent"}]);
    assert_eq!(says(Feature::Folders, json!({"on": false, "known": true, "shares": silent})), There::Yes);
    window.change(|a| (a.process, a.sharing) = (Process::Stopped, Some(Sharing::default())));
    assert_eq!(used(&mut window, Feature::Folders), There::Unknown, "nobody can be asked");
    let listed = |known: bool| json!({"on": false, "known": known, "shares": []});
    assert_eq!(says(Feature::Folders, listed(false)), There::Unknown);
    let saved: [fn(&mut Account); 3] = [
        |a| a.options.byedpi_program = "/opt/ciadpi".into(),
        |a| a.options.byedpi_flags = "-s1".into(),
        |a| a.options.byedpi_no_ipv6 = true,
    ];
    for change in saved {
        window.change(|a| a.options = Default::default());
        assert_eq!(used(&mut window, Feature::ByeDpi), There::No);
        window.change(change);
        assert_eq!(used(&mut window, Feature::ByeDpi), There::Yes);
    }
}

/// What may be open to the local network is never hidden or called off: an
/// address that is not known, a problem, a view without addresses, and a layer
/// that knows the settings but not this.
#[test]
fn what_may_be_open_to_the_network_stays() {
    use tailsocks_backend::protocol::{LanAddress, LanState};
    let at = LanAddress { interface: "Wi-Fi".into(), address: "192.168.1.5".into() };
    let state = |state: &str| LanState { at: at.clone(), state: state.into(), ..LanState::default() };
    let problem = || "it may still be open".to_owned();
    for (what, lan, known, there) in [
        ("not known", Some(Lan { addresses: vec![state("unknown")], ..Lan::default() }), true, There::Yes),
        (
            "a new state",
            Some(Lan { addresses: vec![state("new")], problem: problem(), ..Lan::default() }),
            true,
            There::Yes,
        ),
        ("only a problem", Some(Lan { problem: problem(), ..Lan::default() }), true, There::Yes),
        ("no address", Some(Lan::default()), true, There::Yes),
        ("an older layer with it", Some(Lan::default()), false, There::Yes),
        ("an older layer", None, false, There::Unknown),
        ("CONTROL: off", None, true, There::No),
    ] {
        let mut window = window(Is::Nothing);
        window.change(|a| (a.lan, a.lan_known) = (lan.clone(), known));
        let off = there == There::No;
        assert_eq!(used(&mut window, Feature::Lan), there, "{what}");
        assert_eq!(is_shown(&mut window, Feature::Lan), !off, "{what}");
        let mut section = crate::screens::lan::Section::default();
        window.settle(&mut |ui, cx| {
            publish(ui.ctx(), ALL_OFF, false);
            section.ui(ui, cx, &cx.view.snapshot.accounts[0]);
        });
        let [title, unknown, off_text] = ["lan-title", "lan-unknown", "lan-off"].map(|id| window.i18n.t(id));
        assert_eq!([window.shows(&title), window.shows(&unknown)], [!off; 2], "{what}: {:?}", window.texts());
        assert!(!window.texts().contains(&off_text.as_str()), "{what}: {:?}", window.texts());
        let account = window.fake.view.lock().unwrap().snapshot.accounts[0].clone();
        let summary = crate::screens::lan::summary(&window.i18n, &account, true);
        assert_eq!(summary.1 == off_text, off, "{what}: {summary:?}");
    }
}

/// An old answer is not certain, and one of another tailscaled even less.
#[test]
fn an_answer_is_only_good_for_a_while() {
    let mut window = window(Is::Nothing);
    assert!(!is_shown(&mut window, Feature::Offer));
    let fake = Arc::get_mut(&mut window.fake).unwrap();
    fake.answer = Some(Box::new(|call| answer(Is::Unknown, call)));
    window.change(|a| a.pid = 77);
    assert!(is_shown(&mut window, Feature::Offer), "this one was never asked");

    let fake = Arc::get_mut(&mut window.fake).unwrap();
    fake.answer = Some(Box::new(|call| answer(Is::Nothing, call)));
    window.time += PAUSE + 1.0;
    assert!(!is_shown(&mut window, Feature::Offer));
    let fake = Arc::get_mut(&mut window.fake).unwrap();
    fake.answer = Some(Box::new(|call| answer(Is::Unknown, call)));
    window.time += 60.0;
    assert!(is_shown(&mut window, Feature::Offer), "the last answer is too old");
}

/// Only the chosen account counts for its pages, but the switch is about all.
#[test]
fn an_account_is_not_hidden_behind_another_one() {
    let mut window = window(Is::Nothing);
    let byedpi = ByeDpi { state: "running".into(), ..ByeDpi::default() };
    let other = Account { id: "a2".into(), byedpi: Some(byedpi), ..account(0) };
    with_snapshot(&window, |snapshot| snapshot.accounts.push(other));
    assert!(!is_shown(&mut window, Feature::ByeDpi));
    assert_eq!(used(&mut window, Feature::ByeDpi), There::Yes);
    window.account = Some("a2".into());
    assert!(is_shown(&mut window, Feature::ByeDpi));
}

/// What a page shows with all switches off, or with one that is on.
fn page(is: Is, on: Option<Feature>, mut draw: impl FnMut(&mut Ui, &mut Cx)) -> Window {
    let (mut window, mut switches) = (window(is), ALL_OFF);
    if let Some(feature) = on {
        switches.set(feature, true);
    }
    window.settle(&mut |ui, cx| {
        publish(ui.ctx(), switches, false);
        draw(ui, cx);
    });
    window
}

type Draw = Box<dyn FnMut(&mut Ui, &mut Cx)>;

/// Each way to a feature outside the settings asks [`shown`].
#[test]
fn the_ways_to_a_feature_are_hidden_with_it() {
    let check = |feature: Feature, text: &str, draw: &dyn Fn() -> Draw| {
        let has = |is, on| {
            let window = page(is, on, draw());
            let text = window.i18n.t(text);
            window.shows(&text)
        };
        assert!(!has(Is::Nothing, None), "{feature:?}: {text} is not hidden");
        assert!(has(Is::Nothing, Some(feature)), "{feature:?}: {text} is not shown");
        let stays = !group_of(feature).only_new;
        assert_eq!([Is::InUse, Is::Unknown].map(|is| has(is, None)), [stays; 2], "{feature:?}: {text}");
    };
    check(Feature::Tailcat, "tailcat-title", &|| {
        let mut screen = crate::screens::apps::Screen::default();
        Box::new(move |ui, cx| screen.ui(ui, cx))
    });
    check(Feature::Admin, "admin-title", &|| {
        let mut screen = crate::screens::accounts::Screen::default();
        Box::new(move |ui, cx| screen.ui(ui, cx))
    });
    for (page, on) in [(None, false), (Some(Feature::Admin), false), (Some(Feature::Tv), true)] {
        let mut screen = crate::screens::accounts::Screen::default();
        let window = self::page(Is::Nothing, page, |ui, cx| screen.ui(ui, cx));
        assert_eq!(window.shows(&window.i18n.t("tv-title")), on, "{page:?}");
    }
    check(Feature::Lan, "lan-title", &|| {
        let mut section = crate::screens::lan::Section::default();
        Box::new(move |ui, cx| section.ui(ui, cx, &cx.view.snapshot.accounts[0]))
    });
    check(Feature::Remote, "remote-row", &|| {
        let mut details = None;
        Box::new(move |ui, cx| {
            let view = cx.view;
            let account = &view.snapshot.accounts[0];
            let tv = account.peers.iter().find(|peer| peer.id == "nTV").unwrap();
            let new = || crate::screens::device::Details::new(account, tv, Default::default());
            details.get_or_insert_with(new).ui(ui, cx, None, account, None, None);
        })
    });
}

/// What is shared stays in "What is reachable", with the way to remove it.
#[test]
fn only_sharing_something_new_needs_its_switch() {
    for (on, adds) in [(None, false), (Some(Feature::Share), true)] {
        let mut screen = crate::screens::exposure::Screen::default();
        let mut window = page(Is::InUse, on, |ui, cx| screen.ui(ui, cx));
        let address = "https://pc.example.ts.net/";
        assert!(window.shows(address), "{:?}", window.texts());
        for text in ["serve-add", "svc-new"] {
            assert_eq!(window.shows(&window.i18n.t(text)), adds, "{text}: {:?}", window.texts());
        }
        assert!(window.shows(&window.i18n.t("listen-title")), "only looks: {:?}", window.texts());
        window.click(address, &mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("Stop"), "it can be removed: {:?}", window.texts());
        assert!(window.shows(&window.i18n.t("device-qr")), "its code: {:?}", window.texts());
    }
}

/// The form for something new stays open when its switch is turned off, and
/// so do the page of TailCat and the admin console.
#[test]
fn an_open_page_stays_when_its_switch_is_turned_off() {
    let mut on = ALL_OFF;
    GROUPS.iter().for_each(|group| on.set(group.feature, true));

    let (mut window, mut screen) = (window(Is::Nothing), crate::screens::exposure::Screen::default());
    let title = window.i18n.t("serve-add");
    window.click(&title, &mut |ui, cx| {
        publish(ui.ctx(), on, false);
        screen.ui(ui, cx);
    });
    assert_eq!(screen.open_part(), "share");
    let before: Vec<String> = window.texts().into_iter().map(str::to_owned).collect();
    window.settle(&mut |ui, cx| {
        publish(ui.ctx(), ALL_OFF, false);
        screen.ui(ui, cx);
    });
    assert!(screen.open_part() == "share" && window.texts() == before, "{:?}", window.texts());

    let mut apps = crate::screens::apps::Screen::default();
    apps.tailcat.open = true;
    let window = page(Is::Nothing, None, |ui, cx| apps.ui(ui, cx));
    assert!(apps.tailcat.open && !window.shows(&window.i18n.t("apps-system-title")), "{:?}", window.texts());

    let mut accounts = crate::screens::accounts::Screen::default();
    accounts.admin.open();
    page(Is::Nothing, None, |ui, cx| accounts.ui(ui, cx));
    assert!(accounts.admin.is_open());

    let mut remote = None;
    page(Is::Nothing, None, |ui, cx| {
        let account = &cx.view.snapshot.accounts[0];
        let screen = remote.get_or_insert_with(|| crate::screens::remote::Screen::device(account, "nTV"));
        assert!(screen.ui(ui, cx));
    });
}

/// TUN is in use while its service answers or is installed. What an older
/// layer does not say, or a strange answer, is not known.
#[test]
fn tun_is_in_use_while_a_service_is_installed() {
    let tun = |service: &str, installed| Tun { service: service.into(), installed, ..Tun::default() };
    for (tun, there) in [
        (tun("answers", None), There::Yes),
        (tun("answers", Some(false)), There::Yes),
        (tun("absent", Some(true)), There::Yes),
        (tun("unknown", Some(true)), There::Yes),
        (tun("absent", Some(false)), There::No),
        (tun("absent", None), There::Unknown),
        (tun("unknown", Some(false)), There::Unknown),
        (tun("unknown", None), There::Unknown),
        (tun("something new", None), There::Unknown),
    ] {
        assert_eq!(tun_there(&tun), there, "{tun:?}");
    }

    // A layer that may not talk to the service is never asked, and nothing
    // of TUN can be shown then.
    let mut window = window(Is::InUse);
    window.fake.capabilities.lock().unwrap().clear();
    assert_eq!(used(&mut window, Feature::Tun), There::No);
    assert!(!is_shown(&mut window, Feature::Tun));
    let asked = window.fake.calls.lock().unwrap().iter().any(|call| matches!(call, Call::TunStatus {}));
    assert!(!asked);
}
