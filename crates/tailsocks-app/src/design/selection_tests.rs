//! Text and icons on an accent or selection fill can be read, in every look,
//! both themes and with accents that are light, dark and in between.
//!
//! egui draws a plain text in the one colour that the kit puts in
//! `override_text_color`, whatever the style of the widget says, so a text on
//! a fill needs a widget that is told to use its own colour.

use eframe::egui::{Color32, Context, Pos2, RawInput, Rect, Shape, Ui, vec2};
use pinus_egui_kit::style::from_color32;
use pinus_egui_kit::theme::{Color, Preset, SystemAccent};

use super::look::Look;
use super::parts::{self, segments};
use super::{Tokens, apply};

/// The accents of the system that were seen on real computers, and the
/// extremes.
const ACCENTS: [Option<u32>; 8] = [
    None,
    Some(0x4cc2ff), // Windows 11, dark theme, default blue
    Some(0x6ee39a), // a green one
    Some(0xffc600), // yellow
    Some(0x0078d4),
    Some(0x1f3a5f), // a dark one
    Some(0x101010),
    Some(0xf0f0f0),
];

/// The colour of the first glyph and the rect behind the text, which is the
/// smallest opaque fill that has the middle of the text.
fn text_on_fill(shapes: &[eframe::egui::epaint::ClippedShape], text: &str, back: Color32) -> (Color32, Color32) {
    fn walk(shape: &Shape, out: &mut Vec<(String, Rect, Color32)>, fills: &mut Vec<(Rect, Color32)>) {
        match shape {
            Shape::Vec(all) => all.iter().for_each(|shape| walk(shape, out, fills)),
            Shape::Text(t) => {
                let glyph = t.galley.rows.iter().find_map(|row| row.visuals.mesh.vertices.first()).map(|v| v.color);
                let color = glyph.filter(|c| *c != Color32::PLACEHOLDER).unwrap_or(t.fallback_color);
                out.push((t.galley.text().to_owned(), t.galley.rect.translate(t.pos.to_vec2()), color));
            }
            Shape::Rect(r) if r.fill.a() > 0 => fills.push((r.rect, r.fill)),
            _ => {}
        }
    }
    let (mut texts, mut fills) = (Vec::new(), Vec::new());
    shapes.iter().for_each(|s| walk(&s.shape, &mut texts, &mut fills));
    let (_, rect, color) = texts.iter().rfind(|(shown, ..)| shown == text).unwrap_or_else(|| panic!("no {text:?}"));
    // All that is behind the middle of the text, one over the other.
    let behind: Vec<_> = fills.iter().filter(|(r, _)| r.contains(rect.center())).collect();
    assert!(!behind.is_empty(), "nothing is behind {text:?}");
    let fill = behind.iter().fold(back, |under, (_, fill)| {
        // egui blends the values as they are, not in linear light.
        let [r, g, b, a] = fill.to_srgba_unmultiplied();
        let mix = |under: u8, over: u8| {
            (f32::from(under) * (1.0 - f32::from(a) / 255.0) + f32::from(over) * f32::from(a) / 255.0).round() as u8
        };
        Color32::from_rgb(mix(under.r(), r), mix(under.g(), g), mix(under.b(), b))
    });
    (*color, fill)
}

fn contrast(text: Color32, fill: Color32) -> f32 {
    from_color32(text).contrast(from_color32(fill))
}

fn setup(preset: Preset, dark: bool, accent: Option<u32>) -> (Context, Tokens) {
    let ctx = Context::default();
    let mut theme = preset.theme(dark);
    if let Some(rgb) = accent {
        let color = Color::rgb((rgb >> 16) as u8, (rgb >> 8) as u8, rgb as u8);
        theme.resolve_system_accent(Some(&SystemAccent::from_base(color)));
    }
    let t = Tokens::new(&apply(&ctx, theme, Look::default()));
    ctx.all_styles_mut(|style| style.animation_time = 0.0);
    (ctx, t)
}

