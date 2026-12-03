//! Colours and sizes. Those of Windows and of macOS before 26 are the ones of
//! the mockups, and KDE's and GNOME's come from the kit's presets. Whatever
//! accent the system has, text on it can be read.
//!
//! Only the sidebar can be see-through, see [`super::look`]. Its text can be
//! read with anything behind it. A page stays opaque, with its texts on it.

use eframe::egui::{Color32, Context};
use pinus_egui_kit::style::{self, color32, from_color32};
use pinus_egui_kit::theme::{Color, ControlStyle, MIN_GLYPH_CONTRAST, MIN_TEXT_CONTRAST, Theme};

use super::look::{self, Look, Through};
use super::{Tone, fonts, widgets};

mod fluent;

pub use fluent::{Bar, Fills, Severity};

/// White text on an accent stays, with a darker fill, only if it is already
/// this good. Otherwise the accent would become another colour.
const WHITE_IS_USUAL: f32 = 3.0;

#[derive(Clone, Debug, PartialEq)]
pub struct Tokens {
    pub style: ControlStyle,
    /// As since macOS 26: the sidebar is a panel on the window.
    pub new_mac: bool,
    /// Around that panel. It is opaque, like the page next to it: only the
    /// panel itself shows what is behind the window.
    pub window: Color32,
    /// The navigation. It may be see-through, so only `side_text`, `side_icon`
    /// and opaque rows are on it.
    pub base: Color32,
    pub side_text: Color32,
    pub side_icon: Color32,
    /// Behind a page, always opaque.
    pub layer: Color32,
    pub card: Color32,
    /// On a card.
    pub inner: Color32,
    pub hover: Color32,
    pub stroke: Color32,
    pub text: Color32,
    pub weak: Color32,
    pub icon: Color32,
    pub accent: Color32,
    pub accent_hover: Color32,
    pub on_accent: Color32,
    /// The row of the open page in the navigation.
    pub selected: Color32,
    pub on_selected: Color32,
    /// The line at that row, only on Windows.
    pub selected_line: Option<Color32>,
    pub focus: Color32,
    /// A second line between the focused part and `focus`.
    pub focus_inner: Option<Color32>,
    pub warn_back: Color32,
    pub bad_back: Color32,
    pub(super) good: Color32,
    pub(super) warn: Color32,
    pub(super) bad: Color32,
    pub(super) busy: Color32,
    pub(super) idle: Color32,
    /// The height of a button.
    pub control: f32,
    pub radius: u8,
    pub card_radius: u8,
    /// Of menus, flyouts and dialogs.
    pub overlay_radius: u8,
    /// The colours of WinUI. On other systems they are only unused.
    pub fluent: Fills,
}

/// Uses the theme for all windows, and returns it for the [`Tokens`] of the one
/// with this look. egui's own style has no see-through parts.
pub fn apply(ctx: &Context, mut theme: Theme, look: Look) -> Theme {
    (theme.accent, theme.accent_text) = on_accent(theme.accent);
    look.dress(&mut theme);
    // The kit sets the zoom too, so this keeps the one that the user has.
    style::apply(ctx, &theme, &style::Options { ui_scale: ctx.zoom_factor(), ..style::Options::default() });
    let t = Tokens::new(&theme);
    // What is drawn without the parts, and words such as those of a report.
    ctx.all_styles_mut(|style| {
        style.visuals.faint_bg_color = t.card;
        selection(style, &t);
        fonts::restyle(style);
    });
    widgets::apply(ctx, t);
    look.thin(&mut theme);
    fluent_pane(&mut theme, look);
    theme
}

