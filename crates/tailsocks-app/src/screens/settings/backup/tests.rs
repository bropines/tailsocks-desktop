use std::sync::{Mutex, mpsc};
use std::time::{Duration, Instant};

use eframe::egui::vec2;
use serde_json::{Value, json, to_value};
use tailsocks_backend::{Account, Error, Process};

use super::*;
use crate::backup::testing::{account, general};
use crate::screens::nodes::testing::Window;

fn file(app: Value, accounts: Value) -> File {
    let all = json!({
        "type": "tailsocks-desktop-settings", "format": 1, "app_version": "1.2.3", "app": app, "accounts": accounts,
    });
    file::parse(all.to_string().as_bytes()).unwrap()
}

fn with(app: Value, accounts: Value, here: &[Account]) -> Section {
    Section { import: Some(Import::new(file(app, accounts), here)), ..Section::default() }
}

/// So high that nothing has to be scrolled to.
fn high(accounts: &[Account]) -> Window {
    let mut window = Window::new(accounts.to_vec());
    window.size = vec2(600.0, 3000.0);
    window
}

fn sent(window: &Window) -> Vec<Value> {
    window.fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect()
}

fn home() -> Vec<Account> {
    vec![account("a1", "Home")]
}

const APPLY: &str = "Change: Change what is chosen";

/// A safe change needs only its button. Nothing is sent by drawing.
#[test]
fn a_click_sends_what_is_chosen_and_nothing_else() {
    let (general, home) = (general(), home());
    let settings = json!({ "strict": true, "stop_if_open": true, "open_http": true });
    let mut section = with(json!({}), json!([{ "name": "Home", "settings": settings }]), &home);
    let mut window = high(&home);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
    window.settle(&mut draw);
    assert!(window.shows("Less safe. Now: Off. New: On") && window.shows("Chosen: 2"), "{:?}", window.texts());
    window.click("Stop if closing is not confirmed", &mut draw);
    assert!(sent(&window).is_empty() && window.shows("Chosen: 1"));
    window.click_named(APPLY, &mut draw);
    assert_eq!(sent(&window), [json!({"method": "account.settings", "params": {"id": "a1", "strict": true}})]);
    assert!(window.shows("All chosen changes are saved: 1"), "{:?}", window.texts());
    window.click("Got it", &mut draw);
    assert!(general.imported.all().is_empty());
}

/// The click makes what was shown. Nothing that is on gets hidden, and what is
/// off can be.
#[test]
fn a_layout_never_hides_a_kill_switch_that_is_on() {
    use crate::home::layout::{Change, HomeView, List, portable};

    for on in [true, false] {
        let (general, mut home) = (general(), home());
        home[0].options.kill_switch = on;
        general.change_home(HomeView::Phone, &["a1"], &Change::Add(List::Phone, "kill".into())).unwrap();
        let app = json!({ "home_layout_phone": "columns=2;tiles=files,settings", "home_layout_one": 1 });
        let mut section = with(app, json!([]), &[]);
        let mut window = high(&home);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
        window.settle(&mut draw);
        let new = if on { "New: Tiles: 6, columns: up to 2" } else { "New: Tiles: 5, columns: up to 2" };
        assert!(window.texts().iter().any(|text| text.ends_with(new)), "{:?}", window.texts());
        assert!(window.shows("Damaged in the file, so left out") && window.shows("Tiles: one account"));
        window.click_named(APPLY, &mut draw);
        assert!(window.shows("All chosen changes are saved: 1"), "{:?}", window.texts());
        let text = portable::text(&general.settings().home, HomeView::Phone).unwrap();
        // Whether something of these three is in use is not known: nothing
        // answers here, and the page does not know the system proxy.
        let kill = if on { ",kill" } else { "" };
        assert_eq!(text, format!("columns=2;tiles=files,settings,serve,managed,system-proxy{kill}"));
    }
}

