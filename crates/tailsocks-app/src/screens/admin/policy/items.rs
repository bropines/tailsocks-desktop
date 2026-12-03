//! A list of values that are typed or chosen one after another. One value is
//! only the field.

use eframe::egui::{Align, Label, Layout, RichText, Ui, vec2};

use super::pick;
use crate::backup::file::short;
use crate::design::{Icon, Tokens, parts};
use crate::ui::Cx;

#[derive(Clone, Default, PartialEq)]
pub struct Items {
    all: Vec<String>,
    /// It also counts before it is added, so that nothing gets lost.
    typed: String,
}

impl Items {
    pub fn new(all: &[String]) -> Items {
        Items { all: all.to_vec(), typed: String::new() }
    }

    /// For a field without a list.
    pub fn one(value: &str) -> Items {
        Items { all: Vec::new(), typed: value.to_owned() }
    }

    pub fn values(&self) -> Vec<String> {
        let mut all = self.all.clone();
        let typed = self.typed.trim();
        if !typed.is_empty() && !all.iter().any(|value| value == typed) {
            all.push(typed.to_owned());
        }
        all
    }

    fn add(&mut self) {
        self.all = self.values();
        self.typed.clear();
    }

    /// Those in the list, without what is typed.
    pub fn all(&self) -> &[String] {
        &self.all
    }

    pub fn remove(&mut self, place: usize) {
        self.all.remove(place);
    }

    /// Adds it to the list. Returns whether it was not there.
    pub fn push(&mut self, value: String) -> bool {
        let is_new = !self.all.contains(&value);
        if is_new {
            self.all.push(value);
        }
        is_new
    }

    /// Only if this old value is still there. Returns whether it was.
    pub fn replace(&mut self, place: usize, old: &str, new: String) -> bool {
        let other = self.all.iter().enumerate().any(|(n, value)| n != place && *value == new);
        match self.all.get_mut(place).filter(|value| *value == old && !other) {
            Some(value) => {
                *value = new;
                true
            }
            None => false,
        }
    }

    /// `name` is for a screen reader, and another one for each list in this
    /// `Ui`.
    pub fn field(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, name: &str, known: &[&str]) {
        pick::field(ui, t, cx, name, &mut self.typed, known);
    }

    pub fn list(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, name: &str, known: &[&str]) {
        let mut removed = None;
        ui.push_id(("items", name), |ui| {
            for (n, value) in self.all.iter().enumerate() {
                let size = vec2(ui.available_width(), t.control.max(24.0));
                ui.push_id(n, |ui| {
                    ui.allocate_ui_with_layout(size, Layout::left_to_right(Align::Center), |ui| {
                        let shown = short(value, pick::LONGEST * 2);
                        let remove = format!("{}: {}", cx.t("ptpl-remove"), short(value, 30));
                        if parts::icon_button(ui, t, Icon::Minus, &remove, true).clicked() {
                            removed = Some(n);
                        }
                        ui.add(Label::new(RichText::new(shown).monospace()).truncate());
                    });
                });
            }
            self.typed_ui(ui, t, cx, name, known);
        });
        if let Some(n) = removed {
            self.all.remove(n);
            ui.ctx().request_repaint();
        }
    }

    /// Only the field of [`Items::list`], for one that draws its list itself.
    pub fn typing(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, name: &str) {
        ui.push_id(("items", name), |ui| self.typed_ui(ui, t, cx, name, &[]));
    }

    fn typed_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, name: &str, known: &[&str]) {
        self.field(ui, t, cx, name, known);
        let add = ui.add_enabled(!self.typed.trim().is_empty(), parts::button(t, &cx.t("ptpl-add-value"), false));
        if add.accessible_name(format!("{}: {name}", cx.t("ptpl-add-value"))).clicked() {
            self.add();
        }
    }

    #[cfg(test)]
    pub fn type_in(&mut self, text: &str) {
        self.typed = text.into();
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn what_is_typed_also_counts_and_nothing_is_there_twice() {
        let mut items = Items::new(&["a".into()]);
        assert_eq!(items.values(), ["a"]);
        items.typed = " b ".into();
        assert_eq!(items.values(), ["a", "b"]);
        items.add();
        assert!(items.typed.is_empty() && items.values() == ["a", "b"]);
        for same in ["a", " ", "b "] {
            items.typed = same.into();
            assert_eq!(items.values(), ["a", "b"], "{same:?}");
        }
        assert_eq!(Items::one("x").values(), ["x"]);
        assert!(Items::one(" ").values().is_empty());
    }
}
