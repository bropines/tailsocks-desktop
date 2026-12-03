//! What an account does right now, next to what the user wants. It is like
//! Android's LiveDiagnostics.kt at c2224f4b. The layer is asked every few
//! seconds, but only while somebody sees this: without frames there are no
//! questions.

use std::time::Duration;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Live, LiveNetwork};
use tailsocks_backend::{Account, Call, Error, Link, Process};

use super::settings::table;
use super::{device, health, nodes, page};
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// Seconds between an answer and the next question. If the answer took long,
/// the pause is longer too, so that this always takes little of the time.
const PAUSE: f64 = 5.0;
const PAUSE_FACTOR: f64 = 10.0;
/// How long after the next question is due the last answer is still current.
const GRACE: f64 = 10.0;
/// The layer answers in a few seconds. A later answer came while nobody saw
/// this, so nobody knows how old it is.
const LATE: f64 = 15.0;

#[derive(Default)]
pub struct Section {
    /// The account that the rest is about.
    account: String,
    job: Option<Job>,
    /// Times of egui: of the last question, of the next one, and how long the
    /// answer is current.
    asked: f64,
    next: f64,
    until: f64,
    live: Option<Live>,
    failure: Failure,
}

/// One line.
struct Fact {
    title: &'static str,
    tone: Tone,
    line: String,
}

/// What the user wants, and what is so.
fn runs(i18n: &I18n, live: &Live) -> (Tone, String) {
    let (tone, text) = match (live.wanted, live.process) {
        (true, Process::Running) => (Tone::Good, "live-on"),
        (true, Process::Starting) => (Tone::Busy, "live-starting"),
        (true, _) => (Tone::Bad, "live-not-on"),
        (false, Process::Stopped) => (Tone::Idle, "live-off"),
        (false, _) => (Tone::Bad, "live-not-off"),
    };
    let lasts = health::lasts(i18n, live.started).unwrap_or_default();
    (tone, nodes::join(&[i18n.t(text), lasts]))
}

/// The words of tailscaled, so that they can be looked up.
fn state(i18n: &I18n, live: &Live) -> (Tone, String) {
    let tone = match live.state.as_str() {
        "" if live.process == Process::Stopped => return (Tone::Idle, i18n.t("live-no-process")),
        "" => return (Tone::Unknown, i18n.t("net-unknown")),
        "Running" => Tone::Good,
        "Starting" => Tone::Busy,
        _ => Tone::Warn,
    };
    (tone, live.state.clone())
}

fn ways(i18n: &I18n, network: &LiveNetwork) -> (Tone, String) {
    let all = [
        ("live-direct", network.direct),
        ("live-relayed", network.relayed),
        ("live-peer-relay", network.peer_relay),
        ("live-way-unknown", network.unknown),
    ];
    let some = all.into_iter().filter(|(_, count)| *count > 0);
    let texts: Vec<_> = some.map(|(text, count)| i18n.tf(text, &[("count", count.into())])).collect();
    if texts.is_empty() { (Tone::Idle, i18n.t("live-quiet")) } else { (Tone::Plain, nodes::join(&texts)) }
}

fn facts(i18n: &I18n, account: &Account, live: &Live) -> Vec<Fact> {
    let unknown = || (Tone::Unknown, i18n.t("net-unknown"));
    let of_network = |line: &dyn Fn(&LiveNetwork) -> (Tone, String)| match &live.network {
        Some(network) => line(network),
        None if live.problem.is_empty() => (Tone::Idle, i18n.t("live-not-connected")),
        None => (Tone::Unknown, live.problem.clone()),
    };
    let relay = |network: &LiveNetwork| match network.relay.as_str() {
        "" => (Tone::Warn, i18n.t("live-no-relay")),
        code => (Tone::Plain, nodes::region(code, &network.relay_name)),
    };
    let traffic = |network: &LiveNetwork| {
        let (rx, tx) = (device::size(i18n, network.rx), device::size(i18n, network.tx));
        (Tone::Plain, i18n.tf("live-bytes", &[("rx", rx.into()), ("tx", tx.into())]))
    };
    let warnings = match account.health.len() {
        _ if live.state.is_empty() => unknown(),
        0 => (Tone::Good, i18n.t("live-no-warnings")),
        count => (Tone::Warn, count.to_string()),
    };
    let all = [
        ("live-runs", runs(i18n, live)),
        ("live-state", state(i18n, live)),
        ("diag-warnings", warnings),
        ("live-relay", of_network(&relay)),
        ("live-ways", of_network(&|network: &LiveNetwork| ways(i18n, network))),
        ("live-traffic", of_network(&traffic)),
    ];
    all.map(|(title, (tone, line))| Fact { title, tone, line }).into()
}

