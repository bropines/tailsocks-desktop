use std::collections::BTreeSet;

use eframe::egui::{Key, Modifiers};
use serde_json::{Value, to_value};
use tailsocks_backend::protocol::{AgentDetail, AgentQuestion, Agents};
use tailsocks_backend::{Error, Link};

use super::super::nodes::testing::{Window, account};
use super::question::{self, Questions, Shown, about, detail as known, risks};
use super::{in_use, words};
use crate::design::Tone;
use crate::i18n::I18n;

/// The actions of the layer, and the keys of their details.
const ACTIONS: &str = include_str!("../../../../../go/internal/agents/actions.go");
/// The tools of slice 3 (Serve, Funnel, Taildrive, TailCat, node options, networks).
const MORE: &str = include_str!("../../../../../go/internal/agents/more_actions.go");

fn detail(key: &str, value: &str) -> AgentDetail {
    AgentDetail { key: key.into(), value: value.into() }
}

fn question(id: &str, tool: &str, details: Vec<AgentDetail>) -> AgentQuestion {
    AgentQuestion {
        id: id.into(),
        agent: "Claude".into(),
        tool: tool.into(),
        class: "risky".into(),
        account: "a1".into(),
        account_name: "Personal".into(),
        details,
        until: 1,
    }
}

fn title(i18n: &I18n, q: &AgentQuestion) -> String {
    question::title(i18n, q, &[])
}

fn texts(i18n: &I18n, q: &AgentQuestion) -> (Vec<String>, bool) {
    question::texts(i18n, q, &[])
}

/// The first text in quotes after each `before`.
fn quoted(before: &str) -> BTreeSet<&'static str> {
    [ACTIONS, MORE]
        .into_iter()
        .flat_map(|src| src.split(before).skip(1))
        .filter_map(|rest| rest.split('"').next())
        .collect()
}

/// A new action or detail of the layer needs its words here. Otherwise the
/// user could not agree to it, or would not see what it breaks.
#[test]
fn knows_every_action_and_detail_of_the_layer() {
    let mut tools = quoted("simple(\""); // also inside of measure(…)
    tools.extend(quoted("action(\""));
    tools.extend(quoted("Name: \"")); // the tools of more_actions.go
    assert!(tools.len() >= 22 && tools.contains("clear_exit_node") && tools.contains("ping_device"), "{tools:?}");
    let mut keys = quoted("p.add(\"");
    // The key is the second text after a call such as c.take("argument", "key", …).
    for (src, call) in [(ACTIONS, "c.take(\""), (MORE, "flag(\""), (MORE, "list(\"")] {
        for rest in src.split(call).skip(1) {
            keys.extend(rest.split('"').nth(2));
        }
    }
    assert!(keys.len() >= 18 && keys.contains("kill_dns") && keys.contains("exit_node_before"), "{keys:?}");
    for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
        for tool in &tools {
            let asked = question("q", tool, vec![]);
            let id = format!("agents-do-{}", tool.replace('_', "-"));
            // A TailCat tunnel belongs to no account, so its question has no name.
            assert!(i18n.has(&id) && (tool.ends_with("_tailcat") || title(&i18n, &asked).contains("Personal")), "{id}");
            assert!(texts(&i18n, &asked).1, "{tool} cannot be allowed");
            assert!(risks(tool).unwrap().iter().all(|id| i18n.has(id)), "{tool}");
        }
        for key in &keys {
            let id = format!("agents-detail-{}", key.replace('_', "-"));
            assert!(i18n.has(&id), "{id}");
            let value = match known(key) {
                Some(Shown::Switch(_)) => "on",
                Some(Shown::Size) => "42",
                _ => "x",
            };
            let (text, _) = about(&i18n, &detail(key, value)).expect(key);
            assert!(text.starts_with(&i18n.t(&id)), "{text}");
            if let Some(Shown::Switch(Some(risk)) | Shown::Text(Some(risk))) = known(key) {
                assert!(i18n.has(risk), "{risk}");
            }
        }
    }
}

