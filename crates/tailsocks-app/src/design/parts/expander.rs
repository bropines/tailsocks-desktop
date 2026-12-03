//! Content that opens and closes. Windows has an Expander for it: a card
//! whose header row has a chevron that turns over, and the content inside the
//! same card below a divider. Other looks keep the header of egui.

use eframe::egui::{
    Align2, CollapsingHeader, CornerRadius, Frame, Margin, Pos2, Response, Role, Sense, Shape, Stroke, TextStyle, Ui,
    WidgetInfo, pos2, vec2,
};

use super::super::{Tokens, motion};

/// The height of the header row, and the room at its sides.
const HEADER: f32 = 48.0;
const SIDE: f32 = 16.0;

/// The three points of the chevron round `center`, `size` wide. `turn` is 0
/// when it points down and 1 when it points up, and in between while the
/// expander opens: it turns half a round.
pub fn chevron(center: Pos2, size: f32, turn: f32) -> [Pos2; 3] {
    let angle = turn.clamp(0.0, 1.0) * std::f32::consts::PI;
    let (sin, cos) = angle.sin_cos();
    let half = size / 2.0;
    [(-half, -half / 2.0), (0.0, half / 2.0), (half, -half / 2.0)].map(|(x, y)| {
        // Down is +y on a screen, and a turn is clockwise.
        pos2(center.x + x * cos - y * sin, center.y + x * sin + y * cos)
    })
}

/// A header with `title` that shows or hides what `content` draws. `open`
/// says it is open now, or leaves it as the user left it. Returns what
/// `content` returned if it was drawn.
pub fn expander<R>(
    ui: &mut Ui,
    t: &Tokens,
    title: &str,
    open: Option<bool>,
    content: impl FnOnce(&mut Ui) -> R,
) -> Option<R> {
    if !t.is_fluent() {
        return CollapsingHeader::new(title).open(open).show(ui, content).body_returned;
    }
    let id = ui.make_persistent_id(("expander", title));
    let ctx = ui.ctx().clone();
    let mut now = ctx.data_mut(|data| *data.get_temp_mut_or(id, false));
    if let Some(open) = open {
        now = open;
    }
    let feel = motion::feel(t);
    let turn = motion::toggle_with(&ctx, id, now, &feel);
    let f = &t.fluent;
    let frame = Frame::new()
        .fill(t.card)
        .stroke(Stroke::new(1.0, f.card_stroke))
        .corner_radius(CornerRadius::same(t.card_radius))
        .inner_margin(Margin::ZERO);
    let (returned, toggled) = frame
        .show(ui, |ui| {
            ui.set_width(ui.available_width());
            ui.spacing_mut().item_spacing.y = 0.0;
            let response = header(ui, t, title, now, turn);
            let mut returned = None;
            if now || turn > 0.0 {
                let line = ui.available_rect_before_wrap();
                ui.painter().hline(line.x_range(), line.top(), Stroke::new(1.0, f.divider));
                if now {
                    let inner = Margin::symmetric(SIDE as i8, 12);
                    returned = Some(Frame::new().inner_margin(inner).show(ui, content).inner);
                }
            }
            (returned, response.clicked())
        })
        .inner;
    if toggled {
        now = !now;
        ctx.request_repaint();
    }
    ctx.data_mut(|data| data.insert_temp(id, now));
    returned
}

fn header(ui: &mut Ui, t: &Tokens, title: &str, open: bool, turn: f32) -> Response {
    let width = ui.available_width();
    let (rect, response) = ui.allocate_exact_size(vec2(width, HEADER), Sense::click());
    response.widget_info(|| WidgetInfo::selected(Role::Button, ui.is_enabled(), open, title));
    let f = &t.fluent;
    let painter = ui.painter();
    if response.hovered() {
        let round = CornerRadius::same(t.card_radius.saturating_sub(1));
        painter.rect_filled(rect.shrink(1.0), round, f.subtle_hover);
    }
    let font = TextStyle::Body.resolve(ui.style());
    painter.text(pos2(rect.left() + SIDE, rect.center().y), Align2::LEFT_CENTER, title, font, f.text);
    let center = pos2(rect.right() - SIDE - 6.0, rect.center().y);
    let points = chevron(center, 10.0, turn);
    painter.add(Shape::line(points.to_vec(), Stroke::new(1.5, f.text_secondary)));
    if response.has_focus() {
        super::focus_ring(painter, t, rect, t.card_radius);
    }
    response
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_chevron_turns_half_a_round_about_its_middle() {
        let center = pos2(100.0, 50.0);
        let down = chevron(center, 10.0, 0.0);
        // Pointing down: the tip below the ends.
        assert!(down[1].y > down[0].y && down[1].y > down[2].y);
        let up = chevron(center, 10.0, 1.0);
        assert!(up[1].y < up[0].y && up[1].y < up[2].y, "pointing up at the end");
        // Half a round about the middle swaps the ends, and the tip.
        assert!((up[0].x - down[2].x).abs() < 1e-3 && (up[2].x - down[0].x).abs() < 1e-3);
        assert!((up[1].y - center.y + (down[1].y - center.y)).abs() < 1e-3, "the tip is on the other side");
        // Always the same size, and the middle of the three stays put.
        let width = |c: [Pos2; 3]| c[0].distance(c[2]);
        for turn in [0.0, 0.25, 0.5, 0.75, 1.0] {
            let c = chevron(center, 10.0, turn);
            assert!((width(c) - 10.0).abs() < 1e-3, "{turn}");
            let mid = pos2((c[0].x + c[2].x) / 2.0, (c[0].y + c[2].y) / 2.0);
            assert!(mid.distance(center) < 3.0, "{turn}: {mid:?}");
        }
        assert_eq!(chevron(center, 10.0, 9.0), up, "beyond the end is the end");
    }
}
