//! The proxies at addresses of the local network: a part of the settings.
//! Only tailscaled says what is open, and nothing opens without a question.

use std::collections::HashMap;
use std::net::SocketAddr;

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Lan, LanAddress, LanAddresses, LanState};
use tailsocks_backend::{Account, Call, Link, Process};

use super::page;
use super::settings::edit::Action;
use super::settings::rows::{self, Words};
use super::tun::poll::{PAUSE, Poll};
use crate::design::{Tone, parts};
use crate::experimental::{self, Feature};
use crate::i18n::I18n;
use crate::ui::Cx;

/// The only place that says whether an address is certainly open.
fn is_open(state: &LanState) -> bool {
    state.state == "open"
}

/// The code of tailscaled's warning about the same.
pub const CLOSED: &str = "tailsocks-lan-proxy";

/// Which address is closed although the user wants it open, with why, and the
/// reason in other words. A stopped account is no news.
pub fn closed(i18n: &I18n, account: &Account) -> Option<(String, String)> {
    let mut all = account.lan.as_ref()?.addresses.iter();
    let one = all.find(|now| now.state == "closed" && now.why != "stopped")?;
    Some((format!("{}: {}", short_name(&one.at.address), state(i18n, account, one).1), one.reason.clone()))
}

/// Names come from the system, and no line gets longer because of one.
fn short_name(text: &str) -> String {
    text.chars().map(|c| if c.is_control() { ' ' } else { c }).take(60).collect()
}

/// What is known about one address. A state or a reason that only a newer
/// layer knows is neither open nor without a reason.
fn state(i18n: &I18n, account: &Account, state: &LanState) -> (Tone, String) {
    match state.state.as_str() {
        "open" => (Tone::Warn, i18n.tf("lan-state-open", &ports(i18n, account))),
        "closed" => {
            let id = format!("lan-why-{}", state.why);
            let known = !state.why.is_empty() && i18n.has(&id);
            let tone = if matches!(state.why.as_str(), "stopped") { Tone::Idle } else { Tone::Bad };
            (tone, i18n.t(if known { &id } else { "lan-closed" }))
        }
        _ => (Tone::Unknown, i18n.t("lan-unknown")),
    }
}

/// All addresses in one short line, also for "What is reachable". Only a layer
/// that says so is off.
pub fn summary(i18n: &I18n, account: &Account, connected: bool) -> (Tone, String) {
    let Some(lan) = &account.lan else {
        let off = connected && account.lan_known;
        return if off { (Tone::Good, i18n.t("lan-off")) } else { (Tone::Unknown, i18n.t("lan-unknown")) };
    };
    let open = lan.addresses.iter().filter(|s| is_open(s)).count();
    let closed = lan.addresses.iter().filter(|s| s.state == "closed").count();
    let (tone, id) = if !connected || lan.addresses.is_empty() || open + closed < lan.addresses.len() {
        (Tone::Unknown, "lan-unknown")
    } else if !lan.problem.is_empty() {
        (Tone::Bad, "lan-problem")
    } else if closed == 0 {
        (Tone::Warn, "lan-open")
    } else if open > 0 {
        (Tone::Bad, "lan-open-some")
    } else {
        (Tone::Info, "lan-closed")
    };
    (tone, i18n.t(id))
}

fn port(address: &str) -> String {
    address.parse().map_or_else(|_| "?".into(), |a: SocketAddr| a.port().to_string())
}

fn ports(i18n: &I18n, account: &Account) -> [(&'static str, fluent_bundle::FluentValue<'static>); 2] {
    // Off: only SOCKS5 is open, and the HTTP proxy has no port to open.
    let http = if account.http_addr.is_empty() { i18n.t("apps-http-off") } else { port(&account.http_addr) };
    [("socks", port(&account.socks_addr).into()), ("http", http.into())]
}

/// Only closes this one. A list of the others would open them, also if they
/// have been closed since the last snapshot.
fn close(id: &str, at: &LanAddress) -> Call {
    let close = vec![at.address.clone()];
    Call::SetLan { id: id.into(), addresses: None, reopens: None, this_computer: None, close }
}

