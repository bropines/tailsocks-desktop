use std::sync::Mutex;

use eframe::egui::{Event, Key, Modifiers, vec2};
use serde_json::{Value, json, to_value};

use super::*;
use crate::screens::nodes::testing::{Window, account};
use crate::screens::scan::source;

const KEY: &str = "tskey-auth-kTEST1CNTRL-0123456789";

fn code() -> String {
    "TSP2:".to_owned() + &"7".repeat(84)
}

fn window() -> Window {
    let own = Account { control_url: " http://headscale.lan:8080 ".into(), ..account(0) };
    let mut window = Window::new(vec![own]);
    window.size = vec2(670.0, 2400.0); // high enough for all of the page
    window
}

/// The page is open, and reads no real pictures.
fn screen() -> Screen {
    let mut screen = Screen::default();
    screen.open("http://headscale.lan:8080");
    screen.state.as_mut().unwrap().source = source::fake();
    screen
}

/// The next answers, in this order.
fn answer(window: &Window, all: &[Value]) {
    window.fake.answers.lock().unwrap().extend(all.iter().cloned().map(Ok));
}

fn refuse(window: &Window, code: &str) {
    let e = Error { reason_code: String::new(), code: code.into(), message: "the reason".into() };
    window.fake.answers.lock().unwrap().push(Err(e));
}

/// The calls since the last time.
fn calls(window: &Window) -> Vec<Value> {
    let calls = std::mem::take(&mut *window.fake.calls.lock().unwrap());
    calls.iter().map(|call| to_value(call).unwrap()).collect()
}

fn names(calls: &[Value]) -> Vec<&str> {
    calls.iter().map(|call| call["method"].as_str().unwrap()).collect()
}

fn lan() -> Value {
    json!({"id": "K7Q2M", "addresses": ["192.168.1.50:51234"]})
}

fn both() -> Value {
    json!({"id": "K7Q2M", "addresses": ["192.168.1.50:51234"], "relay": 303})
}

fn plan() -> Value {
    json!({
        "token": "t1", "id": "K7Q2M", "addresses": ["192.168.1.50:51234"], "relays": ["derp.lan"],
        "server": "http://headscale.lan:8080", "protected": ["Home"],
    })
}

/// The answers to [`Call::TvWait`], and what it is without one: an error of the
/// client, after which the page waits a while.
fn status(state: &str, outcome: &str) -> Value {
    let digits = if state == "awaiting" { "527184" } else { "" };
    json!({"send": "s1", "revision": 1, "state": state, "outcome": outcome, "path": "lan", "digits": digits})
}

