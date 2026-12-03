//! The browser against the fake layer: what is sent after which click, and
//! that every answer is shown as the layer gives it.

use std::sync::Mutex;

use eframe::egui::{Event, Key, Modifiers, PointerButton, Pos2, Ui, pos2};
use serde_json::{Value, json};
use tailsocks_backend::protocol::{DownloadState, Drive, DriveDownload, DriveProxy, DriveUpload, Taildrop};
use tailsocks_backend::{Account, Error};

use super::super::super::super::nodes::testing::{Window, account};
use super::super::{Place, Screen, Tab};
use crate::experimental::{self, Feature};
use crate::system::{Pick, Picked, Show, Task};
use crate::ui::Cx;

fn with_drive() -> Account {
    Account {
        drive: Some(Drive { at_once: 3, ..Drive::default() }),
        taildrop: Some(Taildrop { folder: "/taildrop".into(), own_folder: true, ..Taildrop::default() }),
        ..account(0)
    }
}

fn entries() -> Value {
    json!({"entries": [
        {"name": "one", "folder": true, "size": -1},
        {"name": "two", "folder": true, "size": -1, "modified": 100},
        {"name": "a.txt", "size": 1500, "modified": 300},
        {"name": "b.txt", "size": 3000, "modified": 200},
    ]})
}

fn answer(window: &Window, answer: Result<Value, Error>) {
    window.fake.answers.lock().unwrap().push(answer);
}

fn old_layer() -> Result<Value, Error> {
    Err(Error { reason_code: String::new(), code: "bad_request".into(), message: "unknown method".into() })
}

/// What was sent since the last time.
fn calls(window: &Window) -> Vec<Value> {
    window.fake.calls.lock().unwrap().drain(..).map(|call| serde_json::to_value(&call).unwrap()).collect()
}

fn list(path: Value) -> Value {
    json!({"method": "drive.list", "params": {"id": "a1", "path": path}})
}

fn docs() -> Value {
    list(json!(["nas", "docs"]))
}

/// What the fake system was asked to pick.
static PICKED: Mutex<Vec<Pick>> = Mutex::new(Vec::new());
/// What it was asked to show.
static SHOWN: Mutex<Vec<(Show, String)>> = Mutex::new(Vec::new());

/// With `docs` of `nas` open, and its first page.
fn opened(a: Account) -> (Screen, Window) {
    let place =
        Place { account: "a1".into(), node: "self".into(), path: vec!["nas".into(), "docs".into()], after: None };
    let mut window = Window::new(vec![a]);
    window.size = eframe::egui::vec2(640.0, 1400.0);
    answer(&window, Ok(entries()));
    let mut screen = Screen { open: true, place, ..Screen::default() };
    screen.system.pick = |_, what| {
        PICKED.lock().unwrap().push(what);
        let paths = match what {
            Pick::Folder => vec!["/home/u/photos".into()],
            _ => vec!["/home/u/a.txt".into(), "/home/u/b.txt".into()],
        };
        Task::done(Picked::Paths(paths))
    };
    screen.system.show = |_, what, path| {
        SHOWN.lock().unwrap().push((what, path.to_string_lossy().into_owned()));
        Task::done(Ok(()))
    };
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    calls(&window);
    (screen, window)
}

/// Types into the field that has this name, instead of what is there.
fn write(window: &mut Window, field: &str, text: &str, draw: &mut dyn FnMut(&mut Ui, &mut Cx)) {
    window.click_named(field, draw);
    let key = |key, modifiers| Event::Key { key, physical_key: None, pressed: true, repeat: false, modifiers };
    window.frame(vec![key(Key::A, Modifiers::COMMAND)], draw);
    window.frame(vec![Event::Text(text.into())], draw);
    window.settle(draw);
}

fn y(window: &Window, text: &str) -> f32 {
    window.place(text).y
}

