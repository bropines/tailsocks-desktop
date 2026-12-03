//! How the traffic to the devices goes. It changes all the time, so it is not
//! in the snapshot: this asks for it, but only while somebody sees it.
//! Nothing here runs in the background. Without frames there are no questions.

use std::collections::HashMap;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use eframe::egui::Ui;
use serde_json::Value;
use tailsocks_backend::protocol::{self, DeviceTraffic, SpeedReading};
use tailsocks_backend::{Account, Call, Error};

use super::nodes;
use crate::errors::Failure;
use crate::ui::Cx;

mod flow;

pub use flow::{Flow, Flows};

/// Seconds between an answer and the next question. If answers take long, in
/// a large tailnet or on a slow computer, the pause is also 20 times as long,
/// so that this never takes more than a few percent of the time.
const PAUSE: f64 = 5.0;
const PAUSE_FACTOR: f64 = 20.0;
const MAX_PAUSE: f64 = 60.0;
/// How long after the next question is due the last answer is still current.
const GRACE: f64 = 10.0;

fn pause(took: Duration) -> f64 {
    (PAUSE_FACTOR * took.as_secs_f64()).clamp(PAUSE, MAX_PAUSE)
}

/// The devices with traffic. All others are idle.
#[derive(Debug, Default)]
pub struct Data {
    devices: HashMap<String, DeviceTraffic>,
    read: SpeedReading,
    flows: Option<Flows>,
}

impl Data {
    pub fn new(traffic: protocol::Traffic) -> Data {
        let devices = traffic.devices.into_iter().map(|d| (d.id.clone(), d)).collect();
        Data { devices, read: traffic.read, flows: None }
    }

    /// With the speeds since the answer before this one.
    pub fn after(before: Option<&Data>, traffic: protocol::Traffic) -> Data {
        let new = Data::new(traffic);
        let flows = before.and_then(|before| {
            // The layer gives the same answer to several clients.
            if before.read == new.read {
                return before.flows.clone();
            }
            Flows::between((&before.read, &before.devices), (&new.read, &new.devices))
        });
        Data { flows, ..new }
    }

    /// `None` is a device without any traffic.
    pub fn get(&self, id: &str) -> Option<&DeviceTraffic> {
        self.devices.get(id)
    }

    /// The speeds, if any can be known.
    pub fn flows(&self) -> Option<&Flows> {
        self.flows.as_ref()
    }
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Way<'a> {
    /// Not known (any more). It says nothing about the device.
    Unknown,
    Idle,
    Direct(&'a str),
    /// The code of its region and that region's name, see [`nodes::region`].
    Relay(&'a str, &'a str),
    PeerRelay(&'a str),
}

pub fn way<'a>(data: Option<&'a Data>, id: &str) -> Way<'a> {
    let Some(data) = data else { return Way::Unknown };
    let Some(device) = data.get(id) else { return Way::Idle };
    match device.path.as_str() {
        "idle" => Way::Idle,
        "direct" => Way::Direct(&device.addr),
        "relay" => Way::Relay(&device.addr, &device.relay_name),
        "peer_relay" => Way::PeerRelay(&device.addr),
        _ => Way::Unknown,
    }
}

struct Answer {
    result: Result<Value, Error>,
    took: Duration,
    at: Instant,
}

#[derive(Default)]
pub struct Traffic {
    /// The account and its tailscaled, which the rest is about.
    key: (String, u32),
    asked: Option<Arc<Mutex<Option<Answer>>>>,
    /// Times of egui, which go on while the window is hidden.
    next: f64,
    until: f64,
    data: Option<Arc<Data>>,
    /// Why the last question failed.
    pub problem: Option<Failure>,
}

