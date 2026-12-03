//! Tests of what belongs to TUN's own tailscaled: the login, the exit node and
//! the messages at the top.

use serde_json::{json, to_value};
use tailsocks_backend::protocol::{TunExit, TunExitNode, TunStatus};

use super::super::nodes::testing::{Window, account};
use super::account::{Login, Server};
use super::state::*;
use super::tests::{answers, changes, running};
use super::*;
use crate::i18n::I18n;

/// tailscaled after the login, with an exit node.
pub fn connected() -> TunNode {
    let node =
        |id: &str, online| TunExitNode { id: id.into(), name: format!("{id}.example"), online, suggested: false };
    TunNode {
        state: "Running".into(),
        profile: "saved".into(),
        control_url: Some("http://h.lan".into()),
        exit: TunExit {
            status: "selected".into(),
            id: "berlin".into(),
            name: "berlin.example".into(),
            peer: "online".into(),
            allow_lan: Some(false),
        },
        exit_nodes: Some(vec![node("berlin", true), node("paris", true), node("oslo", false)]),
        health: Some(vec![]),
        ..TunNode::default()
    }
}

/// tailscaled during the first login, or before it with an empty link.
pub fn waiting(link: &str) -> TunNode {
    TunNode {
        state: "NeedsLogin".into(),
        login_url: link.into(),
        profile: "none".into(),
        control_url: (!link.is_empty()).then(|| "http://h.lan".into()),
        exit: TunExit { status: "none".into(), allow_lan: Some(false), ..TunExit::default() },
        health: Some(vec![]),
        ..TunNode::default()
    }
}

/// Nothing is chosen at first. What is not certain is no server, and the word
/// for Tailscale's never comes out of the field.
#[test]
fn a_login_needs_a_certain_server() {
    use Server::*;
    let (fresh, link) = (waiting(""), waiting("http://h.lan/a"));
    let saved =
        |url: Option<&str>| TunNode { profile: "saved".into(), control_url: url.map(str::to_owned), ..waiting("") };
    let unknown = |profile: &str| TunNode { profile: profile.into(), ..waiting("http://h.lan/a") };
    for (node, server, address, want) in [
        (&fresh, None, "http://typed.lan", None),
        (&fresh, Some(Tailscale), "http://typed.lan", Some("tailscale")),
        (&fresh, Some(Own), " http://100.64.0.1:8080 ", Some("http://100.64.0.1:8080")),
        (&fresh, Some(Own), "https://h.example.com", Some("https://h.example.com")),
        (&fresh, Some(Own), "", None),
        (&fresh, Some(Own), "http://", None),
        (&fresh, Some(Own), "tailscale", None),
        (&fresh, Some(Own), "headscale.lan", None),
        (&link, None, "", Some("http://h.lan")),
        (&link, Some(Own), "", None), // not the old one
        (&saved(Some("http://h.lan")), Some(Tailscale), "", Some("http://h.lan")),
        (&saved(Some("")), Some(Own), "http://typed.lan", Some("tailscale")),
        (&saved(None), Some(Tailscale), "", None),
        (&unknown("unknown"), Some(Tailscale), "", None),
        (&unknown("new"), None, "", None),
    ] {
        let login = Login { server, address: address.into(), ..Login::default() };
        assert_eq!(login.server(node).as_deref(), want, "{server:?} {address:?} {node:?}");
    }

    // Without one, the button does nothing.
    let i18n = I18n::new(Some("en"));
    let tun = answers(running());
    for (server, sent) in [
        (None, vec![]),
        (Some(Tailscale), vec![json!({"method": "tun.login", "params": {"control_url": "tailscale"}})]),
    ] {
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen::default();
        screen.login.server = server;
        window.click(&i18n.t("accounts-login"), &mut |ui, cx| screen.top_ui(ui, cx, Some(&tun), Some(&fresh)));
        assert_eq!(changes(&window.fake), sent, "{server:?}");
    }
}

