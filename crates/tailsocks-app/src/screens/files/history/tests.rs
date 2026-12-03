use std::fs;
use std::path::PathBuf;
use std::sync::{Mutex, mpsc};
use std::time::{Duration, Instant};

use eframe::egui::Event;
use serde_json::{Value, json};
use tailsocks_backend::Error;
use tailsocks_backend::protocol::{ReceivedFile, TaildropHistory};

use super::super::{Screen, Tab};
use super::*;
use crate::screens::nodes::testing::{Window, account};
use crate::system::{Picked, Task};

fn done(id: &str, name: &str, device: &str, at: i64) -> TaildropEntry {
    TaildropEntry {
        id: id.into(),
        direction: Direction::Sent,
        name: name.into(),
        device: device.into(),
        size: 10,
        state: SendState::Done,
        at,
        ..TaildropEntry::default()
    }
}

/// The newest first, as the layer sends them.
fn entries() -> Vec<TaildropEntry> {
    vec![
        TaildropEntry {
            direction: Direction::Received,
            ..done("R1", "photo.jpg", "phone.example.ts.net", 1_790_010_000)
        },
        TaildropEntry {
            state: SendState::Failed,
            error: "no route".into(),
            ..done("S2", "Report.PDF", "laptop.example.ts.net", 1_790_000_000)
        },
        done("S1", "old.iso", "phone.example.ts.net", 0),
    ]
}

fn names<'a>(found: &[&'a TaildropEntry]) -> Vec<&'a str> {
    found.iter().map(|s| s.name.as_str()).collect()
}

/// A window whose layer answers with this history for every account.
fn window(history: Vec<TaildropEntry>) -> Window {
    answering(move |_| Ok(json!(TaildropHistory { entries: history.clone(), limit: 500, problem: String::new() })))
}

fn answering(answer: impl Fn(&str) -> Result<Value, Error> + std::marker::Send + Sync + 'static) -> Window {
    let a = Account { taildrop: Some(Taildrop::default()), ..account(0) };
    let mut window = Window::new(vec![a]);
    window.size.y = 1200.0;
    let fake = std::sync::Arc::get_mut(&mut window.fake).expect("nobody else has it yet");
    fake.answer = Some(Box::new(move |call| match call {
        Call::TaildropHistory { id } => Some(answer(id)),
        _ => None,
    }));
    window
}

fn asked(window: &Window) -> usize {
    let calls = window.fake.calls.lock().unwrap();
    calls.iter().filter(|call| matches!(call, Call::TaildropHistory { .. })).count()
}

#[test]
fn finds_by_name_device_and_date() {
    let all = entries();
    let by = |text: &str| names(&filter(&all, text));
    assert_eq!(by(""), ["photo.jpg", "Report.PDF", "old.iso"]);
    assert_eq!(by("  "), ["photo.jpg", "Report.PDF", "old.iso"]);
    assert_eq!(by("report"), ["Report.PDF"], "case does not matter, and it has failed");
    assert_eq!(by("PHONE"), ["photo.jpg", "old.iso"], "the device, also that of a received file");
    assert_eq!(by("phone jpg"), ["photo.jpg"], "all words");
    assert_eq!(by("2026-09"), ["photo.jpg", "Report.PDF"], "the month");
    assert_eq!(by("2026-09-21"), ["photo.jpg", "Report.PDF"]);
    assert_eq!(by("2026-09-22"), Vec::<&str>::new());
    assert_eq!(by("2026-09-21 laptop"), ["Report.PDF"]);
    assert!(!by("2026").contains(&"old.iso"), "no date, no match");
    assert!(by("nothing like it").is_empty());
}

static PATH: Mutex<Option<PathBuf>> = Mutex::new(None);

fn screen() -> Screen {
    let system = System {
        pick: |_, what| {
            assert_eq!(what, Pick::SaveCsv);
            let path = PATH.lock().unwrap().clone();
            Task::done(path.map_or(Picked::Canceled, |path| Picked::Paths(vec![path])))
        },
        show: |_, _, _| Task::done(Ok(())),
    };
    Screen { tab: Tab::History, system, ..Screen::default() }
}

