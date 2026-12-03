//! The QR code, the events, the command and the form that is filled in.

use std::sync::Arc;

use eframe::egui::{Event, vec2};
use serde_json::{json, to_value};
use tailsocks_backend::Error;

use super::super::nodes::testing::{Window, account};
use super::*;
use crate::scan::tailcat::tests::address;

/// A client, and servers for a list, for anyone, and for what is not known.
fn all() -> Vec<TailcatTunnel> {
    let tunnel = |id: &str, kind: &str, access: &str| TailcatTunnel {
        id: id.into(),
        name: format!("The tunnel {id}"),
        kind: kind.into(),
        state: "stopped".into(),
        access: access.into(),
        address: kind == "server",
        targets: if kind == "server" { vec!["127.0.0.1:22".into()] } else { vec![] },
        ..TailcatTunnel::default()
    };
    vec![
        tunnel("client", "client", ""),
        tunnel("listed", "server", "listed"),
        tunnel("anyone", "server", "anyone"),
        tunnel("newer", "server", "newer"),
    ]
}

fn change(window: &Window, change: impl FnOnce(&mut Vec<TailcatTunnel>)) {
    let mut view = window.fake.view.lock().unwrap();
    let mut snapshot = (*view.snapshot).clone();
    change(&mut snapshot.tailcat.get_or_insert_default().tunnels);
    view.snapshot = Arc::new(snapshot);
}

fn window() -> Window {
    let second = tailsocks_backend::Account { id: "a2".into(), ..account(0) };
    let mut window = Window::new(vec![account(0), second]);
    window.size = vec2(670.0, 1400.0);
    change(&window, |tunnels| *tunnels = all());
    window
}

fn sent(window: &Window) -> Vec<Value> {
    let calls = std::mem::take(&mut *window.fake.calls.lock().unwrap());
    calls.iter().map(|call| to_value(call).unwrap()).collect()
}

fn answer(window: &Window, answer: Result<Value, Error>) {
    window.fake.answers.lock().unwrap().push(answer);
}

fn on(id: &str) -> Screen {
    Screen { open: true, part: Part::Tunnel(id.into()), ..Screen::default() }
}

/// The window, as it draws the page.
fn draw(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx) {
    screen.watch(ui.ctx(), false, *cx.page == Page::Apps);
    screen.ui(ui, cx);
}

/// Opens the code of a tunnel.
fn shown(id: &str) -> (Screen, Window) {
    let (mut screen, mut window) = (on(id), window());
    window.page = Page::Apps;
    answer(&window, Ok(json!({ "text": address() })));
    window.click("Show…", &mut |ui, cx| draw(&mut screen, ui, cx));
    if id != "listed" {
        window.click("Show the code", &mut |ui, cx| draw(&mut screen, ui, cx));
    }
    assert!(screen.code.is_some() && window.shows("Close"), "{id}: {:?}", window.texts());
    assert!(window.shows(&format!("Address of “The tunnel {id}”")), "{id}: {:?}", window.texts());
    (screen, window)
}

#[test]
fn a_code_needs_a_click_and_a_yes_unless_there_is_a_list() {
    for (id, access, risk) in [
        ("listed", "listed", ""),
        ("anyone", "anyone", "127.0.0.1:22"),
        ("newer", "newer", "127.0.0.1:22"),
        ("client", "", "does not know whom that server lets in"),
    ] {
        let (mut screen, mut window) = (on(id), window());
        window.page = Page::Apps;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| draw(&mut screen, ui, cx);
        window.settle(&mut draw);
        assert!(sent(&window).is_empty(), "{id}: not without a click");
        answer(&window, Ok(json!({ "text": address() })));
        if !risk.is_empty() {
            window.click("Show…", &mut draw);
            assert!(window.shows("Show the code with the secret address?") && window.shows(risk), "{id}");
            assert!(sent(&window).is_empty(), "{id}: it was only asked");
            window.click("Cancel", &mut draw);
            assert!(sent(&window).is_empty() && !window.shows("Close"), "{id}");
            window.click("Show…", &mut draw);
            window.click("Show the code", &mut draw);
        } else {
            window.click("Show…", &mut draw);
        }
        let mut params = json!({"id": id, "what": "address", "for": access});
        if access.is_empty() {
            params.as_object_mut().unwrap().remove("for");
        }
        assert_eq!(sent(&window), [json!({"method": "tailcat.copy", "params": params})], "{id}");
        assert!(window.shows("Close") && !window.shows(&address()[..10]), "{id}: {:?}", window.texts());
        assert!(window.copied.is_none(), "{id}: it is not copied");
        let alone = window.shows("This code alone is not enough");
        assert_eq!(alone, risk.is_empty(), "{id}: {:?}", window.texts());
        window.click("Close", &mut draw);
        assert!(!window.shows("Close"), "{id}");
        assert!(screen.code.is_none(), "{id}");
    }
}

