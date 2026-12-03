//! The exit node that tailscaled suggests. It is only asked after a click,
//! and only another click selects something.

use std::time::Duration;

use eframe::egui::Ui;
use tailsocks_backend::protocol::Suggestion;
use tailsocks_backend::{Account, Call};

use super::nodes;
use crate::design::Tone;
use crate::design::parts::{Group, Row};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// Then it says that the answer takes long.
const LONG_SECONDS: f64 = 3.0;

enum State {
    /// Since this time.
    Asked(Job, f64),
    Answered(Result<Suggestion, Failure>),
}

#[derive(Default)]
pub struct Suggest {
    /// The account and its tailscaled, which the state is about.
    key: (String, u32),
    state: Option<State>,
    /// The time of egui at the last update.
    now: f64,
}

/// What can be done with an answer.
#[derive(Debug, PartialEq)]
enum Offer {
    /// It can be selected.
    Use,
    Selected,
    /// Since the answer the device has gone away or changed.
    Changed,
    /// There is nothing to select, for the reason in this message.
    Nothing(&'static str),
}

fn offer(account: &Account, suggestion: &Suggestion) -> Offer {
    match suggestion.status.as_str() {
        "found" if !suggestion.id.is_empty() => {}
        "none" => return Offer::Nothing("nodes-suggest-none"),
        "not_ready" => return Offer::Nothing("nodes-suggest-not-ready"),
        "unavailable" => return Offer::Nothing("nodes-suggest-unavailable"),
        _ => return Offer::Nothing("nodes-suggest-unknown"),
    }
    let node = account.peers.iter().find(|n| n.id == suggestion.id);
    if !node.is_some_and(|n| n.online && n.exit_node_option) {
        Offer::Changed
    } else if account.exit_node == suggestion.id {
        Offer::Selected
    } else {
        Offer::Use
    }
}

/// A click on the button of the row.
pub enum Click {
    Ask,
    /// The ID of the suggested device.
    Use(String),
}

/// What the row says, and the ID of a device that can be selected.
#[derive(Debug, Default, PartialEq)]
struct Says {
    tone: Tone,
    line: String,
    info: String,
    offers: Option<String>,
}

fn says(i18n: &I18n, account: &Account, answer: &Result<Suggestion, Failure>) -> Says {
    let suggestion = match answer {
        Ok(suggestion) => suggestion,
        Err(why) => {
            let line = i18n.tf("nodes-suggest-failed", &[("reason", why.reason(i18n).into())]);
            return Says { tone: Tone::Bad, line, ..Says::default() };
        }
    };
    let node = account.peers.iter().find(|n| n.id == suggestion.id);
    let name = node.map_or(&*suggestion.name, |n| nodes::short_name(n, nodes::domain(account)));
    let offer = offer(account, suggestion);
    match offer {
        Offer::Nothing(why) => {
            let more = format!("{why}-info");
            let info = if i18n.has(&more) { i18n.t(&more) } else { String::new() };
            return Says { tone: Tone::Info, line: i18n.t(why), info, offers: None };
        }
        Offer::Changed => {
            let line = i18n.tf("nodes-suggest-changed", &[("name", name.into())]);
            return Says { tone: Tone::Warn, line, ..Says::default() };
        }
        Offer::Use | Offer::Selected => {}
    }
    let found = if offer == Offer::Selected { "nodes-suggest-selected" } else { "nodes-suggest-found" };
    let found = i18n.tf(found, &[("name", name.into())]);
    let place = [&*suggestion.city, &suggestion.country];
    let place: Vec<&str> = place.into_iter().filter(|s| !s.is_empty()).collect();
    let rule = match suggestion.rule.as_str() {
        "nearest" => "nodes-suggest-nearest",
        "priority" => "nodes-suggest-priority",
        _ => "nodes-suggest-no-reason",
    };
    Says {
        tone: Tone::Plain,
        line: nodes::join(&[found, place.join(", ")]),
        info: i18n.t(rule),
        offers: (offer == Offer::Use).then(|| suggestion.id.clone()),
    }
}

impl Suggest {
    /// Takes an answer that has come. Call it before [`Suggest::row`].
    pub fn update(&mut self, ui: &Ui, account: &Account) {
        let key = (account.id.clone(), account.pid);
        if self.key != key {
            *self = Suggest { key, ..Suggest::default() };
        }
        self.now = ui.input(|i| i.time);
        if let Some(State::Asked(job, _)) = &self.state {
            if let Some(result) = job.take() {
                let answer = result.map_err(Failure::from);
                let answer = answer.and_then(|v| serde_json::from_value(v).map_err(|e| e.to_string().into()));
                self.state = Some(State::Answered(answer));
            } else {
                ui.ctx().request_repaint_after(Duration::from_secs(1));
            }
        }
    }