/// The key is only in its one call, and no longer in the page.
#[test]
fn the_key_is_sent_once_and_forgotten() {
    let mut window = Window::new(vec![account(2)]);
    let mut screen = Screen::default();
    screen.login.server = Some(Server::Tailscale);
    screen.login.key = " tskey-example ".into();
    let node = waiting("");
    window.frame(vec![], &mut |ui, cx| screen.log_in(ui, cx, &node, true));
    let params = json!({"control_url": "tailscale", "auth_key": "tskey-example"});
    assert_eq!(changes(&window.fake), [json!({"method": "tun.login", "params": params})]);
    assert!(screen.login.key.is_empty() && screen.login.sent);

    // It does not stay after the login, or if the state is not known.
    for node in [Some(connected()), None] {
        screen.login.key = "tskey-example".into();
        window.frame(vec![], &mut |ui, _| screen.login.update(ui.ctx(), node.as_ref()));
        assert!(screen.login.key.is_empty() && !screen.login.sent, "{node:?}");
    }
    screen.login.key = "tskey-example".into();
    window.frame(vec![], &mut |ui, _| screen.login.update(ui.ctx(), Some(&node)));
    assert!(!screen.login.key.is_empty(), "CONTROL: while it waits, the key is being typed");
}

/// A new link is only sent after a yes, and for the link that the user was
/// asked about. If that one changes, the question closes.
#[test]
fn a_changed_link_closes_the_question() {
    let i18n = I18n::new(Some("en"));
    let tun = answers(running());
    let old = waiting("http://h.lan/old");
    let mut window = Window::new(vec![account(2)]);
    let mut screen = Screen::default();
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.account_ui(ui, &Tokens::new(cx.theme), cx, Some(&tun), Some(&old));
    window.click(&i18n.t("accounts-new-link"), &mut draw);
    assert!(changes(&window.fake).is_empty(), "it only asks");
    assert_eq!(screen.login.new_link.as_deref(), Some("http://h.lan/old"));

    let used_up = TunNode { login_url: String::new(), ..old.clone() };
    let finished = TunNode { login_url: "http://h.lan/old".into(), ..connected() };
    for (node, stays) in [
        (Some(old.clone()), true),
        (Some(waiting("http://h.lan/new")), false),
        (Some(used_up), false),
        (Some(finished), false),
        (None, false),
    ] {
        screen.login.new_link = Some("http://h.lan/old".into());
        window.frame(vec![], &mut |ui, _| screen.login.update(ui.ctx(), node.as_ref()));
        assert_eq!(screen.login.new_link.is_some(), stays, "{node:?}");
    }

    let sent = json!({"method": "tun.login", "params": {"control_url": "http://h.lan"}});
    for (button, sent) in [("tun-cancel", vec![]), ("accounts-new-link", vec![sent])] {
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen::default();
        screen.login.new_link = Some("http://h.lan/old".into());
        let mut draw =
            |ui: &mut Ui, cx: &mut Cx| screen.ask_new_link(ui, &Tokens::new(cx.theme), cx, Some(&tun), Some(&old));
        window.settle(&mut draw);
        assert!(window.shows("http://h.lan"), "{:?}", window.texts());
        window.click(&i18n.t(button), &mut draw);
        assert_eq!(changes(&window.fake), sent);
        assert!(screen.login.new_link.is_none());
    }
}

/// What may allow direct access or opens the local network is only sent after
/// a yes, and not if tailscaled's state is not known by then.
#[test]
fn changes_of_the_node_need_a_yes() {
    let i18n = I18n::new(Some("en"));
    let (yours, node) = (answers(running()), connected());
    let other = Tun { owner: "other".into(), ..yours.clone() };
    let stopped = answers(TunStatus { state: "stopped".into(), ..running() });
    for (ask, method, params) in [
        (Ask::Disconnect, "tun.connect", json!({"connected": false})),
        (Ask::NoExitNode, "tun.exit_node", json!({"id": ""})),
        (Ask::Lan, "tun.exit_node", json!({"allow_lan": true})),
        (Ask::Logout, "tun.logout", json!({})),
    ] {
        assert_eq!(ask.consequences().is_some(), ask != Ask::Lan);
        let sent = vec![json!({"method": method, "params": params})];
        for (tun, node, sent) in [
            (None, Some(&node), vec![]),
            (Some(&other), Some(&node), vec![]),
            (Some(&stopped), Some(&node), vec![]),
            (Some(&yours), None, vec![]),
            (Some(&yours), Some(&node), sent),
        ] {
            let mut window = Window::new(vec![account(2)]);
            let mut screen = Screen { asking: Some(ask), ..Screen::default() };
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.question(ui, cx, tun, node);
            window.click(&i18n.t(ask.texts()[2]), &mut draw);
            assert_eq!(changes(&window.fake), sent, "{ask:?} {tun:?}");
        }
    }
}

