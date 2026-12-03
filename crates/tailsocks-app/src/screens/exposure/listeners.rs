//! The TCP ports of this computer's programs, and which of them the account
//! lets its tailnet reach. The layer looks for them only after a click.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{ListenerPort, Listeners, Reach, Settings};
use tailsocks_backend::{Account, Call};

use super::super::diagnostics::Answer;
use super::super::page;
use super::super::ping::short;
use super::super::settings::rows::{self, Words};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// An answer is only shown as long as none of this changes.
type Basis = (String, Option<Settings>, Option<Reach>);

fn basis(a: &Account) -> Basis {
    (a.id.clone(), a.settings.clone(), a.reach.clone())
}

#[derive(Default)]
pub struct Section {
    basis: Basis,
    answer: Answer<Listeners>,
}

/// Whether devices can connect. `blocked` is `None` while that is not known.
fn state(i18n: &I18n, port: &ListenerPort, blocked: Option<bool>) -> (Tone, String) {
    let (tone, text) = match (port.state.as_str(), blocked) {
        ("closed", _) => (Tone::Good, "listen-closed"),
        ("open", Some(true)) => (Tone::Good, "listen-blocked"),
        ("open", Some(false)) => (Tone::Info, "listen-open"),
        ("open", None) => (Tone::Unknown, "listen-maybe"),
        _ => (Tone::Unknown, "serve-unknown"),
    };
    (tone, i18n.t(text))
}

/// Each port is there once, so no two are the same.
fn title(i18n: &I18n, port: &ListenerPort) -> String {
    let program = match port.process.as_str() {
        "" => i18n.t("listen-no-program"),
        program => short(program),
    };
    let own = if port.own { " · TailSocks" } else { "" };
    format!("{} · {program}{own}", port.port)
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let basis = basis(account);
        if self.basis != basis {
            *self = Section { basis, ..Section::default() };
        }
        self.answer.poll();
        let (i18n, found) = (cx.i18n, self.answer.value.as_ref());
        let (tone, line, more) = self.answer.line(cx).unwrap_or_else(|| {
            let count = |found: &Listeners| i18n.tf("listen-found", &[("count", found.ports.len().into())]);
            (Tone::Plain, found.map_or_else(|| i18n.t("listen-line"), count), String::new())
        });
        let words = Words::new(cx, "listen-title", &["listen-hint", "listen-reach"]).more(&more).state(tone, line);
        let mut look = false;
        rows::group(ui, cx, "", false, |group| {
            let row = words.row().icon(Icon::Diagnostics);
            look = group.button_if(self.answer.can_ask(cx), row, &i18n.t("listen-look")).clicked();
            let Some(found) = found else { return };
            let blocked = account.prefs.as_ref().map(|prefs| prefs.shields_up);
            for port in &found.ports {
                let (tone, line) = state(i18n, port, blocked);
                group.fact(Row::new(&title(i18n, port)).state(tone, &line));
            }
        });
        let t = page::tokens(ui.ctx(), cx);
        if found.is_some_and(|found| found.incomplete) {
            parts::hint(ui, &t, &i18n.t("listen-incomplete"));
        }
        if let Some(more) = found.map(|found| found.more).filter(|more| *more > 0) {
            parts::hint(ui, &t, &i18n.tf("net-more", &[("count", more.into())]));
        }
        if look {
            self.answer.ask(ui, cx, Call::Listeners { id: account.id.clone() });
            ui.ctx().request_repaint();
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;
    use tailsocks_backend::protocol::Prefs;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    #[test]
    fn only_what_is_certain_looks_closed() {
        let i18n = I18n::new(Some("en"));
        let port = |state: &str| ListenerPort { port: 22, state: state.into(), ..ListenerPort::default() };
        for (what, blocked, expected) in [
            ("closed", None, Tone::Good),
            ("closed", Some(false), Tone::Good),
            ("open", Some(false), Tone::Info),
            ("open", Some(true), Tone::Good),
            ("open", None, Tone::Unknown),
            ("unknown", Some(true), Tone::Unknown),
            ("new", Some(false), Tone::Unknown),
        ] {
            assert_eq!(state(&i18n, &port(what), blocked).0, expected, "{what}, {blocked:?}");
        }
        assert_eq!(title(&i18n, &port("open")), "22 · program not known");
        let own = ListenerPort { process: "tailscaled".into(), own: true, ..port("closed") };
        assert_eq!(title(&i18n, &own), "22 · tailscaled · TailSocks");
    }

    #[test]
    fn it_looks_only_after_a_click_and_forgets_after_a_change() {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 900.0;
        window.change(|a| a.prefs = Some(Prefs::default()));
        let mut section = Section::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, cx, &account);
        };
        let calls = |window: &Window| window.fake.calls.lock().unwrap().len();
        window.time += 300.0;
        window.settle(&mut draw);
        assert_eq!(calls(&window), 0);
        let found = json!({"incomplete": true, "more": 4, "ports": [
            {"port": 5432, "process": "postgres", "state": "open", "new": 1},
            {"port": 1055, "process": "tailscaled", "state": "closed", "own": true},
        ]});
        window.fake.answers.lock().unwrap().push(Ok(found));
        window.click("Look", &mut draw);
        for text in ["5432 · postgres", "Open to the tailnet by its rules", "1055 · tailscaled · TailSocks"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        assert!(window.shows("other users") && window.shows("Not shown here: 4"), "{:?}", window.texts());
        window.time += 300.0;
        window.settle(&mut draw);
        assert_eq!(calls(&window), 1);

        // Blocking is known at once. Other settings can close a port.
        window.change(|a| a.prefs = Some(Prefs { shields_up: true, ..Prefs::default() }));
        window.settle(&mut draw);
        assert!(window.shows("Incoming connections are blocked"), "{:?}", window.texts());
        window.change(|a| a.settings = Some(Settings { strict: true, ..Settings::default() }));
        window.settle(&mut draw);
        assert!(!window.shows("5432") && calls(&window) == 1, "{:?}", window.texts());
    }

    #[test]
    fn it_fits_into_every_window() {
        let ports: Vec<_> = (1..40)
            .map(|n| json!({"port": 60000 + n, "process": "a long name ".repeat(9), "state": "open", "own": true}))
            .collect();
        for (at, mut window) in Window::all(&[account(0)]) {
            let answer = json!({"ports": ports, "incomplete": true, "more": 100});
            let basis = basis(&account(0));
            let mut section = Section { basis, ..Section::default() };
            section.answer.value = Some(serde_json::from_value(answer).unwrap());
            let seen = window.walk(&at, &mut |ui, cx| {
                let account = cx.account().unwrap().clone();
                section.ui(ui, cx, &account);
            });
            let text = window.i18n.t("listen-incomplete");
            assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
        }
    }
}
