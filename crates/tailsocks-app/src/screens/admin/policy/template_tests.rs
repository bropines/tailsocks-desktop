//! A template goes into the draft, and from there the usual way.

use serde_json::{Value, json};

use super::super::super::nodes::testing::{Window, account};
use super::tests::{OLD, Test, version};
use super::*;

const ADDED: &str = "{\n  \"acls\": [], // ADDED\n}\n";

fn list() -> Value {
    json!({"templates": [
        {"id": "t1", "category": "access", "title": "FIRST", "description": "DESCRIPTION", "params": [
            {"id": "who", "kind": "selector", "label": "Who", "required": true, "multi": true, "items": ["group:a"],
                "takes": ["tag"], "autogroups": []},
            {"id": "port", "kind": "port", "label": "PORT", "items": ["22"]},
            {"id": "mode", "kind": "choice", "label": "Mode", "items": ["ro"],
                "options": [{"value": "ro", "label": "Read"}, {"value": "rw", "label": "Write"}]},
            {"id": "test", "kind": "bool", "label": "Test it", "on": true},
        ]},
        {"id": "t2", "category": "a_new_one", "title": "SECOND", "description": "", "partial": true, "note": "NOTE"},
    ], "unusable": 3})
}

fn plan() -> Value {
    json!({
        "text": ADDED, "kept": 2,
        "hints": [{"code": "undefined", "param": "who", "value": "group:a"}],
        "noted": [{"text": "ITISOPEN", "lines": [2], "devices": [{"code": "too_old", "detail": "OLDDEVICE"}], "broad": ["*"]}],
        "diff": {
            "risks": [{"code": "ssh_root", "detail": "RISK", "line": 3}], "added": 1,
            "changes": [{"kind": "added", "section": "acls", "wider": true, "details": ["+ DETAIL"]}],
            "lines": [{"kind": "added", "new": 2, "text": "ADDEDLINE"}],
        },
    })
}

/// Opened, with the form of the first template.
fn form() -> Test {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.answer(list());
    test.run(Some("Templates"));
    test.assert_shows(&["FIRST", "Access", "a_new_one", "SECOND", "only a part", "can't use: 3"]);
    let (method, sent) = test.calls().pop().unwrap();
    assert_eq!((method.as_str(), sent), ("admin.policy_templates", json!({"profile": "p1"})));
    test.click_named("FIRST");
    test.assert_shows(&["Who", "group:a", "PORT", "22", "Test it"]);
    assert!(test.calls().is_empty(), "nothing is sent before a click");
    test
}

#[test]
fn a_template_is_saved_like_any_other_text() {
    let mut test = form();
    test.answer(plan());
    test.run(Some("Show what it adds"));
    let (method, sent) = test.calls().pop().unwrap();
    let values = json!([
        {"param": "who", "items": ["group:a"]}, {"param": "port", "items": ["22"]},
        {"param": "mode", "items": ["ro"]}, {"param": "test", "on": true},
    ]);
    assert_eq!(
        (method.as_str(), sent),
        ("admin.policy_plan", json!({"profile": "p1", "text": OLD, "template": "t1", "values": values}))
    );
    test.assert_shows(&[
        "Who: not in the text yet: group:a",
        "ITISOPEN",
        "Line 2",
        "OLDDEVICE: needs Tailscale",
        "too many devices: *",
        "Already there: 2",
        "SSH as root without signing in again: RISK",
        "more than before",
        "+ DETAIL",
        "ADDEDLINE",
    ]);
    let add = test.window.place("Add to my text").y;
    assert!(test.window.place("Newly open").y < add, "everything is seen first");
    assert!(test.screen().draft.text == OLD && !test.screens.has_changes(), "a plan changes nothing");
    assert!(!test.window.shows("Save…") && !test.window.shows("Check the changes"));

    test.run(Some("Add to my text"));
    assert!(test.change.is_none() && test.calls().iter().all(|(method, _)| method != "admin.policy_review"));
    test.assert_shows(&["It is not saved yet", "FIRST", "Check the changes"]);
    assert!(test.screen().draft.text == ADDED && !test.window.shows("Save…"), "only after a review");

    // The same review, with the version that it was made from.
    test.answer(super::tests::reviewed("token"));
    test.run(Some("Check the changes"));
    let sent = test.calls().into_iter().find(|(method, _)| method == "admin.policy_review").unwrap().1;
    assert_eq!(sent, json!({"profile": "p1", "text": ADDED, "rev": "r1"}));
    test.assert_shows(&["will be lost", "NEWLINE"]); // the lockout, and the difference
    assert!(test.change.is_none());
    test.run(Some("Save…"));
    let change = test.change.take().unwrap();
    assert_eq!((change.action.as_str(), change.value.as_str()), ("policy.save", "token"));

    test.run(Some("Undo"));
    assert!(test.screen().draft.text == OLD && !test.window.shows("Save…") && !test.window.shows("not saved yet"));
    test.run(Some("Redo"));
    assert!(test.screen().draft.text == ADDED && !test.window.shows("Save…"), "it needs another review");
}

