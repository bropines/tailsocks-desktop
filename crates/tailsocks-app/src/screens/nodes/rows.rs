//! Lists that only draw the rows that can be seen.

use std::cell::RefCell;
use std::ops::Range;

use eframe::egui::{
    self, Align, Color32, CornerRadius, Id, Label, Layout, Painter, Rect, Response, Role, Sense, Stroke, StrokeKind,
    Ui, UiBuilder, WidgetInfo, vec2,
};

use crate::design::layout::{self, Class};
use crate::design::{Icon, Tokens, Tone, motion, parts};

/// One line with a button. Without a fraction, so that the sum of many is
/// exact.
fn row_height(ui: &Ui, t: &Tokens) -> f32 {
    let line = ui.text_style_height(&egui::TextStyle::Body).max(t.control).max(24.0);
    (line + if t.is_mac() { 8.0 } else { 12.0 }).ceil()
}

/// Where a row is in its list, for the corners.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Place {
    first: bool,
    last: bool,
}

/// Which of `count` rows are between `min` and `max`, and one more at each
/// end: the Tab key only finds what is drawn. `top` is where the first one
/// begins, and `pitch` how far apart they begin.
fn visible(min: f32, max: f32, top: f32, pitch: f32, count: usize) -> Range<usize> {
    // Above the first row, this is 0.
    let row = |y: f32| ((y - top) / pitch).floor() as usize;
    let first = row(min).saturating_sub(1).min(count);
    first..row(max).saturating_add(2).clamp(first, count)
}

/// A list that only draws the rows that can be seen. The page around it
/// scrolls, so this takes the space of all of them.
pub fn rows(ui: &mut Ui, t: &Tokens, count: usize, mut draw: impl FnMut(&mut Ui, usize, Place)) {
    ui.scope(|ui| {
        // On Windows each row is a card, and elsewhere all are in one group.
        let gap = if t.is_fluent() { 4.0 } else { 0.0 };
        ui.spacing_mut().item_spacing.y = gap;
        // Otherwise a click on a text would not be one on its row.
        ui.style_mut().interaction.selectable_labels = false;
        let pitch = row_height(ui, t) + gap;
        let (clip, top) = (ui.clip_rect(), ui.cursor().top());
        let shown = visible(clip.top(), clip.bottom(), top, pitch, count);
        ui.add_space(shown.start as f32 * pitch);
        for n in shown.clone() {
            draw(ui, n, Place { first: n == 0, last: n + 1 == count });
        }
        ui.add_space((count - shown.end) as f32 * pitch);
    });
}

/// One row of [`rows`]: `right` is at its end, `left` gets the rest. With a
/// `name` for a screen reader the row itself is a button. Otherwise it only
/// makes what is inside easier to click, and the keyboard finds only that.
///
/// The IDs inside come from `id` and not from the place in the list: an open
/// menu or a click must not move to another device when the order changes.
pub fn row(
    ui: &mut Ui,
    t: &Tokens,
    (id, place): (Id, Place),
    name: Option<&str>,
    right: impl FnOnce(&mut Ui),
    left: impl FnOnce(&mut Ui),
) -> Response {
    let (_, rect) = ui.allocate_space(vec2(ui.available_width(), row_height(ui, t)));
    let sense = if name.is_some() { Sense::click() } else { Sense::CLICK };
    let response = ui.interact(rect, id.with("row"), sense);
    if let Some(name) = name {
        response.widget_info(|| WidgetInfo::labeled(Role::Button, ui.is_enabled(), name));
        if response.gained_focus() {
            response.scroll_to_me(None);
        }
    }
    let hovered = ui.is_enabled() && response.contains_pointer();
    let fill = motion::mix(t.card, t.hover, motion::hover(ui.ctx(), id.with("row"), hovered));
    paint_row(ui.painter(), t, rect, place, fill);
    if response.has_focus() {
        parts::focus_ring(ui.painter(), t, rect.shrink(4.0), t.radius);
    }
    let inside = rect.shrink2(vec2(if t.is_mac() { 12.0 } else { 16.0 }, 4.0));
    let layout = Layout::right_to_left(Align::Center);
    // Not a scope: that would move the next row up to the end of `inside`.
    let mut ui = ui.new_child(UiBuilder::new().scope_id(id).max_rect(inside).layout(layout));
    right(&mut ui);
    ui.with_layout(Layout::left_to_right(Align::Center), left);
    response
}

