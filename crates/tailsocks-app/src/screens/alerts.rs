//! The warnings of an account in one line, with their details below after a
//! click. The home page and the page of the accounts draw them like this.

use eframe::egui::{Id, Label, Ui};

use crate::design::{Tokens, Tone, parts};
use crate::home::tiles::{self, Alert, Command, Warning};
use crate::i18n::I18n;

/// Those that are not empty, as one sentence.
pub fn joined(parts: &[&str]) -> String {
    let parts = parts.iter().filter(|part| !part.is_empty()).map(|part| tiles::without_stop(part));
    parts.collect::<Vec<_>>().join(", ")
}

/// How many other warnings the line stands for, or nothing.
pub fn more(i18n: &I18n, alert: &Alert) -> String {
    match alert.more() {
        0 => String::new(),
        count => i18n.tf("home-alert-more", &[("count", count.into())]),
    }
}

/// One line. `open` is whether `details` are below it. Says whether it was
/// clicked, so that the caller changes that.
pub fn line(
    ui: &mut Ui,
    t: &Tokens,
    i18n: &I18n,
    (id, tone, open): (Id, Tone, bool),
    [owner, title, more]: [&str; 3],
    details: impl FnOnce(&mut Ui),
) -> bool {
    let what = joined(&[owner, title, more]);
    let action = if open { "home-alert-hide" } else { "home-alert-show" };
    let name = i18n.tf(action, &[("what", what.into())]);
    parts::alert(ui, t, id, &parts::Alert { tone, owner, title, more, name: &name, open }, details).clicked()
}

/// One warning of the details. The line has no room for a long title, so it is
/// here too. Returns what its button does if it was clicked.
pub fn warning(ui: &mut Ui, t: &Tokens, warning: &Warning) -> Option<Command> {
    parts::status(ui, t, warning.tone, &warning.title);
    if !warning.text.is_empty() {
        ui.add(Label::new(&warning.text).wrap());
    }
    if !warning.reason.is_empty() {
        parts::hint(ui, t, &warning.reason);
    }
    let (text, command) = warning.button.as_ref()?;
    ui.add(parts::button(t, text, false)).clicked().then(|| command.clone())
}

/// All warnings of the details. Returns what the last clicked button does.
pub fn warnings(ui: &mut Ui, t: &Tokens, all: &[Warning]) -> Option<Command> {
    let mut clicked = None;
    for (n, one) in all.iter().enumerate() {
        if n > 0 {
            ui.add_space(6.0);
        }
        clicked = ui.push_id(n, |ui| warning(ui, t, one)).inner.or(clicked);
    }
    clicked
}