#[test]
fn a_template_never_replaces_another_version() {
    let mut test = form();
    test.answer(plan());
    test.run(Some("Show what it adds"));
    test.run(Some("Add to my text"));
    test.answer(json!({"newer": version("THEIRS", "r2")}));
    test.run(Some("Check the changes"));
    test.assert_shows(&["The server has another version now"]);
    test.calls();
    test.run(Some("Check the changes"));
    assert!(test.calls().iter().all(|(method, _)| method != "admin.policy_review"));
    assert!(test.screen().draft.to_save().is_none() && !test.window.shows("Save…"));
}

#[test]
fn a_plan_is_only_for_its_text_and_its_values() {
    let mut test = form();
    test.answer(plan());
    test.run(Some("Show what it adds"));
    test.assert_shows(&["Add to my text"]);
    test.click_named("Test it");
    assert!(!test.window.shows("Add to my text") && !test.window.shows("ADDEDLINE"), "other values");
    test.click_named("Test it");
    test.assert_shows(&["Add to my text"]);
    test.write("{ }");
    test.run(None);
    assert!(!test.window.shows("Add to my text") && !test.window.shows("ADDEDLINE"), "another text");

    // Without its difference, or with a problem, a text is never taken.
    for (field, value) in [
        ("diff", Value::Null),
        ("text", json!("")),
        ("problems", json!([{"code": "missing", "param": "who"}, {"code": "a_new_one"}])),
    ] {
        let mut answer = plan();
        answer[field] = value;
        test.answer(answer);
        test.run(Some("Show what it adds"));
        assert!(!test.window.shows("Add to my text"), "{field}");
        assert_eq!(test.window.shows("Who: a value is missing"), field == "problems");
        assert_eq!(test.window.shows("a_new_one"), field == "problems");
        test.write(&format!("{{ {field} }}"));
    }
    let reason = Err(Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() });
    test.window.fake.answers.lock().unwrap().push(reason);
    test.run(Some("Show what it adds"));
    test.assert_shows(&["the reason"]);
    test.run(Some("All templates"));
    test.assert_shows(&["SECOND"]);
    test.click_named("SECOND");
    test.assert_shows(&["Read what is missing"]);
}

#[test]
fn a_late_plan_stays_with_its_tailnet() {
    let mut test = form();
    let mut late = None;
    test.window.frame(vec![], &mut |ui, _| late = Some(Job::with_reply(ui)));
    let (job, reply) = late.unwrap();
    let edit = test.screen().draft.edit;
    test.screen().templates.wait(edit, job);
    let first = std::mem::replace(&mut test.profile.id, "p0".into()); // before the other one
    test.answer(version("OTHER", "x1"));
    test.run(None);
    test.answer(list());
    test.run(Some("Templates"));
    test.click_named("FIRST");
    reply(Ok(plan()));
    test.run(None);
    assert!(!test.window.shows("Add to my text") && !test.window.shows("Working it out"));
    assert_eq!(test.screen().draft.text, "OTHER");
    test.profile.id = first;
    test.run(None);
    test.run(Some("Add to my text"));
    let texts: Vec<String> = test.screens.0.values().map(|screen| screen.draft.text.clone()).collect();
    assert_eq!(texts, ["OTHER", ADDED]);
}

#[test]
fn the_templates_fit_into_every_window() {
    let long = "a-long-name-".repeat(20);
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut screen = Screen { view: View::Templates, read: false, ..Screen::default() };
        screen.draft.arrived(serde_json::from_value(version(OLD, "r1")).unwrap());
        let profile = Profile { id: "p1".into(), ..Profile::default() };
        let (mut plan, mut list) = (plan(), list());
        plan["hints"][0]["value"] = json!("value ".repeat(8));
        plan["noted"][0]["text"] = json!("words ".repeat(50));
        plan["noted"][0]["broad"] = json!(["a ".repeat(50)]);
        list["templates"][0]["params"][0]["items"] = json!([long]);
        list["templates"][0]["description"] = json!("words ".repeat(100));
        let names = json!({"tags": [long], "missing": [{"code": "users"}]});
        let answer = move |call: &Call| {
            Some(Ok(match call {
                Call::AdminPolicyNames(_) => names.clone(),
                Call::AdminPolicyTemplates { .. } => list.clone(),
                Call::AdminPolicyPlan(_) => plan.clone(),
                _ => json!({}),
            }))
        };
        std::sync::Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
        let field = Id::unique("policy field");
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            screen.ui(ui, cx, (&profile, field), &mut false);
        };
        let seen = window.walk(&at, &mut draw);
        assert!(seen.iter().any(|text| text == "SECOND"), "{at}: {seen:?}");
        let size = std::mem::replace(&mut window.size, eframe::egui::vec2(536.0, 3000.0));
        window.click_named("FIRST", &mut draw);
        let words = window.i18n.t("ptpl-plan");
        window.click(&words, &mut draw);
        window.size = size;
        let seen = window.walk(&at, &mut draw);
        assert!(seen.contains(&window.i18n.t("ptpl-add")), "{at}: {seen:?}");
    }
}
