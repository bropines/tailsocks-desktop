use std::sync::{Arc, Mutex};

use serde_json::to_value;
use tailsocks_backend::protocol::AgentEvent;
use tailsocks_backend::{Account, Error};

use super::super::device;
use super::super::nodes::testing::{Window, account};
use super::*;
use crate::i18n::I18n;

const SECRET: &str = "tsmcp-0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef";

fn token(id: &str, accounts: &[&str]) -> AgentToken {
    AgentToken {
        id: id.into(),
        rev: 4,
        name: format!("agent {id}"),
        level: "read".into(),
        accounts: accounts.iter().map(|id| (*id).to_owned()).collect(),
        created: device::now() - 60,
        expires: device::now() + 2 * 24 * 60 * 60,
        ..AgentToken::default()
    }
}

fn page_of(tokens: Vec<AgentToken>) -> AgentsPage {
    AgentsPage { agents: Agents { tokens: tokens.len() as u32, ..Agents::default() }, tokens, ..AgentsPage::default() }
}

struct Test {
    window: Window,
    section: Section,
    page: Arc<Mutex<AgentsPage>>,
    /// Why the layer refuses each change, if it does.
    refuse: Arc<Mutex<Option<&'static str>>>,
}

impl Test {
    fn new(page: AgentsPage) -> Test {
        let two = Account { id: "a2".into(), name: "Work".into(), ..account(0) };
        Test::with(Window::new(vec![account(0), two]), page)
    }

    fn with(mut window: Window, page: AgentsPage) -> Test {
        window.size = eframe::egui::vec2(536.0, 2400.0);
        Test::answering(window, page)
    }

