//! Asks for readings while somebody sees the speed, and shows it.

use std::time::Duration;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{SpeedBytes, SpeedReading};
use tailsocks_backend::{Account, Call, Error, Link};

use super::draw;
use super::glance::{Drawing, Glance};
use super::series::{self, Gap, LONGEST, Series, Speed, WINDOW};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::screens::{device, nodes, page};
use crate::ui::{Cx, Job};

/// Seconds between an answer and the next question, as in Android. If the
/// answer took long, the pause is longer too.
const PAUSE: f64 = 2.0;
const PAUSE_FACTOR: f64 = 10.0;
const MAX_PAUSE: f64 = 10.0;
/// Between questions that cannot have another answer soon.
const NO_USE: f64 = 60.0;
/// After so many seconds a speed is not the one of now any more.
const OLD: f64 = LONGEST as f64 / 1e6;

#[derive(Default)]
pub struct Meter {
    job: Option<Job>,
    /// Times of egui: of the last question, of the next one, and of the last
    /// reading.
    asked: f64,
    next: f64,
    got: f64,
    series: Series,
    /// The message that says why there is nothing to measure.
    useless: Option<&'static str>,
    failure: Failure,
}

/// Bytes per second in words.
pub fn rate(i18n: &I18n, speed: f64) -> String {
    i18n.tf("files-speed", &[("speed", device::size(i18n, speed.round() as i64).into())])
}

/// Where a row of the ways finds its bytes.
type Way = fn(&SpeedBytes) -> i64;

const WAYS: [(&str, Way); 4] = [
    ("speed-way-direct", |ways| ways.direct),
    ("speed-way-relay", |ways| ways.relay),
    ("speed-way-peer", |ways| ways.peer_relay),
    ("speed-way-other", |ways| ways.other),
];

impl Meter {
    #[cfg(test)]
    pub fn wait_for(&mut self, job: Job, asked: f64) {
        (self.job, self.asked) = (Some(job), asked);
    }

