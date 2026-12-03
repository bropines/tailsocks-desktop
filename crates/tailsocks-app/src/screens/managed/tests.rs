use std::sync::{Arc, Mutex};

use serde_json::{Value, json, to_value};
use tailsocks_backend::protocol::{ManagedChange, ManagedDevice, ManagedEvent, Prefs};
use tailsocks_backend::{Error, Link};

use super::super::nodes::testing::{Window, account};
use super::*;
use crate::i18n::I18n;

fn managed(on: bool, state: &str) -> Managed {
    Managed { on, state: state.into(), ..Managed::default() }
}

fn with(m: Managed) -> Account {
    Account { managed: Some(m), ..account(0) }
}

fn page_json() -> Value {
    json!({
        "managed": {"state": "off"},
        "devices": [
            {"node": "nA", "name": "phone", "login": "me@example.com", "class": "owner", "created": 1, "left": -1},
            {"node": "nB", "name": "phone", "class": "guest", "created": 1, "left": 7200},
        ],
        "events": [{"id": 1, "time": 1, "name": "phone", "op": "denied", "detail": "op_never: elevate.request"}],
        "rights": {"owner": ["status", "a.new_one"], "guest": ["identify"]},
    })
}

/// What an owner with full control can do.
const EVERYTHING: &[&str] = &[
    "status",
    "exit_nodes",
    "exit_node.set",
    "exit_node.clear",
    "settings",
    "settings.accept_dns",
    "settings.accept_routes",
    "settings.exit_node_lan_access.off",
    "settings.advertise_exit_node.off",
    "settings.advertise_routes.off",
    "settings.full_control.off",
    "settings.advertise_exit_node",
    "settings.advertise_routes",
    "action.reconnect_relays",
    "unpair",
    "confirm",
    "identify",
];

/// The same with what a "yes" would allow.
fn offers_json(more: bool) -> Value {
    let mut page = page_json();
    page["rights"] = json!({"owner": ["status"], "guest": ["status"]});
    page["offers"] = json!({
        "same": {"owner": ["status", "exit_node.set", "confirm", "a.new_one"], "guest": ["status"]},
        "guest_exit": {"owner": ["status", "confirm"], "guest": ["status", "exit_node.set"]},
        "full": {"owner": ["settings.advertise_routes", "confirm"], "guest": ["status"]},
        "more": more,
    });
    page
}

fn open_change() -> ManagedChange {
    ManagedChange {
        id: "g1".into(),
        key: "exit_node".into(),
        old: "auto:any".into(),
        new: "nB".into(),
        node: "nPhone".into(),
        name: "evil\nphone".into(),
        class: "guest".into(),
        left: 42,
        ..Default::default()
    }
}

fn code_json() -> Value {
    json!({"id": "W1", "code": "012345", "qr": "tsremote:1?c=012345&n=nSelf", "left": 600})
}

struct Test {
    window: Window,
    section: Section,
    /// What the layer answers about its page.
    page: Arc<Mutex<Value>>,
    /// The layer knows the code.
    valid: Arc<Mutex<bool>>,
}

impl Test {
    fn new(m: Managed) -> Test {
        let mut window = Window::new(vec![with(m)]);
        window.size = eframe::egui::vec2(536.0, 1800.0);
        let (page, valid) = (Arc::new(Mutex::new(page_json())), Arc::new(Mutex::new(true)));
        let (now, still) = (page.clone(), valid.clone());
        let fake = Arc::get_mut(&mut window.fake).unwrap();
        fake.answer = Some(Box::new(move |call| {
            Some(match call {
                Call::ManagedPage { code, .. } => {
                    let mut page = now.lock().unwrap().clone();
                    if code == "W1" && *still.lock().unwrap() {
                        page["window"] = json!({"left": 59, "attempts_left": 3, "last_wrong": "a\nguess"});
                    }
                    Ok(page)
                }
                Call::ManagedCode { .. } => Ok(code_json()),
                Call::ManagedEnd {} => {
                    Err(Error { reason_code: String::new(), code: "failed".into(), message: "the disk is full".into() })
                }
                _ => Ok(json!({})),
            })
        }));
        Test { window, section: Section::default(), page, valid }
    }

