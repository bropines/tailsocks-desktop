//! Asks for what the connection did while somebody sees it, and shows it as a
//! bar and as a list. The list has all that the bar says, and the exit nodes.

use std::time::Duration;

use eframe::egui::{Label, Ui};
use tailsocks_backend::protocol::{self, HistoryEvent};
use tailsocks_backend::{Account, Call, Error, Link};

use super::draw;
use super::glance::{Drawing, Glance};
use super::timeline::{self, Change, Kind, Stretch};
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::screens::{device, nodes, page, ping};
use crate::ui::{Cx, Job};

/// Seconds between an answer and the next question, as in Android. After a
/// change it comes sooner.
const PAUSE: f64 = 30.0;
const SOON: f64 = 1.0;
/// The layer answers at once. So long after it the answer is too old.
const OLD: f64 = 45.0;
const HOUR: i64 = 3_600_000;
/// How many changes are shown before the user wants to see more.
const FEW: usize = 6;
const MORE: usize = 25;

pub struct History {
    job: Option<Job>,
    /// Times of egui: of the last question, of the next one, and how long the
    /// answer is current.
    asked: f64,
    next: f64,
    until: f64,
    /// The snapshot that the last question came after.
    seq: u64,
    value: Option<protocol::History>,
    failure: Failure,
    old_layer: bool,
    hours: i64,
    shown: usize,
}

impl Default for History {
    fn default() -> History {
        History {
            job: None,
            asked: 0.0,
            next: 0.0,
            until: 0.0,
            seq: 0,
            value: None,
            failure: Failure::default(),
            old_layer: false,
            hours: 6, // as in Android, with the same choices
            shown: FEW,
        }
    }
}

/// The name that the device has now, which is all that anybody knows. It comes
/// from the control server, so it is cut.
fn exit_node(i18n: &I18n, account: &Account, id: &str) -> String {
    if id.is_empty() {
        return i18n.t("speed-exit-none");
    }
    let name = match account.peers.iter().find(|node| node.id == id) {
        Some(node) => ping::short(nodes::short_name(node, nodes::domain(account))),
        None => i18n.t("speed-exit-gone"),
    };
    i18n.tf("speed-exit", &[("name", name.into())])
}

/// What changed, and how long ago.
fn line(i18n: &I18n, account: &Account, before: Option<&HistoryEvent>, event: &HistoryEvent) -> String {
    let mut all = vec![ping::ago(i18n, event.at / 1000)];
    match timeline::change(before, event) {
        Change::Kind(kind, exit) => {
            all.push(i18n.t(kind.text()));
            all.extend((!exit.is_empty()).then(|| exit_node(i18n, account, exit)));
        }
        Change::ExitNode(exit) => all.push(exit_node(i18n, account, exit)),
    }
    if event.seen {
        all.push(i18n.t("speed-seen"));
    }
    nodes::join(&all)
}

/// Whether anything is known, how the connection was, and how long nobody
/// watched, if at all.
fn words(i18n: &I18n, stretches: &[Stretch]) -> (bool, String, Option<String>) {
    let sum = timeline::summary(stretches);
    let share = match sum.percent() {
        Some(percent) => i18n.tf("speed-connected", &[("percent", percent.into())]),
        None if sum.known => i18n.t("speed-off"),
        None => i18n.t("speed-nothing"),
    };
    let breaks = match sum.interruptions {
        0 => i18n.t("speed-no-breaks"),
        count => i18n.tf("speed-breaks", &[("count", count.into())]),
    };
    let line = if sum.on > 0 { nodes::join(&[share, breaks]) } else { share };
    let unknown = stretches.iter().filter(|s| s.kind == Kind::Unknown).map(|s| s.to - s.from).sum::<i64>();
    let (unit, count) = device::span(unknown / 1000);
    let hidden = (unknown > 0).then(|| i18n.tf("speed-unwatched", &[("unit", unit.into()), ("count", count.into())]));
    (sum.known, line, hidden)
}

