use std::sync::{Arc, Mutex, mpsc};
use std::time::{Duration, Instant};

use eframe::egui::vec2;
use serde_json::{Value, json, to_value};
use tailsocks_backend::protocol::backup::BackupAccount;
use tailsocks_backend::{Account, Call, Error};

use super::*;
use crate::backup::copy::restore::Outcome;
use crate::backup::copy::restore::testing::opened;
use crate::backup::testing::{account, general};
use crate::screens::nodes::testing::Window;

const RESTORE: &str = "Restore: Restore this account";

fn high(accounts: Vec<Account>) -> Window {
    let mut window = Window::new(accounts);
    window.size = vec2(600.0, 4000.0);
    window
}

fn sent(window: &Window) -> Vec<Value> {
    window.fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect()
}

/// Draws until it is so. It waits for an event, and the limit only ends a test
/// that has failed anyway.
fn until(window: &mut Window, draw: &mut dyn FnMut(&mut Ui, &mut Cx), is: impl Fn(&Window) -> bool) {
    let began = Instant::now();
    while !is(window) {
        assert!(began.elapsed() < Duration::from_secs(30), "{:?}", window.texts());
        std::thread::yield_now();
        window.settle(draw);
    }
}

fn file(name: &str) -> PathBuf {
    let path = std::env::temp_dir().join(format!("tailsocks-copy-{name}-{}", std::process::id()));
    std::fs::write(&path, "foo").unwrap();
    path
}

fn home(target: &str) -> Value {
    json!({ "name": "Saved", "control_url": "http://headscale.lan:8080", "target": target, "plan": "p1", "changes": [
        { "key": "strict", "now": false, "new": true },
        { "key": "open_socks", "now": false, "new": true, "weaker": true },
        { "key": "proxy_password", "now": true, "new": true, "weaker": true, "login": true, "closes_lan": true },
        { "key": "open_http", "now": false, "new": true, "weaker": true, "blocked": "needs_password" },
        { "key": "accept_routes", "new": true, "weaker": true, "blocked": "needs_running" },
        { "key": "later", "now": 1, "new": 2, "weaker": true },
    ] })
}

fn contents(accounts: Value) -> Value {
    json!({ "hash": "h", "app_version": "1.2.3", "app": {}, "accounts": accounts })
}

fn with(path: &std::path::Path, accounts: Value) -> Section {
    Section { opened: Some(opened(path.to_owned(), contents(accounts))), ..Section::default() }
}

/// What was typed is gone as soon as it is used, also for Undo.
#[test]
fn a_backup_needs_two_equal_passwords_and_forgets_them() {
    let folder = std::env::temp_dir().join(format!("tailsocks-copy-new-{}", std::process::id()));
    std::fs::create_dir_all(&folder).unwrap();
    let general = general();
    let mut section = Section::default();
    section.system.pick = |_, what| {
        assert_eq!(what, Pick::Save(create::NAME));
        let folder = std::env::temp_dir().join(format!("tailsocks-copy-new-{}", std::process::id()));
        Task::done(Picked::Paths(vec![folder.join(create::NAME)]))
    };
    let mut window = high(vec![account("a1", "Home")]);
    let save = "Save: Save the backup";
    window.settle(&mut |ui, cx| section.ui(ui, cx, &general));
    for text in ["Nobody can recover it", "No keys, so every account needs a new login", "Enter a password"] {
        assert!(window.shows(text), "{text}: {:?}", window.texts());
    }
    section.passwords = ["marker".into(), "other".into(), String::new()];
    window.settle(&mut |ui, cx| section.ui(ui, cx, &general));
    assert!(window.shows("The passwords are not the same") && !window.shows("marker"));
    window.click("Save the backup", &mut |ui, cx| section.ui(ui, cx, &general));
    assert!(sent(&window).is_empty(), "nothing is made without the same password");

    section.passwords[1] = "marker".into();
    let made = json!({ "data": "Zm9v", "hash": "h", "unknown": ["Home"] });
    *window.fake.answers.lock().unwrap() = vec![Ok(made), Ok(contents(json!([])))];
    window.click_named(save, &mut |ui, cx| section.ui(ui, cx, &general));
    assert!(section.passwords.iter().all(String::is_empty));
    assert_eq!(std::fs::read(folder.join(create::NAME)).unwrap(), b"foo");
    window.settle(&mut |ui, cx| section.ui(ui, cx, &general));
    assert!(window.shows("The backup is saved") && window.shows("Not in the backup: Home"), "{:?}", window.texts());
    let calls = sent(&window);
    assert_eq!([&calls[0]["params"]["password"], &calls[1]["params"]["password"]], ["marker", "marker"]);

    // Again, with the same name.
    section.passwords = ["marker".into(), "marker".into(), String::new()];
    *window.fake.answers.lock().unwrap() = vec![Ok(json!({ "data": "Zm9v", "hash": "h", "unknown": [] }))];
    window.click_named(save, &mut |ui, cx| section.ui(ui, cx, &general));
    window.settle(&mut |ui, cx| section.ui(ui, cx, &general));
    assert!(window.shows("There is already a file with this name"), "{:?}", window.texts());
    std::fs::remove_dir_all(folder).unwrap();
}

