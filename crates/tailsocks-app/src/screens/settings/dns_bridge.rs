//! The DNS bridge of the whole app: a DNS server on this computer that asks the
//! resolver of one account through that account's SOCKS5 proxy. The layer runs
//! it and says what became of it in the snapshot, so nothing here is guessed
//! from what was clicked.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{DnsBridge, dns_bridge};
use tailsocks_backend::{Account, Call};

use super::edit::Action;
use super::rows::{self, Words};
use crate::design::Tone;
use crate::i18n::I18n;
use crate::ui::Cx;

#[derive(Default)]
pub struct Form {
    change: Action,
    address: Option<String>,
    port: Option<String>,
    /// The message of what is wrong with the port that was typed.
    invalid: Option<&'static str>,
}

/// `host:port` as a program takes it. An IPv6 address needs brackets.
pub fn socket(bridge: &DnsBridge) -> String {
    if bridge.address.contains(':') {
        format!("[{}]:{}", bridge.address, bridge.port)
    } else {
        format!("{}:{}", bridge.address, bridge.port)
    }
}

/// What the state is, in words and in a tone. A state that is not known here
/// is said to be unknown, never "off".
pub fn state(i18n: &I18n, bridge: &DnsBridge) -> (Tone, String) {
    match bridge.state.as_str() {
        dns_bridge::OFF => (Tone::Plain, i18n.t("dnsb-state-off")),
        dns_bridge::STARTING => (Tone::Info, i18n.t("dnsb-state-starting")),
        dns_bridge::ON => {
            let listen = if bridge.listen.is_empty() { socket(bridge) } else { bridge.listen.clone() };
            (Tone::Good, i18n.tf("dnsb-state-on", &[("address", listen.into())]))
        }
        dns_bridge::ERROR => (Tone::Bad, i18n.tf("dnsb-state-error", &[("reason", bridge.problem.clone().into())])),
        _ => (Tone::Unknown, i18n.t("dnsb-state-unknown")),
    }
}

/// What the switch sends, also from the popover. Without an account it
/// cannot be turned on, unless there is only one: `None` then.
pub fn switch_call(bridge: &DnsBridge, accounts: &[Account], on: bool) -> Option<Call> {
    let only = (accounts.len() == 1).then(|| accounts[0].id.clone());
    if on && bridge.account.is_empty() && only.is_none() {
        return None;
    }
    let account = (on && bridge.account.is_empty()).then_some(only).flatten();
    Some(Call::DnsBridgeSet { on: Some(on), account, address: None, port: None })
}

/// The port that was typed, if it is one.
pub fn parse_port(text: &str) -> Option<u16> {
    text.trim().parse::<u16>().ok().filter(|port| *port != 0)
}