impl Section {
    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        let (now, visible) = ui.input(|i| (i.time, i.viewport().visible() != Some(false)));
        if self.account != account.id {
            *self = Section { account: account.id.clone(), ..Section::default() };
        }
        if cx.view.link != Link::Connected {
            (self.live, self.failure, self.next) = (None, Failure::default(), 0.0);
        }
        self.take(now);
        if now >= self.until {
            self.live = None;
        }
        if !visible || cx.view.link != Link::Connected {
            return; // and this asks for no frame
        }
        if self.job.is_none() && now >= self.next {
            self.job = Some(cx.call(ui, Call::Live { id: account.id.clone() }));
            self.asked = now;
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
        let took = now - self.asked;
        if took > LATE && result.is_ok() {
            self.next = now;
            return;
        }
        self.next = now + (PAUSE_FACTOR * took).clamp(PAUSE, 60.0);
        let live = result.and_then(|value| {
            serde_json::from_value(value).map_err(|e| Error {
                reason_code: String::new(),
                code: "client".into(),
                message: e.to_string(),
            })
        });
        match live {
            Ok(live) => (self.live, self.failure, self.until) = (Some(live), Failure::default(), self.next + GRACE),
            // The last answer stays as long as it would have without this.
            Err(e) => self.failure = e.into(),
        }
    }

