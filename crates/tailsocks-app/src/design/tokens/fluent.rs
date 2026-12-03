//! The colours of WinUI 3 (Fluent 2), from the resource tables of
//! microsoft-ui-xaml, for the dark and the light theme. Each is written as
//! WinUI writes it, `0xAARRGGBB`, so a line can be compared with the source.
//!
//! [`Fills`] is the table for one window. On an opaque window every colour that
//! WinUI has with an alpha is flattened over what is under it, so it is opaque
//! too. On a see-through window the base is transparent and the layers keep
//! their alpha, scaled by the tint that the user chose.

use eframe::egui::Color32;
use pinus_egui_kit::theme::{Color, MIN_TEXT_CONTRAST};

/// What the user's tint of 100 % means: the values of WinUI as they are.
pub const FULL_TINT: u8 = 100;

/// The colours of one theme. `[M]` in the research: from memory, tune here.
struct Palette {
    text: u32,
    text_secondary: u32,
    text_tertiary: u32,
    text_disabled: u32,
    on_accent: u32,
    control: u32,
    control_secondary: u32,
    control_tertiary: u32,
    control_disabled: u32,
    control_input: u32,
    /// The fill of a switch that is off.
    control_alt: u32,
    control_stroke: u32,
    /// The darker edge at the bottom of a control (at the top in the dark theme).
    control_stroke_secondary: u32,
    strong_stroke: u32,
    card: u32,
    card_secondary: u32,
    card_stroke: u32,
    surface_stroke: u32,
    divider: u32,
    subtle_secondary: u32,
    subtle_tertiary: u32,
    layer: u32,
    solid_base: u32,
    /// The solid colour of a flyout, menu or dialog. [M]
    flyout: u32,
    accent_disabled: u32,
    focus_outer: u32,
    focus_inner: u32,
    attention: u32,
    success: u32,
    caution: u32,
    critical: u32,
    attention_back: u32,
    success_back: u32,
    caution_back: u32,
    critical_back: u32,
}

const DARK: Palette = Palette {
    text: 0xFFFFFFFF,
    text_secondary: 0xC5FFFFFF,
    text_tertiary: 0x87FFFFFF,
    text_disabled: 0x5DFFFFFF,
    on_accent: 0xFF000000,
    control: 0x0FFFFFFF,
    control_secondary: 0x15FFFFFF,
    control_tertiary: 0x08FFFFFF,
    control_disabled: 0x0BFFFFFF,
    control_input: 0xB31E1E1E,
    control_alt: 0x19000000,
    control_stroke: 0x12FFFFFF,
    control_stroke_secondary: 0x18FFFFFF,
    strong_stroke: 0x8BFFFFFF,
    card: 0x0DFFFFFF,
    card_secondary: 0x08FFFFFF,
    card_stroke: 0x19000000,
    surface_stroke: 0x66757575,
    divider: 0x15FFFFFF,
    subtle_secondary: 0x0FFFFFFF,
    subtle_tertiary: 0x0AFFFFFF,
    layer: 0x4C3A3A3A,
    solid_base: 0xFF202020,
    flyout: 0xFF2C2C2C,
    accent_disabled: 0x28FFFFFF,
    focus_outer: 0xFFFFFFFF,
    focus_inner: 0xB3000000,
    attention: 0xFF60CDFF,
    success: 0xFF6CCB5F,
    caution: 0xFFFCE100,
    critical: 0xFFFF99A4,
    attention_back: 0x08FFFFFF,
    success_back: 0xFF393D1B,
    caution_back: 0xFF433519,
    critical_back: 0xFF442726,
};

const LIGHT: Palette = Palette {
    text: 0xE4000000,
    text_secondary: 0x9E000000,
    text_tertiary: 0x72000000,
    text_disabled: 0x5C000000,
    on_accent: 0xFFFFFFFF,
    control: 0xB3FFFFFF,
    control_secondary: 0x80F9F9F9,
    control_tertiary: 0x4DF9F9F9,
    control_disabled: 0x4DF9F9F9,
    control_input: 0xFFFFFFFF,
    control_alt: 0x06000000,
    control_stroke: 0x0F000000,
    control_stroke_secondary: 0x29000000,
    strong_stroke: 0x72000000,
    card: 0xB3FFFFFF,
    card_secondary: 0x80F6F6F6,
    card_stroke: 0x0F000000,
    surface_stroke: 0x66757575,
    divider: 0x0F000000,
    subtle_secondary: 0x09000000,
    subtle_tertiary: 0x06000000,
    layer: 0x80FFFFFF,
    solid_base: 0xFFF3F3F3,
    flyout: 0xFFF9F9F9,
    accent_disabled: 0x37000000,
    focus_outer: 0xE4000000,
    focus_inner: 0xB3FFFFFF,
    attention: 0xFF005FB8,
    success: 0xFF0F7B0F,
    caution: 0xFF9D5D00,
    critical: 0xFFC42B1C,
    attention_back: 0x80F6F6F6,
    success_back: 0xFFDFF6DD,
    caution_back: 0xFFFFF4CE,
    critical_back: 0xFFFDE7E9,
};