impl History {
    #[cfg(test)]
    pub fn show_all(&mut self) {
        self.shown = usize::MAX;
    }

    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let (now, visible) = ui.input(|i| (i.time, i.viewport().visible() != Some(false)));
        if cx.view.link != Link::Connected {
            (self.job, self.value, self.next) = (None, None, 0.0);
            (self.failure, self.old_layer) = (Failure::default(), false);
        }
        self.take(now);
        if now >= self.until {
            self.value = None;
        }
        if !visible || cx.view.link != Link::Connected {
            return; // and this asks for no frame
        }
        let seq = cx.view.snapshot.seq;
        if seq != self.seq && self.asked > 0.0 && !self.old_layer {
            self.next = self.next.min(self.asked + SOON);
        }
        if self.job.is_none() && now >= self.next {
            self.job = Some(cx.call(ui, Call::History { id: account.id.clone() }));
            (self.asked, self.seq) = (now, seq);
            self.take(now); // a backend in a test answers at once
        }
        let wait = if self.job.is_some() { self.until } else { self.next } - now;
        if wait > 0.0 {
            ui.ctx().request_repaint_after(Duration::from_secs_f64(wait));
        }
    }

    fn take(&mut self, now: f64) {
        let Some(result) = self.job.as_ref().and_then(Job::take) else { return };
        self.job = None;
        if now - self.asked > PAUSE {
            self.next = now; // it came while nobody saw this
            return;
        }
        self.next = now + PAUSE;
        (self.failure, self.old_layer) = (Failure::default(), false);
        let value = result.and_then(|value| {
            serde_json::from_value(value).map_err(|e| Error {
                reason_code: String::new(),
                code: "client".into(),
                message: e.to_string(),
            })
        });
        match value {
            Ok(value) => (self.value, self.until) = (Some(value), now + OLD),
            // This is what a layer from before this says.
            Err(e) if e.code == "bad_request" => self.old_layer = true,
            // The last answer stays as long as it would have without this.
            Err(e) => self.failure = e.into(),
        }
    }

    /// Asks like [`History::ui`], for a tile that somebody sees. Time that
    /// nobody watched is always said next to the rest.
    pub fn glance(&mut self, ui: &Ui, cx: &Cx, account: &Account) -> Glance {
        self.update(ui, cx, account);
        let (i18n, reason) = (cx.i18n, self.failure.reason(cx.i18n));
        let Some(value) = &self.value else {
            let (tone, detail) = match cx.view.link {
                Link::Connected if self.old_layer => (Tone::Unknown, "more-old-layer"),
                Link::Connected if self.failure.is_empty() => (Tone::Busy, "app-working"),
                Link::Connected => (Tone::Unknown, "home-see-why"),
                _ => (Tone::Unknown, "diag-no-service"),
            };
            let (value, detail) = (i18n.t("home-unknown"), i18n.t(detail));
            return Glance { tone, value, detail, reason, drawing: Drawing::None };
        };
        let stretches = timeline::stretches(&value.events, value.now - self.hours * HOUR, value.now);
        let (known, line, hidden) = words(i18n, &stretches);
        let hours = i18n.tf("speed-hours", &[("count", self.hours.into())]);
        let detail = hidden.map_or_else(|| hours.clone(), |hidden| nodes::join(&[hours.clone(), hidden]));
        let tone = if known { Tone::Plain } else { Tone::Unknown };
        Glance { tone, value: line, detail, reason, drawing: Drawing::Bar(stretches) }
    }

    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
        self.update(ui, cx, account);
        let i18n = cx.i18n;
        if !self.failure.is_empty() {
            page::words(ui, t, Tone::Bad, &self.failure.reason(i18n));
        }
        let Some(value) = &self.value else {
            return match cx.view.link {
                Link::Connected if self.old_layer => parts::status(ui, t, Tone::Unknown, &cx.t("more-old-layer")),
                Link::Connected if self.failure.is_empty() => parts::waiting(ui, &cx.t("app-working")),
                Link::Connected => {}
                _ => parts::status(ui, t, Tone::Unknown, &cx.t("diag-no-service")),
            };
        };
        let hours = [1, 6, 24].map(|hours| (hours, i18n.tf("speed-hours", &[("count", hours.into())])));
        self.hours = parts::segments(ui, t, self.hours, &hours).unwrap_or(self.hours);
        let (from, to) = (value.now - self.hours * HOUR, value.now);
        let stretches = timeline::stretches(&value.events, from, to);
        let (_, line_of_all, hidden) = words(i18n, &stretches);
        let name = [Some(line_of_all.clone()), hidden.clone()].into_iter().flatten().collect::<Vec<_>>().join(". ");
        draw::bar(ui, t, &stretches, &name);
        let first = value.events.first().map(|event| ping::ago(i18n, event.at / 1000));
        let watched = first.map_or(String::new(), |ago| i18n.tf("speed-watched", &[("ago", ago.into())]));
        parts::setting_group(ui, t, i18n, "", |group| {
            let (title, about) = (i18n.t("speed-sum"), i18n.t("speed-history-about"));
            group.fact(Row::new(&title).line(&line_of_all).info(&about));
            if !watched.is_empty() {
                group.fact(Row::new(&i18n.t("speed-since")).line(&watched));
            }
            if let Some(hidden) = &hidden {
                group.fact(Row::new(&i18n.t("speed-gaps")).state(Tone::Unknown, hidden));
            }
        });
        if value.events.is_empty() {
            return;
        }
        parts::gap(ui);
        let mut more = false;
        page::group(ui, t, &cx.t("speed-changes"), |ui| {
            let newest = value.events.iter().enumerate().rev();
            for (n, event) in newest.take(self.shown) {
                let before = n.checked_sub(1).map(|n| &value.events[n]);
                ui.add(Label::new(line(i18n, account, before, event)).wrap().selectable(false));
            }
            let left = value.events.len() > self.shown;
            more = left && ui.add(parts::button(t, &cx.t("speed-more"), false)).clicked();
        });
        if more {
            self.shown += MORE;
            ui.ctx().request_repaint();
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::Section;
    use super::super::tests::{draw, push};
    use super::*;
    use crate::screens::nodes::testing::{Window, account, node};

    fn calls(window: &Window) -> usize {
        window.fake.calls.lock().unwrap().iter().filter(|call| matches!(call, Call::History { .. })).count()
    }

    /// The events are so many minutes ago.
    fn answer(events: &[(i64, &str, &str, bool)]) -> Value {
        let now = device::now() * 1000;
        let event = |(minutes, kind, exit, seen): &(i64, &str, &str, bool)| json!({"at": now - minutes * 60_000 - 5000, "kind": kind, "exit_node": exit, "seen": seen});
        json!({"now": now, "events": events.iter().map(event).collect::<Vec<_>>(), "new": 1})
    }

    fn open(events: &[(i64, &str, &str, bool)]) -> (Section, Window) {
        let mut a = account(0);
        a.peers = vec![node("nExit", "amsterdam", "linux", 1, true)];
        let (mut section, mut window) = (Section::default(), Window::new(vec![a]));
        window.size.y = 1200.0;
        section.tab = super::super::Tab::History;
        push(&window, answer(events));
        window.settle(&mut draw(&mut section));
        (section, window)
    }

    #[test]
    fn it_says_what_was_when_and_what_nobody_watched() {
        let (_, window) = open(&[
            (120, "connected", "", true),
            (90, "connected", "nExit", false),
            (80, "connected", "nGone", false),
            (60, "unknown", "", false),
            (30, "trouble", "nExit", true),
            (20, "connected", "", false),
        ]);
        for text in [
            "2 h ago · Connected · or earlier",
            "1 h ago · Exit node: amsterdam",
            "1 h ago · Exit node: a device that is gone",
            "1 h ago · Nobody watched",
            "30 min ago · Connected, with a problem · Exit node: amsterdam · or earlier",
            "20 min ago · Connected",
            "First seen 2 h ago",
        ] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        // 80 of 90 minutes. Before and between that nobody watched: 4.5 hours.
        assert!(window.shows("Connected 88% of the time it was on · no interruptions"), "{:?}", window.texts());
        let heard = "Connected 88% of the time it was on · no interruptions. Nobody watched for 4 h";
        assert!(window.hears(heard), "{:?}", window.texts());
    }

    #[test]
    fn an_empty_history_is_not_a_good_one() {
        let (_, window) = open(&[]);
        assert!(window.shows("Nothing was watched yet") && !window.shows("Connected"), "{:?}", window.texts());
        let (_, window) = open(&[(600, "stopped", "", true)]);
        assert!(window.shows("It was off") && !window.shows("%"), "{:?}", window.texts());
    }

    #[test]
    fn another_time_and_more_changes_can_be_chosen() {
        let events = (0..40).rev().map(|n| (n * 10, ["connected", "trouble"][n as usize % 2], "", false));
        let (mut section, mut window) = open(&events.collect::<Vec<_>>());
        let lines = |window: &Window| window.texts().iter().filter(|text| text.contains(" · Connected")).count();
        assert_eq!(lines(&window), FEW);
        window.click("More", &mut draw(&mut section));
        assert_eq!(section.history.shown, FEW + MORE);
        assert!(window.shows("18 interruptions"), "{:?}", window.texts());
        window.click("1 h", &mut draw(&mut section));
        assert!(section.history.hours == 1 && window.shows("3 interruptions"), "{:?}", window.texts());
    }

    #[test]
    fn it_asks_again_after_a_change_and_only_while_it_is_seen() {
        let (mut section, mut window) = open(&[(1, "connected", "", false)]);
        assert_eq!(calls(&window), 1);
        window.time += 20.0;
        window.settle(&mut draw(&mut section));
        assert_eq!(calls(&window), 1);
        // A new snapshot.
        let change = |window: &Window| {
            let mut view = window.fake.view.lock().unwrap();
            let mut snapshot = (*view.snapshot).clone();
            snapshot.seq += 1;
            view.snapshot = snapshot.into();
        };
        change(&window);
        push(&window, answer(&[(0, "trouble", "", false)]));
        window.frame(vec![], &mut draw(&mut section));
        assert!(calls(&window) == 2 && window.shows("with a problem"), "{:?}", window.texts());
        change(&window);
        window.frame(vec![], &mut draw(&mut section));
        assert_eq!(calls(&window), 2, "not more than once a second");

        // What was true a minute ago is not shown as if it still was.
        window.occluded = Some(true);
        window.time += 60.0;
        window.settle(&mut draw(&mut section));
        assert!(calls(&window) == 2 && !window.shows("with a problem"), "{:?}", window.texts());
        window.occluded = None;
        let error = Error { reason_code: String::new(), code: "bad_request".into(), message: "unknown method".into() };
        window.fake.answers.lock().unwrap().push(Err(error));
        window.frame(vec![], &mut draw(&mut section));
        assert!(calls(&window) == 3 && window.shows("too old, replace it"), "{:?}", window.texts());
        change(&window);
        window.time += 10.0;
        window.frame(vec![], &mut draw(&mut section));
        assert_eq!(calls(&window), 3, "an old layer is not asked after each change");

        window.time += 30.0;
        let error = Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() };
        window.fake.answers.lock().unwrap().push(Err(error));
        window.frame(vec![], &mut draw(&mut section));
        assert!(window.shows("the reason"), "{:?}", window.texts());
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut draw(&mut section));
        assert!(window.shows("No connection to the background program") && calls(&window) == 4);
    }
}
