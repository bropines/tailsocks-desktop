//! The ports of an account's proxies: a part of the settings.

use std::net::SocketAddr;

use eframe::egui::{TextEdit, Ui};
use tailsocks_backend::{Account, Call, Link, Process};

use super::page;
use super::settings::rows::{self, Unsaved, Words};
use crate::design::Tone;
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// The layer takes no lower one.
const LOWEST: u16 = 1024;

/// SOCKS5 and HTTP: `None` stays, and 0 is a free one that the layer chooses.
type Change = [Option<u16>; 2];

const FREE: Change = [Some(0), Some(0)];

/// `None` if the layer has sent no address that is known here.
fn port_of(address: &str) -> Option<u16> {
    address.parse().ok().map(|a: SocketAddr| a.port())
}

/// The HTTP port, also while the proxy is off: the account keeps it.
fn http_port(account: &Account) -> Option<u16> {
    port_of(&account.http_addr).or((account.http_port > 0).then_some(account.http_port))
}

/// The address that a port stands for, as in the question.
fn shown(address: &str, port: Option<u16>) -> String {
    match (address.is_empty(), port) {
        (true, Some(port)) => format!("127.0.0.1:{port}"),
        _ => address.to_owned(),
    }
}

/// Both ports in one line, or that they are not known.
pub fn now(i18n: &I18n, account: &Account) -> (Tone, String) {
    match (port_of(&account.socks_addr), http_port(account)) {
        (Some(socks), Some(http)) => {
            let args = [("socks", socks.to_string().into()), ("http", http.to_string().into())];
            (Tone::Plain, i18n.tf("ports-now", &args))
        }
        _ => (Tone::Unknown, i18n.t("ports-unknown")),
    }
}

/// What is wrong with the ports. The layer checks them again and knows more,
/// for example whether they are free.
#[derive(Debug, PartialEq)]
enum Wrong {
    NoPort,
    Same(u16),
    /// The name of the other account.
    Used(u16, String),
}

impl Wrong {
    fn text(&self, i18n: &I18n) -> String {
        match self {
            Wrong::NoPort => i18n.t("ports-wrong"),
            Wrong::Same(port) => i18n.tf("ports-same", &[("port", port.to_string().into())]),
            Wrong::Used(port, name) => {
                i18n.tf("ports-used", &[("port", port.to_string().into()), ("name", name.as_str().into())])
            }
        }
    }
}

/// What the typed ports change. `all` are all accounts, also stopped ones.
fn change(account: &Account, all: &[Account], socks: &str, http: &str) -> Result<Change, Wrong> {
    let read = |text: &str, old: Option<u16>| {
        let port = text.trim().parse::<u16>().ok().filter(|p| *p >= LOWEST || Some(*p) == old);
        port.map(|p| (p, old)).ok_or(Wrong::NoPort)
    };
    let (socks, http) = (read(socks, port_of(&account.socks_addr))?, read(http, http_port(account))?);
    if socks.0 == http.0 {
        return Err(Wrong::Same(socks.0));
    }
    let change = [socks, http].map(|(new, old)| (Some(new) != old).then_some(new));
    for port in change.into_iter().flatten() {
        let has = |a: &Account| port_of(&a.socks_addr) == Some(port) || http_port(a) == Some(port);
        if let Some(other) = all.iter().find(|a| a.id != account.id && has(a)) {
            return Err(Wrong::Used(port, other.name.clone()));
        }
    }
    Ok(change)
}

/// What the question says about each port that changes.
fn changes(i18n: &I18n, account: &Account, change: Change) -> Vec<String> {
    let proxies = [("SOCKS5", account.socks_addr.clone()), ("HTTP", shown(&account.http_addr, http_port(account)))];
    let line = |((proxy, old), port): ((&str, String), Option<u16>)| {
        let args = [("proxy", proxy.into()), ("old", old.as_str().into()), ("port", port?.to_string().into())];
        Some(i18n.tf(if port == Some(0) { "ports-change-free" } else { "ports-change" }, &args))
    };
    proxies.into_iter().zip(change).filter_map(line).collect()
}

#[derive(Default)]
pub struct Form {
    /// What the person types, until it is saved.
    socks: Option<String>,
    http: Option<String>,
    /// Asks whether to change them.
    asking: Option<Change>,
    job: Option<Job>,
    error: Failure,
}

