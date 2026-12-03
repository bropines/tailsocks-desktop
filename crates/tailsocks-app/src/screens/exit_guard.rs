//! Beside a selected exit node that is gone, while the kill switch is off:
//! the way to turn the kill switch on, and to go direct until the node is
//! back (F055). The layer decides whether the kill switch is certainly off and
//! refuses otherwise; this only offers it. While the layer waits for the node,
//! a row says so and can end the waiting. Choosing another exit node and
//! "No exit node" are on the same page already.

use std::collections::HashMap;

use eframe::egui::Ui;
use tailsocks_backend::{Account, Call, Link};

use super::exit_nodes::{self, Selected};
use super::nodes;
use super::page;
use super::settings::rows;
use crate::design::Tone;
use crate::design::parts::{Group, Row};
use crate::errors::Failure;
use crate::ui::{Cx, Job};

/// The selected exit node is known to be unusable, and nothing stops programs
/// from going out directly.
pub fn offered(cx: &Cx, account: &Account) -> bool {
    let gone =
        matches!(exit_nodes::selected(account), Selected::Offline(_) | Selected::NotOffered(_) | Selected::Missing(_));
    nodes::is_current(cx, account) && !account.options.kill_switch && gone
}

/// What to say while the layer waits for the exit node: the title, the
/// line with its tone, and the reason of a failed step.
pub fn waiting(cx: &Cx, account: &Account) -> Option<(String, Tone, String)> {
    let direct = account.exit_direct.as_ref()?;
    let name = if direct.name.is_empty() { direct.node.as_str() } else { direct.name.as_str() };
    let title = cx.i18n.tf("guard-waiting", &[("name", name.into())]);
    let (tone, line) = match () {
        _ if !direct.problem.is_empty() => (Tone::Bad, direct.problem.clone()),
        _ if direct.ending => (Tone::Info, cx.t("guard-waiting-ending")),
        _ if direct.auto => (Tone::Warn, cx.t("guard-waiting-auto")),
        _ => (Tone::Warn, cx.t("guard-waiting-line")),
    };
    Some((title, tone, line))
}

fn go_direct(account: &Account) -> Call {
    Call::ExitDirect { id: account.id.clone(), node: account.exit_node.clone() }
}

/// Turns the kill switch on and changes nothing else.
fn turn_on(account: &Account) -> Call {
    Call::Options {
        id: account.id.clone(),
        kill_switch: Some(true),
        kill_switch_dns: None,
        kill_switch_cgnat: None,
        control_port_80: None,
        kill_switch_search: None,
        taildrop_watch: None,
        lan_auth_delay_off: None,
        http_off: None,
    }
}

/// Those of all accounts, by their ID. A notification or the tray can choose
/// another account at any time, also under an open question.
#[derive(Default)]
pub struct Guards(HashMap<String, Guard>);

impl Guards {
    pub fn of(&mut self, cx: &Cx, account: &Account) -> &mut Guard {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        self.0.entry(account.id.clone()).or_default()
    }
}

#[derive(Default)]
pub struct Guard {
    asking: bool,
    job: Option<Job>,
    /// A click in the group, sent in `after`, which has the `Ui`.
    pending: Option<Call>,
    /// The running call restarts the account.
    restarts: bool,
    error: Failure,
}