    fn draw(section: &mut Section) -> impl FnMut(&mut Ui, &mut Cx) + '_ {
        |ui, cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, cx, &account);
        }
    }

    fn settle(&mut self) {
        self.window.settle(&mut Test::draw(&mut self.section));
    }

    fn click(&mut self, id: &str) {
        let text = self.window.i18n.t(id);
        self.window.click(&text, &mut Test::draw(&mut self.section));
    }

    fn says(&self, id: &str) -> bool {
        let text = self.window.i18n.t(id);
        let start: String = text.chars().take(24).collect();
        self.window.texts().join(" ").contains(&start)
    }

    /// All calls that change something.
    fn changes(&self) -> Vec<Value> {
        let calls = self.window.fake.calls.lock().unwrap();
        let calls = calls.iter().filter(|call| !matches!(call, Call::ManagedPage { .. }));
        calls.map(|call| to_value(call).unwrap()).collect()
    }
}

#[test]
fn it_is_only_on_after_the_question_that_says_everything() {
    let mut t = Test::new(Managed { paired: 2, ..managed(false, "off") });
    t.settle();
    t.click("managed-on");
    assert!(t.changes().is_empty(), "it was only asked");
    assert!(t.window.shows("“Personal”") && t.window.shows("28115"), "{:?}", t.window.texts());
    for id in ["managed-on-who", "managed-on-port", "managed-on-tun"] {
        assert!(t.says(id), "{id}: {:?}", t.window.texts());
    }
    let texts = t.window.texts().join(" ");
    assert!(texts.contains("2 devices are still paired"), "{texts}");
    // The layer says what they may do, also what is new.
    assert!(texts.contains("a.new_one") && t.says("managed-can-identify") && !texts.contains("end its own"), "{texts}");
    t.click("app-cancel");
    assert!(t.changes().is_empty(), "no is no");

    t.click("managed-on");
    t.click("managed-on-yes");
    assert_eq!(t.changes(), [json!({"method": "managed.set", "params": {"id": "a1", "on": true}})]);
    assert!(t.says("managed-state-off") && !t.says("managed-state-open"), "a click is no state");
}

/// Each "yes" sends back exactly what its question has shown, which is not
/// what devices may do now. Nothing is sent without the question.
#[test]
fn a_yes_is_to_what_the_question_has_shown() {
    let same = offers_json(true)["offers"]["same"].clone();
    let guests = offers_json(true)["offers"]["guest_exit"].clone();
    let full = offers_json(true)["offers"]["full"].clone();
    for (on, button, yes, method, rights, new) in [
        (false, "managed-on", "managed-on-yes", "managed.set", &same, "a.new_one"),
        (true, "managed-pair-button", "managed-code-yes", "managed.code", &same, "a.new_one"),
        (true, "managed-more-button", "managed-agree-yes", "managed.access", &same, "a.new_one"),
        (true, "managed-guests", "managed-guests-yes", "managed.access", &guests, "through that device"),
        (true, "managed-full", "managed-full-yes", "managed.access", &full, "offer any subnets"),
    ] {
        let mut t = Test::new(Managed { paired: 2, ..managed(on, if on { "open" } else { "off" }) });
        *t.page.lock().unwrap() = offers_json(true);
        t.settle();
        t.click(button);
        assert!(t.changes().is_empty(), "{button}: it was only asked");
        let texts = t.window.texts().join(" ");
        assert!(texts.contains(new) && t.says("managed-changes-undone"), "{button}: {texts}");
        assert!(t.says("managed-rights-paired"), "{button}: {texts}");
        assert_eq!(t.says("managed-guests-opens"), yes == "managed-guests-yes", "{button}");
        assert_eq!(t.says("managed-full-opens"), yes == "managed-full-yes", "{button}");
        t.click("app-cancel");
        assert!(t.changes().is_empty(), "{button}: no is no");
        t.click(button);
        t.click(yes);
        let changes = t.changes();
        assert_eq!((changes.len(), &changes[0]["method"]), (1, &json!(method)));
        assert_eq!(&changes[0]["params"]["rights"], rights, "{button}");
        for (choice, of) in [("guest_exit", "managed-guests-yes"), ("full", "managed-full-yes")] {
            assert_eq!(changes[0]["params"][choice] == json!(true), yes == of, "{button}: {choice}");
        }
    }
    // A layer without offers gets no rights.
    let mut t = Test::new(managed(true, "open"));
    t.settle();
    assert!(!t.window.shows(&t.window.i18n.t("managed-more")) && t.says("managed-older"));
    t.click("managed-pair-button");
    t.click("managed-code-yes");
    assert_eq!(t.changes(), [json!({"method": "managed.code", "params": {"id": "a1"}})]);
    // Nothing new, or nobody who could do it.
    for (m, more) in [(managed(true, "open"), false), (managed(false, "off"), true)] {
        let mut t = Test::new(m);
        *t.page.lock().unwrap() = offers_json(more);
        t.settle();
        assert!(!t.window.shows(&t.window.i18n.t("managed-more")), "{more}");
    }
}

