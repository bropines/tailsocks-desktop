//! The small "i" button, which opens the whole description of something.

use eframe::egui::{
    CornerRadius, EventFilter, Frame, Id, Key, Label, Popup, PopupCloseBehavior, Rect, RectAlign, Response, RichText,
    Role, ScrollArea, Sense, Stroke, Ui, Vec2, WidgetInfo, vec2,
};

use super::{focus_ring, title};
use crate::design::{Icon, Tokens, motion};
use crate::i18n::I18n;

/// The size of the button.
pub(super) const SIZE: f32 = 28.0;
/// The popover is not wider.
const MOST: f32 = 340.0;
/// Between the popover and the edge of the window.
const EDGE: f32 = 8.0;
/// Between the popover and its button.
const SPACE: f32 = 4.0;
/// With so much room below the button, it opens there.
const ENOUGH: f32 = 220.0;
const PAD: f32 = 12.0;
/// How far an arrow key scrolls.
const STEP: f32 = 40.0;

/// Where a popover is. All of it is in the window.
#[derive(Clone, Copy, Debug, PartialEq)]
struct Place {
    above: bool,
    left: f32,
    width: f32,
    /// It is not higher. What has no room in it scrolls.
    most: f32,
}

fn place(button: Rect, window: Rect) -> Place {
    let inside = window.shrink(EDGE);
    let width = MOST.min(inside.width());
    let (above, below) = (button.top() - SPACE - inside.top(), inside.bottom() - button.bottom() - SPACE);
    let is_above = below < ENOUGH && above > below;
    let left = (button.center().x - width / 2.0).min(inside.right() - width).max(inside.left());
    Place { above: is_above, left, width, most: if is_above { above } else { below } }
}

/// How far a key scrolls down. `page` is what can be seen at once.
fn scroll(key: Key, page: f32) -> f32 {
    match key {
        Key::ArrowDown => STEP,
        Key::ArrowUp => -STEP,
        Key::PageDown => page,
        Key::PageUp => -page,
        _ => 0.0,
    }
}

/// A button that opens `text` over the page, so nothing moves. Each line of
/// `text` is a paragraph. A second click, a click elsewhere and Escape close
/// it, and the arrows scroll it. `name` is what it is about: its title, and a
/// part of its ID. In one `Ui` each needs another one, or its own `push_id`.
pub fn info(ui: &mut Ui, t: &Tokens, i18n: &I18n, name: &str, text: &str) -> Response {
    let (_, rect) = ui.allocate_space(Vec2::splat(SIZE));
    let id = ui.make_persistent_id(("info", name));
    info_at(ui, t, i18n, (rect, id), name, text)
}