#[test]
fn the_order_and_the_look_change_only_what_is_shown() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    assert!(y(&window, "one") < y(&window, "two") && y(&window, "a.txt") < y(&window, "b.txt"));
    window.click_named("Order: Name A–Z", &mut draw);
    window.click("Largest first", &mut draw);
    assert!(y(&window, "two") < y(&window, "a.txt"), "folders first: {:?}", window.texts());
    assert!(y(&window, "b.txt") < y(&window, "a.txt"));
    window.click_named("Order: Largest first", &mut draw);
    window.click("Newest first", &mut draw);
    assert!(y(&window, "two") < y(&window, "one") && y(&window, "a.txt") < y(&window, "b.txt"));

    window.click("Grid", &mut draw);
    assert!(!window.hears("Download: a.txt") && window.hears("a.txt"), "{:?}", window.texts());
    window.click("a.txt", &mut draw);
    assert!(window.shows("Selected: 1"), "{:?}", window.texts());
    assert!(calls(&window).is_empty(), "nothing is asked again for this");
}

#[test]
fn a_click_chooses_and_ctrl_shift_and_ctrl_a_choose_more() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("a.txt", &mut draw);
    assert!(window.shows("Selected: 1") && window.shows("Rename…"), "{:?}", window.texts());
    window.modifiers = Modifiers::SHIFT;
    window.click("two", &mut draw);
    assert!(window.shows("Selected: 2") && !window.shows("Rename…"), "{:?}", window.texts());
    window.modifiers = Modifiers::COMMAND;
    window.click("b.txt", &mut draw);
    assert!(window.shows("Selected: 3"), "{:?}", window.texts());
    window.click("a.txt", &mut draw);
    assert!(window.shows("Selected: 2"), "{:?}", window.texts());
    window.modifiers = Modifiers::NONE;
    let all =
        Event::Key { key: Key::A, physical_key: None, pressed: true, repeat: false, modifiers: Modifiers::COMMAND };
    window.frame(vec![all], &mut draw);
    window.settle(&mut draw);
    assert!(window.shows("Selected: 4"), "{:?}", window.texts());
    window.click("Clear", &mut draw);
    assert!(!window.shows("Selected"), "{:?}", window.texts());
    window.click("one", &mut draw);
    assert!(calls(&window).is_empty(), "a click only chooses");
    answer(&window, Ok(json!({"entries": []})));
    window.frame(vec![], &mut draw);
    let at = window.place("one");
    for pressed in [true, false, true, false] {
        let event =
            Event::PointerButton { pos: at, button: PointerButton::Primary, pressed, modifiers: Modifiers::NONE };
        window.frame(vec![Event::PointerMoved(at), event], &mut draw);
    }
    window.settle(&mut draw);
    assert_eq!(calls(&window), [list(json!(["nas", "docs", "one"]))], "a double click opens it");
}

#[test]
fn deleting_asks_once_and_sends_all_paths() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_named("Select: a.txt", &mut draw);
    window.click_named("Select: one", &mut draw);
    window.click("Delete…", &mut draw);
    for text in ["Delete 2 items?", "a.txt", "one", "on nas", "cannot be undone"] {
        assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
    }
    assert!(calls(&window).is_empty(), "it was only asked");
    window.click("Cancel", &mut draw);
    assert!(calls(&window).is_empty() && window.shows("Selected: 2"));

    window.click("Delete…", &mut draw);
    let items = json!({"items": [
        {"path": ["nas", "docs", "one"], "problem": "denied", "reason": "403 Forbidden"},
        {"path": ["nas", "docs", "a.txt"]},
    ]});
    answer(&window, Ok(items));
    answer(&window, Ok(json!({"entries": [{"name": "one", "folder": true, "size": -1}]})));
    window.click("Delete", &mut draw);
    let delete = json!({"method": "drive.delete", "params": {"id": "a1", "paths": [["nas", "docs", "one"], ["nas", "docs", "a.txt"]]}});
    assert_eq!(calls(&window), [delete, docs()], "and then the folder is asked for again");
    for text in ["Not deleted: 1", "403 Forbidden", "do not let you in"] {
        assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
    }
    assert!(!window.shows("a.txt") && !window.shows("Selected"), "{:?}", window.texts());

    // An older layer has no such call: nothing is said to be deleted.
    window.click_named("Select: one", &mut draw);
    window.click("Delete…", &mut draw);
    answer(&window, old_layer());
    window.click("Delete", &mut draw);
    assert_eq!(calls(&window).len(), 1, "no refresh");
    assert!(window.shows("unknown method") && window.shows("Selected: 1"), "{:?}", window.texts());
}