/// The buttons and the switches only ask. Closing the local network does not.
#[test]
fn the_exit_node_asks_before_direct_access() {
    let i18n = I18n::new(Some("en"));
    let (tun, node) = (answers(running()), connected());
    let mut open = connected();
    open.exit.allow_lan = Some(true);
    let close = json!({"method": "tun.exit_node", "params": {"allow_lan": false}});
    for (button, node, sent, asking) in [
        ("tun-exit-remove", &node, vec![], Some(Ask::NoExitNode)),
        ("tun-exit-lan", &node, vec![], Some(Ask::Lan)),
        ("tun-exit-lan", &open, vec![close], None),
    ] {
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen::default();
        let mut draw =
            |ui: &mut Ui, cx: &mut Cx| screen.exit_ui(ui, &Tokens::new(cx.theme), cx, Some(&tun), Some(node));
        window.click(&i18n.t(button), &mut draw);
        assert_eq!((changes(&window.fake), screen.asking), (sent, asking), "{button}");
    }
}

/// Turning TUN on asks too, and the question has the limits.
#[test]
fn turning_on_shows_the_limits_first() {
    let i18n = I18n::new(Some("en"));
    let off = answers(TunStatus {
        state: "stopped".into(),
        enabled: false,
        block: "off".into(),
        limits: vec!["noticed_late".into()],
        ..running()
    });
    let mut window = Window::new(vec![account(2)]);
    window.size = eframe::egui::vec2(560.0, 800.0);
    let mut screen = Screen::default();
    window.click(&i18n.t("tun-on"), &mut |ui, cx| screen.top_ui(ui, cx, Some(&off), None));
    assert_eq!((changes(&window.fake), screen.asking), (vec![], Some(Ask::On)));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.question(ui, cx, Some(&off), None);
    window.settle(&mut draw);
    assert!(window.shows(&i18n.t("tun-limit-noticed_late")), "{:?}", window.texts());
    // The port protection of the proxies does not work with TUN.
    assert!(window.shows(&i18n.t("tun-reachable")), "{:?}", window.texts());
    window.click(&i18n.t("tun-on"), &mut draw);
    assert_eq!(changes(&window.fake), [json!({"method": "tun.on", "params": {}})]);
}

/// Only an online exit node can be chosen, and only after the login.
#[test]
fn chooses_an_exit_node_after_the_login() {
    let (tun, node) = (answers(running()), connected());
    let offline = format!("oslo.example · {}", I18n::new(Some("en")).t("devices-offline"));
    for (name, sent) in [
        ("paris.example", vec![json!({"method": "tun.exit_node", "params": {"id": "paris"}})]),
        (offline.as_str(), vec![]),
        ("berlin.example", vec![]), // it is selected
    ] {
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen::default();
        screen.choice.open = true;
        let mut draw =
            |ui: &mut Ui, cx: &mut Cx| screen.exit_ui(ui, &Tokens::new(cx.theme), cx, Some(&tun), Some(&node));
        window.click(name, &mut draw);
        assert_eq!(changes(&window.fake), sent, "{name}");
    }

    assert!(exit::can_choose(&node));
    for node in [
        TunNode { profile: "none".into(), ..connected() },
        TunNode { profile: "unknown".into(), ..connected() },
        TunNode { state: "NeedsLogin".into(), ..connected() },
        TunNode { exit_nodes: None, ..connected() },
    ] {
        assert!(!exit::can_choose(&node), "{node:?}");
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen::default();
        screen.choice.open = true;
        let mut draw =
            |ui: &mut Ui, cx: &mut Cx| screen.exit_ui(ui, &Tokens::new(cx.theme), cx, Some(&tun), Some(&node));
        window.settle(&mut draw);
        assert!(!window.shows("paris.example"), "{node:?}");
    }

    let names = |search| {
        let found = exit::found(node.exit_nodes.as_ref().unwrap(), search);
        found.iter().map(|one| one.id.as_str()).collect::<Vec<_>>()
    };
    assert_eq!(names(""), ["berlin", "paris", "oslo"]);
    assert_eq!(names(" PAR  example "), ["paris"]);
    assert!(names("berlin paris").is_empty());
}