/// egui's text of a chosen item is `selection.stroke`, on `selection.bg_fill`,
/// and both are the kit's mix of the accent. Make the text readable, and if no
/// text can be on the fill, because it is in the middle between black and white
/// after it is over the page, make the fill lighter or darker.
fn selection(style: &mut eframe::egui::Style, t: &Tokens) {
    let selection = &mut style.visuals.selection;
    let [r, g, b, a] = selection.bg_fill.to_srgba_unmultiplied();
    let rgb = from_color32(Color32::from_rgb(r, g, b));
    let pages = [t.layer, t.card].map(from_color32);
    let min = MIN_TEXT_CONTRAST + 0.25; // a blend is never exactly as computed
    let backs = pages.map(|page| over(rgb, a, page));
    let line = readable(from_color32(selection.stroke.color), &backs, min);
    let worst = |fills: &[Color]| fills.iter().map(|fill| fill.contrast(line)).fold(f32::INFINITY, f32::min);
    if worst(&backs) < min {
        let away = if line == Color::WHITE || line.contrast(Color::WHITE) < line.contrast(Color::BLACK) {
            Color::BLACK
        } else {
            Color::WHITE
        };
        let moved = (0..=20).map(|step| rgb.lerp(away, step as f32 / 20.0)).find(|fill| {
            let fills = pages.map(|page| over(*fill, 255, page));
            worst(&fills) >= min
        });
        selection.bg_fill = color32(moved.unwrap_or(away));
    }
    selection.stroke.color = color32(line);
}

/// The tint of the panels that the user chose, in percent. 100 is what WinUI
/// has, and the only place that reads it from the [`Look`].
fn tint_of(look: &Look) -> u8 {
    look.tint
}

/// How much the pane of a see-through Fluent window covers the material. The
/// tint travels in this alpha, see [`fluent::tint_of_alpha`].
fn fluent_pane(theme: &mut Theme, look: Look) {
    if theme.metrics.controls != ControlStyle::Fluent || look.through == Through::Opaque {
        return;
    }
    // "Less" covers a bit more, as it did before the tint.
    let more = if look.through == Through::Less { 113 } else { 100 };
    let tint = (u16::from(tint_of(&look)) * more / 100).min(255) as u8;
    theme.window.back = theme.window.back.with_alpha(fluent::pane_alpha(tint));
}

/// The fill and the text of a button in this accent.
fn on_accent(accent: Color) -> (Color, Color) {
    let accent = accent.with_alpha(255);
    let white = |fill: Color| fill.contrast(Color::WHITE);
    if white(accent) < WHITE_IS_USUAL {
        return (accent, Color::BLACK);
    }
    let mut darker = (0..=100).map(|step| accent.lerp(Color::BLACK, step as f32 / 100.0));
    (darker.find(|fill| white(*fill) >= MIN_TEXT_CONTRAST).unwrap_or(Color::BLACK), Color::WHITE)
}

/// The colour, or the nearest lighter or darker one that can be seen on all of
/// `backs`.
fn readable(color: Color, backs: &[Color], min: f32) -> Color {
    let worst = |color: Color| backs.iter().map(|back| color.contrast(*back)).fold(f32::INFINITY, f32::min);
    let end = if worst(Color::WHITE) > worst(Color::BLACK) { Color::WHITE } else { Color::BLACK };
    let mut steps = (0..=50).map(|step| color.lerp(end, step as f32 / 50.0));
    steps.find(|color| worst(*color) >= min).unwrap_or(end)
}

/// How a colour with this alpha looks over `behind`.
fn over(color: Color, alpha: u8, behind: Color) -> Color {
    behind.lerp(color.with_alpha(255), f32::from(alpha) / 255.0)
}

struct Surfaces {
    base: Color,
    layer: Color,
    card: Color,
    inner: Color,
    hover: Color,
    stroke: Color,
}

impl Surfaces {
    /// `flat` is the table of WinUI as an opaque window has it.
    fn of(theme: &Theme, flat: &Fills) -> Surfaces {
        let opaque = |color: Color32| from_color32(color).with_alpha(255);
        let grey = |[base, layer, card, inner, hover, stroke]: [u8; 6]| Surfaces {
            base: Color::grey(base),
            layer: Color::grey(layer),
            card: Color::grey(card),
            inner: Color::grey(inner),
            hover: Color::grey(hover),
            stroke: Color::grey(stroke),
        };
        match (theme.metrics.controls, theme.dark) {
            (ControlStyle::Fluent | ControlStyle::Classic, dark) => Surfaces {
                base: opaque(flat.base),
                layer: opaque(flat.layer),
                card: opaque(flat.card),
                // On a card: lighter in the dark theme, a little darker in the light one.
                inner: opaque(if dark { flat.control } else { flat.card_secondary }),
                hover: opaque(flat.subtle_hover),
                stroke: opaque(flat.card_stroke),
            },
            (ControlStyle::Mac, false) => grey([0xec, 0xf5, 0xff, 0xf5, 0xe9, 0xd4]),
            (ControlStyle::Mac, true) => grey([0x32, 0x2a, 0x34, 0x3d, 0x42, 0x47]),
            (ControlStyle::Breeze | ControlStyle::Adwaita, _) => {
                let (layer, card, text) = (theme.window.back, theme.window.client_back, theme.window.text);
                Surfaces {
                    base: layer.lerp(text, 0.05),
                    layer,
                    card,
                    inner: card.lerp(text, 0.04),
                    hover: card.lerp(text, 0.08),
                    stroke: theme.window.separator,
                }
            }
        }
    }
}