/// Less is at once, also while the page is not known.
#[test]
fn less_is_allowed_without_a_question() {
    for page in [offers_json(false), json!("not a page")] {
        for (button, choice) in [("managed-guests", "guest_exit"), ("managed-full", "full")] {
            let mut t = Test::new(Managed { guest_exit: true, full: true, ..managed(false, "off") });
            *t.page.lock().unwrap() = page.clone();
            t.settle();
            t.click(button);
            assert_eq!(t.changes(), [json!({"method": "managed.access", "params": {"id": "a1", choice: false}})]);
        }
    }
}

#[test]
fn an_open_change_is_shown_until_the_layer_says_that_it_has_ended() {
    for (button, method) in [("managed-change-keep", "managed.keep"), ("managed-change-undo", "managed.undo")] {
        let mut t = Test::new(Managed { change: Some(open_change()), ..managed(false, "off") });
        t.window.change(|a| {
            a.peers = vec![super::super::nodes::testing::node("nB", "berlin.example", "linux", 1, true)];
        });
        t.settle();
        let texts = t.window.texts().join(" ");
        for text in ["evil phone", "chosen automatically", "berlin", "in 42 s", "Guest"] {
            assert!(texts.contains(text), "{text}: {texts}");
        }
        t.click(button);
        assert_eq!(t.changes(), [json!({"method": method, "params": {"id": "a1", "change": "g1"}})]);
        assert!(t.window.shows("evil phone"), "a click does not end it");
    }
    // The page counts, but only for the same change.
    let mut t = Test::new(Managed { change: Some(open_change()), ..managed(true, "open") });
    let mut counted = serde_json::to_value(open_change()).unwrap();
    counted["left"] = json!(7);
    t.page.lock().unwrap()["managed"]["change"] = counted.clone();
    t.settle();
    assert!(t.window.shows("in 7 s"), "{:?}", t.window.texts());
    counted["id"] = json!("g0");
    t.page.lock().unwrap()["managed"]["change"] = counted;
    t.window.time += CODE_PAUSE + 0.5;
    t.settle();
    assert!(t.window.shows("in 42 s"), "{:?}", t.window.texts());

    let i18n = I18n::new(Some("en"));
    let says = |change: ManagedChange| words::change(&i18n, &account(0), &change).join(" ");
    assert!(says(ManagedChange { left: 0, ..open_change() }).contains("Being undone"));
    assert!(says(ManagedChange { left: 0, waits: true, ..open_change() }).contains("runs and is connected"));
    let failed = ManagedChange { left: 0, problem: "the reason".into(), ..open_change() };
    assert!(says(failed.clone()).contains("tried again"));
    assert!(says(ManagedChange { new: String::new(), ..open_change() }).contains("→ no exit node"));
    // Its reason is also there while it waits for the account.
    for waits in [false, true] {
        let m = Managed { change: Some(ManagedChange { waits, ..failed.clone() }), ..managed(false, "off") };
        let mut t = Test::new(m.clone());
        t.settle();
        assert!(t.window.shows("the reason") && t.says("managed-change-failed"), "{:?}", t.window.texts());
        assert_eq!(t.says("managed-change-waits"), waits);
        let (tone, [_, text, reason]) = words::warning(&i18n, &with(m)).unwrap();
        assert!(tone == Tone::Bad && text.contains("evil phone") && reason == "the reason", "{text}: {reason}");
    }

    let coded = ManagedChange { problem: "layer detail".into(), problem_code: "protected".into(), ..failed };
    let m = Managed { change: Some(coded), ..managed(false, "off") };
    let mut t = Test::new(m.clone());
    t.settle();
    let translated = i18n.t("managed-reason-protected");
    assert!(t.window.texts().join(" ").contains(&translated));
    let (_, [_, _, reason]) = words::warning(&i18n, &with(m)).unwrap();
    assert!(reason.contains(&translated) && reason.contains("layer detail"));

    let lost = Managed { change_lost: "it is damaged".into(), ..managed(false, "off") };
    assert_eq!(words::warning(&i18n, &with(lost.clone())).unwrap().0, Tone::Bad);
    let mut t = Test::new(lost);
    t.settle();
    assert!(t.window.shows("it is damaged"));
    t.click("managed-change-checked");
    assert_eq!(t.changes(), [json!({"method": "managed.keep", "params": {"id": "a1", "change": ""}})]);
}

