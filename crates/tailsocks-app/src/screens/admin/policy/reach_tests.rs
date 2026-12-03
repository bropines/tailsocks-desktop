//! Who can reach whom, and the text for an AI agent.

use std::path::PathBuf;

use serde_json::{Value, json};
use tailsocks_backend::protocol::admin_policy_reach::MapParams;

use super::super::super::nodes::testing::{Window, account};
use super::tests::{OLD, Test, version};
use super::*;
use crate::system::{Picked, System, Task};

fn answers() -> Value {
    json!({
        "answers": [
            {"device": {"id": "n1", "name": "YESDEVICE"}, "answer": "yes", "rules": [{"section": "acls", "line": 3, "answer": "yes"}]},
            {"device": {"id": "n2", "name": "MAYBEDEVICE"}, "answer": "a_new_one", "reasons": [{"code": "posture", "detail": "WHY"}],
                "more": true, "ssh_check": true},
            {"device": {"id": "n3", "name": "NODEVICE"}, "answer": "no"},
        ],
        "unlisted": 7, "missing": [{"code": "users", "detail": "REASON"}], "not_evaluated": ["device_state", "a_new_limit"],
    })
}

/// Opened on this page, with a device that is asked about.
fn reach() -> Test {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.run(Some("Who can reach whom"));
    test.screen().reach.type_to("nas");
    test.run(None);
    test.calls();
    test
}

#[test]
fn the_text_and_the_server_have_separate_answers() {
    let mut test = reach();
    test.assert_shows(&["server's version", "Not checked yet", "What the server says"]);
    test.answer(answers());
    test.run(Some("Check the text"));
    let calls = test.calls();
    let to = json!({"kind": "device", "value": "n1"});
    assert_eq!(
        calls,
        [("admin.policy_reach".to_owned(), json!({"profile": "p1", "text": OLD, "to": to, "port": 22}))],
        "only the layer is asked"
    );
    test.assert_shows(&[
        "Yes, the text allows it: 1",
        "YESDEVICE",
        "Allowed: acls, line 3",
        "Not known: 1",
        "MAYBEDEVICE",
        "WHY",
        "SSH asks to sign in again",
        "There is more",
        "No, no rule allows it: 1",
        "not shown here: 7",
        "Users: REASON",
        "Even with a yes",
    ]);
    assert!(!test.window.shows("What nas can reach") && !test.window.shows("found no rule"));

    test.answer(json!({"ask": "ipport", "for": "100.64.0.1:22", "matches": [
        {"users": ["SERVERUSER"], "ports": ["SERVERPORT"], "line": 2}], "more": true}));
    test.run(Some("Who can reach this port?"));
    let (method, sent) = test.calls().remove(0);
    assert_eq!((method.as_str(), &sent["ask"], &sent["text"]), ("admin.policy_preview", &json!("ipport"), &json!(OLD)));
    test.assert_shows(&["Who can reach 100.64.0.1:22", "From: SERVERUSER", "To: SERVERPORT", "YESDEVICE"]);
    test.run(Some("What can this user reach?"));
    assert!(test.calls().is_empty(), "each device is no user");

    // A click on a rule goes to its line.
    test.run(Some("Line 2"));
    assert!(test.screen().view == View::Text && test.window.shows("\"acls\""));
}

#[test]
fn an_error_of_one_side_changes_nothing_on_the_other() {
    let mut test = reach();
    test.answer(json!({"answers": [{"answer": "no"}], "not_evaluated": []}));
    test.run(Some("Check the text"));
    let reason = Err(Error { reason_code: String::new(), code: "admin_denied".into(), message: "the reason".into() });
    test.window.fake.answers.lock().unwrap().push(reason);
    test.run(Some("Who can reach this port?"));
    test.assert_shows(&["No, no rule allows it", "the reason"]);

    let mut test = reach();
    test.answer(json!({"unknown": true, "missing": [{"code": "devices"}], "not_evaluated": []}));
    test.run(Some("Check the text"));
    test.assert_shows(&["not known who can do it", "Devices: not all of them"]);
    assert!(!test.window.shows("no other devices") && !test.window.shows("No, no rule"));

    let mut test = reach();
    test.profile.kind = "headscale".into();
    test.answer(version(OLD, "r1"));
    test.run(None);
    test.run(Some("Who can reach whom"));
    test.assert_shows(&["Headscale can't answer this"]);
    assert!(!test.window.shows("Who can reach this port?"));
}

