//! The visual editor only changes the draft, and only the text that its forms
//! are about.

use serde_json::{Value, json};
use tailsocks_backend::protocol::admin_policy_model::RELAYS;

use super::super::super::nodes::testing::{Window, account};
use super::tests::{OLD, Test, reviewed, version};
use super::*;
use crate::i18n::I18n;

const NEW: &str = "{\n  \"acls\": [], // CHANGED\n}\n";

fn model() -> Value {
    let field = |key: &str, list: bool| json!({"key": key, "list": list, "required": true});
    let rule = |n: usize, src: &str| {
        json!({"path": format!("/acls/{n}"), "line": n + 2, "note": "", "values": [
            {"key": "action", "items": ["accept"]}, {"key": "src", "items": [src]}, {"key": "dst", "items": ["*:22"]}]})
    };
    let mut odd = rule(2, "ODD");
    (odd["issues"], odd["extra"]) = (json!(["legacy_field", "a_new_issue"]), json!(["users"]));
    let mut extra = rule(1, "EXTRA");
    extra["extra"] = json!(["newfield"]);
    json!({
        "forms": [
            {"section": "acls", "rules": true, "others": 4, "items": [rule(0, "FIRST"), extra, odd],
                "fields": [field("action", false), field("src", true), field("dst", true)]},
            {"section": "randomizeClientPort", "single": true, "fields": [{"key": "value", "options": ["true", "false"]}]},
        ],
        "rest": [{"key": "derpMap", "line": 2}, {"key": "new_section", "line": 1}],
    })
}

fn edited(path: &str) -> Value {
    json!({"text": NEW, "path": path, "diff": {
        "risks": [{"code": "ssh_root", "detail": "RISK"}], "added": 1,
        "lines": [{"kind": "added", "new": 2, "text": "ADDEDLINE"}],
    }})
}

/// Opened on this page, with the list of the rules.
fn forms() -> Test {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.answer(model());
    test.run(Some("Forms"));
    let (method, sent) = test.calls().pop().unwrap();
    assert_eq!((method.as_str(), sent), ("admin.policy_model", json!({"profile": "p1", "text": OLD})));
    test
}

#[test]
fn what_the_forms_do_not_know_is_named_and_stays() {
    let mut test = forms();
    test.assert_shows(&[
        "FIRST → *:22",
        "EXTRA → *:22",
        "newfield: …",
        "ODD → *:22",
        "text only",
        "only be changed as text: 4",
        "The forms don't have these sections",
        "derpMap, line 2",
        "new_section, line 1",
    ]);
    test.run(Some("EXTRA → *:22"));
    test.assert_shows(&["These fields stay as they are: newfield", "Change my text"]);
    test.run(Some("Back to the list"));
    test.run(Some("ODD → *:22"));
    test.assert_shows(&["Outdated fields", "a_new_issue", "can only be removed here", "Remove"]);
    assert!(!test.window.shows("Change my text") && !test.window.shows("Move up") && !test.window.shows("Duplicate"));
    test.run(Some("Back to the list"));
    test.run(Some("derpMap, line 2"));
    assert!(test.screen().view == View::Text && test.window.shows("\"acls\""));
    assert!(test.calls().is_empty() && !test.screens.has_changes());
}