/// F115: one click on "Allow" sends the call, which the confirmation of the
/// system wraps (`confirm`). Nothing else is asked, also not to end the rights.
#[test]
fn a_request_for_owner_rights_is_one_click_and_the_rights_end_with_one() {
    let with_ask = || {
        let mut page = page_json();
        page["elevate_asks"] = json!([{"node": "nB", "name": "evil\nphone", "seconds": 3600, "left": 200}]);
        page
    };
    for (button, call) in [
        (
            "managed-elevate-allow",
            json!({"method": "managed.elevate", "params": {"id": "a1", "node": "nB", "seconds": 3600}}),
        ),
        ("managed-elevate-refuse", json!({"method": "managed.elevate_no", "params": {"id": "a1", "node": "nB"}})),
    ] {
        let mut t = Test::new(Managed { elevate_asks: 1, ..managed(true, "open") });
        *t.page.lock().unwrap() = with_ask();
        t.settle();
        let texts = t.window.texts().join(" ");
        assert!(texts.contains("evil phone") && texts.contains("for 1 h"), "{texts}");
        assert!(t.changes().is_empty(), "it was only shown");
        t.click(button);
        assert_eq!(t.changes(), [call], "{button}");
    }
    // The rights in force: shown with the time left, and ended without a question.
    let mut page = page_json();
    page["devices"][1]["elevated_left"] = json!(1800);
    let mut t = Test::new(Managed { elevate_asks: 0, ..managed(true, "open") });
    *t.page.lock().unwrap() = page;
    t.settle();
    assert!(t.window.texts().join(" ").contains("30 min left"), "{:?}", t.window.texts());
    t.click("managed-elevated-end");
    assert_eq!(t.changes(), [json!({"method": "managed.elevate_end", "params": {"id": "a1", "node": "nB"}})]);
    // Without a request or rights, nothing of it is shown.
    let mut t = Test::new(managed(true, "open"));
    t.settle();
    assert!(!t.says("managed-elevate") && !t.says("managed-elevated"), "{:?}", t.window.texts());
}

#[test]
fn the_journal_names_owner_rights_in_words() {
    let i18n = I18n::new(Some("en"));
    let event = |op: &str, detail: &str| {
        words::event(&i18n, &ManagedEvent { op: op.into(), detail: detail.into(), ok: true, ..Default::default() })
    };
    assert_eq!(event("elevate_asked", "3600"), "asks for owner rights · asks for owner rights for 1 h");
    assert_eq!(event("elevated", "900"), "has owner rights · asks for owner rights for 15 min");
    assert!(event("elevate_asked", "0").contains("until its pairing ends"));
    assert_eq!(event("elevate_ended", "time"), "owner rights ended · its time is over");
    assert_eq!(event("elevate_ended", "pairing"), "owner rights ended · its pairing has ended");
    assert_eq!(
        event("elevate_refused", "cancelled"),
        "request for owner rights refused · the confirmation was cancelled"
    );
    assert_eq!(words::elevated_left(&i18n, 5400), "1 h left");
    // A request waiting for the user is something that must be seen.
    let m = Managed { elevate_asks: 1, ..managed(true, "open") };
    assert!(words::in_use(&Managed { elevate_asks: 1, ..managed(false, "off") }));
    assert_eq!(words::warning(&i18n, &with(m)).unwrap().0, Tone::Warn);
}