/// Everything that can open a way around a protected exit node says so, or
/// says that programs may connect directly.
#[test]
fn ways_around_the_exit_node_are_named() {
    let i18n = I18n::new(Some("en"));
    let on = |key| vec![detail(key, "on")];
    for (tool, details) in [
        ("stop_account", vec![]),
        ("disconnect_account", vec![]),
        ("select_exit_node", vec![]),
        ("clear_exit_node", vec![]),
        ("turn_off_kill_switch", vec![]),
        ("set_kill_switch_exceptions", on("kill_dns")),
        ("set_kill_switch_exceptions", on("kill_cgnat")),
        ("set_kill_switch_exceptions", on("kill_search")),
        ("set_network_options", on("use_subnets")),
        ("set_network_options", on("exit_node_lan")),
        ("set_proxy_ports", vec![]),
        ("set_dns_servers", vec![]),
    ] {
        let text = texts(&i18n, &question("q", tool, details.clone())).0.join(" ").to_lowercase();
        let named =
            ["directly", "around", "past the exit node", "not through the exit node", "instead of the exit node"];
        assert!(named.iter().any(|part| text.contains(part)), "{tool} {details:?}: {text}");
    }
}

#[test]
fn what_is_unknown_can_only_be_refused() {
    let i18n = I18n::new(Some("en"));
    let known = question("q", "clear_exit_node", vec![detail("exit_node_before", "none")]);
    let (all, can) = texts(&i18n, &known);
    assert!(can && all.contains(&"Exit node now: No exit node".to_owned()), "{all:?}");
    let new_class = AgentQuestion { class: "newer".into(), ..known.clone() };
    for (asked, shown) in [
        (question("q", "new_tool", vec![]), "doesn't know"),
        (question("q", "clear_exit_node", vec![detail("new_key", "new value")]), "new_key: new value"),
        (question("q", "set_network_options", vec![detail("use_subnets", "maybe")]), "use_subnets: maybe"),
        (question("q", "send_file", vec![detail("file_size", "maybe")]), "file_size: maybe"),
        (new_class, "doesn't know"),
    ] {
        let (all, can) = texts(&i18n, &asked);
        assert!(!can && all.join(" ").contains(shown), "{asked:?}: {all:?}");
    }
    assert!(title(&i18n, &question("q", "new_tool", vec![])).contains("new_tool"));
}

/// The user agrees to all of a name, so nothing of it is cut, and nothing in
/// it changes how the rest is seen.
#[test]
fn names_are_whole_and_harmless() {
    let i18n = I18n::new(Some("en"));
    let long = format!("{}.end", "a".repeat(200));
    let asked = question("q", "look_up_name", vec![detail("dns_name", &long)]);
    assert!(texts(&i18n, &asked).0.iter().any(|text| text.ends_with(".end")));
    let evil = question("q", "select_exit_node", vec![detail("exit_node", "a\nAllow\u{202e}b\u{200b}c")]);
    let all = texts(&i18n, &evil).0;
    assert!(all.contains(&"New exit node: a?Allow?b?c".to_owned()), "{all:?}");
    let open = |value| texts(&i18n, &question("q", "open_proxies_to_tailnet", vec![detail("proxy_password", value)])).0;
    let warning = i18n.t("agents-risk-no-password");
    assert!(open("off").contains(&warning) && !open("on").contains(&warning));

    let send = question(
        "q",
        "send_file",
        vec![
            detail("path", "/Users/me/docs/report.txt"),
            detail("file_size", "1500"),
            detail("device", "phone.ts.net"),
            detail("device_id", "n2"),
        ],
    );
    let (all, can) = texts(&i18n, &send);
    let joined = all.join("\n");
    assert!(
        can && joined.contains("/Users/me/docs/report.txt")
            && joined.contains("1.5 kB (1500)")
            && joined.contains("phone.ts.net")
            && joined.contains("Personal")
            && joined.contains("leaves this computer"),
        "{joined}"
    );
}

struct Test {
    window: Window,
    questions: Questions,
    all: Vec<AgentQuestion>,
}

impl Test {
    fn new(all: Vec<AgentQuestion>) -> Test {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(536.0, 900.0);
        Test { window, questions: Questions::default(), all }
    }

    fn settle(&mut self) {
        self.window.settle(&mut |ui, cx| self.questions.ui(ui, cx, &self.all));
    }

    fn click(&mut self, id: &str) {
        let text = self.window.i18n.t(id);
        self.window.click(&text, &mut |ui, cx| self.questions.ui(ui, cx, &self.all));
    }

