//! The InfoBar of WinUI: a message with the icon of its severity in a filled
//! circle, a title, a message, and at the end an action and a close button.
//! Only Fluent draws it, see [`super::notice`]; the other looks have their
//! quiet boxes.

use eframe::egui::{
    Align, Button, CornerRadius, Frame, Layout, Margin, Rect, Response, RichText, Role, Sense, Stroke, Ui, Vec2,
    WidgetInfo, vec2,
};

use super::focus_ring;
use crate::design::tokens::{Bar, Severity};
use crate::design::{Icon, Tokens, Tone, fonts};

/// The least height, and the space round the contents.
pub const MIN_HEIGHT: f32 = 48.0;
const SIDE: i8 = 16;
const VERTICAL: i8 = 12;
/// The badge with the icon of the severity, and the space after it.
const BADGE: f32 = 16.0;
const BADGE_GAP: f32 = 14.0;
/// The close button is a square this big, with a glyph of 16.
pub const CLOSE: f32 = 38.0;

/// What a tone is in an InfoBar. What is not known is only information.
pub fn severity(tone: Tone) -> Severity {
    match tone {
        Tone::Good => Severity::Success,
        Tone::Warn => Severity::Warning,
        Tone::Bad => Severity::Error,
        Tone::Plain | Tone::Idle | Tone::Busy | Tone::Info | Tone::Unknown => Severity::Info,
    }
}

/// What an InfoBar says. It cannot be shown by anything but Fluent, which
/// needs no other part for it.
pub struct InfoBar<'a> {
    pub severity: Severity,
    pub title: &'a str,
    pub message: &'a str,
    /// The text of a button, such as "Retry".
    pub action: Option<&'a str>,
    pub closable: bool,
}

/// What the user did with an [`InfoBar`] in this frame.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Clicked {
    pub action: bool,
    pub closed: bool,
}

/// The box: the fill of its severity, a line, and the radius of a control.
pub(super) fn frame<R>(ui: &mut Ui, t: &Tokens, severity: Severity, inside: impl FnOnce(&mut Ui) -> R) -> R {
    let Bar { fill, .. } = t.fluent.bar(severity);
    let margin = Margin { left: SIDE, right: SIDE, top: VERTICAL, bottom: VERTICAL };
    let frame = Frame::new().fill(fill).stroke(Stroke::new(1.0, t.fluent.card_stroke)).inner_margin(margin);
    let draw = |ui: &mut Ui| {
        ui.set_width(ui.available_width());
        ui.set_min_height(MIN_HEIGHT - 2.0 * f32::from(VERTICAL) - 2.0);
        inside(ui)
    };
    frame.corner_radius(CornerRadius::same(t.radius)).show(ui, draw).inner
}

/// The badge: the colour of the severity as a circle, and its sign in the
/// colour that is on an accent.
pub(super) fn badge(ui: &mut Ui, t: &Tokens, severity: Severity) {
    let (_, rect) = ui.allocate_space(Vec2::splat(BADGE));
    paint_badge(ui.painter(), t, rect, severity);
}

pub fn paint_badge(painter: &eframe::egui::Painter, t: &Tokens, rect: Rect, severity: Severity) {
    let bar = t.fluent.bar(severity);
    let (center, sign) = (rect.center(), t.fluent.on_accent);
    painter.circle_filled(center, rect.width() / 2.0, bar.icon);
    let line = Stroke::new(1.5, sign);
    match severity {
        Severity::Info => {
            painter.circle_filled(center - vec2(0.0, 3.5), 1.0, sign);
            painter.line_segment([center - vec2(0.0, 1.0), center + vec2(0.0, 4.0)], line);
        }
        Severity::Warning => {
            painter.line_segment([center - vec2(0.0, 4.0), center + vec2(0.0, 1.0)], line);
            painter.circle_filled(center + vec2(0.0, 3.5), 1.0, sign);
        }
        Severity::Error => {
            for (a, b) in [(vec2(-2.5, -2.5), vec2(2.5, 2.5)), (vec2(-2.5, 2.5), vec2(2.5, -2.5))] {
                painter.line_segment([center + a, center + b], line);
            }
        }
        Severity::Success => Icon::Check.paint(painter, rect.shrink(3.0), sign),
    }
}

/// The icon button at the end: a cross, with the fill of a subtle button.
fn close_button(ui: &mut Ui, t: &Tokens, name: &str) -> Response {
    let (rect, response) = ui.allocate_exact_size(Vec2::splat(CLOSE), Sense::click());
    response.widget_info(|| WidgetInfo::labeled(Role::Button, ui.is_enabled(), name));
    let painter = ui.painter();
    let fill = match (response.is_pointer_button_down_on(), response.hovered()) {
        (true, _) => Some(t.fluent.subtle_pressed),
        (false, true) => Some(t.fluent.subtle_hover),
        _ => None,
    };
    if let Some(fill) = fill {
        painter.rect_filled(rect.shrink(5.0), CornerRadius::same(t.radius), fill);
    }
    let color = t.fluent.text;
    let center = rect.center();
    for (a, b) in [(vec2(-4.0, -4.0), vec2(4.0, 4.0)), (vec2(-4.0, 4.0), vec2(4.0, -4.0))] {
        painter.line_segment([center + a, center + b], Stroke::new(1.0, color));
    }
    if response.has_focus() {
        focus_ring(painter, t, rect.shrink(5.0), t.radius);
    }
    response.on_hover_text(name)
}

