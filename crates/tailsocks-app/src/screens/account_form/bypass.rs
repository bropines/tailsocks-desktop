//! ByeDPI for a new account, as Android's step BYPASS (ui/FirstStartActivity.kt
//! at a9dae8cc). It is an experimental feature, but where the control server is
//! blocked a new account needs it at once. So while it is hidden, one row says
//! that it exists, and only a click on its button shows it. Another click
//! chooses it: nothing here does that by itself.

use eframe::egui::Ui;
use tailsocks_backend::protocol::ByeDpiAvailable;
use tailsocks_backend::{Call, Link};

use super::super::diagnostics::Answer;
use crate::design::{Tokens, Tone, parts};
use crate::experimental::{self, Feature};
use crate::ui::Cx;

#[derive(Default)]
pub struct Bypass {
    pub chosen: bool,
    /// Whether the package has the program. The layer checks it again.
    available: Answer<ByeDpiAvailable>,
}

impl Bypass {
    fn bundled(&self) -> bool {
        self.available.value.as_ref().is_some_and(|answer| answer.bundled)
    }

    /// Nothing may be sent otherwise: the account would not be what the user
    /// wants.
    pub fn complete(&self) -> bool {
        !self.chosen || self.bundled()
    }

    /// Why it cannot be used, if that is so or not known yet.
    fn reason(&self, cx: &Cx) -> Option<(Tone, String)> {
        match &self.available.value {
            _ if !self.chosen => None,
            Some(answer) if answer.bundled => None,
            Some(_) => Some((Tone::Warn, cx.t("fbye-missing"))),
            None => match self.available.line(cx) {
                // It does not know the question.
                Some((Tone::Bad, _, more)) if !more.is_empty() => Some((Tone::Bad, cx.t("byedpi-old-layer"))),
                Some((tone, line, _)) => Some((tone, line)),
                None => Some((Tone::Busy, cx.t("fbye-checking"))),
            },
        }
    }

    /// Says whether it was chosen now.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) -> bool {
        self.available.poll();
        if !experimental::shown(ui, cx, Feature::ByeDpi, self.chosen) {
            ui.horizontal(|ui| {
                let (title, show) = (cx.t("fbye-title"), cx.t("fbye-show"));
                if ui.add(parts::button(t, &show, false)).clicked() {
                    experimental::turn_on(ui.ctx(), Feature::ByeDpi);
                    ui.ctx().request_repaint();
                }
                parts::info(ui, t, cx.i18n, &title, &cx.t("fbye-show-info"));
                parts::hint(ui, t, &title);
            });
            return false;
        }
        let before = self.chosen;
        ui.horizontal(|ui| {
            let text = cx.t("fbye-use");
            ui.add(parts::checkbox(t, &mut self.chosen, &text));
            let about = ["fbye-use-info", "byedpi-hint", "byedpi-local-hint"].map(|id| cx.t(id)).join("\n");
            parts::info(ui, t, cx.i18n, &text, &about);
        });
        let now = self.chosen && !before;
        if now || cx.view.link != Link::Connected {
            self.available = Answer::default(); // it may be another layer or package
        }
        if self.chosen && cx.view.link == Link::Connected && !self.available.asked() {
            self.available.ask(ui, cx, Call::ByeDpiAvailable {});
            self.available.poll(); // a backend in a test answers at once
        }
        if let Some((tone, text)) = self.reason(cx) {
            parts::status(ui, t, tone, &text);
        }
        now
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use serde_json::{Value, json, to_value};
    use tailsocks_backend::{Account, Error};

    use super::super::super::nodes::testing::Window;
    use super::super::{Form, Server};
    use super::*;
    use crate::experimental::Switches;

    fn sent(window: &Window) -> Vec<Value> {
        window.fake.calls.lock().unwrap().iter().map(|call| to_value(call).unwrap()).collect()
    }

