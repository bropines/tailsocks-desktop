use std::sync::Mutex;

use serde_json::{Value, json, to_value};
use tailsocks_backend::protocol::Drive;

use super::super::super::super::nodes::testing::{Window, account};
use super::super::{Screen, Tab};
use super::*;
use crate::disk::{Missing, Sys};

const CONNECT: &str = "Connect: Disk";

/// A pretended system, which says what it was asked.
#[derive(Default)]
struct Fake {
    mounted: Mutex<Vec<Mounted>>,
    asked: Mutex<Vec<String>>,
    missing: Mutex<Option<Missing>>,
    fails: Mutex<Option<String>>,
    refuses: Mutex<Option<String>>,
    report: Mutex<Option<String>>,
}

impl Sys for Fake {
    fn missing(&self) -> Option<Missing> {
        *self.missing.lock().unwrap()
    }

    fn mounted(&self) -> Result<Vec<Mounted>, String> {
        Ok(self.mounted.lock().unwrap().clone())
    }

    fn connect(&self, request: &Request) -> Result<Mounted, String> {
        self.asked.lock().unwrap().push(format!("connect {} {}", request.addr, request.password.expose()));
        if let Some(why) = self.fails.lock().unwrap().clone() {
            return Err(why);
        }
        let disk = Mounted { port: request.addr.port(), path: "/Volumes/127.0.0.1".into() };
        self.mounted.lock().unwrap().push(disk.clone());
        Ok(disk)
    }

    fn disconnect(&self, disk: &Mounted) -> Result<(), String> {
        self.asked.lock().unwrap().push(format!("disconnect {}", disk.port));
        if let Some(why) = self.refuses.lock().unwrap().clone() {
            return Err(why);
        }
        self.mounted.lock().unwrap().retain(|d| d != disk);
        Ok(())
    }

    fn forces(&self) -> bool {
        true
    }

    fn force(&self, disk: &Mounted) -> Result<(), String> {
        self.asked.lock().unwrap().push(format!("force {}", disk.port));
        self.mounted.lock().unwrap().retain(|d| d != disk);
        Ok(())
    }

    fn report(&self, _port: u16) -> Option<String> {
        self.report.lock().unwrap().clone()
    }
}

fn proxy(state: &str) -> DriveProxy {
    DriveProxy { on: state != "off", state: state.into(), addr: "127.0.0.1:20001".into(), ..DriveProxy::default() }
}

fn opened(proxy: DriveProxy) -> (Screen, Window, Arc<Fake>) {
    let a = Account { drive: Some(Drive::default()), drive_proxy: Some(proxy), ..account(0) };
    let mut window = Window::new(vec![a]);
    window.size = eframe::egui::vec2(560.0, 1800.0);
    let fake = Arc::new(Fake::default());
    let mut screen = Screen { open: true, tab: Tab::Proxy, ..Screen::default() };
    screen.disks = Arc::new(Disks::with(fake.clone(), None));
    screen.system.show = |_, _, _| Task::done(Ok(()));
    (screen, window, fake)
}

fn params(window: &Window) -> Vec<Value> {
    let calls = window.fake.calls.lock().unwrap().drain(..).collect::<Vec<_>>();
    calls.iter().map(|call| to_value(call).unwrap()["params"].take()).collect()
}

/// Draws until the window shows it: the system answers on another thread.
fn until(window: &mut Window, screen: &mut Screen, text: &str) {
    let limit = Instant::now() + Duration::from_secs(5);
    while Instant::now() < limit {
        screen.disks.stale();
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        if window.shows(text) {
            return;
        }
        std::thread::sleep(Duration::from_millis(20));
    }
    panic!("no {text:?} in {:?}", window.texts());
}