impl Form {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        let busy = self.change.busy();
        if self.change.answer.take().is_some() {
            self.address = None;
            self.port = None;
        }
        let bridge = cx.view.snapshot.dns_bridge.clone();
        let accounts = &cx.view.snapshot.accounts;
        let ctx = ui.ctx().clone();
        let mut call = None;
        rows::group(ui, cx, "", busy, |group| {
            let Some(bridge) = &bridge else {
                // An older layer has none, and nothing here is "off".
                for (title, hint) in [
                    ("dnsb-on", "dnsb-hint"),
                    ("dnsb-account", "dnsb-account-hint"),
                    ("dnsb-address", "dnsb-address-hint"),
                    ("dnsb-port", "dnsb-port-hint"),
                ] {
                    group.fact(Words::new(cx, title, &[hint]).state(Tone::Unknown, cx.t("dnsb-unknown")).row());
                }
                return;
            };
            let (tone, line) = state(cx.i18n, bridge);
            let cannot = switch_call(bridge, accounts, !bridge.on).is_none();
            let why = rows::offline(cx).or_else(|| cannot.then(|| cx.t("dnsb-choose")));
            let words = Words::new(cx, "dnsb-on", &["dnsb-hint"]).state(tone, line).blocked(why);
            if let Some(on) = rows::switch(group, &words, Some(bridge.on)) {
                call = switch_call(bridge, accounts, on);
            }

            let mut options: Vec<(String, String)> = vec![(String::new(), cx.t("dnsb-account-none"))];
            options.extend(accounts.iter().map(|a| (a.id.clone(), a.name.clone())));
            if !options.iter().any(|(id, _)| *id == bridge.account) {
                options.push((bridge.account.clone(), cx.t("dnsb-account-gone")));
            }
            let words = Words::new(cx, "dnsb-account", &["dnsb-account-hint"]).blocked(rows::offline(cx));
            if let Some(id) = group.choice(words.row(), &bridge.account, &options) {
                call = Some(Call::DnsBridgeSet { on: None, account: Some(id), address: None, port: None });
            }

            let mut words = Words::new(cx, "dnsb-address", &["dnsb-address-hint"]);
            if bridge.outside {
                words = words.state(Tone::Warn, cx.t("dnsb-outside"));
            }
            let words = words.blocked(rows::offline(cx));
            if let Some(address) =
                rows::draft_row(group, cx, ("dnsb-address", &words), (&mut self.address, &bridge.address))
            {
                call = Some(Call::DnsBridgeSet { on: None, account: None, address: Some(address), port: None });
            }

            let words = Words::new(cx, "dnsb-port", &["dnsb-port-hint"]).blocked(rows::offline(cx));
            let current = bridge.port.to_string();
            if let Some(text) = rows::draft_row(group, cx, ("dnsb-port", &words), (&mut self.port, &current)) {
                match parse_port(&text) {
                    Some(port) => {
                        self.invalid = None;
                        call = Some(Call::DnsBridgeSet { on: None, account: None, address: None, port: Some(port) });
                    }
                    None => self.invalid = Some("dnsb-port-bad"),
                }
            }
            if self.port.is_none() {
                self.invalid = None;
            }

            let words = Words::new(cx, "dnsb-copy", &["dnsb-copy-hint"]).line(socket(bridge));
            if group.button(words.row(), &cx.t("dnsb-copy-button")).clicked() {
                ctx.copy_text(socket(bridge));
            }

            if bridge.state == dns_bridge::ON {
                let line = cx.i18n.tf(
                    "dnsb-queries-line",
                    &[("queries", bridge.queries.into()), ("failures", bridge.failures.into())],
                );
                let tone = if bridge.failures > 0 { Tone::Info } else { Tone::Plain };
                // Why the newest one failed, if it did, is behind the "i".
                let words =
                    Words::new(cx, "dnsb-queries", &["dnsb-queries-hint"]).state(tone, line).more(&bridge.problem);
                group.fact(words.row());
            }
        });
        if let Some(call) = call {
            self.change.send(ui, cx, call);
        }
        rows::result(ui, cx, "dnsb", busy.then_some("settings-saving"), &self.change.error);
        if let Some(message) = self.invalid {
            let words = Words::new(cx, "settings-failed", &[]).state(Tone::Bad, cx.t(message));
            rows::problem(ui, cx, "dnsb-port", &words);
        }
    }
}