    /// The first start, where the package has ByeDPI or not.
    fn first(answer: Result<Value, Error>) -> (Form, Window) {
        let mut window = Window::new(vec![]);
        window.size.y = 900.0;
        let new = Account { id: "a1".into(), name: "Home".into(), ..Account::default() };
        let new = to_value(new).unwrap();
        let reply = move |call: &Call| match call {
            Call::ByeDpiAvailable {} => Some(answer.clone()),
            Call::Add { .. } => Some(Ok(new.clone())),
            _ => None,
        };
        Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(reply));
        (Form { server: Some(Server::Tailscale), ..Form::named("Home".into()) }, window)
    }

    fn asked() -> Value {
        json!({"method": "byedpi.available", "params": {}})
    }

    fn added(way: Option<Value>) -> Vec<Value> {
        let mut params = json!({"name": "Home"});
        if let Some(way) = way {
            params["way"] = way;
        }
        let start = json!({"method": "account.start", "params": {"id": "a1"}});
        vec![json!({"method": "account.add", "params": params}), start]
    }

    /// Only a click shows it, and only another click chooses it.
    #[test]
    fn one_row_leads_to_it_and_chooses_nothing() {
        let (mut form, mut window) = first(Ok(json!({"bundled": true})));
        let mut switches = Switches::default();
        let mut wanted = Vec::new();
        {
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                experimental::publish(ui.ctx(), switches, false);
                form.ui(ui, cx, "onboarding-later");
                wanted.extend(experimental::take_wanted(ui.ctx()));
            };
            window.settle(&mut draw);
            assert!(window.shows("blocked") && !window.shows("Connect through ByeDPI"), "{:?}", window.texts());
            window.click("Show ByeDPI", &mut draw);
        }
        assert_eq!(wanted, [Feature::ByeDpi], "this one, and only after the click");
        assert!(sent(&window).is_empty() && !form.bypass.chosen);
        switches.set(Feature::ByeDpi, true);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            experimental::publish(ui.ctx(), switches, false);
            form.ui(ui, cx, "onboarding-later");
            assert_eq!(experimental::take_wanted(ui.ctx()), None);
        };
        window.click("Add and start", &mut draw);
        assert_eq!(sent(&window), added(None), "it was not chosen, so nothing asks about it");
    }

    /// There is no call between the one that adds it and its start, and so no
    /// account without ByeDPI at any time.
    #[test]
    fn it_is_recorded_together_with_the_account() {
        let (mut form, mut window) = first(Ok(json!({"bundled": true})));
        form.choose_proxy = true;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(!form.ui(ui, cx, "onboarding-later"));
        window.click("Connect through ByeDPI", &mut draw);
        window.click("Add and start", &mut draw);
        let mut want = vec![asked()];
        want.extend(added(Some(json!({"byedpi": true}))));
        assert_eq!(sent(&window), want);
        assert!(!form.choose_proxy, "only one of them is used");
    }

    /// Without it nothing goes on in another way.
    #[test]
    fn without_the_program_it_says_why_and_sends_nothing() {
        let old = Error { reason_code: String::new(), code: "bad_request".into(), message: "unknown method".into() };
        for (answer, text) in [(Ok(json!({"bundled": false})), "This package has no ByeDPI"), (Err(old), "older")] {
            let (mut form, mut window) = first(answer);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(!form.ui(ui, cx, "onboarding-later"));
            window.click("Connect through ByeDPI", &mut draw);
            assert!(window.shows(text), "{:?}", window.texts());
            window.click("Add and start", &mut draw);
            assert_eq!(sent(&window), [asked()], "there is no account");
            // Only the user takes it back, and then the account has none.
            window.click("Connect through ByeDPI", &mut draw);
            assert!(!window.shows(text), "{:?}", window.texts());
            window.click("Add and start", &mut draw);
            assert_eq!(sent(&window)[1..], added(None));
        }
    }

    #[test]
    fn it_fits_in_every_window() {
        for (bundled, all, text) in
            [(true, false, "fbye-show"), (true, true, "fbye-use"), (false, true, "fbye-missing")]
        {
            for (at, mut window) in Window::all(&[]) {
                let answer = json!({"bundled": bundled});
                let reply = move |call: &Call| matches!(call, Call::ByeDpiAvailable {}).then(|| Ok(answer.clone()));
                Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(reply));
                let mut form = Form::named("Home".into());
                form.bypass.chosen = !bundled;
                let seen = window.walk(&at, &mut |ui, cx| {
                    experimental::publish(ui.ctx(), Switches::default(), all);
                    form.ui(ui, cx, "onboarding-later");
                });
                assert!(seen.contains(&window.i18n.t(text)), "{at}: no {text} in {seen:?}");
            }
        }
    }
}
