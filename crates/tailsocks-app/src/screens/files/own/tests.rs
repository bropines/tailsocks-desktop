use std::path::PathBuf;

use serde_json::json;
use tailsocks_backend::protocol::{DriveAccess, DriveAccessDevice};

use super::super::super::nodes::testing::{Window, account};
use super::*;

fn sharing(sharing: Sharing) -> Account {
    Account { sharing: Some(sharing), ..account(0) }
}

fn on() -> Account {
    sharing(Sharing { on: true, served: 1, ..Sharing::default() })
}

/// It is high enough for the whole page and its question.
fn window(a: Account) -> Window {
    let mut window = Window::new(vec![a]);
    window.size = eframe::egui::vec2(520.0, 1800.0);
    window
}

fn opened() -> Screen {
    Screen { open: true, ..Screen::default() }
}

fn answer(window: &Window, value: Value) {
    window.fake.answers.lock().unwrap().push(Ok(value));
}

fn fails(window: &Window, code: &str) {
    let error = Error { reason_code: String::new(), code: code.into(), message: "its words".into() };
    window.fake.answers.lock().unwrap().push(Err(error));
}

/// What was asked since the last time.
fn calls(window: &Window) -> Vec<Value> {
    window.fake.calls.lock().unwrap().drain(..).map(|call| serde_json::to_value(&call).unwrap()).collect()
}

fn methods(window: &Window) -> Vec<String> {
    calls(window).iter().map(|call| call["method"].as_str().unwrap().to_owned()).collect()
}

fn docs(state: &str) -> Value {
    let devices = json!([
        {"name": "phone.example.ts.net", "user": "bob@example.com", "write": true},
        {"name": "nas.example.ts.net"},
    ]);
    let access = json!({"read": 3, "write": 1, "devices": devices});
    json!({"name": "docs", "path": "/home/me/docs", "state": state, "access": access})
}

fn list(on: bool, shares: Value) -> Value {
    json!({"on": on, "known": true, "shares": shares})
}

fn plan(mut share: Value) -> Value {
    share["home"] = json!(true);
    share["data"] = json!(true);
    share["real"] = json!("/data/docs");
    json!({"token": "T1", "name": "docs", "opens": [share]})
}