/// The tests that use the fake dialog's path run one after another.
fn alone() -> std::sync::MutexGuard<'static, ()> {
    static ALONE: Mutex<()> = Mutex::new(());
    ALONE.lock().unwrap_or_else(|e| e.into_inner())
}

#[test]
fn exports_what_is_shown_after_the_dialog() {
    let _alone = alone();
    let path = std::env::temp_dir().join(format!("tailsocks-history-test-{}.csv", std::process::id()));
    *PATH.lock().unwrap() = None;
    let mut screen = screen();
    let mut window = window(entries());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(window.shows("old.iso") && window.shows("Export CSV"));

    // Cancelling writes nothing.
    window.click("Export CSV", &mut draw);
    assert!(!path.exists() && !window.shows("Saved"));

    *PATH.lock().unwrap() = Some(path.clone());
    window.click("Export CSV", &mut draw);
    let text = fs::read_to_string(&path).expect("it was written");
    assert!(text.starts_with('\u{feff}'));
    let failed = "Report.PDF,laptop.example.ts.net,failed,10,2026-09-21T14:13:20+00:00,no route,sent";
    assert!(text.contains(failed), "{text}");
    assert!(text.contains("photo.jpg,phone.example.ts.net,done,10,2026-09-21T17:00:00+00:00,,received"), "{text}");
    assert_eq!(text.lines().count(), 4, "the header and three rows");
    assert!(window.shows("Saved rows: 3"), "{:?}", window.texts());
    window.click("Got it", &mut draw);
    assert!(!window.shows("Saved rows"));

    // Only what the search finds.
    window.click("Search by name, device or date", &mut draw);
    window.frame(vec![Event::Text("phone".into())], &mut draw);
    window.settle(&mut draw);
    assert!(window.shows("photo.jpg") && !window.shows("Report.PDF"));
    window.click("Export CSV", &mut draw);
    let text = fs::read_to_string(&path).expect("it was written");
    assert_eq!(text.lines().count(), 3);
    assert!(text.contains("photo.jpg") && !text.contains("Report.PDF"));
    assert!(text.find("photo.jpg") < text.find("old.iso"), "the newest first, as shown");
    let _ = fs::remove_file(&path);
    *PATH.lock().unwrap() = None;
}

/// The place is chosen after the click, and by then the page, or even the
/// window with all its pages, may be gone.
#[test]
fn saves_what_was_clicked_also_without_its_page() {
    static CHOSEN: Mutex<Option<mpsc::Receiver<Picked>>> = Mutex::new(None);
    let path = std::env::temp_dir().join(format!("tailsocks-history-left-{}.csv", std::process::id()));
    let (choose, chosen) = mpsc::channel();
    *CHOSEN.lock().unwrap() = Some(chosen);
    let pick = |ctx: &eframe::egui::Context, _| {
        let chosen = CHOSEN.lock().unwrap().take().expect("it is asked once");
        Task::run(ctx, move || chosen.recv().unwrap())
    };
    let mut first = Screen { tab: Tab::History, ..Screen::default() };
    first.system.pick = pick;
    let exports = first.exports.clone();
    let mut shown = window(entries());
    shown.click("Export CSV", &mut |ui, cx| first.ui(ui, cx));
    assert!(exports.is_running(What::History));
    drop(first);
    drop(shown);
    choose.send(Picked::Paths(vec![path.clone()])).unwrap();
    let began = Instant::now();
    while exports.is_running(What::History) && began.elapsed() < Duration::from_secs(30) {
        std::thread::yield_now();
    }
    assert_eq!(fs::read_to_string(&path).expect("it was written").lines().count(), 4);

    // Another window shows it, also for an account without a history.
    let mut empty = window(Vec::new());
    let mut second = Screen { tab: Tab::History, exports, ..Screen::default() };
    empty.settle(&mut |ui, cx| second.ui(ui, cx));
    assert!(empty.shows("Saved rows: 3"), "{:?}", empty.texts());
    assert!(empty.shows("No files have been sent or received yet"), "{:?}", empty.texts());
    fs::remove_file(&path).unwrap();
}