/// Where the text of a flat row begins: after the padding and the icon.
const FLAT_TEXT: f32 = 12.0 + 20.0 + 8.0;

/// A row of a list that has a pane of details next to it: no frame, and the
/// chosen one has the fill of the pointer (and a bar of the accent at its
/// start, except on macOS). A thin line below each but the last one begins
/// where the text does. The rest is as in [`row`].
pub fn flat_row(
    ui: &mut Ui,
    t: &Tokens,
    (id, chosen, place): (Id, bool, Place),
    name: Option<&str>,
    right: impl FnOnce(&mut Ui),
    left: impl FnOnce(&mut Ui),
) -> Response {
    let (_, rect) = ui.allocate_space(vec2(ui.available_width(), row_height(ui, t)));
    let response = ui.interact(rect, id.with("row"), Sense::click());
    if let Some(name) = name {
        response.widget_info(|| WidgetInfo::labeled(Role::Button, ui.is_enabled(), name));
        ui.ctx().accesskit_node_builder(response.id, |node| node.set_selected(chosen));
        if response.gained_focus() {
            response.scroll_to_me(None);
        }
    }
    let hovered = ui.is_enabled() && response.contains_pointer();
    let hover = motion::hover(ui.ctx(), id.with("row"), hovered);
    let fill = if chosen { t.hover } else { motion::mix(Color32::TRANSPARENT, t.hover, hover) };
    let painter = ui.painter();
    let round = CornerRadius::same(t.radius);
    let own = rect.shrink2(vec2(0.0, 1.0));
    painter.rect_filled(own, round, fill);
    if !place.last && !chosen && !hovered {
        let line = Stroke::new(1.0, t.stroke);
        painter.hline(rect.left() + FLAT_TEXT..=rect.right() - 8.0, rect.bottom() - 0.5, line);
    }
    if chosen && !t.is_mac() {
        let bar = Rect::from_min_size(own.left_top() + vec2(2.0, 6.0), vec2(3.0, own.height() - 12.0));
        painter.rect_filled(bar, CornerRadius::same(2), t.accent);
    }
    if response.has_focus() {
        parts::focus_ring(painter, t, own.shrink(1.0), t.radius);
    }
    let inside = own.shrink2(vec2(12.0, 3.0));
    let layout = Layout::right_to_left(Align::Center);
    let mut ui = ui.new_child(UiBuilder::new().scope_id(id).max_rect(inside).layout(layout));
    right(&mut ui);
    ui.with_layout(Layout::left_to_right(Align::Center), left);
    response
}

/// The mark of a state, without its text: a dot, a ring or an icon, as the
/// marks of [`parts::status`]. The state is also the name of the row.
pub fn mark(ui: &mut Ui, t: &Tokens, tone: Tone) {
    let (_, rect) = ui.allocate_space(vec2(16.0, 16.0));
    let (painter, color, center) = (ui.painter(), t.tone(tone), rect.center());
    let icon = match tone {
        Tone::Plain => return,
        Tone::Good => {
            painter.circle_filled(center, 4.0, color);
            return;
        }
        Tone::Idle | Tone::Busy => {
            painter.circle_stroke(center, 3.5, Stroke::new(2.0, color));
            return;
        }
        Tone::Info => Icon::Info,
        Tone::Warn => Icon::Warning,
        Tone::Bad => Icon::Bad,
        Tone::Unknown => Icon::Unknown,
    };
    icon.paint(painter, rect, color);
}