#[test]
fn an_edit_is_a_step_of_the_draft_and_saved_the_usual_way() {
    let mut test = forms();
    test.run(Some("FIRST → *:22"));
    test.run(Some("Change my text"));
    assert!(test.calls().is_empty(), "nothing is different");
    test.screen().visual.type_in(1, "SECOND");
    test.answer(edited("/acls/0"));
    test.answer(model());
    test.run(Some("Change my text"));
    let calls = test.calls();
    let values = json!([{"key": "src", "items": ["FIRST", "SECOND"]}]);
    let sent =
        json!({"profile": "p1", "text": OLD, "op": "change", "section": "acls", "path": "/acls/0", "values": values});
    assert_eq!(calls[0], ("admin.policy_edit".to_owned(), sent));
    assert!(
        calls
            .iter()
            .all(|(method, _)| !["admin.policy_review", "admin.preview", "admin.apply"].contains(&method.as_str()))
    );
    assert!(test.screen().draft.text == NEW && test.change.is_none());
    test.assert_shows(&[
        "is not saved",
        "SSH as root without signing in again: RISK",
        "ADDEDLINE",
        "Check the changes",
        "Line 2",
    ]);
    assert!(!test.window.shows("Save…") && test.window.shows("Change my text"), "it is open again");

    // Only with a review of this text and its version, as for any other text.
    test.answer(reviewed("token"));
    test.run(Some("Check the changes"));
    let sent = test.calls().into_iter().find(|(method, _)| method == "admin.policy_review").unwrap().1;
    assert_eq!(sent, json!({"profile": "p1", "text": NEW, "rev": "r1"}));
    test.assert_shows(&["will be lost"]);
    assert!(test.change.is_none());
    test.run(Some("Save…"));
    let change = test.change.take().unwrap();
    assert_eq!((change.action.as_str(), change.value.as_str()), ("policy.save", "token"));

    // The way back ends the review, and the form is about another text now.
    test.answer(model());
    test.run(Some("Undo"));
    assert!(test.screen().draft.text == OLD && !test.window.shows("Save…") && !test.window.shows("ADDEDLINE"));
    test.assert_shows(&["The text has changed. Go back"]);
    test.calls();
    for button in ["Change my text", "Remove", "Move up", "Duplicate"] {
        test.run(Some(button));
    }
    assert!(test.calls().iter().all(|(method, _)| method != "admin.policy_edit"), "its path can be another rule");
}

#[test]
fn a_form_never_replaces_another_version() {
    let mut test = forms();
    test.run(Some("FIRST → *:22"));
    test.answer(edited(""));
    test.answer(model());
    test.run(Some("Remove"));
    let (method, sent) = test.calls().remove(0);
    let want = json!({"profile": "p1", "text": OLD, "op": "remove", "section": "acls", "path": "/acls/0"});
    assert_eq!((method.as_str(), sent), ("admin.policy_edit", want));
    test.assert_shows(&["Add an item"]); // it is closed
    test.answer(json!({"newer": version("THEIRS", "r2")}));
    test.run(Some("Check the changes"));
    test.assert_shows(&["The server has another version now"]);
    assert!(test.screen().draft.to_save().is_none() && !test.window.shows("Save…"));
}

#[test]
fn a_refusal_and_an_error_change_nothing_and_say_why() {
    for (answer, why) in [
        (Ok(json!({"refused": {"code": "shared_line", "detail": "DETAIL"}})), "needs its own line"),
        (Ok(json!({"refused": {"code": "a_new_one", "detail": "DETAIL"}})), "a_new_one"),
        (Ok(json!({"text": NEW})), "would not be a policy"), // its difference is missing
        (Ok(json!({"diff": {}})), "would not be a policy"),
        (Ok(json!({"text": OLD, "diff": {"same": true}})), "changes nothing"),
        (Err(Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() }), "the reason"),
    ] {
        let mut test = forms();
        test.run(Some("FIRST → *:22"));
        test.window.fake.answers.lock().unwrap().push(answer);
        test.run(Some("Duplicate"));
        test.assert_shows(&[why, "Change my text"]);
        assert!(test.screen().draft.text == OLD && !test.screens.has_changes(), "{why}");
        // It is not said of another text.
        test.answer(model());
        test.write("{ }");
        test.run(None);
        assert!(!test.window.shows(why), "{why}");
    }
}

