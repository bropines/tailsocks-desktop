//! What the switches of the experimental features hide in the settings.

use std::sync::Mutex;

use eframe::egui::accesskit::Toggled;
use serde_json::json;
use tailsocks_backend::protocol::{ByeDpi, DriveProxy, Managed};
use tailsocks_backend::{Call, Error, Fake, Reply};

use super::*;

/// A window like that of a new user: everything experimental is off, and
/// nothing of it is in use, except SSH if `ssh` is true.
fn new_user(ssh: bool) -> (Window, Arc<Fake>) {
    let mut window = Window::new(Preset::Mac, "en", vec2(SMALLEST.x, HIGH), 1);
    let answer = move |call: &Call| match call {
        Call::NodeOptions { .. } => Some(Ok(json!({
            "profile": true, "exit_node": false, "routes": [], "app_connector": false, "tags": [], "posture": false,
            "ssh": ssh, "can_ssh": true, "can_posture": true, "known": true,
        }))),
        Call::AdminProfiles {} => Some(Ok(json!({"profiles": []}))),
        Call::RemoteList { .. } => Some(Ok(json!({"devices": []}))),
        Call::DriveShares { .. } => Some(Ok(json!({"on": false, "known": true, "shares": []}))),
        Call::Exposure { .. } => Some(Ok(json!({"serve": {"https": true, "entries": [], "funnel": {}}}))),
        Call::TunStatus {} => Some(Ok(json!({"service": "absent", "installed": false}))),
        _ => None,
    };
    let fake = Arc::new(Fake { answer: Some(Box::new(answer)), ..Fake::default() });
    fake.capabilities.lock().unwrap().push(tailsocks_backend::protocol::TUN_PREVIEW.into());
    window.backend = fake.clone();
    let mut a = window.view.snapshot.accounts[0].clone();
    (a.options, a.remote_paired) = (Default::default(), 0);
    a.byedpi = Some(ByeDpi { state: "stopped".into(), bundled: true, ..ByeDpi::default() });
    a.drive_proxy = Some(DriveProxy { state: "off".into(), ..DriveProxy::default() });
    a.sharing = Some(Default::default());
    (a.lan, a.lan_known) = (None, true);
    a.managed = Some(Managed { state: "off".into(), ..Managed::default() });
    a.settings.get_or_insert_default();
    set(&mut window, a);
    features::publish(&window.window.ctx, Default::default(), false);
    (window, fake)
}

fn set(window: &mut Window, account: Account) {
    let (seq, accounts) = (window.view.snapshot.seq + 1, vec![account]);
    let (tailcat, agents) = (Some(Default::default()), Some(Default::default()));
    window.view.snapshot = Arc::new(Snapshot { seq, accounts, tailcat, agents, ..Snapshot::default() });
}

/// The calls that change something.
fn changes(fake: &Fake) -> Vec<String> {
    let is_change = |call: &&Call| {
        matches!(
            call,
            Call::ByeDpi { .. } | Call::DriveProxy { .. } | Call::ExtraArgs { .. } | Call::SetNodeOptions { .. }
        )
    };
    let calls = fake.calls.lock().unwrap();
    calls.iter().filter(is_change).map(|call| serde_json::to_string(call).unwrap()).collect()
}

fn refused() -> Result<serde_json::Value, Error> {
    Err(Error { reason_code: String::new(), code: "failed".into(), message: "it was refused".into() })
}

/// What is hidden in the settings, with its switch.
fn hidden_places() -> Vec<(&'static str, &'static str)> {
    let offers = table::all().find(|category| category.title == "offers-title").unwrap();
    let offers = offers.settings.iter().filter(|setting| (setting.here)(Os::THIS));
    let mut all: Vec<_> = offers.map(|setting| (setting.title, "exp-offer")).collect();
    assert!(all.len() > 4);
    all.extend([("byedpi", "exp-byedpi"), ("byedpi-program", "exp-byedpi"), ("extra-title", "exp-extra")]);
    all.extend(["drive-guard-redirects", "drive-guard-pages"].map(|title| (title, "exp-webdav")));
    all.extend(["lan-title", "lan-auth-delay"].map(|title| (title, "exp-lan")));
    all.extend(["managed-on", "managed-end"].map(|title| (title, "exp-managed")));
    all
}

/// The switch is shown, and is still off.
fn assert_leads(window: &Window, switch: &str, at: &str) {
    assert_eq!(window.screen.open, Some("exp-title"), "{at}");
    assert_eq!(window.screen.mark.as_ref().map(|mark| mark.title), Some(switch), "{at}");
    let title = window.t(features::GROUPS.iter().find(|group| group.title == switch).unwrap().title);
    assert_eq!(window.window.named(&title).toggled(), Some(Toggled::False), "{at}");
    assert_eq!(window.screen.general.general.settings().experimental, Default::default(), "{at}");
}