/// It names every change, and the restarts come first.
#[test]
fn what_is_less_safe_needs_its_question() {
    for (answer, count) in [("Cancel", 0), ("Change anyway", 2)] {
        let (general, mut home) = (general(), home());
        home[0].options.kill_switch = true;
        let settings = json!({ "kill_switch": false, "open_socks": true, "taildrop_watch": true });
        let mut section = with(json!({}), json!([{ "name": "Home", "settings": settings }]), &home);
        let mut window = high(&home);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
        window.settle(&mut draw);
        assert!(window.shows("The account restarts, how often: 1") && window.shows("Less safe"));
        window.click("Kill switch", &mut draw);
        window.click("Open SOCKS5 to the tailnet", &mut draw);
        window.click_named(APPLY, &mut draw);
        assert!(sent(&window).is_empty(), "it was only asked");
        for text in ["Make “Home” less safe?", "Without the kill switch", "as a proxy", "Open without a password"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        window.click(answer, &mut draw);
        let calls = sent(&window);
        assert_eq!(calls.len(), count, "{answer}: {calls:?}");
        if count > 0 {
            assert_eq!(calls[0]["params"], json!({"id": "a1", "open_socks": true}));
            assert_eq!(calls[1]["params"], json!({"id": "a1", "kill_switch": false, "taildrop_watch": true}));
        }
        assert!(!window.shows("less safe?"));
    }
}

/// The answer would be about something that was not shown.
#[test]
fn a_question_closes_if_what_it_is_about_changes() {
    let (general, home) = (general(), home());
    let settings = json!({ "open_socks": true, "strict": true });
    let mut section = with(json!({}), json!([{ "name": "Home", "settings": settings }]), &home);
    let mut window = high(&home);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
    window.click("Open SOCKS5 to the tailnet", &mut draw);
    window.click_named(APPLY, &mut draw);
    assert!(window.shows("less safe?"));
    window.change(|account| account.settings.as_mut().unwrap().strict = true);
    window.settle(&mut draw);
    assert!(!window.shows("less safe?") && sent(&window).is_empty());
}

/// Then nothing more is sent until the user has looked at it.
#[test]
fn failures_and_unknown_results_are_never_called_saved() {
    for (code, title) in [
        ("bad_request", "Not all changes are saved: 0 of 2"),
        ("failed", "It is not known whether"), // it may have been recorded
        ("client", "It is not known whether"),
    ] {
        let (general, home) = (general(), home());
        let settings = json!({ "strict": true, "taildrop_watch": true });
        let mut section = with(json!({}), json!([{ "name": "Home", "settings": settings }]), &home);
        let mut window = high(&home);
        let refused = Error { reason_code: String::new(), code: code.into(), message: "the reason".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
        window.click_named(APPLY, &mut draw);
        assert_eq!(sent(&window).len(), 1, "{code}");
        for text in [title, "the reason", "Not tried"] {
            assert!(window.shows(text), "{code}, {text}: {:?}", window.texts());
        }
        assert!(!window.shows("All chosen changes"));
        if code != "bad_request" {
            assert!(window.shows("First look at the last result"));
            window.click_named(APPLY, &mut draw);
            assert_eq!(sent(&window).len(), 1);
            window.click_named("Compare again: Import: Home", &mut draw);
            assert!(!window.shows("It is not known whether") && !window.shows("First look"));
        }
    }
}

/// Each part has its own button.
#[test]
fn the_app_and_each_account_are_changed_on_their_own() {
    let general = general();
    let here = [account("a1", "Home"), account("a2", "Work")];
    let one = json!({ "settings": { "strict": true } });
    let mut section = with(json!({ "show_news": false }), json!([one, one]), &here);
    let mut window = high(&here);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
    window.click_named(APPLY, &mut draw);
    assert!(!general.settings().show_news && sent(&window).is_empty());
    assert!(window.shows("Import: TailSocks itself"), "{:?}", window.texts());
    assert!(window.shows("From the file: account 2") && !window.shows("Chosen: 1"), "nobody gets them by itself");
}

#[test]
fn only_a_name_that_is_there_once_chooses_an_account() {
    let here = [account("a1", "Home"), account("a2", "Work"), account("a3", "Work")];
    let target = |accounts: Value| {
        let section = with(json!({}), accounts, &here);
        section.import.unwrap().targets()
    };
    let saved = |name: &str| json!({ "name": name });
    assert_eq!(target(json!([saved("Home"), {}])), [Some("a1".to_owned()), None]);
    assert_eq!(target(json!([saved("Work"), saved("home")])), [None, None]);
    assert_eq!(target(json!([saved("Home"), saved("Home")])), [None, None]);
}

/// A stopped account only saves them, and what is not known stays as it is.
#[test]
fn a_stopped_account_does_not_restart() {
    let (general, mut home) = (general(), home());
    home[0].process = Process::Stopped;
    let settings = json!({ "taildrop_watch": true, "shields_up": true });
    let mut section = with(json!({}), json!([{ "name": "Home", "settings": settings }]), &home);
    let mut window = high(&home);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
    window.settle(&mut draw);
    assert!(!window.shows("how often") && window.shows("Start the account and log in"));
    window.click_named(APPLY, &mut draw);
    let options = json!({"method": "account.options", "params": {"id": "a1", "taildrop_watch": true}});
    assert_eq!(sent(&window), [options]);
}

#[test]
fn a_wrong_file_changes_nothing_and_says_why() {
    let (general, home) = (general(), home());
    let mut section = Section { work: Some(Work::Read(Task::done(Err(Wrong::Newer(7))))), ..Section::default() };
    let mut window = high(&home);
    let before = general.settings();
    window.settle(&mut |ui, cx| section.ui(ui, cx, &general));
    assert!(window.shows("This file cannot be imported") && window.shows("newer format 7"), "{:?}", window.texts());
    assert!(section.import.is_none() && sent(&window).is_empty() && general.settings() == before);
}

/// The place is chosen after the click, and by then the page, or even the
/// window with all its pages, may be gone.
#[test]
fn an_export_is_saved_without_its_page() {
    static CHOSEN: Mutex<Option<mpsc::Receiver<Picked>>> = Mutex::new(None);
    let path = std::env::temp_dir().join(format!("tailsocks-settings-left-{}.json", std::process::id()));
    let (choose, chosen) = mpsc::channel();
    *CHOSEN.lock().unwrap() = Some(chosen);
    let (general, home) = (general(), home());
    let mut section = Section::default();
    section.system.pick = |ctx, _| {
        let chosen = CHOSEN.lock().unwrap().take().expect("it is asked once");
        Task::run(ctx, move || chosen.recv().unwrap())
    };
    let mut window = high(&home);
    window.click("Save", &mut |ui, cx| section.ui(ui, cx, &general));
    assert!(general.exports.is_running(What::Settings) && section.is_busy(&general));
    drop(section);
    drop(window);
    choose.send(Picked::Paths(vec![path.clone()])).unwrap();
    let began = Instant::now();
    while general.exports.is_running(What::Settings) && began.elapsed() < Duration::from_secs(30) {
        std::thread::yield_now();
    }
    assert!(file::read(&path).is_ok_and(|file| !file.app.is_empty()), "it was written");

    let (mut section, mut window) = (Section::default(), high(&home));
    window.settle(&mut |ui, cx| section.ui(ui, cx, &general));
    assert!(window.shows("The file is saved"), "{:?}", window.texts());
    std::fs::remove_file(path).unwrap();
}

#[test]
fn everything_fits_and_can_be_read() {
    let name = "a-very-long-name-of-an-account".repeat(4);
    let mut here = [account("a1", &name), account("a2", "Work")];
    here[0].options.control_proxy = "socks5://127.0.0.1:1080".into();
    here[1].process = Process::Stopped;
    let networks = ["10.0.0.0/8"; 40].join(",");
    let settings = json!({
        "kill_switch": true, "kill_switch_allow": networks, "open_http": true, "more": 1,
        "control_proxy": "https://a-proxy.with-a-long-name.example:8443",
    });
    let accounts = json!([{ "name": name, "settings": settings }, { "settings": { "shields_up": true } }]);
    for (at, mut window) in Window::all(&here) {
        let general = general();
        let mut section = with(json!({ "theme": "dark", "update_on_launch": false }), accounts.clone(), &here);
        // There is no such folder, and the reason names it.
        let missing = std::env::temp_dir().join("no such folder ".repeat(10).trim()).join(file::NAME);
        general.exports.start(What::Settings, Task::done(Picked::Paths(vec![missing])), Vec::new(), 0);
        assert!(matches!(general.exports.of(What::Settings), Some(Export::Failed(_))));
        let (on, left_out) = (window.i18n.t("backup-proxy"), window.i18n.t("backup-left-out"));
        let seen = window.walk(&at, &mut |ui, cx| section.ui(ui, cx, &general));
        for text in [on, left_out] {
            assert!(seen.contains(&text), "{at}: {text:?} cannot be reached: {seen:?}");
        }
    }
}