#[test]
fn while_an_edit_is_made_the_text_stays_and_a_late_one_is_refused() {
    let late = |test: &mut Test| {
        let mut late = None;
        test.window.frame(vec![], &mut |ui, _| late = Some(Job::with_reply(ui)));
        let (job, reply) = late.unwrap();
        let edit = test.screen().draft.edit;
        test.screen().visual.wait(edit, job);
        test.run(None);
        reply
    };
    let mut test = forms();
    test.run(Some("FIRST → *:22"));
    let reply = late(&mut test);
    test.assert_shows(&["Changing your text…"]);
    for button in ["Change my text", "Remove", "Refresh"] {
        test.run(Some(button));
    }
    assert!(test.calls().is_empty() && test.screen().is_busy());
    test.answer(model());
    reply(Ok(edited("")));
    test.run(None);
    assert!(test.screen().draft.text == NEW && !test.screen().is_busy());

    // The text has changed all the same.
    let mut test = forms();
    let reply = late(&mut test);
    test.answer(model());
    test.write("MINE");
    reply(Ok(edited("")));
    test.run(None);
    assert_eq!(test.screen().draft.text, "MINE");
    test.assert_shows(&["has changed meanwhile"]);

    // Another tailnet is shown now.
    let mut test = forms();
    let reply = late(&mut test);
    let first = std::mem::replace(&mut test.profile.id, "p0".into()); // before the other one
    test.answer(version("OTHER", "x1"));
    reply(Ok(edited("")));
    test.run(None);
    assert!(test.screen().draft.text == "OTHER" && !test.screens.0.values().any(|screen| screen.draft.is_changed()));
    test.profile.id = first;
    test.answer(model());
    test.run(None);
    let texts: Vec<String> = test.screens.0.values().map(|screen| screen.draft.text.clone()).collect();
    assert_eq!(texts, ["OTHER", NEW]);
}

#[test]
fn an_unclear_text_is_only_changed_as_text() {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    let mut unclear = model();
    unclear["unclear"] = json!(["ACLs"]);
    test.answer(unclear);
    test.run(Some("Forms"));
    test.assert_shows(&["twice or misspelled: ACLs", "FIRST → *:22"]);
    test.run(Some("Add an item"));
    assert!(!test.window.shows("Add to my text"), "every edit would be refused");
    test.answer(json!({"issue": {"kind": "missing_comma", "line": 2, "column": 1}}));
    test.write("{");
    test.run(None);
    test.assert_shows(&["First correct the text", "Line 2: A comma is missing"]);
    assert!(!test.window.shows("FIRST"));
}

#[test]
fn the_forms_fit_into_every_window() {
    let long = "a-long-name-".repeat(20);
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut screen = Screen { view: View::Forms, read: false, ..Screen::default() };
        screen.draft.arrived(serde_json::from_value(version(OLD, "r1")).unwrap());
        let profile = Profile { id: "p1".into(), ..Profile::default() };
        let mut model = model();
        model["unclear"] = json!([]);
        model["forms"][0]["items"][0]["values"][1]["items"] = json!([long]);
        model["forms"][0]["items"][0]["extra"] = json!([long]);
        model["forms"][0]["items"][0]["uses"] = json!(7);
        model["rest"][0]["key"] = json!(long);
        let words = long.clone();
        let answer = move |call: &Call| {
            Some(Ok(match call {
                Call::AdminPolicyModel(_) => model.clone(),
                Call::AdminPolicyCovers { .. } => {
                    let names = [words.as_str(); 3];
                    json!({"sides": [{"key": "src", "count": 70, "names": names, "unresolved": names, "more": 9}],
                        "conditions": names, "missing": [{"code": "users"}]})
                }
                Call::AdminPolicyEdit(_) => {
                    json!({"refused": {"code": "ambiguous", "detail": "detail ".repeat(30)}})
                }
                _ => json!({}),
            }))
        };
        std::sync::Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
        let field = Id::unique("policy field");
        let seen = window.walk(&at, &mut |ui, cx| _ = screen.ui(ui, cx, (&profile, field), &mut false));
        assert!(seen.contains(&window.i18n.t("prules-rest")), "{at}: {seen:?}");
        screen.visual.open_first(screen.draft.edit);
        let size = std::mem::replace(&mut window.size, eframe::egui::vec2(536.0, 3000.0));
        let words = window.i18n.t("prules-duplicate");
        window.click(&words, &mut |ui, cx| _ = screen.ui(ui, cx, (&profile, field), &mut false));
        window.size = size;
        let seen = window.walk(&at, &mut |ui, cx| _ = screen.ui(ui, cx, (&profile, field), &mut false));
        assert!(seen.contains(&window.i18n.t("prules-remove")), "{at}: {seen:?}");
        assert!(seen.iter().any(|text| text.starts_with(&window.i18n.t("prules-refused-ambiguous")[..20])), "{at}");
    }
}