#[test]
fn whatever_leads_to_something_hidden_leads_to_its_switch() {
    let mut places = hidden_places();
    places.extend([("offers-title", "exp-offer"), ("managed-title", "exp-managed"), ("settings-tun", "exp-tun")]);
    for (title, switch) in places {
        let (mut window, fake) = new_user(false);
        // Links, other pages and the search use these two.
        let open = |screen: &mut Screen| match table::category_of(title) {
            Some(_) => screen.show(title),
            None => screen.show_category(title),
        };
        open(&mut window.screen);
        window.settle();
        assert_leads(&window, switch, title);
        assert!(changes(&fake).is_empty(), "{title}: {:?}", changes(&fake));

        let mut on = features::Switches::default();
        features::GROUPS.iter().for_each(|group| on.set(group.feature, true));
        features::publish(&window.window.ctx, on, false);
        open(&mut window.screen);
        window.settle();
        let real = table::category_of(title).map_or(title, |category| category.title);
        assert_eq!(window.screen.open, Some(real), "{title}");
    }
}

/// Keeps the replies until [`Slow::answer`], as a real layer takes a while.
struct Slow {
    fake: Arc<Fake>,
    waiting: Mutex<Vec<(Call, Reply)>>,
}

impl Slow {
    fn answer(&self) {
        let waiting = std::mem::take(&mut *self.waiting.lock().unwrap());
        waiting.into_iter().for_each(|(call, reply)| self.fake.call(call, reply));
    }
}

impl Backend for Slow {
    fn view(&self) -> View {
        self.fake.view()
    }

    fn call(&self, call: Call, reply: Reply) {
        self.waiting.lock().unwrap().push((call, reply));
    }

    fn reconnect(&self) {}
}

/// A link may come before the layer is connected, and its answer later. What
/// is in use stays, and the user is not led away from anywhere else.
#[test]
fn a_link_leads_to_the_switch_as_soon_as_it_is_known() {
    for (ssh, leave) in [(false, false), (true, false), (false, true)] {
        let at = format!("ssh {ssh}, leave {leave}");
        let (mut window, fake) = new_user(ssh);
        let slow = Arc::new(Slow { fake, waiting: Mutex::default() });
        window.backend = slow.clone();
        window.view.link = Link::Connecting;
        window.screen.show("offers-ssh");
        window.settle();
        assert_eq!(window.screen.open, Some("offers-title"), "{at}: it is not known yet");
        window.view.link = Link::Connected;
        window.settle();
        assert!(!slow.waiting.lock().unwrap().is_empty(), "{at}: CONTROL: the layer was asked");
        assert_eq!(window.screen.open, Some("offers-title"), "{at}: there is no answer yet");
        if leave {
            window.click("Back");
        }
        slow.answer();
        window.settle();
        match (ssh, leave) {
            (false, false) => assert_leads(&window, "exp-offer", &at),
            (true, _) => assert_eq!(window.screen.open, Some("offers-title"), "{at}"),
            (_, true) => assert_eq!(window.screen.open, None, "{at}"),
        }
    }
}

/// The AI agents are always in the list and found by the search. With the
/// experiment off their page is one line and the switch, which turns it on
/// like the one of the experimental features. Nothing about tokens is asked.
#[test]
fn the_agents_are_always_listed_and_their_page_has_the_switch() {
    let (mut window, fake) = new_user(false);
    window.settle();
    let (title, line, switch) = (window.t("agents-title"), window.t("agents-experimental"), window.t("exp-agents"));
    assert!(window.has(&title), "listed: {:?}", window.texts());
    // The search finds both the category and its parts, and opens the page.
    for query in [title.clone(), window.t("agents-new")] {
        window.screen.query = query;
        window.settle();
        assert!(window.has(&title) && !window.has(&window.t("exp-off")), "{:?}", window.texts());
    }
    window.screen.query.clear();
    window.screen.show("agents-new");
    window.settle();
    assert_eq!(window.screen.open, Some("agents-title"), "no detour to the experimental page");
    assert!(window.has(&line), "{:?}", window.texts());
    assert!(!window.has(&window.t("agents-state")), "only the line and the switch: {:?}", window.texts());
    assert_eq!(window.window.named(&switch).toggled(), Some(Toggled::False));
    assert_eq!(features::take_wanted(&window.window.ctx), None);
    window.click(&switch);
    assert_eq!(features::take_wanted(&window.window.ctx), Some(Feature::Agents));
    let looks = |call: &Call| !matches!(call, Call::AgentsCreate { .. });
    assert!(fake.calls.lock().unwrap().iter().all(looks), "it asked for nothing but a look");
    // With the experiment on, the page is the real one.
    let mut on = features::Switches::default();
    on.set(Feature::Agents, true);
    features::publish(&window.window.ctx, on, false);
    window.settle();
    assert!(!window.has(&line) && window.has(&window.t("agents-state")), "{:?}", window.texts());
}

