//! What the server says about this computer, before and after a save.

use serde_json::{Value, json};

use super::super::super::nodes::testing::{Window, account};
use super::tests::{OLD, Test, reviewed, version};
use super::*;

const MANY: &str = "a-very-long-name-";

/// With every kind of question.
fn answers() -> Value {
    json!({
        "result": "lost", "reasons": [{"code": "limit", "detail": "4"}, {"code": "a_new_reason", "detail": "WHY"}],
        "asks": [
            {"account": "Home", "ask": "ipport", "for": "100.64.0.1:22", "result": "lost",
                "lost": {"devices": [{"name": "LOSTDEVICE", "ports": "22", "both": "80"}], "words": ["LOSTWORD"],
                    "wildcard": "443", "more": 7},
                "gained": {"devices": [{"name": "NEWDEVICE", "ports": "8080"}]}},
            {"account": "Home", "ask": "user", "for": "me@example.com", "result": "same", "rewritten": true},
            {"account": "Work", "ask": "user", "result": "unknown", "error": "REASON"},
            {"account": "Work", "ask": "a_new_question", "for": "x", "result": "a_new_result"},
            {"account": "Work", "ask": "ipport", "for": "100.64.0.9:22", "result": "absent"},
        ],
    })
}

fn with(server: Value) -> Value {
    let mut review = reviewed("token");
    review["server"] = server;
    review
}

fn check(review: Value) -> Test {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.write("{}\n");
    test.run(None);
    test.answer(review);
    test.run(Some("Check the changes"));
    test
}

#[test]
fn the_server_and_the_text_are_both_shown() {
    let test = check(with(answers()));
    test.assert_shows(&[
        // This is what TailSocks works out from the text.
        "This computer loses connections that work now",
        "Home · Port on this computer: 22: will be lost",
        "What the server says about this computer",
        "something that is allowed now would be lost",
        "This many were not asked: 4",
        "a_new_reason",
        "Home · Who can reach 100.64.0.1:22: something is lost",
        "Would be lost: LOSTDEVICE, ports 22 (no difference for ports 80)",
        "Would be lost: LOSTWORD",
        "Would be lost: “*” for ports 443",
        "Would be lost: more entries that are not listed: 7",
        "Would be new: NEWDEVICE, ports 8080",
        "Home · What me@example.com can reach: no difference",
        "mean the same",
        "Work · What this computer can reach: unknown",
        "REASON",
        "a_new_question",
        "Work · Who can reach 100.64.0.9:22: unknown",
    ]);
    let place = |text: &str| test.window.place(text).y;
    assert!(place("Access to this computer and from it") < place("What the server says about this computer"));
    assert!(place("What the server says about this computer") < place("Save…"));

    // A good answer of the server takes away nothing of the other one.
    let good = json!({"result": "same", "asks": [{"account": "Home", "ask": "user", "for": "x", "result": "same"}]});
    let test = check(with(good));
    test.assert_shows(&["This computer loses connections that work now", "answers to these questions don't change"]);
    // No answer is unknown.
    for (server, text) in [
        (Value::Null, "was not asked who can reach this computer"),
        (json!({"result": "same"}), "unknown whether something would be lost"),
        (json!({"result": "unknown", "reasons": [{"code": "unsupported"}]}), "Headscale can't answer this"),
    ] {
        let test = check(with(server));
        test.assert_shows(&["This computer loses connections that work now", text]);
        assert!(!test.window.shows("answers to these questions don't change"));
    }
}

#[test]
fn the_page_says_first_what_is_sent() {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.write("{}\n");
    test.run(None);
    test.assert_shows(&[
        "This sends the text to the server",
        "whole current policy is sent as well",
        "user's login and its address with the ports 22 and 443",
    ]);
    assert!(test.calls().iter().all(|(method, _)| ["admin.policy", "admin.policy_lint"].contains(&method.as_str())));
    (test.profile.kind, test.screens) = ("headscale".into(), Screens::default());
    test.answer(version(OLD, "r1"));
    test.run(None);
    test.write("{}\n");
    test.run(None);
    test.assert_shows(&["Headscale can't say who can reach this computer"]);
    assert!(!test.window.shows("user's login"));

    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.run(Some("Who can reach whom"));
    test.assert_shows(&[
        "The whole text goes to the server",
        "The login, or the address and port you ask about, is also sent",
        "the owner's login or the device's address",
    ]);
}

/// Saved, and the page has read the new version.
fn saved(after: Result<Value, Error>) -> Test {
    let mut test = check(with(answers()));
    test.run(Some("Save…"));
    test.calls();
    test.screens.refresh();
    test.screens.saved("p1");
    test.window.fake.answers.lock().unwrap().clear();
    test.answer(version("{}\n", "r2"));
    test.window.fake.answers.lock().unwrap().push(after);
    test.run(None);
    test
}

