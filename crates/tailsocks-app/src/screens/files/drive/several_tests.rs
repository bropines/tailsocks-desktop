//! Several downloads, their folder, and how many run at once.

use std::path::PathBuf;

use serde_json::json;
use tailsocks_backend::protocol::{Drive, Taildrop};

use super::super::super::nodes::testing::{Window, account};
use super::*;
use crate::system::Picked;

fn with_drive(folder: &str) -> Account {
    Account {
        drive: Some(Drive { folder: folder.into(), at_once: 3, ..Drive::default() }),
        taildrop: Some(Taildrop { folder: "/taildrop".into(), own_folder: true, ..Taildrop::default() }),
        ..account(0)
    }
}

/// With `docs` of `nas` open, and its first page.
fn opened(a: Account) -> (Screen, Window) {
    let path = ["nas", "docs"].map(str::to_owned).to_vec();
    let place = Place { account: "a1".into(), node: "self".into(), path, after: None };
    let mut window = Window::new(vec![a]);
    window.size = eframe::egui::vec2(560.0, 1400.0);
    let folder = |name: &str| json!({"name": name, "folder": true, "size": -1});
    let file = |name: &str| json!({"name": name, "size": 1500});
    let entries = json!({"more": true, "entries": [folder("one"), folder("two"), file("a.txt"), file("b.txt")]});
    answer(&window, Ok(entries));
    let mut screen = Screen { open: true, place, ..Screen::default() };
    screen.system.pick = |_, _| Task::done(Picked::Paths(vec![PathBuf::from("/new")]));
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    calls(&window);
    (screen, window)
}

fn answer(window: &Window, answer: Result<Value, Error>) {
    window.fake.answers.lock().unwrap().push(answer);
}

fn refused() -> Result<Value, Error> {
    Err(Error { reason_code: String::new(), code: "drive_save".into(), message: "the folder /old is missing".into() })
}

/// What was sent since the last time.
fn calls(window: &Window) -> Vec<Value> {
    window.fake.calls.lock().unwrap().drain(..).map(|call| serde_json::to_value(&call).unwrap()).collect()
}

fn all(folder: &str, items: Value) -> Value {
    json!({"method": "drive.download_all", "params": {"id": "a1", "folder": folder, "items": items}})
}

#[test]
fn files_begin_together_after_the_click_and_those_that_did_not_are_shown() {
    let (mut screen, mut window) = opened(with_drive("/old"));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    assert!(!window.shows("Download selected"), "nothing is chosen: {:?}", window.texts());
    window.click_named("Select: a.txt", &mut draw);
    window.click_named("Select: b.txt", &mut draw);
    assert!(window.shows("Download selected: 2") && calls(&window).is_empty(), "nothing begins with the choice");
    answer(&window, Ok(json!({"items": [{"error": "there are too many"}, {"download": "D1"}]})));
    window.click("Download selected: 2", &mut draw);
    let items = json!([{"path": ["nas", "docs", "a.txt"]}, {"path": ["nas", "docs", "b.txt"]}]);
    assert_eq!(calls(&window), [all("/old", items)]);
    assert!(window.shows("Not added to the downloads: 1") && window.shows("there are too many"));
    assert!(!window.shows("Download selected"), "the choice is over: {:?}", window.texts());
    window.click("Got it", &mut draw);
    assert!(!window.shows("there are too many"));

    // An answer that is not about each one says nothing about any.
    for odd in [json!({}), json!({"items": [{"download": "D1"}]}), json!({"items": [{}, {"download": "D1"}]})] {
        window.click_named("Select: a.txt", &mut draw);
        window.click_named("Select: b.txt", &mut draw);
        answer(&window, Ok(odd.clone()));
        window.click("Download selected: 2", &mut draw);
        assert!(window.shows("Got it") && !window.shows("Not added"), "{odd}: {:?}", window.texts());
        window.click("Got it", &mut draw);
    }
}