impl Tokens {
    pub fn new(theme: &Theme) -> Tokens {
        let controls = theme.metrics.controls;
        // The alpha of the pane says whether a Fluent window is see-through.
        let alpha = look::alpha(theme);
        let fluent_style = matches!(controls, ControlStyle::Fluent | ControlStyle::Classic);
        let accent_fill = on_accent(theme.accent).0;
        let see = (fluent_style && alpha < 255).then(|| fluent::tint_of_alpha(alpha));
        let (flat, fills) = (Fills::new(theme.dark, accent_fill, None), Fills::new(theme.dark, accent_fill, see));
        let Surfaces { base, layer, card, inner, hover, stroke } = Surfaces::of(theme, &flat);
        let (warn_back, bad_back) = (card.lerp(theme.warning, 0.12), card.lerp(theme.error, 0.12));
        let backs = [base, layer, card, inner, hover, warn_back, bad_back];
        let words = |color: Color| readable(color, &backs, MIN_TEXT_CONTRAST);
        let glyph = |color: Color| readable(color, &backs, MIN_GLYPH_CONTRAST);
        let text = words(theme.window.text);
        let weak = words(theme.overlay.back.lerp(theme.window.text, 0.65));
        let icon = if controls == ControlStyle::Mac { theme.link } else { text.lerp(card, 0.12) };

        // Everything else that can be behind it is between black and white.
        let side = [over(base, alpha, Color::BLACK), over(base, alpha, Color::WHITE)];
        let everywhere: Vec<Color> = backs.iter().chain(&side).copied().collect();
        let radius = theme.metrics.button_radius.round().clamp(0.0, 20.0) as u8;
        let new_mac = look::is_new_mac(theme);

        let (accent, accent_text) = on_accent(theme.accent);
        // Away from the text, so it can only become easier to read.
        let away = if accent_text == Color::WHITE { Color::BLACK } else { Color::WHITE };
        let fluent = matches!(controls, ControlStyle::Fluent | ControlStyle::Classic);
        let (selected, on_selected) = match controls {
            ControlStyle::Mac => (accent, accent_text),
            ControlStyle::Breeze => {
                let back = base.lerp(accent, 0.2);
                (back, readable(text, &[back], MIN_TEXT_CONTRAST))
            }
            ControlStyle::Adwaita => {
                let back = base.lerp(text, 0.12);
                (back, readable(text, &[back], MIN_TEXT_CONTRAST))
            }
            _ => (hover, text),
        };
        let (focus, focus_inner) = match (fluent, theme.dark) {
            (true, true) => (Color::WHITE, Some(Color::BLACK)),
            (true, false) => (Color::BLACK, Some(Color::WHITE)),
            _ => (readable(accent, &everywhere, MIN_GLYPH_CONTRAST), None),
        };
        Tokens {
            style: controls,
            new_mac,
            window: color32(layer),
            base: color32(base.with_alpha(alpha)),
            side_text: color32(readable(text, &side, MIN_TEXT_CONTRAST)),
            side_icon: color32(readable(icon, &side, MIN_GLYPH_CONTRAST)),
            layer: color32(layer),
            card: color32(card),
            inner: color32(inner),
            hover: color32(hover),
            stroke: color32(stroke),
            text: color32(text),
            weak: color32(weak),
            icon: color32(glyph(icon)),
            accent: color32(accent),
            accent_hover: color32(accent.lerp(away, 0.1)),
            on_accent: color32(accent_text),
            selected: color32(selected),
            on_selected: color32(on_selected),
            selected_line: fluent.then(|| color32(glyph(accent))),
            focus: color32(focus),
            focus_inner: focus_inner.map(color32),
            warn_back: color32(warn_back),
            bad_back: color32(bad_back),
            good: color32(words(theme.success)),
            warn: color32(words(theme.warning)),
            bad: color32(words(theme.error)),
            busy: color32(glyph(accent)),
            idle: color32(glyph(theme.window.text_disabled)),
            control: if theme.metrics.control_height > 0.0 { theme.metrics.control_height } else { 24.0 },
            radius,
            card_radius: match controls {
                ControlStyle::Mac if new_mac => 12,
                ControlStyle::Mac => 8,
                ControlStyle::Adwaita => 12,
                _ => radius,
            },
            overlay_radius: theme.metrics.overlay_radius.round().clamp(0.0, 24.0) as u8,
            fluent: fills,
        }
    }

