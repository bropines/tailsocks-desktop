//! The names of an account, its control server and its login.

use eframe::egui::{Id, Ui};
use serde::Deserialize;
use serde_json::Value;
use tailsocks_backend::protocol::{LoggedOut, Prefs};
use tailsocks_backend::{Account, Call, Link, Process};

use super::super::device::now;
use super::super::page;
use super::edit::{Action, Field};
use super::rows::{self, TextRow, Words};
use super::{Screen, console};
use crate::design::look::Os;
use crate::design::{Tone, parts};
use crate::ui::Cx;

#[derive(Default)]
pub struct Form {
    name: Field,
    hostname: Field,
    rename: Action,
    prefs: Action,
    logout: Action,
    /// Asks whether to log out.
    asking: bool,
    console: console::Form,
}

/// tailscaled's settings, or the message that says why there are none.
pub fn known(account: &Account) -> Result<&Prefs, &'static str> {
    match &account.prefs {
        _ if account.process != Process::Running => Err("settings-not-running"),
        _ if account.state == "NeedsLogin" => Err("settings-needs-login"),
        Some(prefs) => Ok(prefs),
        None => Err("settings-unknown"),
    }
}

/// `Err` is the message that says why a logout is not possible.
fn can_log_out(account: &Account) -> Result<(), &'static str> {
    match account.process {
        Process::Running if account.state == "NeedsLogin" => Err("settings-logged-out"),
        Process::Running => Ok(()),
        _ => Err("settings-logout-not-running"),
    }
}

/// When the login ends, as a message with its number. 0 is not known: the
/// layer may know it only for other devices.
fn login_ends(account: &Account, now: i64) -> Option<(Tone, &'static str, i64)> {
    let node = account.node.as_ref()?;
    let left = node.key_expiry - now;
    match node.key_expiry {
        _ if node.expired => Some((Tone::Bad, "settings-key-over", 0)),
        0 => None,
        _ if left <= 0 => Some((Tone::Bad, "settings-key-over", 0)),
        _ if left < 86400 => Some((Tone::Warn, "settings-key-day", 0)),
        _ => Some((Tone::Plain, "settings-key-days", left / 86400)),
    }
}

/// Why the control server may still list this device after the logout.
fn unconfirmed(answer: Option<&Value>) -> Option<String> {
    let LoggedOut { unconfirmed } = LoggedOut::deserialize(answer?).ok()?;
    (!unconfirmed.is_empty()).then_some(unconfirmed)
}

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx, account: &Account) {
    screen.accounts.entry(account.id.clone()).or_default().ui(ui, cx, account);
}

impl Form {
    fn save_name(&mut self, ui: &Ui, cx: &Cx, account: &Account, name: String) {
        self.name.typed(&account.name, name.clone());
        self.rename.send(ui, cx, Call::Rename { id: account.id.clone(), name });
    }

    fn save_hostname(&mut self, ui: &Ui, cx: &Cx, account: &Account, prefs: &Prefs, hostname: String) {
        self.hostname.typed(&prefs.hostname, hostname.clone());
        let call = Call::Prefs {
            id: account.id.clone(),
            hostname: Some(hostname),
            accept_routes: None,
            shields_up: None,
            exit_node_lan: None,
            tailnet_dns_off: None,
        };
        self.prefs.send(ui, cx, call);
    }