#[test]
fn connects_with_the_password_of_the_layer_and_shows_what_the_system_says() {
    let (mut screen, mut window, fake) = opened(proxy("open"));
    until(&mut window, &mut screen, "Not connected");
    params(&window);
    window.fake.answers.lock().unwrap().push(Ok(json!({"user": "tailsocks", "password": "the-secret"})));
    window.click_named(CONNECT, &mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(params(&window), [json!({"id": "a1"})], "the password was asked for");
    until(&mut window, &mut screen, "/Volumes/127.0.0.1");
    assert_eq!(std::mem::take(&mut *fake.asked.lock().unwrap()), ["connect 127.0.0.1:20001 the-secret"]);
    assert!(!window.shows("the-secret") && window.copied.is_none(), "it is neither shown nor copied");

    window.click("Disconnect", &mut |ui, cx| screen.ui(ui, cx));
    until(&mut window, &mut screen, "Not connected");
    assert_eq!(*fake.asked.lock().unwrap(), ["disconnect 20001"]);
}

/// The disk of another program or of a click elsewhere is shown too.
#[test]
fn state_comes_from_the_system_and_not_from_the_click() {
    let (mut screen, mut window, fake) = opened(proxy("open"));
    *fake.mounted.lock().unwrap() = vec![Mounted { port: 20001, path: "/Volumes/127.0.0.1-1".into() }];
    until(&mut window, &mut screen, "/Volumes/127.0.0.1-1");
    fake.mounted.lock().unwrap().clear();
    until(&mut window, &mut screen, "Not connected");

    *fake.fails.lock().unwrap() = Some("the proxy did not accept the password".into());
    window.fake.answers.lock().unwrap().push(Ok(json!({"user": "tailsocks", "password": "x"})));
    window.click_named(CONNECT, &mut |ui, cx| screen.ui(ui, cx));
    until(&mut window, &mut screen, "did not accept the password");
    assert!(window.shows("Not connected"));
}

#[test]
fn a_closed_proxy_is_asked_for_and_opened_first() {
    let (mut screen, mut window, fake) = opened(proxy("off"));
    until(&mut window, &mut screen, "Not connected");
    params(&window);
    window.click_named(CONNECT, &mut |ui, cx| screen.ui(ui, cx));
    assert!(window.shows("read, change and delete files"), "the same question: {:?}", window.texts());
    window.click("Cancel", &mut |ui, cx| screen.ui(ui, cx));
    window.change(|a| a.drive_proxy = Some(proxy("open")));
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(params(&window).is_empty(), "nothing after a no");

    window.change(|a| a.drive_proxy = Some(proxy("off")));
    window.click_named(CONNECT, &mut |ui, cx| screen.ui(ui, cx));
    window.click("Open", &mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(params(&window), [json!({"id": "a1", "on": true})]);
    window.change(|a| a.drive_proxy = Some(proxy("starting")));
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert!(params(&window).is_empty(), "it waits for the proxy");
    window.fake.answers.lock().unwrap().push(Ok(json!({"user": "tailsocks", "password": "the-secret"})));
    window.change(|a| a.drive_proxy = Some(proxy("open")));
    window.settle(&mut |ui, cx| screen.ui(ui, cx));
    assert_eq!(params(&window), [json!({"id": "a1"})]);
    until(&mut window, &mut screen, "/Volumes/127.0.0.1");
    assert_eq!(fake.asked.lock().unwrap().len(), 1);
}

#[test]
fn says_why_it_cannot_connect_and_where_winfsp_is() {
    for (proxy, state, missing, text) in [
        (proxy("open"), "Stopped", None, "the account is not connected"),
        (proxy("failed"), "Running", None, "Open the proxy above first"),
        (DriveProxy { addr: "192.168.1.5:1".into(), ..proxy("open") }, "Running", None, "not one of this computer"),
        (proxy("open"), "Running", Some(Missing::Gio), "gio is missing"),
        (proxy("open"), "Running", Some(Missing::WinFsp), "WinFsp is not installed"),
    ] {
        let (mut screen, mut window, fake) = opened(proxy);
        *fake.missing.lock().unwrap() = missing;
        window.change(|a| a.state = state.into());
        until(&mut window, &mut screen, text);
        window.click_named(CONNECT, &mut |ui, cx| screen.ui(ui, cx));
        assert!(params(&window).iter().all(|p| p != &json!({"id": "a1"})), "{text}: no password was asked for");
        assert!(fake.asked.lock().unwrap().is_empty(), "{text}");
        if missing == Some(Missing::WinFsp) {
            window.click_named("Download…: WinFsp", &mut |ui, cx| screen.ui(ui, cx));
            assert_eq!(window.opened, ["https://winfsp.dev/rel/"]);
        }
    }
}

#[test]
fn disconnecting_by_itself_is_a_setting() {
    let (mut screen, mut window, _fake) = opened(proxy("open"));
    until(&mut window, &mut screen, "Disconnect when the account stops");
    assert!(screen.disks.disconnects(), "on by default");
    window.click("Disconnect when the account stops", &mut |ui, cx| screen.ui(ui, cx));
    assert!(!screen.disks.disconnects());
}

/// The PC run: a disconnect with an open file removed the drive at once. Now
/// the helper refuses, the reason is shown, and it can be forced.
#[test]
fn a_refused_disconnect_says_why_and_can_be_forced() {
    let (mut screen, mut window, fake) = opened(proxy("open"));
    *fake.mounted.lock().unwrap() = vec![Mounted { port: 20001, path: "T:\\".into() }];
    *fake.report.lock().unwrap() = Some("write: PUT /tn/d/s/a.txt: 507 Insufficient Storage".into());
    until(&mut window, &mut screen, "did not reach the device: write: PUT /tn/d/s/a.txt: 507");
    assert!(!window.shows("Disconnect anyway"), "only after a refusal");

    *fake.refuses.lock().unwrap() = Some("1 file(s) are still open: \\tn\\d\\s\\a.txt".into());
    window.click("Disconnect", &mut |ui, cx| screen.ui(ui, cx));
    until(&mut window, &mut screen, "1 file(s) are still open");
    until(&mut window, &mut screen, "Disconnect anyway");
    window.click_named("Disconnect: Disconnect anyway", &mut |ui, cx| screen.ui(ui, cx));
    until(&mut window, &mut screen, "Not connected");
    assert_eq!(*fake.asked.lock().unwrap(), ["disconnect 20001", "force 20001"]);
    assert!(!window.shows("Disconnect anyway"));
}
