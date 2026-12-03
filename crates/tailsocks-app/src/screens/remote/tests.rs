use eframe::egui::{Event, vec2};
use serde_json::json;

use super::super::nodes::testing::{Window, account, node};
use super::*;

fn tv() -> Node {
    Node { app: "tailsocks".into(), ..node("nTV", "living-room-tv", "linux", 7, true) }
}

/// An account with a TV, and `paired` devices.
fn with_tv(paired: u32) -> Account {
    Account { peers: vec![tv()], remote_paired: paired, ..account(0) }
}

/// It is high enough for all of a page.
fn window(a: &Account) -> Window {
    let mut window = Window::new(vec![a.clone()]);
    window.size = vec2(670.0, 2400.0);
    window
}

/// The next answers, in this order.
fn answer(window: &Window, all: &[Value]) {
    window.fake.answers.lock().unwrap().extend(all.iter().cloned().map(Ok));
}

/// The calls since the last time.
fn calls(window: &Window) -> Vec<Value> {
    let calls = std::mem::take(&mut *window.fake.calls.lock().unwrap());
    calls.iter().map(|call| serde_json::to_value(call).unwrap()).collect()
}

fn list(devices: Value) -> Value {
    json!({ "devices": devices })
}

fn owner() -> Value {
    json!({ "node": "nTV", "name": "its own name", "class": "owner" })
}

