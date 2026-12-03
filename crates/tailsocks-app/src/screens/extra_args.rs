//! Arguments of "tailscale up", which are used once: a part of the settings.
//! They are never saved, and gone once they were used.

use std::collections::HashMap;

use eframe::egui::{Id, TextEdit, Ui};
use serde::Deserialize;
use tailsocks_backend::protocol::{ExtraArgProblem, ExtraArgs};
use tailsocks_backend::{Account, Call, Process};

use super::settings::edit::Action;
use super::settings::rows::{self, Unsaved, Words};
use crate::design::Tone;
use crate::i18n::I18n;
use crate::ui::Cx;

/// More problems are only counted.
const MOST: usize = 10;

#[derive(Default)]
pub struct Section(HashMap<String, Form>);

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        self.0.entry(account.id.clone()).or_default().ui(ui, cx, account);
    }

    /// Something of it is open for this account: a line, a call, or what
    /// became of it.
    pub fn holds(&self, id: &str) -> bool {
        let holds = |form: &Form| {
            let apply = form.apply.job.is_some() || form.apply.answer.is_some() || !form.apply.error.is_empty();
            apply || !form.line.is_empty() || form.result.is_some()
        };
        self.0.get(id).is_some_and(holds)
    }
}

#[derive(Default)]
struct Form {
    line: String,
    apply: Action,
    /// What became of the last line.
    result: Option<Result<ExtraArgs, String>>,
}

/// The name of an argument, or its number.
fn name(i18n: &I18n, problem: &ExtraArgProblem) -> String {
    match (problem.arg.as_str(), problem.code.as_str()) {
        ("", "not_flag") => i18n.tf("extra-number", &[("number", problem.detail.as_str().into())]),
        ("", _) => i18n.t("extra-line"),
        (arg, _) => arg.to_owned(),
    }
}

fn reason(i18n: &I18n, problem: &ExtraArgProblem) -> String {
    let detail = problem.detail.as_str();
    match problem.code.as_str() {
        "secret" => i18n.t("extra-secret"),
        "unknown" => i18n.t("extra-unknown"),
        "not_flag" => i18n.t("extra-not-flag"),
        "needs_value" => i18n.t("extra-needs-value"),
        "elsewhere" => match detail {
            "offers" => i18n.t("extra-place-offers"),
            "protection" => i18n.t("extra-place-protection"),
            "account" => i18n.t("extra-place-account"),
            "add" => i18n.t("extra-place-add"),
            "exit_node" => i18n.t("extra-place-exit"),
            _ => i18n.t("extra-place-other"),
        },
        code if detail.is_empty() => code.to_owned(),
        _ => detail.to_owned(),
    }
}

impl Form {
    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let busy = self.apply.busy();
        if let Some(answer) = self.apply.answer.take() {
            let result = ExtraArgs::deserialize(&answer).map_err(|_| cx.t("extra-unclear"));
            self.result = Some(result);
            self.line.clear(); // also a key that should not have been there
        }
        let why =
            rows::offline(cx).or_else(|| (account.process != Process::Running).then(|| cx.t("settings-not-running")));
        let mut clicked = None;
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "extra-title", &["extra-hint", "extra-list-hint", "extra-once-hint"]);
            group.custom(words.row(), rows::FIELD, |ui| {
                let edit = TextEdit::singleline(&mut self.line).id(line_field(account));
                rows::field(ui, cx, "extra-title", edit.hint_text("--shields-up"));
            });
            if self.line.trim().is_empty() {
                return;
            }
            let line = why.as_deref().unwrap_or_default();
            let tone = if line.is_empty() { Tone::Plain } else { Tone::Info };
            let row = Unsaved { title: "extra-title", save: "extra-apply", tone, line, can: line.is_empty() };
            clicked = row.show(group, cx);
        });
        match clicked {
            Some(true) => {
                self.result = None;
                self.apply.send(ui, cx, Call::ExtraArgs { id: account.id.clone(), args: self.line.clone() });
            }
            Some(false) => {
                self.line.clear();
                self.apply.error.clear();
            }
            None => {}
        }
        rows::result(ui, cx, "extra", busy.then_some("settings-saving"), &self.apply.error);
        match &self.result {
            Some(Ok(result)) => show(ui, cx, result),
            Some(Err(why)) => {
                let words = Words::new(cx, "settings-failed", &[]).state(Tone::Bad, why.clone());
                rows::problem(ui, cx, "extra-unclear", &words);
            }
            None => {}
        }
    }
}