fn asked(test: &Test) -> Vec<Value> {
    test.calls().into_iter().filter(|(method, _)| method == "admin.policy_after").map(|(_, params)| params).collect()
}

#[test]
fn only_a_save_that_is_done_is_checked_after_it() {
    // Without a click on the button, or without a save that is done.
    for (click, done) in [(false, true), (true, false)] {
        let mut test = check(with(answers()));
        if click {
            test.run(Some("Save…"));
        }
        test.answer(version("{}\n", "r2"));
        test.screens.refresh();
        if done {
            test.screens.saved("p1");
        }
        test.run(None);
        assert!(asked(&test).is_empty() && !test.window.shows("Check after the save"), "{click} {done}");
    }
    // Or of another profile.
    let mut test = check(with(answers()));
    test.run(Some("Save…"));
    test.screens.saved("p2");
    test.run(None);
    assert!(asked(&test).is_empty());
}

#[test]
fn the_check_after_a_save_is_about_that_version_only() {
    let mut after = answers();
    after["rev"] = json!("r2");
    let mut test = saved(Ok(after.clone()));
    assert_eq!(asked(&test), [json!({"profile": "p1", "review": "token"})]);
    test.assert_shows(&[
        "Check after the save",
        "something that was expected is not allowed",
        "Expected, but not there: LOSTDEVICE",
        "Not expected, but there: NEWDEVICE",
        "The policy was saved",
    ]);
    // What was said before the save is gone.
    assert!(!test.window.shows("Would be lost") && !test.window.shows("Save…"));
    test.run(None);
    assert!(asked(&test).is_empty(), "it is asked once");

    // Nothing of it is taken for another version, and for nothing after a
    // change of the profile.
    test.answer(version("OTHER", "r3"));
    test.run(Some("Refresh"));
    test.assert_shows(&["its result no longer applies", "The policy was saved"]);
    assert!(!test.window.shows("LOSTDEVICE") && asked(&test).is_empty());
    after["rev"] = json!("r1");
    let test = saved(Ok(after));
    test.assert_shows(&["its result no longer applies"]);
    assert!(!test.window.shows("LOSTDEVICE"));

    // It does not stay for the next text.
    let mut test = saved(Ok(answers()));
    test.assert_shows(&["Expected, but not there"]);
    test.write("{  }\n");
    test.run(None);
    test.answer(with(answers()));
    test.run(Some("Check the changes"));
    assert!(!test.window.shows("Check after the save"));
}

#[test]
fn a_failed_check_after_the_save_says_that_it_was_saved() {
    let reason = Error { reason_code: String::new(), code: "admin_no_answer".into(), message: "REASON".into() };
    for after in
        [Err(reason), Ok(json!({"result": "unknown", "reasons": [{"code": "way", "detail": "REASON"}]})), Ok(json!(7))]
    {
        let shown = after.as_ref().is_ok_and(Value::is_number);
        let mut test = saved(after);
        test.assert_shows(&["unknown whether access is as expected", "The policy was saved"]);
        assert!(shown || test.window.shows("REASON"));
        assert!(!test.window.shows("are as expected"));
        test.run(None);
        let calls = test.calls();
        let only = ["admin.policy", "admin.policy_lint", "admin.policy_after"];
        assert!(calls.iter().all(|(method, _)| only.contains(&method.as_str())));
        assert_eq!(calls.iter().filter(|(method, _)| method == "admin.policy_after").count(), 1);
        assert!(test.change.is_some_and(|change| change.value == "token"), "there is no second change");
    }
}

#[test]
fn it_fits_into_every_window() {
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut server = answers();
        server["asks"][0]["lost"]["devices"][0]["name"] = json!(MANY.repeat(20));
        server["asks"][1]["for"] = json!(MANY.repeat(20));
        *window.fake.answers.lock().unwrap() = vec![Ok(version(OLD, "r1"))];
        let (mut screens, profile) = (Screens::default(), Profile { id: "p1".into(), ..Profile::default() });
        window.settle(&mut |ui, cx| _ = screens.ui(ui, cx, &profile, &mut false));
        let screen = screens.0.values_mut().next().unwrap();
        screen.draft.text = "{}".into();
        screen.draft.edited();
        screen.draft.reviewed(serde_json::from_value(with(server.clone())).unwrap());
        screen.after = server::After::Got(Ok(serde_json::from_value(server).unwrap()));
        let save = window.i18n.t("policy-save");
        let seen = window.walk(&at, &mut |ui, cx| _ = screens.ui(ui, cx, &profile, &mut false));
        for text in [save, window.i18n.t("pserver-title"), window.i18n.t("pserver-after-title")] {
            assert!(seen.contains(&text), "{at}: {text}: {seen:?}");
        }
    }
}