/// The same at a given place.
pub(super) fn info_at(ui: &Ui, t: &Tokens, i18n: &I18n, (rect, id): (Rect, Id), name: &str, text: &str) -> Response {
    let (ctx, popup) = (ui.ctx(), id.with("popover"));
    let response = ui.interact(rect, id, Sense::click());
    let label = i18n.tf("parts-info", &[("name", name.into())]);
    response.widget_info(|| WidgetInfo::labeled(Role::Button, ui.is_enabled(), &label));
    if !ui.clip_rect().contains(rect.center()) {
        Popup::close_id(ctx, popup); // its button was scrolled away
    }

    // It is still open in the frame in which Escape closes it. Then the button
    // keeps the focus, and the arrows do not leave it while they scroll.
    let was_open = Popup::is_id_open(ctx, popup);
    let place = place(rect, ctx.content_rect());
    let room = (place.most - 2.0 * PAD - 2.0).max(1.0); // with its lines
    let mut down = 0.0;
    if response.has_focus() {
        let filter = EventFilter { vertical_arrows: was_open, escape: was_open, ..EventFilter::default() };
        ctx.memory_mut(|memory| memory.set_focus_lock_filter(id, filter));
        let keys = [Key::ArrowDown, Key::ArrowUp, Key::PageDown, Key::PageUp];
        if was_open {
            down = ui.input(|i| keys.iter().filter(|key| i.key_pressed(**key)).map(|key| scroll(*key, room)).sum());
        }
    }

    let anchor = Rect::from_x_y_ranges(place.left..=place.left + place.width, rect.y_range());
    let frame = Frame::popup(ui.style()).fill(t.layer).stroke(Stroke::new(1.0, t.stroke)).inner_margin(PAD);
    let shown = Popup::from_toggle_button_response(&response)
        .id(popup)
        .anchor(anchor)
        .align(if place.above { RectAlign::TOP_START } else { RectAlign::BOTTOM_START })
        .align_alternatives(&[]) // `place` knows better
        .gap(SPACE)
        .width(place.width)
        .close_behavior(PopupCloseBehavior::CloseOnClickOutside)
        .frame(frame.corner_radius(CornerRadius::same(t.card_radius)))
        .accessible_name(name);
    shown.show(|ui| {
        ui.set_width(place.width - 2.0 * PAD - 2.0);
        ScrollArea::vertical().max_height(room).min_scrolled_height(1.0).show(ui, |ui| {
            ui.set_max_width(ui.available_width() - 10.0); // the scroll bar lies over the rest
            ui.spacing_mut().item_spacing.y = 6.0;
            title(ui, t, name);
            for line in text.lines().filter(|line| !line.trim().is_empty()) {
                ui.add(Label::new(RichText::new(line).color(t.text)).wrap());
            }
            if down != 0.0 {
                ui.scroll_with_delta(vec2(0.0, -down));
            }
        });
    });

    let open = Popup::is_id_open(ctx, popup);
    ctx.accesskit_node_builder(id, |node| node.set_expanded(open));
    let shown = motion::hover(ctx, id, open || response.hovered());
    let (painter, round) = (ui.painter(), (rect.width() / 2.0) as u8);
    if shown > 0.0 {
        painter.circle_filled(rect.center(), rect.width() / 2.0, t.text.gamma_multiply(0.08 * shown));
    }
    let color = if open { t.busy } else { t.weak };
    Icon::Info.paint(painter, Rect::from_center_size(rect.center(), Vec2::splat(18.0)), color);
    if response.has_focus() {
        focus_ring(painter, t, rect, round);
    }
    response
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Align, Event, Layout, Pos2, pos2};
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, USUAL, Window, key, middle, press};
    use super::*;

    #[test]
    fn the_place_is_always_in_the_window() {
        for size in [SMALLEST, USUAL, vec2(300.0, 420.0)] {
            let window = Rect::from_min_size(Pos2::ZERO, size);
            for (x, y) in (0..=20).flat_map(|x| (0..=20).map(move |y| (x as f32 / 20.0, y as f32 / 20.0))) {
                let free = size - Vec2::splat(SIZE);
                let button = Rect::from_min_size(pos2(free.x * x, free.y * y), Vec2::splat(SIZE));
                let place = place(button, window);
                let (top, bottom) = if place.above {
                    (button.top() - SPACE - place.most, button.top() - SPACE)
                } else {
                    (button.bottom() + SPACE, button.bottom() + SPACE + place.most)
                };
                let all = Rect::from_x_y_ranges(place.left..=place.left + place.width, top..=bottom);
                assert!(window.shrink(EDGE - 0.1).contains_rect(all), "{button:?} in {size:?}: {place:?}");
                assert!(!all.intersects(button) && place.most > 150.0, "{button:?} in {size:?}: {place:?}");
            }
        }
        let window = Rect::from_min_size(Pos2::ZERO, USUAL);
        let place = |y| place(Rect::from_min_size(pos2(500.0, y), Vec2::splat(SIZE)), window);
        assert!(!place(10.0).above && place(590.0).above);
        assert!(!place(350.0).above, "there is enough room below, though there is more above");
    }

    #[test]
    fn only_the_keys_for_scrolling_scroll() {
        assert_eq!((scroll(Key::ArrowDown, 300.0), scroll(Key::ArrowUp, 300.0)), (STEP, -STEP));
        assert_eq!((scroll(Key::PageDown, 300.0), scroll(Key::PageUp, 300.0)), (300.0, -300.0));
        assert_eq!((scroll(Key::Enter, 300.0), scroll(Key::ArrowLeft, 300.0)), (0.0, 0.0));
    }

    /// The button, between two other texts, at the right. `end` is near the
    /// bottom of the window.
    fn draw(ui: &mut Ui, t: &Tokens, i18n: &I18n, end: bool, text: &str) -> Response {
        if end {
            ui.add_space(ui.available_height() - 90.0);
        }
        ui.label("before");
        let layout = Layout::right_to_left(Align::Min);
        let size = vec2(ui.available_width(), SIZE);
        let response = ui.allocate_ui_with_layout(size, layout, |ui| info(ui, t, i18n, "Kill switch", text)).inner;
        ui.label("after");
        response
    }

    #[test]
    fn a_click_opens_it_and_everything_closes_it_but_nothing_moves() {
        for (language, name) in [("en", "More about “Kill switch”"), ("ru", "Подробнее: Kill switch")] {
            let mut window = Window::new(Preset::Fluent, language, SMALLEST);
            let draw = |ui: &mut Ui, t: &Tokens, i18n: &I18n| drop(draw(ui, t, i18n, false, "Why\nand how"));
            (0..3).for_each(|_| window.frame(vec![], draw));
            assert!(!window.shows("Why"), "it is hidden at first");
            assert_eq!(window.named(name).is_expanded(), Some(false));
            let (before, after) = (window.place("before"), window.place("after"));
            let button = middle(window.named(name));
            let click = |window: &mut Window, pos: Pos2| {
                press(pos).into_iter().for_each(|event| window.frame(vec![event], draw));
                (0..3).for_each(|_| window.frame(vec![], draw));
            };
            window.frame(vec![Event::PointerMoved(button)], draw);
            assert!(!window.shows("Why"), "the pointer alone opens nothing");

            click(&mut window, button);
            assert!(window.shows("Why") && window.shows("and how"), "{:?}", window.texts);
            assert_eq!((window.place("before"), window.place("after")), (before, after));
            let inside = window.place("and how").center();
            click(&mut window, inside);
            assert!(window.shows("Why"), "a click on its text leaves it open");
            click(&mut window, button);
            assert!(!window.shows("Why"), "a second click closes it");
            click(&mut window, button);
            click(&mut window, pos2(300.0, 400.0));
            assert!(!window.shows("Why"), "a click elsewhere closes it");
            assert_eq!((window.place("before"), window.place("after")), (before, after));
        }
    }

    #[test]
    fn the_keyboard_opens_scrolls_and_closes_it() {
        let long: String = (0..60).map(|n| format!("Paragraph {n}\n")).collect();
        let mut window = Window::new(Preset::Mac, "en", SMALLEST);
        let mut id = None;
        let mut frame = |window: &mut Window, keys: &[Key]| {
            let events = keys.iter().map(|pressed| key(*pressed)).collect();
            id = Some(window.frame(events, |ui, t, i18n| draw(ui, t, i18n, false, &long).id));
            id
        };
        frame(&mut window, &[]);
        frame(&mut window, &[Key::Tab]);
        let button = frame(&mut window, &[]);
        assert_eq!(window.ctx.memory(|memory| memory.focused()), button);
        frame(&mut window, &[Key::Enter]);
        (0..3).for_each(|_| _ = frame(&mut window, &[]));
        let first = window.place("Paragraph 0").top();
        frame(&mut window, &[Key::PageDown]);
        (0..60).for_each(|_| _ = frame(&mut window, &[]));
        let moved = window.texts.iter().find(|(text, _)| text == "Paragraph 0").map(|(_, rect)| rect.top());
        assert!(moved.is_none_or(|top| top < first - 100.0), "{first} {moved:?}");
        frame(&mut window, &[Key::ArrowDown]);
        frame(&mut window, &[]);
        assert_eq!(window.ctx.memory(|memory| memory.focused()), button, "the arrow only scrolls");
        frame(&mut window, &[Key::Escape]);
        (0..2).for_each(|_| _ = frame(&mut window, &[]));
        assert!(!window.shows("Paragraph"), "Escape closes it");
        assert_eq!(window.ctx.memory(|memory| memory.focused()), button, "the focus stays");
    }

    /// Near the top and the bottom of the window, with a short and a long text.
    #[test]
    fn it_stays_in_the_window_in_both_languages() {
        let texts = [("en", "It blocks everything. "), ("ru", "Он блокирует всё, что идёт мимо. ")];
        for (preset, size) in Preset::ALL.into_iter().flat_map(|preset| [(preset, SMALLEST), (preset, USUAL)]) {
            for (language, text) in texts {
                for (end, count) in [(false, 1), (true, 1), (false, 200), (true, 200)] {
                    let text = text.repeat(count);
                    let mut window = Window::new(preset, language, size);
                    let draw = |ui: &mut Ui, t: &Tokens, i18n: &I18n| draw(ui, t, i18n, end, &text).rect;
                    window.frame(vec![], draw);
                    let button = window.frame(vec![], draw);
                    press(button.center()).into_iter().for_each(|event| _ = window.frame(vec![event], draw));
                    (0..5).for_each(|_| _ = window.frame(vec![], draw));
                    let at = format!("{preset:?} {language} {size:?}, at the end: {end}, {count}");
                    assert!(window.shows("Kill switch"), "{at}: {:?}", window.texts);
                    window.assert_fits(&at);
                    let screen = Rect::from_min_size(Pos2::ZERO, size);
                    let boxes = window.fills.iter().filter(|(_, fill)| *fill == window.t.layer);
                    let popover = boxes.map(|(rect, _)| *rect).next_back().expect("its background");
                    assert!(screen.contains_rect(popover) && !popover.intersects(button), "{at}: {popover:?}");
                }
            }
        }
    }
}