#[test]
fn shows_why_the_file_could_not_be_written() {
    let _alone = alone();
    let missing = std::env::temp_dir().join(format!("tailsocks-no-folder-{}", std::process::id())).join("a.csv");
    *PATH.lock().unwrap() = Some(missing);
    let mut screen = screen();
    let mut window = window(entries());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("Export CSV", &mut draw);
    assert!(window.shows("Could not save the file"), "{:?}", window.texts());
    assert!(window.shows("tailsocks-no-folder"), "it says where");
    *PATH.lock().unwrap() = None;
}

#[test]
fn nothing_found_has_no_export_and_a_way_back() {
    let _alone = alone();
    let mut screen = screen();
    let mut window = window(entries());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("Search by name, device or date", &mut draw);
    window.frame(vec![Event::Text("zzz".into())], &mut draw);
    window.settle(&mut draw);
    assert!(window.shows("Nothing was found") && !window.shows("old.iso"));
    window.click("Clear the search", &mut draw);
    assert!(window.shows("old.iso") && window.shows("photo.jpg"));
}

/// Only the layer's "done" of a known direction is a success.
#[test]
fn says_no_more_than_the_layer() {
    use Direction::{Received, Sent};
    let i18n = I18n::new(Some("en"));
    for (direction, good) in [(Sent, "sent"), (Received, "received"), (Direction::Unknown, "")] {
        let all = [SendState::Done, SendState::Failed, SendState::Canceled, SendState::Queued, SendState::Sending];
        for found in all.into_iter().chain([SendState::Unknown]) {
            let entry = TaildropEntry { direction, state: found, ..done("1", "a", "", 0) };
            let (tone, id) = state(&entry);
            let success = found == SendState::Done && direction != Direction::Unknown;
            assert_eq!(tone == Tone::Good, success, "{direction:?} {found:?}");
            assert_eq!(i18n.t(id) == good, success, "{direction:?} {found:?}: {}", i18n.t(id));
        }
    }
    let unsure = TaildropEntry { state: SendState::Unknown, ..done("1", "a", "", 0) };
    assert_eq!(i18n.t(state(&unsure).1), "not known if it arrived");
    let known = TaildropEntry { direction: Received, at: 100, ..done("1", "a", "phone", 100) };
    assert_eq!(line(&i18n, &known, 100), "received · from phone · 10 B · just now");
    let nothing = TaildropEntry { size: -1, ..done("1", "a", "", 0) };
    assert_eq!(line(&i18n, &nothing, 100), "sent");
}

#[test]
fn asks_once_and_again_after_each_end() {
    let mut window = window(entries());
    let mut screen = Screen::default();
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(asked(&window), 0, "the tab is not open");
    screen.tab = Tab::History;
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(asked(&window), 1);
    let send = |state| Send { id: "S9".into(), state, ..Send::default() };
    for (state, count) in [(SendState::Sending, 1), (SendState::Done, 2)] {
        window.change(|a| a.taildrop.as_mut().unwrap().sends = vec![send(state)]);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert_eq!(asked(&window), count, "{state:?}");
    }
    window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(window.shows("old.iso") && window.shows("what was last known"), "{:?}", window.texts());
    assert_eq!(asked(&window), 2);
    window.fake.view.lock().unwrap().link = Link::Connected;
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(asked(&window), 3, "the next layer may be another one");
}