#[test]
fn a_folder_is_shared_only_after_a_yes_to_what_the_layer_says() {
    let (mut screen, mut window) = (opened(), window(sharing(Sharing::default())));
    screen.system.pick = |_, what| {
        assert_eq!(what, Pick::Folder);
        Task::done(Picked::Paths(vec![PathBuf::from("/home/me/My-Docs")]))
    };
    answer(&window, list(false, json!([])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    window.settle(&mut draw);
    assert_eq!(methods(&window), ["drive.shares"], "once, however often it is drawn");
    assert!(window.shows("Add a folder first") && window.shows("There are none yet"), "{:?}", window.texts());

    window.click("Add a folder", &mut draw);
    window.click("Continue…", &mut draw);
    assert!(calls(&window).is_empty() && window.shows("No folder is chosen"), "{:?}", window.texts());
    window.click("Change…", &mut draw);
    assert!(window.shows("/home/me/My-Docs") && window.shows("my_docs"), "{:?}", window.texts());
    assert!(calls(&window).is_empty());

    answer(&window, plan(docs("served")));
    window.click("Continue…", &mut draw);
    let change = json!({"id": "a1", "action": "add", "name": "my_docs", "folder": "/home/me/My-Docs"});
    assert_eq!(calls(&window), [json!({"method": "drive.share_plan", "params": change})], "nothing is done yet");
    for text in [
        "Share with the network?",
        "/home/me/docs",
        "/data/docs",
        "your home folder",
        "leaves it out",
        "can change: 1, only read: 3",
        "phone.example.ts.net (bob@example.com): can read, change and delete",
        "nas.example.ts.net: can only read",
        "And more: 2",
        "also change and delete your files",
        "cap/drive",
        "“read only”",
        "lead out of it",
        "only available while TailSocks",
    ] {
        assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
    }
    window.click("Cancel", &mut draw);
    assert!(calls(&window).is_empty() && !window.shows("Share with the network?"));

    answer(&window, plan(docs("served")));
    window.click("Continue…", &mut draw);
    calls(&window);
    answer(&window, json!({}));
    answer(&window, list(true, json!([docs("served")])));
    window.click("Share", &mut draw);
    window.settle(&mut draw);
    let apply = json!({"method": "drive.share_apply", "params": {"change": change, "token": "T1"}});
    assert_eq!(calls(&window)[0], apply);
    assert!(window.shows("docs") && window.shows("Shared · /home/me/docs"), "{:?}", window.texts());
}

#[test]
fn asks_again_if_something_has_changed() {
    let (mut screen, mut window) = (opened(), window(sharing(Sharing::default())));
    answer(&window, list(false, json!([docs("off")])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    answer(&window, plan(docs("served")));
    window.click("Share folders", &mut draw);
    assert!(window.shows("Nothing is shared"), "a click turns nothing on: {:?}", window.texts());
    assert_eq!(methods(&window), ["drive.shares", "drive.share_plan"]);
    fails(&window, "drive_changed");
    let mut other = plan(docs("served"));
    other["token"] = json!("T2");
    other["opens"][0]["path"] = json!("/somewhere/else");
    answer(&window, other);
    window.click("Share", &mut draw);
    window.settle(&mut draw);
    assert!(window.shows("Please check again") && window.shows("/somewhere/else"), "{:?}", window.texts());
    let all = calls(&window);
    assert_eq!(all.iter().filter(|call| call["method"] == "drive.share_apply").count(), 1, "{all:?}");
    fails(&window, "failed");
    window.click("Share", &mut draw);
    window.settle(&mut draw);
    let all = calls(&window);
    assert_eq!(all[0]["params"]["token"], "T2");
    assert!(window.shows("its words"), "{:?}", window.texts());
}

#[test]
fn what_closes_something_needs_no_question() {
    let (mut screen, mut window) = (opened(), window(on()));
    answer(&window, list(true, json!([docs("served")])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    calls(&window);
    answer(&window, json!({}));
    answer(&window, list(true, json!([docs("served")])));
    window.click("Share folders", &mut draw);
    window.settle(&mut draw);
    let off = json!({"change": {"id": "a1", "action": "off"}});
    assert_eq!(calls(&window)[0], json!({"method": "drive.share_apply", "params": off}));
    assert!(window.shows("Folders are shared"), "only the layer says that it is off: {:?}", window.texts());

    window.click("docs", &mut draw);
    assert!(window.shows("can change: 1, only read: 3"), "{:?}", window.texts());
    answer(&window, json!({}));
    answer(&window, list(true, json!([])));
    window.click("Remove", &mut draw);
    window.settle(&mut draw);
    let remove = json!({"change": {"id": "a1", "action": "remove", "name": "docs"}});
    assert_eq!(calls(&window)[0], json!({"method": "drive.share_apply", "params": remove}));
    assert!(window.shows("There are none yet"), "{:?}", window.texts());
}

/// Other rules can apply to another name.
#[test]
fn a_new_name_asks_if_it_opens_something() {
    for opens in [true, false] {
        let mut screen = opened();
        let mut window = window(on());
        answer(&window, list(true, json!([docs(if opens { "served" } else { "new" })])));
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        window.click("docs", &mut |ui, cx| screen.ui(ui, cx));
        assert!(!window.shows("Rename…"), "the name is the same");
        calls(&window);
        screen.form.name = " papers ".into();
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        answer(&window, if opens { plan(docs("served")) } else { json!({"token": "T1", "opens": []}) });
        if !opens {
            answer(&window, json!({}));
        }
        window.click("Rename…", &mut |ui, cx| screen.ui(ui, cx));
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        let all = calls(&window);
        let change = json!({"id": "a1", "action": "rename", "name": "docs", "new_name": "papers"});
        assert_eq!(all[0], json!({"method": "drive.share_plan", "params": change}));
        assert_eq!(all.iter().any(|call| call["method"] == "drive.share_apply"), !opens);
        assert_eq!(window.shows("Share with the network?"), opens);
    }
}

#[test]
fn says_why_it_is_not_possible_and_never_takes_unknown_for_none() {
    for (code, text) in [
        ("not_connected", "The account is not connected"),
        ("share_not_allowed", "does not let this device share"),
        ("share_root", "runs as root"),
        ("share_core", "not certain which tailscaled"),
        ("share_failed", "tries again"),
        ("share_running", "A change may still be running"),
        ("something_new", "Folders cannot be shared now"),
    ] {
        let (mut screen, mut window) = (opened(), window(sharing(Sharing::default())));
        window.change(|a| a.control_url = "http://headscale.lan:8080".into());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        answer(&window, json!({"on": false, "known": false, "shares": [], "problem": code, "reason": "its words"}));
        window.settle(&mut draw);
        assert!(window.shows(text), "{code}: {:?}", window.texts());
        assert!(window.shows("The folders are not known") && !window.shows("There are none yet"), "{code}");
        calls(&window);
        window.click("Share folders", &mut draw);
        window.click("Add a folder", &mut draw);
        assert!(calls(&window).is_empty() && !window.shows("Continue…"), "{code}: {:?}", window.texts());
        let drawn = |window: &Window| {
            let view = window.fake.view.lock().unwrap().clone();
            let a = &view.snapshot.accounts[0];
            let id = format!("own-help-{code}");
            (a.control_url.clone(), window.i18n.has(&id))
        };
        assert_eq!(drawn(&window).1, !matches!(code, "share_failed" | "something_new"), "{code}");
    }

    // An error is neither empty nor off.
    let (mut screen, mut window) = (opened(), window(on()));
    fails(&window, "failed");
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    window.settle(&mut draw);
    assert_eq!(methods(&window), ["drive.shares"], "an error is not asked about again by itself");
    assert!(window.shows("its words") && window.shows("Folders are shared"), "{:?}", window.texts());
    answer(&window, json!({}));
    window.click("Share folders", &mut draw);
    assert_eq!(calls(&window)[0]["params"]["change"]["action"], "off", "off always works");
}

/// It is neither on nor off. A click can repair it, after a question.
#[test]
fn what_cannot_be_read_is_unknown_and_can_be_reset() {
    for (known, asked) in [(true, true), (false, true), (false, false)] {
        let damaged = Sharing { problem: "share_consent".into(), reason: "its words".into(), ..Sharing::default() };
        let (mut screen, mut window) = (opened(), window(sharing(damaged)));
        if asked {
            let shares = if known { json!([{"name": "docs", "path": "", "state": "denied"}]) } else { json!([]) };
            answer(
                &window,
                json!({"on": false, "known": known, "shares": shares, "problem": "share_consent", "reason": "its words"}),
            );
        } else {
            fails(&window, "failed"); // as without tailscaled: only the snapshot says it
        }
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        window.settle(&mut draw);
        for text in ["It is not known what may be shared", "cannot be read"] {
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
        }
        assert!(!window.shows("Nothing is shared") && !window.shows("Folders are shared"), "{:?}", window.texts());
        calls(&window);
        window.click("Share folders", &mut draw);
        window.click("Turn off…", &mut draw);
        assert!(calls(&window).is_empty(), "there is a question first");
        for text in ["forgets which folders", "add its folder again", "stay as they are", "drive-shares.damaged.json"] {
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
        }
        window.click("Cancel", &mut draw);
        assert!(calls(&window).is_empty() && !window.shows("forgets which folders"), "{:?}", window.texts());

        window.click("Turn off…", &mut draw);
        answer(&window, json!({}));
        // The names stay, without their folders.
        answer(&window, list(false, json!([{"name": "docs", "path": "", "state": "denied"}])));
        window.click("Turn off and forget", &mut draw);
        window.settle(&mut draw);
        let off = json!({"change": {"id": "a1", "action": "off"}});
        assert_eq!(calls(&window)[0], json!({"method": "drive.share_apply", "params": off}));
        assert!(window.shows("Nothing is shared") && !window.shows("Turn off…"), "{:?}", window.texts());
    }
}

/// It is off, and other changes are still possible.
#[test]
fn says_what_could_not_be_saved() {
    let unsaved = Sharing { problem: "share_unsaved".into(), reason: "its words".into(), ..Sharing::default() };
    let (mut screen, mut window) = (opened(), window(sharing(unsaved)));
    let mut list = list(false, json!([docs("off")]));
    (list["problem"], list["reason"]) = (json!("share_unsaved"), json!("its words"));
    answer(&window, list);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    for text in ["Nothing is shared", "This could not be saved", "Please check"] {
        assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
    }
    assert!(!window.shows("Sharing does not work"), "{:?}", window.texts());
    calls(&window);
    answer(&window, plan(docs("served")));
    window.click("Share folders", &mut draw);
    assert_eq!(methods(&window), ["drive.share_plan"]);
}

/// The call has ended the access, but its error must be seen.
#[test]
fn says_that_a_change_may_still_run() {
    let (mut screen, mut window) = (opened(), window(on()));
    answer(&window, list(true, json!([docs("served")])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    fails(&window, "drive_running");
    let mut left = list(false, json!([docs("off")]));
    (left["problem"], left["reason"]) = (json!("share_running"), json!("its other words"));
    answer(&window, left);
    window.click("Share folders", &mut draw);
    window.settle(&mut draw);
    for text in ["its words", "A change may still be running"] {
        assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
    }
}

#[test]
fn the_row_says_what_is_unknown_or_still_runs() {
    let mut files = super::super::Screen::default();
    let drop = tailsocks_backend::protocol::Taildrop::default();
    let mut window = window(Account { taildrop: Some(drop), ..on() });
    for (problem, text) in [
        ("share_consent", "It is not known what may be shared"),
        ("share_running", "A change may still be running"),
        ("share_unsaved", "This could not be saved"),
    ] {
        window.change(|a| a.sharing = Some(Sharing { problem: problem.into(), ..Sharing::default() }));
        window.settle(&mut |ui, cx| {
            // Without this the row would be there in any case.
            experimental::publish(ui.ctx(), Default::default(), false);
            files.ui(ui, cx);
        });
        assert!(window.shows(text) && !window.shows("Nothing is shared"), "{problem}: {:?}", window.texts());
    }
}

#[test]
fn the_question_names_a_folder_that_does_not_answer() {
    let (mut screen, mut window) = (opened(), window(sharing(Sharing::default())));
    answer(&window, list(false, json!([docs("silent")])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(window.shows("The folder does not answer"), "{:?}", window.texts());
    answer(&window, plan(docs("silent")));
    window.click("Share folders", &mut draw);
    assert!(window.shows("nothing else is known about it"), "{:?}", window.texts());
}

#[test]
fn says_what_is_wrong_with_each_folder() {
    let i18n = I18n::new(Some("en"));
    let share = |name: &str| DriveShare { state: name.into(), ..DriveShare::default() };
    let mut seen = Vec::new();
    for (code, tone) in [
        ("served", Tone::Warn),
        ("off", Tone::Idle),
        ("new", Tone::Warn),
        ("gone", Tone::Bad),
        ("denied", Tone::Bad),
        ("ours", Tone::Bad),
        ("silent", Tone::Unknown),
        ("something new", Tone::Unknown),
    ] {
        let (got, line) = state(&i18n, &share(code));
        assert!(got == tone && !seen.contains(&line), "{code}: {got:?} {line}");
        seen.push(line);
    }
    assert_eq!(state(&i18n, &DriveShare { home: true, ..share("served") }).0, Tone::Bad);

    let all = DriveShare { home: true, system: true, data: true, read_only: true, ..DriveShare::default() };
    assert_eq!(ask::warnings(&all).len(), 4);
    assert!(ask::warnings(&DriveShare::default()).is_empty());
    for language in ["en", "ru"] {
        let i18n = I18n::new(Some(language));
        for id in ask::warnings(&all) {
            assert!(i18n.has(id) && i18n.has(&format!("{id}-info")), "{language}: {id}");
        }
    }
}

#[test]
fn access_is_never_said_to_be_less_than_it_may_be() {
    let i18n = I18n::new(Some("en"));
    let none = DriveAccess::default();
    let device = DriveAccessDevice { name: "nas".into(), write: true, ..DriveAccessDevice::default() };
    for (access, tone, text) in [
        (none.clone(), Tone::Idle, "No known device"),
        (DriveAccess { problem: "its words".into(), ..none.clone() }, Tone::Unknown, "its words"),
        (DriveAccess { unchecked: 5, ..none.clone() }, Tone::Unknown, "not checked: 5"),
        (DriveAccess { read: 2, ..none.clone() }, Tone::Info, "only read: 2"),
        (DriveAccess { write: 2, ..none.clone() }, Tone::Warn, "can change: 2"),
    ] {
        let (got, line) = ask::access(&i18n, &access);
        assert!(got == tone && line.contains(text), "{got:?} {line}");
    }
    let lines = ask::devices(&i18n, &DriveAccess { write: 3, devices: vec![device], ..none });
    assert!(lines.len() == 2 && lines[0].contains("nas") && lines[1].contains('2'), "{lines:?}");
}

#[test]
fn a_folder_of_another_program_must_be_agreed_to() {
    let (mut screen, mut window) = (opened(), window(on()));
    answer(&window, list(true, json!([docs("served"), {"name": "other", "path": "/other", "state": "new"}])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(window.shows("Not shared: added or changed by another program"), "{:?}", window.texts());
    calls(&window);
    answer(&window, json!({"token": "T1", "opens": [{"name": "other", "path": "/other", "state": "served"}]}));
    window.click("Look and agree…", &mut draw);
    assert_eq!(calls(&window)[0]["params"], json!({"id": "a1", "action": "on"}));
    assert!(window.shows("Share with the network?") && window.shows("/other"), "{:?}", window.texts());
    assert!(window.shows("not known who has access"), "nobody has asked: {:?}", window.texts());
}

#[test]
fn another_account_and_a_change_ask_anew() {
    let (mut screen, mut window) = (opened(), window(on()));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    answer(&window, list(true, json!([docs("served")])));
    window.settle(&mut draw);
    calls(&window);
    answer(&window, list(true, json!([docs("gone")])));
    window.change(|a| a.sharing = Some(Sharing { on: true, ..Sharing::default() }));
    window.settle(&mut draw);
    assert_eq!(methods(&window), ["drive.shares"]);
    assert!(window.shows("The folder is gone"), "{:?}", window.texts());

    window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
    window.settle(&mut draw);
    assert!(calls(&window).is_empty() && !window.shows("/home/me/docs"), "{:?}", window.texts());
    window.click("Share folders", &mut draw);
    assert!(calls(&window).is_empty(), "nothing can be changed without the layer");
}

#[test]
fn the_row_opens_the_page_and_an_older_layer_has_none() {
    let mut files = super::super::Screen::default();
    let drop = tailsocks_backend::protocol::Taildrop::default();
    let mut window = window(Account { taildrop: Some(drop), sharing: None, ..on() });
    window.settle(&mut |ui, cx| files.ui(ui, cx));
    assert!(!window.shows("My shared folders") && calls(&window).is_empty());
    window.change(|a| a.sharing = Some(Sharing { problem: "share_failed".into(), ..Sharing::default() }));
    window.settle(&mut |ui, cx| files.ui(ui, cx));
    assert!(window.shows("Folders cannot be shared now"), "{:?}", window.texts());
    let disconnected = Sharing { on: true, problem: "not_connected".into(), ..Sharing::default() };
    window.change(|a| a.sharing = Some(disconnected));
    window.settle(&mut |ui, cx| files.ui(ui, cx));
    assert!(window.shows("On, but no folder is shared now"), "{:?}", window.texts());
    assert!(calls(&window).is_empty(), "nothing is asked before it is open");
    answer(&window, list(true, json!([docs("served")])));
    window.click("My shared folders", &mut |ui, cx| files.ui(ui, cx));
    assert!(files.own.is_open() && window.shows("/home/me/docs"), "{:?}", window.texts());
    window.click("docs", &mut |ui, cx| files.ui(ui, cx));
    window.click_named("Back", &mut |ui, cx| files.header(ui, cx));
    assert!(files.own.is_open(), "first to the list");
    window.click_named("Back", &mut |ui, cx| files.header(ui, cx));
    assert!(!files.own.is_open());
    files.own.open = true;
    files.send_to("a1".into(), "n1".into());
    assert!(!files.own.is_open(), "the form must be seen");
}

#[test]
fn suggests_a_name_that_can_be_used() {
    for (folder, name) in [
        ("/home/me/My-Docs.old/", "my_docs_old"),
        (r"C:\Users\me\Docs (1)", "docs (1)"),
        ("/home/me/Документы", ""),
        ("/", ""),
        (r"C:\", "c"),
        ("", ""),
    ] {
        assert_eq!(name_for(folder), name, "{folder}");
    }
}

#[test]
fn everything_fits_and_has_no_long_texts() {
    let long = "a-very-long-name-".repeat(60);
    let mut share = docs("denied");
    for flag in ["home", "system", "data", "read_only"] {
        share[flag] = json!(true);
    }
    (share["path"], share["real"]) = (json!(format!("/{long}")), json!(format!("/{long}")));
    (share["reason"], share["access"]) =
        (json!("a long reason ".repeat(12)), json!({"problem": "a long reason ".repeat(12)}));
    let mut full = list(true, json!([share, docs("new"), docs("served")]));
    full["shares"][1]["name"] = json!("new");
    full["shares"][2]["name"] = json!("shared");
    (full["problem"], full["reason"]) = (json!("share_not_allowed"), json!("a long reason ".repeat(12)));
    full["shields_up"] = json!(true);
    let a = Account { control_url: "http://headscale.lan:8080".into(), ..on() };
    for view in [View::List, View::Add, View::Share("docs".into())] {
        for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
            let mut screen = Screen { view: view.clone(), basis: basis(&a), ..opened() };
            screen.form = Form { folder: format!("/{long}"), name: "another name".into() };
            answer(&window, full.clone());
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            let id = match view {
                View::List => "own-add",
                View::Add => "own-ready",
                View::Share(_) => "own-remove",
            };
            let expected = window.i18n.t(id);
            assert!(seen.contains(&expected), "{at}: no {expected:?} in {seen:?}");
        }
    }
}

#[test]
fn the_reset_fits() {
    for (at, mut window) in Window::all(&[sharing(Sharing { problem: CONSENT.into(), ..Sharing::default() })]) {
        let mut screen = opened();
        fails(&window, "failed");
        let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
        let button = window.i18n.t("own-reset-button");
        assert!(seen.contains(&button), "{at}: no {button:?} in {seen:?}");
        window.settle(&mut |ui, cx| {
            let flow = screen.flows.entry("a1".into()).or_default();
            flow.forget(ui, change(&on(), "off"));
            screen.ui(ui, cx);
        });
        for id in ["own-reset-ask-yes", "settings-cancel"] {
            let text = window.i18n.t(id);
            assert!(window.shows(&text), "{at}: no {text:?} in {:?}", window.texts());
        }
    }
}

/// Its buttons stay in the smallest window.
#[test]
fn the_question_fits() {
    for language in ["en", "ru"] {
        let mut screen = opened();
        let mut window = Window::new(vec![on()]);
        window.i18n = I18n::new(Some(language));
        answer(&window, list(true, json!([docs("served"), {"name": "other", "path": "/other", "state": "new"}])));
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        let mut plan = plan(docs("served"));
        let share = plan["opens"][0].clone();
        plan["opens"] = json!(vec![share; 10]);
        answer(&window, plan);
        let change = change(&on(), "on");
        window.settle(&mut |ui, cx| {
            let flow = screen.flows.entry("a1".into()).or_default();
            flow.start(ui, cx, change.clone());
            screen.ui(ui, cx);
        });
        for id in ["own-ask-yes", "settings-cancel"] {
            let text = window.i18n.t(id);
            assert!(window.shows(&text), "{language}: no {text:?} in {:?}", window.texts());
        }
    }
}

#[test]
fn folder_read_only_switch_sends_the_selected_value() {
    let (mut screen, mut window) = (opened(), window(on()));
    let mut share = docs("served");
    share["share_read_only"] = json!(false);
    answer(&window, list(true, json!([share])));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    window.settle(&mut draw);
    calls(&window);
    window.click("docs", &mut draw);
    answer(&window, json!({}));
    window.click("Read only", &mut draw);
    assert_eq!(
        calls(&window),
        [
            json!({"method": "drive.share_apply", "params": {"change": {"id": "a1", "action": "read_only", "name": "docs", "read_only": true}}}),
            json!({"method": "drive.shares", "params": {"id": "a1"}})
        ]
    );
}