#[test]
fn a_new_folder_says_that_the_name_is_there_and_is_asked_for_again_when_made() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("New folder…", &mut draw);
    window.click("Create", &mut draw);
    assert!(calls(&window).is_empty(), "no name yet");
    write(&mut window, "Name", "a/b", &mut draw);
    assert!(window.shows("cannot contain /"), "{:?}", window.texts());
    write(&mut window, "Name", "one", &mut draw);
    answer(&window, Ok(json!({"problem": "exists", "reason": "MKCOL 405"})));
    window.click("Create", &mut draw);
    let mkdir = |name: &str| json!({"method": "drive.mkdir", "params": {"id": "a1", "path": ["nas", "docs", name]}});
    assert_eq!(calls(&window), [mkdir("one")]);
    assert!(window.shows("already here") && window.shows("MKCOL 405"), "{:?}", window.texts());
    write(&mut window, "Name", "new", &mut draw);
    answer(&window, Ok(json!({})));
    answer(&window, Ok(entries()));
    window.click("Create", &mut draw);
    assert_eq!(calls(&window), [mkdir("new"), docs()]);
    assert!(!window.shows("Create") && !window.shows("already here"), "{:?}", window.texts());

    window.click("New folder…", &mut draw);
    write(&mut window, "Name", "x", &mut draw);
    answer(&window, old_layer());
    window.click("Create", &mut draw);
    assert_eq!(calls(&window), [mkdir("x")]);
    assert!(window.shows("unknown method") && window.shows("Create"), "{:?}", window.texts());
}

#[test]
fn a_new_name_is_sent_with_the_whole_path() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_named("Select: a.txt", &mut draw);
    window.click("Rename…", &mut draw);
    window.click_last("Rename", &mut draw);
    assert!(calls(&window).is_empty(), "the same name changes nothing");
    window.click("Rename…", &mut draw);
    write(&mut window, "Name", "c.txt", &mut draw);
    answer(&window, Ok(json!({})));
    answer(&window, Ok(entries()));
    window.click_last("Rename", &mut draw);
    let rename = json!({"method": "drive.rename", "params": {"id": "a1", "path": ["nas", "docs", "a.txt"], "to": ["nas", "docs", "c.txt"]}});
    assert_eq!(calls(&window), [rename, docs()]);
}

#[test]
fn entries_dragged_onto_a_folder_are_moved_there() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_named("Select: a.txt", &mut draw);
    window.click_named("Select: b.txt", &mut draw);
    let (from, to) = (window.place("a.txt"), window.place("one"));
    answer(&window, Ok(json!({})));
    answer(&window, Ok(json!({"problem": "exists", "reason": "it is there"})));
    answer(&window, Ok(entries()));
    drag(&mut window, from, to, &mut draw);
    let rename = |name: &str| {
        let params = json!({"id": "a1", "path": ["nas", "docs", name], "to": ["nas", "docs", "one", name]});
        json!({"method": "drive.rename", "params": params})
    };
    assert_eq!(calls(&window), [rename("a.txt"), rename("b.txt"), docs()], "one after another");
    assert!(window.shows("Not moved: 1") && window.shows("it is there"), "{:?}", window.texts());

    // Not into itself.
    window.click("Got it", &mut draw);
    let (from, to) = (window.place("one"), window.place("one"));
    drag(&mut window, from, to + eframe::egui::vec2(0.0, 2.0), &mut draw);
    assert!(calls(&window).is_empty(), "{:?}", window.texts());
}

fn drag(window: &mut Window, from: Pos2, to: Pos2, draw: &mut dyn FnMut(&mut Ui, &mut Cx)) {
    let press = |pos, pressed| Event::PointerButton {
        pos,
        button: PointerButton::Primary,
        pressed,
        modifiers: Modifiers::NONE,
    };
    window.frame(vec![Event::PointerMoved(from)], draw);
    window.frame(vec![press(from, true)], draw);
    for n in 1..=10 {
        let at = from + (to - from) * (n as f32 / 10.0) + eframe::egui::vec2(12.0, 0.0) * (1.0 - n as f32 / 10.0);
        window.frame(vec![Event::PointerMoved(at)], draw);
    }
    window.frame(vec![Event::PointerMoved(to)], draw);
    window.frame(vec![press(to, false)], draw);
    window.frame(vec![Event::PointerMoved(pos2(1.0, 1.0))], draw);
    window.settle(draw);
}

