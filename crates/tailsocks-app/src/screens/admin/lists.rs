//! What the lists of the admin console have in common.

use eframe::egui::{Align, Color32, Id, Layout, RichText, TextEdit, TextStyle, Ui, vec2};
use tailsocks_backend::protocol::admin::{Change, Listed, Profile};

use super::super::nodes::{self, Place};
use super::super::settings::rows::{self, Words};
use crate::design::parts::{self, Group};
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

/// What the actions on one page need.
#[derive(Clone, Copy)]
pub struct At<'a> {
    pub profile: &'a Profile,
    pub about: &'a Listed,
}

impl At<'_> {
    /// Whether the server knows this action. Others are not offered.
    pub fn knows(&self, action: &str) -> bool {
        self.about.actions.iter().any(|known| known == action)
    }

    /// Why nothing can be changed now. The layer also refuses it.
    pub fn blocked(&self, cx: &Cx) -> Option<String> {
        rows::offline(cx).or_else(|| (!self.profile.writable).then(|| cx.t("admin-blocked-read-only")))
    }

    pub fn change(&self, action: &str, target: &str) -> Change {
        let targets = if target.is_empty() { vec![] } else { vec![target.to_owned()] };
        Change { profile: self.profile.id.clone(), action: action.into(), targets, ..Change::default() }
    }

    /// A row with a button that asks about an action. Nothing if the server
    /// does not know it. `title` is a message, and so is `title` with "-info".
    pub fn button(&self, group: &mut Group, cx: &Cx, (title, action): (&str, &str), target: &str) -> Option<Change> {
        if !self.knows(action) {
            return None;
        }
        let words = Words::new(cx, title, &[format!("{title}-info").as_str()]).blocked(self.blocked(cx));
        let clicked = group.button(words.row(), &cx.t("admin-ask-change")).clicked();
        clicked.then(|| self.change(action, target))
    }

    /// The same with a text. The draft ends with the question.
    pub fn text(
        &self,
        group: &mut Group,
        cx: &Cx,
        (title, info, action): (&str, &str, &str),
        (draft, current): (&mut Option<String>, &str),
        target: &str,
    ) -> Option<Change> {
        if !self.knows(action) {
            return None;
        }
        let words = Words::new(cx, title, &[info]).blocked(self.blocked(cx));
        let value = rows::draft_row(group, cx, (title, &words), (&mut *draft, current))?;
        *draft = None;
        Some(Change { value, ..self.change(action, target) })
    }
}

/// Tags as people type them. The layer checks them.
pub fn tags(text: &str) -> Vec<String> {
    text.split([',', ' ', '\n']).map(str::trim).filter(|tag| !tag.is_empty()).map(str::to_owned).collect()
}

/// The field to search in a list.
pub fn search(ui: &mut Ui, cx: &Cx, text: &mut String) {
    let edit = TextEdit::singleline(text).hint_text(cx.t("admin-search"));
    let response = ui.add(edit.desired_width(f32::INFINITY));
    response.accessible_name(cx.t("admin-search"));
}

/// Wide enough for the words that a state has at the end of a row. Ask for it
/// once for each list.
pub fn state_width(ui: &Ui, cx: &Cx, ids: &[&str]) -> f32 {
    let texts: Vec<String> = ids.iter().map(|id| cx.t(id)).collect();
    text_width(ui, &texts)
}

/// The same for states that are no messages.
pub fn text_width(ui: &Ui, texts: &[String]) -> f32 {
    let font = TextStyle::Body.resolve(ui.style());
    let width = |text: &String| ui.painter().layout_no_wrap(text.clone(), font.clone(), Color32::WHITE).size().x;
    (texts.iter().map(width).fold(0.0, f32::max) + ui.text_style_height(&TextStyle::Body)).ceil() + 8.0
}