#[test]
fn a_rule_says_which_devices_it_names_and_what_is_not_known() {
    let mut test = forms();
    *test.covers.lock().unwrap() = Ok(json!({
        "sides": [{"key": "src", "count": 12, "names": ["NAS", "PC"], "unresolved": ["autogroup:admin"], "more": 3},
            {"key": "dst", "count": 1, "names": ["WEB"]}],
        "conditions": ["srcPosture"], "missing": [{"code": "users", "detail": "REASON"}],
    }));
    test.run(Some("FIRST → *:22"));
    test.assert_shows(&[
        "devices: at least 12",
        "NAS, PC, and 10 more",
        "which other devices these stand for: autogroup:admin, and 3 more",
        "devices: 1",
        "WEB",
        "can be fewer, because this matters too: srcPosture",
        "Users: REASON",
    ]);
    assert!(test.calls().is_empty());
    let asked = json!({"profile": "p1", "text": OLD, "path": "/acls/0"});
    assert_eq!(*test.covered.borrow(), [asked]);
    test.run(None);
    test.calls();
    assert_eq!(test.covered.borrow().len(), 1, "it is asked once");

    // Another rule, and what is said is only about that one.
    *test.covers.lock().unwrap() = Ok(json!({"unknown": true}));
    test.run(Some("Back to the list"));
    test.run(Some("EXTRA → *:22"));
    test.assert_shows(&["It is unknown which devices these are"]);
    assert!(!test.window.shows("WEB") && !test.window.shows("devices: "));

    // An error is no number, and neither is an answer without any side.
    for (answer, why) in [
        (Err(Error { reason_code: String::new(), code: "failed".into(), message: "THEREASON".into() }), "THEREASON"),
        (Ok(json!({})), "It is unknown which devices these are"),
    ] {
        let mut test = forms();
        *test.covers.lock().unwrap() = answer;
        test.run(Some("FIRST → *:22"));
        test.assert_shows(&[why]);
        assert!(!test.window.shows("devices: "));
        // Not for another text, whose rule can be another one.
        test.answer(model());
        test.write("{ }");
        test.run(None);
        assert!(!test.window.shows("Devices this rule names"));
    }
}

#[test]
fn a_test_from_a_rule_is_a_step_of_the_draft() {
    let mut test = forms();
    test.run(Some("FIRST → *:22"));
    test.answer(edited("/tests/0"));
    let mut with = model();
    with["forms"].as_array_mut().unwrap().push(json!({
        "section": "tests", "rules": true, "fields": [{"key": "src", "required": true}],
        "items": [{"path": "/tests/0", "line": 5, "values": [{"key": "src", "items": ["TESTSOURCE"]}]}],
    }));
    test.answer(with);
    test.run(Some("Add a test for this rule"));
    let (method, sent) = test.calls().remove(0);
    let want = json!({"profile": "p1", "text": OLD, "op": "test", "section": "acls", "path": "/acls/0"});
    assert_eq!((method.as_str(), sent), ("admin.policy_edit", want));
    // The new test is open, and there is no test of a test.
    test.assert_shows(&["TESTSOURCE", "ADDEDLINE", "Check the changes", "is not saved"]);
    assert!(!test.window.shows("Add a test for this rule") && !test.window.shows("Save…"));
    assert!(test.screen().draft.text == NEW && test.change.is_none());
    test.answer(model());
    test.run(Some("Undo"));
    assert_eq!(test.screen().draft.text, OLD);

    let mut test = forms();
    test.run(Some("FIRST → *:22"));
    test.answer(json!({"refused": {"code": "untestable", "detail": "srcPosture"}}));
    test.run(Some("Add a test for this rule"));
    test.assert_shows(&["can't check exactly what this rule allows: srcPosture"]);
    assert!(!test.screens.has_changes());
}

