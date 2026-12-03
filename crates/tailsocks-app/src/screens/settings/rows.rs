//! What the rows of all settings have in common: their words, switches for
//! values that may be unknown, fields with a draft, and what became of a call.

use eframe::egui::{Align, Id, Key, Layout, Response, TextEdit, Ui};
use tailsocks_backend::Link;

use super::super::page;
use super::edit::Field;
use crate::design::Tone;
use crate::design::parts::{self, Group, Row};
use crate::errors::Failure;
use crate::ui::Cx;

/// How wide a field is.
pub const FIELD: f32 = 200.0;
/// How wide two buttons are.
pub const BUTTONS: f32 = 230.0;

/// What a row says. A [`Row`] only borrows its texts.
#[derive(Default)]
pub struct Words {
    title: String,
    tone: Tone,
    line: String,
    info: String,
    blocked: Option<String>,
}

impl Words {
    /// Of a setting. All are messages, and each of `info` is a paragraph.
    pub fn new(cx: &Cx, title: &str, info: &[&str]) -> Words {
        info.iter().fold(Words::named(cx.t(title)), |words, text| words.more(&cx.t(text)))
    }

    /// With a name, for example of a network.
    pub fn named(title: String) -> Words {
        Words { title, ..Words::default() }
    }

    pub fn line(self, line: String) -> Words {
        Words { line, ..self }
    }

    pub fn state(self, tone: Tone, line: String) -> Words {
        Words { tone, line, ..self }
    }

    /// One more paragraph of the description, if it is not empty.
    pub fn more(mut self, text: &str) -> Words {
        if !text.is_empty() {
            let between = if self.info.is_empty() { "" } else { "\n" };
            self.info.extend([between, text]);
        }
        self
    }

    /// Why it cannot be changed now. Call it last: a warning that the line
    /// already has stays before the reason.
    pub fn blocked(mut self, why: Option<String>) -> Words {
        let warns = matches!(self.tone, Tone::Warn | Tone::Bad | Tone::Unknown) && !self.line.is_empty();
        self.blocked = why.map(|why| if warns { format!("{}. {why}", self.line) } else { why });
        self
    }

    pub fn row(&self) -> Row<'_> {
        Row::new(&self.title).state(self.tone, &self.line).info(&self.info).blocked(self.blocked.as_deref())
    }

    /// The line and what is behind the "i".
    #[cfg(test)]
    pub fn texts(&self) -> (&str, &str) {
        (&self.line, &self.info)
    }
}

/// Without the layer, what is shown is only what was last known.
pub fn offline(cx: &Cx) -> Option<String> {
    (cx.view.link != Link::Connected).then(|| cx.t("settings-offline"))
}

/// A group of rows. `heading` is a message or empty. While `waits`, nothing in
/// the group can be clicked, but nothing moves either.
pub fn group<R>(ui: &mut Ui, cx: &Cx, heading: &str, waits: bool, rows: impl FnOnce(&mut Group) -> R) -> R {
    let t = page::tokens(ui.ctx(), cx);
    let heading = if heading.is_empty() { String::new() } else { cx.t(heading) };
    ui.add_enabled_ui(!waits, |ui| parts::setting_group(ui, &t, cx.i18n, &heading, rows)).inner
}

/// A switch, which shows `value` and not what was clicked. Returns what it is
/// turned to. An unknown value is neither on nor off, so there is no switch,
/// and the line has to say that it is unknown, or why.
pub fn switch(group: &mut Group, words: &Words, value: Option<bool>) -> Option<bool> {
    let Some(old) = value else {
        let why = words.blocked.as_deref().unwrap_or(&words.line);
        group.fact(words.row().blocked(None).state(Tone::Unknown, why));
        return None;
    };
    let mut new = old;
    group.switch(words.row(), &mut new);
    (new != old).then_some(new)
}

/// The row under fields that have a draft.
pub struct Unsaved<'a> {
    /// The message of what is not saved.
    pub title: &'a str,
    /// The message of the button.
    pub save: &'a str,
    pub tone: Tone,
    /// What saving does besides, or why it is not possible.
    pub line: &'a str,
    pub can: bool,
}

impl Unsaved<'_> {
    /// Returns whether to save or to drop the draft, after a click.
    pub fn show(&self, group: &mut Group, cx: &Cx) -> Option<bool> {
        let title = cx.i18n.tf("settings-unsaved", &[("name", cx.t(self.title).into())]);
        let row = Row::new(&title).state(self.tone, self.line);
        two_buttons(group, cx, row, (&cx.t(self.save), self.can), (&cx.t("settings-cancel"), true))
    }
}

/// Two buttons in the order of the system, each with its text and whether it
/// can be clicked. Returns whether the first one, which has the accent, or the
/// other one was clicked.
pub fn two_buttons(group: &mut Group, cx: &Cx, row: Row, first: (&str, bool), second: (&str, bool)) -> Option<bool> {
    group.custom(row, BUTTONS, |ui| {
        let t = page::tokens(ui.ctx(), cx);
        let draw = |ui: &mut Ui| {
            let mut clicked = None;
            // From the right, so the one at the end comes first.
            for is_first in [!t.action_first(), t.action_first()] {
                let (text, can) = if is_first { first } else { second };
                if ui.add_enabled(can, parts::button(&t, text, is_first)).clicked() {
                    clicked = Some(is_first);
                }
            }
            clicked
        };
        ui.with_layout(Layout::right_to_left(Align::Center), draw).inner
    })
}