/// A device's name is never taken for a reason.
#[test]
fn the_journal_says_what_has_become_of_a_change() {
    let i18n = I18n::new(Some("en"));
    let event = |op: &str, detail: &str, ok| {
        words::event(&i18n, &ManagedEvent { op: op.into(), detail: detail.into(), ok, ..Default::default() })
    };
    assert_eq!(event("exit_node", "op_never: x", true), "has chosen · op_never: x");
    assert_eq!(event("exit_node", "", true), "has chosen · no exit node");
    assert_eq!(event("exit_node", "oslo", false), "has chosen · oslo · this may not have worked");
    assert_eq!(event("setting", "accept_dns=false", true), "has changed · the tailnet's DNS · off");
    assert_eq!(event("setting", "advertise_routes=", true), "has changed · offered subnets · none");
    assert_eq!(event("setting", "new=x", false), "has changed · new · x · this may not have worked");
    assert_eq!(event("action", "reconnect_relays", true), "has done this · reconnect to the relays");
    assert_eq!(event("kept", "exit_node", true), "its change was kept here · exit node");
    assert_eq!(event("confirmed", "exit_node=a: b=c", true), "has confirmed its change · exit node · a: b=c");
    assert_eq!(event("confirmed", "exit_node=", true), "has confirmed its change · exit node · no exit node");
    assert_eq!(event("kept", "accept_dns=false", true), "its change was kept here · the tailnet's DNS · off");
    assert_eq!(event("kept", "advertise_routes=", true), "its change was kept here · offered subnets · none");
    assert_eq!(event("reverted", "restarted: exit_node", true).matches(" · ").count(), 2);
    for (count, shown) in [(0, ""), (1, ""), (3, " · ×3")] {
        let again = ManagedEvent { op: "identify".into(), count, ..Default::default() };
        assert_eq!(words::event(&i18n, &again), format!("asks to be shown here{shown}"));
    }
    for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
        let names = [
            ("event", "exit_node setting action confirmed kept taken gone reverted not_reverted"),
            ("why", "not_confirmed restarted turned_off pairing_ended right_ended undone_here other_value"),
            ("why", "op_not_agreed op_guest_exit_off op_old_version op_needs_full kill_switch"),
            ("why", "setting_unknown setting_only_at_device action_unknown"),
            ("can", "status exit_nodes exit_node.set exit_node.clear settings unpair confirm identify"),
            ("can", "settings.accept_dns settings.accept_routes settings.exit_node_lan_access.off"),
            ("can", "settings.advertise_exit_node.off settings.advertise_routes.off settings.full_control.off"),
            ("can", "settings.advertise_exit_node settings.advertise_routes action.reconnect_relays"),
            ("key", "exit_node accept_dns accept_routes exit_node_lan_access full_control"),
            ("key", "advertise_exit_node advertise_routes"),
            ("action", "reconnect_relays"),
        ];
        for (kind, names) in names {
            for name in names.split(' ') {
                assert!(i18n.has(&format!("managed-{kind}-{}", name.replace(['.', '_'], "-"))), "{kind} {name}");
            }
        }
    }
}

#[test]
fn there_is_no_yes_while_the_rights_are_not_known() {
    let mut t = Test::new(managed(false, "off"));
    *t.page.lock().unwrap() = json!("not a page");
    t.settle();
    t.click("managed-on");
    assert!(t.says("managed-unknown-rights"));
    t.click("managed-on-yes");
    assert!(t.changes().is_empty());
}

#[test]
fn it_is_only_turned_on_for_a_connected_account() {
    let changes: [fn(&mut Account); 2] = [|a| a.process = Process::Stopped, |a| a.state = "NeedsLogin".into()];
    for change in changes {
        let mut t = Test::new(managed(false, "off"));
        t.window.change(change);
        t.settle();
        assert!(t.says("managed-needs-account"));
        t.click("managed-on");
        assert!(!t.says("managed-on-who") && t.changes().is_empty());
    }
}

/// Also without an answer about its page, while the account does not run,
/// after an "off" that was not recorded, and while it is being turned on.
#[test]
fn off_always_works_without_a_question() {
    let off = json!({"method": "managed.set", "params": {"id": "a1", "on": false}});
    for state in ["open", "starting", "waiting", "failed", "something new"] {
        let mut t = Test::new(managed(true, state));
        *t.page.lock().unwrap() = json!("not a page");
        t.window.change(|a| a.process = Process::Failed);
        t.settle();
        t.click("managed-on");
        assert_eq!(t.changes(), std::slice::from_ref(&off), "{state}");
    }
    let mut t = Test::new(Managed { problem: "it was not recorded".into(), ..managed(false, "off") });
    t.settle();
    assert!(t.window.shows("it was not recorded") && t.says("managed-state-off-unsaved"));
    t.click("managed-off-button");
    assert_eq!(t.changes(), std::slice::from_ref(&off));

    let mut t = Test::new(managed(false, "off"));
    t.settle();
    let form = t.section.forms.get_mut("a1").unwrap();
    form.on.job = Some(Default::default()); // its answer does not come
    t.settle();
    t.click("managed-off-button");
    assert_eq!(t.changes(), [off]);
}