#[test]
fn an_answer_is_only_shown_for_its_text_and_its_question() {
    let mut test = reach();
    test.answer(answers());
    test.run(Some("Check the text"));
    test.screen().reach.type_to("pc");
    test.run(None);
    assert!(!test.window.shows("YESDEVICE"), "another question");
    test.screen().reach.type_to("nas");
    test.run(None);
    test.assert_shows(&["YESDEVICE"]);
    test.write("{}");
    test.run(None);
    assert!(!test.window.shows("YESDEVICE"), "another text");
    test.assert_shows(&["your text, which is not saved"]);

    test.answer(answers());
    test.run(Some("Check the text"));
    test.screens.refresh();
    test.answer(version(OLD, "r1"));
    test.run(None);
    assert!(!test.window.shows("YESDEVICE"), "the devices may be others now");
}

#[test]
fn a_late_answer_stays_with_its_tailnet() {
    let mut test = reach();
    let mut late = None;
    test.window.frame(vec![], &mut |ui, _| late = Some(Job::with_reply(ui)));
    let (job, reply) = late.unwrap();
    let edit = test.screen().draft.edit;
    test.screen().reach.wait(edit, job);
    test.run(None);
    test.assert_shows(&["Checking…"]);

    let first = test.profile.clone();
    test.profile.id = "p0".into(); // before the other one
    test.answer(version(OLD, "r1"));
    test.run(None);
    test.run(Some("Who can reach whom"));
    test.screen().reach.type_to("nas");
    reply(Ok(answers()));
    test.run(None);
    assert!(!test.window.shows("YESDEVICE") && !test.window.shows("Checking…"), "{:?}", test.window.texts());
    test.profile = first;
    test.run(None);
    test.assert_shows(&["YESDEVICE"]);
}

/// Opened on the page for the text, with all of these parts.
fn map(choices: MapParams) -> Test {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.run(Some("For an AI agent"));
    test.screen().map.choose(choices);
    test.run(None);
    test.calls();
    test
}

#[test]
fn the_text_has_only_the_chosen_parts_and_hides_the_rest() {
    let mut test = map(MapParams::default());
    test.run(Some("Make the text"));
    assert!(test.calls().is_empty(), "nothing is chosen");
    test.assert_shows(&["Choose at least one part"]);
    for part in ["Policy", "Devices"] {
        test.click_named(part);
    }
    test.write("MY SECRET DRAFT"); // it is not in the text
    test.answer(json!({"text": "# THE MAP", "missing": [{"code": "devices", "detail": "REASON"}]}));
    test.run(Some("Make the text"));
    let calls: Vec<_> = test.calls().into_iter().filter(|(method, _)| method != "admin.policy_lint").collect();
    let sent = json!({"profile": "p1", "text": OLD, "place": "tailscale", "policy": true, "devices": true});
    assert_eq!(calls, [("admin.policy_map".to_owned(), sent)]);
    test.assert_shows(&["# THE MAP", "Read all of it", "Devices: REASON", "sends it nowhere"]);
    assert!(test.window.copied.is_none());
    test.run(Some("Copy"));
    assert_eq!(test.window.copied.as_deref(), Some("# THE MAP"));
    assert!(test.calls().iter().all(|(method, _)| method == "admin.policy_lint"));

    // Other choices need another text.
    test.click_named("Users");
    assert!(!test.window.shows("# THE MAP") && !test.window.shows("Save as a file…"));
}

#[test]
fn what_is_shown_for_one_tailnet_is_hidden_for_another_one() {
    let mut test =
        map(MapParams { policy: true, logins: "real".into(), addresses: "real".into(), ..MapParams::default() });
    test.profile.id = "p0".into(); // before the other one
    test.answer(version(OLD, "r1"));
    test.run(None);
    test.run(Some("For an AI agent"));
    test.click_named("Groups");
    test.calls();
    test.run(Some("Make the text"));
    let sent = test.calls().remove(0).1;
    assert_eq!(sent, json!({"profile": "p0", "text": OLD, "place": "tailscale", "groups": true}));
}

