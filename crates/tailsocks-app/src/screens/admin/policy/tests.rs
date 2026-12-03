use std::sync::{Arc, Mutex};

use serde_json::{Value, json, to_value};
use tailsocks_backend::protocol::admin_policy::MAX;

use super::super::super::nodes::testing::{Window, account};
use super::*;

pub const OLD: &str = "{\n  \"acls\": [],\n}\n";

pub fn version(text: &str, rev: &str) -> Value {
    json!({"text": text, "rev": rev, "at": 1, "place": "tailscale"})
}

pub fn reviewed(token: &str) -> Value {
    json!({
        "review": token,
        "risks": [{"code": "ssh_root", "detail": "RISK", "line": 3}, {"code": "new_risk"}],
        "changes": [{"kind": "added", "section": "acls", "line": 2, "wider": true, "details": ["+ src: SOURCE"]}],
        "unclear": [{"code": "posture", "detail": "UNCLEAR"}],
        "not_evaluated": ["nodeAttrs"],
        "lines": [
            {"kind": "skipped", "skipped": 8}, {"kind": "removed", "old": 9, "text": "OLDLINE"},
            {"kind": "added", "new": 9, "text": "NEWLINE"},
        ],
        "added": 1, "removed": 1,
        "lint": {"findings": [{"level": "warning", "code": "unused", "detail": "UNUSED", "line": 2}]},
        "lockout": {
            "outcome": "lost", "reasons": [{"code": "account", "detail": "Work"}],
            "ways": [{"account": "Home", "kind": "port", "target": "22", "outcome": "lost"},
                {"account": "Home", "kind": "new_way", "outcome": "new_outcome", "reasons": [{"code": "via"}]}],
        },
        "check": {"result": "ok", "messages": ["SERVER"]},
    })
}

pub struct Test {
    pub window: Window,
    pub screens: Screens,
    pub profile: Profile,
    pub change: Option<Change>,
    /// What each check of the text while it is edited gets. It can come at any
    /// time, so it takes none of the other answers.
    lint: Arc<Mutex<Result<Value, Error>>>,
    /// The same for the devices of a rule.
    pub covers: Arc<Mutex<Result<Value, Error>>>,
    /// The questions about them. An open rule asks by itself, and they are not
    /// in [`Test::calls`].
    pub covered: std::cell::RefCell<Vec<Value>>,
}