/// The shapes of the second frame, so everything has settled.
fn draw(ctx: &Context, mut add: impl FnMut(&mut Ui)) -> Vec<eframe::egui::epaint::ClippedShape> {
    let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, vec2(600.0, 400.0)));
    let mut shapes = Vec::new();
    for _ in 0..2 {
        let mut out = ctx.run_ui(RawInput { screen_rect, ..RawInput::default() }, |ui| add(ui));
        out.textures_delta.clear(); // nothing is painted
        shapes = out.shapes;
    }
    shapes
}

fn each(check: impl Fn(&Context, &Tokens, &str)) {
    for (preset, dark, accent) in Preset::ALL
        .into_iter()
        .flat_map(|p| [true, false].map(move |dark| (p, dark)))
        .flat_map(|(p, dark)| ACCENTS.map(move |accent| (p, dark, accent)))
    {
        let (ctx, t) = setup(preset, dark, accent);
        let what = format!("{preset:?}, dark: {dark}, accent: {accent:x?}");
        check(&ctx, &t, &what);
    }
}

/// The chosen one of the segments, as "Theme" and the tint of the panels have.
#[test]
fn the_chosen_segment_can_be_read() {
    each(|ctx, t, what| {
        let all = vec![(0, "As system".to_owned()), (1, "Light".to_owned())];
        let shapes = draw(ctx, |ui| _ = segments(ui, t, 0, &all));
        let (text, fill) = text_on_fill(&shapes, "As system", t.layer);
        let got = contrast(text, fill);
        assert!(got >= 4.5, "{what}: {text:?} on {fill:?} is {got}");
    });
}

#[test]
fn the_text_of_a_button_with_the_accent_can_be_read() {
    each(|ctx, t, what| {
        let shapes = draw(ctx, |ui| _ = ui.add(parts::button(t, "Save", true)));
        let (text, fill) = text_on_fill(&shapes, "Save", t.layer);
        let got = contrast(text, fill);
        assert!(got >= 4.5, "{what}: {text:?} on {fill:?} is {got}");
    });
}

/// The chosen item of a list that drops down.
#[test]
fn the_chosen_item_of_a_list_can_be_read() {
    each(|ctx, t, what| {
        let shapes = draw(ctx, |ui| {
            parts::selectable(ui, t, true, "Chosen");
        });
        let (text, fill) = text_on_fill(&shapes, "Chosen", t.layer);
        let got = contrast(text, fill);
        let v = ctx.global_style().visuals.clone();
        assert!(
            got >= 4.5,
            "{what}: {text:?} on {fill:?} is {got}; selection {:?} {:?}; layer {:?} card {:?}",
            v.selection,
            v.widgets.inactive.weak_bg_fill,
            t.layer,
            t.card
        );
    });
}

/// What egui uses where nothing of ours draws: the text of a selection.
#[test]
fn the_selection_of_egui_can_be_read() {
    each(|ctx, t, what| {
        let visuals = ctx.global_style().visuals.clone();
        let [r, g, b, a] = visuals.selection.bg_fill.to_srgba_unmultiplied();
        let mix = |under: u8, over: u8| {
            (f32::from(under) * (1.0 - f32::from(a) / 255.0) + f32::from(over) * f32::from(a) / 255.0).round() as u8
        };
        for back in [t.layer, t.card] {
            let fill = Color32::from_rgb(mix(back.r(), r), mix(back.g(), g), mix(back.b(), b));
            let got = contrast(visuals.selection.stroke.color, fill);
            assert!(
                got >= 4.5,
                "{what}: {got}, {:?} on {:?} over {back:?}",
                visuals.selection.stroke.color,
                visuals.selection.bg_fill
            );
        }
    });
}

#[test]
fn the_mark_of_a_box_can_be_read() {
    each(|_, t, what| {
        for (hovered, pressed) in [(false, false), (true, false), (true, true)] {
            let (fill, _) = parts::sign_colors_for_test(t, hovered, pressed, 1.0);
            let got = contrast(parts::mark_color_for_test(t, fill), fill);
            assert!(got >= 4.5, "{what}, hovered: {hovered}, pressed: {pressed}: {got}");
        }
    });
}