#[test]
fn undo_does_not_bring_a_password_back() {
    let ctx = Context::default();
    let mut section = Section { passwords: ["a".into(), "b".into(), "c".into()], ..Section::default() };
    for (n, name) in FIELDS.into_iter().enumerate() {
        let typed = section.passwords[n].clone();
        let has_undo = || {
            let state = TextEditState::load(&ctx, field(name)).unwrap();
            state.undoer().has_undo(&(state.cursor.char_range().unwrap_or_default(), typed.clone()))
        };
        let mut state = TextEditState::default();
        let mut undoer = state.undoer();
        undoer.add_undo(&(Default::default(), String::new()));
        state.set_undoer(undoer);
        state.store(&ctx, field(name));
        assert!(has_undo(), "CONTROL: there is something to bring back");
        assert_eq!(section.take(&ctx, n), typed);
        assert!(!has_undo() && section.passwords[n].is_empty());
    }
}

/// The question names the account and everything. Only its yes sends
/// something, with an answer to each weaker change.
#[test]
fn each_weaker_change_needs_its_yes_and_then_the_question() {
    let path = file("ask");
    for (target, question) in [("", "Create “Saved” from this backup?"), ("a1", "Change “Home” from this backup?")]
    {
        for answer in ["Cancel", "Yes, restore"] {
            let general = general();
            let mut section = with(&path, json!([home(target)]));
            let mut window = high(vec![account("a1", "Home")]);
            let done = Ok(json!({ "id": "a9" }));
            window.fake.answers.lock().unwrap().push(done);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
            window.settle(&mut draw);
            for text in [
                "Weaker protection allowed: 0 of 3",
                "must have a password",
                "Only possible while the account runs",
                "closes the proxies to the local network",
                "later",
            ] {
                assert!(window.shows(text), "{target:?} {text}: {:?}", window.texts());
            }
            assert_eq!(window.shows("A new login is needed"), target.is_empty());
            assert_eq!(window.shows("headscale.lan"), target.is_empty(), "only a new account gets it");
            window.click("Open SOCKS5 to the tailnet", &mut draw);
            assert!(window.shows("Weaker protection allowed: 1 of 3"));
            window.click_named(RESTORE, &mut draw);
            for text in [question, "as a proxy", "Stays as it is: Proxy password, later, "] {
                assert!(window.shows(text), "{text}: {:?}", window.texts());
            }
            assert!(sent(&window).is_empty(), "it was only asked");
            window.click(answer, &mut draw);
            if answer == "Cancel" {
                assert!(sent(&window).is_empty() && !window.shows(question) && general.restores.last().is_none());
                continue;
            }
            until(&mut window, &mut draw, |_| !general.restores.is_running());
            window.settle(&mut draw);
            let mut params = json!({
                "data": "Zm9v", "password": "marker", "hash": "h", "account": 0, "plan": "p1",
                "allow": ["open_socks"], "keep": ["proxy_password", "later"],
            });
            if !target.is_empty() {
                params["target"] = target.into();
            }
            assert_eq!(sent(&window), [json!({ "method": "backup.restore", "params": params })]);
            let text = if target.is_empty() { "Created and off. It needs a new login" } else { "Restored and off" };
            assert!(window.shows(text), "{:?}", window.texts());
            assert!(section.opened.is_none(), "the password is gone with the file");
        }
    }
    std::fs::remove_file(path).unwrap();
}

