//! What a page or a list shows if there is nothing in it.

use eframe::egui::{Label, RichText, TextStyle, Ui, Vec2};

use super::button;
use crate::design::{Icon, Tokens, fonts};

/// `title` says what is so, and `line`, which may be empty, what to do or why.
/// What is not known is not empty: say that it is not known, with
/// [`Icon::Unknown`]. Returns whether `action` was clicked.
pub fn empty_state(ui: &mut Ui, t: &Tokens, icon: Icon, title: &str, line: &str, action: Option<&str>) -> bool {
    ui.vertical_centered(|ui| {
        ui.spacing_mut().item_spacing.y = 8.0;
        ui.add_space(16.0);
        let (_, rect) = ui.allocate_space(Vec2::splat(40.0));
        icon.paint(ui.painter(), rect, t.weak);
        let font = fonts::semibold(ui.style(), TextStyle::Body.resolve(ui.style()).size + 2.0);
        ui.add(Label::new(RichText::new(title).font(font).color(t.text)).wrap());
        if !line.is_empty() {
            ui.add(Label::new(RichText::new(line).color(t.weak)).wrap());
        }
        let clicked = action.is_some_and(|action| ui.add(button(t, action, true)).clicked());
        ui.add_space(16.0);
        clicked
    })
    .inner
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, USUAL, Window, middle, press};
    use super::*;
    use crate::i18n::I18n;

    #[test]
    fn says_what_is_so_and_offers_what_to_do() {
        for (preset, size) in Preset::ALL.into_iter().flat_map(|preset| [(preset, SMALLEST), (preset, USUAL)]) {
            for (language, title, line, action) in [
                ("en", "No devices", "The other devices of this tailnet are shown here.", "Open accounts"),
                ("ru", "Устройств нет", "Здесь видны остальные устройства этого tailnet.", "Открыть аккаунты"),
            ] {
                let mut window = Window::new(preset, language, size);
                let long = line.repeat(4);
                let draw =
                    |ui: &mut Ui, t: &Tokens, _: &I18n| empty_state(ui, t, Icon::Devices, title, &long, Some(action));
                (0..2).for_each(|_| _ = window.frame(vec![], draw));
                let at = format!("{preset:?} {language} {size:?}");
                window.assert_fits(&at);
                let (above, below) = (window.place(title), window.place(&long));
                assert!(above.bottom() <= below.top() && below.bottom() < window.place(action).top(), "{at}");
                let pos = middle(window.named(action));
                assert!(pos.y < size.y - 20.0, "{at}: {pos:?}");
                let clicked = press(pos).map(|event| window.frame(vec![event], draw));
                assert_eq!(clicked, [false, false, true], "{at}");
                window.frame(vec![], |ui, t, _| empty_state(ui, t, Icon::Devices, title, "", None));
                assert!(window.shows(title) && !window.shows(action));
            }
        }
    }
}