/// The severity of an InfoBar.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Severity {
    Info,
    Success,
    Warning,
    Error,
}

/// What an InfoBar of one severity is drawn with.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Bar {
    pub fill: Color32,
    /// The filled circle with the icon in it.
    pub icon: Color32,
}

/// All colours of one window. Names follow WinUI's, without "ColorDefault".
#[derive(Clone, Debug, PartialEq)]
pub struct Fills {
    /// Whether the window shows a material behind these.
    pub see_through: bool,
    /// What is behind everything: transparent if the window is see-through.
    pub base: Color32,
    pub layer: Color32,
    pub card: Color32,
    pub card_secondary: Color32,
    pub card_stroke: Color32,
    pub text: Color32,
    pub text_secondary: Color32,
    pub text_tertiary: Color32,
    pub text_disabled: Color32,
    pub on_accent: Color32,
    pub control: Color32,
    pub control_hover: Color32,
    pub control_pressed: Color32,
    pub control_disabled: Color32,
    /// A text field with the focus.
    pub control_input: Color32,
    /// What a switch that is off is filled with.
    pub control_alt: Color32,
    pub control_stroke: Color32,
    /// The edge of a control that is darker, see [`Fills::edge_on_top`].
    pub control_edge: Color32,
    /// The outline of a check box, a radio button and a switch that is off.
    pub strong_stroke: Color32,
    pub subtle_hover: Color32,
    pub subtle_pressed: Color32,
    /// The same on the navigation pane: with their alpha on a see-through
    /// window, so the material still shows in the row.
    pub pane_hover: Color32,
    pub pane_pressed: Color32,
    pub divider: Color32,
    /// Menus, flyouts and dialogs: solid, as if acrylic were behind them.
    pub flyout: Color32,
    pub flyout_stroke: Color32,
    pub accent: Color32,
    pub accent_hover: Color32,
    pub accent_pressed: Color32,
    pub accent_disabled: Color32,
    /// The line round an accent button, and its darker edge, see
    /// [`Fills::edge_on_top`] for where that is.
    pub accent_stroke: Color32,
    pub accent_edge: Color32,
    /// In the dark theme the lighter edge of a control is at its top.
    pub edge_on_top: bool,
    pub focus_outer: Color32,
    pub focus_inner: Color32,
    pub info: Bar,
    pub success: Bar,
    pub warning: Bar,
    pub error: Bar,
}

fn argb(value: u32) -> Color {
    let [a, r, g, b] = value.to_be_bytes();
    Color::rgba(r, g, b, a)
}

fn straight(color: Color) -> Color32 {
    Color32::from_rgba_unmultiplied(color.r, color.g, color.b, color.a)
}

/// How a colour with its alpha looks over an opaque one.
pub fn flatten(top: Color, behind: Color) -> Color {
    behind.with_alpha(255).lerp(top.with_alpha(255), f32::from(top.a) / 255.0)
}

/// The alpha of a layer, scaled by the tint in percent.
fn tinted(color: Color, tint: u8) -> Color {
    let alpha = (f32::from(color.a) * f32::from(tint) / 100.0).round().clamp(0.0, 255.0);
    color.with_alpha(alpha as u8)
}