/// The result is about the account that was restored, and nothing else begins
/// meanwhile.
#[test]
fn switching_accounts_during_a_slow_restore_changes_nothing() {
    let path = file("slow");
    let general = general();
    let mut section = with(&path, json!([home("a1"), { "name": "Second", "plan": "p2", "changes": [] }]));
    let mut window = high(vec![account("a1", "Home"), account("a2", "Work")]);
    let (answer, answers) = mpsc::channel::<Result<Value, Error>>();
    let (began, begins) = mpsc::channel();
    let (answers, began) = (Mutex::new(answers), Mutex::new(began));
    let slow = move |call: &Call| {
        matches!(call, Call::BackupRestore(_)).then(|| {
            began.lock().unwrap().send(()).unwrap();
            answers.lock().unwrap().recv().unwrap()
        })
    };
    Arc::get_mut(&mut window.fake).unwrap().answer = Some(Box::new(slow));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
    window.click_named(RESTORE, &mut draw);
    window.click("Yes, restore", &mut draw);
    begins.recv_timeout(Duration::from_secs(30)).unwrap();
    assert!(window.shows("Restoring"), "{:?}", window.texts());
    window.account = Some("a2".into());
    window.settle(&mut draw);
    window.click("Open SOCKS5 to the tailnet", &mut draw);
    window.click("Restore this account", &mut draw);
    assert!(!window.shows("from this backup?") && window.shows("allowed: 0 of 3"), "{:?}", window.texts());
    general.restores.forget();
    assert!(general.restores.is_running(), "what runs is not forgotten");
    answer.send(Ok(json!({ "id": "a1" }))).unwrap();
    until(&mut window, &mut draw, |_| !general.restores.is_running());
    window.settle(&mut draw);
    assert!(window.shows("Restore: Home") && !window.shows("Restore: Work"), "{:?}", window.texts());
    assert!(!window.shows("From the file: Saved") && window.shows("From the file: Second"), "{:?}", window.texts());
    let targets: Vec<_> = general.restores.last().into_iter().map(|r| (r.account, r.name, r.is_new)).collect();
    assert_eq!((targets, window.fake.calls.lock().unwrap().len()), (vec![(0, "Home".to_owned(), false)], 1));
    assert!(section.opened.is_some(), "another account in the file still needs the password");
    std::fs::remove_file(path).unwrap();
}

/// The answer of a file that was closed is for nobody, and a plan whose new
/// look has failed is gone.
#[test]
fn another_target_is_looked_at_again_and_what_is_not_known_is_gone() {
    let path = file("look");
    let general = general();
    let mut section = with(&path, json!([home("")]));
    let mut window = high(vec![account("a1", "Home")]);
    let accounts = json!([{ "name": "Saved", "target": "a1", "problem": "stop the account first", "changes": [] }]);
    window.fake.answers.lock().unwrap().push(Ok(contents(accounts)));
    window.settle(&mut |ui, cx| section.ui(ui, cx, &general));
    window.click("Home", &mut |ui, cx| section.ui(ui, cx, &general));
    until(&mut window, &mut |ui, cx| section.ui(ui, cx, &general), |w| w.shows("stop the account first"));
    assert_eq!(sent(&window)[0]["params"]["targets"], json!(["a1"]));
    assert!(!window.shows("Restore this account"), "{:?}", window.texts());

    let mut other = contents(json!([home("a1")]));
    other["hash"] = "other".into();
    window.fake.answers.lock().unwrap().push(Ok(other));
    window.click("Check again", &mut |ui, cx| section.ui(ui, cx, &general));
    until(&mut window, &mut |ui, cx| section.ui(ui, cx, &general), |w| w.shows("This backup cannot be used"));
    assert!(window.shows("is not what was shown") && section.opened.is_none(), "{:?}", window.texts());
    assert!(!window.shows("Restore this account"));

    // A slow answer after the file was closed.
    let (answer, answers) = mpsc::channel();
    section.work = Some(Work::Open(Task::run(&Context::default(), move || answers.recv().unwrap())));
    section.close();
    let late = Ok(opened(path.clone(), contents(json!([home("")]))));
    let _ = answer.send(late); // the thread may have nobody who waits for it
    window.settle(&mut |ui, cx| section.ui(ui, cx, &general));
    assert!(section.opened.is_none() && !window.shows("Restore this account"));
    std::fs::remove_file(path).unwrap();
}