/// Enters the code and the key. Then the layer has only read the code.
fn fill(screen: &mut Screen, window: &mut Window, target: Value) {
    answer(window, &[target]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_id(code_field(), &mut draw);
    window.frame(vec![Event::Paste(code())], &mut draw);
    window.click("Check", &mut draw);
    window.click_id(key_field(), &mut draw);
    window.frame(vec![Event::Paste(format!(" {KEY}\n"))], &mut draw);
    window.settle(&mut draw);
    let sent = calls(window);
    assert_eq!(sent, [json!({"method": "tv.read", "params": {"code": code()}})]);
    assert!(!window.shows("kTEST"), "the key is dots: {:?}", window.texts());
}

/// Says yes, and the layer answers with this.
fn say_yes(screen: &mut Screen, window: &mut Window, sent: impl Fn(&Window)) {
    fill(screen, window, lan());
    answer(window, &[plan()]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("Send…", &mut draw);
    sent(window);
    window.click_named("Send the key", &mut draw);
}

#[test]
fn a_key_is_sent_once_after_the_question_and_is_gone() {
    let (mut screen, mut window) = (screen(), window());
    fill(&mut screen, &mut window, lan());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    answer(&window, &[plan()]);
    window.click("Send…", &mut draw);
    let ask = json!({"code": code(), "server": "http://headscale.lan:8080"});
    assert_eq!(calls(&window), [json!({"method": "tv.ask", "params": ask})], "nothing has the key");
    for part in ["Send the key to TV K7Q2M?", "192.168.1.50:51234", "derp.lan", "Home", "http://headscale.lan:8080"] {
        assert!(window.shows(part), "no {part:?} in {:?}", window.texts());
    }
    window.click("Cancel", &mut draw);
    assert!(calls(&window).is_empty() && !window.shows("Send the key to TV"));

    answer(&window, &[plan(), status("sending", "")]);
    window.click("Send…", &mut draw);
    calls(&window);
    answer(&window, &[status("awaiting", ""), status("confirmed", "accepted")]);
    window.click_named("Send the key", &mut draw);
    let all = calls(&window);
    let params = json!({"code": code(), "server": "http://headscale.lan:8080", "token": "t1", "key": KEY});
    assert_eq!(all[0], json!({"method": "tv.send", "params": params}));
    let wait = |seen| json!({"method": "tv.wait", "params": {"send": "s1", "seen": seen}});
    assert_eq!(all[1..], [wait(1), wait(1)], "and no second send");
    assert!(window.shows("Accepted on the TV"), "{:?}", window.texts());
    window.settle(&mut draw);
    assert!(calls(&window).is_empty(), "nobody asks after the end");

    window.click("Send another key", &mut draw);
    let state = screen.state.as_ref().unwrap();
    assert!(state.key.is_empty() && state.code.is_empty() && state.target.is_none());
}

/// Also Undo must not bring it back.
#[test]
fn neither_undo_nor_another_page_brings_the_key_back() {
    let undo = || {
        let modifiers = Modifiers::COMMAND;
        Event::Key { key: Key::Z, physical_key: None, pressed: true, repeat: false, modifiers }
    };
    for how in 0..4 {
        let (mut screen, mut window) = (screen(), window());
        fill(&mut screen, &mut window, lan());
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert_eq!(screen.state.as_ref().unwrap().key.trim(), KEY, "CONTROL");
        let ctx = Mutex::new(None);
        window.frame(vec![], &mut |ui, cx| {
            *ctx.lock().unwrap() = Some(ui.ctx().clone());
            screen.ui(ui, cx);
        });
        let ctx = ctx.into_inner().unwrap().unwrap();
        match how {
            0 => window.settle(&mut |_, _| {}), // another page, without the watch
            1 => screen.watch(&ctx, false),
            2 => {
                screen.leave();
                screen.watch(&ctx, true);
            }
            _ => screen.close(&ctx),
        }
        if how != 0 {
            assert!(screen.state.as_ref().is_none_or(|state| state.key.is_empty() && state.code.is_empty()), "{how}");
        }
        screen.open("");
        fill_code_only(&mut screen, &mut window);
        window.click_id(key_field(), &mut |ui, cx| screen.ui(ui, cx));
        window.frame(vec![undo()], &mut |ui, cx| screen.ui(ui, cx));
        window.frame(vec![undo()], &mut |ui, cx| screen.ui(ui, cx));
        assert_eq!(screen.state.as_ref().unwrap().key, "", "{how}");
    }
}

fn fill_code_only(screen: &mut Screen, window: &mut Window) {
    answer(window, &[lan()]);
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_id(code_field(), &mut draw);
    window.frame(vec![Event::Paste(code())], &mut draw);
    window.click("Check", &mut draw);
}

/// The site is named on the button's row, and only a click asks it. Without the
/// relay's name there is no question, but there is one for the network alone.
#[test]
fn the_relay_is_looked_up_only_after_a_click() {
    let (mut screen, mut window) = (screen(), window());
    fill(&mut screen, &mut window, both());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    assert!(window.shows("tailcat.dev") && window.shows("Number 303"), "{:?}", window.texts());
    window.click("Send…", &mut draw);
    assert!(calls(&window).is_empty() && window.shows("Look up the relay first"));

    window.click("Network only", &mut draw);
    assert!(!window.shows("tailcat.dev"));
    answer(&window, &[plan()]);
    window.click("Send…", &mut draw);
    assert_eq!(calls(&window)[0]["params"]["lan_only"], json!(true));
    window.click("Cancel", &mut draw);

    window.click("Network, relay", &mut draw);
    let mut found = both();
    found["relays"] = json!(["derp.lan"]);
    answer(&window, &[found, plan()]);
    window.click("Look up", &mut draw);
    assert_eq!(calls(&window), [json!({"method": "tv.lookup", "params": {"code": code()}})]);
    assert!(window.shows("derp.lan") && !window.shows("Number 303"));
    window.click("Send…", &mut draw);
    let all = calls(&window);
    assert_eq!((names(&all), &all[0]["params"]["lan_only"]), (vec!["tv.ask"], &Value::Null));
}

/// What the layer has said is about one code and one set of fields only.
#[test]
fn a_changed_code_needs_another_look() {
    let (mut screen, mut window) = (screen(), window());
    fill(&mut screen, &mut window, lan());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_id(code_field(), &mut draw);
    window.frame(vec![Event::Text("8".into())], &mut draw);
    window.settle(&mut draw);
    assert!(!window.shows("K7Q2M") && !window.shows("Send…"), "{:?}", window.texts());

    let mut screen = self::screen();
    let state = screen.state.as_mut().unwrap();
    (state.code, state.key) = (code(), KEY.into());
    state.target = Some(serde_json::from_value(lan()).unwrap());
    state.asked = Some(TvAsk { code: code(), server: "http://other".into(), lan_only: false });
    let mut window = self::window();
    let mut reply = None;
    window.frame(vec![], &mut |ui, _| {
        let (job, answer) = Job::with_reply(ui);
        (state.job, reply) = (Some((Doing::Ask, job)), Some(answer));
    });
    reply.unwrap()(Ok(plan()));
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(screen.state.as_ref().unwrap().question.is_none(), "the question would be about another server");
}

#[test]
fn says_what_is_wrong_with_a_code_and_a_key() {
    for (error, text) in [
        ("not_a_setup_code", "This is not a TV sign-in code"),
        ("unsupported_version", "newer version"),
        ("malformed", "damaged"),
        ("new", "damaged"),
    ] {
        let (mut screen, mut window) = (screen(), window());
        answer(&window, &[json!({ "error": error })]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.click_id(code_field(), &mut draw);
        window.frame(vec![Event::Paste("x".into())], &mut draw);
        window.click("Check", &mut draw);
        assert!(window.shows(text) && !window.shows("Login key"), "{error}: {:?}", window.texts());
    }
    for (key, text) in [("tskey-api-k-secret", "This is an API token"), ("a b", "no spaces"), ("", "one-time key")] {
        let (mut screen, mut window) = (screen(), window());
        fill(&mut screen, &mut window, lan());
        screen.state.as_mut().unwrap().key = key.into();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.click("Send…", &mut draw);
        assert!(window.shows(text) && calls(&window).is_empty(), "{key}: {:?}", window.texts());
    }
    let (mut screen, mut window) = (screen(), window());
    fill(&mut screen, &mut window, lan());
    screen.state.as_mut().unwrap().server = "https://me:pw@hs.example".into();
    window.click("Send…", &mut |ui, cx| screen.ui(ui, cx));
    assert!(window.shows("looks like this") && calls(&window).is_empty());
}

/// A picture fills in only the code of a TV. A key in it would otherwise be in
/// a field that shows it.
#[test]
fn only_a_code_is_taken_from_a_picture() {
    let (mut screen, mut window) = (screen(), window());
    window.click("Read", &mut |ui, cx| screen.ui(ui, cx));
    assert!(window.shows("This is not a TV sign-in code") && calls(&window).is_empty(), "{:?}", window.texts());
    assert_eq!(screen.state.as_ref().unwrap().code, "", "it was \"copied\"");

    let (mut screen, window) = (self::screen(), &mut self::window());
    let read = |_: &Context, _| crate::system::Task::done(Ok("tsp2:ABC ".into()));
    screen.state.as_mut().unwrap().source.reader = crate::scan::Reader { read };
    answer(window, &[lan()]);
    window.click("Read", &mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(calls(window), [json!({"method": "tv.read", "params": {"code": "tsp2:ABC"}})]);
    assert!(window.shows("K7Q2M"));
}

#[test]
fn the_digits_are_shown_only_while_the_tv_decides() {
    let (mut screen, mut window) = (screen(), window());
    say_yes(&mut screen, &mut window, |window| {
        answer(window, &[status("sending", ""), status("awaiting", "")]);
        refuse(window, "client"); // so it waits before it asks again
    });
    let sent = calls(&window);
    assert_eq!(names(&sent), ["tv.ask", "tv.send", "tv.wait", "tv.wait"]);
    assert!(window.shows("527 184") && window.shows("Compare the digits"), "{:?}", window.texts());
    assert!(!window.shows("Accepted") && !window.shows("Send another key"));

    // It can be left and found again, and the key is not there.
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    answer(&window, &[json!({})]);
    window.click("Stop waiting", &mut draw);
    let all = calls(&window);
    assert!(all.contains(&json!({"method": "tv.stop", "params": {"send": "s1"}})), "{all:?}");
    assert!(screen.runs(), "only the layer says when it has ended");
    let ctx = Context::default();
    screen.close(&ctx);
    assert!(!screen.is_open() && screen.runs());
    window.settle(&mut |ui, cx| screen.entry(ui, &Tokens::new(cx.theme), cx));
    assert!(window.shows("a TV is waiting for a decision"), "{:?}", window.texts());
    assert!(names(&calls(&window)).is_empty(), "nobody looks");
    window.click("Sign in on a TV", &mut |ui, cx| screen.entry(ui, &Tokens::new(cx.theme), cx));
    assert!(screen.is_open() && screen.runs());
}

/// Only the layer's own refusal means that nothing was sent.
#[test]
fn an_error_is_never_taken_for_an_answer_of_the_tv() {
    for (error, title) in [
        ("wrong_state", "The key was not sent"),
        ("bad_request", "The key was not sent"),
        ("client", "It is not known whether the key was accepted"),
    ] {
        let (mut screen, mut window) = (screen(), window());
        say_yes(&mut screen, &mut window, |window| refuse(window, error));
        assert!(window.shows(title) && window.shows("the reason"), "{error}: {:?}", window.texts());
        let state = screen.state.as_ref().unwrap();
        assert!(state.key.is_empty() && !window.shows("Accepted"), "{error}");
        assert_eq!(names(&calls(&window)), ["tv.ask", "tv.send"], "{error}: it is not tried again");
    }
    // The layer is another one now.
    let (mut screen, mut window) = (screen(), window());
    say_yes(&mut screen, &mut window, |window| {
        answer(window, &[status("sending", "")]);
        refuse(window, "not_found");
    });
    assert!(window.shows("It is not known whether the key was accepted"), "{:?}", window.texts());
    assert!(window.shows("The TV may have the key"));
    // Its answer cannot be read.
    let (mut screen, mut window) = (self::screen(), self::window());
    say_yes(&mut screen, &mut window, |window| answer(window, &[json!({"what": 1})]));
    assert!(window.shows("It is not known whether the key was accepted"), "{:?}", window.texts());
}

#[test]
fn without_the_layer_nothing_is_asked_or_certain() {
    let (mut screen, mut window) = (screen(), window());
    fill(&mut screen, &mut window, lan());
    window.fake.view.lock().unwrap().link = Link::Connecting;
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click("Send…", &mut draw);
    window.click("Check", &mut draw);
    assert!(calls(&window).is_empty());

    let state = screen.state.as_mut().unwrap();
    let running: TvStatus = serde_json::from_value(status("awaiting", "")).unwrap();
    state.sent = Some(Sent::Runs { status: running, wait: None, again: None, stop: None });
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(window.shows("is not known right now") && calls(&window).is_empty(), "{:?}", window.texts());
}

/// What is dropped goes to the open page, and never to the files.
#[test]
fn dropped_files_stay_here() {
    let mut screen = Screen::default();
    let ctx = Context::default();
    let drop_one = |screen: &mut Screen| {
        #[derive(Debug)]
        struct Dropped;
        impl eframe::egui::DroppedFile for Dropped {
            fn path(&self) -> &std::path::Path {
                std::path::Path::new("/pictures/dropped")
            }

            fn bytes(&self) -> Result<Vec<u8>, String> {
                panic!("the app must never read a whole file")
            }
        }
        let dropped_files = vec![std::sync::Arc::new(Dropped) as _];
        let input = eframe::egui::RawInput { dropped_files, ..Default::default() };
        let mut taken = false;
        ctx.run_ui(input, |ui| taken = screen.take_dropped(ui.ctx())).textures_delta.clear();
        taken
    };
    assert!(!drop_one(&mut screen), "the page is closed");
    let mut screen = self::screen();
    assert!(drop_one(&mut screen));
    let state = screen.state.as_mut().unwrap();
    assert_eq!(state.source.poll(&ctx).as_deref(), Some("dropped"));
    state.sent = Some(Sent::Lost(Failure::default()));
    assert!(drop_one(&mut screen));
    assert_eq!(screen.state.as_mut().unwrap().source.poll(&ctx), None, "a key was sent");
}

#[test]
fn everything_fits() {
    let long = |text: &str| format!("{text}-a-very-long-name-a-very-long-name.example");
    let mut target = both();
    target["addresses"] = json!(["192.168.100.150:51234", "10.100.100.102:51234", "169.254.100.100:51234"]);
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut screen = screen();
        let state = screen.state.as_mut().unwrap();
        (state.code, state.key, state.server) = (code(), KEY.into(), "https://hs.example".into());
        for relays in [json!([]), json!([long("derp1"), long("derp2")])] {
            target["relays"] = relays;
            screen.state.as_mut().unwrap().target = Some(serde_json::from_value(target.clone()).unwrap());
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            for id in ["tv-code", "tv-id", "tv-way", "tv-relay", "tv-key", "tv-server", "tv-send"] {
                let text = window.i18n.t(id);
                assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
            }
        }
        window.fake.view.lock().unwrap().link = Link::Connecting; // so it asks nothing
        for (state, outcome) in [
            ("sending", ""),
            ("awaiting", ""),
            ("confirmed", "accepted"),
            ("unsupported", "refused"),
            ("relay_unavailable", "not_sent"),
            ("no_answer", "unknown"),
        ] {
            let mut status: TvStatus = serde_json::from_value(status(state, outcome)).unwrap();
            (status.changed, status.problem) = (outcome == "unknown", String::new());
            let sent = Sent::Runs { status, wait: None, again: None, stop: None };
            screen.state.as_mut().unwrap().sent = Some(sent);
            window.walk(&format!("{at} {state}"), &mut |ui, cx| screen.ui(ui, cx));
        }
        let mut screen = Screen::default();
        window.walk(&at, &mut |ui, cx| screen.entry(ui, &Tokens::new(cx.theme), cx));
    }
}

/// The buttons of the longest question stay in the smallest window.
#[test]
fn the_question_fits() {
    for (at, mut window) in Window::all(&[account(0)]) {
        let mut screen = screen();
        let plan: TvPlan = serde_json::from_value(plan()).unwrap();
        let plan = TvPlan { insecure: true, proxy: "http://proxy.lan:3128".into(), name: "laptop".into(), ..plan };
        let question = Question { ask: TvAsk::default(), plan, kind: Kind::Client };
        screen.state.as_mut().unwrap().question = Some(question);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        for id in ["tv-ask-yes", "app-cancel"] {
            let text = window.i18n.t(id);
            assert!(window.texts().contains(&text.as_str()), "{at}: no {text:?} in {:?}", window.texts());
        }
    }
}
