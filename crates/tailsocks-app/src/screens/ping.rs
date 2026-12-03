//! Pings to a device. They are only sent after a click and while this is
//! drawn, each in its own call, so no more come after "Stop". What was sent
//! cannot be taken back: nobody waits for its answer then.

use std::time::Duration;

use eframe::egui::Ui;
use tailsocks_backend::protocol::Ping;
use tailsocks_backend::{Account, Call, Node};

use super::{device, nodes};
use crate::design::parts::{self, Group, Row};
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// On the page of a device.
const TRIES: usize = 5;
/// Seconds between an answer and the next ping. Meanwhile tailscaled may find
/// a better way.
const PAUSE: f64 = 0.5;

pub type Answer = Result<Ping, Failure>;

/// Several pings to one device, one after another.
pub struct Series {
    pub node: String,
    tries: usize,
    /// How many are not sent yet.
    left: usize,
    /// After a ping without an answer it sends no more.
    brief: bool,
    job: Option<Job>,
    /// When the next one may be sent, in the time of egui.
    next: f64,
    pub answers: Vec<Answer>,
}

impl Series {
    pub fn new(node: &str, tries: usize, brief: bool) -> Series {
        Series { node: node.into(), tries, left: tries, brief, job: None, next: 0.0, answers: Vec::new() }
    }

    pub fn runs(&self) -> bool {
        self.job.is_some() || self.left > 0
    }

    pub fn stop(&mut self) {
        (self.job, self.left) = (None, 0);
    }

    /// Call it in each frame that shows something of this, and nowhere else.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        if !self.runs() {
            return;
        }
        if !nodes::is_current(cx, account) {
            return self.stop();
        }
        let (now, visible) = ui.input(|i| (i.time, i.viewport().visible() != Some(false)));
        if let Some(result) = self.job.as_ref().and_then(Job::take) {
            let answer = result.map_err(Failure::from);
            let answer = answer.and_then(|v| serde_json::from_value::<Ping>(v).map_err(|e| e.to_string().into()));
            let goes_on = match &answer {
                Ok(ping) if ping.status == "no_answer" => !self.brief,
                Ok(ping) => ping.status == "answered",
                Err(_) => false, // it would fail again
            };
            self.answers.push(answer);
            (self.job, self.next) = (None, now + PAUSE);
            if !goes_on {
                self.left = 0;
            }
        }
        if self.job.is_some() || self.left == 0 || !visible {
            return; // and this asks for no frame
        }
        if now >= self.next {
            self.left -= 1;
            self.job = Some(cx.call(ui, Call::Ping { id: account.id.clone(), node: self.node.clone() }));
        } else {
            ui.ctx().request_repaint_after(Duration::from_secs_f64(self.next - now));
        }
    }

    fn answered(&self) -> impl Iterator<Item = &Ping> {
        self.answers.iter().flatten().filter(|ping| ping.status == "answered")
    }

    /// The fastest answer, or else what happened last.
    pub fn best(&self) -> Option<&Answer> {
        let time = |answer: &&Answer| match answer {
            Ok(ping) if ping.status == "answered" => Some(ping.latency_ms),
            _ => None,
        };
        let all = self.answers.iter().filter(|answer| time(answer).is_some());
        all.min_by(|a, b| time(a).partial_cmp(&time(b)).unwrap_or(std::cmp::Ordering::Equal)).or(self.answers.last())
    }
}

/// Such as "12 ms", and "0.4 ms" if it is so little.
pub fn millis(i18n: &I18n, ms: f64) -> String {
    let digits = usize::from(ms < 9.95);
    i18n.tf("net-ms", &[("ms", format!("{ms:.digits$}").into())])
}

/// For titles: a name from the control server, which can have any length.
pub fn short(name: &str) -> String {
    const MOST: usize = 40;
    match name.char_indices().nth(MOST) {
        Some((end, _)) => format!("{}…", &name[..end]),
        None => name.to_owned(),
    }
}

/// How long ago a Unix time was.
pub fn ago(i18n: &I18n, at: i64) -> String {
    let seconds = (device::now() - at).max(0);
    if seconds < 60 {
        return i18n.t("net-now");
    }
    let (unit, count) = device::span(seconds);
    i18n.tf("net-ago", &[("unit", unit.into()), ("count", count.into())])
}

/// How an answer came. `addr` is an address or the code of a relay.
fn way(i18n: &I18n, ping: &Ping) -> String {
    if ping.path == "relay" {
        return i18n.tf("net-way-relay", &[("addr", nodes::region(&ping.addr, &ping.relay_name).into())]);
    }
    let id = match ping.path.as_str() {
        "direct" => "net-way-direct",
        "peer_relay" => "net-way-peer-relay",
        _ => return i18n.t("net-way-unknown"),
    };
    i18n.tf(id, &[("addr", ping.addr.as_str().into())])
}