/// A field in the place of a row's control. `title` is the row's message.
pub fn field(ui: &mut Ui, cx: &Cx, title: &str, edit: TextEdit) -> Response {
    let width = ui.available_width();
    ui.add(edit.desired_width(width)).accessible_name(cx.t(title))
}

/// A field for a text that the snapshot has.
pub struct TextRow<'a> {
    pub id: Id,
    /// The message of its title.
    pub title: &'a str,
    pub current: &'a str,
    pub placeholder: &'a str,
    /// Why nothing can be saved now.
    pub blocked: Option<String>,
    pub may_be_empty: bool,
}

impl TextRow<'_> {
    /// Returns what the person wants to save.
    pub fn show(&self, group: &mut Group, cx: &Cx, words: &Words, draft: &mut Field) -> Option<String> {
        let enter = group.custom(words.row(), FIELD, |ui| {
            let mut text = draft.text(self.current).to_owned();
            let edit = TextEdit::singleline(&mut text).id(self.id).hint_text(self.placeholder);
            let response = field(ui, cx, self.title, edit);
            if response.changed() {
                draft.typed(self.current, text);
            }
            draft.update(self.current, response.has_focus());
            response.lost_focus() && ui.input(|i| i.key_pressed(Key::Enter))
        });
        let change = draft.change(self.current)?;
        let can = self.blocked.is_none() && (self.may_be_empty || !change.is_empty());
        let line = self.blocked.as_deref().unwrap_or_default();
        let tone = if line.is_empty() { Tone::Plain } else { Tone::Info };
        let clicked = Unsaved { title: self.title, save: "settings-save", tone, line, can }.show(group, cx);
        if clicked == Some(false) {
            *draft = Field::default();
            return None;
        }
        (clicked == Some(true) || (enter && can)).then_some(change)
    }
}

/// A field whose draft is only a text. Returns what the person wants to save.
pub fn draft_row(
    group: &mut Group,
    cx: &Cx,
    (title, words): (&str, &Words),
    (draft, current): (&mut Option<String>, &str),
) -> Option<String> {
    group.custom(words.row(), FIELD, |ui| {
        let mut text = draft.clone().unwrap_or_else(|| current.to_owned());
        if field(ui, cx, title, TextEdit::singleline(&mut text)).changed() {
            *draft = (text != current).then_some(text);
        }
    });
    let text = draft.clone()?;
    let line = offline(cx).unwrap_or_default();
    let tone = if line.is_empty() { Tone::Plain } else { Tone::Info };
    let row = Unsaved { title, save: "settings-save", tone, line: &line, can: line.is_empty() };
    let clicked = row.show(group, cx);
    if clicked == Some(false) {
        *draft = None;
    }
    clicked.filter(|save| *save).map(|_| text)
}

/// A problem that stays visible: its reason in one line, and all of it behind
/// the "i". `id` is another one for each place on a page.
pub fn problem(ui: &mut Ui, cx: &Cx, id: &str, words: &Words) {
    ui.add_space(4.0);
    ui.push_id(("problem", id), |ui| group(ui, cx, "", false, |group| group.fact(words.row())));
}

/// Below a group: the message of what goes on, and why the last change failed.
pub fn result(ui: &mut Ui, cx: &Cx, id: &str, running: Option<&str>, error: &Failure) {
    if let Some(text) = running {
        ui.add_space(4.0);
        parts::waiting(ui, &cx.t(text));
    }
    if !error.is_empty() {
        problem(ui, cx, id, &Words::new(cx, "settings-failed", &[]).state(Tone::Bad, error.reason(cx.i18n)));
    }
}

#[cfg(test)]
mod tests {
    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    #[test]
    fn a_warning_stays_before_the_reason_why_nothing_can_be_changed() {
        let blocked = |tone| {
            let words = Words::named("A".into()).state(tone, "Open without a password".into());
            words.blocked(Some("No connection".into())).blocked.unwrap()
        };
        for tone in [Tone::Warn, Tone::Bad, Tone::Unknown] {
            assert_eq!(blocked(tone), "Open without a password. No connection", "{tone:?}");
        }
        assert_eq!(blocked(Tone::Plain), "No connection");
        assert!(Words::named("A".into()).state(Tone::Bad, "Open".into()).blocked(None).blocked.is_none());
        assert_eq!(Words::named("A".into()).more("").more("One").more("Two").info, "One\nTwo");
    }

    /// It cannot be clicked, and nothing looks as if it was off.
    #[test]
    fn an_unknown_value_has_no_switch() {
        let mut window = Window::new(vec![account(0)]);
        let mut clicks = Vec::new();
        for value in [None, Some(false), Some(true)] {
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                let words = Words::named("The setting".into()).blocked(value.is_none().then(|| "Not known".into()));
                let clicked = group(ui, cx, "", false, |group| switch(group, &words, value));
                clicks.extend(clicked);
            };
            window.click("The setting", &mut draw);
            assert_eq!(window.shows("Not known"), value.is_none());
        }
        assert_eq!(clicks, [true, false], "only the known ones, and each once");
    }

    #[test]
    fn a_failure_is_visible_with_its_reason() {
        let mut window = Window::new(vec![account(0)]);
        let error = Failure::from("the disk is full".to_owned());
        window.settle(&mut |ui, cx| result(ui, cx, "test", None, &error));
        assert!(window.shows("the disk is full"), "{:?}", window.texts());
        window.settle(&mut |ui, cx| result(ui, cx, "test", Some("settings-saving"), &Failure::default()));
        assert!(!window.shows("the disk is full") && window.shows("Saving"));
        window.settle(&mut |ui, cx| result(ui, cx, "test", None, &Failure::default()));
        assert!(window.texts().is_empty());
    }
}