#[test]
fn folders_are_counted_one_after_another_and_asked_about_together() {
    let (mut screen, mut window) = opened(with_drive(""));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    let tree = json!({"files": 12, "folders": 3, "size": 1500, "skipped": 4});
    let limits = json!({"depth": 20, "entries": 5000, "size": 100});
    let count = |name: &str| json!({"method": "drive.measure", "params": {"id": "a1", "path": ["nas", "docs", name]}});
    let mut choose = |window: &mut Window| {
        window.click("Select all", &mut draw);
        answer(window, Ok(json!({"tree": tree, "limits": limits})));
        answer(
            window,
            Ok(
                json!({"tree": {"files": 0, "folders": 0, "size": 0}, "limits": limits, "problem": "offline", "reason": "its words"}),
            ),
        );
        window.click("Download selected: 4", &mut draw);
        assert_eq!(calls(window), [count("one"), count("two")]);
        let found = ["Files: 12", ": 4", "The device is offline", "cannot be downloaded: 1", "selected: 2"];
        for text in found.into_iter().chain(["/taildrop"]) {
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
        }
    };
    choose(&mut window);
    window.click("Cancel", &mut |ui, cx| screen.ui(ui, cx));
    assert!(calls(&window).is_empty() && window.shows("Download selected: 4"), "{:?}", window.texts());
    window.click("Clear", &mut |ui, cx| screen.ui(ui, cx));

    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("Select all", &mut draw);
    answer(&window, Ok(json!({"tree": tree, "limits": limits})));
    answer(
        &window,
        Ok(
            json!({"tree": {"files": 0, "folders": 0, "size": 0}, "limits": limits, "problem": "offline", "reason": "its words"}),
        ),
    );
    window.click("Download selected: 4", &mut draw);
    calls(&window);
    answer(&window, Ok(json!({"items": [{"download": "1"}, {"download": "2"}, {"download": "3"}]})));
    window.click_last("Download", &mut draw);
    let items = json!([
        {"path": ["nas", "docs", "a.txt"]}, {"path": ["nas", "docs", "b.txt"]},
        {"path": ["nas", "docs", "one"], "tree": tree},
    ]);
    let mut expected = all("", items);
    expected["params"].as_object_mut().unwrap().remove("folder");
    assert_eq!(calls(&window), [expected], "only what the question has shown");
}

#[test]
fn the_choice_stays_on_the_pages_of_a_folder_and_ends_with_it() {
    let (mut screen, mut window) = opened(with_drive(""));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_named("Select: a.txt", &mut draw);
    answer(&window, Ok(json!({"entries": [{"name": "c.txt", "size": 1}]})));
    window.click("Next page", &mut draw);
    window.click_named("Select: c.txt", &mut draw);
    assert!(window.shows("Download selected: 2"), "{:?}", window.texts());
    answer(&window, Ok(json!({"entries": [{"name": "docs", "folder": true, "size": -1}]})));
    window.click("Up", &mut draw);
    assert!(!window.shows("Select all"), "there are no files outside a share: {:?}", window.texts());
    answer(&window, Ok(json!({"entries": [{"name": "c.txt", "size": 1}]})));
    window.click_named("Open: docs", &mut draw);
    assert!(window.shows("Select all") && !window.shows("Download selected"), "{:?}", window.texts());

    // With another login the same path is another folder.
    window.click_named("Select: c.txt", &mut draw);
    window.change(|a| a.node.as_mut().unwrap().id = "another".into());
    answer(&window, Ok(json!({"entries": []})));
    window.settle(&mut draw);
    assert!(!window.shows("Download selected") && screen.browser.select.is_empty(), "{:?}", window.texts());
}

#[test]
fn the_folder_is_remembered_and_shown_as_the_layer_says() {
    let (mut screen, mut window) = opened(with_drive("/old"));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    let set = |folder: &str| json!({"method": "drive.settings", "params": {"id": "a1", "folder": folder}});
    window.click("Change…", &mut draw);
    assert_eq!(calls(&window), [set("/new")]);
    assert!(window.shows("/old") && !window.shows("/new"), "the layer has not said so: {:?}", window.texts());
    window.change(|a| a.drive.as_mut().unwrap().folder = "/new".into());
    window.click_named("Download: a.txt", &mut draw);
    assert_eq!(calls(&window)[0]["params"]["folder"], "/new");
    window.click("Use", &mut draw);
    assert_eq!(calls(&window), [set("")]);
    answer(&window, refused());
    window.click("Change…", &mut draw);
    assert!(window.shows("the folder /old is missing"), "{:?}", window.texts());
}