/// What happened to one ping.
pub fn describe(i18n: &I18n, answer: &Answer) -> (Tone, String) {
    let ping = match answer {
        Ok(ping) => ping,
        Err(why) => return (Tone::Bad, i18n.tf("net-ping-failed", &[("reason", why.reason(i18n).into())])),
    };
    match ping.status.as_str() {
        "answered" => (Tone::Good, nodes::join(&[millis(i18n, ping.latency_ms), way(i18n, ping)])),
        "no_answer" => (Tone::Warn, i18n.t("net-ping-silent")),
        "impossible" => (Tone::Info, i18n.t("net-ping-impossible")),
        "refused" => (Tone::Bad, i18n.tf("net-ping-failed", &[("reason", ping.error.as_str().into())])),
        _ => (Tone::Unknown, i18n.t("net-not-understood")),
    }
}

/// The short line about all of them.
fn summary(i18n: &I18n, series: &Series) -> (Tone, String) {
    let (sent, answered) = (series.answers.len(), series.answered().count());
    if series.runs() {
        let now = (sent + 1).min(series.tries);
        let trying = i18n.tf("net-ping-try", &[("n", now.into()), ("count", series.tries.into())]);
        let last = series.answers.last().map(|last| describe(i18n, last).1);
        return (Tone::Busy, nodes::join(&[trying, last.unwrap_or_default()]));
    }
    let Some(last) = series.answers.last() else { return (Tone::Plain, i18n.t("net-stopped")) };
    if !matches!(last, Ok(ping) if matches!(ping.status.as_str(), "answered" | "no_answer")) {
        return describe(i18n, last); // it ended with this
    }
    let count = [("answered", answered.into()), ("count", sent.into())];
    if answered == 0 {
        return (Tone::Warn, i18n.tf("net-ping-none", &count));
    }
    let times = || series.answered().map(|ping| ping.latency_ms);
    let (least, most) = (times().fold(f64::INFINITY, f64::min), times().fold(0.0, f64::max));
    let (least, most) = (millis(i18n, least), millis(i18n, most));
    let time = if least == most { least } else { format!("{least} – {most}") };
    let way = series.answered().last().map(|ping| way(i18n, ping)).unwrap_or_default();
    let lost = if answered < sent { i18n.tf("net-ping-some", &count) } else { String::new() };
    (if lost.is_empty() { Tone::Good } else { Tone::Warn }, nodes::join(&[time, lost, way]))
}

/// On the page of a device.
#[derive(Default)]
pub struct Section {
    series: Option<Series>,
    /// tailscaled's process, which answered.
    pid: u32,
    /// When the series ended, in Unix time.
    ended: i64,
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account, node: &Node) {
        if self.pid != account.pid || self.series.as_ref().is_some_and(|series| series.node != node.id) {
            *self = Section { pid: account.pid, ..Section::default() };
        }
        if let Some(series) = &mut self.series {
            let ran = series.runs();
            series.update(ui, cx, account);
            if ran && !series.runs() {
                self.ended = device::now();
            }
        }
        let i18n = cx.i18n;
        let (mut tone, mut line, mut info) = (Tone::Plain, String::new(), vec![i18n.t("net-ping-hint")]);
        let runs = self.series.as_ref().is_some_and(Series::runs);
        if let Some(series) = &self.series {
            (tone, line) = summary(i18n, series);
            if !runs {
                line = nodes::join(&[line, ago(i18n, self.ended)]);
                ui.ctx().request_repaint_after_secs(60.0);
            }
            info.extend(series.answers.iter().map(|answer| describe(i18n, answer).1));
        }
        let button = match &self.series {
            _ if runs => "net-stop",
            Some(_) => "net-ping-again",
            None => "net-ping",
        };
        let mut clicked = false;
        let content = |group: &mut Group| {
            let (title, info) = (i18n.t("net-ping-title"), info.join("\n"));
            let row = Row::new(&title).state(tone, &line).info(&info);
            let can = runs || (nodes::is_current(cx, account) && !node.id.is_empty());
            clicked = group.button_if(can, row, &i18n.t(button)).clicked();
        };
        ui.push_id("ping", |ui| parts::setting_group(ui, t, i18n, "", content));
        if !clicked {
            return;
        }
        match &mut self.series {
            Some(series) if runs => {
                series.stop();
                self.ended = device::now();
            }
            _ => self.series = Some(Series::new(&node.id, TRIES, false)),
        }
        ui.ctx().request_repaint();
    }
}

#[cfg(test)]
pub mod testing {
    use serde_json::{Value, json};
    use tailsocks_backend::{Call, Error, Fake};

    /// The answer to a ping.
    pub fn answered(ms: f64) -> Result<Value, Error> {
        Ok(json!({ "status": "answered", "path": "relay", "addr": "fra", "latency_ms": ms, "new": 1 }))
    }