/// The list has what is in use, and nothing that is hidden.
#[test]
fn the_list_has_what_is_in_use() {
    for ssh in [false, true] {
        let (mut window, _) = new_user(ssh);
        window.settle();
        let title = window.t("offers-title");
        assert_eq!(window.has(&title), ssh, "{:?}", window.texts());
        window.screen.show("offers-ssh");
        window.settle();
        assert_eq!(window.screen.open, Some(if ssh { "offers-title" } else { "exp-title" }));
    }
}

/// The title is the same, the line says why, and nothing is turned on.
#[test]
fn the_search_finds_what_is_hidden_and_leads_to_its_switch() {
    for (title, switch) in hidden_places() {
        for enter in [false, true] {
            let (mut window, fake) = new_user(false);
            let (text, off, search) = (window.t(title), window.t("exp-off"), window.t("more-search"));
            if enter {
                window.click(&search);
            }
            window.screen.query = text.clone();
            window.settle();
            assert!(window.has(&text) && window.has(&off), "{title}: {:?}", window.texts());
            if enter {
                window.press(Key::Enter);
            } else {
                window.click(&text);
            }
            assert_leads(&window, switch, &format!("{title}, {enter}"));
            assert!(changes(&fake).is_empty(), "{title}: {:?}", changes(&fake));
        }
    }
    let (mut window, _) = new_user(false);
    features::show_all(&window.window.ctx);
    window.screen.query = window.t("byedpi");
    window.settle();
    assert!(!window.has(&window.t("exp-off")), "CONTROL: it is shown: {:?}", window.texts());
}

/// Only what was just opened leads to a switch.
#[test]
fn an_open_category_stays_when_its_switch_is_turned_off() {
    let (mut window, _) = new_user(false);
    features::show_all(&window.window.ctx);
    window.screen.show("offers-ssh");
    window.settle();
    features::publish(&window.window.ctx, Default::default(), false);
    window.settle();
    assert_eq!(window.screen.open, Some("offers-title"));
    assert!(window.has(&window.t("offers-ssh")), "{:?}", window.texts());
    window.click("Back");
    assert!(!window.has(&window.t("offers-title")), "{:?}", window.texts());
}

#[test]
fn byedpi_and_the_arguments_are_hidden_until_they_are_wanted() {
    for (category, title) in [("settings-bypass", "byedpi"), ("settings-diagnostics", "extra-title")] {
        let (mut window, _) = new_user(false);
        window.screen.show_category(category);
        window.settle();
        assert!(window.screen.open == Some(category) && !window.has(&window.t(title)), "{:?}", window.texts());
        features::show_all(&window.window.ctx);
        window.settle();
        assert!(window.has(&window.t(title)), "{:?}", window.texts());
    }
}

/// What was typed and its error stay, with the switch off.
#[test]
fn what_is_open_in_the_arguments_stays() {
    let (mut window, fake) = new_user(false);
    let mut account = window.view.snapshot.accounts[0].clone();
    account.process = tailsocks_backend::Process::Running;
    set(&mut window, account);
    features::show_all(&window.window.ctx);
    window.screen.show("extra-title");
    window.settle();
    let (title, apply) = (window.t("extra-title"), window.t("extra-apply"));
    window.click(&title);
    window.frame(vec![Event::Text("--example".into())]);
    features::publish(&window.window.ctx, Default::default(), false);
    window.settle();
    assert!(window.has("--example"), "{:?}", window.texts());
    fake.answers.lock().unwrap().push(refused());
    window.click(&apply);
    assert!(window.window.shows("it was refused") && window.has("--example"), "{:?}", window.texts());
    assert_eq!(changes(&fake).len(), 1);
}

/// Its row stays until the user leaves the page, also after it was turned off
/// there. Then nothing of it is in use any more.
#[test]
fn byedpi_stays_until_the_page_is_left() {
    let (mut window, fake) = new_user(false);
    let turned = |window: &mut Window, on: bool| {
        let mut account = window.view.snapshot.accounts[0].clone();
        account.options.byedpi = on;
        account.byedpi.as_mut().unwrap().state = if on { "running" } else { "stopped" }.into();
        set(window, account);
        window.settle();
    };
    turned(&mut window, true);
    let title = window.t("byedpi");
    let save = window.t("settings-save");
    window.screen.show("byedpi");
    window.settle();
    assert_eq!(window.screen.open, Some("settings-bypass"), "it is in use");
    window.click(&title);
    fake.answers.lock().unwrap().push(refused());
    window.click(&save);
    turned(&mut window, false);
    assert!(window.has(&title) && window.window.shows("it was refused"), "{:?}", window.texts());

    turned(&mut window, true);
    window.click(&save);
    assert_eq!(changes(&fake).len(), 2, "{:?}", changes(&fake));
    turned(&mut window, false);
    assert!(window.has(&title), "it was only turned off: {:?}", window.texts());
    window.click("Back");
    window.screen.show_category("settings-bypass");
    window.settle();
    assert!(!window.has(&title), "{:?}", window.texts());
}