    /// For a mark. Those of [`Tone::Good`], [`Tone::Warn`] and [`Tone::Bad`]
    /// are for words too.
    pub fn tone(&self, tone: Tone) -> Color32 {
        match tone {
            Tone::Plain | Tone::Unknown => self.weak,
            Tone::Good => self.good,
            Tone::Idle => self.idle,
            Tone::Busy | Tone::Info => self.busy,
            Tone::Warn => self.warn,
            Tone::Bad => self.bad,
        }
    }

    pub fn is_mac(&self) -> bool {
        self.style == ControlStyle::Mac
    }

    pub fn is_fluent(&self) -> bool {
        matches!(self.style, ControlStyle::Fluent | ControlStyle::Classic)
    }

    /// The size of a page's title.
    pub fn title(&self, narrow: bool) -> f32 {
        match self.style {
            ControlStyle::Mac | ControlStyle::Adwaita => 15.0,
            _ if self.is_fluent() && !narrow => 28.0,
            _ => 20.0,
        }
    }

    /// The height of the bar with the title.
    pub fn bar(&self, narrow: bool) -> f32 {
        match narrow {
            _ if self.is_mac() => 52.0,
            false if self.is_fluent() => 64.0,
            _ => 48.0,
        }
    }

    /// The space at the sides of a page.
    pub fn side(&self, narrow: bool) -> i8 {
        match narrow {
            true => 12,
            false if self.is_fluent() => 24,
            false => 20,
        }
    }

    /// The height of one of several choices, which are right below each other.
    pub fn choice(&self) -> f32 {
        match self.style {
            ControlStyle::Mac | ControlStyle::Breeze => 24.0,
            _ => 32.0,
        }
    }

    /// The size of a radio button and of a checkbox.
    pub fn sign(&self) -> f32 {
        match self.style {
            ControlStyle::Mac if !self.new_mac => 14.0,
            ControlStyle::Mac | ControlStyle::Breeze => 16.0,
            _ => 20.0,
        }
    }

    /// In a dialog the action comes before "Cancel".
    pub fn action_first(&self) -> bool {
        self.is_fluent() || self.style == ControlStyle::Breeze
    }
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::style::from_color32;
    use pinus_egui_kit::theme::{Preset, SystemAccent};

    use super::super::look::Through;
    use super::*;

    const TONES: [Tone; 8] =
        [Tone::Plain, Tone::Good, Tone::Idle, Tone::Busy, Tone::Info, Tone::Warn, Tone::Bad, Tone::Unknown];
    /// How many of [`accents`] are the grid.
    const GRID: usize = 16 * 16 * 16;

    /// A grid over all colours, and those that the systems offer.
    fn accents() -> Vec<Color> {
        let levels: Vec<u8> = (0..16).map(|n| n * 17).collect();
        let mut all = Vec::new();
        for r in &levels {
            for g in &levels {
                all.extend(levels.iter().map(|b| Color::rgb(*r, *g, *b)));
            }
        }
        assert_eq!(all.len(), GRID);
        let macos = [0x007aff, 0x0a84ff, 0xa550a7, 0xf74f9e, 0xff5257, 0xf7821b, 0xffc600, 0x62ba46, 0x8c8c8c];
        let windows = [0x0078d4, 0x005fb8, 0x60cdff, 0xffb900, 0xe81123, 0x00cc6a, 0x767676];
        let linux = [0x3daee9, 0x3584e4, 0x2190a4, 0x3a944a, 0xc88800, 0xed5b00, 0xe62d42, 0xd56199, 0x9141ac];
        let known = macos.iter().chain(&windows).chain(&linux);
        all.extend(known.map(|rgb: &u32| Color::rgb((rgb >> 16) as u8, (rgb >> 8) as u8, *rgb as u8)));
        all
    }