    fn answering(mut window: Window, page: AgentsPage) -> Test {
        let (now, refuse) = (Arc::new(Mutex::new(page.clone())), Arc::new(Mutex::new(None::<&'static str>)));
        let (shown, why) = (now.clone(), refuse.clone());
        Arc::get_mut(&mut window.fake).unwrap().answer = Some(Box::new(move |call| {
            let refused = *why.lock().unwrap();
            Some(match call {
                Call::AgentsPage {} => Ok(to_value(&*shown.lock().unwrap()).unwrap()),
                _ if refused.is_some() => {
                    Err(Error { reason_code: String::new(), code: "failed".into(), message: refused.unwrap().into() })
                }
                Call::AgentsCreate { .. } => Ok(json!({"id": "t9", "token": SECRET})),
                _ => Ok(json!({})),
            })
        }));
        let cli = Cli { program: "/opt/tailsocks".into(), root: Some("/data".into()) };
        let test = Test { window, section: Section { cli: Some(cli), ..Section::default() }, page: now, refuse };
        test.snapshot(Some(page.agents));
        test
    }

    fn snapshot(&self, agents: Option<Agents>) {
        let mut view = self.window.fake.view.lock().unwrap();
        let mut snapshot = (*view.snapshot).clone();
        snapshot.agents = agents;
        view.snapshot = Arc::new(snapshot);
    }

    fn settle(&mut self) {
        self.window.settle(&mut |ui, cx| self.section.ui(ui, cx));
    }

    fn click(&mut self, id: &str) {
        let text = self.window.i18n.t(id);
        self.window.click(&text, &mut |ui, cx| self.section.ui(ui, cx));
    }

    fn says(&self, id: &str) -> bool {
        let text = self.window.i18n.t(id);
        let start: String = text.chars().take(24).collect();
        self.window.texts().join(" ").contains(&start)
    }

    /// All calls that change something.
    fn sent(&self) -> Vec<Value> {
        let calls = self.window.fake.calls.lock().unwrap();
        calls.iter().filter(|call| !matches!(call, Call::AgentsPage {})).map(|call| to_value(call).unwrap()).collect()
    }

    fn form(&mut self) -> &mut Form {
        self.section.form.as_mut().expect("the form is open")
    }
}

#[test]
fn a_new_token_is_shown_once_and_never_again() {
    let mut test = Test::new(page_of(vec![]));
    test.settle();
    assert!(test.says("agents-off") && test.says("agents-none"), "{:?}", test.window.texts());
    test.click("agents-new-button");
    assert!(test.sent().is_empty());
    test.form().set_name(" Claude ");
    test.click("agents-create-button");
    let sent = json!({"method": "agents.create", "params": {"name": "Claude", "level": "read"}});
    assert_eq!(test.sent(), [sent]);
    test.settle();
    assert!(test.window.shows(&SECRET[..30]) && test.section.holds(), "{:?}", test.window.texts());
    test.click("agents-copy");
    assert_eq!(test.window.copied.as_deref(), Some(SECRET));
    test.click("agents-created-close");
    test.settle();
    assert!(!test.window.texts().join(" ").contains(&SECRET[..12]));
    assert!(!test.section.holds() && test.section.save.answer.is_none());
    // The example for the client's settings never has it.
    test.click_snippet();
    let copied = test.window.copied.clone().unwrap();
    assert!(copied.contains("TAILSOCKS_MCP_TOKEN_FILE") && !copied.contains("tsmcp-"), "{copied}");
    let example: Value = serde_json::from_str(&copied).unwrap();
    let server = &example["mcpServers"]["tailsocks"];
    assert_eq!((&server["command"], &server["args"]), (&json!("/opt/tailsocks"), &json!(["--root", "/data", "mcp"])));
}

impl Test {
    /// Its text is the same as that of the other button.
    fn click_snippet(&mut self) {
        assert!(!self.says("agents-created-once"));
        self.click("agents-copy-snippet");
    }
}

/// For the layer an empty list is all accounts, so it must never be there only
/// because nothing is chosen.
#[test]
fn nothing_chosen_is_never_sent_as_all_accounts() {
    let mut test = Test::new(page_of(vec![token("t1", &["a1"])]));
    test.settle();
    for form in [Form::default(), Form::change(&token("t1", &["a1"]))] {
        let mut form = form;
        form.set_name("x");
        form.choose(&[]);
        assert!(form.call().is_none(), "nothing is chosen");
        form.choose(&["a2"]);
        let call = to_value(form.call().unwrap()).unwrap();
        assert_eq!(call["params"]["accounts"], json!(["a2"]));
    }
    test.click("agents-new-button");
    test.form().set_name("x");
    test.click("agents-all");
    assert!(test.says("agents-choose") && test.window.shows("Work"), "{:?}", test.window.texts());
    test.click("agents-create-button");
    assert!(test.sent().is_empty(), "{:?}", test.sent());
    test.window.click("Work", &mut |ui, cx| test.section.ui(ui, cx));
    test.click("agents-create-button");
    assert_eq!(test.sent()[0]["params"]["accounts"], json!(["a2"]));
}

/// Only the yes sends it, with `allow` and exactly what the question has said.
#[test]
fn more_rights_need_a_yes() {
    let mut test = Test::new(page_of(vec![token("t1", &["a1"])]));
    test.settle();
    let open = |test: &mut Test| {
        test.click("agents-change");
        test.form().choose(&["a1", "a2"]);
        test.form().set_lifetime(Some(0));
        test.click("settings-save");
        test.settle();
    };
    open(&mut test);
    assert!(test.sent().is_empty(), "nothing without the answer");
    let texts = test.window.texts().join(" ");
    for part in ["agent t1", "Work", "No end", "Only read"] {
        assert!(texts.contains(part), "no {part} in {texts}");
    }
    test.click("app-cancel");
    assert!(test.sent().is_empty() && test.section.asks.is_none());
    test.click("settings-cancel");
    open(&mut test);
    test.click("agents-ask-yes");
    let params = json!({"id": "t1", "rev": 4, "accounts": ["a1", "a2"], "lifetime": 0, "allow": true});
    assert_eq!(test.sent(), [json!({"method": "agents.change", "params": params})]);
}

#[test]
fn less_rights_need_no_question() {
    let mut test = Test::new(page_of(vec![token("t1", &["a1", "a2"])]));
    test.settle();
    test.click("agents-change");
    test.form().choose(&["a2"]);
    test.click("settings-save");
    let params = json!({"id": "t1", "rev": 4, "accounts": ["a2"]});
    assert_eq!(test.sent(), [json!({"method": "agents.change", "params": params})]);
}

#[test]
fn what_is_wider_matches_the_layer() {
    const DAY: i64 = 24 * 60 * 60;
    let now = token("t1", &["a1"]); // it ends in two days
    let expired = AgentToken { expired: true, ..now.clone() };
    let never = AgentToken { expires: 0, ..now.clone() };
    let all = AgentToken { accounts: vec![], ..now.clone() };
    let ids = |ids: &[&str]| Some(ids.iter().map(|id| (*id).to_owned()).collect::<Vec<_>>());
    for (old, accounts, lifetime, wider) in [
        (&now, ids(&["a1"]), None, false),
        (&now, ids(&["a2"]), None, true),
        (&now, ids(&["a1", "a2"]), None, true),
        (&now, ids(&[]), None, true),
        (&all, ids(&["a1"]), None, false),
        (&now, None, Some(DAY), false),
        (&now, None, Some(7 * DAY), true),
        (&now, None, Some(0), true),
        (&never, None, Some(90 * DAY), false),
        (&never, None, Some(0), false),
        (&expired, None, Some(DAY), true),
        (&now, None, None, false),
    ] {
        assert_eq!(words::wider(old, None, accounts.as_deref(), lifetime), wider, "{accounts:?} {lifetime:?}");
    }
    // A level that this app does not know is below all that it knows.
    let order = ["newer", "read", "ask", "normal", "full"];
    for (n, old) in order.iter().enumerate() {
        let old = AgentToken { level: (*old).into(), ..now.clone() };
        for (m, new) in order.iter().enumerate() {
            assert_eq!(words::wider(&old, Some(new), None, None), m > n, "{} to {new}", old.level);
        }
    }
}

/// Every level above reading asks, and says what it makes possible. "Full"
/// names the ways around a protected exit node and the accounts that were
/// stopped.
#[test]
fn each_higher_level_needs_a_yes_that_names_it() {
    for (level, parts) in [
        ("ask", &["Ask about each change", "each yes is for one call only"][..]),
        ("normal", &["Ask about risky ones", "Without asking", "Everything else needs your yes"]),
        (
            "full",
            &[
                "Full access",
                "protected exit node",
                "real address",
                "you have stopped",
                "without a password",
                "send any file",
                "can't get keys",
            ],
        ),
    ] {
        for old in [None, Some(token("t1", &[]))] {
            let mut test = Test::new(page_of(old.clone().into_iter().collect()));
            test.window.size.y = 3200.0;
            test.settle();
            test.click(if old.is_some() { "agents-change" } else { "agents-new-button" });
            test.form().set_name("x");
            test.form().set_level(level);
            test.click(if old.is_some() { "settings-save" } else { "agents-create-button" });
            test.settle();
            assert!(test.sent().is_empty(), "{level}: nothing without the answer");
            let texts = test.window.texts().join(" ").replace('\n', " ");
            let missing: Vec<_> = parts.iter().filter(|part| !texts.contains(**part)).collect();
            assert!(missing.is_empty(), "{level}: no {missing:?} in {texts}");
            test.click("app-cancel");
            assert!(test.sent().is_empty() && test.section.asks.is_none(), "{level}");
            test.click(if old.is_some() { "settings-save" } else { "agents-create-button" });
            test.click("agents-ask-yes");
            let sent = &test.sent()[0]["params"];
            assert_eq!((&sent["level"], &sent["allow"]), (&json!(level), &json!(true)), "{level}");
        }
    }
    // Without the token, nobody knows what changes, so nothing is named.
    let call = Call::AgentsChange {
        id: "gone".into(),
        rev: 1,
        name: None,
        level: Some("full".into()),
        accounts: None,
        lifetime: None,
        allow: true,
    };
    assert!(words::gains(&I18n::new(Some("en")), &call, &[], &[]).is_empty());
}

/// More accounts for a token that already has full access say what that means.
#[test]
fn more_accounts_name_what_the_level_allows() {
    let full = AgentToken { level: "full".into(), ..token("t1", &["a1"]) };
    let mut form = Form::change(&full);
    form.choose(&["a1", "a2"]);
    let two = [account(0), Account { id: "a2".into(), name: "Work".into(), ..account(0) }];
    let texts = words::gains(&I18n::new(Some("en")), &form.call().unwrap(), &[full], &two).join(" ");
    assert!(texts.contains("Work") && texts.contains("protected exit node"), "{texts}");
}

/// The page is about the token as it is now, and not as it was.
#[test]
fn a_token_that_has_changed_cannot_be_saved() {
    let mut test = Test::new(page_of(vec![token("t1", &["a1"])]));
    test.settle();
    test.click("agents-change");
    test.form().set_name("another");
    test.page.lock().unwrap().tokens[0].rev = 5;
    test.section.poll.renew();
    test.settle();
    assert!(test.says("agents-changed"), "{:?}", test.window.texts());
    test.click("settings-save");
    assert!(test.sent().is_empty());
}

#[test]
fn access_ends_at_once_and_errors_stay() {
    let mut test = Test::new(page_of(vec![token("t1", &[])]));
    test.settle();
    test.click("agents-change");
    *test.refuse.lock().unwrap() = Some("it may come back after a restart");
    test.click("agents-revoke"); // no question
    test.settle();
    assert_eq!(test.sent(), [json!({"method": "agents.revoke", "params": {"id": "t1"}})]);
    assert!(test.window.shows("it may come back") && test.section.form.is_none());
    assert!(test.section.holds(), "an error stays");
    test.click("agents-end-button");
    test.settle();
    assert!(test.says("agents-end-question") && test.sent().len() == 1);
    test.click("app-cancel");
    assert_eq!(test.sent().len(), 1);
}

/// "Not read" is neither "none" nor "all". Ending all of them still works.
#[test]
fn damaged_tokens_are_shown_and_can_be_ended() {
    let damaged = Agents { problem: "the file is damaged".into(), ..Agents::default() };
    let mut test = Test::new(AgentsPage { agents: damaged.clone(), ..AgentsPage::default() });
    test.settle();
    assert!(in_use(&damaged));
    assert!(test.says("agents-refused") && test.window.shows("the file is damaged"), "{:?}", test.window.texts());
    assert!(!test.says("agents-none") && !test.says("agents-new") && !test.says("agents-off"));
    test.click("agents-end-button");
    test.settle();
    let yes = test.window.i18n.t("agents-end-yes");
    let places = test.window.texts().iter().filter(|text| **text == yes).count();
    assert_eq!(places, 2, "its row and its question: {:?}", test.window.texts());
    test.section.asks_end = false;
    test.section.end.send_for_test();
    assert!(test.section.holds());
}

impl Action {
    /// As if it ran.
    fn send_for_test(&mut self) {
        self.job = Some(crate::ui::Job::default());
    }
}

#[test]
fn unknown_is_not_off() {
    let mut test = Test::new(page_of(vec![]));
    test.snapshot(None); // an older layer
    test.settle();
    assert!(test.says("agents-older") && !test.says("agents-off") && !test.says("agents-new-button"));
    test.snapshot(Some(Agents::default()));
    test.window.fake.view.lock().unwrap().link = Link::Connecting;
    test.settle();
    assert!(test.says("agents-unknown") && !test.says("agents-off") && !test.says("agents-none"));
    test.click("agents-new-button");
    test.click("agents-end-button");
    assert!(test.section.form.is_none() && !test.section.asks_end && test.sent().is_empty());
}

/// Names come from the user, and the rest from newer layers.
#[test]
fn the_journal_is_only_short_texts() {
    let i18n = I18n::new(Some("en"));
    let accounts = [account(0)];
    let event = AgentEvent { at: 1, tool: "x".repeat(99), account: "a1".into(), count: 3, ..AgentEvent::default() };
    let text = words::event(&i18n, &AgentEvent { result: "done".into(), ..event.clone() }, &accounts);
    assert!(text.contains("unknown token") && text.contains("Personal · done · ×3") && text.contains('…'), "{text}");
    assert!(!text.contains(&"x".repeat(50)), "{text}");
    let other =
        AgentEvent { result: "new\nresult".into(), account: "gone".into(), name: "a\nb".into(), count: 1, ..event };
    let text = words::event(&i18n, &other, &accounts);
    assert!(text.contains("a b") && text.contains("new result") && text.contains("a removed account"), "{text}");
    assert!(!text.contains('\n') && !text.contains('×'), "{text}");
    assert!(words::level(&i18n, "newer").contains("newer"));
    assert!(words::level(&i18n, "read").contains("Only read"));
}

#[test]
fn fits_in_both_languages_and_sizes() {
    let name = "Claude Code in the project tailsocks-desktop on this old laptop 1";
    assert!(name.len() >= 64);
    let [long, same] = ["t2", "t4"].map(|id| AgentToken { name: name.into(), ..token(id, &["a1", "a2"]) });
    let page = page_of(vec![token("t1", &[]), AgentToken { expired: true, ..token("t3", &[]) }, long, same]);
    let event =
        AgentEvent { at: 1, tool: "get_health".into(), result: "done".into(), count: 1, ..AgentEvent::default() };
    let page = AgentsPage { events: vec![event; 20], events_problem: "the reason".into(), ..page };
    for (at, window) in Window::all(&[account(0)]) {
        let mut test = Test::answering(window, page.clone());
        let name = test.window.i18n.t("agents-tokens");
        for open in 0..3 {
            test.section.form = match open {
                0 => None,
                1 => Some(Form::default()),
                _ => Some(Form::change(&token("t1", &["a1"]))),
            };
            let (window, section) = (&mut test.window, &mut test.section);
            let seen = window.walk(&at, &mut |ui, cx| section.ui(ui, cx));
            assert!(seen.contains(&name), "{at}: {seen:?}");
        }
    }
}