/// Draws the InfoBar over the whole width. `close` is the name of its close
/// button for a screen reader and its tooltip.
pub fn infobar(ui: &mut Ui, t: &Tokens, bar: &InfoBar, close: &str) -> Clicked {
    let mut out = Clicked::default();
    let draw = |ui: &mut Ui| {
        ui.with_layout(Layout::right_to_left(Align::Min), |ui| {
            if bar.closable {
                out.closed = close_button(ui, t, close).clicked();
            }
            if let Some(text) = bar.action {
                out.action = ui.add(Button::new(text)).clicked();
            }
            ui.with_layout(Layout::left_to_right(Align::Min), |ui| {
                badge(ui, t, bar.severity);
                ui.add_space(BADGE_GAP - ui.spacing().item_spacing.x);
                ui.vertical(|ui| {
                    ui.spacing_mut().item_spacing.y = 2.0;
                    if !bar.title.is_empty() {
                        let font = fonts::Step::BodyStrong.font(ui.style());
                        ui.label(RichText::new(bar.title).font(font).color(t.fluent.text));
                    }
                    ui.label(RichText::new(bar.message).color(t.fluent.text));
                });
            });
        });
    };
    frame(ui, t, bar.severity, draw);
    out
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, USUAL, Window, middle, press};
    use super::*;

    fn bar<'a>(severity: Severity, message: &'a str, action: Option<&'a str>, closable: bool) -> InfoBar<'a> {
        InfoBar { severity, title: "Title", message, action, closable }
    }

    #[test]
    fn every_tone_has_a_severity_and_only_unknown_ones_are_information() {
        assert_eq!(severity(Tone::Good), Severity::Success);
        assert_eq!(severity(Tone::Warn), Severity::Warning);
        assert_eq!(severity(Tone::Bad), Severity::Error);
        for tone in [Tone::Plain, Tone::Idle, Tone::Busy, Tone::Info, Tone::Unknown] {
            assert_eq!(severity(tone), Severity::Info, "{tone:?}");
        }
    }

    /// It is at least 48 high, as wide as its place, and a long message wraps.
    #[test]
    fn an_infobar_is_a_box_that_fits_its_text() {
        for dark in [true, false] {
            let mut window = Window::new(Preset::Fluent, "en", SMALLEST);
            window.t = Tokens::new(&crate::design::apply(&window.ctx, Preset::Fluent.theme(dark), Default::default()));
            let long = "A long message that has to go on the next row of the bar. ".repeat(6);
            for (message, action, closable) in
                [("Short", None, false), ("Short", Some("Retry"), true), (&long[..], Some("Retry"), true)]
            {
                let mut height = 0.0;
                let mut draw = |ui: &mut Ui, t: &Tokens, _: &crate::i18n::I18n| {
                    let sev = Severity::Warning;
                    let out = infobar(ui, t, &bar(sev, message, action, closable), "Close");
                    assert_eq!(out, Clicked::default());
                    height = ui.min_rect().height();
                };
                (0..3).for_each(|_| window.frame(vec![], &mut draw));
                assert!(height >= MIN_HEIGHT - 0.5, "{dark}: {height}");
                assert!(height < 300.0, "{dark}: it wraps instead of growing wide: {height}");
                window.assert_fits(&format!("{dark} {action:?}"));
                assert_eq!(window.shows("Retry"), action.is_some());
            }
        }
    }

    #[test]
    fn the_action_and_the_close_button_can_be_clicked_and_say_so() {
        let mut window = Window::new(Preset::Fluent, "en", USUAL);
        let clicked = std::cell::Cell::new(Clicked::default());
        let mut draw = |ui: &mut Ui, t: &Tokens, _: &crate::i18n::I18n| {
            let out = infobar(ui, t, &bar(Severity::Error, "It failed", Some("Retry"), true), "Close");
            let before = clicked.get();
            clicked.set(Clicked { action: before.action || out.action, closed: before.closed || out.closed });
        };
        (0..3).for_each(|_| window.frame(vec![], &mut draw));
        let pos = window.place("Retry").center();
        press(pos).into_iter().for_each(|event| window.frame(vec![event], &mut draw));
        assert_eq!(clicked.get(), Clicked { action: true, closed: false });
        (0..3).for_each(|_| window.frame(vec![], &mut draw));
        let pos = middle(window.named("Close"));
        press(pos).into_iter().for_each(|event| window.frame(vec![event], &mut draw));
        assert_eq!(clicked.get(), Clicked { action: true, closed: true });
    }

    /// Each severity has a fill that its texts can be read on, and an icon
    /// colour that can be seen on it, in both themes.
    #[test]
    fn every_severity_can_be_read_in_both_themes() {
        use pinus_egui_kit::style::from_color32;
        for dark in [true, false] {
            let t = Tokens::new(&Preset::Fluent.theme(dark));
            for severity in [Severity::Info, Severity::Success, Severity::Warning, Severity::Error] {
                let Bar { fill, icon } = t.fluent.bar(severity);
                let contrast = |a, b| from_color32(a).contrast(from_color32(b));
                assert!(contrast(t.fluent.text, fill) >= 7.0, "{dark} {severity:?}: text");
                assert!(
                    contrast(icon, fill) >= 2.5,
                    "{dark} {severity:?}: the circle is seen: {}",
                    contrast(icon, fill)
                );
                assert!(contrast(t.fluent.on_accent, icon) >= 3.0, "{dark} {severity:?}: the sign in it");
            }
        }
    }
}