fn postures(conditions: &[&str]) -> Value {
    json!({"forms": [{
        "section": "postures", "named": true, "prefix": "posture:", "fields": [{"key": "values", "list": true, "required": true}],
        "items": [{"path": "/postures/posture:a", "line": 2, "name": "posture:a", "extra": ["onFailure"],
            "values": [{"key": "values", "items": conditions}]}],
    }]})
}

#[test]
fn a_condition_of_a_posture_is_changed_in_parts_and_the_others_stay() {
    let (odd, known, custom) = ("node:os == 'a' || x", "node:tsAutoUpdate == true", "custom:n >= 5");
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.answer(postures(&[odd, known, custom]));
    test.run(Some("Forms"));
    test.run(Some("posture:a"));
    test.assert_shows(&[
        odd,
        "Operating system. This condition can only be changed as text",
        known,
        "Automatic updates",
        "Custom attribute",
        "These fields stay as they are: onFailure",
        "Something is missing",
    ]);
    test.calls();
    test.run(Some("Change my text"));
    assert!(test.calls().is_empty(), "nothing is different");
    test.click_named(&format!("Edit in parts: {custom}"));
    test.assert_shows(&["Change the condition", "Replace the condition", "Set through the API"]);
    test.run(Some("Don't change it"));
    test.run(Some("Change my text"));
    assert!(test.calls().is_empty(), "looking at the parts changes nothing");
    test.click_named(&format!("Edit in parts: {custom}"));
    test.screen().visual.parts().type_value("7");
    test.run(None);
    test.assert_shows(&["custom:n >= 7"]);
    test.run(Some("Replace the condition"));
    test.assert_shows(&["custom:n >= 7", "New condition in parts"]);
    assert!(test.calls().is_empty() && !test.screens.has_changes(), "it is only in the form");
    test.answer(json!({"refused": {"code": "failed"}}));
    test.run(Some("Change my text"));
    let (method, sent) = test.calls().remove(0);
    let values = json!([{"key": "values", "items": [odd, known, "custom:n >= 7"]}]);
    let want = json!({"profile": "p1", "text": OLD, "op": "change", "section": "postures",
        "path": "/postures/posture:a", "values": values});
    assert_eq!((method.as_str(), sent), ("admin.policy_edit", want));
}

#[test]
fn the_parts_of_a_condition_fit_into_every_window() {
    let long = "custom:a == 'VALUE'".replace("VALUE", &"a-long-value-".repeat(20));
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut screen = Screen { view: View::Forms, read: false, ..Screen::default() };
        screen.draft.arrived(serde_json::from_value(version(OLD, "r1")).unwrap());
        let profile = Profile { id: "p1".into(), ..Profile::default() };
        let model = postures(&["node:os == 'a' || x", &long, "ip:publicAddress IN ['203.0.113.0/24']"]);
        let answer = move |call: &Call| {
            Some(Ok(if matches!(call, Call::AdminPolicyModel(_)) { model.clone() } else { json!({}) }))
        };
        std::sync::Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
        let field = Id::unique("policy field");
        window.settle(&mut |ui, cx| _ = screen.ui(ui, cx, (&profile, field), &mut false));
        screen.visual.open_first(screen.draft.edit);
        // A field only shows a part of a long value, but the list fits.
        for condition in ["ip:publicAddress IN ['203.0.113.0/24']", "falcon:ztaScore IN [1, 2]", "custom:a IS SET"] {
            screen.visual.parts().open(condition);
            let seen = window.walk(&at, &mut |ui, cx| _ = screen.ui(ui, cx, (&profile, field), &mut false));
            assert!(seen.contains(&window.i18n.t("pposture-replace")), "{at}: {seen:?}");
        }
    }
}

/// The grants are also in the usual form, with the same paths.
fn relays() -> Value {
    let rule = |n: usize, src: &str, also: &[&str]| {
        json!({"path": format!("/grants/{n}"), "line": n + 2, "also": also, "values": [
            {"key": "src", "items": [src]}, {"key": "dst", "items": ["tag:relay"]}]})
    };
    let form = |section: &str, items: Value| {
        let field = |key: &str| json!({"key": key, "list": true, "required": true});
        json!({"section": section, "rules": section == "grants", "fields": [field("src"), field("dst")], "items": items})
    };
    json!({"forms": [
        form(RELAYS, json!([rule(0, "ONLY", &[]), rule(1, "MIXED", &["ip", "OTHERCAP"])])),
        form("grants", json!([rule(0, "ONLY", &[]), rule(1, "MIXED", &[]), rule(2, "NEW", &[])])),
    ]})
}

