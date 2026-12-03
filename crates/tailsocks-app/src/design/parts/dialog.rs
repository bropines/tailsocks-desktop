//! Dialogs over the window, and their buttons.

use eframe::egui::{
    Align, Button, Context, CornerRadius, Frame, Id, Label, Layout, Modal, RichText, ScrollArea, Stroke, TextStyle, Ui,
    Vec2, vec2,
};

use super::{PartButton, button};
use crate::design::{Tokens, Tone};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Look {
    Primary,
    Plain,
    /// It removes something, so it is never the one with the accent.
    Danger,
}

/// The buttons of a dialog, the most likely one first, and the one that only
/// closes it last. They are next to each other in the order of the system if
/// their texts have room, and otherwise below each other. Returns the number
/// of the one that was clicked. When the dialog opens, the last one gets the
/// focus, so nothing is done by accident.
pub fn choices(ui: &mut Ui, t: &Tokens, all: &[(&str, Look, bool)], opened: bool) -> Option<usize> {
    let (count, space) = (all.len(), ui.spacing().item_spacing.x);
    let font = TextStyle::Button.resolve(ui.style());
    let measure = |text: &str| ui.painter().layout_no_wrap(text.to_owned(), font.clone(), t.text).size().x;
    let widest = all.iter().map(|(text, ..)| measure(text)).fold(60.0, f32::max);
    let widest = (widest + 2.0 * ui.spacing().button_padding.x + 2.0).ceil();
    let whole = ui.available_width();
    let width = (whole - space * (count as f32 - 1.0)) / count as f32;
    let beside = widest <= width;
    let mut order: Vec<usize> = (0..count).collect();
    if beside && !t.action_first() {
        order.reverse();
    }
    let mut clicked = None;
    let draw = |ui: &mut Ui| {
        for n in order {
            let (text, look, enabled) = all[n];
            let look = match look {
                Look::Danger => PartButton::new(Button::new(RichText::new(text).color(t.tone(Tone::Bad)))),
                look => button(t, text, look == Look::Primary),
            };
            let size = match count {
                1 => widest.min(whole),
                _ if beside => width,
                _ => whole,
            };
            let response = ui.add_enabled_ui(enabled, |ui| ui.add_sized([size, t.control], look)).inner;
            if opened && n + 1 == count {
                response.request_focus();
            }
            if response.clicked() {
                clicked = Some(n);
            }
        }
    };
    if count == 1 {
        ui.allocate_ui_with_layout(vec2(whole, t.control), Layout::right_to_left(Align::Center), draw);
    } else if beside {
        ui.horizontal(draw);
    } else {
        ui.vertical(draw);
    }
    clicked
}

/// The two buttons of a question, see [`choices`]. Returns whether the answer
/// is yes.
pub fn answers(ui: &mut Ui, t: &Tokens, yes: &str, cancel: &str, opened: bool) -> Option<bool> {
    let all = [(yes, Look::Primary, true), (cancel, Look::Plain, true)];
    choices(ui, t, &all, opened).map(|n| n == 0)
}

/// A dialog over the window. All of them are like this: a title, what scrolls
/// if it is too high, and the buttons, which always stay in the window.
pub struct Dialog<'a> {
    /// Another one for each window, see [`Dialog::new`].
    id: Id,
    title: &'a str,
    width: f32,
}

