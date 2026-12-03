use serde_json::{Value, json, to_value};
use tailsocks_backend::Error;
use tailsocks_backend::protocol::Prefs;

use super::super::nodes::testing::{Window, account};
use super::*;

/// Everything is off, and everything is possible.
fn off() -> Value {
    json!({
        "profile": true, "exit_node": false, "routes": [], "app_connector": false, "tags": [], "posture": false,
        "ssh": false, "can_ssh": true, "ssh_user": "alice", "can_posture": true, "known": true,
    })
}

fn with(changes: Value) -> Value {
    let mut all = off();
    for (name, value) in changes.as_object().unwrap() {
        all[name] = value.clone();
    }
    all
}

/// A window whose layer gives this answer first.
fn window(answer: Value) -> Window {
    let mut window = Window::new(vec![account(0)]);
    window.size.y = 1500.0;
    window.fake.answers.lock().unwrap().push(Ok(answer));
    window
}

fn changes(window: &Window) -> Vec<Value> {
    let calls = window.fake.calls.lock().unwrap();
    let calls = calls.iter().filter(|call| !matches!(call, Call::NodeOptions { .. }));
    calls.map(|call| to_value(call).unwrap()).collect()
}

fn draw(section: &mut Section) -> impl FnMut(&mut Ui, &mut Cx) {
    move |ui: &mut Ui, cx: &mut Cx| {
        let account = cx.account().unwrap().clone();
        section.ui(ui, cx, &account);
    }
}

/// A click only asks. "Cancel" changes nothing, and "yes" sends one change.
#[test]
fn turning_something_on_needs_its_question() {
    for (title, text, yes, params) in [
        ("Offer the internet", "past its kill switch", "Offer", json!({"exit_node": true})),
        ("App connector", "past its kill switch", "Offer", json!({"app_connector": true})),
        ("Tailscale SSH server", "log in as alice", "Turn on", json!({"ssh": true})),
        ("Report data about this computer", "serial numbers", "Turn on", json!({"posture": true})),
        ("Relay for other devices", "UDP port 0 opens", "Turn on", json!({"relay": "0"})),
    ] {
        let (mut window, mut section) = (window(off()), Section::default());
        let mut draw = draw(&mut section);
        window.click(title, &mut draw);
        assert!(window.shows(text) && window.shows("Account: Personal"), "{title}: {:?}", window.texts());
        assert!(changes(&window).is_empty(), "{title}: it was only asked");
        window.click("Cancel", &mut draw);
        assert!(changes(&window).is_empty() && !window.shows(text), "{title}");
        window.click(title, &mut draw);
        // The change gets an answer, and then the options are asked for again.
        window.fake.answers.lock().unwrap().extend([Ok(json!({})), Ok(off())]);
        window.click(yes, &mut draw);
        let mut params = params;
        params["id"] = json!("a1");
        assert_eq!(changes(&window), [json!({"method": "account.set_node_options", "params": params})]);
    }
}

#[test]
fn turning_something_off_asks_nothing() {
    let on = json!({"exit_node": true, "app_connector": true, "ssh": true, "posture": true, "relay": 40000});
    for (title, params) in [
        ("Offer the internet", json!({"id": "a1", "exit_node": false})),
        ("App connector", json!({"id": "a1", "app_connector": false})),
        ("Tailscale SSH server", json!({"id": "a1", "ssh": false})),
        ("Report data about this computer", json!({"id": "a1", "posture": false})),
        ("Relay for other devices", json!({"id": "a1", "relay": ""})),
    ] {
        // Also what does not work on this system.
        let mut on = with(on.clone());
        (on["can_ssh"], on["can_posture"]) = (json!(false), json!(false));
        let (mut window, mut section) = (window(on), Section::default());
        let mut draw = draw(&mut section);
        window.click(title, &mut draw);
        assert_eq!(changes(&window), [json!({"method": "account.set_node_options", "params": params})]);
    }
}

#[test]
fn a_refused_change_keeps_what_was_typed() {
    let (mut window, mut section) = (window(with(json!({"routes": ["10.0.0.0/8"]}))), Section::default());
    let form = section.0.entry("a1".into()).or_default();
    form.routes = Some("10.0.0.0/8, 192.168.1.1/24".into());
    let mut draw = draw(&mut section);
    window.click("Save", &mut draw);
    assert!(window.shows("New: 192.168.1.1/24."), "only the new one: {:?}", window.texts());
    assert!(changes(&window).is_empty());
    let refused =
        Error { reason_code: String::new(), code: "bad_request".into(), message: "expected 192.168.1.0/24".into() };
    window.fake.answers.lock().unwrap().extend([Err(refused), Ok(with(json!({"routes": ["10.0.0.0/8"]})))]);
    window.click("Offer", &mut draw);
    assert!(window.shows("expected 192.168.1.0/24") && window.shows("192.168.1.1/24"), "{:?}", window.texts());
    let params = json!({"id": "a1", "routes": "10.0.0.0/8, 192.168.1.1/24"});
    assert_eq!(changes(&window), [json!({"method": "account.set_node_options", "params": params})]);
}