#[test]
fn a_code_comes_only_after_a_question_and_goes_with_its_page() {
    let code = json!({"method": "managed.code", "params": {"id": "a1"}});
    let hide = json!({"method": "managed.hide", "params": {"id": "a1", "code": "W1"}});
    let open = || {
        let mut t = Test::new(managed(true, "open"));
        t.settle();
        t.click("managed-pair-button");
        assert!(t.changes().is_empty() && !t.window.shows("012"), "it was only asked");
        assert!(t.says("managed-code-who") && t.says("managed-code-class"), "{:?}", t.window.texts());
        t.click("managed-code-yes");
        assert_eq!(t.changes(), std::slice::from_ref(&code));
        assert!(t.window.shows("012 345") && t.window.shows("0:59"), "{:?}", t.window.texts());
        assert!(t.window.shows("a guess"), "one line: {:?}", t.window.texts());
        let calls = t.window.fake.calls.lock().unwrap();
        assert!(matches!(calls.last(), Some(Call::ManagedPage { code, .. }) if code == "W1"), "it is kept");
        drop(calls);
        t
    };
    // The button, another account, "off", and a page that was left.
    let mut t = open();
    t.click("managed-code-hide");
    assert_eq!(t.changes(), [code.clone(), hide.clone()]);
    assert!(!t.window.shows("012 345"));

    let mut t = open();
    let other = Account { id: "a2".into(), ..with(managed(false, "off")) };
    t.window.settle(&mut |ui, cx| t.section.ui(ui, cx, &other));
    assert_eq!(t.changes(), [code.clone(), hide.clone()]);
    t.settle();
    assert!(!t.window.shows("012 345"));

    let mut t = open();
    t.click("managed-on");
    let off = json!({"method": "managed.set", "params": {"id": "a1", "on": false}});
    assert_eq!(t.changes(), [code.clone(), hide.clone(), off]);

    let mut t = open();
    t.window.settle(&mut |_, _| {});
    t.settle();
    assert_eq!(t.changes(), [code.clone(), hide]);
    assert!(!t.window.shows("012 345"));

    // The layer has ended it.
    let mut t = open();
    *t.valid.lock().unwrap() = false;
    t.page.lock().unwrap()["ended"] = json!({"result": "locked", "name": "a\nguess"});
    t.window.time += CODE_PAUSE + 0.5;
    t.settle();
    assert!(!t.window.shows("012 345") && t.window.shows("the last from a guess"), "{:?}", t.window.texts());
}

#[test]
fn no_code_is_offered_that_nobody_can_use() {
    let mut t = Test::new(managed(true, "open"));
    t.page.lock().unwrap()["unreachable"] = json!("Serve uses the port");
    t.settle();
    assert!(t.window.shows("Serve uses the port"));
    t.click("managed-pair-button");
    assert!(!t.says("managed-code-who"));
    for state in ["starting", "failed", "waiting"] {
        let mut t = Test::new(managed(true, state));
        t.settle();
        t.click("managed-pair-button");
        assert!(!t.says("managed-code-who"), "{state}");
    }
}

#[test]
fn devices_can_be_removed_and_all_can_be_ended() {
    let mut t = Test::new(Managed { paired: 2, ..managed(false, "off") });
    t.settle();
    assert!(t.window.shows("phone (nB)"), "two with one name: {:?}", t.window.texts());
    assert!(t.window.shows("Owner · until") && t.window.shows("Guest · for 2 h"), "{:?}", t.window.texts());
    assert!(t.window.shows("phone · refused · this is never possible · elevate.request"));
    t.click("managed-remove");
    assert_eq!(t.changes(), [json!({"method": "managed.remove", "params": {"id": "a1", "node": "nA"}})]);

    t.click("managed-end-button");
    assert!(t.says("managed-end-all") && t.changes().len() == 1, "it was only asked");
    t.click("managed-end-yes");
    assert_eq!(t.changes()[1], json!({"method": "managed.end", "params": {}}));
    assert!(t.window.shows("the disk is full"), "{:?}", t.window.texts());
    assert!(t.section.holds("a1") && t.section.holds("another"), "its error stays");
}