impl Form {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        if let Some(result) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            match result {
                Ok(_) => *self = Form::default(),
                Err(e) => self.error = e.into(),
            }
        }
        self.rows(ui, cx, account);
        if let Some(change) = self.asking {
            let can = cx.view.link == Link::Connected && self.job.is_none();
            self.question(ui, cx, account, change, can);
        }
    }

    fn rows(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        const FIELD: f32 = 80.0;
        let now = [port_of(&account.socks_addr), http_port(account)];
        let now = now.map(|port| port.map(|port| port.to_string()).unwrap_or_default());
        let mut typed = now.clone();
        let mut asked = None;
        rows::group(ui, cx, "", self.job.is_some(), |group| {
            let (tone, line) = self::now(cx.i18n, account);
            let words = Words::new(cx, "ports-title", &["ports-hint"]).state(tone, line).blocked(rows::offline(cx));
            if group.button(words.row(), &cx.t("ports-free")).clicked() {
                asked = Some(FREE);
            }
            for (n, (name, draft)) in [("SOCKS5", &mut self.socks), ("HTTP", &mut self.http)].into_iter().enumerate() {
                group.custom(Words::named(name.into()).row(), FIELD, |ui| {
                    if let Some(text) = draft.as_ref() {
                        typed[n].clone_from(text);
                    }
                    let edit = TextEdit::singleline(&mut typed[n]).desired_width(FIELD);
                    if ui.add(edit).accessible_name(name).changed() {
                        *draft = Some(typed[n].clone());
                    }
                });
                // Also after an error that came although the ports were saved.
                draft.take_if(|d| d.trim() == now[n]);
            }
            if self.socks.is_none() && self.http.is_none() {
                return;
            }
            let change = change(account, &cx.view.snapshot.accounts, &typed[0], &typed[1]);
            let (tone, line) = match (&change, rows::offline(cx)) {
                (Err(why), _) => (Tone::Bad, why.text(cx.i18n)),
                (Ok(_), Some(offline)) => (Tone::Info, offline),
                (Ok(_), None) => (Tone::Plain, String::new()),
            };
            let can = change.is_ok() && rows::offline(cx).is_none();
            let unsaved = Unsaved { title: "ports-title", save: "ports-save", tone, line: &line, can };
            match unsaved.show(group, cx) {
                Some(true) => asked = change.ok(),
                Some(false) => {
                    (self.socks, self.http) = (None, None);
                    self.error.clear();
                }
                None => {}
            }
        });
        if asked.is_some() {
            self.asking = asked;
            self.error.clear();
        }
        rows::result(ui, cx, "ports", self.job.is_some().then_some("ports-changing"), &self.error);
    }

    fn question(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, change: Change, can: bool) {
        let question = page::Question {
            id: &format!("ports {}", account.id),
            title: &cx.i18n.tf("ports-question", &[("name", account.name.as_str().into())]),
            yes: &cx.t("ports-confirm"),
            cancel: &cx.t("app-cancel"),
            can,
        };
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            let mut texts = changes(cx.i18n, account, change);
            let stopped = account.process == Process::Stopped;
            texts.push(cx.t(if stopped { "ports-stopped" } else { "ports-restart" }));
            texts.extend(["ports-programs", "ports-system", "ports-browser", "ports-control"].map(|id| cx.t(id)));
            for text in texts {
                ui.add_space(6.0);
                ui.label(text);
            }
        });
        if answer == Some(true) {
            let [socks, http] = change;
            self.job = Some(cx.call(ui, Call::Ports { id: account.id.clone(), socks, http }));
        }
        if answer.is_some() {
            self.asking = None;
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};
    use tailsocks_backend::Error;

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn test_account() -> Account {
        Account { http_addr: "127.0.0.1:1056".into(), ..account(0) }
    }

    #[test]
    fn checks_what_is_typed() {
        let a = test_account(); // SOCKS5 has 1055
        let other = Account {
            id: "a2".into(),
            name: "Work".into(),
            socks_addr: "127.0.0.1:2001".into(),
            http_addr: "127.0.0.1:2002".into(),
            process: Process::Stopped,
            ..Account::default()
        };
        let all = [a.clone(), other];
        let check = |socks: &str, http: &str| change(&a, &all, socks, http);
        assert_eq!(check("1055", "1056"), Ok([None, None]));
        assert_eq!(check(" 1080 ", "1056"), Ok([Some(1080), None]));
        assert_eq!(check("1024", "65535"), Ok([Some(1024), Some(65535)]));
        assert_eq!(check("1056", "1055"), Ok([Some(1056), Some(1055)]), "they change places");
        for wrong in ["", "0", "1023", "65536", "-1", "x", "1 080"] {
            assert_eq!(check(wrong, "1056"), Err(Wrong::NoPort), "{wrong:?}");
            assert_eq!(check("1055", wrong), Err(Wrong::NoPort), "{wrong:?}");
        }
        assert_eq!(check("1056", "1056"), Err(Wrong::Same(1056)));
        assert_eq!(check("2002", "1056"), Err(Wrong::Used(2002, "Work".into())), "also a stopped one");
        assert_eq!(check("1055", "2001"), Err(Wrong::Used(2001, "Work".into())));
        // A port from a file that was edited by hand stays if it is not changed.
        let low = Account { socks_addr: "127.0.0.1:80".into(), ..a.clone() };
        assert_eq!(change(&low, &[], "80", "1080"), Ok([None, Some(1080)]));
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            assert!(Wrong::Same(1056).text(&i18n).contains("1056"), "{language}: a plain number");
            let used = Wrong::Used(2002, "Work".into()).text(&i18n);
            assert!(used.contains("2002") && used.contains("Work"), "{used}");
            assert_eq!(changes(&i18n, &a, [None, None]), [""; 0]);
            let one = changes(&i18n, &a, [None, Some(1080)]);
            assert!(one[0].contains("HTTP") && one[0].contains("127.0.0.1:1056") && one[0].contains("1080"), "{one:?}");
            let both = changes(&i18n, &a, FREE);
            assert!(both[0].contains("127.0.0.1:1055") && !both[0].contains(" 0"), "{both:?}");
            assert_eq!((one.len(), both.len()), (1, 2));
        }
    }

    #[test]
    fn changes_only_after_the_question() {
        let mut window = Window::new(vec![test_account()]);
        let mut form = Form { socks: Some("1080".into()), ..Form::default() };
        macro_rules! draw {
            () => {
                &mut |ui: &mut Ui, cx: &mut Cx| {
                    let account = cx.account().unwrap().clone();
                    form.ui(ui, cx, &account);
                    assert!(ui.min_rect().width() <= 370.0, "{}", ui.min_rect().width());
                }
            };
        }
        let sent = |window: &Window| -> Vec<_> {
            window.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect()
        };
        window.click("Save…", draw!());
        assert!(window.shows("Change the ports of “Personal”?") && window.shows("127.0.0.1:1055"));
        window.click("Cancel", draw!());
        assert!(sent(&window).is_empty(), "it was only asked");

        // An error keeps what was typed.
        let refused = Error {
            reason_code: String::new(),
            code: "bad_request".into(),
            message: "port 1080 is in use by python3".into(),
        };
        window.fake.answers.lock().unwrap().push(Err(refused));
        form.asking = Some([Some(1080), None]);
        window.click("Change", draw!());
        assert!(window.shows("port 1080 is in use by python3"));
        assert_eq!(form.socks.as_deref(), Some("1080"));
        assert_eq!(sent(&window), [json!({"method": "account.ports", "params": {"id": "a1", "socks": 1080}})]);

        // The ports may be saved although the start failed. Its reason stays.
        window.change(|a| a.socks_addr = "127.0.0.1:1080".into());
        window.settle(draw!());
        assert!(form.socks.is_none() && !form.error.is_empty());

        window.click("Choose free ones…", draw!());
        window.click("Change", draw!());
        assert_eq!(sent(&window)[1], json!({"method": "account.ports", "params": {"id": "a1", "socks": 0, "http": 0}}));
        assert!(form.error.is_empty() && form.asking.is_none());
        assert_eq!(sent(&window).len(), 2);

        // Nothing is known without the layer.
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.click("Choose free ones…", draw!());
        assert!(form.asking.is_none());
    }

    #[test]
    fn the_line_has_both_ports_or_says_that_they_are_not_known() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let (tone, line) = now(&i18n, &test_account());
            assert!(tone == Tone::Plain && line.contains("1055") && line.contains("1056"), "{language}: {line}");
            let unknown = now(&i18n, &Account::default());
            assert_eq!(unknown, (Tone::Unknown, i18n.t("ports-unknown")));
        }
    }
}