    fn press(&mut self, key: Key) {
        let event = eframe::egui::Event::Key {
            key,
            physical_key: None,
            pressed: true,
            repeat: false,
            modifiers: Modifiers::NONE,
        };
        self.window.frame(vec![event], &mut |ui, cx| self.questions.ui(ui, cx, &self.all));
        self.settle();
    }

    fn sent(&self) -> Vec<Value> {
        self.window.fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect()
    }
}

fn clear(id: &str) -> AgentQuestion {
    question(id, "clear_exit_node", vec![detail("exit_node_before", "berlin.example")])
}

#[test]
fn nothing_opens_by_itself_and_keys_never_agree() {
    let mut test = Test::new(vec![clear("q1")]);
    test.settle();
    let yes = test.window.i18n.t("agents-question-yes");
    assert!(test.window.shows("Use no exit node for") && !test.window.shows(&yes), "{:?}", test.window.texts());
    test.press(Key::Enter);
    test.press(Key::Space);
    assert!(test.sent().is_empty() && !test.window.shows(&yes));
    test.click("agents-question-look");
    test.settle();
    assert!(test.window.shows("berlin.example") && test.window.shows("Claude") && test.window.shows(&yes));
    test.press(Key::Enter); // "Close" has the focus
    assert!(test.sent().is_empty() && !test.window.shows(&yes), "it still waits");
    test.click("agents-question-look");
    test.settle();
    test.press(Key::Escape);
    assert!(test.sent().is_empty() && !test.window.shows(&yes));
}

#[test]
fn yes_and_no_are_for_exactly_one_question() {
    let mut test = Test::new(vec![clear("q1")]);
    test.click("agents-question-look");
    test.settle();
    test.click("agents-question-yes");
    let answer = |id: &str, yes: bool| serde_json::json!({"method": "agents.answer", "params": {"id": id, "yes": yes}});
    assert_eq!(test.sent(), [answer("q1", true)]);
    test.all = vec![clear("q2")];
    test.settle();
    let yes = test.window.i18n.t("agents-question-yes");
    assert!(!test.window.shows(&yes), "a new question is not open");
    test.click("agents-question-no");
    assert_eq!(test.sent(), [answer("q1", true), answer("q2", false)]);
}

/// What is on the screen must not be answered once it is another question.
#[test]
fn an_ended_question_closes() {
    let mut test = Test::new(vec![clear("q1")]);
    test.click("agents-question-look");
    test.settle();
    let yes = test.window.i18n.t("agents-question-yes");
    assert!(test.window.shows(&yes), "CONTROL");
    test.all = vec![clear("q2")];
    test.settle();
    assert!(!test.window.shows(&yes) && test.sent().is_empty());
    test.click("agents-question-look");
    test.window.fake.view.lock().unwrap().link = Link::Connecting;
    test.settle();
    assert!(!test.window.shows(&yes) && test.sent().is_empty(), "without the layer");
}

#[test]
fn an_unknown_one_has_no_yes_and_errors_are_shown() {
    let mut test = Test::new(vec![question("q1", "new_tool", vec![])]);
    test.click("agents-question-look");
    test.settle();
    assert!(test.window.shows("Unknown action: new_tool"), "{:?}", test.window.texts());
    test.click("agents-question-yes");
    assert!(test.sent().is_empty());
    test.click("agents-question-close");
    let e = Error {
        reason_code: String::new(),
        code: "not_found".into(),
        message: "this question has already ended".into(),
    };
    test.window.fake.answers.lock().unwrap().push(Err(e));
    test.click("agents-question-no");
    test.settle();
    assert!(test.sent().len() == 1 && test.window.shows("already ended"), "{:?}", test.window.texts());
    assert!(test.questions.holds());
}

#[test]
fn fits_in_both_languages_and_sizes() {
    let all = vec![clear("q1"), clear("q2"), question("q3", "set_kill_switch_exceptions", vec![])];
    for (at, mut window) in Window::all(&[account(0)]) {
        let (mut questions, title) = (Questions::default(), window.i18n.t("agents-questions"));
        let seen = window.walk(&at, &mut |ui, cx| questions.ui(ui, cx, &all));
        assert!(seen.contains(&title), "{at}: {seen:?}");
    }
}