impl Test {
    pub fn new(answers: Vec<Result<Value, Error>>) -> Test {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 2600.0);
        *window.fake.answers.lock().unwrap() = answers;
        let lint = Arc::new(Mutex::new(Ok(json!({}))));
        let covers = Arc::new(Mutex::new(Ok(json!({"unknown": true}))));
        let (next, covered) = (lint.clone(), covers.clone());
        let reply = move |call: &Call| match call {
            Call::AdminPolicyLint(_) => Some(next.lock().unwrap().clone()),
            Call::AdminPolicyCovers { .. } => Some(covered.lock().unwrap().clone()),
            Call::AdminPolicyNames(_) => {
                Some(Ok(json!({"devices": [{"id": "n1", "name": "nas"}, {"id": "n2", "name": "pc"}]})))
            }
            _ => None,
        };
        Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(reply));
        let profile = Profile { id: "p1".into(), name: "Work".into(), writable: true, ..Profile::default() };
        let (screens, covered) = (Screens::default(), Default::default());
        let mut test = Test { window, screens, profile, change: None, lint, covers, covered };
        test.run(None);
        test
    }

    /// Draws it, after a click on `click`.
    pub fn run(&mut self, click: Option<&str>) {
        let (screens, profile, change) = (&mut self.screens, &self.profile, &mut self.change);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let found = screens.ui(ui, cx, profile, &mut false);
            *change = found.or(change.take());
        };
        match click {
            Some(text) => self.window.click(text, &mut draw),
            None => self.window.settle(&mut draw),
        }
    }

    /// The same for what has this name for a screen reader.
    pub fn click_named(&mut self, name: &str) {
        let (screens, profile) = (&mut self.screens, &self.profile);
        self.window.click_named(name, &mut |ui, cx| _ = screens.ui(ui, cx, profile, &mut false));
    }

    pub fn answer(&mut self, answer: Value) {
        self.window.fake.answers.lock().unwrap().push(Ok(answer));
    }

    pub fn screen(&mut self) -> &mut Screen {
        self.screens.0.values_mut().next().unwrap()
    }

    pub fn write(&mut self, text: &str) {
        let draft = &mut self.screen().draft;
        draft.text = text.into();
        draft.edited();
    }

    /// The calls since the last time, with their parameters.
    pub fn calls(&self) -> Vec<(String, Value)> {
        let calls = std::mem::take(&mut *self.window.fake.calls.lock().unwrap());
        let parts = |call: &Call| {
            let call = to_value(call).unwrap();
            (call["method"].as_str().unwrap().to_owned(), call["params"].clone())
        };
        let (covered, calls) = calls.iter().map(parts).partition(|(method, _)| method == "admin.policy_covers");
        let covered: Vec<(String, Value)> = covered;
        self.covered.borrow_mut().extend(covered.into_iter().map(|(_, params)| params));
        calls
    }

    /// The same without their parameters, and without the checks of the text
    /// that ask no server.
    fn methods(&self) -> Vec<String> {
        self.calls().into_iter().map(|(method, _)| method).filter(|method| method != "admin.policy_lint").collect()
    }

    /// Draws it until this is so.
    pub fn until(&mut self, done: impl Fn(&Test) -> bool) {
        let began = std::time::Instant::now();
        while !done(self) {
            assert!(began.elapsed() < Duration::from_secs(30), "{:?}", self.window.texts());
            std::thread::sleep(Duration::from_millis(5));
            self.run(None);
        }
    }

    pub fn assert_shows(&self, texts: &[&str]) {
        for text in texts {
            assert!(self.window.shows(text), "{text}: {:?}", self.window.texts());
        }
    }
}

/// Opened, changed and reviewed.
fn ready_to_save() -> Test {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.write("{}\n");
    test.answer(reviewed("token"));
    test.run(Some("Check the changes"));
    test
}

#[test]
fn all_of_the_review_is_seen_before_the_save() {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.assert_shows(&["Tailscale keeps this policy", "\"acls\""]);
    assert!(!test.window.shows("Check the changes") && !test.window.shows("Save…"));
    assert_eq!(test.methods(), ["admin.policy"]);
    test.write("{}\n");
    test.run(None);
    assert!(test.methods().is_empty() && !test.window.shows("Save…"), "nothing is sent before a click");
    test.answer(reviewed("token"));
    test.run(Some("Check the changes"));
    let sent = test.calls().into_iter().find(|(method, _)| method == "admin.policy_review").unwrap().1;
    assert_eq!(sent, json!({"profile": "p1", "text": "{}\n", "rev": "r1"}));
    test.assert_shows(&[
        "The server accepts this text",
        "SERVER",
        "SSH as root without signing in again: RISK",
        "new_risk",
        "Home · Port on this computer: 22: will be lost",
        "new_way",
        "unknown",
        "not known: Work",
        "log in with Tailscale SSH",
        "UNCLEAR",
        "nodeAttrs",
        "acls: added",
        "more than before",
        "+ src: SOURCE",
        "OLDLINE",
        "NEWLINE",
        "the same lines: 8",
        "UNUSED",
    ]);
    let after = test.window.place("Save…").y;
    assert!(test.window.place("Newly open").y < after && test.window.place("Hints about the text").y < after);
    assert!(test.change.is_none());
    test.run(Some("Save…"));
    let change = test.change.take().unwrap();
    assert_eq!((change.action.as_str(), change.value.as_str()), ("policy.save", "token"));
    assert_eq!((change.profile.as_str(), change.targets), ("p1", vec!["policy".to_owned()]));
}