    #[test]
    fn text_on_any_accent_can_be_read() {
        for accent in accents() {
            for alpha in [255, 0x80] {
                let (fill, text) = on_accent(accent.with_alpha(alpha));
                assert_eq!((fill.a, text.a), (255, 255));
                assert!(fill.contrast(text) >= MIN_TEXT_CONTRAST, "{accent}: {text} on {fill}");
            }
        }
    }

    /// The text on an accent button can be read at rest, under the pointer and
    /// while it is pressed, with the accent of Windows and with the extremes
    /// that a user can choose.
    #[test]
    fn text_on_a_fluent_accent_button_can_be_read_in_every_state() {
        let extremes = [Color::rgb(0xff, 0xfb, 0xe0), Color::rgb(0x04, 0x04, 0x10), Color::rgb(0xff, 0xff, 0xff)];
        let windows = [Color::rgb(0x00, 0x78, 0xd4), Color::rgb(0x00, 0x5f, 0xb8), Color::rgb(0x60, 0xcd, 0xff)];
        for (dark, accent) in
            [true, false].into_iter().flat_map(|d| windows.iter().chain(&extremes).map(move |a| (d, *a)))
        {
            let mut theme = Preset::Fluent.theme(dark);
            theme.resolve_system_accent(Some(&SystemAccent::from_base(accent)));
            let f = Tokens::new(&theme).fluent;
            for (state, fill) in [("rest", f.accent), ("hover", f.accent_hover), ("pressed", f.accent_pressed)] {
                let got = from_color32(f.text_on(fill)).contrast(from_color32(fill));
                assert!(got >= MIN_TEXT_CONTRAST, "dark {dark}, accent {accent}, {state}: {got}");
            }
        }
        // The usual case stays as WinUI has it: no flip under the pointer.
        for dark in [true, false] {
            let f = Tokens::new(&Preset::Fluent.theme(dark)).fluent;
            assert_eq!(f.text_on(f.accent), f.on_accent, "{dark}");
        }
    }

    #[test]
    fn an_accent_changes_only_as_much_as_it_must() {
        let dark = Color::rgb(0x00, 0x5f, 0xb8);
        assert_eq!(on_accent(dark), (dark, Color::WHITE));
        // The blue of macOS keeps its white text, and only becomes darker.
        for blue in [Color::rgb(0x00, 0x7a, 0xff), Color::rgb(0x0a, 0x84, 0xff)] {
            let (fill, text) = on_accent(blue);
            assert_eq!(text, Color::WHITE);
            assert!(fill != blue && fill.contrast(Color::WHITE) < 4.8, "{fill}");
        }
        // Orange, yellow and the light blue of Windows keep their fill.
        for (r, g, b) in [(0xf7, 0x82, 0x1b), (0xff, 0xc6, 0x00), (0x60, 0xcd, 0xff)] {
            let light = Color::rgb(r, g, b);
            assert_eq!(on_accent(light), (light, Color::BLACK));
        }
    }