#[test]
fn uploads_send_the_chosen_paths_into_the_open_folder() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    PICKED.lock().unwrap().clear();
    answer(&window, Ok(json!({"items": [{"upload": "U1"}, {"error": "it is gone"}]})));
    window.click("Upload files…", &mut draw);
    let upload = |files: Value| json!({"method": "drive.upload", "params": {"id": "a1", "folder": ["nas", "docs"], "files": files}});
    assert_eq!(calls(&window), [upload(json!(["/home/u/a.txt", "/home/u/b.txt"]))]);
    assert!(window.shows("Not added to the uploads: 1") && window.shows("it is gone"), "{:?}", window.texts());
    answer(&window, old_layer());
    window.click("Upload folder…", &mut draw);
    assert_eq!(calls(&window), [upload(json!(["/home/u/photos"]))]);
    assert!(window.shows("unknown method"), "{:?}", window.texts());
    assert!(PICKED.lock().unwrap().ends_with(&[Pick::Files, Pick::Folder]));

    // Dropped on the window.
    assert!(screen.takes_drops());
    screen.drop_files(vec!["/home/u/c.txt".into()]);
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(calls(&window), [upload(json!(["/home/u/c.txt"]))]);
    screen.tab = Tab::Downloads;
    assert!(!screen.takes_drops(), "then they go to Taildrop");
    screen.tab = Tab::Folders;
    screen.place.path.pop();
    assert!(!screen.takes_drops(), "not outside a share");
}

#[test]
fn the_folder_is_asked_for_again_when_an_upload_into_it_is_done() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    let upload = |state| DriveUpload {
        id: "U1".into(),
        path: ["nas", "docs", "c.txt"].map(str::to_owned).to_vec(),
        local: "/home/u/c.txt".into(),
        size: 1500,
        state,
        ..DriveUpload::default()
    };
    window.change(|a| a.drive.as_mut().unwrap().uploads = vec![upload(DownloadState::Loading)]);
    window.settle(&mut draw);
    assert!(calls(&window).is_empty());
    answer(&window, Ok(entries()));
    window.change(|a| a.drive.as_mut().unwrap().uploads = vec![upload(DownloadState::Done)]);
    window.settle(&mut draw);
    assert_eq!(calls(&window), [docs()]);
}

#[test]
fn uploads_show_their_progress_and_can_be_canceled() {
    let (mut screen, mut window) = opened(with_drive());
    let loading = DriveUpload {
        id: "U1".into(),
        path: ["nas", "docs", "photos"].map(str::to_owned).to_vec(),
        local: "/home/u/photos".into(),
        size: 1500,
        loaded: 500,
        speed: 100,
        state: DownloadState::Loading,
        ..DriveUpload::default()
    };
    window.change(|a| a.drive.as_mut().unwrap().uploads = vec![loading.clone()]);
    screen.tab = Tab::Uploads;
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    for text in ["uploading · 1.5 kB", "500 B of 1.5 kB · 100 B/s", "/home/u/photos", "nas / docs"] {
        assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
    }
    answer(&window, Err(Error { reason_code: String::new(), code: "failed".into(), message: "no such upload".into() }));
    window.click("Cancel", &mut draw);
    assert_eq!(calls(&window), [json!({"method": "drive.cancel_upload", "params": {"id": "a1", "upload": "U1"}})]);
    assert!(window.shows("no such upload"), "{:?}", window.texts());

    let failed =
        DriveUpload { state: DownloadState::Failed, problem: "exists".into(), error: "409".into(), ..loading.clone() };
    window.change(|a| a.drive.as_mut().unwrap().uploads = vec![failed]);
    window.settle(&mut draw);
    assert!(window.shows("already here") && window.shows("not uploaded"), "{:?}", window.texts());
    window.change(|a| a.drive.as_mut().unwrap().uploads = vec![DriveUpload { state: DownloadState::Done, ..loading }]);
    answer(&window, Ok(entries()));
    window.click("Open folder", &mut draw);
    assert_eq!(calls(&window), [docs()]);
    assert_eq!(screen.tab, Tab::Folders);
}

