//! The graph, the strips of the ways and the bar of the history. Nothing here
//! moves by itself or asks for a frame. What is not known is hatched, so it
//! looks unlike a zero also without colours. A screen reader gets each drawing
//! as one text with all that it says.

use eframe::egui::{
    Color32, CornerRadius, Painter, Pos2, Rect, Role, Sense, Stroke, StrokeKind, Ui, WidgetInfo, pos2, vec2,
};

use super::series::{Speed, WINDOW};
use super::timeline::{Kind, Stretch};
use crate::design::Tokens;

pub type Piece = (i64, i64, Option<Speed>);

const GRAPH: f32 = 110.0;
const BAR: f32 = 24.0;
/// Between the lines of what is not known.
const HATCH: f32 = 6.0;
/// What is shorter than a point is still there.
const THIN: f32 = 2.0;

fn hatch(painter: &Painter, t: &Tokens, rect: Rect) {
    let painter = painter.with_clip_rect(rect.intersect(painter.clip_rect()));
    let stroke = Stroke::new(1.0, t.weak.gamma_multiply(0.5));
    // All of them belong to one pattern, also in two pieces side by side.
    let mut x = ((rect.left() - rect.height()) / HATCH).floor() * HATCH;
    while x < rect.right() {
        painter.line_segment([pos2(x, rect.bottom()), pos2(x + rect.height(), rect.top())], stroke);
        x += HATCH;
    }
}

/// A frame that a screen reader calls `name`. Returns what is inside of it.
fn frame(ui: &mut Ui, t: &Tokens, height: f32, name: &str) -> (Painter, Rect) {
    let (rect, response) = ui.allocate_exact_size(vec2(ui.available_width(), height), Sense::hover());
    response.widget_info(|| WidgetInfo::labeled(Role::Image, true, name));
    frame_at(&ui.painter_at(rect), t, rect)
}

fn frame_at(painter: &Painter, t: &Tokens, rect: Rect) -> (Painter, Rect) {
    let round = CornerRadius::same(t.radius.min(4));
    painter.rect(rect, round, t.inner, Stroke::new(1.0, t.stroke), StrokeKind::Inside);
    let inside = rect.shrink(1.0);
    (painter.with_clip_rect(inside.intersect(painter.clip_rect())), inside)
}

/// Where a time is from left to right.
fn across(rect: Rect, start: i64, length: i64, at: i64) -> f32 {
    rect.left() + rect.width() * ((at - start) as f64 / length.max(1) as f64) as f32
}

/// Where a time is, with at least [`THIN`] for all of it.
fn part(rect: Rect, (start, length): (i64, i64), (from, to): (i64, i64)) -> Rect {
    let (left, right) = (across(rect, start, length, from), across(rect, start, length, to));
    let left = left.min(rect.right() - THIN);
    Rect::from_min_max(pos2(left, rect.top()), pos2(right.max(left + THIN), rect.bottom()))
}

/// Each speed is an average, so it is level for the time that it is about. What
/// was received is filled, and what was sent is a line.
pub fn graph(ui: &mut Ui, t: &Tokens, speeds: (&[Piece], f64), name: &str) {
    paint_graph(frame(ui, t, GRAPH, name), t, speeds);
}

/// The same as a part of a tile, which says everything itself.
pub fn small_graph(painter: &Painter, t: &Tokens, rect: Rect, speeds: (&[Piece], f64)) {
    paint_graph(frame_at(painter, t, rect), t, speeds);
}

fn paint_graph((painter, rect): (Painter, Rect), t: &Tokens, (pieces, top): (&[Piece], f64)) {
    let Some(start) = pieces.first().map(|(from, ..)| *from) else { return };
    let at = |speed: f64| {
        let share = (speed / top.max(1.0)).clamp(0.0, 1.0) as f32;
        rect.bottom() - 1.0 - share * (rect.height() - 4.0)
    };
    let line = Stroke::new(2.0, t.text);
    let mut before: Option<Pos2> = None;
    for (from, to, speed) in pieces {
        let place = part(rect, (start, WINDOW), (*from, *to));
        let Some(speed) = speed else {
            hatch(&painter, t, place);
            before = None;
            continue;
        };
        painter.rect_filled(place.with_min_y(at(speed.rx)), 0.0, t.accent.gamma_multiply(0.55));
        let (left, right) = (pos2(place.left(), at(speed.tx)), pos2(place.right(), at(speed.tx)));
        if let Some(before) = before {
            painter.line_segment([before, left], line);
        }
        painter.line_segment([left, right], line);
        before = Some(right);
    }
}

/// When something took one way, next to what the row says about it. It has
/// nothing of its own for a screen reader.
pub fn strip(ui: &mut Ui, t: &Tokens, pieces: &[Piece], used: impl Fn(&Speed) -> bool) {
    let (rect, _) = ui.allocate_exact_size(vec2(ui.available_width(), 10.0), Sense::empty());
    let painter = ui.painter_at(rect);
    let Some(start) = pieces.first().map(|(from, ..)| *from) else { return };
    painter.hline(rect.x_range(), rect.bottom() - 0.5, Stroke::new(1.0, t.stroke));
    for (from, to, speed) in pieces {
        let place = part(rect, (start, WINDOW), (*from, *to));
        match speed {
            Some(speed) if used(speed) => _ = painter.rect_filled(place, 0.0, t.accent),
            Some(_) => {}
            None => hatch(&painter, t, place),
        }
    }
}

/// How high each kind is: the better, the higher. So it does not need colours.
fn look(t: &Tokens, kind: Kind) -> Option<(f32, Color32)> {
    let height = match kind {
        Kind::Connected => 1.0,
        Kind::Trouble | Kind::NoNetwork | Kind::Blocked => 0.6,
        Kind::Connecting | Kind::NeedsYou | Kind::Failed => 0.35,
        Kind::Disconnected | Kind::Stopped => 0.1,
        Kind::Unknown => return None,
    };
    Some((height, t.tone(kind.tone())))
}

pub fn bar(ui: &mut Ui, t: &Tokens, stretches: &[Stretch], name: &str) {
    paint_bar(frame(ui, t, BAR, name), t, stretches);
}

/// See [`small_graph`].
pub fn small_bar(painter: &Painter, t: &Tokens, rect: Rect, stretches: &[Stretch]) {
    paint_bar(frame_at(painter, t, rect), t, stretches);
}

fn paint_bar((painter, rect): (Painter, Rect), t: &Tokens, stretches: &[Stretch]) {
    let (Some(first), Some(last)) = (stretches.first(), stretches.last()) else { return };
    let time = (first.from, last.to - first.from);
    // What is short is drawn last, or its neighbours would hide it.
    let (short, long): (Vec<&Stretch>, Vec<&Stretch>) =
        stretches.iter().partition(|s| part(rect, time, (s.from, s.to)).width() <= THIN + 0.01);
    for stretch in long.into_iter().chain(short) {
        let place = part(rect, time, (stretch.from, stretch.to));
        painter.rect_filled(place, 0.0, t.inner);
        match look(t, stretch.kind) {
            Some((height, color)) => {
                let top = place.bottom() - height * place.height();
                painter.rect_filled(place.with_min_y(top), 0.0, color);
            }
            None => hatch(&painter, t, place),
        }
    }
}