/// Two accounts or agents whose short names are the same stay different.
#[test]
fn says_which_account_and_agent() {
    let i18n = I18n::new(Some("en"));
    let start = "The same long beginning of both of the names";
    let named = |id: &str, name: String| tailsocks_backend::Account { id: id.into(), name, ..account(0) };
    let both = [named("a1", format!("{start} one")), named("a2", format!("{start} two"))];
    let ask = |n: usize| AgentQuestion {
        account: both[n].id.clone(),
        account_name: both[n].name.clone(),
        agent: format!("{start}, agent {n}"),
        ..clear(&format!("q{n}"))
    };
    for n in 0..2 {
        let title = question::title(&i18n, &ask(n), &both);
        assert!(title.contains(&format!("({})", both[n].id)), "{title}");
        let all = question::texts(&i18n, &ask(n), &both).0;
        assert_eq!(all[0], format!("Agent: {start}, agent {n}"));
        assert_eq!(all[1], format!("Account: {} ({})", both[n].name, both[n].id));
        assert!(!question::title(&i18n, &ask(n), &both[n..=n]).contains('('), "it is the only one");
    }
    let mut test = Test::new(vec![ask(0), AgentQuestion { agent: ask(1).agent, ..ask(0) }]);
    test.window.fake.view.lock().unwrap().snapshot =
        std::sync::Arc::new(tailsocks_backend::protocol::Snapshot { accounts: both.to_vec(), ..Default::default() });
    test.settle();
    for n in 0..2 {
        assert!(test.window.shows(&format!("agent {n}")), "{:?}", test.window.texts());
    }
    assert!(test.window.shows("(a1)"), "{:?}", test.window.texts());
}

/// What is the longest that the layer asks: all of it and the beginning of its
/// first risk can be seen in the smallest window, without scrolling.
#[test]
fn the_longest_question_shows_its_risk() {
    let servers = |n: u16| (0..4).map(|i| format!("2001:db8:aaaa:bbbb:cccc:dddd:eeee:{n}{i:03}")).collect::<Vec<_>>();
    let device = |c: &str| format!("{}.tail1234567890.ts.net", c.repeat(63));
    let (old, new) = (servers(1).join(","), servers(2).join(","));
    let name = format!("{}.end", [&"a".repeat(63); 4].map(String::as_str).join(".").split_off(8));
    for asked in [
        question("q", "set_dns_servers", vec![detail("dns_before", &old), detail("dns_servers", &new)]),
        question("q", "look_up_name", vec![detail("dns_name", &name), detail("dns_type", "TXT")]),
        question(
            "q",
            "send_file",
            vec![
                detail("path", &format!("/tmp/{}.txt", "a".repeat(180))),
                detail("file_size", "123456"),
                detail("device", &device("b")),
                detail("device_id", "nABCDEFGHIJ1CNTRL"),
            ],
        ),
        question(
            "q",
            "select_exit_node",
            vec![
                detail("exit_node_before", &device("a")),
                detail("exit_node", &device("b")),
                detail("device_id", "nABCDEFGHIJ1CNTRL"),
            ],
        ),
    ] {
        let length: usize = asked.details.iter().map(|one| one.value.chars().count()).sum();
        assert!((180..=400).contains(&length), "{}: {length}", asked.tool);
        for (at, mut window) in Window::all(&[account(0)]).filter(|(at, _)| at.starts_with("560")) {
            let (mut questions, all) = (Questions::default(), vec![asked.clone()]);
            window.settle(&mut |ui, cx| questions.ui(ui, cx, &all));
            let look = window.i18n.t("agents-question-look");
            window.click(&look, &mut |ui, cx| questions.ui(ui, cx, &all));
            window.size = eframe::egui::vec2(560.0, 420.0); // a dialog is over the whole window
            window.settle(&mut |ui, cx| questions.ui(ui, cx, &all));
            let risk = window.i18n.t(risks(&asked.tool).unwrap()[0]);
            let seen = window.texts().join("\n");
            assert!(seen.contains(&risk), "{at}, {}: {seen}", asked.tool);
            for one in &asked.details {
                assert!(seen.contains(&one.value), "{at}, {}: {seen}", one.key);
            }
        }
    }
}

/// Home says that one waits, but not what it is.
#[test]
fn a_waiting_question_is_in_use() {
    let agents = Agents { questions: vec![clear("q1")], ..Agents::default() };
    assert!(in_use(&agents) && !in_use(&Agents::default()));
    let i18n = I18n::new(Some("en"));
    let (tone, text) = words::summary(&i18n, Some(&agents), true);
    assert!(tone == Tone::Warn && !text.contains("Claude"), "{text}");
}