#[test]
fn the_file_has_exactly_this_text_and_errors_are_shown() {
    let folder = std::env::temp_dir().join(format!("tailsocks-agent-map-{}", std::process::id()));
    std::fs::create_dir_all(&folder).unwrap();
    let saved = |pick: fn(&Context, crate::system::Pick) -> Task<Picked>| {
        let mut test = map(MapParams { policy: true, ..MapParams::default() });
        test.screen().map.system = System { pick, ..System::default() };
        test.answer(json!({"text": "# THE MAP"}));
        test.run(Some("Make the text"));
        test.run(Some("Save as a file…"));
        test
    };
    let test = saved(|_, _| Task::done(Picked::Canceled));
    assert!(!test.window.shows("Saved"));
    let test = saved(|_, _| Task::done(Picked::NoDialog));
    let words = test.window.i18n.t("backup-no-dialog");
    test.assert_shows(&[&words]);

    fn path() -> PathBuf {
        std::env::temp_dir().join(format!("tailsocks-agent-map-{}", std::process::id())).join("map.md")
    }
    let mut test = saved(|_, _| Task::done(Picked::Paths(vec![path()])));
    test.until(|test| test.window.shows("Saved: "));
    assert_eq!(std::fs::read_to_string(path()).unwrap(), "# THE MAP");
    let mut test = saved(|_, _| Task::done(Picked::Paths(vec![path().join("no-folder").join("map.md")])));
    test.until(|test| test.window.shows("no-folder"));
    assert!(!test.window.shows("Saved"));
    std::fs::remove_dir_all(folder).unwrap();
}

#[test]
fn the_other_views_fit_into_every_window() {
    let long = "a-long-name-".repeat(20);
    let mut reach = answers();
    reach["answers"][0]["device"]["name"] = json!(long);
    reach["answers"][0]["rules"][0]["section"] = json!(long);
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut screen = Screen::default();
        screen.draft.arrived(serde_json::from_value(version(OLD, "r1")).unwrap());
        screen.read = false;
        let profile = Profile { id: "p1".into(), ..Profile::default() };
        let names = json!({"devices": [{"id": "n1", "name": "nas"}], "tags": [long], "missing": [{"code": "users"}]});
        let (reach, text) = (reach.clone(), "long words ".repeat(50));
        let answer = move |call: &Call| {
            Some(Ok(match call {
                Call::AdminPolicyNames(_) => names.clone(),
                Call::AdminPolicyReach(_) => reach.clone(),
                Call::AdminPolicyPreview(_) => json!({"ask": "ipport", "for": "100.64.0.1:22", "matches": [
                    {"users": [text], "ports": [text], "line": 2}], "more": true}),
                Call::AdminPolicyMap(_) => json!({"text": text, "missing": [{"code": "devices"}]}),
                _ => json!({}),
            }))
        };
        std::sync::Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
        let field = Id::unique("policy field");
        screen.map.choose(MapParams { policy: true, ..MapParams::default() });
        screen.reach.type_to("nas");
        for (view, clicks, last) in [
            (View::Reach, &["whocan-check", "whocan-ask-port"][..], "whocan-line-2"),
            (View::Map, &["agentmap-make"], "agentmap-copy"),
        ] {
            screen.view = view;
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                screen.ui(ui, cx, (&profile, field), &mut false);
            };
            let size = std::mem::replace(&mut window.size, eframe::egui::vec2(536.0, 3000.0));
            for click in clicks {
                let words = window.i18n.t(click);
                window.click(&words, &mut draw);
            }
            window.size = size;
            let seen = window.walk(&format!("{at} {view:?}"), &mut draw);
            let last = match last {
                "whocan-line-2" => window.i18n.tf("whocan-line", &[("line", 2.into())]),
                id => window.i18n.t(id),
            };
            assert!(seen.contains(&last), "{at} {view:?}: {seen:?}");
        }
    }
}