    #[test]
    fn everything_can_be_read_in_every_style() {
        let some = accents().into_iter().enumerate().filter(|(n, _)| n % 37 == 0 || *n >= GRID);
        let accents: Vec<Color> = some.map(|(_, accent)| accent).collect();
        for (preset, dark) in Preset::ALL.into_iter().flat_map(|p| [(p, true), (p, false)]) {
            for (accent, new_mac) in accents.iter().flat_map(|accent| [(accent, false), (accent, true)]) {
                let mut theme = preset.theme(dark);
                theme.resolve_system_accent(Some(&SystemAccent::from_base(*accent)));
                let look = Look { new_mac, ..Look::default() };
                look.dress(&mut theme);
                let t = Tokens::new(&theme);
                assert_eq!(t.new_mac, new_mac && preset == Preset::Mac);
                side_can_be_read(&t, look);
                for through in [Through::Less, Through::Full] {
                    let (mut theme, look) = (theme.clone(), Look { through, ..look });
                    look.thin(&mut theme);
                    side_can_be_read(&Tokens::new(&theme), look);
                }
                let check = |what: &str, color: Color32, back: Color32, min: f32| {
                    let got = from_color32(color).contrast(from_color32(back));
                    assert!(got >= min, "{}, accent {accent}, {what}: {got}", theme.name);
                };
                check("a button", t.on_accent, t.accent, 4.5);
                check("a button under the pointer", t.on_accent, t.accent_hover, 4.5);
                check("the open page", t.on_selected, t.selected, 4.5);
                if t.style == ControlStyle::Adwaita {
                    // It has no line and no accent, so only this shows it.
                    check("the open page beside the others", t.selected, t.base, 1.2);
                }
                for back in [t.base, t.layer, t.card, t.inner, t.hover, t.warn_back, t.bad_back] {
                    check("text", t.text, back, 4.5);
                    check("a hint", t.weak, back, 4.5);
                    check("an icon", t.icon, back, 3.0);
                    for tone in TONES {
                        check(&format!("{tone:?}"), t.tone(tone), back, 3.0);
                    }
                    for tone in [Tone::Good, Tone::Warn, Tone::Bad] {
                        check(&format!("words, {tone:?}"), t.tone(tone), back, 4.5);
                    }
                    let lines = [Some(t.focus), t.focus_inner].into_iter().flatten();
                    let focus = lines.map(|c| from_color32(c).contrast(from_color32(back))).fold(0.0, f32::max);
                    assert!(focus >= 3.0, "{}, accent {accent}, focus: {focus}", theme.name);
                }
                if let Some(line) = t.selected_line {
                    check("the line at the open page", line, t.selected, 3.0);
                }
            }
        }
    }

    /// Whatever is behind the window: the worst two, and some in between.
    fn side_can_be_read(t: &Tokens, look: Look) {
        let [r, g, b, alpha] = t.base.to_srgba_unmultiplied();
        // Never in KDE's and GNOME's styles.
        let see_through = (t.is_mac() || t.is_fluent()) && look.through != Through::Opaque;
        assert_eq!(alpha < 255, see_through, "{look:?}");
        assert_eq!((t.layer.a(), t.card.a(), t.hover.a(), t.selected.a()), (255, 255, 255, 255));
        assert_eq!(t.window, t.layer, "what is around the panel looks like the page");
        let base = Color::rgb(r, g, b);
        let behind = [0x000000, 0xffffff, 0x808080, 0xff0000, 0x00ff00, 0x0000ff, 0xffff00, 0x3478f6];
        for rgb in behind {
            let rgb: u32 = rgb;
            let back = over(base, alpha, Color::rgb((rgb >> 16) as u8, (rgb >> 8) as u8, rgb as u8));
            let contrast = |color: Color32| from_color32(color).contrast(back);
            // egui keeps the colour premultiplied, which can move it by one.
            assert!(contrast(t.side_text) >= 4.45, "{look:?}, text over {rgb:06x}: {}", contrast(t.side_text));
            assert!(contrast(t.side_icon) >= 2.95, "{look:?}, icon over {rgb:06x}: {}", contrast(t.side_icon));
            let focus = [Some(t.focus), t.focus_inner].into_iter().flatten().map(contrast).fold(0.0, f32::max);
            assert!(focus >= 2.95, "{look:?}, focus over {rgb:06x}: {focus}");
        }
    }

    /// So the buttons of the pages without the new parts can be read too. And
    /// a window without a material never becomes see-through by itself.
    #[test]
    fn the_whole_window_has_the_same_accent_and_egui_stays_opaque() {
        let ctx = Context::default();
        for (preset, through) in Preset::ALL.into_iter().flat_map(|p| [(p, Through::Opaque), (p, Through::Full)]) {
            let mut theme = preset.theme(false);
            theme.resolve_system_accent(Some(&SystemAccent::from_base(Color::rgb(0x00, 0x7a, 0xff))));
            let theme = apply(&ctx, theme, Look { new_mac: true, through, ..Look::default() });
            assert!(theme.accent.contrast(theme.accent_text) >= MIN_TEXT_CONTRAST, "{}", theme.name);
            let t = Tokens::new(&theme);
            assert_eq!((t.accent, t.on_accent), (color32(theme.accent), color32(theme.accent_text)));
            let visuals = &ctx.global_style().visuals;
            assert_eq!(visuals.faint_bg_color, t.card);
            assert_eq!((visuals.panel_fill.a(), visuals.window_fill.a()), (255, 255));
        }
    }

