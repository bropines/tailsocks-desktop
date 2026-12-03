//! The categories as the source list of System Settings: a row of 30 points
//! for each, its icon white on a small rounded square, and the open one with
//! the fill of a selection. Only on macOS, and only next to the page of the
//! open category. The state of a category is not in the list then: the page
//! has it.

use eframe::egui::text::LayoutJob;
use eframe::egui::{Color32, CornerRadius, Rect, Response, Role, Sense, TextStyle, Ui, Vec2, WidgetInfo, pos2, vec2};
use pinus_egui_kit::style::{color32, from_color32};
use pinus_egui_kit::theme::Color;

use crate::design::parts;
use crate::design::{Icon, Tokens, Tone, motion};

/// The height of a row.
pub const ROW: f32 = 30.0;
/// The coloured square, and how round it is.
const SQUARE: f32 = 22.0;
const SQUARE_RADIUS: u8 = 7;
/// The icon in it.
const GLYPH: f32 = 14.0;
const PAD: f32 = 8.0;
const GAP: f32 = 8.0;
/// A white icon on its square is at least this clear. The most that is asked
/// is 3.
const CLEAR: f32 = 3.2;
/// The least that a white icon needs on its square.
#[cfg(test)]
const LEAST_CONTRAST: f32 = 3.0;

/// Where the colour of a square comes from.
#[derive(Clone, Copy)]
enum Swatch {
    /// The accent of the system.
    Accent,
    /// The colour of a state.
    Tone(Tone),
    Rgb(u32),
}

/// By the title of the category. A category that is not here is grey.
const SQUARES: &[(&str, Swatch)] = &[
    ("settings-look", Swatch::Rgb(0x5856d6)),
    ("settings-account", Swatch::Accent),
    ("settings-connection", Swatch::Rgb(0x32ade6)),
    ("offers-title", Swatch::Rgb(0x34c759)),
    ("settings-protection", Swatch::Tone(Tone::Good)),
    ("settings-proxies", Swatch::Tone(Tone::Warn)),
    ("settings-dns", Swatch::Rgb(0x30b0c7)),
    ("settings-bypass", Swatch::Tone(Tone::Bad)),
    ("lock-title", Swatch::Rgb(0x8e8e93)),
    ("managed-title", Swatch::Rgb(0x5e5ce6)),
    ("settings-background", Swatch::Rgb(0x30d158)),
    ("sysi-title", Swatch::Rgb(0x8e8e93)),
    ("settings-updates", Swatch::Rgb(0x0a84ff)),
    ("backup-title", Swatch::Rgb(0x64d2ff)),
    ("settings-diagnostics", Swatch::Rgb(0xff9f0a)),
    ("exp-title", Swatch::Rgb(0xaf52de)),
    ("admin-title", Swatch::Rgb(0xff6482)),
    ("agents-title", Swatch::Rgb(0xff2d55)),
    ("settings-tun", Swatch::Accent),
];

const GREY: Swatch = Swatch::Rgb(0x8e8e93);

/// Whether the category has a colour of its own.
#[cfg(test)]
fn is_listed(title: &str) -> bool {
    SQUARES.iter().any(|(listed, _)| *listed == title)
}

fn rgb(rgb: u32) -> Color {
    Color::rgb((rgb >> 16) as u8, (rgb >> 8) as u8, rgb as u8)
}

/// The colour, or the first darker one on which a white icon is clear.
fn deep(color: Color) -> Color {
    let white = |fill: Color| fill.contrast(Color::WHITE);
    let mut darker = (0..=100).map(|step| color.lerp(Color::BLACK, step as f32 / 100.0));
    darker.find(|fill| white(*fill) >= CLEAR).unwrap_or(Color::BLACK)
}

/// The fill of the square of this category in these tokens.
pub fn square(t: &Tokens, title: &str) -> Color32 {
    let swatch = SQUARES.iter().find(|(listed, _)| *listed == title).map_or(GREY, |(_, swatch)| *swatch);
    let color = match swatch {
        Swatch::Accent => from_color32(t.accent),
        Swatch::Tone(tone) => from_color32(t.tone(tone)),
        Swatch::Rgb(value) => rgb(value),
    };
    color32(deep(color.with_alpha(255)))
}

/// A row for the category with this title (the message), named `name`. Returns
/// its response.
pub fn row(ui: &mut Ui, t: &Tokens, (title, icon, name): (&str, Icon, &str), open: bool) -> Response {
    let (_, rect) = ui.allocate_space(vec2(ui.available_width(), ROW));
    let id = ui.make_persistent_id(("category", title));
    let response = ui.interact(rect, id, Sense::click());
    response.widget_info(|| WidgetInfo::labeled(Role::Button, ui.is_enabled(), name));
    ui.ctx().accesskit_node_builder(id, |node| node.set_selected(open));
    if response.gained_focus() {
        response.scroll_to_me(None);
    }

    let (hover, selected) = (motion::hover(ui.ctx(), id, response.hovered()), motion::toggle(ui.ctx(), id, open));
    let painter = ui.painter();
    let round = CornerRadius::same(8);
    if hover > 0.0 && selected < 1.0 {
        painter.rect_filled(rect, round, t.text.gamma_multiply(0.06 * hover * (1.0 - selected)));
    }
    if selected > 0.0 {
        painter.rect_filled(rect, round, t.selected.gamma_multiply(selected));
    }
    let square_at =
        Rect::from_center_size(pos2(rect.left() + PAD + SQUARE / 2.0, rect.center().y), Vec2::splat(SQUARE));
    painter.rect_filled(square_at, CornerRadius::same(SQUARE_RADIUS), square(t, title));
    icon.paint(painter, Rect::from_center_size(square_at.center(), Vec2::splat(GLYPH)), Color32::WHITE);

    let color = motion::mix(t.text, t.on_selected, selected);
    let font = TextStyle::Body.resolve(ui.style());
    let left = square_at.right() + GAP;
    let job = LayoutJob::simple_singleline(name.replace(|c: char| c.is_control(), " "), font, color);
    let galley = parts::lines(ui.painter(), job, (rect.right() - PAD - left).max(1.0), 1);
    let painter = ui.painter();
    painter.galley(pos2(left, rect.center().y - galley.size().y / 2.0), galley, color);
    if response.has_focus() {
        parts::focus_ring(painter, t, rect, 8);
    }
    response
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;

    use super::super::table;
    use super::*;

    #[test]
    fn every_category_has_a_square_that_a_white_icon_can_be_seen_on() {
        let mut checked = 0;
        for dark in [false, true] {
            let t = Tokens::new(&Preset::Mac.theme(dark));
            for category in table::all() {
                assert!(is_listed(category.title), "{} has no colour", category.title);
                let contrast = from_color32(square(&t, category.title)).contrast(Color::WHITE);
                assert!(contrast >= LEAST_CONTRAST, "{} (dark: {dark}): {contrast}", category.title);
                checked += 1;
            }
            let other = square(&t, "no such category");
            assert!(from_color32(other).contrast(Color::WHITE) >= LEAST_CONTRAST, "also the grey");
        }
        assert!(checked >= 2 * 18, "CONTROL: they were all looked at");
        // The list has no category that is gone.
        assert!(SQUARES.iter().all(|(title, _)| table::all().any(|category| category.title == *title)));
    }
}
