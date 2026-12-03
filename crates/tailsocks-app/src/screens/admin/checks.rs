//! The checks of a profile in the background. They are off until somebody
//! turns them on and answers the question. If they have stopped, it says why.

use eframe::egui::{Label, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::{Profile, VIA_SOCKS};
use tailsocks_backend::protocol::admin_checks::Checks;

use super::super::device::now;
use super::super::page::Question;
use super::super::settings::rows::{self, Words};
use super::text;
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

#[derive(Default)]
pub struct Section {
    /// Whether the question is open.
    asking: bool,
}

/// What the checks do now, and more about it.
fn state(i18n: &I18n, checks: &Checks, now: i64) -> (Tone, String, Vec<String>) {
    let mut more = Vec::new();
    if checks.at != 0 {
        let args = [("ago", text::ago(i18n, checks.at, now).into()), ("count", checks.waiting.into())];
        more.push(i18n.tf("checks-last", &args));
    }
    if !checks.unknown.is_empty() {
        let parts: Vec<_> = checks.unknown.iter().map(|part| text::known(i18n, "part", part)).collect();
        more.push(i18n.tf("checks-unknown", &[("parts", parts.join(", ").into())]));
    }
    if !checks.error.is_empty() {
        more.push(i18n.tf("checks-error", &[("reason", checks.error.as_str().into())]));
    }
    match checks.stopped.as_str() {
        "" if checks.next == 0 => (Tone::Busy, i18n.t("checks-running"), more),
        "" => {
            let span = text::span_text(i18n, (checks.next - now).max(0));
            let tone = if checks.error.is_empty() { Tone::Good } else { Tone::Warn };
            (tone, i18n.tf("checks-next", &[("span", span.into())]), more)
        }
        why => (Tone::Warn, text::known(i18n, "stop", why), more),
    }
}

impl Section {
    /// Returns a call that answers with all profiles. `busy` is while one runs.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, busy: bool) -> Option<Call> {
        let call = |on| Call::AdminChecks { profile: profile.id.clone(), on };
        let mut off = false;
        rows::group(ui, cx, "checks-title", busy, |group| {
            let mut on = profile.checks.is_some();
            let words = Words::new(cx, "checks-switch", &["checks-info"]).blocked(rows::offline(cx));
            if group.switch(words.row(), &mut on).clicked() {
                (self.asking, off) = (on, !on);
            }
            let Some(checks) = &profile.checks else { return };
            let (tone, line, more) = state(cx.i18n, checks, now());
            let words = Words::new(cx, "admin-state", &[]).state(tone, line);
            let words = more.iter().fold(words, |words, line| words.more(line));
            if checks.stopped.is_empty() {
                group.fact(words.row());
            } else if group.button_if(!text::offline(cx), words.row(), &cx.t("checks-again")).clicked() {
                self.asking = true;
            }
        });
        if off {
            return Some(call(false));
        }
        if !self.asking {
            return None;
        }
        let title = cx.i18n.tf("checks-ask", &[("name", profile.name.as_str().into())]);
        let (yes, cancel) = (cx.t("checks-yes"), cx.t("app-cancel"));
        let question = Question {
            id: &format!("admin checks {}", profile.id),
            title: &title,
            yes: &yes,
            cancel: &cancel,
            can: !busy && !text::offline(cx),
        };
        let answer = question.ask(ui.ctx(), &Tokens::new(cx.theme), |ui| {
            ui.add(Label::new(cx.t("checks-ask-what")).wrap());
            ui.add(Label::new(way(cx, profile)).wrap());
            ui.add(Label::new(cx.t("checks-ask-stops")).wrap());
        })?;
        self.asking = false;
        answer.then(|| call(true))
    }
}

