//! The DERP regions only change the draft, and an exclusion needs a yes.

use serde_json::{Value, json};

use super::super::super::nodes::testing::{Window, account};
use super::tests::{OLD, Test, reviewed, version};
use super::*;

const NEW: &str = "{\n  \"acls\": [], // CHANGED\n}\n";

fn model() -> Value {
    json!({"forms": [{"section": "derpMap", "fields": []}, {"section": "acls", "rules": true, "fields": []}]})
}

fn regions() -> Value {
    json!({
        "line": 3, "account": "Home",
        "regions": [
            {"id": "4", "code": "fra", "name": "Frankfurt", "servers": 5, "known": true, "left": "own",
                "homes": ["FIRSTHOME", "SECONDHOME"], "homes_more": 7},
            {"id": "1", "code": "nyc", "servers": 2, "known": true},
            {"id": "2", "name": "LASTONE", "servers": 2, "known": true, "left": "none"},
            {"id": "28", "excluded": true, "line": 5},
        ],
        "own": [{"id": "900", "name": "OWNREGION", "known": true, "servers": 1, "line": 6}, {"id": "901", "odd": true, "line": 7}],
    })
}

/// Opened on this page.
fn derp(regions: Value) -> Test {
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.answer(model());
    test.answer(regions);
    test.run(Some("Forms"));
    let calls = test.calls();
    let sent = json!({"profile": "p1", "text": OLD});
    assert!(calls.contains(&("admin.policy_derp".to_owned(), sent)), "{calls:?}");
    test
}

fn edited() -> Value {
    json!({"text": NEW, "diff": {"added": 1, "lines": [{"kind": "added", "new": 2, "text": "ADDEDLINE"}]}})
}

#[test]
fn an_exclusion_names_its_risks_and_only_changes_the_text() {
    let mut test = derp(regions());
    test.assert_shows(&[
        "they can lose their connection",
        "come from “Home”",
        "only sees some devices",
        "Frankfurt (fra, 4)",
        "Used · servers: 5 · home region of visible devices: 9",
        "nyc (1)",
        "LASTONE (2)",
        "The last known one",
        "Region 28",
        "Excluded · its name is unknown",
        "OWNREGION (900)",
        "Region 901",
        "something else, not a region",
    ]);
    test.click_named("Exclude: Frankfurt (fra, 4)");
    test.assert_shows(&[
        "Exclude Frankfurt (fra, 4)?",
        "visible devices: 9",
        "FIRSTHOME",
        "and more: 7",
        "Only regions from the text are left",
        "doesn't see can use this region",
        "Before you save it, there is a separate question",
    ]);
    test.run(Some("Cancel"));
    assert!(test.calls().is_empty() && !test.window.shows("FIRSTHOME") && !test.screens.has_changes());

    // Also one without known home devices, as there can be others.
    test.click_named("Exclude: nyc (1)");
    test.assert_shows(&["Exclude nyc (1)?", "doesn't see can use this region"]);
    assert!(!test.window.shows("visible devices: 0") && test.calls().is_empty());
    test.answer(edited());
    test.answer(model());
    test.answer(regions());
    test.run(Some("Exclude in my text"));
    let (method, sent) = test.calls().remove(0);
    let want = json!({"profile": "p1", "text": OLD, "id": "1", "exclude": true});
    assert_eq!((method.as_str(), sent), ("admin.policy_region", want));
    assert!(test.screen().draft.text == NEW && test.change.is_none());
    test.assert_shows(&["is not saved", "ADDEDLINE", "Check the changes", "Frankfurt (fra, 4)"]);
    assert!(!test.window.shows("Save…") && !test.window.shows("Exclude nyc"));

    // It is saved like any other text, and can be undone before that.
    test.answer(reviewed("token"));
    test.run(Some("Check the changes"));
    test.assert_shows(&["Save…"]);
    test.answer(model());
    test.answer(regions());
    test.run(Some("Undo"));
    assert!(test.screen().draft.text == OLD && !test.window.shows("Save…"));
}