#[test]
fn a_wrong_password_is_said_and_forgotten() {
    let path = file("wrong");
    let general = general();
    let passwords = [String::new(), String::new(), "marker".into()];
    let mut section = Section { file: Some(path.clone()), passwords, ..Section::default() };
    let mut window = high(vec![account("a1", "Home")]);
    let refused = Error { reason_code: String::new(), code: "backup_password".into(), message: "the reason".into() };
    window.fake.answers.lock().unwrap().push(Err(refused));
    window.click_named("Open: Show the backup", &mut |ui, cx| section.ui(ui, cx, &general));
    until(&mut window, &mut |ui, cx| section.ui(ui, cx, &general), |w| w.shows("The password is wrong"));
    assert!(section.passwords[2].is_empty() && section.file.is_some() && section.opened.is_none());
    std::fs::remove_file(path).unwrap();
}

/// Then nothing more is restored until the user has looked.
#[test]
fn an_unknown_result_is_never_called_restored() {
    let path = file("unknown");
    for (code, text) in [("backup_changed", "Nothing was changed"), ("client", "It is not known whether")] {
        let general = general();
        let mut section = with(&path, json!([home("")]));
        let mut window = high(vec![account("a1", "Home")]);
        let refused = Error { reason_code: String::new(), code: code.into(), message: "the reason".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
        window.click_named(RESTORE, &mut draw);
        window.click("Yes, restore", &mut draw);
        until(&mut window, &mut draw, |_| !general.restores.is_running());
        window.settle(&mut draw);
        assert!(window.shows(text) && window.shows("the reason"), "{code}: {:?}", window.texts());
        assert!(!window.shows("Created and off"));
        let unknown = matches!(general.restores.last().unwrap().outcome, Outcome::Unknown(_));
        assert_eq!((unknown, window.shows("First look at the last result")), (code == "client", code == "client"));
        window.click("Got it", &mut draw);
        assert!(general.restores.last().is_none() && !window.shows("First look at the last result"));
        assert!(section.opened.is_some());
    }
    std::fs::remove_file(path).unwrap();
}

/// The question says what is added, replaced and kept. Only its yes sends
/// something, and the result is only called certain if it is.
#[test]
fn saved_proxies_are_only_imported_after_the_question() {
    const IMPORT: &str = "Import: Import the saved proxies";
    let path = file("presets");
    let mut all = contents(json!([]));
    all["proxy_presets_plan"] = "pp".into();
    all["proxy_presets"] = json!([
        { "name": "work", "proxy": "http://new.lan:1", "login": true, "action": "replace", "now": "http://old.lan:1" },
        { "name": "other", "proxy": "http://other.lan:1", "login": true, "action": "replace", "now": "http://other.lan:1" },
        { "name": "fresh", "proxy": "http://fresh.lan:1", "action": "add", "here": "twin" },
        { "name": "known", "proxy": "http://known.lan:1", "action": "same", "here": "known here" },
        { "name": "two", "proxy": "http://two.lan:1", "action": "several" },
        { "name": "odd", "proxy": "http://odd.lan:1", "action": "later" },
    ]);
    let error = |code: &str| Err(Error { reason_code: String::new(), code: code.into(), message: "the reason".into() });
    for (answer, text) in [
        (Ok(json!({ "added": 1, "replaced": 1 })), "Imported. No account has changed"),
        (Ok(json!({ "added": 1, "replaced": 1, "warning": "the reason" })), "All of them are imported, but"),
        (error("backup_nothing"), "Nothing was changed"),
        (error("backup_changed"), "Nothing was changed"),
        (error("bad_request"), "Nothing was changed"), // also an older layer
        (error("failed"), "It is not known whether they were imported"),
        (error("client"), "It is not known whether they were imported"),
    ] {
        let general = general();
        let mut section = Section { opened: Some(opened(path.clone(), all.clone())), ..Section::default() };
        let mut window = high(vec![account("a1", "Home")]);
        let done = answer.is_ok();
        window.fake.answers.lock().unwrap().push(answer);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
        window.settle(&mut draw);
        for shown in [
            "Here: http://old.lan:1. If it is on, replaced by: http://new.lan:1. Has a login",
            "http://other.lan:1. Here with another login",
            "“twin” has the same address and another login",
            "Already here as “known here”",
            "Several have this name, left out",
            "Not known what would change, left out",
            "To be added: 1, replaced: 0",
        ] {
            assert!(window.shows(shown), "{shown}: {:?}", window.texts());
        }
        window.click("work", &mut draw);
        assert!(window.shows("To be added: 1, replaced: 1"), "{:?}", window.texts());
        window.click_named(IMPORT, &mut draw);
        for shown in
            ["Will be replaced", "Nothing happens to these names: other, known, two, odd", "No account changes"]
        {
            assert!(window.shows(shown), "{shown}: {:?}", window.texts());
        }
        assert!(sent(&window).is_empty(), "it was only asked");
        window.click("Yes, import", &mut draw);
        until(&mut window, &mut draw, |_| !general.restores.is_running());
        window.settle(&mut draw);
        let params = json!({ "data": "Zm9v", "password": "marker", "hash": "h", "plan": "pp", "replace": [0] });
        assert_eq!(sent(&window), [json!({ "method": "backup.proxy_presets", "params": params })]);
        assert!(window.shows(text), "{text}: {:?}", window.texts());
        assert!(window.texts().iter().all(|text| !text.contains("marker")));
        assert_eq!(section.opened.is_none(), done, "the password is gone with the file");
    }

    // Nothing can be imported if it is not known what that would do.
    let general = general();
    all["proxy_presets_plan"] = "".into();
    all["proxy_presets_problem"] = "one is damaged".into();
    let mut section = Section { opened: Some(opened(path.clone(), all)), ..Section::default() };
    let mut window = high(vec![]);
    window.settle(&mut |ui, cx| section.ui(ui, cx, &general));
    assert!(window.shows("one is damaged") && window.shows("Check again"), "{:?}", window.texts());
    assert!(!window.shows("To be added"));
    std::fs::remove_file(path).unwrap();
}

#[test]
fn a_backup_of_an_older_layer_says_that_the_saved_proxies_are_missing() {
    for has in [true, false] {
        let general = general();
        let (mut section, mut window) = (Section::default(), high(vec![]));
        let place = Task::run(&Context::default(), || Picked::Paths(vec!["f".into()]));
        let made = move |path: &std::path::Path| Export::Backup(path.to_owned(), vec![], has);
        general.exports.start_with(What::Backup, place, made);
        let draw = &mut |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, &general);
        until(&mut window, draw, |_| !general.exports.is_running(What::Backup));
        window.settle(draw);
        assert_eq!(window.shows("Not in the backup: Saved proxies"), !has, "{:?}", window.texts());
    }
}

#[test]
fn everything_fits_and_can_be_read() {
    let here = [account("a1", "An account with a very long name that does not fit in one line")];
    let long = "very long ".repeat(30);
    let failed = json!({ "name": long, "target": "a1", "problem": long, "changes": [] });
    let first: BackupAccount = serde_json::from_value(home("")).unwrap();
    for (at, mut window) in Window::all(&here) {
        let general = general();
        let mut section = with(&std::env::temp_dir().join(long.trim()), json!([first, failed]));
        section.file = Some(long.clone().into());
        section.problem = Some(Problem::Failed(long.clone().into()));
        let (server, look) = (window.i18n.t("enc-server"), window.i18n.t("enc-look"));
        let seen = window.walk(&at, &mut |ui, cx| section.ui(ui, cx, &general));
        for text in [server, look] {
            assert!(seen.contains(&text), "{at}: {text:?} cannot be reached: {seen:?}");
        }
    }
}
