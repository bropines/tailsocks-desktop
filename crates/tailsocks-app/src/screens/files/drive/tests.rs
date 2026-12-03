use std::path::PathBuf;

use serde_json::json;
use tailsocks_backend::protocol::{DownloadState, Drive, Taildrop};

use super::super::super::nodes::testing::{Window, account};
use super::*;
use crate::system::Picked;

fn with_drive(downloads: Vec<DriveDownload>) -> Account {
    Account {
        drive: Some(Drive { downloads, ..Drive::default() }),
        taildrop: Some(Taildrop { folder: "/taildrop".into(), own_folder: true, ..Taildrop::default() }),
        ..account(0)
    }
}

/// It is high enough for the whole page.
fn window(a: Account) -> Window {
    let mut window = Window::new(vec![a]);
    window.size = eframe::egui::vec2(500.0, 1200.0);
    window
}

fn opened() -> Screen {
    Screen { open: true, ..Screen::default() }
}

fn folder(name: &str) -> Value {
    json!({"name": name, "folder": true, "size": -1})
}

fn file(name: &str) -> Value {
    json!({"name": name, "size": 1500})
}

fn answer(window: &Window, list: Value) {
    window.fake.answers.lock().unwrap().push(Ok(list));
}

/// What was asked since the last time.
fn calls(window: &Window) -> Vec<Value> {
    window.fake.calls.lock().unwrap().drain(..).map(|call| serde_json::to_value(&call).unwrap()).collect()
}

fn asks(path: Value) -> Value {
    json!({"method": "drive.list", "params": {"id": "a1", "path": path}})
}

fn download(state: DownloadState) -> DriveDownload {
    let path = ["nas", "docs", "a.txt"].map(str::to_owned).to_vec();
    DriveDownload { id: "D1".into(), path, size: 1500, state, ..DriveDownload::default() }
}