#[test]
fn a_folder_that_is_gone_is_asked_for_again_with_the_reason() {
    let (mut screen, mut window) = opened(with_drive("/old"));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    let load = |folder: &str| {
        let path = ["nas", "docs", "a.txt"];
        json!({"method": "drive.download", "params": {"id": "a1", "path": path, "folder": folder}})
    };
    let set = json!({"method": "drive.settings", "params": {"id": "a1", "folder": "/new"}});
    answer(&window, refused());
    window.click_named("Download: a.txt", &mut draw);
    assert_eq!(calls(&window), [load("/old")]);
    for text in ["Nothing was downloaded", "the folder /old is missing"] {
        assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
    }
    window.settle(&mut draw);
    assert!(calls(&window).is_empty(), "it is never sent again by itself");

    // The new one cannot be used either: nothing is downloaded.
    answer(
        &window,
        Err(Error { reason_code: String::new(), code: "drive_save".into(), message: "/new cannot be written".into() }),
    );
    window.click("Choose a folder and download…", &mut draw);
    assert_eq!(calls(&window), std::slice::from_ref(&set));
    assert!(window.shows("/new cannot be written"), "{:?}", window.texts());

    window.click("Choose a folder and download…", &mut draw);
    assert_eq!(calls(&window), [set.clone(), load("/new")], "first it is remembered");
    assert!(!window.shows("Nothing was downloaded"), "{:?}", window.texts());

    answer(&window, refused());
    window.click_named("Download: a.txt", &mut draw);
    window.click("Cancel", &mut draw);
    assert!(!window.shows("Nothing was downloaded") && calls(&window).len() == 1);

    // With another login the same path would be another file.
    answer(&window, refused());
    window.click_named("Download: a.txt", &mut draw);
    calls(&window);
    window.change(|a| a.node.as_mut().unwrap().id = "another".into());
    answer(&window, Ok(json!({"entries": []})));
    window.settle(&mut draw);
    assert!(!window.shows("Nothing was downloaded"), "{:?}", window.texts());
}

#[test]
fn how_many_run_at_once_is_chosen_and_an_older_layer_has_no_choice() {
    let (mut screen, mut window) = opened(with_drive(""));
    screen.tab = Tab::Downloads;
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(window.shows("Downloads at once") && window.texts().contains(&"3"), "{:?}", window.texts());
    window.click("3", &mut draw);
    window.click("4", &mut draw);
    assert_eq!(calls(&window), [json!({"method": "drive.settings", "params": {"id": "a1", "at_once": 4}})]);

    window.change(|a| a.drive = Some(Drive::default()));
    window.settle(&mut draw);
    assert!(!window.shows("Downloads at once"), "{:?}", window.texts());
    screen.tab = Tab::Folders;
    answer(&window, Ok(json!({"entries": [{"name": "a.txt", "size": 1}]})));
    window.click_named("Select: a.txt", &mut |ui, cx| screen.ui(ui, cx));
    assert!(window.shows("Selected: 1") && !window.shows("Download selected"), "{:?}", window.texts());
}

#[test]
fn all_of_it_fits() {
    let long = "a-very-long-name-".repeat(60);
    for (at, mut window) in Window::all(&[with_drive(&format!("/{long}"))]) {
        let path = vec!["nas".to_owned(), long.clone()];
        let place = Place { account: "a1".into(), node: "self".into(), path, after: None };
        let mut screen = Screen { open: true, place, ..Screen::default() };
        answer(&window, Ok(json!({"entries": [{"name": long, "size": 1}, {"name": "a", "size": 1}]})));
        let i18n = |window: &Window, id: &str| window.i18n.t(id);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        answer(
            &window,
            Err(Error { reason_code: String::new(), code: "drive_save".into(), message: "a long reason ".repeat(20) }),
        );
        let name = format!("{}: a", i18n(&window, "drive-download"));
        let size = std::mem::replace(&mut window.size, eframe::egui::vec2(560.0, 1400.0));
        window.click_named(&name, &mut draw);
        window.size = size;
        let seen = window.walk(&at, &mut draw);
        assert!(seen.contains(&i18n(&window, "dbrowse-select-all")), "{at}: {seen:?}");
        assert!(seen.contains(&i18n(&window, "xfer-folder-choose")), "{at}: {seen:?}");
    }
}