#[test]
fn an_unknown_exit_node_is_never_none() {
    let with = |status: &str, name: &str, peer: &str| {
        let exit = TunExit { status: status.into(), name: name.into(), peer: peer.into(), ..TunExit::default() };
        let (tone, line) = exit_line(&TunNode { exit, ..TunNode::default() });
        (tone, line.id)
    };
    assert_eq!(with("none", "", ""), (Tone::Idle, "tun-exit-none"));
    for status in ["", "unknown", "new", "None"] {
        assert_eq!(with(status, "a", "online"), (Tone::Unknown, "tun-exit-unknown"), "{status:?}");
    }
    assert_eq!(with("selected", "", "unknown"), (Tone::Unknown, "tun-exit-automatic"));
    for (peer, tone, id) in [
        ("online", Tone::Good, "tun-exit-online"),
        ("offline", Tone::Warn, "tun-exit-offline"),
        ("gone", Tone::Warn, "tun-exit-gone"),
        ("unknown", Tone::Unknown, "tun-exit-unsure"),
        ("new", Tone::Unknown, "tun-exit-unsure"),
    ] {
        assert_eq!(with("selected", "a", peer), (tone, id), "{peer}");
    }
}

/// The service's code makes the message, whatever its words are, and the
/// button leads to the exit nodes. Nothing is chosen by itself.
#[test]
fn a_lost_exit_node_is_seen_at_the_top() {
    let i18n = I18n::new(Some("en"));
    let lost = |code: &str| {
        answers(TunStatus { warning: "does not know the exit node".into(), warning_code: code.into(), ..running() })
    };
    let ids = |tun: &Tun| {
        let all = state::alerts((&i18n, "macos"), Some(tun), None, true, None);
        all.iter().map(|alert| alert.id).collect::<Vec<_>>()
    };
    assert_eq!(ids(&lost("exit_node_lost")), ["lost", "words"]);
    assert_eq!(ids(&lost("")), ["words"]);
    assert_eq!(ids(&lost("new")), ["words"]);

    let (tun, mut node) = (lost("exit_node_lost"), connected());
    node.exit = TunExit { status: "none".into(), ..TunExit::default() };
    for (node, opens) in [(&node, true), (&waiting(""), false)] {
        let mut window = Window::new(vec![account(2)]);
        let mut screen = Screen::default();
        let mut draw =
            |ui: &mut Ui, cx: &mut Cx| screen.alerts_ui(ui, &Tokens::new(cx.theme), cx, Some(&tun), Some(node));
        window.click(&i18n.t("tun-lost-choose"), &mut draw);
        assert_eq!(screen.choice.open, opens);
        assert!(changes(&window.fake).is_empty());
    }
}

/// The worst is first, and unknown never looks like "off".
#[test]
fn messages_at_the_top() {
    let i18n = I18n::new(Some("en"));
    let of = |tun: Option<&Tun>, node: Option<&TunNode>, connected, failed| {
        let all = state::alerts((&i18n, "linux"), tun, node, connected, failed);
        all.into_iter().map(|alert| (alert.id, alert.tone, alert.details.join(" "))).collect::<Vec<_>>()
    };
    let block = |code: &str| TunStatus { block: "unknown".into(), block_code: code.into(), ..running() };
    let other = of(Some(&answers(block("other_program"))), None, true, None);
    assert!(other[0].0 == "block" && other[0].1 == Tone::Bad && other[0].2.contains("Another program"), "{other:?}");
    for code in ["", "new"] {
        let all = of(Some(&answers(block(code))), None, true, None);
        assert!(all[0].0 == "block" && all[0].2.contains("It is not known whether the block is on"), "{all:?}");
    }
    for (connected, failed) in [(false, None), (true, Some(("why".into(), String::new())))] {
        let all = of(None, None, connected, failed);
        assert!(all[0].0 == "service" && all[0].2.contains("does not mean that TUN or its block is off"), "{all:?}");
    }
    assert!(of(None, None, true, None).is_empty(), "it only asks");
    let absent = Tun { service: "absent".into(), ..Tun::default() };
    assert!(of(Some(&absent), None, true, None)[0].2.contains("may still be there"));

    let tun = answers(running());
    let browser = |node: &TunNode| of(Some(&tun), Some(node), true, None).iter().any(|one| one.0 == "browser");
    assert!(browser(&waiting("")) && !browser(&connected()));
    let node = TunNode { problem: "p1".into(), health: Some(vec!["h1".into(), "h2".into()]), ..connected() };
    let all = of(Some(&tun), Some(&node), true, None);
    assert!(all[0].2 == "p1" && all[1].2 == "h1 h2", "{all:?}");
}