/// Closes every address of the account that is open now, and nothing else:
/// the same call as closing them one by one. `None` if none is open.
pub fn close_open(account: &Account) -> Option<Call> {
    let open = account.lan.as_ref()?.addresses.iter().filter(|s| is_open(s));
    let close: Vec<String> = open.map(|s| s.at.address.clone()).collect();
    (!close.is_empty()).then(|| Call::SetLan {
        id: account.id.clone(),
        addresses: None,
        reopens: None,
        this_computer: None,
        close,
    })
}

/// The other addresses that are open, for a question about what will be.
fn others(lan: Option<&Lan>, but: &LanAddress) -> Vec<LanAddress> {
    let open = lan.into_iter().flat_map(|lan| &lan.addresses).filter(|s| is_open(s));
    open.map(|s| s.at.clone()).filter(|at| at != but).collect()
}

#[derive(Clone, Debug, PartialEq)]
enum Ask {
    /// All that will be open.
    Open(Vec<LanAddress>),
    AuthDelayOff,
    Return,
    ThisComputer,
}

impl Ask {
    fn call(self, id: String) -> Call {
        let mut call = (None, None, None);
        match self {
            Ask::Open(addresses) => call.0 = Some(addresses),
            Ask::AuthDelayOff => return options_auth_delay(id, true),
            Ask::Return => call.1 = Some(true),
            Ask::ThisComputer => call.2 = Some(true),
        }
        let (addresses, reopens, this_computer) = call;
        Call::SetLan { id, addresses, reopens, this_computer, close: vec![] }
    }

    fn texts(&self, cx: &Cx, account: &Account) -> Vec<String> {
        let mut out = vec![];
        match self {
            Ask::Open(addresses) => {
                for at in addresses {
                    let mut args = vec![
                        ("address", short_name(&at.address).into()),
                        ("interface", short_name(&at.interface).into()),
                    ];
                    args.extend(ports(cx.i18n, account));
                    out.push(cx.i18n.tf("lan-question-where", &args));
                }
                let lan = account.lan.as_ref();
                let here = lan.is_some_and(|lan| lan.this_computer);
                let here = if here { "lan-question-here" } else { "lan-question-not-here" };
                let more =
                    ["lan-question-exactly", "lan-question-who", "lan-question-plain", "lan-question-reach", here];
                out.extend(more.map(|id| cx.t(id)));
                if lan.is_some_and(|lan| lan.reopens) {
                    out.push(cx.t("lan-question-return"));
                }
            }
            Ask::AuthDelayOff => out.push(cx.t("lan-auth-delay-risk")),
            Ask::Return => out.push(cx.t("lan-return-risk")),
            Ask::ThisComputer => out.push(cx.t("lan-computer-risk")),
        }
        out.push(cx.t("lan-question-restart"));
        out
    }
}

fn options_auth_delay(id: String, off: bool) -> Call {
    Call::Options {
        id,
        kill_switch: None,
        kill_switch_dns: None,
        kill_switch_cgnat: None,
        control_port_80: None,
        kill_switch_search: None,
        taildrop_watch: None,
        lan_auth_delay_off: Some(off),
        http_off: None,
    }
}

#[derive(Default)]
pub struct Section(HashMap<String, Form>);

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        if experimental::shown(ui, cx, Feature::Lan, self.holds(&account.id)) {
            self.0.entry(account.id.clone()).or_default().ui(ui, cx, account);
            parts::gap(ui);
        }
    }

    /// A question, a call that runs or its error.
    pub fn holds(&self, id: &str) -> bool {
        let holds = |form: &Form| form.asking.is_some() || form.change.job.is_some() || !form.change.error.is_empty();
        self.0.get(id).is_some_and(holds)
    }
}

#[derive(Default)]
struct Form {
    poll: Poll<LanAddresses>,
    change: Action,
    asking: Option<Ask>,
}