    /// The last answer with one button. Give a click to [`Suggest::act`].
    pub fn row(&self, group: &mut Group, cx: &Cx, account: &Account, can_choose: bool) -> Option<Click> {
        let title = cx.t("nodes-suggest");
        let (says, button) = match &self.state {
            None => (Says { info: cx.t("nodes-suggest-hint"), ..Says::default() }, "nodes-suggest-ask"),
            Some(State::Asked(_, since)) => {
                let long = self.now - since >= LONG_SECONDS;
                let line = cx.t(if long { "nodes-suggest-long" } else { "nodes-suggest-asking" });
                group.fact(Row::new(&title).state(Tone::Busy, &line));
                return None;
            }
            Some(State::Answered(answer)) => {
                let says = says(cx.i18n, account, answer);
                let button = if says.offers.is_some() { "nodes-suggest-use" } else { "nodes-suggest-again" };
                (says, button)
            }
        };
        let can = if says.offers.is_some() { can_choose } else { nodes::is_current(cx, account) };
        let row = Row::new(&title).state(says.tone, &says.line).info(&says.info);
        let clicked = group.button_if(can, row, &cx.t(button)).clicked();
        clicked.then(|| says.offers.map_or(Click::Ask, Click::Use))
    }

    /// Returns the ID of the device that the user has chosen. Select it with
    /// [`Call::UseExitNode`], which checks it once more.
    pub fn act(&mut self, ui: &Ui, cx: &Cx, account: &Account, click: Click) -> Option<String> {
        match click {
            Click::Ask => {
                let job = cx.call(ui, Call::Suggest { id: account.id.clone() });
                self.state = Some(State::Asked(job, self.now));
                None
            }
            Click::Use(id) => {
                self.state = None; // what happens to the choice is shown for all choices
                Some(id)
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::{Error, Fake, Node};

    use super::super::exit_nodes::Screen;
    use super::super::nodes::testing::{Window, account, node};
    use super::*;

    fn home() -> Account {
        let exit = |n| Node { exit_node_option: true, ..n };
        Account {
            exit_node: "nA".into(),
            peers: vec![exit(node("nA", "amsterdam", "linux", 1, true)), exit(node("nB", "berlin", "linux", 2, true))],
            ..account(0)
        }
    }

    /// The whole page fits into it.
    fn tall() -> Window {
        let mut window = Window::new(vec![home()]);
        window.size.y = 1600.0;
        window
    }

    fn answer(fake: &Fake, answer: Result<Value, &str>) {
        let answer = answer.map_err(|e| Error { reason_code: String::new(), code: "failed".into(), message: e.into() });
        fake.answers.lock().unwrap().push(answer);
    }

    fn berlin() -> Value {
        json!({ "status": "found", "id": "nB", "name": "berlin.example.ts.net", "city": "Berlin",
                "country": "Germany", "rule": "nearest", "new": 1 })
    }

    /// The changes that were sent.
    fn choices(fake: &Fake) -> Vec<String> {
        let calls = fake.calls.lock().unwrap();
        let choice = |call: &Call| match call {
            Call::UseExitNode { id, node } if id == "a1" => Some(node.clone()),
            Call::Set { .. } => panic!("the choice of a suggestion must be checked by the layer"),
            _ => None,
        };
        calls.iter().filter_map(choice).collect()
    }

    #[test]
    fn suggests_and_selects_only_with_a_second_click() {
        let mut screen = Screen::default();
        let mut window = tall();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(window.fake.calls.lock().unwrap().is_empty(), "nothing is asked without a click");
        answer(&window.fake, Ok(berlin()));
        window.click("Suggest", &mut draw);
        assert!(window.shows("Suggested: berlin · Berlin, Germany"), "{:?}", window.texts());
        window.click_named("More about “Suggested exit node”", &mut draw);
        assert!(window.shows("nearest relay"), "{:?}", window.texts());
        window.click_named("More about “Suggested exit node”", &mut draw);
        assert!(choices(&window.fake).is_empty());

        // The layer refuses it: the old one stays and the reason is shown.
        answer(&window.fake, Err("it is offline now"));
        window.click("Use it", &mut draw);
        assert_eq!(choices(&window.fake), ["nB"]);
        assert!(window.shows("Could not switch to berlin: it is offline now"), "{:?}", window.texts());
        assert!(window.shows("Selected: amsterdam"));

        answer(&window.fake, Ok(berlin()));
        window.click("Suggest", &mut draw);
        window.click("Use it", &mut draw);
        assert!(window.shows("Switching to berlin") && !window.shows("Selected:"));
        window.change(|a| a.exit_node = "nB".into());
        window.settle(&mut draw);
        assert!(window.shows("Selected: berlin"));

        answer(&window.fake, Ok(berlin()));
        window.click("Suggest", &mut draw);
        assert!(window.shows("already selected") && !window.shows("Use it"));
        assert_eq!(choices(&window.fake), ["nB", "nB"]);
    }

    #[test]
    fn a_device_that_has_changed_cannot_be_chosen() {
        type Change = fn(&mut Account);
        let changes: [Change; 3] =
            [|a| a.peers[1].online = false, |a| a.peers[1].exit_node_option = false, |a| drop(a.peers.remove(1))];
        for change in changes {
            let mut screen = Screen::default();
            let mut window = tall();
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
            answer(&window.fake, Ok(berlin()));
            window.click("Suggest", &mut draw);
            assert!(window.shows("Use it"));
            window.change(change);
            window.settle(&mut draw);
            assert!(window.shows("no longer") && !window.shows("Use it"), "{:?}", window.texts());
        }
    }

    #[test]
    fn says_why_there_is_no_suggestion() {
        for (status, text) in [
            (json!({ "status": "none" }), "The server suggests none"),
            (json!({ "status": "not_ready" }), "Not measured yet"),
            (json!({ "status": "unavailable" }), "cannot suggest"),
            (json!({ "status": "found" }), "does not understand"),
            (json!({ "status": "a new one" }), "does not understand"),
            (json!({}), "No suggestion: missing field"),
        ] {
            let mut screen = Screen::default();
            let mut window = tall();
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
            answer(&window.fake, Ok(status.clone()));
            window.click("Suggest", &mut draw);
            assert!(window.shows(text) && !window.shows("Use it"), "{status}: {:?}", window.texts());
            answer(&window.fake, Ok(berlin()));
            window.click("Ask again", &mut draw);
            assert!(window.shows("Suggested: berlin") && window.shows("Use it"));
        }
        // What the short line leaves out.
        let none = Suggestion { status: "none".into(), ..Suggestion::default() };
        let says = says(&I18n::new(Some("en")), &home(), &Ok(none));
        assert!(says.info.contains("Not every control server") && says.offers.is_none(), "{says:?}");
    }

    #[test]
    fn says_that_it_takes_long_and_forgets_other_accounts() {
        let mut suggest = Suggest::default();
        let mut window = Window::new(vec![home(), Account { id: "a2".into(), ..home() }]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            if suggest.key.0.is_empty() {
                let (key, now) = ((account.id.clone(), account.pid), ui.input(|i| i.time));
                suggest = Suggest { key, state: Some(State::Asked(Job::default(), now)), now };
            }
            suggest.update(ui, &account);
            let t = crate::design::Tokens::new(cx.theme);
            crate::design::parts::setting_group(ui, &t, cx.i18n, "", |group| {
                assert!(suggest.row(group, cx, &account, true).is_none());
            });
        };
        window.settle(&mut draw);
        assert!(window.shows("Asking") && !window.shows("longer than usual"));
        window.time += LONG_SECONDS;
        window.settle(&mut draw);
        assert!(window.shows("longer than usual"));
        window.account = Some("a2".into());
        window.settle(&mut draw);
        assert!(!window.shows("longer than usual") && window.texts().contains(&"Suggest"));
    }
}