    /// The devices that were pinged, in order.
    pub fn pinged(fake: &Fake) -> Vec<String> {
        let calls = fake.calls.lock().unwrap();
        let node = |call: &Call| match call {
            Call::Ping { id, node } if id == "a1" => node.clone(),
            _ => panic!("another call"),
        };
        calls.iter().map(node).collect()
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::{Error, Link};

    use super::super::nodes::testing::{Window, account, node};
    use super::testing::{answered, pinged};
    use super::*;

    fn english() -> I18n {
        I18n::new(Some("en"))
    }

    fn ping(status: &str, path: &str, ms: f64) -> Answer {
        let (addr, error, relay_name) = ("x".into(), "why".into(), "City X".into());
        Ok(Ping { status: status.into(), path: path.into(), addr, latency_ms: ms, error, relay_name })
    }

    #[test]
    fn says_how_each_answer_came_or_why_there_is_none() {
        let i18n = english();
        for (answer, tone, text) in [
            (ping("answered", "direct", 12.4), Tone::Good, "12 ms · directly, x"),
            (ping("answered", "relay", 0.04), Tone::Good, "0.0 ms · through the relay City X (x)"),
            (ping("answered", "peer_relay", 9.94), Tone::Good, "9.9 ms · through a peer relay, x"),
            (ping("answered", "a new one", 120.0), Tone::Good, "120 ms · the way is not known"),
            (ping("no_answer", "", 0.0), Tone::Warn, "No answer"),
            (ping("impossible", "", 0.0), Tone::Info, "It cannot answer pings"),
            (ping("refused", "", 0.0), Tone::Bad, "Failed: why"),
            (ping("a new one", "", 0.0), Tone::Unknown, "The app does not understand the answer"),
            (Err("the layer's reason".to_owned().into()), Tone::Bad, "Failed: the layer's reason"),
        ] {
            assert_eq!(describe(&i18n, &answer), (tone, text.to_owned()));
        }
    }

    #[test]
    fn the_summary_tells_losses_from_success() {
        let i18n = english();
        let says = |answers: Vec<Answer>| summary(&i18n, &Series { left: 0, answers, ..Series::new("n", 5, false) });
        let (fast, slow) = (ping("answered", "direct", 10.0), ping("answered", "relay", 40.0));
        let lost = ping("no_answer", "", 0.0);
        let all = says(vec![slow.clone(), fast.clone()]);
        assert_eq!(all, (Tone::Good, "10 ms – 40 ms · directly, x".into()));
        let some = says(vec![fast.clone(), lost.clone()]);
        assert_eq!(some, (Tone::Warn, "10 ms · answered: 1 of 2 · directly, x".into()));
        assert_eq!(says(vec![lost.clone(), lost.clone()]), (Tone::Warn, "No answer to 2 pings".into()));
        assert_eq!(says(vec![ping("refused", "", 0.0)]), (Tone::Bad, "Failed: why".into()));
        assert_eq!(says(vec![]).1, "Stopped");

        let series = |answers| Series { answers, ..Series::new("n", 5, false) };
        assert_eq!(series(vec![lost.clone(), slow.clone(), fast.clone()]).best(), Some(&fast));
        assert_eq!(series(vec![slow, lost.clone()]).best().unwrap().as_ref().unwrap().latency_ms, 40.0);
        assert_eq!(series(vec![lost.clone()]).best(), Some(&lost));
        assert_eq!(series(vec![]).best(), None);
    }

    /// Draws the section for the first device of the account.
    fn draw<'a>(section: &'a mut Section, node: &'a Node) -> impl FnMut(&mut Ui, &mut Cx) + 'a {
        move |ui, cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, &Tokens::new(cx.theme), cx, &account, node);
        }
    }

    /// Enough frames for the pause.
    fn pass(window: &mut Window, draw: &mut dyn FnMut(&mut Ui, &mut Cx)) {
        window.time += PAUSE;
        window.settle(draw);
    }

    #[test]
    fn sends_one_after_another_and_only_after_a_click() {
        let (mut section, n) = (Section::default(), node("n1", "nas", "linux", 1, true));
        let mut window = Window::new(vec![account(2)]);
        let mut draw = draw(&mut section, &n);
        pass(&mut window, &mut draw);
        assert!(pinged(&window.fake).is_empty(), "nothing is sent without a click");
        for ms in [20.0, 10.0, 30.0, 10.0, 10.0] {
            window.fake.answers.lock().unwrap().push(answered(ms));
        }
        window.click("Ping now", &mut draw);
        assert!(window.shows("Ping 2 of 5 · 20 ms · through the relay fra"), "{:?}", window.texts());
        assert!(pinged(&window.fake).len() <= 2, "there is a pause");
        (0..12).for_each(|_| pass(&mut window, &mut draw));
        assert_eq!(pinged(&window.fake), ["n1"; TRIES]);
        assert!(window.shows("10 ms – 30 ms · through the relay fra · just now"), "{:?}", window.texts());
        window.click_named("More about “Ping”", &mut draw);
        assert!(window.shows("20 ms · through the relay fra"), "each try is there: {:?}", window.texts());
        window.click_named("More about “Ping”", &mut draw);

        // A new one begins at zero, and the first error ends it.
        let e = Error { reason_code: String::new(), code: "failed".into(), message: "it is gone".into() };
        window.fake.answers.lock().unwrap().push(Err(e));
        window.click("Ping again", &mut draw);
        (0..5).for_each(|_| pass(&mut window, &mut draw));
        assert_eq!(pinged(&window.fake).len(), TRIES + 1);
        assert!(window.shows("Failed: it is gone") && !window.shows("10 ms"), "{:?}", window.texts());
    }

    #[test]
    fn stops_with_a_click_without_the_layer_and_while_nobody_sees_it() {
        let n = node("n1", "nas", "linux", 1, true);
        let begin = |section: &mut Section| {
            let mut window = Window::new(vec![account(2)]);
            let replies = (0..TRIES).map(|_| answered(10.0));
            window.fake.answers.lock().unwrap().extend(replies);
            window.click("Ping now", &mut draw(section, &n));
            let sent = pinged(&window.fake).len();
            assert!((1..=2).contains(&sent), "{sent}");
            (window, sent)
        };
        let mut section = Section::default();
        let (mut window, _) = begin(&mut section);
        let mut show = draw(&mut section, &n);
        window.click("Stop", &mut show);
        let sent = pinged(&window.fake).len();
        (0..5).for_each(|_| pass(&mut window, &mut show));
        assert_eq!(pinged(&window.fake).len(), sent);
        assert!(window.shows("just now") && window.shows("10 ms"), "what came stays: {:?}", window.texts());

        let mut section = Section::default();
        let (mut window, sent) = begin(&mut section);
        let mut show = draw(&mut section, &n);
        window.fake.view.lock().unwrap().link = Link::Connecting;
        pass(&mut window, &mut show);
        window.fake.view.lock().unwrap().link = Link::Connected;
        (0..5).for_each(|_| pass(&mut window, &mut show));
        assert_eq!(pinged(&window.fake).len(), sent);

        let mut section = Section::default();
        let (mut window, sent) = begin(&mut section);
        let mut show = draw(&mut section, &n);
        window.minimized = Some(true);
        (0..5).for_each(|_| pass(&mut window, &mut show));
        assert_eq!(pinged(&window.fake).len(), sent);
        window.minimized = Some(false);
        (0..12).for_each(|_| pass(&mut window, &mut show));
        assert_eq!(pinged(&window.fake).len(), TRIES, "it goes on");

        // What another tailscaled or device has answered says nothing.
        window.change(|a| a.pid += 1);
        window.settle(&mut show);
        assert!(!window.shows("10 ms") && window.shows("Ping now"));
    }

    #[test]
    fn a_brief_series_does_not_wait_again_for_a_silent_device() {
        for (brief, expected) in [(true, 1), (false, 3)] {
            let mut window = Window::new(vec![account(2)]);
            let silent = || Ok::<Value, Error>(json!({ "status": "no_answer" }));
            window.fake.answers.lock().unwrap().extend((0..3).map(|_| silent()));
            let mut series = Series::new("n1", 3, brief);
            for _ in 0..8 {
                pass(&mut window, &mut |ui, cx| series.update(ui, cx, &cx.account().unwrap().clone()));
            }
            assert!(!series.runs());
            assert_eq!(pinged(&window.fake).len(), expected);
        }
    }

    #[test]
    fn it_fits_whatever_happened() {
        let n = node("n1", "nas", "linux", 1, true);
        let long =
            Error { reason_code: String::new(), code: "wrong_state".into(), message: "a very long reason ".repeat(20) };
        let direct = json!({ "status": "answered", "path": "direct", "latency_ms": 1234.5,
                             "addr": "[2001:db8:1234:5678:9abc:def0:1234:5678]:41641" });
        for answer in [Err(long), Ok(direct), Ok(json!({ "status": "impossible" })), Ok(json!({}))] {
            for (at, mut window) in Window::all(&[account(2)]) {
                window.fake.answers.lock().unwrap().extend((0..TRIES).map(|_| answer.clone()));
                let mut section = Section { series: Some(Series::new("n1", TRIES, false)), ..Section::default() };
                let mut show = draw(&mut section, &n);
                (0..12).for_each(|_| pass(&mut window, &mut show));
                window.assert_readable(&at);
                assert!(window.shows(&window.i18n.t("net-ping-again")), "{at}: {:?}", window.texts());
            }
        }
    }
}