/// One row of a list that opens something.
pub struct Entry<'a> {
    pub id: Id,
    pub name: &'a str,
    /// More about it. In a wide window each one is a column, and otherwise
    /// only the first one is shown. All of it is in the tooltip.
    pub columns: &'a [String],
    pub state: (Tone, &'a str),
    pub state_width: f32,
    /// Whether it is chosen, if several can be chosen.
    pub chosen: Option<bool>,
}

/// Narrower rows have no columns.
const COLUMNS: f32 = 560.0;

impl Entry<'_> {
    /// Returns whether it was clicked.
    pub fn show(&self, ui: &mut Ui, t: &Tokens, place: Place) -> bool {
        let details = nodes::join(self.columns);
        let mut heard = format!("{}, {}, {details}", self.name, self.state.1);
        if self.chosen == Some(true) {
            heard.insert_str(0, "✓ ");
        }
        let wide = ui.available_width() >= COLUMNS;
        let right = |ui: &mut Ui| nodes::state_at_end(ui, t, self.state_width, self.state);
        let row = nodes::row(ui, t, (self.id, place), Some(&heard), right, |ui| {
            if let Some(chosen) = self.chosen {
                let mark = if chosen { "✓" } else { "○" };
                cell(ui, 18.0, RichText::new(mark).color(t.icon));
            }
            if !wide {
                nodes::line(ui, self.name);
                if let Some(first) = self.columns.first().filter(|_| ui.available_width() > 60.0) {
                    nodes::line(ui, RichText::new(first).small().color(t.weak));
                }
                return;
            }
            let space = ui.spacing().item_spacing.x;
            let count = self.columns.len() as f32 + 1.0;
            let width = ((ui.available_width() - space * count) / count).max(1.0);
            cell(ui, width, RichText::new(self.name));
            for column in self.columns {
                cell(ui, width, RichText::new(column).small().color(t.weak));
            }
        });
        let clicked = row.clicked();
        row.on_hover_text(format!("{}\n{}", self.name, self.columns.join("\n").trim()));
        clicked
    }
}

fn cell(ui: &mut Ui, width: f32, text: RichText) {
    let size = vec2(width, ui.available_height());
    ui.allocate_ui_with_layout(size, Layout::left_to_right(Align::Center), |ui| {
        ui.set_min_width(width);
        ui.set_max_width(width);
        nodes::line(ui, text);
    });
}

/// The names of the columns above a wide list.
pub fn headings(ui: &mut Ui, t: &Tokens, cx: &Cx, name: &str, columns: &[&str], state_width: f32) {
    if ui.available_width() < COLUMNS {
        return;
    }
    let all: Vec<String> = std::iter::once(&name).chain(columns).map(|id| cx.t(id)).collect();
    let pad = if t.is_mac() { 12.0 } else { 16.0 };
    let height = ui.text_style_height(&TextStyle::Small) + 4.0;
    ui.allocate_ui_with_layout(vec2(ui.available_width(), height), Layout::left_to_right(Align::Center), |ui| {
        ui.add_space(pad);
        let (space, count) = (ui.spacing().item_spacing.x, all.len() as f32);
        let width = ((ui.available_width() - pad - state_width - space * (count + 1.0)) / count).max(1.0);
        for text in all {
            cell(ui, width, RichText::new(text).small().color(t.weak));
        }
    });
}

/// How a list says that it is empty.
pub fn empty(ui: &mut Ui, t: &Tokens, cx: &Cx, searched: bool) {
    let title = cx.t(if searched { "admin-nothing-found" } else { "admin-empty" });
    parts::empty_state(ui, t, crate::design::Icon::Devices, &title, "", None);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn tags_can_be_typed_in_several_ways() {
        assert_eq!(tags(" tag:a, b  c,\n"), ["tag:a", "b", "c"]);
        assert!(tags(" , ").is_empty());
    }

    #[test]
    fn only_known_actions_are_offered() {
        let (profile, about) = (Profile::default(), Listed { actions: vec!["a.b".into()], ..Listed::default() });
        let at = At { profile: &profile, about: &about };
        assert!(at.knows("a.b") && !at.knows("a.c"));
        assert!(at.change("a.b", "").targets.is_empty());
    }
}
