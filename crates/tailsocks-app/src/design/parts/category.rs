//! A list of categories, and the header of the page that each one opens.

use eframe::egui::Ui;

use super::{Row, bar, icon_button, setting_group};
use crate::design::{Icon, Tokens};
use crate::i18n::I18n;

/// A page that a list of categories opens.
pub struct Category<'a, T> {
    pub page: T,
    pub icon: Icon,
    /// No other category has it.
    pub title: &'a str,
    /// One short line: what is in it, or the state now.
    pub line: &'a str,
}

/// A list of categories. Returns the page of the one that was clicked. That
/// page begins with [`sub_header`].
pub fn categories<T: Copy>(ui: &mut Ui, t: &Tokens, i18n: &I18n, all: &[Category<T>]) -> Option<T> {
    let mut clicked = None;
    setting_group(ui, t, i18n, "", |group| {
        for category in all {
            if group.link(Row::new(category.title).icon(category.icon).line(category.line)).clicked() {
                clicked = Some(category.page);
            }
        }
    });
    clicked
}

/// Instead of [`super::page_header`] on a page of a category. It begins with
/// "Back", also in a narrow window. Returns whether that was clicked.
pub fn sub_header(ui: &mut Ui, t: &Tokens, i18n: &I18n, title: &str, right: impl FnOnce(&mut Ui)) -> bool {
    let mut back = false;
    let left = |ui: &mut Ui| back = icon_button(ui, t, Icon::Back, &i18n.t("parts-back"), true).clicked();
    bar(ui, t, title, left, right);
    back
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, USUAL, Window, middle, press};
    use super::*;

    #[test]
    fn a_category_opens_its_page_and_back_leaves_it() {
        let all = |long: &'static str| {
            let category = |page, title| Category { page, icon: Icon::Settings, title, line: long };
            [category(1, "General"), category(2, "Protection")]
        };
        for (preset, size) in Preset::ALL.into_iter().flat_map(|preset| [(preset, SMALLEST), (preset, USUAL)]) {
            for (language, back, line) in [
                ("en", "Back", "Language, theme, size, start at login, notifications and everything else"),
                ("ru", "Назад", "Язык, тема, масштаб, запуск при входе, уведомления и всё остальное"),
            ] {
                let mut window = Window::new(preset, language, size);
                let mut page = None;
                let mut draw = |ui: &mut Ui, t: &Tokens, i18n: &I18n| match page {
                    None => page = categories(ui, t, i18n, &all(line)),
                    Some(_) if sub_header(ui, t, i18n, &line.repeat(3), |_| {}) => page = None,
                    Some(_) => {}
                };
                for (name, next) in [("Protection", back), (back, "General")] {
                    (0..3).for_each(|_| window.frame(vec![], &mut draw));
                    window.assert_fits(&format!("{preset:?} {language} {size:?}"));
                    let pos = middle(window.named(name));
                    press(pos).into_iter().for_each(|event| window.frame(vec![event], &mut draw));
                    (0..2).for_each(|_| window.frame(vec![], &mut draw));
                    window.named(next);
                }
            }
        }
    }
}
