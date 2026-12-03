//! What an account connects to, and what reaches it: subnets, incoming
//! connections, files, and the networks past the kill switch.

use eframe::egui::Ui;
use tailsocks_backend::protocol::Prefs;
use tailsocks_backend::{Account, Call};

use super::super::page;
use super::Screen;
use super::account::known;
use super::edit::Action;
use super::rows::{self, Words};
use crate::design::parts;
use crate::ui::Cx;

#[derive(Default)]
pub struct Form {
    prefs: Action,
    asking: bool,
}

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx, account: &Account) {
    screen.connections.entry(account.id.clone()).or_default().ui(ui, cx, account);
    parts::gap(ui);
    screen.trusted_pac.entry(account.id.clone()).or_default().ui(ui, cx, account);
    parts::gap(ui);
    screen.networks.ui(ui, cx, account);
    parts::gap(ui);
    screen.more.of(cx, account).watch(ui, cx, account);
}

impl Form {
    /// Sends what differs from `prefs`.
    fn save(&mut self, ui: &Ui, cx: &Cx, account: &Account, prefs: &Prefs, routes: bool, shields: bool) {
        let call = Call::Prefs {
            id: account.id.clone(),
            hostname: None,
            accept_routes: (routes != prefs.accept_routes).then_some(routes),
            shields_up: (shields != prefs.shields_up).then_some(shields),
            exit_node_lan: None,
            tailnet_dns_off: None,
        };
        self.prefs.send(ui, cx, call);
    }

    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let (busy, prefs) = (self.prefs.busy(), known(account));
        let why = rows::offline(cx).or_else(|| prefs.err().map(|why| cx.t(why)));
        let mut new = prefs.ok().map(|prefs| (prefs.accept_routes, prefs.shields_up));
        rows::group(ui, cx, "", busy, |group| {
            let mut row = |title: &str, info: &str, value| {
                let words = Words::new(cx, title, &[info]).blocked(why.clone());
                rows::switch(group, &words, value)
            };
            let routes = row("settings-routes", "settings-routes-hint", new.map(|(routes, _)| routes));
            let shields = row("settings-shields", "settings-shields-hint", new.map(|(_, shields)| shields));
            if let Some(new) = &mut new {
                *new = (routes.unwrap_or(new.0), shields.unwrap_or(new.1));
            }
        });
        if let (Ok(prefs), Some((routes, shields))) = (prefs, new)
            && (routes, shields) != (prefs.accept_routes, prefs.shields_up)
        {
            if prefs.shields_up && !shields {
                self.asking = true;
            } else {
                self.save(ui, cx, account, prefs, routes, shields);
            }
        }
        if self.asking {
            let question = page::Question {
                id: &format!("shields {}", account.id),
                title: &cx.t("settings-shields-ask"),
                yes: &cx.t("settings-shields-allow"),
                cancel: &cx.t("app-cancel"),
                can: why.is_none() && !busy && prefs.ok().is_some_and(|p| p.shields_up),
            };
            let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
                ui.label(cx.t("settings-shields-risk"));
            });
            if answer == Some(true)
                && let Ok(prefs) = prefs
            {
                self.save(ui, cx, account, prefs, prefs.accept_routes, false);
            }
            if answer.is_some() {
                self.asking = false;
            }
        }
        rows::result(ui, cx, "connection", busy.then_some("settings-saving"), &self.prefs.error);
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use serde_json::json;
    use tailsocks_backend::{Fake, Process};

    use super::super::testing::calls;
    use super::*;

    #[test]
    fn sends_only_what_changed() {
        let fake = Arc::new(Fake::default());
        let prefs = Prefs { accept_routes: true, ..Prefs::default() };
        let a = Account { id: "a1".into(), ..Account::default() };
        let sent = calls(&fake, |ui, cx| {
            let mut form = Form::default();
            form.save(ui, cx, &a, &prefs, true, true);
            form.save(ui, cx, &a, &prefs, false, false);
        });
        assert_eq!(
            sent,
            [
                json!({"method": "account.prefs", "params": {"id": "a1", "shields_up": true}}),
                json!({"method": "account.prefs", "params": {"id": "a1", "accept_routes": false}}),
            ]
        );
    }

    /// Drawing alone sends nothing, and what is not known is not shown as off.
    #[test]
    fn a_click_sends_one_change_and_only_if_the_value_is_known() {
        use super::super::super::nodes::testing::{Window, account as ready};

        let prefs = Prefs { accept_routes: true, ..Prefs::default() };
        for (known, process) in [(true, Process::Running), (false, Process::Running), (true, Process::Stopped)] {
            let account = Account { prefs: known.then(|| prefs.clone()), process, ..ready(0) };
            let mut window = Window::new(vec![account]);
            let mut form = Form::default();
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                let account = cx.account().unwrap().clone();
                form.ui(ui, cx, &account);
            };
            window.settle(&mut draw);
            assert!(window.fake.calls.lock().unwrap().is_empty());
            window.click("Block incoming connections", &mut draw);
            let sent: Vec<_> =
                window.fake.calls.lock().unwrap().iter().map(|call| serde_json::to_value(call).unwrap()).collect();
            if known && process == Process::Running {
                assert_eq!(sent, [json!({"method": "account.prefs", "params": {"id": "a1", "shields_up": true}})]);
            } else {
                assert!(sent.is_empty(), "{sent:?}");
                let why = if known { "Start the account first" } else { "Not known yet" };
                assert!(window.shows(why), "{:?}", window.texts());
            }
        }
    }

    #[test]
    fn turning_shields_off_needs_confirmation() {
        use super::super::super::nodes::testing::{Window, account as ready};
        let account = Account { prefs: Some(Prefs { shields_up: true, ..Prefs::default() }), ..ready(0) };
        let mut window = Window::new(vec![account]);
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            form.ui(ui, cx, &account);
        };
        window.click("Block incoming connections", &mut draw);
        assert!(window.shows("Devices in your tailnet can reach services"));
        assert!(window.fake.calls.lock().unwrap().is_empty());
        window.click("Allow incoming connections", &mut draw);
        let sent: Vec<_> = window.fake.calls.lock().unwrap().iter().map(|c| serde_json::to_value(c).unwrap()).collect();
        assert_eq!(sent, [json!({"method": "account.prefs", "params": {"id": "a1", "shields_up": false}})]);
    }
}