#[test]
fn only_this_text_with_its_token_can_be_saved() {
    let mut test = ready_to_save();
    test.assert_shows(&["Save…"]);
    test.write("{ }\n");
    test.run(None);
    assert!(!test.window.shows("Save…") && !test.window.shows("NEWLINE"));

    test.answer(reviewed(""));
    test.run(Some("Check the changes"));
    test.assert_shows(&["NEWLINE", "can't be saved"]);
    assert!(!test.window.shows("Save…"));

    let mut test = ready_to_save();
    test.screens.refresh();
    assert!(test.screen().draft.is_changed() && test.screen().draft.to_save().is_none());

    let mut test = ready_to_save();
    test.profile.writable = false;
    test.run(Some("Save…"));
    assert!(test.change.is_none());
}

#[test]
fn another_version_is_shown_and_the_text_stays() {
    let newer = || {
        let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
        test.write("MINE");
        test.answer(json!({"newer": version("THEIRS", "r2")}));
        test.run(Some("Check the changes"));
        test.calls();
        test.assert_shows(&["The server has another version now", "MINE"]);
        assert!(!test.window.shows("Save…"));
        test
    };
    let mut test = newer();
    test.run(Some("Check the changes"));
    assert!(test.methods().iter().all(|method| method != "admin.policy_review"));
    test.run(Some("Show the server's version"));
    test.assert_shows(&["THEIRS"]);
    test.run(Some("Copy my text"));
    assert_eq!(test.window.copied.as_deref(), Some("MINE"));

    test.answer(json!({"conflicts": [{"first": 4, "last": 6}]}));
    test.run(Some("Merge"));
    let sent = test.calls().into_iter().find(|(method, _)| method == "admin.policy_merge").unwrap().1;
    assert_eq!(sent, json!({"profile": "p1", "text": "MINE", "rev": "r1", "new": "r2"}));
    test.assert_shows(&["lines 4–6", "MINE"]);
    test.answer(json!({"text": "BOTH"}));
    test.run(Some("Merge"));
    test.assert_shows(&["BOTH"]);
    assert!(!test.window.shows("another version") && !test.window.shows("Save…"));

    let mut test = newer();
    test.run(Some("Use the server's version…"));
    test.run(Some("Cancel"));
    assert_eq!(test.screen().draft.text, "MINE");
    test.run(Some("Use the server's version…"));
    test.run(Some("Drop"));
    assert_eq!(test.screen().draft.text, "THEIRS");
}

#[test]
fn the_text_is_checked_after_a_pause_and_a_click_goes_to_the_line() {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    let checks = |test: &Test| test.calls().iter().filter(|(method, _)| method == "admin.policy_lint").count();
    let issue = json!({"issue": {"kind": "missing_comma", "line": 2, "column": 3}});
    *test.lint.lock().unwrap() = Ok(issue.clone());
    assert_eq!(checks(&test), 0, "it waits for a pause");
    test.window.time += PAUSE;
    test.run(None);
    assert_eq!(checks(&test), 1);
    test.run(Some("Line 2: A comma is missing"));
    let field = Id::unique(("policy", &key(&test.profile)));
    let mut cursor = None;
    let (mut late, mut reply) = (None, None);
    test.window.frame(vec![], &mut |ui, _| {
        cursor = TextEditState::load(ui.ctx(), field).and_then(|state| state.cursor.char_range());
        let (job, answer) = Job::with_reply(ui);
        (late, reply) = (Some(job), Some(answer));
    });
    assert_eq!(cursor.map(|range| range.primary.index), Some(draft::position(OLD, 2, 3).into()));
    test.window.time += 10.0;
    test.run(None);
    assert_eq!(checks(&test), 0, "the same text is checked once");

    // An answer about the text before this one is not shown.
    *test.lint.lock().unwrap() = Ok(json!({}));
    let edit = test.screen().draft.edit;
    test.screen().lint = late.map(|job| (edit, job));
    test.write("{}");
    reply.unwrap()(Ok(issue));
    test.run(None);
    assert!(test.screen().lint.is_none() && !test.window.shows("A comma is missing"));
    test.window.time += PAUSE;
    test.run(None);
    test.assert_shows(&["No problems found here"]);

    *test.lint.lock().unwrap() =
        Err(Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() });
    test.write("{ }");
    test.run(None);
    test.window.time += PAUSE;
    test.run(None);
    test.assert_shows(&["the reason"]);
}

