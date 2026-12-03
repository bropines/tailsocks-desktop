//! A message that only needs one line until it is opened.

use eframe::egui::text::{LayoutJob, TextFormat};
use eframe::egui::{
    CornerRadius, Frame, Galley, Id, Margin, Rect, Response, Role, Sense, Stroke, TextStyle, Ui, Vec2, WidgetInfo,
    pos2, vec2,
};

use super::{ICON_GAP, MARK, MARK_GAP, clean, focus_ring, lines, message_fill, paint_mark};
use crate::design::{Icon, Tokens, Tone, fonts, motion};

const PAD: f32 = 12.0;

/// What [`alert`] says in its line.
pub struct Alert<'a> {
    pub tone: Tone,
    /// Whose it is, or empty if that is clear.
    pub owner: &'a str,
    pub title: &'a str,
    /// That there are more, or empty.
    pub more: &'a str,
    /// For a screen reader, with what a click does.
    pub name: &'a str,
    pub open: bool,
}

/// A message that only needs one line, whatever is in its texts. A click opens
/// and closes its details below. The caller keeps whether it is open, and the
/// line itself cannot be hidden.
pub fn alert(ui: &mut Ui, t: &Tokens, id: Id, line: &Alert, details: impl FnOnce(&mut Ui)) -> Response {
    let line_color = if t.is_fluent() { t.fluent.card_stroke } else { t.stroke };
    let frame = Frame::new().fill(message_fill(t, line.tone)).stroke(Stroke::new(1.0, line_color));
    let inside = |ui: &mut Ui| {
        ui.set_width(ui.available_width());
        ui.spacing_mut().item_spacing.y = 0.0;
        let response = alert_line(ui, t, id, line);
        if line.open {
            let left = (PAD + MARK + ICON_GAP) as i8;
            let margin = Margin { left, right: PAD as i8, top: 2, bottom: PAD as i8 };
            Frame::new().inner_margin(margin).show(ui, |ui| {
                ui.set_width(ui.available_width());
                ui.spacing_mut().item_spacing.y = 6.0;
                details(ui);
            });
        }
        response
    };
    frame.corner_radius(CornerRadius::same(t.card_radius)).show(ui, inside).inner
}

fn alert_line(ui: &mut Ui, t: &Tokens, id: Id, line: &Alert) -> Response {
    let (_, rect) = ui.allocate_space(vec2(ui.available_width(), (t.control + 4.0).max(30.0)));
    let response = ui.interact(rect, id, Sense::click());
    response.widget_info(|| WidgetInfo::labeled(Role::Button, ui.is_enabled(), line.name));
    let hover = motion::hover(ui.ctx(), id, response.hovered());
    let painter = ui.painter();
    let square = |x: f32, size: f32| Rect::from_center_size(pos2(x, rect.center().y), Vec2::splat(size));
    let in_middle = |x: f32, galley: &Galley| pos2(x, rect.center().y - galley.size().y / 2.0);

    let arrow = square(rect.right() - PAD - MARK / 2.0, MARK);
    if hover > 0.0 {
        let back = t.text.gamma_multiply(0.08 * hover);
        painter.rect_filled(arrow.expand(4.0), CornerRadius::same(t.radius.min(8)), back);
    }
    let icon = if line.open { Icon::Up } else { Icon::Down };
    icon.paint(painter, arrow, t.text);
    let mut right = arrow.left() - MARK_GAP;
    if !line.more.is_empty() {
        let small = TextStyle::Small.resolve(ui.style());
        let job = LayoutJob::simple_singleline(clean(line.more), small, t.text);
        let more = lines(painter, job, (rect.width() / 3.0).max(1.0), 1);
        right -= more.size().x;
        painter.galley(in_middle(right, &more), more.clone(), t.text);
        right -= ICON_GAP;
    }

    let mark = square(rect.left() + PAD + MARK / 2.0, MARK);
    paint_mark(painter, t, mark, line.tone);
    let left = mark.right() + ICON_GAP;
    let body = TextStyle::Body.resolve(ui.style());
    let bold = fonts::semibold(ui.style(), body.size);
    let mut job = LayoutJob::default();
    if line.owner.is_empty() {
        job.append(&clean(line.title), 0.0, TextFormat::simple(bold, t.text));
    } else {
        job.append(&format!("{}: ", clean(line.owner)), 0.0, TextFormat::simple(bold, t.text));
        job.append(&clean(line.title), 0.0, TextFormat::simple(body, t.text));
    }
    let title = lines(painter, job, (right - left).max(1.0), 1);
    let cut = title.elided;
    painter.galley(in_middle(left, &title), title, t.text);
    if response.has_focus() {
        focus_ring(painter, t, rect.shrink(1.0), t.card_radius);
    }
    if cut { response.on_hover_text(line.name) } else { response }
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;

    use super::super::status_button;
    use super::super::testing::{SMALLEST, Window};
    use super::*;

    /// The text of a button is in its middle, and so is that of an alert. Long
    /// texts stay on one row, inside of the window.
    #[test]
    fn lines_stay_lines_and_texts_are_in_the_middle() {
        let long = "very long name\n".repeat(40);
        for (preset, text) in Preset::ALL.into_iter().flat_map(|p| [(p, "short"), (p, long.as_str())]) {
            let mut window = Window::new(preset, "en", SMALLEST);
            let mut rects = Vec::new();
            window.frame(vec![], |ui, t, _| {
                let line = Alert { tone: Tone::Bad, owner: text, title: text, more: "3 more", name: text, open: false };
                let row = alert(ui, t, Id::unique("alert"), &line, |_| panic!("it is closed"));
                assert!(row.rect.height() <= 40.0, "{preset:?}: {:?}", row.rect);
                rects = vec![row.rect];
                ui.horizontal_wrapped(|ui| {
                    ui.label("Others:");
                    rects.extend([Tone::Idle, Tone::Plain].map(|tone| status_button(ui, t, tone, text).rect));
                });
            });
            for rect in rects {
                let inside: Vec<_> = window.texts.iter().filter(|(_, text)| rect.contains(text.center())).collect();
                assert!(!inside.is_empty() && rect.right() <= 560.0, "{preset:?}: {rect:?}");
                for (_, text) in inside {
                    let off = (text.center().y - rect.center().y).abs();
                    let fits = rect.expand(0.5).contains_rect(*text);
                    assert!(off <= 1.0 && fits, "{preset:?}: {text:?} in {rect:?}");
                }
            }
        }
    }
}