/// Each of them ends the code at once, and it does not come back.
#[test]
fn a_code_ends_when_it_is_not_seen_or_not_true() {
    type End = fn(&mut Screen, &mut Window);
    let ends: [(&str, End); 13] = [
        ("CONTROL: nothing", |_, _| {}),
        ("the window is hidden", |screen, window| {
            window.frame(vec![], &mut |ui, _| screen.watch(ui.ctx(), true, true));
        }),
        ("another page", |screen, window| {
            window.frame(vec![], &mut |ui, _| screen.watch(ui.ctx(), false, false));
        }),
        ("the window is minimized", |screen, window| {
            window.minimized = Some(true);
            window.frame(vec![], &mut |ui, _| screen.watch(ui.ctx(), false, true));
            window.minimized = None;
        }),
        ("the window is covered", |screen, window| {
            window.occluded = Some(true);
            window.frame(vec![], &mut |ui, _| screen.watch(ui.ctx(), false, true));
            window.occluded = None;
        }),
        ("the tunnel is left", |screen, _| {
            screen.show(Part::List);
            screen.part = Part::Tunnel("anyone".into());
        }),
        ("the page is closed", |screen, window| {
            screen.open = false;
            window.frame(vec![], &mut |ui, _| screen.watch(ui.ctx(), false, true));
            screen.open = true;
        }),
        ("another account", |_, window| window.account = Some("a2".into())),
        ("no layer", |_, window| window.fake.view.lock().unwrap().link = Link::Connecting),
        ("another access", |_, window| change(window, |all| all[2].access = "listed".into())),
        ("another port", |_, window| change(window, |all| all[2].targets.push("127.0.0.1:80".into()))),
        ("no address", |_, window| change(window, |all| all[2].address = false)),
        ("no tunnel", |_, window| change(window, |all| _ = all.remove(2))),
    ];
    for (n, (what, end)) in ends.into_iter().enumerate() {
        let (mut screen, mut window) = shown("anyone");
        end(&mut screen, &mut window);
        window.frame(vec![], &mut |ui, cx| draw(&mut screen, ui, cx));
        assert_eq!(screen.code.is_some(), n == 0, "{what}");
        (window.account, window.fake.view.lock().unwrap().link) = (Some("a1".into()), Link::Connected);
        change(&window, |tunnels| *tunnels = all());
        window.settle(&mut |ui, cx| draw(&mut screen, ui, cx));
        assert_eq!(window.shows("Close"), n == 0, "{what}: {:?}", window.texts());
    }
}

/// The address comes a moment later. Until then the same things count.
#[test]
fn a_late_address_is_not_shown() {
    let wanted = |screen: &mut Screen, window: &mut Window| {
        window.frame(vec![], &mut |ui, cx| {
            screen.wanted = Some(Wanted::new(cx, &all()[2]));
            let (job, reply) = Job::with_reply(ui);
            screen.job = Some((Doing::Code, job));
            reply(Ok(json!({ "text": address() })));
        });
    };
    let (mut screen, mut window) = (on("anyone"), window());
    window.page = Page::Apps;
    wanted(&mut screen, &mut window);
    window.settle(&mut |ui, cx| draw(&mut screen, ui, cx));
    assert!(screen.code.is_some(), "CONTROL: it is shown");

    let (mut screen, mut window) = (on("anyone"), self::window());
    wanted(&mut screen, &mut window);
    window.frame(vec![], &mut |ui, _| screen.watch(ui.ctx(), true, true));
    window.page = Page::Apps;
    window.settle(&mut |ui, cx| draw(&mut screen, ui, cx));
    assert!(screen.code.is_none(), "the window was hidden");

    let (mut screen, mut window) = (on("anyone"), self::window());
    window.page = Page::Apps;
    wanted(&mut screen, &mut window);
    screen.part = Part::Tunnel("listed".into());
    window.settle(&mut |ui, cx| draw(&mut screen, ui, cx));
    assert!(screen.code.is_none(), "another tunnel is open");

    // A question about what is not so any more goes too.
    let (mut screen, mut window) = (on("anyone"), self::window());
    window.page = Page::Apps;
    window.click("Show…", &mut |ui, cx| draw(&mut screen, ui, cx));
    assert!(window.shows("Show the code"), "CONTROL: it is asked");
    change(&window, |all| all[2].targets.push("127.0.0.1:80".into()));
    window.settle(&mut |ui, cx| draw(&mut screen, ui, cx));
    assert!(!window.shows("Show the code"), "{:?}", window.texts());
    assert!(sent(&window).is_empty());
}

