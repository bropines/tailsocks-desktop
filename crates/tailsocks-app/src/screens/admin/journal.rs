//! The changes that this computer has tried. It asks no server.

use eframe::egui::{Label, RichText, Ui};
use tailsocks_backend::protocol::admin::{Entry, Journal};
use tailsocks_backend::{Call, Error};

use super::super::device::now;
use super::loaded::parse;
use super::text;
use crate::design::{Icon, Tokens, Tone, parts};
use crate::ui::{Cx, Job};

#[derive(Default)]
pub struct Screen {
    job: Option<Job>,
    journal: Option<Result<Journal, Error>>,
}

impl Screen {
    /// For a new look at it.
    pub fn forget(&mut self) {
        *self = Screen::default();
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        if let Some(answer) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            self.journal = Some(answer.and_then(parse));
        }
        if self.journal.is_none() && self.job.is_none() && !text::offline(cx) {
            self.job = Some(cx.call(ui, Call::AdminJournal {}));
        }
        let (t, now) = (Tokens::new(cx.theme), now());
        match &self.journal {
            None if text::offline(cx) => parts::hint(ui, &t, &cx.t("settings-offline")),
            None => parts::waiting(ui, &cx.t("admin-loading")),
            Some(Err(e)) => text::error(ui, &t, cx, e),
            Some(Ok(journal)) => {
                parts::hint(ui, &t, &cx.t("admin-journal-info"));
                if !journal.problem.is_empty() {
                    let words = cx.i18n.tf("admin-journal-problem", &[("reason", journal.problem.as_str().into())]);
                    parts::status(ui, &t, Tone::Warn, &words);
                }
                if journal.entries.is_empty() {
                    parts::empty_state(ui, &t, Icon::File, &cx.t("admin-journal-empty"), "", None);
                }
                for entry in &journal.entries {
                    parts::card(ui, &t, |ui| draw(ui, &t, cx, entry, now));
                }
            }
        }
    }
}

fn draw(ui: &mut Ui, t: &Tokens, cx: &Cx, entry: &Entry, now: i64) {
    let action = text::known(cx.i18n, "do", &entry.action);
    let title = if entry.target.is_empty() { action } else { format!("{action}: {}", entry.target) };
    let (tone, result) = match entry.result.as_str() {
        "done" => (Tone::Good, "done"),
        "failed" => (Tone::Bad, "failed"),
        _ => (Tone::Unknown, "unknown"),
    };
    parts::title(ui, t, &title);
    parts::status(ui, t, tone, &cx.t(&text::id("result", result)));
    let change = match (entry.before.as_str(), entry.after.as_str()) {
        ("", "") => String::new(),
        (before, after) => format!("{before} → {after}"),
    };
    let request = match entry.request.as_str() {
        "" => String::new(),
        id => cx.i18n.tf("admin-request", &[("id", id.into())]),
    };
    let place = format!("{} · {}", entry.profile, text::ago(cx.i18n, entry.at, now));
    for line in [change, entry.error.clone(), request, place] {
        if !line.is_empty() {
            ui.add(Label::new(RichText::new(line).small().color(t.weak)).wrap());
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    #[test]
    fn every_entry_says_what_became_of_it() {
        let entry = |target: &str, result: &str| {
            json!({"at": now() - 120, "profile": "Work", "action": "device.rename", "target": target,
                "before": "a", "after": "b", "result": result, "error": "the reason", "request": "req-1"})
        };
        let entries = [entry("one", "done"), entry("two", "failed"), entry("three", "a_new_one")];
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(536.0, 900.0);
        let journal = json!({"entries": entries, "problem": "1 damaged line"});
        window.fake.answers.lock().unwrap().push(Ok(journal));
        let mut screen = Screen::default();
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        for text in [": one", "a → b", "the reason", "req-1", "Work · 2 min ago", "not known", "1 damaged line"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        assert_eq!(window.fake.calls.lock().unwrap().len(), 1);
        screen.forget();
        window.fake.answers.lock().unwrap().push(Ok(json!({"entries": []})));
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("No changes yet"));
    }
}
