//! The WebDAV proxy for other programs. Its password is never shown. It is
//! only asked for to copy it, and not kept.

use std::collections::HashMap;
use std::sync::Arc;

use eframe::egui::{Context, Label, Ui};
use serde_json::Value;
use tailsocks_backend::protocol::{DriveProxy, ProxyAuth};
use tailsocks_backend::{Account, Call, Error, Link};

use super::super::super::drive_guard;
use super::super::super::page;
use super::super::super::settings::edit::Action;
use super::super::super::settings::rows::{self, Words};
use super::manager::Manager;
#[cfg(test)]
use super::manager::Refusal;
use crate::design::{Tone, parts};
use crate::disk::Disks;
use crate::errors::Failure;
use crate::system::System;
use crate::ui::{Cx, Job};

mod strip;

/// The layer's name for it, as on Android.
const USER: &str = "tailsocks";

/// What needs an answer first.
#[derive(Clone, Copy, Debug, PartialEq)]
enum Ask {
    Open,
    Write,
    Password,
    Port,
}

impl Ask {
    /// The title, "yes", and what else is said.
    fn texts(self, read_only: bool) -> (&'static str, &'static str, &'static [&'static str]) {
        match self {
            Ask::Open if read_only => (
                "drive-proxy-ask-open",
                "drive-proxy-yes-open",
                &["drive-proxy-can-read", "drive-proxy-who", "drive-proxy-rules", "drive-proxy-store"],
            ),
            Ask::Open => (
                "drive-proxy-ask-open",
                "drive-proxy-yes-open",
                &["drive-proxy-can-write", "drive-proxy-who", "drive-proxy-rules", "drive-proxy-store"],
            ),
            Ask::Write => (
                "drive-proxy-ask-write",
                "drive-proxy-yes-write",
                &["drive-proxy-can-write", "drive-proxy-rules", "drive-proxy-breaks"],
            ),
            Ask::Password => (
                "drive-proxy-ask-password",
                "drive-proxy-yes-new",
                &["drive-proxy-new-password-text", "drive-proxy-breaks"],
            ),
            Ask::Port => {
                ("drive-proxy-ask-port", "drive-proxy-yes-new", &["drive-proxy-new-port-text", "drive-proxy-breaks"])
            }
        }
    }

    fn call(self, id: &str) -> Call {
        Call::DriveProxy {
            id: id.to_owned(),
            on: (self == Ask::Open).then_some(true),
            read_only: (self == Ask::Write).then_some(false),
            allow_redirects: None,
            allow_any_pages: None,
            new_port: self == Ask::Port,
            new_password: self == Ask::Password,
        }
    }
}

fn change(id: &str, on: Option<bool>, read_only: Option<bool>) -> Call {
    Call::DriveProxy {
        id: id.to_owned(),
        on,
        read_only,
        allow_redirects: None,
        allow_any_pages: None,
        new_port: false,
        new_password: false,
    }
}

/// What is so now, as the layer says it.
fn state(cx: &Cx, account: &Account, proxy: &DriveProxy) -> (Tone, String) {
    let (tone, text) = match proxy.state.as_str() {
        _ if cx.view.link != Link::Connected => (Tone::Unknown, "drive-proxy-unknown"),
        "off" => (Tone::Idle, "drive-proxy-off"),
        "starting" => (Tone::Busy, "drive-proxy-starting"),
        "open" if account.state != "Running" => (Tone::Warn, "drive-proxy-waits"),
        "open" if proxy.read_only => (Tone::Good, "drive-proxy-open-read"),
        "open" => (Tone::Good, "drive-proxy-open"),
        "failed" if !proxy.problem.is_empty() => return (Tone::Bad, proxy.problem.clone()),
        _ => (Tone::Unknown, "drive-proxy-unknown"),
    };
    (tone, cx.t(text))
}