/// The only way that the checks may take.
fn way(cx: &Cx, profile: &Profile) -> String {
    let account = cx.view.snapshot.accounts.iter().find(|a| a.id == profile.via);
    match account {
        _ if !profile.proxy.is_empty() => cx.i18n.tf("checks-way-proxy", &[("proxy", profile.proxy.as_str().into())]),
        _ if profile.via == VIA_SOCKS => cx.t("asocks-checks"),
        _ if profile.via.is_empty() => cx.t("checks-way-direct"),
        Some(account) => cx.i18n.tf("checks-way-account", &[("name", account.name.as_str().into())]),
        None => cx.i18n.tf("checks-way-account", &[("name", profile.via.as_str().into())]),
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    const SWITCH: &str = "Check in the background";

    fn profile(checks: Value) -> Profile {
        let profile = json!({"id": "p1", "name": "Work", "kind": "headscale", "secret": true, "checks": checks});
        serde_json::from_value(profile).unwrap()
    }

    fn run(profile: &Profile, clicks: &[&str]) -> (Vec<Value>, Window) {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(700.0, 700.0);
        let (mut section, mut calls) = (Section::default(), Vec::new());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            calls.extend(section.ui(ui, cx, profile, false).map(|call| to_value(call).unwrap()["params"].clone()));
        };
        window.settle(&mut draw);
        for click in clicks {
            window.click_named(click, &mut draw);
        }
        (calls, window)
    }

    #[test]
    fn they_are_only_turned_on_after_a_question_about_the_way() {
        let off = profile(Value::Null);
        let (calls, window) = run(&off, &[SWITCH]);
        assert!(calls.is_empty() && window.shows("about every six hours"), "{:?}", window.texts());
        assert!(run(&off, &[SWITCH, "Cancel"]).0.is_empty());
        assert_eq!(run(&off, &[SWITCH, "Turn on"]).0, [json!({"profile": "p1", "on": true})]);

        for (change, text) in [
            (json!({}), "a direct connection"),
            (json!({"proxy": "http://proxy.lan:3128"}), "proxy.lan:3128"),
            (json!({"via": account(0).id}), account(0).name.as_str()),
            (json!({"via": "gone"}), "gone"),
        ] {
            let mut all = to_value(&off).unwrap();
            all.as_object_mut().unwrap().extend(change.as_object().unwrap().clone());
            let (_, window) = run(&serde_json::from_value(all).unwrap(), &[SWITCH]);
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
    }

    #[test]
    fn they_are_turned_off_at_once() {
        let on = profile(json!({"next": now() + 7200 + 60}));
        let (calls, window) = run(&on, &[]);
        assert!(calls.is_empty() && window.shows("2 h") && !window.shows("Turn on again"));
        assert_eq!(run(&on, &[SWITCH]).0, [json!({"profile": "p1", "on": false})]);
    }

    #[test]
    fn if_they_have_stopped_it_says_why_and_asks_again() {
        for (why, text) in [
            ("start", "Stopped"),
            ("way", "Stopped"),
            ("refused", "Stopped"),
            ("errors", "Stopped"),
            ("a_new_one", "a_new_one"),
        ] {
            let stopped = profile(json!({"stopped": why, "error": "the reason"}));
            let (calls, window) = run(&stopped, &["Turn on again: State"]);
            assert!(calls.is_empty() && window.shows(text), "{why}: {:?}", window.texts());
            let (calls, _) = run(&stopped, &["Turn on again: State", "Turn on"]);
            assert_eq!(calls, [json!({"profile": "p1", "on": true})]);
        }
    }

    #[test]
    fn it_says_what_it_does_not_know() {
        let i18n = I18n::new(Some("en"));
        let all = |checks: Value| {
            let (tone, line, more) = state(&i18n, &serde_json::from_value(checks).unwrap(), 1000);
            (tone, format!("{line}\n{}", more.join("\n")))
        };
        let (tone, text) = all(json!({"next": 8200, "at": 880, "waiting": 3, "unknown": ["keys"]}));
        assert!(
            tone == Tone::Good && text.contains("2 min ago") && text.contains("3") && text.contains("Keys"),
            "{text}"
        );
        let (tone, text) = all(json!({"next": 8200, "error": "the reason"}));
        assert!(tone == Tone::Warn && text.contains("the reason"), "{text}");
        assert_eq!(all(json!({})).0, Tone::Busy);
    }

    #[test]
    fn it_fits() {
        let mut long = profile(json!({"stopped": "errors", "error": "a long reason ".repeat(20)}));
        long.name = "a long name ".repeat(8);
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut section = Section { asking: true };
            window.settle(&mut |ui, cx| _ = section.ui(ui, cx, &long, false));
            for text in ["checks-yes", "app-cancel"].map(|id| window.i18n.t(id)) {
                let place = window.place(&text);
                assert!(place.y < window.size.y && place.x < window.size.x, "{at}: {text} at {place:?}");
            }
            section.asking = false;
            window.settle(&mut |ui, cx| _ = section.ui(ui, cx, &long, false));
            window.assert_readable(&at);
        }
    }
}