/// An unknown state is never off, and cannot be changed.
#[test]
fn what_is_not_known_is_not_off() {
    let running = account(0);
    let stopped = Account { process: Process::Stopped, ..account(0) };
    let no_login = with(json!({"profile": false}));
    let failed = || Err(Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() });
    for (account, answer, why) in [
        (stopped, Ok(off()), "Start the account first"),
        (running.clone(), Ok(no_login), "Log in to the account first"),
        (running, failed(), "the reason"),
    ] {
        let (mut window, mut section) = (Window::new(vec![account]), Section::default());
        window.size.y = 1500.0;
        window.fake.answers.lock().unwrap().push(answer);
        let mut draw = draw(&mut section);
        window.click("Offer the internet", &mut draw);
        assert!(window.shows(why), "{why}: {:?}", window.texts());
        assert!(changes(&window).is_empty() && !window.shows("Account: Personal"));
    }
}

#[test]
fn says_what_the_server_says() {
    let i18n = crate::i18n::I18n::new(Some("en"));
    for (change, id) in [
        (json!({"exit_node": true, "exit_node_waiting": true}), "offers-waiting"),
        (json!({"exit_node": true}), "offers-approved"),
        (json!({"exit_node": true, "known": false}), "offers-approval-unknown"),
        (json!({"routes": ["10.0.0.0/8"], "routes_waiting": ["10.0.0.0/8"]}), "offers-waiting"),
        (json!({"ssh": true, "ssh_refused": true}), "offers-ssh-refused"),
        (json!({"tags": ["tag:a"]}), "offers-tags-none"),
        (json!({"tags": ["tag:a"], "tags_now": ["tag:a"]}), "offers-tags-same"),
        (json!({"relay": 1, "relay_refused": true}), "offers-relay-refused"),
    ] {
        let (mut window, mut section) = (window(with(change.clone())), Section::default());
        window.settle(&mut draw(&mut section));
        assert!(window.shows(&i18n.t(id)), "{change}: {:?}", window.texts());
    }
    // A selected exit node and an offered one exclude each other.
    let (mut window, mut section) = (window(off()), Section::default());
    let mut draw = draw(&mut section);
    window.change(|a| a.exit_node = "nExit".into());
    window.click("Offer the internet", &mut draw);
    assert!(window.shows("An exit node is selected here") && !window.shows("Account: Personal"));
}

#[test]
fn says_if_incoming_connections_are_blocked() {
    for (options, shown) in [(off(), false), (with(json!({"ssh": true})), true)] {
        let (mut window, mut section) = (window(options), Section::default());
        window.change(|a| a.prefs = Some(Prefs { shields_up: true, ..Prefs::default() }));
        window.settle(&mut draw(&mut section));
        assert_eq!(window.shows("Incoming connections are blocked"), shown, "{:?}", window.texts());
    }
}

/// Also with everything on, long names, and in both languages.
#[test]
fn fits_into_the_smallest_window() {
    // A field scrolls sideways, which would look as if it was cut off.
    let all = with(json!({
        "exit_node": true, "exit_node_waiting": true, "routes": ["192.168.1.0/24"],
        "routes_waiting": ["192.168.1.0/24"], "learned": 1200, "app_connector": true,
        "tags": ["tag:server"], "tags_now": ["tag:another-tag-with-a-very-long-name-that-does-not-fit"],
        "relay": 0, "relay_addresses": ["[2001:db8::1]:40000"], "posture": true, "ssh": true, "ssh_refused": true,
    }));
    for options in [off(), all] {
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut section = Section::default();
            let form = section.0.entry("a1".into()).or_default();
            form.poll.value = Some(serde_json::from_value(options.clone()).unwrap());
            // So it is not asked for again.
            (form.poll.next, form.poll.until) = (1e6, 1e6);
            window.walk(&at, &mut |ui, cx| {
                let account = cx.account().unwrap().clone();
                section.ui(ui, cx, &account);
            });
        }
    }
}