impl Fills {
    /// `see_through` is the tint of the layers in percent, or `None` for an
    /// opaque window. `accent` is the fill of an accent control, already the
    /// right shade of the system accent for this theme.
    pub fn new(dark: bool, accent: Color, see_through: Option<u8>) -> Fills {
        let p = if dark { &DARK } else { &LIGHT };
        let accent = accent.with_alpha(255);
        let base = argb(p.solid_base);
        // What the layers are over, one after the other.
        let layer_over = |color: u32| match see_through {
            None => flatten(argb(color), base),
            Some(tint) => tinted(argb(color), tint),
        };
        let layer = layer_over(p.layer);
        let layer_back = if see_through.is_some() { flatten(layer, base) } else { layer };
        let on_layer = |color: u32| match see_through {
            None => flatten(argb(color), layer_back),
            Some(tint) => tinted(argb(color), tint),
        };
        let card = on_layer(p.card);
        // Controls and fills that lie on a card are flattened over it, also on
        // a see-through window: their alpha is part of their look.
        let card_back = flatten(card, layer_back);
        let on_card = |color: u32| flatten(argb(color), card_back);
        let blend = |color: Color, part: f32| flatten(color.with_alpha((255.0 * part) as u8), card_back);
        let bar = |p_color: u32, back: u32| {
            let back = match argb(back) {
                color if color.a == 255 => color,
                color => flatten(color, card_back),
            };
            Bar { fill: straight(back), icon: straight(argb(p_color)) }
        };
        let on_pane = |color: u32| match see_through {
            None => flatten(argb(color), base),
            Some(_) => argb(color),
        };
        let line = |color: u32| match see_through {
            None => straight(flatten(argb(color), card_back)),
            Some(_) => straight(argb(color)),
        };
        Fills {
            see_through: see_through.is_some(),
            base: if see_through.is_some() { Color32::TRANSPARENT } else { straight(base) },
            layer: straight(layer),
            card: straight(card),
            card_secondary: straight(on_layer(p.card_secondary)),
            card_stroke: line(p.card_stroke),
            text: straight(flatten(argb(p.text), card_back)),
            text_secondary: straight(flatten(argb(p.text_secondary), card_back)),
            text_tertiary: straight(flatten(argb(p.text_tertiary), card_back)),
            text_disabled: straight(flatten(argb(p.text_disabled), card_back)),
            on_accent: straight(argb(p.on_accent)),
            control: straight(on_card(p.control)),
            control_hover: straight(on_card(p.control_secondary)),
            control_pressed: straight(on_card(p.control_tertiary)),
            control_disabled: straight(on_card(p.control_disabled)),
            control_input: straight(on_card(p.control_input)),
            control_alt: straight(on_card(p.control_alt)),
            control_stroke: straight(on_card(p.control_stroke)),
            control_edge: straight(on_card(p.control_stroke_secondary)),
            strong_stroke: straight(on_card(p.strong_stroke)),
            subtle_hover: straight(on_card(p.subtle_secondary)),
            subtle_pressed: straight(on_card(p.subtle_tertiary)),
            pane_hover: straight(on_pane(p.subtle_secondary)),
            pane_pressed: straight(on_pane(p.subtle_tertiary)),
            divider: straight(on_card(p.divider)),
            flyout: straight(argb(p.flyout)),
            flyout_stroke: straight(on_card(p.surface_stroke)),
            accent: straight(accent),
            accent_hover: straight(blend(accent, 0.9)),
            accent_pressed: straight(blend(accent, 0.8)),
            accent_disabled: straight(on_card(p.accent_disabled)),
            // AccentControlElevationBorder: a light line, and a dark edge
            // that is stronger in the light theme.
            accent_stroke: straight(on_card(0x14FFFFFF)),
            accent_edge: straight(on_card(if dark { 0x23000000 } else { 0x66000000 })),
            edge_on_top: dark,
            focus_outer: straight(argb(p.focus_outer)),
            focus_inner: straight(argb(p.focus_inner)),
            info: bar(p.attention, p.attention_back),
            success: bar(p.success, p.success_back),
            warning: bar(p.caution, p.caution_back),
            error: bar(p.critical, p.critical_back),
        }
    }

    /// The text on an accent fill, which can be the fill of a button under the
    /// pointer: `on_accent`, and black or white if that could not be read on
    /// it, as with a very light or a very dark accent of the user.
    pub fn text_on(&self, fill: Color32) -> Color32 {
        let seen = |text: Color32| {
            let c = |c: Color32| Color::rgb(c.r(), c.g(), c.b());
            c(text).contrast(c(fill))
        };
        if seen(self.on_accent) >= MIN_TEXT_CONTRAST {
            return self.on_accent;
        }
        // One of the two always has more than 4.5.
        if seen(Color32::WHITE) >= seen(Color32::BLACK) { Color32::WHITE } else { Color32::BLACK }
    }

    pub fn bar(&self, severity: Severity) -> Bar {
        match severity {
            Severity::Info => self.info,
            Severity::Success => self.success,
            Severity::Warning => self.warning,
            Severity::Error => self.error,
        }
    }
}

/// The alpha that a see-through window gives its navigation pane with a tint
/// of 100 %, as [`super::super::look::Through::Full`] has it.
pub const PANE_ALPHA: u8 = 208;

/// The alpha of the pane for a tint. The pane only needs an alpha, so the tint
/// travels in the theme as this, see [`tint_of_alpha`].
pub fn pane_alpha(tint: u8) -> u8 {
    (f32::from(PANE_ALPHA) * f32::from(tint) / 100.0).round().clamp(1.0, 254.0) as u8
}