/// The reason never holds a part of the answer.
pub(super) fn password(answer: Result<Value, Error>, unclear: String) -> Result<String, Failure> {
    let auth = serde_json::from_value::<ProxyAuth>(answer?);
    auth.ok().map(|auth| auth.password).filter(|password| !password.is_empty()).ok_or(unclear.into())
}

/// Those of all accounts, by their ID. The account can change at any time,
/// also while a call runs or a question is open.
#[derive(Default)]
pub(super) struct Forms(HashMap<String, Form>);

impl Forms {
    pub(super) fn of(&mut self, cx: &Cx, account: &Account) -> &mut Form {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        self.0.entry(account.id.clone()).or_default()
    }

    /// A call, its error or a question is open for this account.
    pub(super) fn holds(&self, ctx: &Context, id: &str) -> bool {
        self.0.get(id).is_some_and(|form| {
            let running = form.change.job.is_some() || form.login.is_some();
            let failed = !form.change.error.is_empty() || !form.error.is_empty();
            let others = form.guards.holds(ctx) || form.manager.holds() || form.disk.holds();
            running || failed || form.asking.is_some() || others
        })
    }

    #[cfg(test)]
    pub(super) fn use_refusal(&mut self, id: &str, refusal: fn() -> Option<&'static str>) {
        self.0.entry(id.to_owned()).or_default().manager.refusal = Refusal(refusal);
    }
}

#[derive(Default)]
pub(super) struct Form {
    /// The last frame with it.
    drawn: u64,
    change: Action,
    /// The password was asked for, to copy it.
    login: Option<Job>,
    error: Failure,
    asking: Option<Ask>,
    guards: drive_guard::Form,
    manager: Manager,
    disk: super::disk::Disk,
}

impl Form {
    pub(super) fn ui(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        (system, disks): (&System, &Arc<Disks>),
        account: &Account,
        proxy: &DriveProxy,
    ) {
        let opened = self.begin(ui, cx);
        let busy = self.change.busy();
        self.switches(ui, cx, account, proxy, busy);
        if !proxy.addr.is_empty() {
            parts::gap(ui);
            self.login_rows(ui, cx, account, proxy, busy);
        }
        parts::gap(ui);
        self.manager.ui(ui, cx, system, (account, proxy), opened);
        parts::gap(ui);
        if self.disk.ui(ui, cx, (system, disks), (account, proxy), opened) {
            self.asking = Some(Ask::Open);
        }
        rows::result(ui, cx, "drive proxy", busy.then_some("drive-proxy-working"), &self.change.error);
        self.error.show(ui, cx);
        self.question(ui, cx, account, proxy, busy);
        parts::gap(ui);
        self.guards.ui(ui, cx, account);
    }

    /// Call it first in each frame in which the page or the strip is drawn.
    /// Returns whether the user has just come to it.
    fn begin(&mut self, ui: &Ui, cx: &Cx) -> bool {
        let frame = ui.ctx().cumulative_frame_nr();
        let opened = self.drawn == 0 || frame > self.drawn + 1;
        if frame > self.drawn + 1 {
            // Nobody expects a question, or that something is copied now.
            (self.login, self.asking, self.disk.pending) = (None, None, None);
        }
        self.drawn = frame;
        if let Some(answer) = self.login.as_ref().and_then(Job::take) {
            self.login = None;
            match password(answer, cx.t("protection-unclear")) {
                Ok(password) => ui.ctx().copy_text(password),
                Err(why) => self.error = why,
            }
        }
        opened
    }