#[test]
fn a_preview_shows_the_beginning_and_says_what_it_cannot_show() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_named("Select: a.txt", &mut draw);
    answer(&window, Ok(json!({"data": "SGVsbG8sINC80LjRgA==", "size": 5000000, "more": true})));
    window.click("Preview", &mut draw);
    let read =
        json!({"method": "drive.read", "params": {"id": "a1", "path": ["nas", "docs", "a.txt"], "limit": 1048576}});
    assert_eq!(calls(&window), [read]);
    assert!(window.shows("Hello, мир") && window.shows("Only the first 1.0 MB"), "{:?}", window.texts());
    window.click("Close", &mut draw);
    assert!(!window.shows("Hello"));

    window.click("Preview", &mut draw);
    calls(&window);
    answer(&window, Ok(json!({"data": "", "size": 0})));
    let download =
        json!({"method": "drive.download", "params": {"id": "a1", "path": ["nas", "docs", "a.txt"], "folder": ""}});
    window.click_last("Download", &mut draw);
    let sent = calls(&window);
    assert_eq!(sent.last().map(|c| c["method"].clone()), Some(download["method"].clone()), "{sent:?}");

    answer(&window, old_layer());
    window.click("Preview", &mut draw);
    assert!(window.shows("unknown method"), "{:?}", window.texts());
    window.click("Close", &mut draw);

    // Without a preview of its kind, nothing is asked.
    answer(&window, Ok(json!({"entries": [{"name": "setup.exe", "size": 10}]})));
    window.click("Refresh", &mut draw);
    calls(&window);
    window.click("setup.exe", &mut draw);
    window.click("Preview", &mut draw);
    assert!(calls(&window).is_empty() && window.shows("no preview"), "{:?}", window.texts());
}

