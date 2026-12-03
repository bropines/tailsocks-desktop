//! Draws what a tile shows under its texts, see [`Extra`]. It only paints:
//! the tile itself handles clicks.

use eframe::egui::text::LayoutJob;
use eframe::egui::{Color32, CornerRadius, FontId, Id, Painter, Rect, Stroke, TextStyle, Ui, Vec2, pos2, vec2};

use crate::design::{Icon, Tokens, Tone, motion, parts};
use crate::home::info::{Dot, Extra, Line};
use crate::i18n::I18n;

/// The height of one line, the space above the lines, and the side margin.
pub(super) const LINE: f32 = 18.0;
const ABOVE: f32 = 2.0;
const SIDE: f32 = 12.0;
/// Of the bar of a progress.
const BAR: f32 = 6.0;
/// Of the small map, and of its dots.
const MAP: f32 = 72.0;
const DOT: f32 = 3.0;

/// The room that it takes at the bottom of the tile, with the space under it.
pub(super) fn height(extra: &Extra) -> f32 {
    let bottom = 10.0;
    match extra {
        Extra::None => 0.0,
        Extra::Lines(lines) if lines.is_empty() => 0.0,
        Extra::Lines(lines) => ABOVE + LINE * lines.len() as f32 + bottom,
        Extra::Progress(..) => ABOVE + BAR + 4.0 + LINE + bottom,
        Extra::Dots(_) => MAP + bottom,
    }
}

/// What a line's button copies, and what was copied last.
pub(super) struct Copy<'a> {
    pub i18n: &'a I18n,
    pub copied: Option<&'a str>,
    /// Buttons are drawn, and not only their places.
    pub enabled: bool,
}

/// Paints it in `rect`, which [`height`] has given room. `id` is the tile's.
/// Returns what a button of a line copies, if it was clicked.
pub(super) fn paint(ui: &Ui, t: &Tokens, id: Id, extra: &Extra, rect: Rect, copy: &Copy) -> Option<String> {
    let mut clicked = None;
    let inside = rect.shrink2(vec2(SIDE, 0.0));
    let painter = ui.painter();
    match extra {
        Extra::None => {}
        Extra::Lines(lines) => {
            for (n, line) in lines.iter().enumerate() {
                let top = inside.top() + ABOVE + n as f32 * LINE;
                let row = Rect::from_min_size(pos2(inside.left(), top), vec2(inside.width(), LINE));
                // A new line fades in.
                let shown = motion::appear(ui.ctx(), id.with(("line", &line.key)));
                let mut row = row;
                if !line.copy.is_empty() && copy.enabled {
                    let place = Rect::from_min_size(pos2(row.right() - LINE - 2.0, row.top()), vec2(LINE + 2.0, LINE));
                    row.max.x = place.left() - 4.0;
                    let (icon, name) = if copy.copied == Some(line.copy.as_str()) {
                        (Icon::Check, copy.i18n.t("accounts-copied"))
                    } else {
                        (Icon::Copy, copy.i18n.tf("home-info-copy", &[("name", line.copy.as_str().into())]))
                    };
                    let button = parts::icon_button_at(ui, t, place, id.with(("copy", &line.key)), (icon, &name), true);
                    if button.clicked() {
                        clicked = Some(line.copy.clone());
                    }
                }
                paint_line(ui, t, line, row, shown);
            }
        }
        Extra::Progress(part, line) => {
            let bar = Rect::from_min_size(pos2(inside.left(), inside.top() + ABOVE), vec2(inside.width(), BAR));
            let part = if motion::reduced() {
                *part
            } else {
                ui.ctx().animate_value_with_time(id.with("progress"), *part, motion::USUAL)
            };
            let radius = CornerRadius::same((BAR / 2.0) as u8);
            painter.rect_filled(bar, radius, t.stroke);
            let done = Rect::from_min_size(bar.min, vec2(bar.width() * part.clamp(0.0, 1.0), BAR));
            painter.rect_filled(done, radius, t.accent);
            let row = Rect::from_min_size(pos2(inside.left(), bar.bottom() + 4.0), vec2(inside.width(), LINE));
            paint_line(ui, t, line, row, 1.0);
        }
        Extra::Dots(dots) => paint_map(painter, t, dots, Rect::from_min_size(inside.min, vec2(inside.width(), MAP))),
    }
    clicked
}

fn faded(color: Color32, shown: f32) -> Color32 {
    color.gamma_multiply(shown.clamp(0.0, 1.0))
}

/// A dot, the text, and the tag at the right, each cut to its room.
fn paint_line(ui: &Ui, t: &Tokens, line: &Line, row: Rect, shown: f32) {
    let painter = ui.painter();
    let font = TextStyle::Small.resolve(ui.style());
    let mut left = row.left();
    if let Some(os) = line.os {
        // The system is the shape and the state is the colour.
        let color = if line.tone == Tone::Plain { t.weak } else { t.tone(line.tone) };
        let side = row.height().min(14.0);
        os.paint(
            painter,
            Rect::from_center_size(pos2(left + side / 2.0, row.center().y), Vec2::splat(side)),
            faded(color, shown),
        );
        left += side + 4.0;
    } else if line.tone != Tone::Plain {
        let centre = pos2(left + 4.0, row.center().y);
        if line.tone == Tone::Unknown {
            painter.circle_stroke(centre, 3.5, Stroke::new(1.0, faded(t.weak, shown)));
        } else {
            painter.circle_filled(centre, 3.5, faded(t.tone(line.tone), shown));
        }
        left += 14.0;
    }
    let width = (row.right() - left).max(0.0);
    let tag =
        (!line.tag.is_empty()).then(|| one_line(painter, &line.tag, font.clone(), faded(t.weak, shown), width * 0.5));
    let tag_width = tag.as_ref().map_or(0.0, |tag| tag.size().x + 8.0);
    let text = one_line(painter, &line.text, font, faded(t.text, shown), (width - tag_width).max(0.0));
    let y = row.center().y - text.size().y / 2.0;
    painter.galley(pos2(left, y), text, t.text);
    if let Some(tag) = tag {
        painter.galley(pos2(row.right() - tag.size().x, y), tag, t.weak);
    }
}

fn one_line(
    painter: &Painter,
    text: &str,
    font: FontId,
    color: Color32,
    width: f32,
) -> std::sync::Arc<eframe::egui::Galley> {
    let clean = text.replace(|c: char| c.is_control(), " ");
    parts::lines(painter, LayoutJob::simple(clean, font, color, width), width, 1)
}

/// The devices around this one, as dots in a flat ellipse.
fn paint_map(painter: &Painter, t: &Tokens, dots: &[Dot], rect: Rect) {
    let centre = rect.center();
    let (rx, ry) = ((rect.width() / 2.0 - 8.0).max(4.0), (rect.height() / 2.0 - 6.0).max(4.0));
    let place = |dot: &Dot| pos2(centre.x + dot.x * rx, centre.y + dot.y * ry);
    // Lines from this device to the others online, under the dots.
    let line = Stroke::new(1.0, t.stroke);
    for dot in dots.iter().skip(1).filter(|dot| dot.tone != Tone::Idle) {
        painter.line_segment([centre, place(dot)], line);
    }
    for (n, dot) in dots.iter().enumerate() {
        let radius = if dot.big { DOT * 1.8 } else { DOT };
        painter.circle_filled(place(dot), radius, t.tone(dot.tone));
        if n == 0 {
            // This device has a ring.
            painter.circle_stroke(place(dot), radius + 3.0, Stroke::new(1.5, t.accent));
        }
    }
}