impl<'a> Dialog<'a> {
    /// It is not wider than `width`.
    pub fn new(ctx: &Context, id: &str, title: &'a str, width: f32) -> Dialog<'a> {
        Dialog { id: Id::unique((id, ctx.viewport_id())), title, width }
    }

    /// Call it in each frame while it is open. `buttons` gets whether it has
    /// just opened, for [`choices`]. Returns what `buttons` returns, and
    /// whether the user leaves it in another way, such as with Escape.
    pub fn show<R>(
        &self,
        ctx: &Context,
        t: &Tokens,
        content: impl FnOnce(&mut Ui),
        buttons: impl FnOnce(&mut Ui, bool) -> R,
    ) -> (R, bool) {
        const MARGIN: f32 = 16.0;
        /// Around the dialog.
        const OUTSIDE: f32 = 12.0;
        /// So much of the content can always be seen.
        const LEAST: f32 = 48.0;
        let opened = just_opened(ctx, self.id);
        // How high everything but the content was. It is hardly more at first.
        let rest_id = self.id.with("rest");
        let rest = ctx.data(|data| data.get_temp::<f32>(rest_id)).unwrap_or(150.0);
        let frame = Frame::popup(&ctx.global_style()).fill(t.layer).inner_margin(MARGIN);
        let frame = frame.corner_radius(CornerRadius::same(t.card_radius));
        // WinUI: a solid flyout colour, a line, and the larger radius of overlays.
        let frame = if t.is_fluent() {
            let line = Stroke::new(1.0, t.fluent.flyout_stroke);
            frame.fill(t.fluent.flyout).stroke(line).corner_radius(CornerRadius::same(t.overlay_radius))
        } else {
            frame
        };
        let modal = Modal::new(self.id).frame(frame).show(ctx, |ui| {
            let window = ctx.content_rect().size() - Vec2::splat(2.0 * (OUTSIDE + MARGIN));
            ui.set_width(window.x.min(self.width));
            ui.spacing_mut().item_spacing.y = 6.0;
            ui.add(Label::new(RichText::new(self.title).heading().color(t.text)).wrap());
            let area = ScrollArea::vertical().auto_shrink([false, true]).min_scrolled_height(LEAST);
            let shown = area.max_height((window.y - rest).max(LEAST)).show(ui, |ui| {
                ui.set_max_width(ui.available_width() - 10.0); // the scroll bar lies over the rest
                content(ui);
            });
            ui.add_space(6.0);
            let result = buttons(ui, opened);
            let now = ui.min_rect().height() - shown.inner_rect.height();
            if (now - rest).abs() > 0.5 {
                ctx.data_mut(|data| data.insert_temp(rest_id, now));
                ctx.request_repaint();
            }
            result
        });
        let left = modal.should_close();
        (modal.inner, left)
    }
}

/// This is its first frame, or the second one: in the first, egui may only
/// find out how large it is, and then nothing in it keeps the focus.
fn just_opened(ctx: &Context, id: Id) -> bool {
    let (now, id) = (ctx.cumulative_frame_nr(), id.with("drawn"));
    ctx.data_mut(|data| {
        let before = data.get_temp::<(u64, u64)>(id).filter(|(_, last)| now <= last + 1);
        let first = before.map_or(now, |(first, _)| first);
        data.insert_temp(id, (first, now));
        now <= first + 1
    })
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Key, Rect, pos2};
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, Window, key, press};
    use super::*;
    use crate::i18n::I18n;

    /// Whatever is in it, all of a dialog is in the smallest window, and its
    /// buttons can be clicked. At first the one that does nothing has the focus.
    #[test]
    fn the_buttons_of_every_dialog_stay_in_the_smallest_window() {
        let long = ["Удалить этот аккаунт вместе с ключами", "Сначала остановить аккаунт", "Ничего не делать"];
        let short = ["Удалить", "Стоп", "Отмена"];
        let cases = [&long[..], &short[..], &short[..2], &short[2..]];
        let title = "Удалить аккаунт с очень длинным названием? ".repeat(2);
        let title = title.trim();
        for (preset, names) in Preset::ALL.into_iter().flat_map(|preset| cases.map(|names| (preset, names))) {
            let looks = [Look::Danger, Look::Primary, Look::Plain];
            let all: Vec<_> = names.iter().zip(looks).map(|(name, look)| (*name, look, true)).collect();
            for wanted in 0..names.len() {
                let mut window = Window::new(preset, "ru", SMALLEST);
                let draw = |ui: &mut Ui, t: &Tokens, _: &I18n| {
                    let content = |ui: &mut Ui| _ = ui.label("A long text. ".repeat(300));
                    let dialog = Dialog::new(ui.ctx(), "test", title, 420.0);
                    dialog.show(ui.ctx(), t, content, |ui, opened| choices(ui, t, &all, opened))
                };
                (0..6).for_each(|_| _ = window.frame(vec![], draw));
                let at = format!("{preset:?}, {names:?}: {:?}", window.texts);
                let screen = Rect::from_min_size(pos2(0.0, 0.0), SMALLEST).shrink(8.0);
                assert!(screen.contains_rect(window.place(title)), "{at}");
                let places: Vec<Rect> = names.iter().map(|name| window.place(name)).collect();
                assert!(places.iter().all(|place| screen.contains_rect(*place)), "{at}");
                let beside = (places[0].center().y - places[places.len() - 1].center().y).abs() < 1.0;
                assert_eq!(beside, names.len() < 3 || names == short, "{at}");
                if beside && names.len() > 1 {
                    assert_eq!(places[0].left() < places[1].left(), window.t.action_first(), "{at}");
                }

                assert_eq!(window.frame(vec![key(Key::Enter)], draw).0, Some(names.len() - 1), "Enter. {at}");
                window.frame(vec![], draw);
                let clicked = press(places[wanted].center()).map(|event| window.frame(vec![event], draw));
                assert_eq!(clicked[2], (Some(wanted), false), "{at}");
            }
        }
    }
}