#[test]
fn goes_down_and_up_and_asks_only_for_what_is_shown() {
    let (mut screen, mut window) = (opened(), window(with_drive(vec![])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    answer(&window, json!({"entries": [folder("nas")]}));
    window.settle(&mut draw);
    window.settle(&mut draw);
    assert_eq!(calls(&window), [asks(json!([]))], "once, however often it is drawn");

    answer(&window, json!({"entries": [folder("docs")]}));
    window.click_named("Open: nas", &mut draw);
    assert_eq!(calls(&window), [asks(json!(["nas"]))]);
    let many = json!({"entries": [folder("old"), file("a.txt")], "more": true, "skipped": 3});
    answer(&window, many);
    window.click_named("Open: docs", &mut draw);
    assert_eq!(calls(&window), [asks(json!(["nas", "docs"]))]);
    assert!(window.shows("1.5 kB") && window.shows("cannot be used: 3"), "{:?}", window.texts());

    answer(&window, json!({"entries": [file("b.txt")]}));
    window.click("Next page", &mut draw);
    let mut next = asks(json!(["nas", "docs"]));
    next["params"]["after"] = json!({"name": "a.txt"});
    assert_eq!(calls(&window), [next]);
    assert!(window.shows("b.txt") && !window.shows("a.txt") && !window.shows("Next page"), "{:?}", window.texts());
    answer(&window, json!({"entries": [file("a.txt")]}));
    window.click("First page", &mut draw);
    assert_eq!(calls(&window), [asks(json!(["nas", "docs"]))]);

    answer(&window, json!({"entries": []}));
    window.click("Up", &mut draw);
    assert_eq!(calls(&window), [asks(json!(["nas"]))]);
    assert!(window.shows("shares no folders with you"), "{:?}", window.texts());
}

#[test]
fn downloads_only_after_a_click_and_shows_what_the_layer_says() {
    let mut screen = opened();
    screen.system.pick = |_, _| Task::done(Picked::Paths(vec![PathBuf::from("/chosen")]));
    screen.place =
        Place { account: "a1".into(), node: "self".into(), path: vec!["nas".into(), "docs".into()], after: None };
    let mut window = window(with_drive(vec![]));
    answer(&window, json!({"entries": [file("a.txt")]}));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(window.shows("/taildrop"), "{:?}", window.texts());
    calls(&window);

    window.click_named("Download: a.txt", &mut draw);
    let mut expected = json!({"method": "drive.download", "params": {"id": "a1", "path": ["nas", "docs", "a.txt"]}});
    assert_eq!(calls(&window), [expected.clone()]);
    assert!(!window.shows("waiting") && !window.shows("downloading"), "nothing is known yet");
    window.change(|a| a.drive = Some(Drive { downloads: vec![download(DownloadState::Loading)], ..Drive::default() }));
    window.settle(&mut draw);
    assert!(window.shows("downloading · 1.5 kB"), "{:?}", window.texts());

    window.click("Change…", &mut draw);
    assert!(window.shows("/chosen"), "{:?}", window.texts());
    let refused =
        Error { reason_code: String::new(), code: "bad_request".into(), message: "the folder is missing".into() };
    window.fake.answers.lock().unwrap().push(Err(refused));
    window.click_named("Download: a.txt", &mut draw);
    expected["params"]["folder"] = json!("/chosen");
    assert_eq!(calls(&window), [expected]);
    assert!(window.shows("the folder is missing") && window.shows("a.txt"), "{:?}", window.texts());
    window.click("Use", &mut draw);
    assert!(!window.shows("/chosen"));
}

#[test]
fn says_why_there_is_nothing_and_never_takes_it_for_empty() {
    for (code, text) in [
        ("not_allowed", "does not allow Taildrive"),
        ("denied", "do not let you in"),
        ("offline", "The device is offline"),
        ("something_new", "This did not work"),
    ] {
        let (mut screen, mut window) = (opened(), window(with_drive(vec![])));
        window.change(|a| a.control_url = "http://headscale.lan:8080".into());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        answer(&window, json!({"entries": [], "problem": code, "reason": "its words"}));
        window.settle(&mut draw);
        assert!(window.shows(text) && window.shows("its words"), "{code}: {:?}", window.texts());
        assert!(!window.shows("No device shares"), "{code}");
        let rules = matches!(code, "not_allowed" | "denied");
        assert_eq!(window.shows("Headscale"), rules, "{code}");
        answer(&window, json!({"entries": []}));
        window.click("Try again", &mut draw);
        assert!(window.shows("No device shares folders with you now"), "{code}: {:?}", window.texts());
        assert_eq!(calls(&window).len(), 2, "{code}");
    }
    // Every code of the layer has its own text.
    let i18n = I18n::new(Some("en"));
    for code in [
        "not_connected",
        "not_allowed",
        "denied",
        "not_found",
        "offline",
        "unreachable",
        "timeout",
        "too_large",
        "broken",
        "not_folder",
        "exists",
    ] {
        assert_ne!(problem(&i18n, code).0, i18n.t("drive-problem-other"), "{code}");
    }
}

/// Only for what the rules can be the reason of, and only with Tailscale.
#[test]
fn the_template_for_the_rules_is_only_opened_with_a_click() {
    let template = "Template for the rules…";
    for (code, control_url, there) in [
        ("not_allowed", "", true),
        ("denied", "https://controlplane.tailscale.com", true),
        ("denied", "http://headscale.lan:8080", false),
        ("offline", "", false),
    ] {
        let mut files = super::super::Screen::default();
        files.drive.open = true;
        let mut window = window(with_drive(vec![]));
        window.change(|a| (a.name, a.control_url) = ("Home".into(), control_url.into()));
        answer(&window, json!({"entries": [], "problem": code, "reason": "its words"}));
        window.settle(&mut |ui, cx| files.ui(ui, cx));
        assert_eq!(window.shows(template), there, "{code} {control_url}: {:?}", window.texts());
        assert_eq!(files.take_policy(), None, "nobody has clicked");
        if there {
            calls(&window);
            window.click(template, &mut |ui, cx| files.ui(ui, cx));
            assert_eq!((files.take_policy(), files.take_policy()), (Some("Home".into()), None), "once");
            assert!(calls(&window).is_empty(), "nothing else is done here");
        }

        // While the admin console is hidden, it says how to get there.
        if there {
            let mut files = super::super::Screen::default();
            files.drive.open = true;
            answer(&window, json!({"entries": [], "problem": code, "reason": "its words"}));
            answer(&window, json!({"profiles": []})); // the console is not in use
            for _ in 0..2 {
                window.settle(&mut |ui, cx| {
                    experimental::publish(ui.ctx(), experimental::Switches::default(), false);
                    files.ui(ui, cx);
                });
            }
            assert!(window.shows("turn on “Administering a whole network”"), "{:?}", window.texts());
            assert!(!window.shows(template), "{:?}", window.texts());
        }
    }
}

#[test]
fn an_error_is_shown_and_asked_about_only_after_a_click() {
    let (mut screen, mut window) = (opened(), window(with_drive(vec![])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    let failed =
        Error { reason_code: String::new(), code: "failed".into(), message: "it does not go around it".into() };
    window.fake.answers.lock().unwrap().push(Err(failed));
    window.settle(&mut draw);
    window.settle(&mut draw);
    assert!(window.shows("it does not go around it"), "{:?}", window.texts());
    assert_eq!(calls(&window).len(), 1);
    answer(&window, json!({"entries": [folder("nas")]}));
    window.click("Try again", &mut draw);
    assert!(window.shows("nas") && !window.shows("it does not go around it"));
}

#[test]
fn another_network_begins_with_its_devices() {
    let (mut screen, mut window) = (opened(), window(with_drive(vec![])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    answer(&window, json!({"entries": [folder("nas")]}));
    window.settle(&mut draw);
    answer(&window, json!({"entries": [folder("secret")]}));
    window.click_named("Open: nas", &mut draw);
    assert!(window.shows("secret"));
    calls(&window);
    window.change(|a| a.node.as_mut().unwrap().id = "another".into());
    answer(&window, json!({"entries": [folder("pc")]}));
    window.settle(&mut draw);
    assert_eq!(calls(&window), [asks(json!([]))]);
    assert!(window.shows("pc") && !window.shows("secret"), "{:?}", window.texts());

    window.change(|a| a.state = "Stopped".into());
    window.settle(&mut draw);
    assert!(!window.shows("pc") && calls(&window).is_empty(), "{:?}", window.texts());
}

#[test]
fn without_the_layer_nothing_is_asked() {
    let (mut screen, mut window) = (opened(), window(with_drive(vec![])));
    window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(calls(&window).is_empty() && window.shows("It is not known what is here"), "{:?}", window.texts());
    window.fake.view.lock().unwrap().link = Link::Connected;
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(calls(&window).len(), 1);
}

#[test]
fn controls_the_downloads() {
    let mut screen = Screen { tab: Tab::Downloads, ..opened() };
    let loading = DriveDownload { loaded: 500, speed: 100, ..download(DownloadState::Loading) };
    let mut window = window(with_drive(vec![loading]));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    let set =
        |window: &Window, one| window.change(|a| a.drive = Some(Drive { downloads: vec![one], ..Drive::default() }));
    window.settle(&mut draw);
    assert!(window.shows("500 B of 1.5 kB · 100 B/s") && window.shows("nas / docs"), "{:?}", window.texts());
    window.click("Cancel", &mut draw);
    let failed = download(DownloadState::Failed);
    set(&window, DriveDownload { problem: "denied".into(), error: "403".into(), folder: "/chosen".into(), ..failed });
    window.settle(&mut draw);
    assert!(window.shows("do not let you in"), "{:?}", window.texts());
    window.click("Try again", &mut draw);
    let path = ["nas", "docs", "a.txt"];
    assert_eq!(
        calls(&window),
        [
            json!({"method": "drive.cancel", "params": {"id": "a1", "download": "D1"}}),
            json!({"method": "drive.download", "params": {"id": "a1", "path": path, "folder": "/chosen"}}),
        ]
    );
    set(&window, DriveDownload { saved: "/gone/a (1).txt".into(), ..download(DownloadState::Done) });
    window.settle(&mut draw);
    assert!(window.shows("saved as a (1).txt"), "{:?}", window.texts());
    window.click("Show in folder", &mut draw);
    assert!(window.shows("no longer there: /gone/a (1).txt"), "{:?}", window.texts());
    assert!(calls(&window).is_empty());
}

/// The tray and notifications can choose another account at any time.
#[test]
fn a_call_and_its_error_stay_with_their_account() {
    let mut screen = Screen { tab: Tab::Downloads, ..opened() };
    let a = with_drive(vec![download(DownloadState::Failed)]);
    let mut window = window(a.clone());
    let both = vec![a.clone(), Account { id: "a2".into(), ..a }];
    window.fake.view.lock().unwrap().snapshot =
        std::sync::Arc::new(tailsocks_backend::Snapshot { seq: 2, accounts: both, ..Default::default() });
    let failed = Error { reason_code: String::new(), code: "failed".into(), message: "no download".into() };
    window.fake.answers.lock().unwrap().push(Err(failed));
    window.click("Try again", &mut |ui, cx| screen.ui(ui, cx));
    assert!(window.shows("no download"));
    window.account = Some("a2".into());
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(!window.shows("no download"), "{:?}", window.texts());
    screen.calls.of("a1").job = Some(Job::default());
    calls(&window);
    window.click("Try again", &mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(calls(&window)[0]["params"]["id"], "a2", "the other one's call does not block it");
    window.account = Some("a1".into());
    window.click("Try again", &mut |ui, cx| screen.ui(ui, cx));
    assert!(calls(&window).is_empty() && window.shows("no download"), "{:?}", window.texts());
}

#[test]
fn the_row_opens_the_page_and_an_older_layer_has_none() {
    let mut files = super::super::Screen::default();
    let mut window = window(Account { drive: None, ..with_drive(vec![]) });
    window.settle(&mut |ui, cx| files.ui(ui, cx));
    assert!(!window.shows("Shared folders") && calls(&window).is_empty());
    window.change(|a| a.drive = Some(Drive::default()));
    window.settle(&mut |ui, cx| files.ui(ui, cx));
    assert!(calls(&window).is_empty(), "nothing is asked before it is open");
    answer(&window, json!({"entries": [folder("nas")]}));
    window.click("Shared folders", &mut |ui, cx| files.ui(ui, cx));
    assert!(window.shows("nas") && files.drive.is_open(), "{:?}", window.texts());
    window.click_named("Back", &mut |ui, cx| files.header(ui, cx));
    assert!(!files.drive.is_open());
    files.drive.open = true;
    files.send_to("a1".into(), "n1".into());
    assert!(!files.drive.is_open(), "the form must be seen");
}

/// With very long names and reasons from other devices.
#[test]
fn everything_fits_and_has_no_long_texts() {
    let long = "a-very-long-name-".repeat(60);
    let failed = DriveDownload {
        id: "D2".into(),
        error: "a long reason ".repeat(12),
        note: "a long note ".repeat(12),
        saved: format!("/files/{long} (1)"),
        path: vec![long.clone(), long.clone(), long.clone()],
        ..download(DownloadState::Failed)
    };
    let a = Account {
        control_url: "http://headscale.lan:8080".into(),
        ..with_drive(vec![download(DownloadState::Loading), failed])
    };
    let full = json!({"entries": [folder(&long), file(&long), file("a.txt")], "more": true, "skipped": 2});
    let problem = |code| json!({"entries": [], "problem": code, "reason": "a long reason ".repeat(12)});
    let lists = ["not_allowed", "unreachable", "offline", "broken", "not_found"].map(problem);
    for list in [full, json!({"entries": []})].into_iter().chain(lists) {
        for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
            let mut screen = opened();
            answer(&window, list.clone());
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            let expected = window.i18n.t(if list["problem"].is_string() { "files-retry" } else { "drive-refresh" });
            assert!(seen.contains(&expected), "{at}: no {expected:?} in {seen:?}");
        }
    }
    for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
        let mut screen = Screen { tab: Tab::Downloads, ..opened() };
        let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
        assert!(seen.contains(&window.i18n.t("files-cancel")), "{at}: {seen:?}");
    }
}
