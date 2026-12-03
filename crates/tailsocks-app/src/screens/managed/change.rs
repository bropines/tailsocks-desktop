//! The change of a device that is not confirmed yet: who made it, what it is,
//! how long it stays, and the user's decision. Only the layer says that it has
//! ended.

use eframe::egui::Ui;
use tailsocks_backend::protocol::ManagedChange;
use tailsocks_backend::{Account, Call};

use super::super::settings::edit::Action;
use super::super::settings::rows::{self, Words};
use super::words;
use crate::design::{Tone, parts};
use crate::ui::Cx;

#[derive(Default)]
pub struct Open {
    pub action: Action,
}

impl Open {
    /// `lost` is what is wrong with the record of a change.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, change: Option<&ManagedChange>, lost: &str) {
        let can = self.action.job.is_none() && rows::offline(cx).is_none();
        let id = account.id.clone();
        let mut call = None;
        if let Some(change) = change {
            let [who, values, next] = words::change(cx.i18n, account, change);
            rows::group(ui, cx, "managed-change", false, |group| {
                group.fact(Words::named(who).state(Tone::Warn, values).row());
                let words = Words::new(cx, "managed-change-open", &["managed-change-hint"]).line(next);
                let buttons = [cx.t("managed-change-undo"), cx.t("managed-change-keep")];
                let change = change.id.clone();
                call = rows::two_buttons(group, cx, words.row(), (&buttons[0], can), (&buttons[1], can))
                    .map(|undo| if undo { Call::ManagedUndo { id, change } } else { Call::ManagedKeep { id, change } });
            });
            if !change.problem.is_empty() {
                let words = Words::new(cx, "managed-change-failed", &["managed-change-failed-hint"]);
                rows::problem(
                    ui,
                    cx,
                    "managed not undone",
                    &words.state(
                        Tone::Bad,
                        crate::screens::managed::words::problem(cx.i18n, &change.problem_code, &change.problem),
                    ),
                );
            }
        } else if !lost.is_empty() {
            rows::group(ui, cx, "managed-change", !can, |group| {
                let words = Words::new(cx, "managed-change-lost", &["managed-change-lost-hint"]);
                let words = words.state(Tone::Bad, lost.to_owned());
                if group.button(words.row(), &cx.t("managed-change-checked")).clicked() {
                    call = Some(Call::ManagedKeep { id, change: String::new() });
                }
            });
        }
        if let Some(call) = call {
            self.action.send(ui, cx, call);
        }
        let running = self.action.job.is_some().then_some("app-working");
        rows::result(ui, cx, "managed change", running, &self.action.error);
        if change.is_some() || !lost.is_empty() || !self.action.error.is_empty() {
            parts::gap(ui);
        }
    }
}