#[test]
fn a_downloaded_file_can_be_opened_unless_it_could_start_a_program() {
    let dir = std::env::temp_dir().join(format!("tailsocks-drive-open-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    for (name, opens) in [("a.txt", true), ("setup.exe", false)] {
        let saved = dir.join(name);
        std::fs::write(&saved, b"x").unwrap();
        let done = DriveDownload {
            id: "D1".into(),
            path: ["nas", "docs", name].map(str::to_owned).to_vec(),
            size: 1,
            state: DownloadState::Done,
            saved: saved.to_string_lossy().into_owned(),
            ..DriveDownload::default()
        };
        let (mut screen, mut window) = opened(with_drive());
        window.change(|a| a.drive.as_mut().unwrap().downloads = vec![done]);
        screen.tab = Tab::Downloads;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        assert_eq!(window.texts().contains(&"Open"), opens, "{name}: {:?}", window.texts());
        assert!(window.shows("Show in folder"), "{name}");
        if opens {
            SHOWN.lock().unwrap().clear();
            window.click("Open", &mut draw);
            assert_eq!(SHOWN.lock().unwrap().as_slice(), [(Show::Open, saved.to_string_lossy().into_owned())]);
        }
    }
    std::fs::remove_dir_all(&dir).unwrap();
}

/// With another login the same path is another file: no question stays.
#[test]
fn another_login_forgets_what_was_asked() {
    let (mut screen, mut window) = opened(with_drive());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("a.txt", &mut draw);
    window.click("Delete…", &mut draw);
    assert!(window.shows("Delete this?"), "{:?}", window.texts());
    answer(&window, Ok(entries()));
    window.change(|a| a.node.as_mut().unwrap().id = "another".into());
    window.settle(&mut draw);
    assert!(!window.shows("Delete this?") && !window.shows("Selected"), "{:?}", window.texts());
    assert_eq!(calls(&window), [list(json!([]))]);
}

fn with_proxy(state: &str) -> Account {
    let proxy =
        DriveProxy { on: state != "off", state: state.into(), addr: "127.0.0.1:20001".into(), ..DriveProxy::default() };
    Account { drive_proxy: Some(proxy), ..with_drive() }
}

#[test]
fn the_proxy_is_in_the_browser_and_its_password_is_only_copied() {
    let (mut screen, mut window) = opened(with_proxy("open"));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(window.shows("http://127.0.0.1:20001/ · User name: tailsocks"), "{:?}", window.texts());
    window.click("Copy address", &mut draw);
    assert_eq!(window.copied.as_deref(), Some("http://127.0.0.1:20001/"));
    answer(&window, Ok(json!({"user": "tailsocks", "password": "the-secret"})));
    window.click("Copy password", &mut draw);
    assert_eq!(calls(&window), [json!({"method": "account.drive_proxy_login", "params": {"id": "a1"}})]);
    assert_eq!(window.copied.as_deref(), Some("the-secret"));
    assert!(!window.shows("the-secret"));
    window.click("More…", &mut draw);
    assert_eq!(screen.tab, Tab::Proxy);
}

#[test]
fn a_closed_proxy_is_asked_about_before_it_is_connected_as_a_disk() {
    let (mut screen, mut window) = opened(with_proxy("off"));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("Connect as disk", &mut draw);
    assert!(window.shows("Open the shared folders to other programs?") && calls(&window).is_empty());
    window.click_last("Open", &mut draw);
    let open = json!({"method": "account.drive_proxy", "params": {"id": "a1", "on": true}});
    assert_eq!(calls(&window), [open]);
}

/// The same switch as for its page: without it and with nothing set up, it is not there.
#[test]
fn the_proxy_needs_its_switch_or_to_have_been_set_up() {
    for (state, shown) in [("off", false), ("open", true)] {
        let mut a = with_proxy(state);
        if state == "off" {
            a.drive_proxy.as_mut().unwrap().addr.clear(); // it was never opened
        }
        let (mut screen, mut window) = opened(a);
        window.settle(&mut |ui, cx| {
            experimental::publish(ui.ctx(), experimental::Switches::default(), false);
            screen.ui(ui, cx);
        });
        assert_eq!(window.shows("Copy password") || window.shows("Connect as disk"), shown, "{state}");
        let mut switches = experimental::Switches::default();
        switches.set(Feature::WebDav, true);
        window.settle(&mut |ui, cx| {
            experimental::publish(ui.ctx(), switches, false);
            screen.ui(ui, cx);
        });
        assert!(window.shows("Connect as disk"), "{state}: {:?}", window.texts());
    }
}

/// With very long names from other devices, in both looks, with a choice
/// and with the proxy.
#[test]
fn everything_fits() {
    let long = "a-very-long-name-".repeat(60);
    let entries = json!({"entries": [
        {"name": long, "folder": true, "size": -1},
        {"name": format!("{long}.txt"), "size": 1500, "modified": 100},
        {"name": "a.txt", "size": 1},
    ], "more": true});
    let upload = DriveUpload {
        id: "U1".into(),
        path: vec!["nas".into(), long.clone(), long.clone()],
        local: format!("/home/{long}"),
        size: 1500,
        state: DownloadState::Failed,
        error: "a long reason ".repeat(12),
        ..DriveUpload::default()
    };
    let mut a = with_proxy("open");
    a.drive.as_mut().unwrap().uploads = vec![upload];
    for grid in [false, true] {
        for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
            // A longer one is in the field for a path, which scrolls.
            let path = vec!["nas".to_owned(), long.clone()];
            let place = Place { account: "a1".into(), node: "self".into(), path, after: None };
            let mut screen = Screen { open: true, place, ..Screen::default() };
            if grid {
                screen.browser.look = super::Look::Grid;
            }
            answer(&window, Ok(entries.clone()));
            window.settle(&mut |ui, cx| screen.ui(ui, cx));
            screen.browser.select.click(&[("a.txt", false)], 0, super::select::How::Only);
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            for id in ["dbrowse-upload-files", "dbrowse-copy-password", "dbrowse-rename-button", "drive-next"] {
                let text = window.i18n.t(id);
                assert!(seen.contains(&text), "{at} {grid}: no {text:?} in {seen:?}");
            }
        }
    }
    for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
        let mut screen = Screen { open: true, tab: Tab::Uploads, ..Screen::default() };
        let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
        assert!(seen.contains(&window.i18n.t("files-retry")), "{at}: {seen:?}");
    }
    // The questions too.
    for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
        let path = vec!["nas".to_owned(), long.clone()];
        let place = Place { account: "a1".into(), node: "self".into(), path: path.clone(), after: None };
        let mut screen = Screen { open: true, place, ..Screen::default() };
        answer(&window, Ok(entries.clone()));
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        let many = (0..20).map(|n| vec!["nas".to_owned(), long.clone(), format!("{n}{long}")]).collect();
        screen.browser.ops.delete(&a, many);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        // Its buttons stay in the window, above the page.
        let inside = eframe::egui::Rect::from_min_size(Pos2::ZERO, window.size);
        for id in ["dbrowse-delete-yes", "files-cancel"] {
            let text = window.i18n.t(id);
            assert!(inside.contains(window.place(&text)), "{at}: {text:?} {:?}", window.texts());
        }
    }
}