#[test]
fn the_last_region_stays_and_one_can_be_used_again_at_once() {
    let mut test = derp(regions());
    test.click_named("Exclude: LASTONE (2)");
    assert!(!test.window.shows("Exclude LASTONE") && test.calls().is_empty());
    test.answer(json!({"refused": {"code": "last_region", "detail": "2"}}));
    test.click_named("Use again: Region 28");
    let (method, sent) = test.calls().remove(0);
    assert_eq!((method.as_str(), sent), ("admin.policy_region", json!({"profile": "p1", "text": OLD, "id": "28"})));
    test.assert_shows(&["No other known region would be left: 2"]);
    assert!(!test.screens.has_changes());
    test.click_named("Show the text: OWNREGION (900)");
    assert!(test.screen().view == View::Text);
}

#[test]
fn what_is_not_known_can_not_be_excluded() {
    let only = json!([{"id": "28", "excluded": true, "line": 5}]);
    for (code, text) in [
        ("account", "need a connected account"),
        ("devices", "couldn't be read"),
        ("version", "unknown which regions"),
        ("a_new_one", "a_new_one"),
    ] {
        let mut test = derp(json!({"why": {"code": code, "detail": "REASON"}, "regions": only}));
        test.assert_shows(&[text, "REASON", "Excluded in the text", "Region 28"]);
        assert!(!test.window.shows("come from") && !test.window.shows("No known region has servers"), "{code}");
        test.answer(edited());
        test.answer(model());
        test.answer(json!({}));
        test.click_named("Use again: Region 28");
        assert_eq!(test.calls().remove(0).0, "admin.policy_region", "{code}");
    }
    let why = json!({"code": "headscale"});
    for (answer, text) in [
        (json!({"why": why, "regions": only}), "Headscale uses the regions from its own configuration"),
        (json!({"lock": "spelling", "regions": only}), "should be spelled"),
        (json!({"lock": "a_new_lock", "regions": only}), "a_new_lock"),
    ] {
        let mut test = derp(answer);
        test.assert_shows(&[text, "Region 28"]);
        test.click_named("Use again: Region 28");
        assert!(test.calls().is_empty(), "{text}");
    }
    derp(json!({"omit": true, "own": [{"id": "900"}]}))
        .assert_shows(&["OmitDefaultRegions is on", "No known region has servers"]);

    // An error is no list of regions, and nothing is said about another text.
    let mut test = Test::new(vec![Ok(version(OLD, "r1"))]);
    test.answer(model());
    let reason = Error { reason_code: String::new(), code: "failed".into(), message: "THEREASON".into() };
    test.window.fake.answers.lock().unwrap().push(Err(reason));
    test.run(Some("Forms"));
    test.assert_shows(&["THEREASON"]);
    assert!(!test.window.shows("No known region has servers"));

    let mut test = derp(regions());
    test.click_named("Exclude: nyc (1)");
    test.answer(model());
    test.answer(regions());
    test.write("{ }");
    test.run(None);
    assert!(!test.window.shows("Exclude nyc (1)?"), "that question was about another text");
}

#[test]
fn the_regions_fit_into_every_window() {
    let long = "a-long-name-".repeat(20);
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut screen = Screen { view: View::Forms, read: false, ..Screen::default() };
        screen.draft.arrived(serde_json::from_value(version(OLD, "r1")).unwrap());
        let profile = Profile { id: "p1".into(), ..Profile::default() };
        let mut all = regions();
        (all["account"], all["lock"]) = (json!(long), json!("unclear"));
        all["regions"][0]["name"] = json!(long);
        all["own"][0]["name"] = json!(long);
        all["regions"][0]["homes"] = json!(vec![long.clone(); 10]);
        let answer = move |call: &Call| {
            Some(Ok(match call {
                Call::AdminPolicyModel(_) => model(),
                Call::AdminPolicyDerp(_) => all.clone(),
                _ => json!({}),
            }))
        };
        std::sync::Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(answer));
        let field = Id::unique("policy field");
        let seen = window.walk(&at, &mut |ui, cx| _ = screen.ui(ui, cx, (&profile, field), &mut false));
        for id in ["pderp-cut-off", "pderp-own", "pderp-show"] {
            assert!(seen.contains(&window.i18n.t(id)), "{at}: {id}: {seen:?}");
        }
        screen
            .visual
            .ask_about_region(screen.draft.edit, serde_json::from_value(regions()["regions"][0].clone()).unwrap());
        window.settle(&mut |ui, cx| _ = screen.ui(ui, cx, (&profile, field), &mut false));
        for id in ["app-cancel", "pderp-yes"] {
            let place = window.place(&window.i18n.t(id));
            assert!(place.y < window.size.y && place.x < window.size.x, "{at}: {id} at {place:?}");
        }
    }
}