impl Form {
    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let busy = self.change.busy();
        self.poll.update(ui, cx, || Call::LanAddresses { id: account.id.clone() }, PAUSE);
        let mut send = None;
        rows::group(ui, cx, "", busy, |group| {
            let (tone, line) = summary(cx.i18n, account, cx.view.link == Link::Connected);
            let words = Words::new(cx, "lan-title", &["lan-hint"]).state(tone, line);
            if let Some(lan) = &account.lan
                && !lan.problem.is_empty()
            {
                group.fact(words.more(&lan.problem).row());
            } else {
                group.fact(words.row());
            }
            send = self.address_rows(group, cx, account);
            let delay_on = !account.options.lan_auth_delay_off;
            let delay_words = Words::new(cx, "lan-auth-delay", &["lan-auth-delay-hint", "protection-restarts"]);
            let delay_words = if !delay_on { delay_words.state(Tone::Warn, cx.t("backup-off")) } else { delay_words };
            match rows::switch(group, &delay_words.blocked(rows::offline(cx)), Some(delay_on)) {
                Some(false) => {
                    self.change.error.clear();
                    self.asking = Some(Ask::AuthDelayOff);
                }
                Some(true) => send = Some(options_auth_delay(account.id.clone(), false)),
                None => {}
            }
            let Some(lan) = &account.lan else { return };
            let off = Words::new(cx, "lan-turn-off-title", &[]).blocked(rows::offline(cx));
            if group.button(off.row(), &cx.t("lan-turn-off")).clicked() {
                send = Some(Ask::Open(vec![]).call(account.id.clone()));
            }
            let switches = [
                ("lan-return", "lan-return-hint", lan.reopens, Ask::Return),
                ("lan-computer", "lan-computer-hint", lan.this_computer, Ask::ThisComputer),
            ];
            for (title, hint, on, ask) in switches {
                let words = Words::new(cx, title, &[hint, "protection-restarts"]);
                let words = if on { words.state(Tone::Warn, cx.t("backup-on")) } else { words };
                match rows::switch(group, &words.blocked(rows::offline(cx)), Some(on)) {
                    Some(true) => self.asking = Some(ask),
                    Some(false) => {
                        let mut call = ask.call(account.id.clone());
                        if let Call::SetLan { reopens, this_computer, .. } = &mut call {
                            reopens.iter_mut().chain(this_computer).for_each(|value| *value = false);
                        }
                        send = Some(call);
                    }
                    None => {}
                }
            }
        });
        if let Some(call) = send {
            self.asking = None;
            self.change.send(ui, cx, call);
        }
        let running = busy.then_some("lan-changing");
        rows::result(ui, cx, "lan", running, &self.change.error);
        self.question(ui, cx, account, busy);
    }

    /// The chosen addresses, and then those that can be opened. Returns a call
    /// that only closes something. Opening asks first.
    fn address_rows(&mut self, group: &mut crate::design::parts::Group, cx: &Cx, account: &Account) -> Option<Call> {
        let offers = self.poll.value.as_ref().map(|value| value.offers.as_slice()).unwrap_or_default();
        let chosen = account.lan.as_ref().map(|lan| lan.addresses.as_slice()).unwrap_or_default();
        let blocked = if let Some(why) = rows::offline(cx) {
            Some(why)
        } else if account.process != Process::Running {
            Some(cx.t("settings-not-running"))
        } else if !account.options.proxy_auth {
            Some(cx.t("lan-needs-password"))
        } else {
            None
        };
        let hint: &[&str] = if account.options.proxy_auth { &[] } else { &["lan-needs-password-hint"] };
        let name = |at: &LanAddress| format!("{} · {}", short_name(&at.address), short_name(&at.interface));
        let (mut send, mut asking) = (None, None);
        for now in chosen {
            let (tone, line) = match cx.view.link {
                Link::Connected => state(cx.i18n, account, now),
                _ => (Tone::Unknown, cx.t("lan-unknown")),
            };
            let words = Words::named(name(&now.at)).state(tone, line).more(&now.reason);
            if now.state != "closed" {
                // Also if it is not known: it may be open.
                if group.button(words.blocked(rows::offline(cx)).row(), &cx.t("lan-close")).clicked() {
                    send = Some(close(&account.id, &now.at));
                }
            } else if offers.iter().any(|offer| offer.at == now.at) {
                if group.button(words.blocked(blocked.clone()).row(), &cx.t("lan-again")).clicked() {
                    asking = Some([others(account.lan.as_ref(), &now.at), vec![now.at.clone()]].concat());
                }
            } else {
                group.fact(words.row());
            }
        }
        for offer in offers.iter().filter(|offer| !chosen.iter().any(|now| now.at == offer.at)) {
            // A new kind is not called Ethernet.
            let kind = if offer.kind == "physical" { "lan-kind-physical" } else { "lan-kind-virtual" };
            let words = Words::named(name(&offer.at)).line(cx.t(kind));
            let words = hint.iter().fold(words, |words, text| words.more(&cx.t(text)));
            if group.button(words.blocked(blocked.clone()).row(), &cx.t("lan-open-button")).clicked() {
                asking = Some([others(account.lan.as_ref(), &offer.at), vec![offer.at.clone()]].concat());
            }
        }
        if offers.is_empty() {
            let why = self.poll.problem.reason(cx.i18n);
            if self.poll.value.is_none() {
                let line = if why.is_empty() { cx.t("lan-unknown") } else { why };
                group.fact(Words::new(cx, "lan-offers", &["lan-none-hint"]).state(Tone::Unknown, line).row());
            } else {
                group.fact(Words::new(cx, "lan-none", &["lan-none-hint"]).row());
            }
        }
        if let Some(addresses) = asking {
            self.change.error.clear();
            self.asking = Some(Ask::Open(addresses));
        }
        send
    }

    fn question(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, busy: bool) {
        let Some(ask) = self.asking.clone() else { return };
        let (title, yes) = match ask {
            Ask::Open(_) => {
                (cx.i18n.tf("lan-question", &[("name", account.name.as_str().into())]), cx.t("lan-confirm"))
            }
            Ask::AuthDelayOff => (cx.t("lan-auth-delay-question"), cx.t("lan-turn-off")),
            Ask::Return => (cx.t("lan-return-question"), cx.t("lan-allow")),
            Ask::ThisComputer => (cx.t("lan-computer-question"), cx.t("lan-allow")),
        };
        let question = page::Question {
            id: &format!("lan {}", account.id),
            title: &title,
            yes: &yes,
            cancel: &cx.t("app-cancel"),
            can: cx.view.link == Link::Connected
                && !busy
                && (!matches!(ask, Ask::Open(_)) || account.options.proxy_auth),
        };
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            for text in ask.texts(cx, account) {
                ui.add_space(6.0);
                ui.label(text);
            }
        });
        if answer == Some(true) {
            self.change.send(ui, cx, ask.call(account.id.clone()));
        }
        if answer.is_some() {
            self.asking = None;
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::Error;

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn at(address: &str) -> LanAddress {
        LanAddress { interface: "Wi-Fi 2".into(), address: address.into() }
    }

    fn now(address: &str, state: &str, why: &str) -> LanState {
        LanState { at: at(address), state: state.into(), why: why.into(), reason: String::new() }
    }

    fn with(addresses: Vec<LanState>) -> Account {
        let mut account = Account { http_addr: "127.0.0.1:1056".into(), ..account(0) };
        account.options.proxy_auth = true;
        account.lan = (!addresses.is_empty()).then(|| Lan { addresses, ..Lan::default() });
        account.lan_known = true;
        account
    }

    fn offers() -> Value {
        json!({"offers": [
            {"interface": "Wi-Fi 2", "address": "192.168.1.5", "kind": "physical"},
            {"interface": "Wi-Fi 2", "address": "fd12::5", "kind": "something new"},
        ]})
    }

    fn changes(window: &Window) -> Vec<Value> {
        let calls = window.fake.calls.lock().unwrap();
        let calls = calls.iter().filter(|call| !matches!(call, Call::LanAddresses { .. }));
        calls.map(|call| to_value(call).unwrap()["params"].clone()).collect()
    }

    #[test]
    fn only_what_is_certainly_open_is_called_open() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let summary = |addresses| summary(&i18n, &with(addresses), true);
            assert_eq!(summary(vec![]), (Tone::Good, i18n.t("lan-off")));
            assert_eq!(summary(vec![now("a", "open", "")]), (Tone::Warn, i18n.t("lan-open")));
            let some = vec![now("a", "open", ""), now("b", "closed", "port")];
            assert_eq!(summary(some), (Tone::Bad, i18n.t("lan-open-some")));
            assert_eq!(summary(vec![now("a", "closed", "sleep")]), (Tone::Info, i18n.t("lan-closed")));
            for odd in ["unknown", "something new", ""] {
                let all = vec![now("a", "open", ""), now("b", odd, "")];
                assert_eq!(summary(all), (Tone::Unknown, i18n.t("lan-unknown")), "{odd:?}");
                assert_eq!(state(&i18n, &with(vec![]), &now("b", odd, "")).0, Tone::Unknown);
            }
            let open = with(vec![now("a", "open", "")]);
            assert_eq!(super::summary(&i18n, &open, false).0, Tone::Unknown, "without the layer");
            let broken = Lan { problem: "the reason".into(), ..open.lan.clone().unwrap() };
            let broken = Account { lan: Some(broken), ..open };
            assert_eq!(super::summary(&i18n, &broken, true).0, Tone::Bad);
            let off = with(vec![]);
            assert_eq!(super::summary(&i18n, &off, false).0, Tone::Unknown, "off, without the layer");
            let old = Account { lan_known: false, ..off };
            assert_eq!(super::summary(&i18n, &old, true).0, Tone::Unknown, "an older layer");
            // Also an empty list: which tailscaled runs is not known then.
            let empty = Account { lan: Some(Lan::default()), ..with(vec![]) };
            assert_eq!(super::summary(&i18n, &empty, true).0, Tone::Unknown);

            let words = state(&i18n, &with(vec![]), &now("a", "open", "")).1;
            assert!(words.contains("1055") && words.contains("1056"), "{words}");
            let reasons =
                ["stopped", "restarted", "password", "address", "interface", "network", "sleep", "policy", "port"];
            for why in reasons {
                assert!(i18n.has(&format!("lan-why-{why}")), "{language}: {why}");
            }
            let new = state(&i18n, &with(vec![]), &now("a", "closed", "something_new"));
            assert_eq!(new, (Tone::Bad, i18n.t("lan-closed")));
        }
    }

    #[test]
    fn opens_only_after_a_question_that_says_everything() {
        let (mut window, mut section) = (Window::new(vec![with(vec![])]), Section::default());
        window.size.y = 900.0;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, cx, &account);
        };
        window.fake.answers.lock().unwrap().push(Ok(offers()));
        window.settle(&mut draw);
        window.click("Open…", &mut draw);
        assert!(changes(&window).is_empty(), "it was only asked");
        for text in ["192.168.1.5", "Wi-Fi 2", "1055", "1056"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        for id in ["exactly", "who", "plain", "reach", "not-here", "restart"] {
            let text = window.i18n.t(&format!("lan-question-{id}"));
            let start: String = text.chars().take(20).collect();
            assert!(window.texts().join(" ").contains(&start), "{id}: {:?}", window.texts());
        }
        window.click("Cancel", &mut draw);
        assert!(changes(&window).is_empty(), "no is no");

        window.click("Open…", &mut draw);
        let refused =
            Error { reason_code: String::new(), code: "bad_request".into(), message: "port 1055 is in use".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        window.click("Open", &mut draw);
        let opens = json!({"id": "a1", "addresses": [{"interface": "Wi-Fi 2", "address": "192.168.1.5"}]});
        assert_eq!(changes(&window), [opens]);
        window.settle(&mut draw);
        assert!(window.shows("port 1055 is in use"), "{:?}", window.texts());
        assert!(!window.shows(&window.i18n.t("lan-open")), "a click is no state");
    }

    #[test]
    fn needs_a_password_and_an_account_that_runs() {
        for why in ["lan-needs-password", "settings-not-running"] {
            let (mut window, mut section) = (Window::new(vec![with(vec![])]), Section::default());
            window.size.y = 700.0;
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                let account = cx.account().unwrap().clone();
                section.ui(ui, cx, &account);
            };
            window.fake.answers.lock().unwrap().push(Ok(offers()));
            window.change(|a| match why {
                "lan-needs-password" => a.options.proxy_auth = false,
                _ => a.process = Process::Stopped,
            });
            window.settle(&mut draw);
            assert!(window.shows(&window.i18n.t(why)), "{why}: {:?}", window.texts());
            window.click("Open…", &mut draw);
            assert!(!window.shows("Open “Personal”"), "{why}");
            assert!(changes(&window).is_empty(), "{why}");
        }
    }

    /// Closing needs no question. Turning the risky switches on does.
    #[test]
    fn closes_at_once_and_asks_for_the_risky_switches() {
        let open = with(vec![now("192.168.1.5", "open", ""), now("10.0.0.2", "closed", "address")]);
        let (mut window, mut section) = (Window::new(vec![open]), Section::default());
        window.size.y = 1000.0;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, cx, &account);
        };
        window.fake.answers.lock().unwrap().push(Ok(json!({"offers": []})));
        window.settle(&mut draw);
        window.click("Close", &mut draw);
        window.click("Turn off", &mut draw);
        let one = json!({"id": "a1", "close": ["192.168.1.5"]});
        assert_eq!(changes(&window), [one, json!({"id": "a1", "addresses": []})], "nothing names another one");
        // Not known can be open. An old layer refuses this, and that is shown.
        window.change(|a| a.lan.as_mut().unwrap().addresses[0].state = "unknown".into());
        let old = Error {
            reason_code: String::new(),
            code: "bad_request".into(),
            message: "account.lan: unknown or wrong parameters".into(),
        };
        window.fake.answers.lock().unwrap().push(Err(old));
        window.click("Close", &mut draw);
        assert_eq!(changes(&window)[2], json!({"id": "a1", "close": ["192.168.1.5"]}));
        window.settle(&mut draw);
        assert!(window.shows("unknown or wrong parameters"), "{:?}", window.texts());

        let switches =
            [("lan-return", "return", "lan-return-risk"), ("lan-computer", "this_computer", "lan-computer-risk")];
        for (title, field, risk) in switches {
            let before = changes(&window).len();
            window.click(&window.i18n.t(title), &mut draw);
            let risk = window.i18n.t(risk);
            let start: String = risk.chars().take(20).collect();
            assert!(window.texts().join(" ").contains(&start), "{title}: {:?}", window.texts());
            assert_eq!(changes(&window).len(), before, "{title} was only asked");
            window.click("Allow", &mut draw);
            assert_eq!(changes(&window)[before], json!({"id": "a1", field: true}));
        }
        window.change(|a| a.lan.as_mut().unwrap().this_computer = true);
        window.settle(&mut draw);
        let before = changes(&window).len();
        window.click(&window.i18n.t("lan-computer"), &mut draw);
        assert_eq!(changes(&window)[before], json!({"id": "a1", "this_computer": false}));
    }

    #[test]
    fn an_address_that_is_closed_is_opened_with_the_open_ones_and_nothing_else() {
        let lan = [now("192.168.1.5", "open", ""), now("10.0.0.2", "closed", "sleep"), now("10.0.0.3", "unknown", "")];
        let lan = Lan { addresses: lan.to_vec(), ..Lan::default() };
        assert_eq!(others(Some(&lan), &at("10.0.0.2")), [at("192.168.1.5")]);
        assert_eq!(others(Some(&lan), &at("192.168.1.5")), []);
        assert_eq!(others(None, &at("192.168.1.5")), []);
    }

    #[test]
    fn fits_in_both_languages() {
        let all = [with(vec![now("fd12:3456:789a:1:2:3:4:5", "open", ""), now("192.168.1.5", "closed", "network")])];
        for (place, mut window) in Window::all(&all) {
            let mut section = Section::default();
            window.fake.answers.lock().unwrap().push(Ok(offers()));
            window.settle(&mut |ui: &mut Ui, cx: &mut Cx| {
                let account = cx.account().unwrap().clone();
                section.ui(ui, cx, &account);
                assert!(ui.min_rect().width() <= ui.max_rect().width() + 1.0, "{place}");
            });
            assert!(window.shows(&window.i18n.t("lan-title")), "{place}: {:?}", window.texts());
        }
    }

    #[test]
    fn wrong_password_pause_defaults_on_and_asks_before_turning_off() {
        let (mut window, mut section) = (Window::new(vec![with(vec![])]), Section::default());
        window.size.y = 900.0;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, cx, &account);
        };
        window.fake.answers.lock().unwrap().push(Ok(offers()));
        window.settle(&mut draw);

        window.click(&window.i18n.t("lan-auth-delay"), &mut draw);
        assert!(changes(&window).is_empty(), "turning off only asked");
        let risk = window.i18n.t("lan-auth-delay-risk");
        let start: String = risk.chars().take(20).collect();
        assert!(window.texts().join(" ").contains(&start), "{:?}", window.texts());
        window.click("Cancel", &mut draw);
        assert!(changes(&window).is_empty(), "cancel sent nothing");

        window.click(&window.i18n.t("lan-auth-delay"), &mut draw);
        window.click("Turn off", &mut draw);
        assert_eq!(changes(&window), [json!({"id": "a1", "lan_auth_delay_off": true})]);

        window.change(|a| a.options.lan_auth_delay_off = true);
        window.settle(&mut draw);
        window.click(&window.i18n.t("lan-auth-delay"), &mut draw);
        assert_eq!(changes(&window)[1], json!({"id": "a1", "lan_auth_delay_off": false}));
    }
}