#[test]
fn peer_relays_say_what_can_go_wrong_and_keep_the_rest_of_a_grant() {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.answer(relays());
    test.run(Some("Forms"));
    test.assert_shows(&[
        "Peer relays are devices",
        "set --relay-server-port",
        "can become slower or lose their connection",
    ]);
    *test.covers.lock().unwrap() = Ok(json!({
        "sides": [{"key": "dst", "count": 1, "names": ["PHONE"]}], "out_more": 4, "broad": ["BROAD"],
        "out": [{"code": "cannot_relay", "detail": "PHONE"}, {"code": "a_new_reason", "detail": "OTHER"}],
    }));
    test.run(Some("ONLY → tag:relay"));
    test.assert_shows(&[
        "Who can use the relays",
        "Relays, devices: 1",
        "PHONE: phones and TVs can't be relays",
        "a_new_reason",
        "More devices that take no part: 4",
        "too many devices: BROAD",
        "its own setting",
        "Change my text",
        "Remove",
    ]);
    for button in ["Give the relays their own grant", "Remove only the relays", "Duplicate", "Move up", "Add a test"] {
        assert!(!test.window.shows(button), "{button}");
    }

    test.run(Some("Back to the list"));
    test.run(Some("MIXED → tag:relay"));
    test.assert_shows(&["This grant also has: ip, OTHERCAP", "under “Grants”"]);
    assert!(!test.window.shows("Change my text") && !test.window.shows("Add a comment"));
    test.calls();
    for (button, op) in [("Give the relays their own grant", "split"), ("Remove only the relays", "remove")] {
        test.answer(json!({"refused": {"code": "ambiguous", "detail": "srcPosture"}}));
        test.run(Some(button));
        let (method, sent) = test.calls().remove(0);
        let want = json!({"profile": "p1", "text": OLD, "op": op, "section": "grants/relay", "path": "/grants/1"});
        assert_eq!((method.as_str(), sent), ("admin.policy_edit", want));
        test.assert_shows(&["srcPosture"]);
        assert!(!test.screens.has_changes());
    }

    // The new grant opens in this form, and not in the one of all grants.
    test.answer(edited("/grants/0"));
    test.answer(relays());
    test.run(Some("Give the relays their own grant"));
    test.assert_shows(&["Who can use the relays", "ADDEDLINE", "is not saved", "Check the changes"]);
    assert!(test.change.is_none() && !test.window.shows("Save…"));
}

#[test]
fn the_form_of_peer_relays_fits_into_every_window() {
    let long = "a-long-name-".repeat(20);
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut screen = Screen { view: View::Forms, read: false, ..Screen::default() };
        screen.draft.arrived(serde_json::from_value(version(OLD, "r1")).unwrap());
        let profile = Profile { id: "p1".into(), ..Profile::default() };
        let mut model = relays();
        model["forms"][0]["items"][0]["also"] = json!([long, long]);
        let name = long.clone();
        let answer = move |call: &Call| {
            Some(Ok(match call {
                Call::AdminPolicyModel(_) => model.clone(),
                Call::AdminPolicyCovers { .. } => {
                    let all: Vec<Value> = ["cannot_relay", "too_old", "shared"]
                        .iter()
                        .map(|code| json!({"code": code, "detail": name}))
                        .collect();
                    json!({"sides": [{"key": "src", "count": 1, "names": [name]}, {"key": "dst", "count": 1}],
                        "out": all, "out_more": 5, "broad": [name]})
                }
                _ => json!({}),
            }))
        };
        std::sync::Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
        let field = Id::unique("policy field");
        let seen = window.walk(&at, &mut |ui, cx| _ = screen.ui(ui, cx, (&profile, field), &mut false));
        assert!(seen.contains(&window.i18n.t("prelay-cut-off")), "{at}: {seen:?}");
        screen.visual.open_first(screen.draft.edit);
        let seen = window.walk(&at, &mut |ui, cx| _ = screen.ui(ui, cx, (&profile, field), &mut false));
        for id in ["prelay-split", "prelay-remove", "prelay-clients"] {
            assert!(seen.contains(&window.i18n.t(id)), "{at}: {id}: {seen:?}");
        }
    }
}