    fn switches(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, proxy: &DriveProxy, busy: bool) {
        let (why, mut send) = (rows::offline(cx), None);
        rows::group(ui, cx, "", busy, |group| {
            let (tone, line) = state(cx, account, proxy);
            let info = ["drive-proxy-hint", "drive-proxy-only", "drive-proxy-closed"];
            let words = Words::new(cx, "drive-proxy", &info).state(tone, line);
            match rows::switch(group, &words.blocked(why.clone()), Some(proxy.on)) {
                Some(true) => self.asking = Some(Ask::Open),
                Some(false) => send = Some(change(&account.id, Some(false), None)),
                None => {}
            }
            let words = Words::new(cx, "drive-proxy-read-only", &["drive-proxy-read-only-hint"]);
            match rows::switch(group, &words.blocked(why.clone()), Some(proxy.read_only)) {
                Some(false) if proxy.on => self.asking = Some(Ask::Write),
                Some(read_only) => send = Some(change(&account.id, None, Some(read_only))),
                None => {}
            }
            if proxy.on && proxy.state == "failed" {
                let words = Words::new(cx, "drive-proxy-again", &[]).blocked(why);
                if group.button(words.row(), &cx.t("files-retry")).clicked() {
                    send = Some(change(&account.id, Some(true), None));
                }
            }
        });
        if let Some(call) = send {
            self.change.send(ui, cx, call);
        }
    }

    /// How another program gets in.
    fn login_rows(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, proxy: &DriveProxy, busy: bool) {
        let (why, copy) = (rows::offline(cx), cx.t("drive-proxy-copy"));
        let address = format!("http://{}/", proxy.addr);
        let (mut get, mut copy_address) = (false, false);
        rows::group(ui, cx, "", busy, |group| {
            let info = ["drive-proxy-programs", "drive-proxy-mac", "drive-proxy-linux", "drive-proxy-windows"];
            let words = Words::new(cx, "drive-proxy-address", &info).line(address.clone());
            copy_address = group.button(words.row(), &copy).clicked();
            group.fact(Words::new(cx, "drive-proxy-user", &[]).line(USER.to_owned()).row());
            let asked = self.login.is_some().then(|| cx.t("app-working"));
            let words = Words::new(cx, "drive-proxy-password", &["drive-proxy-store"]);
            get = group.button(words.blocked(why.clone().or(asked)).row(), &copy).clicked();
            for (title, ask) in [("drive-proxy-new-password", Ask::Password), ("drive-proxy-new-port", Ask::Port)] {
                let words = Words::new(cx, title, &["drive-proxy-breaks"]).blocked(why.clone());
                if group.button(words.row(), &cx.t("drive-proxy-replace")).clicked() {
                    self.asking = Some(ask);
                }
            }
        });
        if copy_address {
            ui.ctx().copy_text(address);
        }
        if get {
            self.error.clear();
            self.login = Some(cx.call(ui, Call::DriveProxyLogin { id: account.id.clone() }));
        }
    }