fn show(ui: &mut Ui, cx: &Cx, result: &ExtraArgs) {
    ui.add_space(4.0);
    rows::group(ui, cx, "extra-result", false, |group| {
        let applied = match result.applied.is_empty() {
            true => Words::new(cx, "extra-applied-none", &[]),
            false => Words::new(cx, "extra-applied", &[]).state(Tone::Good, result.applied.join(", ")),
        };
        group.fact(applied.row());
        for (n, problem) in result.problems.iter().take(MOST).enumerate() {
            // The same one may be there twice, but its title must be another.
            let title = format!("{}. {}", n + 1, name(cx.i18n, problem));
            group.fact(Words::named(title).state(Tone::Warn, reason(cx.i18n, problem)).row());
        }
        let more = result.problems.len().saturating_sub(MOST) as i64;
        if more > 0 {
            group.fact(Words::named(cx.i18n.tf("extra-more", &[("count", more.into())])).row());
        }
    });
}

fn line_field(account: &Account) -> Id {
    Id::unique(("extra arguments", &account.id))
}

#[cfg(test)]
mod tests {
    use eframe::egui::Event;
    use serde_json::{json, to_value};
    use tailsocks_backend::Error;

    use super::super::nodes::testing::{Draw, Window, account};
    use super::*;

    fn paste(window: &mut Window, text: &str, draw: Draw) {
        window.frame(vec![], &mut |ui, cx| {
            ui.memory_mut(|m| m.request_focus(line_field(cx.account().unwrap())));
            draw(ui, cx);
        });
        window.frame(vec![Event::Paste(text.into())], draw);
        window.settle(draw);
    }

    #[test]
    fn every_problem_has_its_words() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let problem = |code: &str, detail: &str| {
                let (arg, code, detail) = (String::new(), code.to_owned(), detail.to_owned());
                reason(&i18n, &ExtraArgProblem { arg, code, detail })
            };
            for code in ["secret", "unknown", "not_flag", "needs_value"] {
                assert!(problem(code, "").chars().count() > 10, "{language}: {code}");
            }
            for place in ["offers", "protection", "account", "add", "exit_node", "a new place"] {
                assert!(problem("elsewhere", place).chars().count() > 10, "{language}: {place}");
            }
            assert_eq!(problem("bad_value", "the reason"), "the reason");
            assert_eq!(problem("a new code", ""), "a new code");
        }
    }

    #[test]
    fn a_line_is_used_once_and_says_what_became_of_it() {
        let (mut window, mut section) = (Window::new(vec![account(0)]), Section::default());
        window.size.y = 900.0;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            section.ui(ui, cx, &account);
        };
        paste(&mut window, "--shields-up --ssh", &mut draw);
        assert!(window.fake.calls.lock().unwrap().is_empty(), "nothing is sent while typing");

        // After an error the line is still there.
        let refused = Error { reason_code: String::new(), code: "failed".into(), message: "the reason".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        window.click("Apply", &mut draw);
        assert!(window.shows("the reason") && window.shows("--shields-up --ssh"), "{:?}", window.texts());

        let ssh = json!({"arg": "--ssh", "code": "elsewhere", "detail": "offers"});
        let answer = json!({"applied": ["--shields-up"], "problems": [ssh.clone(), ssh]});
        window.fake.answers.lock().unwrap().push(Ok(answer));
        window.click("Apply", &mut draw);
        let sent: Vec<_> = window.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect();
        let call = json!({"method": "account.extra_args", "params": {"id": "a1", "args": "--shields-up --ssh"}});
        assert_eq!(sent, [call.clone(), call]);
        assert!(window.shows("1. --ssh") && window.shows("2. --ssh") && !window.shows("the reason"));
        let place = window.i18n.t("extra-place-offers");
        assert!(window.shows(&place) && !window.shows("Apply"), "{:?}", window.texts());
        assert!(!window.shows("--shields-up --ssh"));

        // A stopped account takes none.
        window.change(|a| a.process = Process::Stopped);
        paste(&mut window, "--shields-up", &mut draw);
        window.click("Apply", &mut draw);
        assert_eq!(window.fake.calls.lock().unwrap().len(), 2);
        assert!(window.shows("Start the account first"));
    }
}