    /// The kit sets the zoom with each theme. This is also so if the scale is
    /// chosen in the same frame, as in the first one of the window.
    #[test]
    fn a_new_theme_keeps_the_scale_of_the_user() {
        let ctx = Context::default();
        let frame = |scale: Option<f32>, dark: Option<bool>| {
            let mut out = ctx.run_ui(Default::default(), |ui| {
                if let Some(dark) = dark {
                    apply(ui.ctx(), Preset::Fluent.theme(dark), Look::default());
                }
                if let Some(scale) = scale {
                    ui.ctx().set_zoom_factor(scale);
                }
            });
            out.textures_delta.clear(); // nothing is painted
        };
        for (n, scale) in [1.2, 0.8, 1.5].into_iter().enumerate() {
            frame(Some(scale), Some(n % 2 == 0)); // both at once
            frame(None, None); // now egui uses it
            assert_eq!(ctx.zoom_factor(), scale);
            for dark in [true, false] {
                frame(None, Some(dark));
                frame(None, None);
                assert_eq!(ctx.zoom_factor(), scale, "dark: {dark}");
            }
        }
        // Between two frames too.
        apply(&ctx, Preset::Mac.theme(true), Look::default());
        frame(None, None);
        assert_eq!(ctx.zoom_factor(), 1.5);
    }

    #[test]
    fn the_two_looks_of_macos_differ() {
        let tokens = |new_mac| {
            let mut theme = Preset::Mac.theme(true);
            Look { new_mac, ..Look::default() }.dress(&mut theme);
            Tokens::new(&theme)
        };
        let (previous, new) = (tokens(false), tokens(true));
        assert!(!previous.new_mac && new.new_mac);
        assert!(new.radius > previous.radius && new.card_radius > previous.card_radius);
        assert!(new.control > previous.control);
    }

    /// Only a Fluent window that is see-through gets the translucent layers of
    /// WinUI, and its pane covers by as much as the tint says.
    #[test]
    fn only_a_see_through_fluent_window_has_translucent_layers() {
        let ctx = Context::default();
        for dark in [true, false] {
            for (through, see) in [(Through::Opaque, false), (Through::Less, true), (Through::Full, true)] {
                let theme = apply(&ctx, Preset::Fluent.theme(dark), Look { through, ..Look::default() });
                let t = Tokens::new(&theme);
                assert_eq!(t.fluent.see_through, see, "{dark}, {through:?}");
                assert_eq!((t.fluent.layer.a() < 255, t.base.a() < 255), (see, see), "{dark}, {through:?}");
                assert_eq!((t.overlay_radius, t.radius, t.card_radius), (8, 4, 4));
                assert_eq!(t.layer.a(), 255, "the old fields stay opaque");
            }
            let full = apply(&ctx, Preset::Fluent.theme(dark), Look { through: Through::Full, ..Look::default() });
            let less = apply(&ctx, Preset::Fluent.theme(dark), Look { through: Through::Less, ..Look::default() });
            assert_eq!(full.window.back.a, fluent::PANE_ALPHA);
            assert!(less.window.back.a > full.window.back.a && less.window.back.a < 255);
            // The tint of the user: half of it is half of the layers, and of the pane.
            let half = Look { through: Through::Full, tint: 50, ..Look::default() };
            let half = Tokens::new(&apply(&ctx, Preset::Fluent.theme(dark), half));
            let whole = Tokens::new(&full);
            let (a, b) = (f32::from(half.fluent.layer.a()), f32::from(whole.fluent.layer.a()));
            assert!((a * 2.0 - b).abs() <= 2.0, "{dark}: {a} and {b}");
            assert!(half.base.a() < whole.base.a());
            let none = Look { through: Through::Full, tint: 0, ..Look::default() };
            let none = Tokens::new(&apply(&ctx, Preset::Fluent.theme(dark), none));
            assert_eq!(none.fluent.layer.a(), 0);
            assert!(none.fluent.see_through && none.base.a() > 0, "the pane keeps a little, so its text can be read");
            // Never for another style, whatever it is asked for.
            for preset in [Preset::Mac, Preset::Breeze, Preset::Adwaita] {
                let theme = apply(&ctx, preset.theme(dark), Look { through: Through::Full, ..Look::default() });
                assert!(!Tokens::new(&theme).fluent.see_through, "{preset:?}");
            }
        }
    }
}
