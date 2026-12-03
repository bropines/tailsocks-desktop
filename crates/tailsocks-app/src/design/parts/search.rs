//! The search field of the bar at the top of a page.

use eframe::egui::{
    Align, CornerRadius, Frame, Key, KeyboardShortcut, Layout, Margin, Modifiers, Rect, Response, Sense, Stroke,
    StrokeKind, TextEdit, Ui, UiBuilder, Vec2, pos2, vec2,
};

use super::focus_ring;
use crate::design::{Icon, Tokens};

/// How wide the field is: as wide as there is room for, between these.
pub const LEAST: f32 = 180.0;
pub const MOST: f32 = 260.0;
const ICON: f32 = 14.0;
const PAD: f32 = 8.0;

/// A rounded field with a magnifier. ⌘F (Ctrl+F elsewhere) puts the focus in
/// it, and Escape there empties it. `hint` is in it while it is empty, and is
/// its name for a screen reader. The response is that of the text in it, and
/// says it has changed when Escape has emptied it.
pub fn search_field(ui: &mut Ui, t: &Tokens, text: &mut String, hint: &str) -> Response {
    let wanted = ui.input_mut(|i| i.consume_shortcut(&KeyboardShortcut::new(Modifiers::COMMAND, Key::F)));
    let width = ui.available_width().clamp(LEAST, MOST);
    let height = t.control.max(24.0);
    let (rect, back) = ui.allocate_exact_size(vec2(width, height), Sense::click());
    let round = CornerRadius::same(if t.new_mac { (height / 2.0) as u8 } else { t.radius });
    let (fill, line) = match t.is_mac() {
        true => (t.text.gamma_multiply(0.06), Stroke::NONE),
        false => (t.card, Stroke::new(1.0, t.stroke)),
    };
    ui.painter().rect(rect, round, fill, line, StrokeKind::Inside);
    let place = Rect::from_center_size(pos2(rect.left() + PAD + ICON / 2.0, rect.center().y), Vec2::splat(ICON));
    Icon::Search.paint(ui.painter(), place, t.weak);

    let id = ui.scope_id().with(("search field", hint));
    let inside = Rect::from_min_max(pos2(place.right() + 6.0, rect.top()), pos2(rect.right() - PAD, rect.bottom()));
    let edit = TextEdit::singleline(text).id(id).hint_text(hint).frame(Frame::NONE).margin(Margin::ZERO);
    let edit = edit.desired_width(inside.width());
    let builder = UiBuilder::new().max_rect(inside).layout(Layout::left_to_right(Align::Center));
    let mut response = ui.scope_builder(builder, |ui| ui.add(edit)).inner.accessible_name(hint);
    // egui takes the focus away on Escape, before or while the field is drawn.
    let escape = ui.input(|i| i.key_pressed(Key::Escape)) && (response.has_focus() || response.lost_focus());
    if escape && !text.is_empty() {
        text.clear();
        response.mark_changed();
    }
    if wanted || back.clicked() {
        response.request_focus();
    }
    if response.has_focus() {
        focus_ring(ui.painter(), t, rect, round.nw);
    }
    response
}

#[cfg(test)]
mod tests {
    use eframe::egui::Event;
    use pinus_egui_kit::theme::Preset;

    use super::*;
    use crate::design::parts::testing::{SMALLEST, Window, key};

    fn command_f() -> Event {
        Event::Key { key: Key::F, physical_key: None, pressed: true, repeat: false, modifiers: Modifiers::COMMAND }
    }

    fn draw(window: &mut Window, text: &mut String, events: Vec<Event>) -> (bool, f32) {
        window.frame(events, |ui, t, _| {
            let response = search_field(ui, t, text, "Search devices");
            (response.has_focus(), ui.min_rect().width())
        })
    }

    #[test]
    fn the_shortcut_finds_it_and_escape_empties_it() {
        for preset in Preset::ALL {
            let (mut window, mut text) = (Window::new(preset, "en", SMALLEST), String::new());
            let (focused, width) = draw(&mut window, &mut text, vec![]);
            assert!(!focused && (LEAST..=MOST).contains(&width), "{width}");
            assert!(window.shows("Search devices"), "the hint");
            draw(&mut window, &mut text, vec![command_f()]);
            assert!(draw(&mut window, &mut text, vec![]).0, "{preset:?}: the shortcut");
            draw(&mut window, &mut text, vec![Event::Text("phone".into())]);
            assert_eq!(text, "phone");
            draw(&mut window, &mut text, vec![key(Key::Escape)]);
            assert_eq!(text, "", "{preset:?}");
        }
    }
}