impl Guard {
    /// The row with the button, if it is offered. Call it in the group of the
    /// kill switch's notes.
    pub fn row(&mut self, group: &mut Group, cx: &Cx, account: &Account) {
        if let Some(result) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            if let Err(e) = result {
                self.error = e.into();
            }
        }
        if account.options.kill_switch {
            self.error.clear(); // it is on, whatever failed before
        }
        let free = self.job.is_none() && cx.view.link == Link::Connected;
        if let Some((title, tone, line)) = waiting(cx, account).filter(|_| nodes::is_current(cx, account)) {
            let info = cx.t("guard-waiting-info");
            let row = Row::new(&title).state(tone, &line).info(&info);
            if group.button_if(free, row, &cx.t("guard-return")).clicked() {
                self.error.clear();
                self.pending = Some(Call::ExitReturn { id: account.id.clone() });
            }
        }
        if !offered(cx, account) {
            self.asking = false;
            return;
        }
        let (title, line, info) = (cx.t("guard-title"), cx.t("guard-line"), cx.t("guard-info"));
        let row = Row::new(&title).state(Tone::Warn, &line).info(&info);
        if group.button_if(self.job.is_none(), row, &cx.t("guard-turn-on")).clicked() {
            self.asking = true;
            self.error.clear();
        }
        let (title, line, info) = (cx.t("guard-direct"), cx.t("guard-direct-line"), cx.t("guard-direct-info"));
        let row = Row::new(&title).line(&line).info(&info);
        if group.button_if(free, row, &cx.t("guard-direct-go")).clicked() {
            self.error.clear();
            self.pending = Some(go_direct(account));
        }
    }

    /// Below the group: the question, what goes on, and why a try failed.
    pub fn after(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        if let Some(call) = self.pending.take() {
            (self.job, self.restarts) = (Some(cx.call(ui, call)), false);
        }
        if self.asking {
            let question = page::Question {
                id: &format!("exit-guard {}", account.id),
                title: &cx.i18n.tf("guard-question", &[("name", account.name.as_str().into())]),
                yes: &cx.t("guard-confirm"),
                cancel: &cx.t("app-cancel"),
                can: cx.view.link == Link::Connected && self.job.is_none(),
            };
            let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
                for text in ["guard-blocks", "protection-restarts", "protection-kill-limits"] {
                    ui.add_space(6.0);
                    ui.label(cx.t(text));
                }
            });
            if answer == Some(true) {
                (self.job, self.restarts) = (Some(cx.call(ui, turn_on(account))), true);
            }
            if answer.is_some() {
                self.asking = false;
            }
        }
        let label = if self.restarts { "settings-saving-restart" } else { "settings-saving" };
        let running = self.job.is_some().then_some(label);
        rows::result(ui, cx, "exit guard", running, &self.error);
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Event, Key, Modifiers};
    use serde_json::Value;
    use tailsocks_backend::protocol::ExitDirect;
    use tailsocks_backend::{Error, Node};

    use super::super::exit_nodes::Screen;
    use super::super::nodes::testing::{Window, account, node};
    use super::*;
    use crate::design::Tokens;

    /// The selected exit node is offline, and the kill switch is off.
    fn gone() -> Account {
        let exit = Node { exit_node_option: true, online: false, ..node("nA", "amsterdam", "linux", 1, false) };
        Account { exit_node: "nA".into(), peers: vec![exit], ..account(0) }
    }

    fn tall(a: Account) -> Window {
        let mut window = Window::new(vec![a]);
        window.size.y = 1600.0;
        window
    }

    fn options_sent(window: &Window) -> usize {
        let calls = window.fake.calls.lock().unwrap();
        calls
            .iter()
            .filter(|call| {
                matches!(
                    call,
                    Call::Options {
                        kill_switch: Some(true),
                        kill_switch_dns: None,
                        kill_switch_cgnat: None,
                        control_port_80: None,
                        kill_switch_search: None,
                        taildrop_watch: None,
                        lan_auth_delay_off: None,
                        http_off: None,
                        ..
                    }
                )
            })
            .count()
    }

    #[test]
    fn is_offered_only_for_a_gone_exit_node_without_the_kill_switch() {
        let mut window = tall(gone());
        window.settle(&mut |_, cx| {
            let a = cx.account().unwrap().clone();
            assert!(offered(cx, &a));
            let mut b = a.clone();
            b.options.kill_switch = true;
            assert!(!offered(cx, &b), "it is on");
            let mut b = a.clone();
            b.peers[0].online = true;
            assert!(!offered(cx, &b), "the node is there");
            b.peers[0].exit_node_option = false;
            assert!(offered(cx, &b), "it does not offer one any more");
            let b = Account { exit_node: String::new(), ..a.clone() };
            assert!(!offered(cx, &b), "no exit node is selected");
            let b = Account { exit_node: "zz".into(), ..a };
            assert!(offered(cx, &b), "no such device");
        });
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut |_, cx| {
            let a = cx.account().unwrap().clone();
            assert!(!offered(cx, &a), "nothing is known without the layer");
        });
    }

    #[test]
    fn asks_first_and_then_sends_only_the_kill_switch() {
        let mut screen = Screen::default();
        let mut window = tall(gone());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Turn on kill switch"), "{:?}", window.texts());
        window.click("Turn on kill switch", &mut draw);
        assert!(window.shows("Turn on the kill switch of Personal?") && window.shows("connections end"));
        assert_eq!(options_sent(&window), 0, "nothing without the answer");
        window.click("Cancel", &mut draw);
        assert!(!window.shows("Turn on the kill switch of") && window.fake.calls.lock().unwrap().is_empty());
        window.click("Turn on kill switch", &mut draw);
        window.click("Turn on", &mut draw);
        assert_eq!(options_sent(&window), 1);
        assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "the exit node is not touched");
        window.change(|a| a.options.kill_switch = true);
        window.settle(&mut draw);
        assert!(!window.shows("Turn on kill switch"), "it is on now");
    }

    /// The same in two accounts. The whole page has room.
    fn two() -> Window {
        let other = Account { id: "a2".into(), name: "Work".into(), ..gone() };
        let mut window = Window::new(vec![gone(), other]);
        window.size.y = 1600.0;
        window
    }

    fn changed(window: &Window) -> Vec<String> {
        let calls = window.fake.calls.lock().unwrap();
        let id = |call: &Call| match call {
            Call::Options { id, .. } => Some(id.clone()),
            _ => None,
        };
        calls.iter().filter_map(id).collect()
    }

    /// The tray and notifications can choose another account at any time.
    #[test]
    fn a_question_and_its_error_stay_with_their_account() {
        let (mut screen, mut window) = (Screen::default(), two());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("Turn on kill switch", &mut draw);
        assert!(window.shows("Turn on the kill switch of Personal?"));
        window.account = Some("a2".into());
        window.settle(&mut draw);
        assert!(!window.shows("Turn on the kill switch of"), "nobody has asked for this: {:?}", window.texts());
        window.click("Turn on kill switch", &mut draw);
        assert!(window.shows("Turn on the kill switch of Work?"));
        let e = Error { reason_code: String::new(), code: "state".into(), message: "it is not running".into() };
        window.fake.answers.lock().unwrap().push(Err(e));
        window.click("Turn on", &mut draw);
        assert_eq!(changed(&window), ["a2"]);
        assert!(window.shows("it is not running"));

        window.account = Some("a1".into());
        window.settle(&mut draw);
        assert!(window.shows("Turn on the kill switch of Personal?") && !window.shows("it is not running"));
        window.click("Turn on", &mut draw);
        assert_eq!(changed(&window), ["a2", "a1"]);
        window.account = Some("a2".into());
        window.settle(&mut draw);
        assert!(window.shows("it is not running"), "it is still there: {:?}", window.texts());
    }

    #[test]
    fn a_running_call_only_disables_its_own_account() {
        let (mut screen, mut window) = (Screen::default(), two());
        screen.guards().0.entry("a1".into()).or_default().job = Some(Job::default());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("Turn on kill switch", &mut draw);
        assert!(!window.shows("Turn on the kill switch of"), "CONTROL: it runs");
        window.account = Some("a2".into());
        window.click("Turn on kill switch", &mut draw);
        assert!(window.shows("Turn on the kill switch of Work?"), "{:?}", window.texts());
    }

    /// With both questions open, the focus on "yes" in one must not be there in
    /// the other one, where Enter would then say yes.
    #[test]
    fn the_focus_of_a_question_does_not_move_to_another_account() {
        for (next, sent) in [("a1", 1), ("a2", 0)] {
            let (mut screen, mut window) = (Screen::default(), two());
            let mut shift = false;
            window.frame(vec![], &mut |_, cx| shift = Tokens::new(cx.theme).action_first());
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
            for id in ["a2", "a1"] {
                window.account = Some(id.into());
                window.click("Turn on kill switch", &mut draw);
            }
            assert!(window.shows("Turn on the kill switch of Personal?"));
            let key = |key, shift| {
                let modifiers = Modifiers { shift, ..Modifiers::NONE };
                vec![Event::Key { key, physical_key: None, pressed: true, repeat: false, modifiers }]
            };
            window.frame(key(Key::Tab, shift), &mut draw);
            window.settle(&mut draw);
            window.account = Some(next.into());
            window.settle(&mut draw);
            window.frame(key(Key::Enter, false), &mut draw);
            assert_eq!(changed(&window).len(), sent, "{next}");
        }
    }

    #[test]
    fn shows_why_it_failed() {
        let mut screen = Screen::default();
        let mut window = tall(gone());
        let e = Error { reason_code: String::new(), code: "state".into(), message: "it is not running".into() };
        window.fake.answers.lock().unwrap().push(Err(e));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("Turn on kill switch", &mut draw);
        window.click("Turn on", &mut draw);
        assert!(window.shows("it is not running"), "{:?}", window.texts());
        window.fake.answers.lock().unwrap().push(Ok(Value::Null));
        window.click("Turn on kill switch", &mut draw);
        assert!(!window.shows("it is not running"), "a new try starts clean");
    }

    #[test]
    fn is_not_there_when_nothing_is_wrong() {
        for a in [Account { exit_node: String::new(), ..gone() }, {
            let mut a = gone();
            a.peers[0].online = true;
            a
        }] {
            let mut screen = Screen::default();
            let mut window = tall(a);
            window.settle(&mut |ui, cx| screen.page(ui, cx));
            assert!(!window.shows("Turn on kill switch"), "{:?}", window.texts());
        }
    }

    #[test]
    fn fits_in_both_languages_and_sizes() {
        for (at, mut window) in Window::all(&[gone()]) {
            let mut screen = Screen::default();
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            let turn_on = window.i18n.t("guard-turn-on");
            assert!(seen.contains(&turn_on), "{at}: {seen:?}");
        }
    }

    fn sent(window: &Window) -> Vec<Call> {
        window.fake.calls.lock().unwrap().clone()
    }

    #[test]
    fn goes_direct_only_where_it_is_offered() {
        let mut screen = Screen::default();
        let mut window = tall(gone());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Go direct until it is back"), "{:?}", window.texts());
        window.click("Go direct", &mut draw);
        let calls = sent(&window);
        assert!(matches!(calls.as_slice(), [Call::ExitDirect { id, node }] if id == "a1" && node == "nA"));
        let mut protected = gone();
        protected.options.kill_switch = true;
        let mut screen = Screen::default();
        let mut window = tall(protected);
        window.settle(&mut |ui, cx| screen.page(ui, cx));
        assert!(!window.shows("Go direct until it is back"), "the kill switch is on");
    }

    #[test]
    fn says_that_it_waits_and_can_end_it() {
        let direct = ExitDirect { node: "nA".into(), name: "amsterdam".into(), ..ExitDirect::default() };
        let a = Account { exit_node: String::new(), exit_direct: Some(direct), ..gone() };
        let mut screen = Screen::default();
        let mut window = tall(a);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Direct until amsterdam is back") && window.shows("waiting for the exit node"));
        assert!(!window.shows("Go direct until it is back"), "none is selected");
        window.click("Select it again now", &mut draw);
        assert!(matches!(sent(&window).as_slice(), [Call::ExitReturn { id }] if id == "a1"));
        window.change(|a| a.exit_direct.as_mut().unwrap().problem = "tailscaled does not answer".into());
        window.settle(&mut draw);
        assert!(window.shows("tailscaled does not answer"), "{:?}", window.texts());
    }
}