impl Traffic {
    /// Call it in each frame that shows something of this, and nowhere else.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let key = (account.id.clone(), account.pid);
        if self.key != key {
            *self = Traffic { key, ..Traffic::default() };
        }
        let (now, visible) = ui.input(|i| (i.time, i.viewport().visible() != Some(false)));
        self.take(now);
        if now >= self.until {
            self.data = None;
        }
        if !visible || !nodes::is_current(cx, account) {
            return; // and this asks for no frame
        }
        if self.asked.is_none() && now >= self.next {
            self.ask(ui, cx, account);
            self.take(now); // a backend in a test answers at once
        }
        let wait = if self.asked.is_some() { self.until - now } else { self.next - now };
        if wait > 0.0 {
            ui.ctx().request_repaint_after(Duration::from_secs_f64(wait.min(MAX_PAUSE)));
        }
    }

    fn ask(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let slot = Arc::new(Mutex::new(None));
        let (answer, ctx, began) = (slot.clone(), ui.ctx().clone(), Instant::now());
        cx.backend.call(
            Call::Traffic { id: account.id.clone() },
            Box::new(move |result| {
                *answer.lock().unwrap() = Some(Answer { result, took: began.elapsed(), at: Instant::now() });
                ctx.request_repaint();
            }),
        );
        self.asked = Some(slot);
    }

    fn take(&mut self, now: f64) {
        let Some(answer) = self.asked.as_ref().and_then(|slot| slot.lock().unwrap().take()) else { return };
        self.asked = None;
        // It may have come long ago, while the window was hidden.
        let came = now - answer.at.elapsed().as_secs_f64();
        self.next = came + pause(answer.took);
        let parsed = answer.result.map_err(Failure::from);
        let parsed = parsed.and_then(|v| serde_json::from_value(v).map_err(|e| e.to_string().into()));
        match parsed {
            Ok(traffic) => {
                self.until = self.next + GRACE;
                let data = Data::after(self.data.as_deref(), traffic);
                (self.data, self.problem) = (Some(Arc::new(data)), None);
            }
            // The last answer stays as long as it would have without this.
            Err(e) => self.problem = Some(e),
        }
    }

    /// `None` while nothing current is known.
    pub fn data(&self, cx: &Cx, account: &Account) -> Option<&Arc<Data>> {
        let same = self.key.0 == account.id && self.key.1 == account.pid;
        self.data.as_ref().filter(|_| same && nodes::is_current(cx, account))
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;
    use tailsocks_backend::{Fake, Link};

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn questions(fake: &Fake) -> usize {
        fake.calls.lock().unwrap().iter().filter(|c| matches!(c, Call::Traffic { .. })).count()
    }

    fn answers(window: &Window, path: &str) {
        let answer = json!({ "devices": [{ "id": "n1", "path": path, "addr": "x", "rx": 1, "new": true }] });
        window.fake.answers.lock().unwrap().push(Ok(answer));
    }

    #[test]
    fn an_idle_or_unknown_way_is_never_direct() {
        let one =
            DeviceTraffic { id: "n".into(), addr: "a".into(), relay_name: "A".into(), ..DeviceTraffic::default() };
        let device = |path: &str| DeviceTraffic { path: path.into(), ..one.clone() };
        let data = |path| Data::new(protocol::Traffic { devices: vec![device(path)], ..Default::default() });
        for (path, expected) in [
            ("idle", Way::Idle),
            ("direct", Way::Direct("a")),
            ("relay", Way::Relay("a", "A")),
            ("peer_relay", Way::PeerRelay("a")),
            ("unknown", Way::Unknown),
            ("a new one", Way::Unknown),
            ("", Way::Unknown),
        ] {
            assert_eq!(way(Some(&data(path)), "n"), expected, "{path}");
        }
        assert_eq!(way(Some(&data("direct")), "another"), Way::Idle);
        assert_eq!(way(None, "n"), Way::Unknown);
    }

    #[test]
    fn slow_answers_make_the_pauses_longer() {
        assert_eq!(pause(Duration::from_millis(20)), 5.0);
        assert_eq!(pause(Duration::from_millis(500)), 10.0);
        assert_eq!(pause(Duration::from_secs(15)), 60.0);
    }

    #[test]
    fn asks_only_every_few_seconds_and_only_while_it_is_drawn() {
        let mut window = Window::new(vec![account(2)]);
        let mut traffic = Traffic::default();
        let mut known = Vec::new();
        let mut frame = |window: &mut Window| {
            window.frame(vec![], &mut |ui, cx| {
                let account = cx.account().unwrap().clone();
                traffic.update(ui, cx, &account);
                known.push(traffic.data(cx, &account).is_some_and(|d| d.get("n1").is_some()));
            });
            *known.last().unwrap()
        };
        answers(&window, "direct");
        assert!(frame(&mut window));
        (0..40).for_each(|_| assert!(frame(&mut window))); // 4 seconds
        assert_eq!(questions(&window.fake), 1);
        answers(&window, "direct");
        window.time += 2.0;
        assert!(frame(&mut window));
        assert_eq!(questions(&window.fake), 2);

        // Hidden for a minute: nothing is asked. After that the old answer is
        // not shown as current, and this new question fails.
        window.time += 60.0;
        assert_eq!(questions(&window.fake), 2);
        let e = Error { reason_code: String::new(), code: "state".into(), message: "why".into() };
        window.fake.answers.lock().unwrap().push(Err(e));
        assert!(!frame(&mut window));
        assert_eq!(questions(&window.fake), 3);

        // The layer is gone, or the account is not connected.
        window.time += 60.0;
        window.fake.view.lock().unwrap().link = Link::Connecting;
        assert!(!frame(&mut window));
        window.fake.view.lock().unwrap().link = Link::Connected;
        window.change(|a| a.state = "Stopped".into());
        assert!(!frame(&mut window));
        assert_eq!(questions(&window.fake), 3);

        // A new tailscaled counts anew, so nothing is kept.
        window.change(|a| a.state = "Running".into());
        answers(&window, "direct");
        assert!(frame(&mut window));
        window.change(|a| a.pid += 1);
        answers(&window, "relay");
        assert!(frame(&mut window));
        assert_eq!(questions(&window.fake), 5);
        assert_eq!(way(traffic.data.as_deref(), "n1"), Way::Relay("x", ""));
    }

    #[test]
    fn asks_for_nothing_in_a_window_that_cannot_be_seen() {
        for (minimized, occluded, expected) in
            [(Some(true), None, 0), (Some(false), Some(true), 0), (Some(false), Some(false), 1), (None, None, 1)]
        {
            let mut window = Window::new(vec![account(2)]);
            window.minimized = minimized;
            window.occluded = occluded;
            let mut traffic = Traffic::default();
            answers(&window, "direct");
            window.frame(vec![], &mut |ui, cx| {
                let account = cx.account().unwrap().clone();
                traffic.update(ui, cx, &account);
            });
            assert_eq!(questions(&window.fake), expected, "{minimized:?} {occluded:?}");
        }
    }

    /// They come from the same questions as the ways, so nothing more is
    /// asked. The layer may give the same answer twice.
    #[test]
    fn the_speeds_come_from_two_answers() {
        let mut window = Window::new(vec![account(2)]);
        let mut traffic = Traffic::default();
        let answer = |at: i64, rx: i64| {
            let device = json!({"id": "n1", "path": "direct", "rx": rx, "session": 7});
            let read = json!({"clock": "c", "run": "r", "at": at, "unix": at, "within": 100});
            Ok(json!({"devices": [device], "read": read}))
        };
        let mut ask = |window: &mut Window, answer| {
            window.fake.answers.lock().unwrap().push(answer);
            window.time += 5.1;
            let mut flow = None;
            window.frame(vec![], &mut |ui, cx| {
                let account = cx.account().unwrap().clone();
                traffic.update(ui, cx, &account);
                flow = traffic.data(cx, &account).and_then(|data| data.flows()).map(|flows| flows.get("n1"));
            });
            flow
        };
        assert_eq!(ask(&mut window, answer(1, 1000)), None, "one answer says nothing");
        let known = Some(Flow::Known { rx: 2000.0, tx: 0.0 });
        assert_eq!(ask(&mut window, answer(5_000_001, 11_000)), known);
        assert_eq!(ask(&mut window, answer(5_000_001, 11_000)), known, "the same answer again");
        assert_eq!(questions(&window.fake), 3);
        let without = Ok(json!({"devices": [{"id": "n1", "path": "direct", "rx": 99_000, "session": 7}]}));
        assert_eq!(ask(&mut window, without), None, "an answer without its time");
        window.time += 600.0;
        assert_eq!(ask(&mut window, answer(10_000_001, 12_000)), None, "nothing current is there to compare");
    }

    #[test]
    fn a_wrong_answer_is_a_problem_and_not_idle() {
        let mut window = Window::new(vec![account(2)]);
        let mut traffic = Traffic::default();
        window.fake.answers.lock().unwrap().push(Ok(json!({})));
        window.frame(vec![], &mut |ui, cx| {
            let account = cx.account().unwrap().clone();
            traffic.update(ui, cx, &account);
            assert_eq!(way(traffic.data(cx, &account).map(|d| &**d), "n1"), Way::Unknown);
        });
        assert!(traffic.problem.unwrap().text.contains("devices"));
    }
}