/// The tint that [`pane_alpha`] was made from.
pub fn tint_of_alpha(alpha: u8) -> u8 {
    (f32::from(alpha) * 100.0 / f32::from(PANE_ALPHA)).round().clamp(0.0, 255.0) as u8
}

#[cfg(test)]
mod tests {
    use super::*;

    const BLUE: Color = Color::rgb(0x00, 0x5f, 0xb8);

    #[test]
    fn the_table_is_the_one_of_winui() {
        let dark = Fills::new(true, BLUE, None);
        let light = Fills::new(false, BLUE, None);
        assert_eq!(dark.base, Color32::from_rgb(0x20, 0x20, 0x20));
        assert_eq!(light.base, Color32::from_rgb(0xf3, 0xf3, 0xf3));
        assert_eq!(dark.text, Color32::WHITE);
        assert_eq!(dark.error.icon, Color32::from_rgb(0xff, 0x99, 0xa4));
        assert_eq!(light.warning.fill, Color32::from_rgb(0xff, 0xf4, 0xce));
        assert!(dark.edge_on_top && !light.edge_on_top);
        // The layer on Mica of the light theme is white at half over the base.
        assert_eq!(light.layer, Color32::from_rgb(0xf9, 0xf9, 0xf9));
    }

    #[test]
    fn an_opaque_window_has_only_opaque_fills_and_text_can_be_read() {
        for dark in [true, false] {
            let f = Fills::new(dark, BLUE, None);
            let all = [
                f.base,
                f.layer,
                f.card,
                f.card_secondary,
                f.card_stroke,
                f.text,
                f.text_secondary,
                f.control,
                f.control_hover,
                f.control_pressed,
                f.control_input,
                f.strong_stroke,
                f.subtle_hover,
                f.divider,
                f.flyout,
                f.accent_hover,
                f.accent_pressed,
                f.info.fill,
                f.warning.fill,
                f.error.fill,
            ];
            for color in all {
                assert_eq!(color.a(), 255, "{dark}: {color:?}");
            }
            assert!(!f.see_through);
            let contrast = |a: Color32, b: Color32| {
                let c = |c: Color32| Color::rgb(c.r(), c.g(), c.b());
                c(a).contrast(c(b))
            };
            for back in [f.layer, f.card, f.control, f.control_hover, f.info.fill, f.error.fill] {
                assert!(contrast(f.text, back) >= 7.0, "{dark}: text on {back:?}");
                assert!(contrast(f.text_secondary, back) >= 4.5, "{dark}: secondary on {back:?}");
            }
        }
    }

    #[test]
    fn a_see_through_window_has_a_transparent_base_and_layers_that_follow_the_tint() {
        for dark in [true, false] {
            let full = Fills::new(dark, BLUE, Some(100));
            assert!(full.see_through && full.base == Color32::TRANSPARENT);
            assert!(full.layer.a() < 255 && full.card.a() < 255, "{dark}: they let the material through");
            let [a, ..] = (if dark { 0x4C3A3A3A_u32 } else { 0x80FFFFFF_u32 }).to_be_bytes();
            assert_eq!(full.layer.a(), a, "100 % is what WinUI has");
            let more = Fills::new(dark, BLUE, Some(150));
            let less = Fills::new(dark, BLUE, Some(40));
            assert!(less.layer.a() < full.layer.a() && full.layer.a() < more.layer.a(), "{dark}");
            assert!(less.card.a() <= full.card.a() && full.card.a() <= more.card.a());
            assert_eq!(Fills::new(dark, BLUE, Some(0)).layer.a(), 0, "no tint at all");
            // What is on a card stays visible: it is flattened over it.
            assert_eq!(full.control.a(), 255);
        }
    }

    #[test]
    fn the_tint_travels_through_the_alpha_of_the_pane_and_comes_back() {
        assert_eq!(pane_alpha(FULL_TINT), PANE_ALPHA);
        for tint in [10, 25, 50, 80, 100, 120] {
            assert_eq!(tint_of_alpha(pane_alpha(tint)), tint, "{tint}");
        }
        assert!(pane_alpha(0) >= 1 && pane_alpha(255) <= 254, "never opaque, never gone");
        assert!(pane_alpha(60) < pane_alpha(100));
    }

    #[test]
    fn flattening_mixes_by_alpha() {
        let white = Color::WHITE.with_alpha(128);
        assert_eq!(flatten(white, Color::BLACK), Color::rgb(128, 128, 128));
        assert_eq!(flatten(Color::WHITE, Color::BLACK), Color::WHITE);
        assert_eq!(flatten(Color::WHITE.with_alpha(0), Color::BLACK), Color::BLACK);
    }
}