/// Whatever the proxy was set up with, the state of both protections can be
/// seen. An error, and what was just turned on again, stay too.
#[test]
fn the_protections_of_webdav_are_hidden_only_if_it_was_never_set_up() {
    let (mut window, fake) = new_user(false);
    let titles = ["drive-guard-redirects", "drive-guard-pages"].map(|id| window.t(id));
    let turned = |window: &mut Window, proxy: Option<DriveProxy>| {
        let account = Account { drive_proxy: proxy, ..window.view.snapshot.accounts[0].clone() };
        set(window, account);
        window.settle();
    };
    let off = DriveProxy { state: "off".into(), ..DriveProxy::default() };
    let allowing = DriveProxy { allow_redirects: true, ..off.clone() };
    window.screen.show_category("settings-protection");
    window.settle();
    assert_eq!(window.screen.open, Some("settings-protection"));
    for (proxy, shown) in [
        (Some(off.clone()), false),
        (Some(DriveProxy { on: true, ..off.clone() }), true),
        (Some(DriveProxy { addr: "127.0.0.1:20001".into(), ..off.clone() }), true),
        (Some(DriveProxy { read_only: true, ..off.clone() }), true),
        (Some(DriveProxy { allow_any_pages: true, ..off.clone() }), true),
        (Some(allowing.clone()), true),
        (None, true),
    ] {
        turned(&mut window, proxy.clone());
        for title in &titles {
            assert_eq!(window.has(title), shown, "{title}, {proxy:?}: {:?}", window.texts());
        }
    }

    turned(&mut window, Some(allowing.clone()));
    fake.answers.lock().unwrap().push(refused());
    window.click(&titles[0]);
    turned(&mut window, Some(off.clone()));
    assert!(window.has(&titles[0]) && window.window.shows("it was refused"), "{:?}", window.texts());

    turned(&mut window, Some(allowing));
    window.click(&titles[0]);
    assert_eq!(changes(&fake).len(), 2, "{:?}", changes(&fake));
    turned(&mut window, Some(off));
    assert!(window.has(&titles[0]), "it was only just turned on: {:?}", window.texts());
    window.click("Back");
    window.screen.show_category("settings-protection");
    window.settle();
    assert!(!window.has(&titles[0]), "{:?}", window.texts());
}

/// They show what is stored, also in the demo, and change only that.
#[test]
fn the_switches_only_change_what_is_stored() {
    for demo in [false, true] {
        let (mut window, fake) = new_user(false);
        features::publish(&window.window.ctx, Default::default(), demo);
        window.screen.show_category("exp-title");
        window.settle();
        assert!(window.has(&window.t("exp-line")), "{:?}", window.texts());
        let mut wanted = features::Switches::default();
        for group in features::GROUPS.iter().filter(|group| group.ready) {
            let title = window.t(group.title);
            assert_eq!(window.window.named(&title).toggled(), Some(Toggled::False), "{title}, {demo}");
            window.click(&title);
            wanted.set(group.feature, true);
            assert_eq!(window.screen.general.general.settings().experimental, wanted, "{title}");
            assert_eq!(window.window.named(&title).toggled(), Some(Toggled::True), "{title}, {demo}");
        }
        assert!(changes(&fake).is_empty(), "{:?}", changes(&fake));
    }
}

#[test]
fn the_switches_say_what_is_in_use_or_unknown() {
    let says = |window: &Window| {
        ["exp-used", "exp-unknown"].map(|id| {
            let start = format!("{} · ", window.t(id));
            window.texts().iter().filter(|text| text.starts_with(&start)).count()
        })
    };
    for ssh in [false, true] {
        let (mut window, _) = new_user(ssh);
        window.screen.show_category("exp-title");
        window.settle();
        assert_eq!(says(&window), [usize::from(ssh), 0], "{:?}", window.texts());
        window.view.link = Link::Connecting;
        window.settle();
        // Offers, TailCat, the console, managing devices, ByeDPI, WebDAV,
        // the shared folders, the local network, managing this computer, the
        // AI agents and TUN.
        assert_eq!(says(&window), [0, 11], "{:?}", window.texts());
    }
}