#[test]
fn each_account_has_its_own() {
    let mut window = answering(|id| {
        let entry = done("S1", &format!("of {id}"), "phone", 1_790_000_000);
        Ok(json!({"entries": [entry], "limit": 500}))
    });
    let both = {
        let a = Account { taildrop: Some(Taildrop::default()), ..account(0) };
        vec![a.clone(), Account { id: "a2".into(), ..a }]
    };
    window.fake.view.lock().unwrap().snapshot =
        std::sync::Arc::new(tailsocks_backend::Snapshot { seq: 2, accounts: both, ..Default::default() });
    let mut screen = Screen { tab: Tab::History, ..Screen::default() };
    for (id, other) in [("a1", "a2"), ("a2", "a1"), ("a1", "a2")] {
        window.account = Some(id.into());
        // Also in the first frame nothing of the other one is there.
        window.frame(vec![], &mut |ui, cx| screen.ui(ui, cx));
        assert!(!window.shows(&format!("of {other}")), "{:?}", window.texts());
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows(&format!("of {id}")), "{:?}", window.texts());
    }
}

#[test]
fn a_damaged_history_and_an_older_layer_say_so() {
    let mut damaged =
        answering(|_| Ok(json!({"entries": [], "limit": 500, "problem": "/data/taildrop.json: unexpected end"})));
    let mut screen = Screen { tab: Tab::History, ..Screen::default() };
    damaged.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(damaged.shows("The history cannot be read") && damaged.shows("unexpected end"), "{:?}", damaged.texts());
    assert!(!damaged.shows("No files have been"), "that is not known");

    let mut old = answering(|_| {
        Err(Error { reason_code: String::new(), code: "bad_request".into(), message: "no such method".into() })
    });
    let file = ReceivedFile { name: "new.txt".into(), path: "/a".into(), ..ReceivedFile::default() };
    old.change(|a| a.taildrop.as_mut().unwrap().received = vec![file]);
    let mut screen = Screen { tab: Tab::History, ..Screen::default() };
    old.settle(&mut |ui, cx| screen.ui(ui, cx));
    for text in ["no such method", "Only the newest", "new.txt"] {
        assert!(old.shows(text), "no {text:?}: {:?}", old.texts());
    }
    assert_eq!(asked(&old), 1);
    old.click("Try again", &mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(asked(&old), 2);
}

#[test]
fn sends_again_only_what_the_layer_still_has() {
    let mut window = window(entries());
    let send = |id: &str, state| Send { id: id.into(), state, ..Send::default() };
    let sends = vec![send("S1", SendState::Done), send("R1", SendState::Failed)];
    window.change(|a| a.taildrop.as_mut().unwrap().sends = sends);
    let mut screen = Screen { tab: Tab::History, ..Screen::default() };
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(!window.shows("Try again"), "S2 is gone, S1 was sent, and R1 was received");
    window.change(|a| a.taildrop.as_mut().unwrap().sends.push(send("S2", SendState::Failed)));
    window.click("Try again", &mut |ui, cx| screen.ui(ui, cx));
    let last = serde_json::to_value(window.fake.calls.lock().unwrap().last().unwrap()).unwrap();
    assert_eq!(last, json!({"method": "taildrop.retry", "params": {"id": "a1", "send": "S2"}}));
}

/// Names come from other devices.
#[test]
fn fits_in_both_languages_and_sizes() {
    let mut all = entries();
    let long = "very-long-name-".repeat(12);
    all.push(TaildropEntry {
        error: "a long reason ".repeat(60),
        state: SendState::Unknown,
        ..done("S4", &format!("{long}\n\u{202e}.iso"), &format!("{long}.ts.net"), 1_790_200_000)
    });
    let a = Account { taildrop: Some(Taildrop::default()), ..account(0) };
    for (at, mut shown) in Window::all(&[a]) {
        *shown.fake.answers.lock().unwrap() = vec![Ok(json!({"entries": all, "limit": 500}))];
        let mut screen = Screen { tab: Tab::History, ..Screen::default() };
        let seen = shown.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
        let export = shown.i18n.t("fhist-export");
        assert!(seen.contains(&export), "{at}: {export:?} in {seen:?}");
        assert!(seen.iter().any(|text| text.contains("very-long")), "{at}: {seen:?}");
        assert!(!seen.iter().any(|text| text.contains(['\u{202e}', '\n'])), "{at}: {seen:?}");
    }
}