#[test]
fn a_text_that_is_too_large_is_not_sent() {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.methods();
    test.write(&"a".repeat(MAX));
    test.screen().draft.text.truncate(10); // drawing all of it would be slow
    test.window.time += PAUSE;
    test.run(None);
    test.run(Some("Check the changes"));
    test.assert_shows(&["too large"]);
    assert!(test.calls().is_empty(), "not even for the check that asks no server");
}

#[test]
fn an_error_keeps_the_text_and_says_why() {
    let reason =
        || Err(Error { reason_code: String::new(), code: "admin_no_answer".into(), message: "the reason".into() });
    let mut test = Test::new(vec![reason()]);
    test.assert_shows(&["The server did not answer", "the reason"]);
    assert_eq!(test.methods(), ["admin.policy"], "it is not asked again by itself");
    test.answer(version(OLD, "r1"));
    test.run(Some("Refresh"));
    assert!(!test.window.shows("the reason"));
    test.write("MINE");
    test.window.fake.answers.lock().unwrap().push(reason());
    test.run(Some("Check the changes"));
    test.assert_shows(&["the reason", "MINE"]);
    assert!(!test.window.shows("Save…"));
}

#[test]
fn says_where_the_policy_is_and_why_it_cannot_be_saved() {
    for (place, locked, text) in [
        ("file", "file", "from a file"),
        ("database", "", "in its database"),
        ("a_new_one", "a_new_lock", "a_new_lock"),
    ] {
        let mut policy = version(OLD, "r1");
        (policy["place"], policy["locked"]) = (json!(place), json!(locked));
        (policy["default"], policy["unguarded"]) = (json!(true), json!(true));
        let test = Test::new(vec![Ok(policy)]);
        test.assert_shows(&[text, "has no policy", "can't guard a save"]);
        assert_eq!(test.window.shows("change the file"), locked == "file");
    }
}

#[test]
fn every_tailnet_has_its_own_text() {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.write("MINE");
    assert!(test.screens.has_changes());
    test.profile.url = "http://headscale.lan".into();
    test.answer(version("OTHER", "x1"));
    test.run(None);
    test.assert_shows(&["OTHER"]);
    assert!(!test.window.shows("MINE"));
    test.profile = Profile { url: String::new(), name: "Another name".into(), ..test.profile };
    test.run(None);
    test.assert_shows(&["MINE"]);
}

#[test]
fn it_fits_into_every_window() {
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut review = reviewed("token");
        let finding = json!({"level": "error", "code": "duplicate_section", "detail": "long ".repeat(30), "line": 2});
        review["lint"]["findings"] = json!([finding]);
        let mut policy = version(OLD, "r1");
        (policy["locked"], policy["default"], policy["unguarded"]) = (json!("no_etag"), json!(true), json!(true));
        *window.fake.answers.lock().unwrap() = vec![Ok(policy)];
        let (mut screens, profile) = (Screens::default(), Profile { id: "p1".into(), ..Profile::default() });
        window.settle(&mut |ui, cx| _ = screens.ui(ui, cx, &profile, &mut false));
        let draft = &mut screens.0.values_mut().next().unwrap().draft;
        draft.text = "{}".into();
        draft.edited();
        draft.reviewed(serde_json::from_value(review).unwrap());
        let save = window.i18n.t("policy-save");
        let seen = window.walk(&at, &mut |ui, cx| _ = screens.ui(ui, cx, &profile, &mut false));
        assert!(seen.contains(&save), "{at}: {seen:?}");

        let draft = &mut screens.0.values_mut().next().unwrap().draft;
        draft.arrived(serde_json::from_value(version("[]", "r2")).unwrap());
        draft.conflicts = vec![Default::default()];
        let take = window.i18n.t("policy-take");
        let seen = window.walk(&at, &mut |ui, cx| _ = screens.ui(ui, cx, &profile, &mut false));
        assert!(seen.contains(&take), "{at}: {seen:?}");
    }
}