/// A template is only opened. Its own page shows what it would add, as always.
#[test]
fn a_suggested_template_only_opens_its_page() {
    let templates = json!({"templates": [
        {"id": "t1", "category": "access", "title": "ONE", "description": ""},
        {"id": "t2", "category": "access", "title": "TWO", "description": "", "params": [
            {"id": "who", "kind": "tag", "label": "PARAMETER"}]},
    ]});
    let mut with = model();
    with["forms"][0]["suggested"] = json!([
        {"id": "t1", "before": true, "title": "FIRSTLINK", "russian": "Первая"},
        {"id": "t2", "title": "SECONDLINK", "russian": "Вторая"},
        {"id": "gone", "title": "GONELINK", "russian": "Нет"},
    ]);
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.answer(with);
    test.run(Some("Forms"));
    let place = |text: &str| test.window.place(text).y;
    assert!(place("FIRSTLINK") < place("FIRST → *:22") && place("FIRST → *:22") < place("SECONDLINK"));
    test.calls();
    test.answer(templates);
    test.click_named("SECONDLINK");
    test.assert_shows(&["TWO", "PARAMETER", "Show what it adds"]);
    let methods: Vec<String> = test.calls().into_iter().map(|(method, _)| method).collect();
    assert_eq!(methods, ["admin.policy_templates"]);
    assert!(test.screen().draft.text == OLD && !test.screens.has_changes());

    // One that is not there any more leads to the list.
    test.run(Some("Forms"));
    test.click_named("GONELINK");
    test.assert_shows(&["ONE", "TWO", "doesn't have this template"]);
    assert!(!test.window.shows("PARAMETER") && test.calls().is_empty() && !test.screens.has_changes());
}

#[test]
fn every_code_has_a_text() {
    use super::words::tests::codes;
    let go = include_str!("../../../../../../go/internal/admin/policymodel.go");
    let between = |start: &'static str| {
        go.split(start).skip(1).filter_map(|rest| rest.split('"').next()).filter(|key| !key.is_empty())
    };
    let mut fields: Vec<&str> =
        between("listField(\"").chain(between("oneField(\"")).chain(between("{key: \"")).collect();
    fields.extend(["values", "value"]);
    let mut shapes = codes(include_str!("../../../../../../go/internal/policy/model.go"), "Shape");
    let mut refused = codes(include_str!("../../../../../../go/internal/policy/source.go"), "EditCode");
    refused.extend(["missing", "outdated", "untestable", "mixed"]);
    shapes.dedup();
    assert!(fields.len() >= 20 && shapes.len() == 6 && refused.len() == 12, "{fields:?} {shapes:?} {refused:?}");
    // As the keys of the policy, see `forms` there.
    let sections = [
        "acls",
        "grants",
        "ssh",
        "autoApprovers-routes",
        "autoApprovers-exitNode",
        "autoApprovers-services",
        "tests",
        "sshTests",
        "groups",
        "tagOwners",
        "hosts",
        "ipsets",
        "nodeAttrs",
        "postures",
        "grants-relay",
        "derpMap",
        "defaultSrcPosture",
        "randomizeClientPort",
        "disableIPv4",
        "OneCGNATRoute",
    ];
    for language in ["en", "ru"] {
        let i18n = I18n::new(Some(language));
        for (prefix, all) in [
            ("prules-field", fields.as_slice()),
            ("prules-issue", shapes.as_slice()),
            ("prules-refused", refused.as_slice()),
            ("prules-section", &sections),
        ] {
            for code in all {
                assert!(i18n.has(&format!("{prefix}-{}", code.replace('_', "-"))), "{language}: {prefix} {code}");
            }
        }
    }
}