/// Like [`rows`], but in two columns from [`crate::design::layout::Class::Wide`]
/// up, when `cut` is where the second one begins. Each column is a list of its
/// own with its own corners, and they do not have to be as high as each other,
/// because a group in one can be opened. `draw` gets the number in the whole.
pub fn columns_of(ui: &mut Ui, t: &Tokens, count: usize, cut: usize, draw: impl FnMut(&mut Ui, usize, Place)) {
    let two = Class::of_ui(ui) >= Class::Wide && cut > 0 && cut < count;
    if !two {
        return rows(ui, t, count, draw);
    }
    // The columns are drawn one after the other, but both closures exist now.
    let draw = RefCell::new(draw);
    let part = |from: usize, to: usize| {
        let draw = &draw;
        move |ui: &mut Ui| rows(ui, t, to - from, |ui, n, place| (draw.borrow_mut())(ui, from + n, place))
    };
    layout::two(ui, layout::GAP, part(0, cut), part(cut, count));
}

fn paint_row(painter: &Painter, t: &Tokens, rect: Rect, place: Place, fill: Color32) {
    let (mut frame, stroke, radius) = (rect, Stroke::new(1.0, t.stroke), t.card_radius);
    if !t.is_fluent() {
        // One frame around the whole group. Each row only shows its own part.
        let more = 2.0 * f32::from(radius);
        frame.min.y -= if place.first { 0.0 } else { more };
        frame.max.y += if place.last { 0.0 } else { more };
    }
    let own = painter.with_clip_rect(rect);
    own.rect(frame, CornerRadius::same(radius), fill, stroke, StrokeKind::Inside);
    if !t.is_fluent() && !place.last {
        own.hline(rect.x_range(), rect.bottom() - 0.5, stroke);
    }
}

pub fn line(ui: &mut Ui, text: impl Into<egui::WidgetText>) {
    // The row shows everything in its own tooltip.
    ui.add(Label::new(text).truncate().selectable(false).show_tooltip_when_elided(false));
}

/// Everything that is not empty.
pub fn join(texts: &[String]) -> String {
    let texts: Vec<&str> = texts.iter().map(String::as_str).filter(|text| !text.is_empty()).collect();
    texts.join(" · ")
}

#[cfg(test)]
mod tests {
    use super::super::testing::{Window, account};
    use super::*;

    #[test]
    fn only_the_rows_around_the_visible_part_are_drawn() {
        assert_eq!(visible(0.0, 100.0, 40.0, 10.0, 1000), 0..8);
        assert_eq!(visible(0.0, 100.0, -5000.0, 10.0, 1000), 499..512);
        assert_eq!(visible(0.0, 100.0, -9950.0, 10.0, 1000), 994..1000, "the end");
        assert_eq!(visible(0.0, 100.0, -20000.0, 10.0, 1000), 1000..1000, "it is above");
        assert_eq!(visible(0.0, 100.0, 500.0, 10.0, 1000), 0..2, "it is below");
        assert_eq!(visible(0.0, 100.0, 0.0, 10.0, 0), 0..0);
        assert_eq!(visible(f32::NEG_INFINITY, f32::INFINITY, 0.0, 10.0, 1000), 0..1000);
    }

    #[test]
    fn a_long_list_takes_the_space_of_all_its_rows() {
        let (mut window, mut heights) = (Window::new(vec![account(0)]), Vec::new());
        let (mut first, mut drawn) = (usize::MAX, 0);
        let mut offset = 0.0;
        for _ in 0..2 {
            window.settle(&mut |ui, cx| {
                let t = Tokens::new(cx.theme);
                (first, drawn) = (usize::MAX, 0);
                let area = egui::ScrollArea::vertical().auto_shrink(false).vertical_scroll_offset(offset);
                let area = area.show(ui, |ui| {
                    rows(ui, &t, 2000, |ui, n, place| {
                        (first, drawn) = (first.min(n), drawn + 1);
                        assert_eq!(place, Place { first: n == 0, last: n == 1999 });
                        row(ui, &t, (Id::unique(("a row", n)), place), None, |_| {}, |ui| line(ui, n.to_string()));
                    });
                });
                heights.push(area.content_size.y);
                assert!((3..30).contains(&drawn), "{drawn} rows");
            });
            offset = heights[0] / 2.0;
        }
        assert!((990..1010).contains(&first), "half way down it begins with {first}");
        assert!(heights[0] > 2000.0 * 30.0 && heights.iter().all(|height| *height == heights[0]), "{heights:?}");
    }
}