    fn log_out(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        self.asking = false;
        self.logout.send(ui, cx, Call::Logout { id: account.id.clone() });
    }

    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.names_ui(ui, cx, account);
        parts::gap(ui);
        self.login_ui(ui, cx, account);
        if console::here(Os::THIS) {
            parts::gap(ui);
            self.console.ui(ui, cx, account);
        }
    }

    fn names_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let (renaming, changing) = (self.rename.busy(), self.prefs.busy());
        let waits = |busy: bool| rows::offline(cx).or_else(|| busy.then(|| cx.t("settings-saving")));
        let (mut name, mut hostname) = (None, None);
        rows::group(ui, cx, "", false, |group| {
            let words = Words::new(cx, "settings-name", &["settings-name-hint"]);
            let row = TextRow {
                id: Id::unique((&account.id, "name")),
                title: "settings-name",
                current: &account.name,
                placeholder: "",
                blocked: waits(renaming),
                may_be_empty: false,
            };
            name = row.show(group, cx, &words, &mut self.name);
            let words = Words::new(cx, "settings-hostname", &["settings-hostname-hint"]);
            match known(account) {
                Ok(prefs) => {
                    let row = TextRow {
                        id: Id::unique((&account.id, "hostname")),
                        title: "settings-hostname",
                        current: &prefs.hostname,
                        placeholder: &cx.t("settings-hostname-empty"),
                        blocked: waits(changing),
                        may_be_empty: true,
                    };
                    let save = row.show(group, cx, &words, &mut self.hostname);
                    hostname = save.map(|hostname| (prefs, hostname));
                }
                Err(why) => group.fact(words.state(Tone::Unknown, cx.t(why)).row()),
            }
        });
        if let Some(name) = name {
            self.save_name(ui, cx, account, name);
        }
        if let Some((prefs, hostname)) = hostname {
            self.save_hostname(ui, cx, account, prefs, hostname);
        }
        rows::result(ui, cx, "name", renaming.then_some("settings-saving"), &self.rename.error);
        rows::result(ui, cx, "hostname", changing.then_some("settings-saving"), &self.prefs.error);
    }

    fn login_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let running = self.logout.busy();
        let can = can_log_out(account);
        rows::group(ui, cx, "", running, |group| {
            let server = if account.control_url.is_empty() { "Tailscale" } else { account.control_url.as_str() };
            group.fact(Words::new(cx, "settings-server", &[]).line(server.to_owned()).row());
            let current = cx.view.link == Link::Connected && known(account).is_ok();
            if let Some((tone, text, days)) = login_ends(account, now()).filter(|_| current) {
                let text = cx.i18n.tf(text, &[("count", days.into())]);
                group.fact(Words::new(cx, "settings-key", &[]).state(tone, text).row());
            }
            let why = rows::offline(cx).or_else(|| can.err().map(|why| cx.t(why)));
            let words = Words::new(cx, "settings-logout-title", &["settings-logout-hint"]).blocked(why);
            if group.button(words.row(), &cx.t("settings-logout-ask")).clicked() {
                self.asking = true;
            }
        });
        rows::result(ui, cx, "logout", running.then_some("settings-logout-running"), &self.logout.error);
        if let Some(reason) = unconfirmed(self.logout.answer.as_ref()) {
            let words = Words::new(cx, "settings-logout-unconfirmed", &["settings-logout-unconfirmed-hint"]);
            rows::problem(ui, cx, "unconfirmed", &words.state(Tone::Warn, reason));
        }
        if self.asking {
            let can = cx.view.link == Link::Connected && can.is_ok() && !running;
            self.question(ui, cx, account, can);
        }
    }

    fn question(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, can: bool) {
        let question = page::Question {
            id: &format!("logout {}", account.id),
            title: &cx.i18n.tf("settings-question", &[("name", account.name.as_str().into())]),
            yes: &cx.t("settings-logout"),
            cancel: &cx.t("settings-cancel"),
            can,
        };
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            let paired = (account.remote_paired > 0).then_some("remote-logout");
            let usual = ["settings-question-node", "settings-question-proxy", "settings-question-reset"];
            for text in usual.into_iter().chain(paired) {
                ui.add_space(4.0);
                ui.label(cx.t(text));
            }
        });
        match answer {
            Some(true) => self.log_out(ui, cx, account),
            Some(false) => self.asking = false,
            None => {}
        }
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use serde_json::{json, to_value};
    use tailsocks_backend::{Error, Fake, Node};

    use super::super::testing::calls;
    use super::*;

    fn account(process: Process, state: &str, prefs: Option<Prefs>) -> Account {
        Account { id: "a1".into(), name: "Home".into(), process, state: state.into(), prefs, ..Account::default() }
    }

    #[test]
    fn shows_only_known_settings() {
        let prefs = Some(Prefs { shields_up: true, ..Prefs::default() });
        for state in ["Running", "Stopped", "Starting", "NeedsMachineAuth"] {
            assert_eq!(known(&account(Process::Running, state, prefs.clone())).ok(), prefs.as_ref());
            assert_eq!(can_log_out(&account(Process::Running, state, None)), Ok(()));
        }
        assert_eq!(known(&account(Process::Running, "Running", None)), Err("settings-unknown"));
        let logged_out = account(Process::Running, "NeedsLogin", prefs.clone());
        assert_eq!(known(&logged_out), Err("settings-needs-login"));
        assert_eq!(can_log_out(&logged_out), Err("settings-logged-out"));
        for process in [Process::Stopped, Process::Starting, Process::Waiting, Process::Failed] {
            let a = account(process, "", prefs.clone());
            assert_eq!(known(&a), Err("settings-not-running"));
            assert_eq!(can_log_out(&a), Err("settings-logout-not-running"));
        }
    }

    #[test]
    fn says_only_what_is_known_about_the_end_of_the_login() {
        let with = |key_expiry, expired| {
            let node = Some(Node { key_expiry, expired, ..Node::default() });
            login_ends(&Account { node, ..account(Process::Running, "Running", None) }, 1000)
        };
        assert_eq!(login_ends(&account(Process::Running, "Running", None), 1000), None);
        assert_eq!(with(0, false), None, "0 is not known, and not never");
        assert_eq!(with(0, true), Some((Tone::Bad, "settings-key-over", 0)));
        assert_eq!(with(1000, false), Some((Tone::Bad, "settings-key-over", 0)));
        assert_eq!(with(1001, false), Some((Tone::Warn, "settings-key-day", 0)));
        assert_eq!(with(1000 + 3 * 86400, false), Some((Tone::Plain, "settings-key-days", 3)));
    }

    #[test]
    fn sends_only_what_changed() {
        let fake = Arc::new(Fake::default());
        let prefs = Prefs { hostname: "pc".into(), accept_routes: true, ..Prefs::default() };
        let a = account(Process::Running, "Running", Some(prefs.clone()));
        let sent = calls(&fake, |ui, cx| {
            let mut form = Form { asking: true, ..Form::default() };
            form.save_name(ui, cx, &a, "Office".into());
            form.save_hostname(ui, cx, &a, &prefs, String::new());
            form.log_out(ui, cx, &a);
            assert!(!form.asking);
            // Until the snapshot has it, the new name stays.
            form.name.update("Home", false);
            assert_eq!(form.name.text("Home"), "Office");
        });
        assert_eq!(
            sent,
            [
                json!({"method": "account.rename", "params": {"id": "a1", "name": "Office"}}),
                json!({"method": "account.prefs", "params": {"id": "a1", "hostname": ""}}),
                json!({"method": "account.logout", "params": {"id": "a1"}}),
            ]
        );
    }

    /// Drawing alone sends nothing, in any state.
    #[test]
    fn drawing_sends_nothing() {
        let fake = Arc::new(Fake::default());
        for a in [
            account(Process::Stopped, "", None),
            account(Process::Running, "NeedsLogin", None),
            account(Process::Running, "Running", Some(Prefs { shields_up: true, ..Prefs::default() })),
        ] {
            let sent = calls(&fake, |ui, cx| Form { asking: true, ..Form::default() }.ui(ui, cx, &a));
            assert!(sent.is_empty(), "{sent:?}");
        }
    }

    #[test]
    fn says_when_the_server_did_not_confirm_the_logout() {
        let fake = Arc::new(Fake::default());
        let a = account(Process::Running, "Running", None);
        calls(&fake, |ui, cx| {
            let mut form = Form::default();
            for (answer, want) in [
                (json!({"unconfirmed": "the reason"}), Some("the reason")),
                (json!({}), None), // also from an older layer
            ] {
                *fake.answers.lock().unwrap() = vec![Ok(answer)];
                form.log_out(ui, cx, &a);
                assert_eq!(unconfirmed(form.logout.answer.as_ref()), None, "the old answer is gone");
                assert!(!form.logout.busy() && form.logout.error.is_empty());
                assert_eq!(unconfirmed(form.logout.answer.as_ref()).as_deref(), want);
            }
        });
    }

    #[test]
    fn an_error_stays_until_the_next_call() {
        let fake = Arc::new(Fake::default());
        let a = account(Process::Running, "Running", None);
        calls(&fake, |ui, cx| {
            let failed = Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() };
            *fake.answers.lock().unwrap() = vec![Err(failed)];
            let mut form = Form::default();
            form.log_out(ui, cx, &a);
            assert!(form.logout.job.is_some());
            assert!(!form.logout.busy() && !form.logout.busy());
            assert_eq!(form.logout.error.text, "the reason");
            form.log_out(ui, cx, &a);
            assert!(form.logout.error.is_empty());
            assert!(!form.logout.busy() && form.logout.error.is_empty());
        });
    }

    /// Nobody tells the devices that their tokens are deleted here.
    #[test]
    fn the_question_says_that_managed_devices_are_not_told() {
        use super::super::super::nodes::testing::{Window, account as ready};

        for (paired, language) in [(0, "en"), (2, "en"), (0, "ru"), (2, "ru")] {
            let a = Account { remote_paired: paired, ..ready(0) };
            let mut window = Window::new(vec![a.clone()]);
            (window.i18n, window.size.y) = (crate::i18n::I18n::new(Some(language)), 700.0);
            let mut form = Form { asking: true, ..Form::default() };
            window.settle(&mut |ui, cx| form.ui(ui, cx, &a));
            let text = window.i18n.t("remote-logout");
            assert_eq!(window.shows(&text), paired > 0, "{language}, {paired}: {:?}", window.texts());
        }
    }

    /// The reason and what it means are both there after the call, and a
    /// logout needs the answer to its question.
    #[test]
    fn a_logout_needs_its_question_and_shows_what_is_not_confirmed() {
        use super::super::super::nodes::testing::{Window, account as ready};

        let mut window = Window::new(vec![ready(0)]);
        window.size.y = 700.0;
        let mut form = Form::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            form.ui(ui, cx, &account);
        };
        window.click("Log out…", &mut draw);
        assert!(window.shows("Log out of “Personal”?") && window.shows("connect directly, without Tailscale"));
        assert!(window.fake.calls.lock().unwrap().is_empty(), "it was only asked");
        window.fake.answers.lock().unwrap().push(Ok(json!({"unconfirmed": "no route to the server"})));
        window.click("Log out", &mut draw);
        let sent: Vec<_> = window.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect();
        assert_eq!(sent, [json!({"method": "account.logout", "params": {"id": "a1"}})]);
        assert!(window.shows("did not confirm") && window.shows("no route to the server"));
    }
}