#[test]
fn the_state_in_a_few_words_and_the_main_button() {
    let tun = answers(running());
    let now = |tun: Option<&Tun>, node: Option<&TunNode>| headline(tun, node, true, true);
    assert_eq!(now(Some(&tun), Some(&connected())), (Tone::Good, "tun-now-connected"));
    let lost = answers(TunStatus { warning_code: "exit_node_lost".into(), ..running() });
    assert_eq!(now(Some(&lost), Some(&connected())), (Tone::Bad, "tun-now-lost"), "nothing gets out");
    assert_eq!(now(Some(&tun), None), (Tone::Unknown, "tun-now-running"));
    assert_eq!(now(Some(&tun), Some(&TunNode::default())), (Tone::Unknown, "tun-now-running"));
    assert_eq!(now(None, None), (Tone::Busy, "tun-asking"));
    assert_eq!(headline(None, None, true, false), (Tone::Unknown, "tun-now-unknown"));
    assert_eq!(headline(None, None, false, true), (Tone::Unknown, "tun-now-no-layer"));
    // What tailscaled said does not count for another owner.
    let theirs = Tun { owner: "other".into(), ..tun.clone() };
    assert_eq!(now(Some(&theirs), Some(&connected())), (Tone::Unknown, "tun-now-running"));
    for (node, main) in [
        (waiting(""), Some(Main::Login)),
        (waiting("http://h.lan/a"), Some(Main::Open)),
        (TunNode { state: "Stopped".into(), ..connected() }, Some(Main::Connect)),
        (connected(), None),
        (TunNode::default(), None),
    ] {
        assert_eq!(main_action(Some(&tun), Some(&node)), main, "{node:?}");
        assert_eq!(main_action(Some(&theirs), Some(&node)), None);
    }
}

/// An unconfirmed logout is shown until the next change.
#[test]
fn says_that_a_logout_was_not_confirmed() {
    let mut window = Window::new(vec![account(2)]);
    let mut screen = Screen::default();
    window.fake.answers.lock().unwrap().push(Ok(json!({"unconfirmed": "no answer"})));
    window.frame(vec![], &mut |ui, cx| screen.send(ui, cx, Call::TunLogout {}));
    screen.finished();
    window.settle(&mut |ui, cx| screen.top_ui(ui, cx, None, None));
    assert!(window.shows("no answer") && window.shows("did not confirm"), "{:?}", window.texts());
    window.frame(vec![], &mut |ui, cx| screen.send(ui, cx, Call::TunConnect { connected: true }));
    assert!(screen.unconfirmed.is_empty());
}

/// No text is cut off or too long, in both languages and in the smallest and
/// the usual window.
#[test]
fn every_state_fits() {
    let lost = TunStatus { warning_code: "exit_node_lost".into(), ..running() };
    let ended = TunStatus { block: "unknown".into(), block_code: "other_program".into(), ..running() };
    let absent = Tun { service: "absent".into(), ..Tun::default() };
    let other = Tun { owner: "other".into(), ..answers(running()) };
    for (tun, node) in [
        (absent, connected()),
        (other, connected()),
        (answers(running()), waiting("")),
        (answers(running()), waiting("http://h.lan/a")),
        (answers(running()), connected()),
        (answers(lost), connected()),
        (answers(ended), connected()),
    ] {
        for (at, mut window) in Window::all(&[account(2)]) {
            window.size.y = 1600.0;
            let mut screen = Screen { os: "macos", ..Screen::default() };
            screen.choice.open = true;
            let answers = [Ok(to_value(&tun).unwrap()), Ok(to_value(&node).unwrap())];
            window.fake.answers.lock().unwrap().extend(answers);
            window.settle(&mut |ui, cx| screen.ui(ui, cx));
            window.assert_readable(&format!("{at} {tun:?}"));
        }
    }
}