#[test]
fn news_stays_until_it_was_seen() {
    let notice = |id, op: &str| ManagedEvent { id, time: 1, name: "tv".into(), op: op.into(), ..Default::default() };
    let notices = vec![notice(9, "identify"), notice(7, "paired")];
    let mut t = Test::new(Managed { notices, ..managed(false, "off") });
    t.settle();
    assert!(t.window.shows("tv · paired") && t.window.shows("tv · asks to be shown here"));
    t.click("managed-seen");
    // Exactly those that are on the page, not all up to the last one.
    let seen = json!({"id": "a1", "last": 9, "events": [9, 7]});
    assert_eq!(t.changes(), [json!({"method": "managed.seen", "params": seen})]);
    assert!(t.window.shows("tv · paired"), "until the layer says so");
}

#[test]
fn unknown_is_neither_on_nor_off() {
    for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
        let summary = |account: &Account, connected| words::summary(&i18n, account, connected);
        let unknown = (Tone::Unknown, i18n.t("managed-state-unknown"));
        assert_eq!(summary(&account(0), true), unknown, "an older layer");
        assert_eq!(summary(&with(managed(true, "open")), false), unknown, "without the layer");
        for (on, state) in [(true, "new"), (false, "new"), (true, "off"), (false, "open"), (false, "")] {
            assert_eq!(summary(&with(managed(on, state)), true), unknown, "{on} {state:?}");
            assert_eq!(words::warning(&i18n, &with(managed(on, state))).unwrap().0, Tone::Unknown);
        }
        let mut open = with(managed(true, "open"));
        assert_eq!(summary(&open, true), (Tone::Warn, i18n.t("managed-state-open")));
        open.prefs = Some(Prefs { shields_up: true, ..Prefs::default() });
        assert_eq!(summary(&open, true), (Tone::Info, i18n.t("managed-state-no-incoming")));
        assert!(words::class(&i18n, "admin") != words::class(&i18n, "owner"));
    }
    let older = Account { managed: None, ..account(0) };
    let mut window = Window::new(vec![older]);
    let mut section = Section::default();
    window.settle(&mut Test::draw(&mut section));
    assert!(window.shows(&window.i18n.t("managed-older")), "{:?}", window.texts());
    assert!(!window.shows(&window.i18n.t("managed-end")));
}

/// On the home page, whatever the switch of the experimental feature says.
#[test]
fn whatever_is_there_is_always_said() {
    let i18n = I18n::new(Some("en"));
    let says = |m: Managed| words::warning(&i18n, &with(m));
    assert_eq!(says(managed(false, "off")), None);
    let paired = says(Managed { paired: 1, ..managed(false, "off") }).unwrap();
    assert_eq!((paired.0, paired.1[0].as_str()), (Tone::Info, "Can be managed from 1 device"));
    assert_eq!(says(managed(true, "open")).unwrap().0, Tone::Info);
    assert_eq!(says(Managed { code: true, ..managed(true, "open") }).unwrap().0, Tone::Warn);
    let notice = ManagedEvent { name: format!("evil\n{}", "x".repeat(90)), op: "paired".into(), ..Default::default() };
    let (tone, [_, text, _]) = says(Managed { notices: vec![notice], ..managed(false, "off") }).unwrap();
    assert!(tone == Tone::Warn && text.contains("evil x") && text.contains("x… · paired"), "{text}");
    for (problem, unsaved) in [("the reason", ""), ("", "the reason")] {
        let m = Managed { problem: problem.into(), unsaved: unsaved.into(), ..managed(false, "off") };
        let (tone, [_, _, reason]) = says(m).unwrap();
        assert_eq!((tone, reason.as_str()), (Tone::Bad, "the reason"));
    }
}