#[test]
fn a_refused_or_long_address_says_so() {
    let (mut screen, mut window) = (on("listed"), window());
    window.page = Page::Apps;
    let refused = Error {
        reason_code: String::new(),
        code: "wrong_state".into(),
        message: "whom the server lets in has changed".into(),
    };
    answer(&window, Err(refused));
    window.click("Show…", &mut |ui, cx| draw(&mut screen, ui, cx));
    assert!(window.shows("whom the server lets in has changed") && !window.shows("Close"), "{:?}", window.texts());
    for text in [format!("tc{}", "a".repeat(300)), "https://example.com/".into()] {
        answer(&window, Ok(json!({ "text": text })));
        window.click("Show…", &mut |ui, cx| draw(&mut screen, ui, cx));
        assert!(window.shows("too long for a QR code"), "{:?}", window.texts());
        window.click("Close", &mut |ui, cx| draw(&mut screen, ui, cx));
    }
}

#[test]
fn the_command_is_only_copied_after_a_click() {
    for id in ["client", "listed"] {
        let (mut screen, mut window) = (on(id), window());
        let text = format!("tailcat forward {} 22", address());
        answer(&window, Ok(json!({ "text": text })));
        window.click_named("Copy: tailcat command", &mut |ui, cx| screen.ui(ui, cx));
        assert_eq!(sent(&window), [json!({"method": "tailcat.copy", "params": {"id": id, "what": "command"}})]);
        assert_eq!(window.copied.as_deref(), Some(text.as_str()));
        assert!(!window.shows(&address()[..10]));
    }
}

#[test]
fn events_are_only_asked_for_after_a_click_and_a_change() {
    let (mut screen, mut window) = (on("client"), window());
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.settle(&mut draw);
    assert!(sent(&window).is_empty());
    let first = json!({"at": 1, "state": "starting"});
    answer(&window, Ok(json!({ "events": [first] })));
    window.click("Show", &mut draw);
    let call = json!({"method": "tailcat.log", "params": {"id": "client"}});
    assert_eq!(sent(&window), std::slice::from_ref(&call));
    assert!(window.shows("Connecting"), "{:?}", window.texts());
    window.settle(&mut draw);
    change(&window, |all| (all[0].active, all[0].served) = (1, 2));
    window.settle(&mut draw);
    assert!(sent(&window).is_empty(), "these are no events");
    let more = json!([
        first, {"at": 2, "state": "connected", "path": "direct"}, {"at": 3, "state": "waiting", "problem": "the reason"},
    ]);
    answer(&window, Ok(json!({ "events": more })));
    change(&window, |all| all[0].state = "waiting".into());
    window.settle(&mut draw);
    assert_eq!(sent(&window), [call]);
    for text in ["Connected, directly", "the reason"] {
        assert!(window.shows(text), "{text}: {:?}", window.texts());
    }
    window.click("Hide", &mut draw);
    change(&window, |all| all[0].state = "stopped".into());
    window.settle(&mut draw);
    assert!(sent(&window).is_empty() && !window.shows("the reason"), "nobody looks");
}

/// What is saved after the form, its name and "Save".
fn save(window: &mut Window, screen: &mut Screen) -> Vec<Value> {
    let Part::Form(form) = &mut screen.part else { panic!("the form is not open") };
    form.set_name("New");
    window.click("Save", &mut |ui, cx| screen.ui(ui, cx));
    sent(window)
}