    #[cfg(test)]
    pub fn has_reading(&self) -> bool {
        self.series.end().is_some()
    }

    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let (now, visible) = ui.input(|i| (i.time, i.viewport().visible() != Some(false)));
        if cx.view.link != Link::Connected {
            // What it was asked goes nowhere. It may be another layer later.
            self.series.miss(Gap::Layer);
            (self.job, self.next, self.useless, self.failure) = (None, 0.0, None, Failure::default());
        }
        self.take(now);
        if now - self.got > WINDOW as f64 / 1e6 {
            self.series = Series::default(); // nothing of it is in the graph
        }
        if cx.view.link != Link::Connected {
            return; // and this asks for no frame
        }
        if !nodes::is_current(cx, account) {
            self.series.miss(Gap::NotConnected);
            return;
        }
        if !visible {
            return;
        }
        if self.job.is_none() && now >= self.next {
            self.job = Some(cx.call(ui, Call::Speed { id: account.id.clone() }));
            self.asked = now;
            self.take(now); // a backend in a test answers at once
        }
        // An answer brings its own frame. Without one the speed gets old.
        let old = (self.series.current().is_some() && now <= self.got + OLD).then_some(self.got + OLD + 0.01);
        let next = self.job.is_none().then_some(self.next);
        if let Some(at) = [old, next].into_iter().flatten().reduce(f64::min) {
            ui.ctx().request_repaint_after(Duration::from_secs_f64((at - now).max(0.0)));
        }
    }

    fn take(&mut self, now: f64) {
        let Some(result) = self.job.as_ref().and_then(Job::take) else { return };
        self.job = None;
        let took = now - self.asked;
        if took > OLD {
            // It came while nobody saw this, or much too late.
            self.next = now;
            return self.series.miss(Gap::Missed);
        }
        self.next = now + (PAUSE_FACTOR * took).clamp(PAUSE, MAX_PAUSE);
        (self.useless, self.failure) = (None, Failure::default());
        let reading = result.and_then(|value| {
            serde_json::from_value::<SpeedReading>(value).map_err(|e| Error {
                reason_code: String::new(),
                code: "client".into(),
                message: e.to_string(),
            })
        });
        let why = match reading {
            // All fields are optional, so an empty answer looks like one too.
            Ok(reading) if reading.problem.is_empty() && !reading.clock.is_empty() && !reading.run.is_empty() => {
                self.got = now;
                return self.series.add(reading);
            }
            Ok(reading) => match reading.problem.as_str() {
                "not_connected" => Gap::NotConnected,
                "changed" => Gap::Restarted,
                "clock" => Gap::Clock,
                "unavailable" => {
                    (self.useless, self.next) = (Some("speed-unavailable"), now + NO_USE);
                    Gap::Failed
                }
                _ => Gap::Failed,
            },
            // This is what a layer from before this says.
            Err(e) if e.code == "bad_request" => {
                (self.useless, self.next) = (Some("more-old-layer"), now + NO_USE);
                Gap::Failed
            }
            Err(e) => {
                self.failure = e.into();
                Gap::Failed
            }
        };
        self.series.miss(why);
    }

    /// What is so instead of a speed.
    fn unknown(&self, cx: &Cx, account: &Account) -> (Tone, String) {
        if cx.view.link != Link::Connected {
            return (Tone::Unknown, cx.t("diag-no-service"));
        }
        if !nodes::is_current(cx, account) {
            return (Tone::Idle, cx.t("live-not-connected"));
        }
        if let Some(useless) = self.useless {
            return (Tone::Unknown, cx.t(useless));
        }
        match self.series.gap().filter(|_| self.series.current().is_none()) {
            Some(gap) => (Tone::Unknown, cx.t(gap.text())),
            None => (Tone::Busy, cx.t("speed-first")),
        }
    }

    /// The speed of now and how long it was measured, if that is known.
    fn current(&self, now: f64, cx: &Cx, account: &Account) -> Option<(Speed, i64)> {
        let measures = cx.view.link == Link::Connected && nodes::is_current(cx, account);
        self.series.current().filter(|_| measures && now - self.got <= OLD)
    }

    /// The last minute, if any speed in it is known.
    fn minute(&self, now: f64) -> Option<Vec<draw::Piece>> {
        let (end, age) = (self.series.end()?, now - self.got);
        // Time goes on without readings. Between them the graph stands still.
        let end = if age > OLD { end.saturating_add((age * 1e6) as i64) } else { end };
        let pieces = series::pieces(self.series.spans(), end);
        pieces.iter().any(|(_, _, speed)| speed.is_some()).then_some(pieces)
    }

    /// Asks like [`Meter::ui`], for a tile that somebody sees.
    pub fn glance(&mut self, ui: &Ui, cx: &Cx, account: &Account) -> Glance {
        self.update(ui, cx, account);
        let (now, i18n) = (ui.input(|i| i.time), cx.i18n);
        let reason = self.failure.reason(i18n);
        let drawing = self.minute(now).map_or(Drawing::None, |pieces| {
            let known = pieces.iter().filter_map(|(_, _, speed)| speed.as_ref());
            let top = series::ceiling(known.map(|speed| speed.rx.max(speed.tx)).fold(0.0, f64::max));
            Drawing::Graph(pieces, top)
        });
        match self.current(now, cx, account) {
            Some((speed, time)) => {
                let rates = [("rx", rate(i18n, speed.rx).into()), ("tx", rate(i18n, speed.tx).into())];
                let detail = i18n.tf("speed-tile-time", &[("seconds", format!("{:.1}", time as f64 / 1e6).into())]);
                Glance { tone: Tone::Plain, value: i18n.tf("speed-tile", &rates), detail, reason, drawing }
            }
            None => {
                let (tone, detail) = self.unknown(cx, account);
                // Not connected is known, but without a speed it is not 0.
                let tone = if tone == Tone::Busy { tone } else { Tone::Unknown };
                Glance { tone, value: i18n.t("home-unknown"), detail, reason, drawing }
            }
        }
    }

    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
        self.update(ui, cx, account);
        let i18n = cx.i18n;
        if !self.failure.is_empty() {
            page::words(ui, t, Tone::Bad, &self.failure.reason(i18n));
        }
        let now = ui.input(|i| i.time);
        let current = self.current(now, cx, account);
        let mut about = i18n.t("speed-about");
        if let Some((speed, time)) = current {
            let (seconds, percent) = (format!("{:.1}", time as f64 / 1e6), (speed.error * 100.0).ceil());
            let exact = i18n.tf("speed-exact", &[("seconds", seconds.into()), ("percent", percent.into())]);
            about = format!("{exact}\n{about}");
        }
        let lines: [(Tone, String); 2] = match current {
            Some((speed, _)) => [(Tone::Plain, rate(i18n, speed.rx)), (Tone::Plain, rate(i18n, speed.tx))],
            None => std::array::from_fn(|_| self.unknown(cx, account)),
        };
        parts::setting_group(ui, t, i18n, "", |group| {
            let icons = [Icon::Down, Icon::Up];
            for ((title, icon), (tone, line)) in ["speed-rx", "speed-tx"].into_iter().zip(icons).zip(&lines) {
                group.fact(Row::new(&i18n.t(title)).icon(icon).state(*tone, line).info(&about));
            }
        });
        let Some(pieces) = self.minute(now) else { return }; // the rows already say why
        let known = || pieces.iter().filter_map(|(_, _, speed)| speed.as_ref());
        let most = |f: fn(&Speed) -> f64| known().map(f).fold(0.0, f64::max);
        let (most_rx, most_tx) = (most(|speed| speed.rx), most(|speed| speed.tx));
        let top = series::ceiling(most_rx.max(most_tx));
        let missing: i64 = pieces.iter().filter(|(_, _, speed)| speed.is_none()).map(|(from, to, _)| to - from).sum();
        let missing = (missing as f64 / 1e6).round() as i64;

        parts::gap(ui);
        parts::title(ui, t, &i18n.t("speed-minute"));
        let name = [
            i18n.tf("speed-graph", &[("rx", rate(i18n, most_rx).into()), ("tx", rate(i18n, most_tx).into())]),
            lines[0].1.clone(),
            lines[1].1.clone(),
            i18n.tf("speed-missing", &[("seconds", missing.into())]),
        ];
        parts::hint(ui, t, &i18n.tf("speed-top", &[("speed", rate(i18n, top).into())]));
        draw::graph(ui, t, (&pieces, top), &name.join(". "));
        parts::hint(ui, t, &i18n.t("speed-legend"));
        if let Some(gap) = self.series.gap() {
            parts::hint(ui, t, &i18n.tf("speed-last-gap", &[("reason", i18n.t(gap.text()).into())]));
        }

        parts::gap(ui);
        parts::setting_group(ui, t, i18n, &i18n.t("speed-ways"), |group| {
            for (title, bytes) in WAYS {
                let all = known().fold(0_i64, |sum, speed| sum.saturating_add(bytes(&speed.ways)));
                if title == "speed-way-other" && all == 0 {
                    continue; // every way that exists today has its own row
                }
                let line = match all {
                    0 => i18n.t("speed-way-unused"),
                    all => device::size(i18n, all),
                };
                let (title, info) = (i18n.t(title), i18n.t("speed-ways-about"));
                group.custom(Row::new(&title).line(&line).info(&info), 160.0, |ui| {
                    draw::strip(ui, t, &pieces, |speed| bytes(&speed.ways) > 0);
                });
            }
        });
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::Link;

    use super::super::Section;
    use super::super::tests::{draw, push};
    use super::*;
    use crate::screens::nodes::testing::{Window, account};

    fn calls(window: &Window) -> usize {
        window.fake.calls.lock().unwrap().iter().filter(|call| matches!(call, Call::Speed { .. })).count()
    }

    /// Every 2 seconds, with so many bytes each time.
    fn reading(n: i64, run: &str, rx: i64, tx: i64) -> Value {
        json!({
            "clock": "c", "run": run, "at": 1000 + n * 2_000_000, "within": 1000, "unix": 5000 + n * 2_000_000,
            "rx": {"direct": rx}, "tx": {"relay": tx}, "new": 1,
        })
    }

    /// As if 2 seconds had passed.
    fn next(window: &mut Window, section: &mut Section, answer: Value) {
        push(window, answer);
        window.time += 2.0;
        window.frame(vec![], &mut draw(section));
    }

    fn started() -> (Section, Window) {
        let (mut section, mut window) = (Section::default(), Window::new(vec![account(0)]));
        window.size.y = 1200.0;
        next(&mut window, &mut section, reading(0, "r", 1_000_000, 1_000_000));
        (section, window)
    }

    #[test]
    fn it_shows_the_average_and_never_the_counters() {
        let (mut section, mut window) = started();
        assert!(window.shows("Needs two measurements") && !window.shows("MB"), "{:?}", window.texts());
        next(&mut window, &mut section, reading(1, "r", 5_000_000, 1_000_000));
        for text in ["2.0 MB/s", "0 B/s", "Top: 2.0 MB/s", "4.0 MB"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        assert!(!window.shows("Last gap") && !window.shows("Another way"), "{:?}", window.texts());
        let heard =
            "The last minute. Received at most: 2.0 MB/s, sent at most: 0 B/s. 2.0 MB/s. 0 B/s. Not measured: 58 s";
        assert!(window.hears(heard), "a screen reader gets all of it");
        assert_eq!(section.meter.series.current().unwrap().0.error, 2000.0 / 1_998_000.0);
    }

    #[test]
    fn it_asks_every_2_seconds_and_only_while_it_is_seen() {
        let (mut section, mut window) = started();
        (0..18).for_each(|_| window.frame(vec![], &mut draw(&mut section))); // 1.8 seconds
        assert_eq!(calls(&window), 1);
        next(&mut window, &mut section, reading(2, "r", 5_000_000, 5_000_000));
        assert_eq!(calls(&window), 2);
        for (minimized, occluded) in [(Some(true), None), (Some(false), Some(true))] {
            (window.minimized, window.occluded) = (minimized, occluded);
            window.time += 60.0;
            window.settle(&mut draw(&mut section));
            assert_eq!(calls(&window), 2);
        }
        (window.minimized, window.occluded) = (None, None);
        // All of it is older than the graph. One reading says nothing.
        next(&mut window, &mut section, reading(70, "r", 900_000_000, 900_000_000));
        assert_eq!(calls(&window), 3);
        assert!(section.meter.series.spans().is_empty() && !window.shows("MB/s"), "{:?}", window.texts());
    }

    #[test]
    fn what_is_not_known_has_its_reason_and_no_number() {
        for (answer, text) in [
            (Ok(reading(2, "another", 9_000_000, 9_000_000)), "tailscaled was started again"),
            (Ok(reading(2, "r", 0, 9_000_000)), "started to count anew"),
            (Ok(reading(5, "r", 9_000_000, 9_000_000)), "No measurement for too long"),
            (Ok(json!({"problem": "clock"})), "slept"),
            (Ok(json!({"problem": "changed"})), "tailscaled was started again"),
            (Ok(json!({"problem": "new"})), "A measurement failed"),
            (Ok(json!({"problem": "unavailable"})), "does not count its traffic"),
            (Err(("bad_request", "unknown method")), "too old, replace it"),
            (Err(("failed", "the reason")), "the reason"),
            (Ok(json!([])), "A measurement failed"),
            (Ok(json!({})), "A measurement failed"),
            (Ok(json!(null)), "A measurement failed"),
        ] {
            let (mut section, mut window) = started();
            next(&mut window, &mut section, reading(1, "r", 3_000_000, 3_000_000));
            assert!(window.shows("1.0 MB/s"), "{:?}", window.texts());
            let error = |(code, message): (&str, &str)| Error {
                reason_code: String::new(),
                code: code.into(),
                message: message.into(),
            };
            window.fake.answers.lock().unwrap().push(answer.map_err(error));
            window.time += 2.0;
            window.frame(vec![], &mut draw(&mut section));
            let top = window.texts().iter().position(|t| t.starts_with("Top: ")).unwrap();
            let rows = window.texts()[..top].join("\n");
            assert!(rows.contains(text) && !rows.contains("/s"), "{text}: {rows}");
            assert!(window.shows("Last gap: "), "{text}: {:?}", window.texts());
        }
    }

    #[test]
    fn a_layer_or_tailscaled_that_cannot_do_it_is_not_asked_again_soon() {
        for answer in [
            Ok(json!({"problem": "unavailable"})),
            Err(Error { reason_code: String::new(), code: "bad_request".into(), message: "unknown method".into() }),
        ] {
            let (mut section, mut window) = (Section::default(), Window::new(vec![account(0)]));
            window.fake.answers.lock().unwrap().push(answer);
            window.settle(&mut draw(&mut section));
            window.time += 50.0;
            window.settle(&mut draw(&mut section));
            assert_eq!(calls(&window), 1);
        }
    }

    /// A speed of some seconds ago is not the one of now, also if the answer
    /// to the next question does not come.
    #[test]
    fn it_gets_old_without_an_answer() {
        let (mut section, mut window) = started();
        next(&mut window, &mut section, reading(1, "r", 3_000_000, 3_000_000));
        let mut slow = None;
        window.frame(vec![], &mut |ui, _| {
            let (job, reply) = Job::with_reply(ui);
            section.meter.wait_for(job, ui.input(|i| i.time));
            slow = Some(reply);
        });
        window.time += 4.0;
        window.frame(vec![], &mut draw(&mut section));
        assert!(window.shows("1.0 MB/s"), "{:?}", window.texts());
        window.time += 1.5;
        window.frame(vec![], &mut draw(&mut section));
        let top = window.texts().iter().position(|t| t.starts_with("Top: ")).unwrap();
        assert!(!window.texts()[..top].join("\n").contains("/s"), "{:?}", window.texts());
        // It was asked for 5 seconds before, so nothing says when it was read.
        (slow.unwrap())(Ok(reading(2, "r", 5_000_000, 5_000_000)));
        push(&window, reading(4, "r", 9_000_000, 9_000_000));
        window.frame(vec![], &mut draw(&mut section));
        assert_eq!(section.meter.series.gap(), Some(Gap::Missed));
        assert!(section.meter.series.current().is_none());
    }

    #[test]
    fn without_the_layer_or_a_connection_nothing_is_asked() {
        let (mut section, mut window) = started();
        next(&mut window, &mut section, reading(1, "r", 3_000_000, 3_000_000));
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.frame(vec![], &mut draw(&mut section));
        assert!(window.shows("No connection to the background program") && !section.meter.failure_shown());
        assert_eq!((calls(&window), section.meter.series.gap()), (2, Some(Gap::Layer)));
        window.fake.view.lock().unwrap().link = Link::Connected;
        next(&mut window, &mut section, reading(2, "r", 5_000_000, 5_000_000));
        assert!(section.meter.series.current().is_none(), "the same layer again, soon after");

        next(&mut window, &mut section, reading(3, "r", 7_000_000, 7_000_000));
        assert!(window.shows("1.0 MB/s"), "{:?}", window.texts());
        window.change(|a| a.state = "Stopped".into());
        window.time += 10.0;
        window.frame(vec![], &mut draw(&mut section));
        assert!(window.shows("Not connected") && calls(&window) == 4, "{:?}", window.texts());
        assert_eq!(section.meter.series.current(), None);
    }

    impl Meter {
        fn failure_shown(&self) -> bool {
            !self.failure.is_empty()
        }
    }
}