    fn question(&mut self, ui: &Ui, cx: &Cx, account: &Account, proxy: &DriveProxy, busy: bool) {
        let Some(ask) = self.asking else { return };
        let (title, yes, texts) = ask.texts(proxy.read_only);
        let question = page::Question {
            id: &format!("drive proxy {}", account.id),
            title: &cx.t(title),
            yes: &cx.t(yes),
            cancel: &cx.t("files-cancel"),
            can: cx.view.link == Link::Connected && !busy,
        };
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            for text in texts {
                ui.add_space(4.0);
                ui.add(Label::new(cx.t(text)).wrap());
            }
        });
        if answer == Some(true) {
            self.change.send(ui, cx, ask.call(&account.id));
        }
        if answer == Some(false) {
            self.disk.pending = None; // the disk waited for this
        }
        if answer.is_some() {
            self.asking = None;
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};
    use tailsocks_backend::protocol::Drive;

    use super::super::super::super::nodes::testing::{Window, account};
    use super::super::{Screen, Tab};
    use super::*;
    use crate::experimental::{self, Feature};

    fn with(proxy: DriveProxy) -> Account {
        Account { drive: Some(Drive::default()), drive_proxy: Some(proxy), ..account(0) }
    }

    fn proxy(state: &str) -> DriveProxy {
        DriveProxy { on: state != "off", state: state.into(), addr: "127.0.0.1:20001".into(), ..DriveProxy::default() }
    }

    fn opened(a: Account) -> (Screen, Window) {
        let mut window = Window::new(vec![a]);
        window.size = eframe::egui::vec2(560.0, 1200.0);
        (Screen { open: true, tab: Tab::Proxy, ..Screen::default() }, window)
    }

    /// What was sent since the last time.
    fn params(window: &Window) -> Vec<Value> {
        let calls = window.fake.calls.lock().unwrap().drain(..).collect::<Vec<_>>();
        calls.iter().map(|call| to_value(call).unwrap()["params"].take()).collect()
    }

    #[test]
    fn opening_and_writing_are_asked_first_and_the_rest_is_not() {
        let (mut screen, mut window) = opened(with(DriveProxy { state: "off".into(), ..DriveProxy::default() }));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        assert!(params(&window).is_empty() && !window.shows("http://"), "it has no address yet");
        window.click("WebDAV for other programs", &mut draw);
        assert!(params(&window).is_empty(), "it was only asked");
        for text in ["read, change and delete files", "127.0.0.1", "rules"] {
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
        }
        window.click("Cancel", &mut draw);
        assert!(params(&window).is_empty() && !window.shows("read, change and delete files"));
        window.click("Read only", &mut draw); // it is off, so nothing opens
        assert_eq!(params(&window), [json!({"id": "a1", "read_only": true})]);
        window.change(|a| a.drive_proxy.as_mut().unwrap().read_only = true);
        window.click("WebDAV for other programs", &mut draw);
        assert!(window.shows("only read files") && !window.shows("delete files"), "{:?}", window.texts());
        window.click("Open", &mut draw);
        assert_eq!(params(&window), [json!({"id": "a1", "on": true})]);

        window.change(|a| a.drive_proxy = Some(DriveProxy { read_only: true, ..proxy("open") }));
        window.click("Read only", &mut draw);
        assert!(params(&window).is_empty() && window.shows("read, change and delete files"));
        window.click("Allow changes", &mut draw);
        assert_eq!(params(&window), [json!({"id": "a1", "read_only": false})]);
        window.click("WebDAV for other programs", &mut draw);
        assert_eq!(params(&window), [json!({"id": "a1", "on": false})], "closing needs no question");
    }

    #[test]
    fn the_password_is_only_copied_and_never_drawn() {
        let (mut screen, mut window) = opened(with(proxy("open")));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("http://127.0.0.1:20001/") && window.shows("tailsocks"), "{:?}", window.texts());
        window.click_named("Copy: Address", &mut draw);
        assert_eq!(window.copied.as_deref(), Some("http://127.0.0.1:20001/"));
        assert!(params(&window).is_empty(), "nobody has asked for the password");
        let secret = json!({"user": "tailsocks", "password": "the-secret"});
        window.fake.answers.lock().unwrap().push(Ok(secret));
        window.click_named("Copy: Password", &mut draw);
        assert_eq!(params(&window), [json!({"id": "a1"})]);
        assert_eq!(window.copied.as_deref(), Some("the-secret"));
        assert!(!window.shows("the-secret"));
        window.fake.answers.lock().unwrap().push(Ok(json!({"password": 5, "x": "the-secret"})));
        window.click_named("Copy: Password", &mut draw);
        assert!(!window.shows("the-secret") && window.shows("answer"), "{:?}", window.texts());

        params(&window);
        for (name, yes) in [("Replace…: New password", "new_password"), ("Replace…: New port", "new_port")] {
            window.click_named(name, &mut draw);
            assert!(params(&window).is_empty(), "{name} was only asked");
            window.click("Replace", &mut draw);
            assert_eq!(params(&window), [json!({"id": "a1", yes: true})]);
        }
    }

    #[test]
    fn says_only_what_the_layer_says() {
        let connected = |state: &str| Account { state: state.into(), ..with(proxy("open")) };
        let failed = DriveProxy { problem: "the port is in use by x".into(), ..proxy("failed") };
        for (a, text) in [
            (connected("Running"), "Open, with changes"),
            (connected("Stopped"), "not connected"),
            (with(DriveProxy { read_only: true, ..proxy("open") }), "Open, read only"),
            (with(DriveProxy { on: true, ..proxy("off") }), "Closed"),
            (with(proxy("starting")), "Waiting"),
            (with(failed), "the port is in use by x"),
            (with(proxy("something new")), "not known"),
        ] {
            let (mut screen, mut window) = opened(a);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
            window.settle(&mut draw);
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
            let again = window.shows("Try again");
            assert_eq!(again, text.contains("in use"));
            if again {
                window.click("Try again", &mut draw);
                assert_eq!(params(&window), [json!({"id": "a1", "on": true})]);
            }
        }
        let (mut screen, mut window) = opened(with(proxy("open")));
        window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
        window.click("WebDAV for other programs", &mut |ui, cx| screen.ui(ui, cx));
        assert!(params(&window).is_empty() && !window.shows("Open, with changes"), "{:?}", window.texts());
    }

    #[test]
    fn an_error_is_shown_and_an_older_layer_has_no_such_page() {
        let (mut screen, mut window) = opened(with(proxy("open")));
        let failed = Error { reason_code: String::new(), code: "failed".into(), message: "it is not certain".into() };
        window.fake.answers.lock().unwrap().push(Err(failed));
        window.click("WebDAV for other programs", &mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("it is not certain"), "{:?}", window.texts());

        window.change(|a| a.drive_proxy = None);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(!window.shows("Other programs") && !window.shows("WebDAV"), "{:?}", window.texts());
    }

    #[test]
    fn a_question_a_call_and_its_error_stay_with_their_account() {
        let (mut screen, mut window) = opened(with(proxy("open")));
        let closed = Account { id: "a2".into(), ..with(DriveProxy { on: false, ..proxy("off") }) };
        let both = vec![with(proxy("open")), closed];
        window.fake.view.lock().unwrap().snapshot =
            std::sync::Arc::new(tailsocks_backend::Snapshot { seq: 2, accounts: both, ..Default::default() });
        let title = "WebDAV for other programs";
        let failed = Error { reason_code: String::new(), code: "failed".into(), message: "it is not certain".into() };
        window.fake.answers.lock().unwrap().push(Err(failed));
        window.click(title, &mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("it is not certain"), "{:?}", window.texts());
        window.account = Some("a2".into());
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(!window.shows("it is not certain"), "{:?}", window.texts());

        // Its call runs, and it has asked for its password to copy it.
        let form = screen.proxy.0.get_mut("a1").unwrap();
        (form.change.job, form.login) = (Some(Job::default()), Some(Job::default()));
        params(&window);
        window.click(title, &mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("Open the shared folders"), "the other one's call does not block it");
        window.account = Some("a1".into());
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(!window.shows("Open the shared folders"), "nobody has asked this: {:?}", window.texts());
        window.click(title, &mut |ui, cx| screen.ui(ui, cx));
        let form = &screen.proxy.0["a1"];
        assert!(form.change.job.is_some() && form.login.is_none(), "nobody expects a copy any more");
        assert!(params(&window).is_empty() && window.shows("it is not certain"), "{:?}", window.texts());
        window.account = Some("a2".into());
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(!window.shows("Open the shared folders"), "nobody expects it any more");
        window.click(title, &mut |ui, cx| screen.ui(ui, cx));
        window.click("Open", &mut |ui, cx| screen.ui(ui, cx));
        assert_eq!(params(&window), [json!({"id": "a2", "on": true})]);
    }

    /// Its tab needs the switch of the experimental feature, or that it was
    /// set up. An open page stays, but only for its account.
    #[test]
    fn its_tab_is_hidden_until_it_is_wanted() {
        let off = || with(DriveProxy { state: "off".into(), ..DriveProxy::default() });
        let show = |window: &mut Window, screen: &mut Screen, on: bool| {
            let mut switches = experimental::Switches::default();
            switches.set(Feature::WebDav, on);
            window.settle(&mut |ui, cx| {
                experimental::publish(ui.ctx(), switches, false);
                screen.ui(ui, cx);
            });
            (window.shows("Other programs"), screen.tab == Tab::Proxy)
        };
        let older = DriveProxy { state: "something new".into(), ..DriveProxy::default() };
        for (a, shown) in [(off(), false), (with(proxy("open")), true), (with(older), true)] {
            let (mut screen, mut window) = opened(a);
            assert_eq!(show(&mut window, &mut screen, false), (shown, shown), "{:?}", window.texts());
        }

        let (mut screen, mut window) = opened(off());
        let both = vec![off(), Account { id: "a2".into(), ..off() }];
        window.fake.view.lock().unwrap().snapshot =
            std::sync::Arc::new(tailsocks_backend::Snapshot { seq: 2, accounts: both, ..Default::default() });
        assert_eq!(show(&mut window, &mut screen, true), (true, true));
        assert_eq!(show(&mut window, &mut screen, false), (true, true), "its page is open");
        assert!(window.shows("WebDAV for other programs"), "{:?}", window.texts());
        window.account = Some("a2".into());
        assert_eq!(show(&mut window, &mut screen, false), (false, false), "nobody has opened this one");
        window.account = Some("a1".into());
        assert_eq!(show(&mut window, &mut screen, false), (false, false), "the user has left it");

        // Closing the page leaves it too, but an error stays.
        assert!(show(&mut window, &mut screen, true).0);
        screen.tab = Tab::Proxy;
        show(&mut window, &mut screen, true);
        screen.close();
        screen.open = true;
        assert_eq!(show(&mut window, &mut screen, false), (false, false), "{:?}", window.texts());
        screen.proxy.0.get_mut("a1").unwrap().change.error = Failure::from("it is not certain".to_owned());
        assert!(show(&mut window, &mut screen, false).0, "{:?}", window.texts());
        screen.proxy.0.get_mut("a1").unwrap().change = Action { job: Some(Job::default()), ..Action::default() };
        assert!(show(&mut window, &mut screen, false).0, "its call runs: {:?}", window.texts());
        assert!(params(&window).iter().all(|params| params.get("on").is_none()), "nothing was opened");
    }

    /// The same switches as in the settings, for this account.
    #[test]
    fn its_protections_are_there_too() {
        let (mut screen, mut window) = opened(with(proxy("open")));
        window.click("Block redirects from devices", &mut |ui, cx| screen.ui(ui, cx));
        assert!(params(&window).is_empty() && window.shows("Allow redirects from devices?"));
        window.click("Turn off", &mut |ui, cx| screen.ui(ui, cx));
        assert_eq!(params(&window), [json!({"id": "a1", "allow_redirects": true})]);
    }

    #[test]
    fn everything_fits() {
        let failed = DriveProxy { problem: "a long reason ".repeat(12), ..proxy("failed") };
        for a in [with(failed), with(proxy("open"))] {
            for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
                let (mut screen, _) = opened(a.clone());
                let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
                assert!(seen.contains(&window.i18n.t("drive-proxy-address")), "{at}: {seen:?}");
            }
        }
        for ask in [Ask::Open, Ask::Write, Ask::Password, Ask::Port] {
            for (at, mut window) in Window::all(&[with(proxy("open"))]) {
                let (mut screen, _) = opened(with(proxy("open")));
                window.settle(&mut |ui, cx| screen.ui(ui, cx));
                screen.proxy.0.get_mut("a1").unwrap().asking = Some(ask);
                window.settle(&mut |ui, cx| screen.ui(ui, cx));
                let yes = window.i18n.t(ask.texts(false).1);
                assert!(window.shows(&yes), "{at} {ask:?}: no {yes:?} in {:?}", window.texts());
                let cancel = window.i18n.t("files-cancel");
                window.click(&cancel, &mut |ui, cx| screen.ui(ui, cx));
                assert!(screen.proxy.0["a1"].asking.is_none(), "{at} {ask:?}");
            }
        }
    }
}