#[test]
fn only_a_click_asks_a_device_and_the_code_is_sent_once() {
    let a = with_tv(0);
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    answer(&window, &[list(json!([])), json!({"name": "x", "kind": "tv", "pairing": true})]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.settle(&mut draw);
    assert_eq!(calls(&window), [json!({"method": "remote.list", "params": {"id": "a1"}})], "only the layer");
    assert!(!window.shows("000000"), "no code is asked for before the device has answered");
    window.click("Check", &mut draw);
    assert_eq!(calls(&window), [json!({"method": "remote.probe", "params": {"id": "a1", "node": "nTV"}})]);
    assert!(window.shows("The device shows a code now"));

    window.click("Pair", &mut draw);
    assert!(calls(&window).is_empty(), "there is no code yet");
    window.click("000000", &mut draw);
    window.frame(vec![Event::Text("12a34-56789".into())], &mut draw);
    let refused = json!({"refused": {"code": "wrong"}, "attempts_left": 4});
    answer(&window, &[refused, list(json!([]))]);
    window.click("Pair", &mut draw);
    let params = json!({"id": "a1", "node": "nTV", "code": "123456"});
    let sent = calls(&window);
    assert_eq!(sent[0], json!({"method": "remote.pair", "params": params}));
    assert!(sent[1..].iter().all(|call| call["method"] == "remote.list"), "{sent:?}");
    assert!(window.shows("Not paired") && window.shows("The code is wrong"), "{:?}", window.texts());
    window.click("Pair", &mut draw);
    assert!(calls(&window).is_empty(), "the code is not kept");
}

/// A code from a picture saves the typing, and nothing else.
#[test]
fn a_code_from_a_picture_is_only_sent_after_check_and_pair() {
    let code = || scan::pairing::Code { node: "nTV".into(), code: "004200".into() };
    let a = with_tv(0);
    let (mut screen, mut window) = (Screen::with_code("a1", code()), window(&a));
    answer(&window, &[list(json!([])), json!({"pairing": true})]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.settle(&mut draw);
    assert_eq!(calls(&window), [json!({"method": "remote.list", "params": {"id": "a1"}})], "only the layer");
    assert!(!window.shows("004200"), "the device has not answered yet");
    window.click("Check", &mut draw);
    assert_eq!(calls(&window), [json!({"method": "remote.probe", "params": {"id": "a1", "node": "nTV"}})]);
    assert!(window.shows("004200"), "{:?}", window.texts());
    answer(&window, &[json!({"refused": {"code": "used"}}), list(json!([]))]);
    window.click("Pair", &mut draw);
    let params = json!({"id": "a1", "node": "nTV", "code": "004200"});
    assert_eq!(calls(&window)[0], json!({"method": "remote.pair", "params": params}));
    assert!(!window.shows("004200"), "it is not kept");

    // Nothing is asked of a device that is paired already.
    let a = with_tv(1);
    let (mut screen, mut window) = (Screen::with_code("a1", code()), self::window(&a));
    answer(&window, &[list(json!([owner()]))]);
    window.settle(&mut |ui, cx| assert!(screen.ui(ui, cx)));
    assert_eq!(calls(&window), [json!({"method": "remote.list", "params": {"id": "a1"}})]);

    // The page is only for the account that was chosen.
    let mut screen = Screen::with_code("a2", code());
    window.settle(&mut |ui, cx| assert!(!screen.ui(ui, cx)));
    assert!(calls(&window).is_empty());
}

#[test]
fn a_new_pairing_is_shown_as_the_layer_has_it() {
    let a = with_tv(0);
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    answer(&window, &[list(json!([])), json!({})]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.click("Check", &mut draw);
    window.click("000000", &mut draw);
    window.frame(vec![Event::Text("123456".into())], &mut draw);
    answer(&window, &[json!({ "device": owner() }), list(json!([owner()]))]);
    window.click("Pair", &mut draw);
    assert!(window.shows("Owner") && window.shows("End pairing") && !window.shows("Check"), "{:?}", window.texts());
}

#[test]
fn ending_a_pairing_asks_first_and_says_if_the_device_was_not_told() {
    let a = with_tv(1);
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    answer(&window, &[list(json!([owner()]))]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.settle(&mut draw);
    calls(&window);
    window.click("End pairing", &mut draw);
    assert!(window.shows("End the pairing with “living-room-tv”?"), "{:?}", window.texts());
    assert!(calls(&window).is_empty());
    window.click("Cancel", &mut draw);
    assert!(calls(&window).is_empty() && !window.shows("Cancel"));

    window.click("End pairing", &mut draw);
    let lost = json!({"unconfirmed": {"code": "unreachable", "message": "no answer in time", "unknown": true}});
    answer(&window, &[lost, list(json!([]))]);
    // The button of the row is behind the dialog, so this is the other one.
    let last = window.texts().iter().filter(|text| **text == "End pairing").count();
    assert_eq!(last, 2);
    window.click_named("End pairing", &mut draw);
    let sent = calls(&window);
    assert_eq!(sent[0], json!({"method": "remote.forget", "params": {"id": "a1", "node": "nTV"}}));
    assert!(window.shows("Not confirmed by the device") && window.shows("It is not known"), "{:?}", window.texts());
    assert!(window.shows("Check"), "it can be paired again");
}

#[test]
fn nothing_is_asked_without_a_connection_but_a_pairing_can_be_ended() {
    for (paired, devices) in [(0, json!([])), (1, json!([owner()]))] {
        let a = Account { state: "Stopped".into(), ..with_tv(paired) };
        let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
        answer(&window, &[list(devices)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
        window.settle(&mut draw);
        calls(&window);
        window.click(if paired == 0 { "Check" } else { "End pairing" }, &mut draw);
        assert!(calls(&window).is_empty());
        // Both say why the device cannot be asked.
        assert!(window.shows("is not connected"), "{:?}", window.texts());
        assert_eq!(window.shows("Cancel"), paired == 1);
    }
}

#[test]
fn the_list_has_names_and_says_what_is_gone() {
    let a = with_tv(3);
    let (mut screen, mut window) = (Screen::list(&a), window(&a));
    let gone = |node: &str| json!({"node": node, "name": "old-phone", "class": "guest"});
    let mut answered = list(json!([owner(), gone("nA"), gone("nB")]));
    answered["problem"] = json!("a file is damaged");
    answer(&window, &[answered]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.settle(&mut draw);
    for text in ["living-room-tv", "Owner", "old-phone", "old-phone (nB)", "Not in this tailnet", "a file is damaged"] {
        assert!(window.shows(text), "{text}: {:?}", window.texts());
    }
    assert!(!window.shows("its own name"), "a device does not choose its name here");
    window.click("living-room-tv", &mut draw);
    assert!(window.shows("End pairing"));
    assert_eq!(calls(&window).len(), 1, "no device was asked");
    assert!(!screen.back() && screen.back(), "first to the list");
    assert!(Screen::device(&a, "nTV").back(), "or to the device's page");
}

#[test]
fn the_row_is_only_for_tailsocks() {
    assert!(offered(false, &tv()) && !offered(true, &tv()));
    assert!(!offered(false, &node("n1", "pc", "linux", 1, true)));
    assert!(!offered(false, &Node { id: String::new(), ..tv() }));
}

/// What can be done and changed. The TV can undo only some of it.
fn choices(guarded: bool) -> Value {
    json!({
        "current": {"id": "nGone", "name": "old-exit"}, "guarded": guarded,
        "exit_nodes": [{"id": "n1", "name": "berlin", "online": true, "suggested": true}],
        "settings": [
            {"key": "accept_dns", "kind": "bool", "value": "false", "guarded": guarded},
            {"key": "auto_start", "kind": "bool", "value": "true", "lock": "off_at_device"},
            {"key": "keep_awake", "kind": "bool", "value": "false", "one_way": true},
            {"key": "tun_mode", "kind": "bool", "lock": "unknown"},
            {"key": "advertise_routes", "kind": "cidrs", "value": "10.0.0.0/8", "clear_only": true, "one_way": true},
            {"key": "a_new_one", "kind": "bool", "value": "true"},
        ],
    })
}

fn can_change() -> Value {
    let ops = json!([{"op": "exit_node.set"}, {"op": "settings.set"}, {"op": "action"}, {"op": "identify"}]);
    json!({ "status": { "state": "Running", "class": "owner", "left": -1, "ops": ops, "caps": ["relays"] } })
}

/// The page with the settings open.
fn with_choices(guarded: bool) -> (Screen, Window) {
    let a = with_tv(1);
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    answer(&window, &[list(json!([owner()])), can_change(), choices(guarded)]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.click("Read", &mut draw);
    window.click("Open", &mut draw);
    let methods: Vec<Value> = calls(&window).iter().map(|call| call["method"].clone()).collect();
    assert_eq!(methods, ["remote.list", "remote.status", "remote.choices"]);
    (screen, window)
}

#[test]
fn a_change_asks_first_and_is_sent_once_as_it_was_asked() {
    for (guarded, undo) in [(true, "will undo this after 60 seconds"), (false, "cannot undo this by itself")] {
        let (mut screen, mut window) = with_choices(guarded);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
        window.click("Use the tailnet's DNS", &mut draw);
        for text in ["Change “living-room-tv”?", "Use the tailnet's DNS: Off → On", "look up names", undo] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        assert!(calls(&window).is_empty());
        window.click("Cancel", &mut draw);
        assert!(calls(&window).is_empty() && !window.shows("Change “living-room-tv”?"));

        window.click("Use the tailnet's DNS", &mut draw);
        answer(&window, &[json!({"refused": {"code": "unreachable", "unknown": true}})]);
        window.click("Change it", &mut draw);
        let mut params =
            json!({"id": "a1", "node": "nTV", "what": "setting", "key": "accept_dns", "value": "true", "was": "false"});
        if guarded {
            params["guarded"] = json!(true);
        }
        assert_eq!(calls(&window), [json!({"method": "remote.change", "params": params})]);
        // It may have been done: nothing old is shown, and only the user asks again.
        assert!(window.shows("It is not known") && window.shows("Not read yet"), "{:?}", window.texts());
        assert!(!window.shows("Use the tailnet's DNS"));
        (0..50).for_each(|_| window.frame(vec![], &mut draw));
        assert!(calls(&window).is_empty(), "nothing is repeated");
    }
}

#[test]
fn what_is_locked_or_not_known_cannot_be_changed() {
    let (mut screen, mut window) = with_choices(true);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    for text in ["old-exit", "Can only be turned off at the device", "The device could not read it"] {
        assert!(window.shows(text), "{text}: {:?}", window.texts());
    }
    for title in ["Start with Android", "TUN mode"] {
        window.click(title, &mut draw);
        assert!(!window.shows("Change “"), "{title}");
    }
    window.click("Keep the connection awake", &mut draw);
    assert!(window.shows("cannot be changed back from here"), "{:?}", window.texts());
    window.click("Cancel", &mut draw);
    window.click("Clear", &mut draw);
    assert!(window.shows("Offers networks: 10.0.0.0/8 → None"), "{:?}", window.texts());
    window.click("Cancel", &mut draw);
    window.click("Restart", &mut draw);
    assert!(window.shows("can't be reached for a while") && window.shows("cannot undo"), "{:?}", window.texts());
    assert!(calls(&window).is_empty());
}

#[test]
fn only_a_click_keeps_a_change_and_after_its_time_nothing_does() {
    let guard = json!({"id": "g1", "key": "accept_dns", "left": 60, "after": 5});
    for kept in [true, false] {
        let (mut screen, mut window) = with_choices(true);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
        window.click("Use the tailnet's DNS", &mut draw);
        answer(&window, &[json!({ "guard": guard })]);
        window.click("Change it", &mut draw);
        calls(&window);
        assert!(window.shows("will undo it in about") && window.shows("Possible in about"), "{:?}", window.texts());
        window.click("Keep", &mut draw);
        assert!(calls(&window).is_empty(), "it is too early");

        window.time += 10.0;
        window.settle(&mut draw);
        assert!(window.shows("First checks") && calls(&window).is_empty(), "never by itself");
        // Until it is kept or undone, nothing else can be changed.
        answer(&window, &[can_change()]);
        window.fake.answers.lock().unwrap()[0].as_mut().unwrap()["status"]["guard"] = guard_after(0);
        window.click("Read", &mut draw);
        calls(&window);
        assert!(window.shows("First keep the last change"), "{:?}", window.texts());
        window.click("Restart", &mut draw);
        assert!(!window.shows("Cancel"));
        if kept {
            answer(&window, &[json!({"refused": {"code": "unreachable"}}), json!({})]);
            window.click("Keep", &mut draw);
            let confirm = json!({"method": "remote.confirm", "params": {"id": "a1", "node": "nTV", "guard": "g1"}});
            assert_eq!(calls(&window), std::slice::from_ref(&confirm));
            assert!(window.shows("could not be reached") && window.shows("will undo it"), "{:?}", window.texts());
            window.click("Keep", &mut draw);
            assert_eq!(calls(&window), [confirm]);
            assert!(window.shows("The device keeps the change") && !window.shows("will undo it"));
        } else {
            window.time += 60.0;
            window.settle(&mut draw);
            assert!(window.shows("The time to keep the change is over") && !window.texts().contains(&"Keep"));
        }
        (0..50).for_each(|_| window.frame(vec![], &mut draw));
        assert!(calls(&window).is_empty(), "nothing is asked by itself");
    }
}

fn guard_after(after: i64) -> Value {
    json!({"id": "g1", "key": "accept_dns", "left": 50, "after": after})
}

#[test]
fn says_if_the_device_will_not_undo_it_after_all() {
    for (answered, text) in [
        (json!({"unguarded": true}), "did not promise to undo it"),
        (json!({}), "accepted the change"),
        (json!({"refused": {"code": "stale"}}), "Nothing was sent"),
        (json!({"refused": {"code": "pending", "unknown": true}, "guard": guard_after(5)}), "will undo it in about"),
    ] {
        let (mut screen, mut window) = with_choices(true);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
        window.click("Use the tailnet's DNS", &mut draw);
        answer(&window, &[answered]);
        window.click("Change it", &mut draw);
        assert!(window.shows(text) && window.shows("Not read yet"), "{text}: {:?}", window.texts());
    }
}

#[test]
fn every_reason_has_words() {
    let block = |go: &'static str, from: &str| go.split_once(from).unwrap().1.split_once("\n)").unwrap().0;
    let first = block(include_str!("../../../../../go/internal/protocol/remote.go"), "// RemoteRefusal.Code.");
    let changes = include_str!("../../../../../go/internal/protocol/remotechange.go");
    let more = block(changes, "// RemoteRefusal.Code, only for changes.");
    let code = |line: &'static str| line.trim().strip_prefix("Remote")?.split('"').nth(1);
    let mut codes: Vec<&str> = first.lines().chain(more.lines()).filter_map(code).collect();
    codes.push("layer"); // our own
    for known in ["moved", "not_supported", "stale", "no_guard", "bad_value", "local_only"] {
        assert!(codes.contains(&known), "{known}: {codes:?}");
    }
    assert!(codes.len() > 30, "{codes:?}");
    let locks: Vec<&str> = changes.lines().filter(|line| line.contains("RemoteLock")).filter_map(code).collect();
    assert_eq!(locks.len(), 7, "{locks:?}");
    for (language, lock) in ["en", "ru"].into_iter().flat_map(|language| locks.iter().map(move |lock| (language, lock)))
    {
        assert!(I18n::new(Some(language)).has(&format!("remote-lock-{lock}")), "{language}: {lock}");
    }
    for language in ["en", "ru"] {
        let i18n = I18n::new(Some(language));
        for code in &codes {
            assert!(i18n.has(&format!("remote-why-{code}")), "{language}: {code}");
        }
        let new = RemoteRefusal { code: "new".into(), message: "its words".into(), unknown: true, after: 0 };
        let text = why(&i18n, &new);
        assert!(text.contains("new") && text.ends_with("its words"), "{text}");
        assert!(text.starts_with(&i18n.t("remote-result-unknown")), "{text}");
    }
}

fn status() -> Value {
    json!({
        "state": "Running", "class": "owner", "left": -1, "level": "basic", "files": "closed", "mode": "proxy",
        "model": "Example TV", "health": ["first warning", "second warning"],
        "ops": [{"op": "diag.log", "denied": "files_closed"}, {"op": "diag.report"}],
    })
}

#[test]
fn a_device_is_read_only_after_a_click_and_a_failure_clears_what_it_said() {
    let a = with_tv(1);
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    answer(&window, &[list(json!([owner()])), json!({ "status": status() })]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.settle(&mut draw);
    assert_eq!(calls(&window).len(), 1, "only the layer is asked for the list");
    let read = json!({"method": "remote.status", "params": {"id": "a1", "node": "nTV"}});
    window.click("Read", &mut draw);
    assert_eq!(calls(&window), std::slice::from_ref(&read));
    for text in ["Example TV", "first warning", "second warning", "Network access to files is off there"] {
        assert!(window.shows(text), "{text}: {:?}", window.texts());
    }
    (0..20).for_each(|_| window.frame(vec![], &mut draw));
    assert!(calls(&window).is_empty(), "nothing is asked by itself");

    // There are two buttons, and the one of the log is blocked.
    answer(&window, &[json!({"lines": ["a line of the report"], "hidden": 3})]);
    window.click_named("Show: Log", &mut draw);
    assert!(calls(&window).is_empty());
    window.click_named("Show: Report", &mut draw);
    assert_eq!(calls(&window), [json!({"method": "remote.text", "params": {"id": "a1", "node": "nTV"}})]);
    assert!(window.shows("a line of the report") && window.shows("hid something: 3"), "{:?}", window.texts());
    window.click("Close", &mut draw);
    assert!(!window.shows("a line of the report"));

    answer(&window, &[json!({"refused": {"code": "unreachable", "message": "no answer in time"}})]);
    window.click("Read", &mut draw);
    assert_eq!(calls(&window), [read]);
    assert!(window.shows("could not be reached") && !window.shows("Example TV"), "{:?}", window.texts());
}

#[test]
fn says_why_the_device_has_ended_the_pairing() {
    let a = with_tv(1);
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    let ended = json!({"refused": {"code": "unauthorized"}});
    answer(&window, &[list(json!([owner()])), ended, list(json!([]))]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.click("Read", &mut draw);
    for text in ["The pairing has ended", "no pairing with this computer", "Check"] {
        assert!(window.shows(text), "{text}: {:?}", window.texts());
    }
    assert!(!window.shows("End pairing"));
}

#[test]
fn reconnect_relays_asks_first_and_is_only_shown_when_supported() {
    let a = with_tv(1);
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    let ops = json!([{"op": "action"}]);
    answer(
        &window,
        &[
            list(json!([owner()])),
            json!({ "status": { "state": "Running", "class": "owner", "left": -1, "ops": ops } }),
        ],
    );
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.click("Read", &mut draw);
    assert!(!window.shows("Reconnect relays"), "without relays cap");

    answer(&window, &[can_change()]);
    window.click("Read", &mut draw);
    calls(&window);
    assert!(window.shows("Reconnect relays"), "{:?}", window.texts());
    window.click("Reconnect", &mut draw);
    assert!(window.shows("Reconnect relays on “living-room-tv”?") && calls(&window).is_empty());
    window.click("Cancel", &mut draw);
    assert!(calls(&window).is_empty() && !window.shows("Reconnect relays on"));

    window.click("Reconnect", &mut draw);
    answer(&window, &[json!({})]);
    window.click_named("Reconnect", &mut draw);
    assert_eq!(
        calls(&window),
        [json!({"method": "remote.change", "params": {"id": "a1", "node": "nTV", "what": "reconnect_relays"}})]
    );
    assert!(window.shows("accepted the change"), "{:?}", window.texts());
}

#[test]
fn permissions_ask_first_send_once_and_show_outcome() {
    let a = with_tv(1);
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    let st = json!({ "status": {
        "state": "Running", "class": "owner", "left": -1,
        "ops": [{"op": "permission.request"}],
        "permissions": [
            {"id": "storage", "state": "missing", "ask": true},
            {"id": "notifications", "state": "granted"},
            {"id": "battery", "state": "na"},
            {"id": "vpn", "state": "missing"},
        ],
        "asked": {"id": "storage", "result": "notified", "age": 12},
    } });
    answer(&window, &[list(json!([owner()])), st]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.click("Read", &mut draw);
    calls(&window);
    assert!(window.shows("Storage") && window.shows("Missing · asked in notifications"));
    assert!(window.shows("Notifications") && window.shows("Granted"));
    assert!(window.shows("VPN permission") && !window.shows("Background work"));

    window.click_named("Ask: Storage", &mut draw);
    assert!(window.shows("Ask “living-room-tv” for “Storage”?") && calls(&window).is_empty());
    answer(&window, &[json!({"shown": "shown"})]);
    window.click_named("Ask", &mut draw);
    assert_eq!(
        calls(&window),
        [
            json!({"method": "remote.change", "params": {"id": "a1", "node": "nTV", "what": "permission", "key": "storage"}})
        ]
    );
    assert!(window.shows("The permission screen is on the device"), "{:?}", window.texts());

    // Lost answer shows unknown and never repeats by itself.
    window.click_named("Ask: Storage", &mut draw);
    answer(&window, &[json!({"refused": {"code": "unreachable", "unknown": true}})]);
    window.click_named("Ask", &mut draw);
    assert_eq!(calls(&window).len(), 1);
    assert!(window.shows("It is not known"), "{:?}", window.texts());
    (0..30).for_each(|_| window.frame(vec![], &mut draw));
    assert!(calls(&window).is_empty());
}

#[test]
fn guest_can_ask_for_full_rights_once_with_chosen_length() {
    let a = with_tv(1);
    let guest = json!({"node": "nTV", "name": "tv", "class": "guest", "until": 9999999999i64});
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    let st = json!({ "status": {
        "state": "Running", "class": "guest", "left": 5000,
        "ops": [{"op": "elevate.request"}],
    } });
    answer(&window, &[list(json!([guest])), st]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.click("Read", &mut draw);
    calls(&window);
    window.click("Ask…", &mut draw);
    assert!(
        window.shows("Ask “living-room-tv” for full rights?") && window.shows("1 hour") && !window.shows("8 hours")
    );
    assert!(calls(&window).is_empty());
    window.click("15 minutes", &mut draw);
    answer(&window, &[json!({"shown": "notified"})]);
    window.click("Send request", &mut draw);
    assert_eq!(
        calls(&window),
        [json!({"method": "remote.change", "params": {"id": "a1", "node": "nTV", "what": "elevate", "value": "900"}})]
    );
    assert!(window.shows("in its notifications"), "{:?}", window.texts());

    // Refused on the device.
    window.click("Ask…", &mut draw);
    answer(&window, &[json!({"refused": {"code": "slow_down"}})]);
    window.click("Send request", &mut draw);
    assert_eq!(calls(&window).len(), 1);
    assert!(window.shows("Too many requests"), "{:?}", window.texts());
    (0..30).for_each(|_| window.frame(vec![], &mut draw));
    assert!(calls(&window).is_empty());
}

#[test]
fn received_files_list_delete_save_and_reset() {
    let a = with_tv(1);
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    let st = json!({ "status": {
        "state": "Running", "class": "owner", "left": -1,
        "ops": [{"op": "action"}, {"op": "files"}, {"op": "files.delete"}],
        "caps": ["report", "save"],
        "receive": {"state": "needs_access", "folder": "Download/Clip", "reset": true, "free": 2048, "waiting": 2},
        "saved": [{"name": "old.jpg", "size": 5000, "time": 1700000000, "folder": "Download/Taildrop"}],
    } });
    answer(&window, &[list(json!([owner()])), st]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.click("Read", &mut draw);
    calls(&window);
    assert!(window.shows("Needs storage access") && window.shows("2 files") && window.shows("old.jpg"));

    // Reset receive folder asks first and sends once.
    window.click("Reset", &mut draw);
    assert!(window.shows("Reset the receive folder on “living-room-tv”?") && calls(&window).is_empty());
    answer(&window, &[json!({})]);
    window.click_named("Reset", &mut draw);
    assert_eq!(
        calls(&window),
        [json!({"method": "remote.change", "params": {"id": "a1", "node": "nTV", "what": "receive_folder_default"}})]
    );

    // Ready device with waiting files: list on click, delete asks first, save asks first.
    let ready = json!({ "status": {
        "state": "Running", "class": "owner", "left": -1,
        "ops": [{"op": "action"}, {"op": "files"}, {"op": "files.delete"}],
        "caps": ["report", "save"],
        "receive": {"state": "ready", "folder": "Download/Taildrop", "reset": false, "free": 2048, "waiting": 1},
    } });
    answer(&window, &[ready]);
    window.click("Read", &mut draw);
    calls(&window);
    answer(&window, &[json!({"files": [{"name": "photo.jpg", "size": 1024, "mod_time": 1700000100}]})]);
    window.click("Show files", &mut draw);
    assert_eq!(calls(&window), [json!({"method": "remote.files", "params": {"id": "a1", "node": "nTV"}})]);
    assert!(window.shows("photo.jpg"));

    window.click_named("Delete: photo.jpg", &mut draw);
    assert!(window.shows("Delete “photo.jpg” on “living-room-tv”?") && calls(&window).is_empty());
    answer(&window, &[json!({})]);
    window.click_named("Delete", &mut draw);
    assert_eq!(
        calls(&window),
        [
            json!({"method": "remote.change", "params": {"id": "a1", "node": "nTV", "what": "file_delete", "key": "photo.jpg"}})
        ]
    );

    let ready_save = json!({ "status": {
        "state": "Running", "class": "owner", "left": -1,
        "ops": [{"op": "action"}, {"op": "files"}, {"op": "files.delete"}],
        "caps": ["report", "save"],
        "receive": {"state": "ready", "folder": "Download/Taildrop", "reset": false, "free": 2048, "waiting": 1},
    } });
    answer(&window, &[ready_save]);
    window.click("Read", &mut draw);
    calls(&window);
    window.click("Save files", &mut draw);
    assert!(window.shows("Save waiting files on “living-room-tv”?") && calls(&window).is_empty());
    answer(&window, &[json!({})]);
    window.click_named("Save files", &mut draw);
    assert_eq!(
        calls(&window),
        [
            json!({"method": "remote.change", "params": {"id": "a1", "node": "nTV", "what": "save_received", "value": "Download/Taildrop"}})
        ]
    );
}

#[test]
fn storage_browse_fetch_and_computer_download_folder() {
    use tailsocks_backend::protocol::{ReceivedFile, Taildrop};
    let a = Account {
        taildrop: Some(Taildrop {
            folder: "/Users/me/Downloads/Phone".into(),
            own_folder: false,
            problem: "disk full".into(),
            received: vec![ReceivedFile {
                id: "r1".into(),
                name: "broken.bin".into(),
                error: "permission denied".into(),
                ..ReceivedFile::default()
            }],
            ..Taildrop::default()
        }),
        ..with_tv(1)
    };
    let (mut screen, mut window) = (Screen::device(&a, "nTV"), window(&a));
    screen.set_system(crate::system::System {
        pick: |_, _| crate::system::Task::done(crate::system::Picked::Paths(vec!["/tmp/ChosenDownloads".into()])),
        show: |_, _, _| crate::system::Task::done(Ok(())),
    });
    let st = json!({ "status": {
        "state": "Running", "class": "owner", "left": -1, "level": "full", "files": "open",
        "ops": [{"op": "storage.list"}, {"op": "storage.send"}],
        "caps": ["storage"],
        "fetch": {"id": "f0", "name": "prev.zip", "size": 500, "state": "failed", "error": "peer refused", "age": 10},
    } });
    answer(&window, &[list(json!([owner()])), st]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
    window.click("Read", &mut draw);
    calls(&window);
    assert!(
        window.shows("/Users/me/Downloads/Phone") && window.shows("disk full") && window.shows("permission denied")
    );
    assert!(window.shows("prev.zip") && window.shows("peer refused"));

    // Choosing a download folder here sends TaildropFolder.
    answer(&window, &[json!({})]);
    window.click("Change…", &mut draw);
    assert_eq!(
        calls(&window),
        [json!({"method": "taildrop.folder", "params": {"id": "a1", "folder": "/tmp/ChosenDownloads"}})]
    );

    // Browsing storage, opening folder, paginating, and fetching asks first and sends once.
    answer(
        &window,
        &[json!({
            "roots": [{"kind": "primary", "name": "Internal storage", "path": "/storage/emulated/0", "free": 1000, "total": 5000}],
            "limited": true,
        })],
    );
    window.click_named("Browse: Device storage", &mut draw);
    assert_eq!(calls(&window), [json!({"method": "remote.storage", "params": {"id": "a1", "node": "nTV"}})]);
    assert!(window.shows("Limited view") && window.shows("Internal storage"));

    answer(
        &window,
        &[json!({
            "path": "/storage/emulated/0", "parent": "", "truncated": true, "next_offset": 2,
            "entries": [{"name": "Download", "dir": true, "size": 0}, {"name": "a.txt", "size": 12}],
        })],
    );
    window.click_named("Open: Internal storage", &mut draw);
    assert_eq!(
        calls(&window),
        [json!({"method": "remote.storage", "params": {"id": "a1", "node": "nTV", "path": "/storage/emulated/0"}})]
    );

    answer(
        &window,
        &[json!({
            "path": "/storage/emulated/0", "parent": "", "truncated": false, "offset": 2,
            "entries": [{"name": "clip.mp4", "size": 2048}],
        })],
    );
    window.click("Load more", &mut draw);
    assert_eq!(
        calls(&window),
        [
            json!({"method": "remote.storage", "params": {"id": "a1", "node": "nTV", "path": "/storage/emulated/0", "offset": 2}})
        ]
    );

    window.click_named("Fetch…: clip.mp4", &mut draw);
    assert!(
        window.shows("Fetch “living-room-tv”'s file?")
            && window.shows("/Users/me/Downloads/Phone")
            && calls(&window).is_empty()
    );
    answer(&window, &[json!({"fetch": {"id": "f1", "name": "clip.mp4", "size": 2048, "state": "sending"}})]);
    window.click("Fetch file", &mut draw);
    assert_eq!(
        calls(&window),
        [
            json!({"method": "remote.change", "params": {"id": "a1", "node": "nTV", "what": "storage_send", "key": "/storage/emulated/0/clip.mp4", "value": "/Users/me/Downloads/Phone"}})
        ]
    );
    assert!(window.shows("Transfer started"));
}

#[test]
fn shared_folders_respect_rights_and_ask_first() {
    let a = with_tv(1);
    {
        let (mut screen, mut win) = (Screen::device(&a, "nTV"), window(&a));
        // Files closed: only folder_count is shown with block reason.
        let closed = json!({ "status": {
            "state": "Running", "class": "owner", "left": -1, "level": "full", "files": "closed",
            "ops": [{"op": "folders", "denied": "files_closed"}, {"op": "shares.remove", "denied": "files_closed"}, {"op": "shares.add", "denied": "files_closed"}],
            "caps": ["report", "shares", "files"],
            "folder_count": 2,
        } });
        answer(&win, &[list(json!([owner()])), closed]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
        win.click("Read", &mut draw);
        calls(&win);
        assert!(win.shows("Shared folders") && win.shows("2") && win.shows("Network access to files is off"));

        // Owner with files open and full control can remove share after confirmation.
        let open = json!({ "status": {
            "state": "Running", "class": "owner", "left": -1, "level": "full", "files": "open",
            "ops": [{"op": "folders"}, {"op": "shares.remove"}, {"op": "shares.add"}, {"op": "storage.list"}],
            "caps": ["report", "shares", "storage", "files"],
            "folders": [{"name": "media", "path": "/storage/emulated/0/Movies"}],
            "folder_count": 1,
        } });
        answer(&win, &[open]);
        win.click("Read", &mut draw);
        calls(&win);
        win.click_named("Remove: media", &mut draw);
        assert!(win.shows("Stop sharing “media” on “living-room-tv”?") && calls(&win).is_empty());
        answer(&win, &[json!({})]);
        win.click_named("Remove", &mut draw);
        assert_eq!(
            calls(&win),
            [
                json!({"method": "remote.change", "params": {"id": "a1", "node": "nTV", "what": "share_remove", "key": "media"}})
            ]
        );
    }

    // Add share from open folder asks for valid name first.
    let (mut s2, mut w2) = (Screen::device(&a, "nTV"), window(&a));
    let open3 = json!({ "status": {
        "state": "Running", "class": "owner", "left": -1, "level": "full", "files": "open",
        "ops": [{"op": "folders"}, {"op": "shares.add"}, {"op": "storage.list"}],
        "caps": ["report", "shares", "storage", "files"],
    } });
    answer(
        &w2,
        &[
            list(json!([owner()])),
            open3,
            json!({"roots": [{"kind": "primary", "name": "Internal storage", "path": "/storage/emulated/0", "free": 1, "total": 2}]}),
            json!({"path": "/storage/emulated/0/My-Music", "parent": "/storage/emulated/0", "entries": []}),
        ],
    );
    let mut draw2 = |ui: &mut Ui, cx: &mut Cx| assert!(s2.ui(ui, cx));
    w2.click("Read", &mut draw2);
    w2.click_named("Browse: Add shared folder", &mut draw2);
    w2.click_named("Open: Internal storage", &mut draw2);
    calls(&w2);
    w2.click_named("Share: Share this folder", &mut draw2);
    assert!(w2.shows("Share a folder on “living-room-tv”?") && calls(&w2).is_empty());
    w2.click_named("Share name", &mut draw2);
    w2.frame(vec![Event::Text("!".into())], &mut draw2);
    assert!(w2.shows("1–40 ASCII letters"));
    w2.click_named("Share", &mut draw2);
    assert!(calls(&w2).is_empty(), "invalid share name must not send");
    w2.click_named("Share name", &mut draw2);
    w2.frame(
        vec![Event::Key {
            key: eframe::egui::Key::Backspace,
            physical_key: None,
            pressed: true,
            repeat: false,
            modifiers: Default::default(),
        }],
        &mut draw2,
    );
    answer(&w2, &[json!({})]);
    w2.click_named("Share", &mut draw2);
    assert_eq!(
        calls(&w2),
        [
            json!({"method": "remote.change", "params": {"id": "a1", "node": "nTV", "what": "share_add", "key": "My_Music", "value": "/storage/emulated/0/My-Music"}})
        ]
    );
}

#[test]
fn everything_fits() {
    let a = with_tv(1);
    let guest = json!({"node": "nTV", "class": "guest", "until": 1, "kind": "tv"});
    let long = "a long reason of somebody else ".repeat(9);
    let probed = json!({"pairing": false, "name": "x"});
    for (devices, answers, click) in [
        (json!([owner()]), vec![], ""),
        (json!([guest]), vec![], ""),
        (json!([owner()]), vec![json!({ "status": status() })], "remote-status-now"),
        (json!([]), vec![probed], "remote-check-now"),
        (json!([]), vec![json!({"refused": {"code": "refused", "message": long}})], "remote-check-now"),
    ] {
        for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
            let mut screen = Screen::device(&a, "nTV");
            answer(&window, &[list(devices.clone())]);
            answer(&window, &answers);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
            if !click.is_empty() {
                let text = window.i18n.t(click);
                window.click(&text, &mut draw);
            }
            window.walk(&at, &mut draw);
        }
    }
    for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
        let mut screen = Screen::device(&a, "nTV");
        let mut state = can_change();
        state["status"]["guard"] = guard_after(5);
        answer(&window, &[list(json!([owner()])), state, can_change(), choices(false)]);
        let read = window.i18n.t("remote-status-now");
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx));
        window.click(&read, &mut draw);
        window.walk(&format!("{at}, not kept"), &mut draw);
        // Then all of the settings, in a window where the buttons can be seen.
        let size = std::mem::replace(&mut window.size, vec2(670.0, 2400.0));
        window.click(&read, &mut draw);
        let open = window.i18n.t("remote-choices-now");
        window.click(&open, &mut draw);
        window.size = size;
        window.walk(&format!("{at}, settings"), &mut draw);
    }
    for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
        let mut screen = Screen::list(&a);
        answer(&window, &[list(json!([owner(), {"node": "n2", "name": "x".repeat(64), "class": "new"}]))]);
        window.walk(&at, &mut |ui, cx| assert!(screen.ui(ui, cx)));
    }
}