/// Only here so that a page of an account can call it.
pub fn ui(form: &mut Form, ui: &mut Ui, cx: &Cx, _account: &Account) {
    form.ui(ui, cx);
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use serde_json::{json, to_value};

    use super::*;
    use crate::screens::nodes::testing::{Window, account};

    fn bridge(state: &str) -> DnsBridge {
        DnsBridge {
            address: "127.0.0.1".into(),
            port: 1053,
            state: state.into(),
            listen: if state == "on" { "127.0.0.1:1053".into() } else { String::new() },
            ..DnsBridge::default()
        }
    }

    /// As if the layer sent a new snapshot.
    fn show(window: &Window, bridge: Option<DnsBridge>) {
        let mut view = window.fake.view.lock().unwrap();
        let mut snapshot = (*view.snapshot).clone();
        snapshot.dns_bridge = bridge;
        view.snapshot = Arc::new(snapshot);
    }

    fn sent(window: &Window) -> Vec<serde_json::Value> {
        let calls = window.fake.calls.lock().unwrap();
        calls
            .iter()
            .filter(|call| matches!(call, Call::DnsBridgeSet { .. }))
            .map(|call| to_value(call).unwrap())
            .collect()
    }

    #[test]
    fn a_port_is_a_number_from_1_to_65535() {
        for (text, port) in [("1053", Some(1053)), (" 53 ", Some(53)), ("65535", Some(65535))] {
            assert_eq!(parse_port(text), port, "{text}");
        }
        for text in ["", "0", "65536", "-1", "10 53", "1053.0", "port"] {
            assert_eq!(parse_port(text), None, "{text}");
        }
    }

    #[test]
    fn the_address_has_brackets_if_it_is_ipv6() {
        let mut b = bridge("off");
        assert_eq!(socket(&b), "127.0.0.1:1053");
        b.address = "::1".into();
        assert_eq!(socket(&b), "[::1]:1053");
    }

    #[test]
    fn a_state_that_is_not_known_is_not_off() {
        let window = Window::new(vec![account(0)]);
        let mut seen = Vec::new();
        let mut window = window;
        window.settle(&mut |_, cx| {
            for s in ["off", "starting", "on", "error", "something new", ""] {
                let mut b = bridge(s);
                b.problem = "busy".into();
                seen.push((s.to_owned(), state(cx.i18n, &b)));
            }
        });
        let tone = |name: &str| seen.iter().find(|(s, _)| s == name).unwrap().1.0;
        assert_eq!(tone("off"), Tone::Plain);
        assert_eq!(tone("on"), Tone::Good);
        assert_eq!(tone("error"), Tone::Bad);
        assert_eq!(tone("something new"), Tone::Unknown);
        assert_eq!(tone(""), Tone::Unknown, "a state that is missing is not off");
        let line = |name: &str| seen.iter().find(|(s, _)| s == name).unwrap().1.1.clone();
        assert_eq!(line("on"), "On at 127.0.0.1:1053");
        assert_eq!(line("error"), "Not listening: busy");
        assert_ne!(line("something new"), line("off"));
    }

    #[test]
    fn turning_it_on_with_one_account_sends_that_account_and_nothing_else() {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 1200.0;
        show(&window, Some(bridge("off")));
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| form.ui(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("DNS bridge") && window.shows("Off"), "{:?}", window.texts());
        window.click("DNS bridge", &mut draw);
        assert_eq!(sent(&window), [json!({"method": "dns_bridge.set", "params": {"on": true, "account": "a1"}})]);
    }

    #[test]
    fn with_several_accounts_one_must_be_chosen_first() {
        let second = Account { id: "a2".into(), name: "Work".into(), ..account(0) };
        let mut window = Window::new(vec![account(0), second]);
        window.size.y = 1200.0;
        show(&window, Some(bridge("off")));
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| form.ui(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Choose an account first"), "{:?}", window.texts());
        window.click("DNS bridge", &mut draw);
        assert!(sent(&window).is_empty(), "it was turned on without an account");
        // Once one is chosen, the switch works and sends only the switch.
        let mut chosen = bridge("off");
        chosen.account = "a2".into();
        show(&window, Some(chosen));
        window.settle(&mut draw);
        assert!(!window.shows("Choose an account first"));
        window.click("DNS bridge", &mut draw);
        assert_eq!(sent(&window), [json!({"method": "dns_bridge.set", "params": {"on": true}})]);
    }

    #[test]
    fn an_error_a_warning_and_the_address_to_copy_are_shown() {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 1200.0;
        let mut b = bridge("error");
        b.on = true;
        b.account = "a1".into();
        b.problem = "cannot listen on 127.0.0.1:1053 (UDP): address already in use".into();
        show(&window, Some(b.clone()));
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| form.ui(ui, cx);
        window.settle(&mut draw);
        assert!(
            window.shows("Not listening: cannot listen on 127.0.0.1:1053 (UDP): address already in use"),
            "{:?}",
            window.texts()
        );
        assert!(!window.shows("Devices of the network can use this bridge. It has no password."));
        window.click("Copy", &mut draw);
        assert_eq!(window.copied.as_deref(), Some("127.0.0.1:1053"));
        assert!(sent(&window).is_empty(), "a copy changes nothing");

        b.address = "192.168.1.5".into();
        b.outside = true;
        b.state = "on".into();
        b.listen = "192.168.1.5:1053".into();
        b.problem = String::new();
        b.queries = 7;
        b.failures = 2;
        show(&window, Some(b));
        window.settle(&mut draw);
        assert!(
            window.shows("Devices of the network can use this bridge. It has no password."),
            "{:?}",
            window.texts()
        );
        assert!(window.shows("7 queries, 2 failed"), "{:?}", window.texts());
    }

    #[test]
    fn an_older_layer_has_no_bridge_and_nothing_is_called_off() {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 1200.0;
        show(&window, None);
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| form.ui(ui, cx);
        window.settle(&mut draw);
        for title in ["DNS bridge", "DNS bridge account", "DNS bridge address", "DNS bridge port"] {
            assert!(window.shows(title), "{title}: {:?}", window.texts());
        }
        assert!(window.shows("Not known: TailSocks does not say") && !window.shows("Off"), "{:?}", window.texts());
        window.click("DNS bridge", &mut draw);
        assert!(sent(&window).is_empty());
    }

    #[test]
    fn the_account_is_chosen_from_the_list_and_a_removed_one_is_said_to_be() {
        let second = Account { id: "a2".into(), name: "Work".into(), ..account(0) };
        let mut window = Window::new(vec![account(0), second]);
        window.size.y = 1200.0;
        let mut b = bridge("on");
        b.on = true;
        b.account = "gone".into();
        show(&window, Some(b));
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| form.ui(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Removed account"), "{:?}", window.texts());
    }
}