#[test]
fn what_is_pasted_only_fills_in_the_form() {
    let (mut screen, mut window) = (Screen::default(), window());
    screen.show(Part::Form(Box::default()));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    let paste = |text: &str| vec![Event::Paste(text.replace("ADDR", &address()))];
    window.settle(&mut draw);
    window.frame(paste("tailcat socks ADDR"), &mut draw);
    window.settle(&mut draw);
    assert!(!window.shows("Filled in"), "nobody has asked for it");

    window.click("Paste", &mut draw);
    window.frame(paste("tailcat ssh ADDR"), &mut draw);
    window.settle(&mut draw);
    assert!(window.shows("Only “tailcat forward” and “tailcat socks”"), "{:?}", window.texts());
    window.click("Paste", &mut draw);
    assert!(!window.shows("Only “tailcat"), "the old answer is gone");
    window.time += 2.0;
    window.settle(&mut draw);
    assert!(window.shows("There is no text in the clipboard"), "{:?}", window.texts());

    window.click("Paste", &mut draw);
    let text = "tailcat forward ADDR 8080 81:80\ntailcat socks --listen=127.0.0.1:1234 ADDR";
    window.frame(paste(text), &mut draw);
    window.settle(&mut draw);
    assert!(window.shows("Filled in") && window.shows("8080, 81:80") && window.shows("1234"), "{:?}", window.texts());
    assert!(!window.shows(&address()[..10]), "the address is a secret");
    assert!(sent(&window).is_empty(), "nothing is saved or started");
    let params = json!({
        "name": "New", "kind": "client", "address": address(), "forwards": "8080, 81:80", "socks": 1234,
    });
    assert_eq!(save(&mut window, &mut screen), [json!({"method": "tailcat.save", "params": params})]);
}

/// A field with one line would join the two commands.
#[test]
fn a_command_can_be_pasted_into_the_field_for_the_address() {
    let (mut screen, mut window) = (Screen::default(), window());
    screen.show(Part::Form(Box::default()));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_id(paste::address_id(), &mut draw);
    window.frame(vec![Event::Paste(format!("tailcat forward {0} 80\ntailcat socks {0}", address()))], &mut draw);
    window.settle(&mut draw);
    let Part::Form(form) = &screen.part else { panic!("the form is not open") };
    assert!(form.has(&address(), "80", "1080"));

    screen.show(Part::Form(Box::default()));
    let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
    window.click_id(paste::address_id(), &mut draw);
    window.frame(vec![Event::Paste(address())], &mut draw);
    let Part::Form(form) = &screen.part else { panic!("the form is not open") };
    assert!(form.has(&address(), "", ""), "CONTROL: an address is pasted as usual");
}

#[test]
fn a_code_fills_in_a_new_form_and_a_late_answer_does_not_replace_it() {
    let found = || Found { address: address(), forwards: "22".into(), socks: None };
    let (mut screen, mut window) = (on("client"), window());
    window.frame(vec![], &mut |ui, _| {
        let (job, reply) = Job::with_reply(ui);
        screen.job = Some((Doing::Save, job));
        screen.fill(found());
        reply(Ok(json!({"id": "client"})));
    });
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(screen.open && matches!(&screen.part, Part::Form(form) if form.has(&address(), "22", "")));
    assert!(window.shows("Enter a name") && !window.shows(&address()[..10]), "{:?}", window.texts());
    assert!(sent(&window).is_empty(), "nothing is saved or started");
    answer(&window, Ok(json!({"id": "client"})));
    let params = json!({"name": "New", "kind": "client", "address": address(), "forwards": "22"});
    assert_eq!(save(&mut window, &mut screen), [json!({"method": "tailcat.save", "params": params})]);
    assert!(matches!(&screen.part, Part::Tunnel(id) if id == "client"), "the next answer counts");
}

#[test]
fn all_of_it_fits() {
    for (at, mut window) in Window::all(&[account(0)]) {
        change(&window, |tunnels| *tunnels = all());
        for id in ["client", "anyone"] {
            let mut screen = Screen { events: events::testing(id), ..on(id) };
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            for text in ["cat-command", "cat-qr", "cat-events"] {
                assert!(seen.contains(&window.i18n.t(text)), "{at}: no {text}: {seen:?}");
            }
        }
        for why in paste::testing::ALL {
            let mut form = Form::default();
            form.paste_result(Err(why));
            let mut screen = Screen { open: true, part: Part::Form(Box::new(form)), ..Screen::default() };
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            assert!(seen.contains(&window.i18n.t(why)), "{at}: {why}: {seen:?}");
        }
        // Its button stays in the window, however high the code is.
        let mut screen = on("anyone");
        window.frame(vec![], &mut |_, cx| {
            screen.code = Some(code::Shown::new(Wanted::new(cx, &all()[2]), &address()));
        });
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        let close = window.i18n.t("devices-exit-close");
        assert!(window.shows(&close), "{at}: {:?}", window.texts());
        window.click(&close, &mut |ui, cx| screen.ui(ui, cx));
        assert!(screen.code.is_none(), "{at}");
    }
}