    /// Of the account that is chosen, in any state.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let i18n = cx.i18n;
        let Some(account) = cx.account() else {
            let (tone, title) = table::no_account(cx);
            return parts::status(ui, t, tone, &i18n.t(title));
        };
        self.update(ui, cx, account);
        if !self.failure.is_empty() {
            page::words(ui, t, Tone::Bad, &self.failure.reason(i18n));
        }
        if let Some(live) = &self.live {
            parts::setting_group(ui, t, i18n, "", |group| {
                for fact in facts(i18n, account, live) {
                    let info = match fact.title {
                        "live-runs" => i18n.t("live-about"),
                        "live-relay" => i18n.t("live-relay-hint"),
                        "live-traffic" => i18n.t("live-traffic-hint"),
                        _ => String::new(),
                    };
                    group.fact(Row::new(&i18n.t(fact.title)).state(fact.tone, &fact.line).info(&info));
                }
            });
            parts::hint(ui, t, &i18n.t("live-hint"));
        } else if cx.view.link != Link::Connected {
            parts::status(ui, t, Tone::Unknown, &i18n.t("diag-no-service"));
        } else if self.failure.is_empty() {
            parts::waiting(ui, &i18n.t("app-working"));
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn answer(relayed: u32) -> Value {
        json!({
            "at": 1, "wanted": true, "process": "running", "state": "Running", "started": device::now() - 7300, "new": 1,
            "network": {
                "relay": "fra", "direct": 2, "relayed": relayed, "peer_relay": 0, "unknown": 0,
                "rx": 1_200_000, "tx": 5,
            },
        })
    }

    fn draw(section: &mut Section) -> impl FnMut(&mut Ui, &mut Cx) {
        move |ui, cx| section.ui(ui, &Tokens::new(cx.theme), cx)
    }

    fn calls(window: &Window) -> usize {
        window.fake.calls.lock().unwrap().iter().filter(|call| matches!(call, Call::Live { .. })).count()
    }

    #[test]
    fn what_is_not_as_wanted_stands_out() {
        let i18n = I18n::new(Some("en"));
        for (wanted, process, expected) in [
            (true, Process::Running, Tone::Good),
            (true, Process::Starting, Tone::Busy),
            (true, Process::Waiting, Tone::Bad),
            (true, Process::Failed, Tone::Bad),
            (true, Process::Stopped, Tone::Bad),
            (false, Process::Stopped, Tone::Idle),
            (false, Process::Running, Tone::Bad),
            (false, Process::Failed, Tone::Bad),
        ] {
            let live = Live { wanted, process, ..Live::default() };
            assert_eq!(runs(&i18n, &live).0, expected, "{wanted} {process:?}");
        }
        let with = |state: &str, process| Live { state: state.into(), process, ..Live::default() };
        assert_eq!(state(&i18n, &with("Running", Process::Running)).0, Tone::Good);
        assert_eq!(state(&i18n, &with("NeedsLogin", Process::Running)), (Tone::Warn, "NeedsLogin".into()));
        assert_eq!(state(&i18n, &with("", Process::Failed)).0, Tone::Unknown);
        assert_eq!(state(&i18n, &with("", Process::Stopped)).0, Tone::Idle);
        assert_eq!(ways(&i18n, &LiveNetwork::default()).0, Tone::Idle);
    }

    /// Nothing that is not known looks fine or like zero.
    #[test]
    fn without_a_network_the_reason_is_shown() {
        let i18n = I18n::new(Some("en"));
        let shown = |live: &Live| facts(&i18n, &account(0), live).into_iter().skip(3).map(|f| (f.tone, f.line));
        let off = Live::default();
        assert!(shown(&off).all(|fact| fact == (Tone::Idle, "Not connected".into())));
        let failed = Live { problem: "the reason".into(), ..Live::default() };
        assert!(shown(&failed).all(|fact| fact == (Tone::Unknown, "the reason".into())));
        assert_eq!(facts(&i18n, &account(0), &off)[2].tone, Tone::Unknown, "warnings of no process");
        let none = Live { network: Some(LiveNetwork::default()), ..Live::default() };
        assert_eq!(shown(&none).next().unwrap().0, Tone::Warn, "no relay");
    }

    #[test]
    fn it_asks_every_few_seconds_and_only_while_it_is_seen() {
        let mut section = Section::default();
        let mut draw = draw(&mut section);
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 900.0;
        let push = |window: &Window, answer| window.fake.answers.lock().unwrap().push(answer);
        push(&window, Ok(answer(3)));
        window.settle(&mut draw);
        for text in ["For 2 hours", "fra", "directly: 2 · through a relay: 3", "1.2 MB", "5 B"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        (0..20).for_each(|_| window.frame(vec![], &mut draw)); // 2 seconds
        assert_eq!(calls(&window), 1);

        push(&window, Ok(answer(4)));
        window.time += 5.0;
        window.frame(vec![], &mut draw);
        assert!(calls(&window) == 2 && window.shows("through a relay: 4"), "{:?}", window.texts());

        // The old answer is not shown for long as if it was current.
        (window.minimized, window.occluded) = (Some(false), Some(true));
        window.time += 60.0;
        window.frame(vec![], &mut draw);
        assert!(calls(&window) == 2 && !window.shows("through a relay"), "{:?}", window.texts());
        (window.minimized, window.occluded) = (None, None);
        push(&window, Err(Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() }));
        window.frame(vec![], &mut draw);
        assert!(calls(&window) == 3 && window.shows("the reason"), "{:?}", window.texts());

        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.time += 60.0;
        window.frame(vec![], &mut draw);
        assert!(calls(&window) == 3 && window.shows("No connection to the background program"));
    }

    #[test]
    fn an_answer_that_came_long_ago_is_asked_for_again() {
        let (mut section, mut window) = (Section::default(), Window::new(vec![account(0)]));
        window.fake.answers.lock().unwrap().push(Ok(answer(3)));
        window.frame(vec![], &mut |ui, cx| {
            section.job = Some(cx.call(ui, Call::Live { id: "a1".into() }));
        });
        section.take(LATE + 1.0);
        assert!(section.live.is_none() && section.job.is_none() && section.next == LATE + 1.0);
    }

    #[test]
    fn another_account_gets_its_own_answer() {
        let mut section = Section::default();
        let mut draw = draw(&mut section);
        let mut two = account(0);
        (two.id, two.name) = ("a2".into(), "Other".into());
        let mut window = Window::new(vec![account(0), two]);
        window.size.y = 900.0;
        window.fake.answers.lock().unwrap().push(Ok(answer(3)));
        window.settle(&mut draw);
        window.account = Some("a2".into());
        window.fake.answers.lock().unwrap().push(Ok(answer(9)));
        window.frame(vec![], &mut draw);
        assert!(window.shows("through a relay: 9") && !window.shows("through a relay: 3"), "{:?}", window.texts());
        assert_eq!(calls(&window), 2);
        window.account = None;
        window.settle(&mut draw);
        assert!(window.shows("There is no account") && calls(&window) == 2);
    }

    #[test]
    fn it_fits_into_every_window() {
        let long = json!({"at": 1, "wanted": true, "process": "failed", "problem": "a long reason ".repeat(12)});
        let mut many = answer(300);
        (many["network"]["peer_relay"], many["network"]["unknown"]) = (json!(400), json!(500));
        for answer in [long, many] {
            for (at, mut window) in Window::all(&[account(0)]) {
                let live = serde_json::from_value(answer.clone()).unwrap();
                let mut section =
                    Section { account: "a1".into(), live: Some(live), next: 1e6, until: 1e6, ..Section::default() };
                let seen = window.walk(&at, &mut draw(&mut section));
                for id in ["live-runs", "live-relay", "live-traffic", "live-hint"] {
                    let text = window.i18n.t(id);
                    assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
                }
            }
        }
    }
}