#[test]
fn every_event_and_reason_has_words() {
    for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
        let event = |op: &str, detail: &str| {
            words::event(&i18n, &ManagedEvent { op: op.into(), detail: detail.into(), ..Default::default() })
        };
        let all = ["paired", "pair_failed", "pair_locked", "unpaired", "revoked", "revoked_all", "expired", "reset"];
        for op in all.into_iter().chain(["identify", "denied"]) {
            let id = format!("managed-event-{}", op.replace('_', "-"));
            assert!(i18n.has(&id) && event(op, "") == i18n.t(&id), "{op}");
        }
        let all = ["wrong_token", "user_changed", "class_lost", "op_never", "op_not_allowed"];
        for why in all.into_iter().chain(["unreadable", "not_writable", "missing", "another_node", "logged_out"]) {
            assert!(!event("denied", &format!("{why}: x")).contains(why), "{why}");
        }
        assert_eq!(event("new_op", "new_reason"), "new_op · new_reason");
    }
    let d = ManagedDevice { class: "owner".into(), left: 0, ..Default::default() };
    assert!(!words::device(&I18n::new(Some("en")), &d).contains("until"), "its time is over");
}

#[test]
fn fits_in_both_languages() {
    let long = ManagedEvent { time: 1, name: "a long name ".repeat(9), op: "pair_locked".into(), ..Default::default() };
    let change = ManagedChange { name: "a long name ".repeat(9), problem: "a reason ".repeat(20), ..open_change() };
    let unsaved = "a reason ".repeat(20);
    let m = Managed { notices: vec![long], unsaved, paired: 2, change: Some(change), ..managed(true, "open") };
    for (place, mut window) in Window::all(&[with(m)]) {
        let fake = Arc::get_mut(&mut window.fake).unwrap();
        fake.answer = Some(Box::new(|call| {
            let mut page = offers_json(true);
            for choice in ["same", "guest_exit", "full"] {
                page["offers"][choice] = json!({"owner": EVERYTHING, "guest": EVERYTHING}); // the longest
            }
            page["unreachable"] = json!("");
            page["window"] = json!({"left": 59, "attempts_left": 3, "last_wrong": "a long name ".repeat(9)});
            Some(Ok(if matches!(call, Call::ManagedCode { .. }) { code_json() } else { page }))
        }));
        let mut section = Section::default();
        for code in [false, true] {
            if code {
                section.forms.get_mut("a1").unwrap().asking = Some(Ask::Code);
                let yes = window.i18n.t("managed-code-yes");
                window.click(&yes, &mut Test::draw(&mut section));
            }
            let seen = window.walk(&place, &mut Test::draw(&mut section));
            let access = ["managed-change-keep", "managed-more", "managed-guests", "managed-full"];
            for id in ["managed-on", "managed-devices", "managed-journal", "managed-end"].into_iter().chain(access) {
                assert!(seen.contains(&window.i18n.t(id)), "{place}: {id}: {seen:?}");
            }
            assert_eq!(seen.iter().any(|text| text == "012 345"), code, "{place}");
        }
        for ask in [Ask::On, Ask::Code, Ask::Agree, Ask::Guests, Ask::Full, Ask::End] {
            section.forms.get_mut("a1").unwrap().asking = Some(ask);
            window.settle(&mut Test::draw(&mut section));
            let cancel = window.i18n.t("app-cancel");
            assert!(window.place(&cancel).y < window.size.y, "{place}: {ask:?}");
        }
        section.forms.get_mut("a1").unwrap().asking = None;
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.size.y = 1800.0; // its row is below the open change
        window.settle(&mut Test::draw(&mut section));
        assert!(window.shows(&window.i18n.t("managed-state-unknown")), "{place}");
    }
}

#[test]
fn port_setting_changes_only_when_known() {
    use tailsocks_backend::protocol::Settings;
    for value in [Some(false), None] {
        let mut a = with(managed(true, "open"));
        a.settings = Some(Settings { managed_port_open: value, ..Settings::default() });
        let mut window = Window::new(vec![a]);
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let a = cx.account().unwrap().clone();
            form.port_setting(ui, cx, &a);
        };
        window.click("Close port 28115 while management is on", &mut draw);
        let sent: Vec<_> = window.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect();
        if value.is_some() {
            assert_eq!(
                sent,
                [json!({"method": "account.settings", "params": {"id": "a1", "managed_port_open": true}})]
            );
        } else {
            assert!(sent.is_empty());
        }
    }
}
