//! How fast the traffic of an account is, and what its connection did. The
//! layer is asked only by the tab that somebody sees: without frames there are
//! no questions, and the layer does nothing between them.

mod draw;
pub mod glance;
mod history;
mod meter;
mod series;
mod timeline;

pub use meter::rate;
pub use series::elapsed;

use eframe::egui::Ui;

use super::settings::table;
use crate::design::Tokens;
use crate::design::parts;
use crate::ui::Cx;

#[derive(Clone, Copy, Default, PartialEq)]
enum Tab {
    #[default]
    Speed,
    History,
}

#[derive(Default)]
pub struct Section {
    tab: Tab,
    /// The account that the rest is about. With another one all of it is new,
    /// also the call that may still run, so its answer goes nowhere.
    account: String,
    meter: meter::Meter,
    history: history::History,
}

impl Section {
    pub fn show(&mut self, history: bool) {
        self.tab = if history { Tab::History } else { Tab::Speed };
    }

    /// Of the account that is chosen, in any state.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let Some(account) = cx.account() else {
            *self = Section { tab: self.tab, ..Section::default() };
            let (tone, title) = table::no_account(cx);
            return parts::status(ui, t, tone, &cx.t(title));
        };
        if self.account != account.id {
            *self = Section { tab: self.tab, account: account.id.clone(), ..Section::default() };
        }
        let titles = [(Tab::Speed, cx.t("speed-tab")), (Tab::History, cx.t("speed-history"))];
        let tabs = titles.each_ref().map(|(page, title)| parts::Tab { page: *page, title, count: None });
        self.tab = parts::tabs(ui, t, "speed", self.tab, &tabs).unwrap_or(self.tab);
        match self.tab {
            Tab::Speed => self.meter.ui(ui, t, cx, account),
            Tab::History => self.history.ui(ui, t, cx, account),
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::{Call, Reply};

    use super::super::nodes::testing::{Window, account, node};
    use super::*;

    /// The tests of both tabs use it.
    pub fn draw(section: &mut Section) -> impl FnMut(&mut Ui, &mut Cx) {
        move |ui, cx| section.ui(ui, &Tokens::new(cx.theme), cx)
    }

    pub fn push(window: &Window, answer: Value) {
        window.fake.answers.lock().unwrap().push(Ok(answer));
    }

    fn asked(window: &Window) -> (usize, usize) {
        let calls = window.fake.calls.lock().unwrap();
        let count = |f: fn(&Call) -> bool| calls.iter().filter(|call| f(call)).count();
        (count(|call| matches!(call, Call::Speed { .. })), count(|call| matches!(call, Call::History { .. })))
    }

    #[test]
    fn only_the_open_tab_asks() {
        let (mut section, mut window) = (Section::default(), Window::new(vec![account(0)]));
        push(&window, json!({"problem": "changed"}));
        window.settle(&mut draw(&mut section));
        assert_eq!(asked(&window), (1, 0));
        push(&window, json!({"now": 1000, "events": []}));
        window.click("History", &mut draw(&mut section));
        assert_eq!(asked(&window).1, 1);
        let before = asked(&window).0;
        window.time += 20.0;
        window.settle(&mut draw(&mut section));
        assert_eq!(asked(&window), (before, 1), "a tab that nobody sees");
        // And nothing at all once the page is closed.
        window.time += 600.0;
        window.settle(&mut |_, _| {});
        assert_eq!(asked(&window), (before, 1));
    }

    /// The answer comes when another account is chosen, and then the first one
    /// again: it is too old for both.
    #[test]
    fn an_answer_for_another_account_goes_nowhere() {
        let mut two = account(0);
        (two.id, two.name) = ("a2".into(), "Other".into());
        for back in [false, true] {
            let (mut section, mut window) = (Section::default(), Window::new(vec![account(0), two.clone()]));
            window.size.y = 900.0;
            let mut reply: Option<Reply> = None;
            window.frame(vec![], &mut |ui, _| {
                section.account = "a1".into();
                let (job, slow) = crate::ui::Job::with_reply(ui);
                section.meter.wait_for(job, 0.0);
                reply = Some(slow);
            });
            let changed = || json!({"problem": "changed"});
            for id in if back { vec!["a2", "a1"] } else { vec!["a2"] } {
                window.account = Some(id.into());
                push(&window, changed());
                window.frame(vec![], &mut draw(&mut section));
            }
            let reading = json!({"clock": "c", "run": "r", "at": 1, "within": 1, "unix": 1, "rx": {"direct": 5}});
            (reply.take().unwrap())(Ok(reading));
            push(&window, changed());
            window.settle(&mut draw(&mut section));
            assert!(!section.meter.has_reading(), "{back}");
        }
    }

    #[test]
    fn without_an_account_nothing_is_asked() {
        let (mut section, mut window) = (Section::default(), Window::new(vec![]));
        window.settle(&mut draw(&mut section));
        assert!(window.shows("There is no account") && asked(&window) == (0, 0), "{:?}", window.texts());
    }

    #[test]
    fn both_tabs_fit_into_every_window() {
        let reading = |n: i64| {
            json!({
                "clock": "c", "run": "r", "at": 1 + n * 2_000_000, "within": 90, "unix": 1 + n * 2_000_000,
                "rx": {"direct": n * 400_000_000, "relay": n * 7000, "peer_relay": n * 99},
                "tx": {"direct": n * 123_456, "other": n * 5},
            })
        };
        let kinds = [
            "connected",
            "blocked",
            "trouble",
            "no_network",
            "connecting",
            "needs_you",
            "disconnected",
            "stopped",
            "failed",
            "unknown",
            "new",
        ];
        let long = "a-very-long-name-of-an-exit-node-".repeat(6);
        let mut a = account(0);
        a.peers = vec![node("nExit", &long, "linux", 1, true)];
        for (at, mut window) in Window::all(&[a.clone()]) {
            let mut section = Section::default();
            for n in 0..3 {
                push(&window, reading(n));
                window.time += 2.0;
                window.frame(vec![], &mut draw(&mut section));
            }
            let texts = window.walk(&at, &mut draw(&mut section));
            assert!(texts.iter().any(|text| text.contains("200 ")), "{at}: {texts:?}");

            let event = |(kind, n): (&&str, i64)| json!({"at": 1_000_000 + n * 60_000, "kind": kind, "seen": n == 2, "exit_node": "nExit"});
            let events: Vec<_> = kinds.iter().zip(0..).map(event).collect();
            let mut section = Section { tab: Tab::History, account: "a1".into(), ..Section::default() };
            section.history.show_all();
            push(&window, json!({"now": 1_000_000 + 700_000, "events": events}));
            let texts = window.walk(&at, &mut draw(&mut section));
            assert!(texts.iter().any(|text| text.contains("a-very-long-name")), "{at}: {texts:?}");
        }
    }
}
