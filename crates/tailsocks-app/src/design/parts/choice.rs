//! Choosing one of several values, or whether something is so.

use eframe::egui::text::LayoutJob;
use eframe::egui::{
    Color32, ComboBox, CornerRadius, Rect, Response, Role, Sense, Stroke, StrokeKind, TextStyle, TextWrapMode, Ui,
    Vec2, Widget, WidgetInfo, pos2, vec2,
};

use super::{button, clean, focus_ring, lines};
use crate::design::{Icon, Tokens, motion};

/// One of several values, next to each other. Returns the one that was
/// clicked, which may be the current one.
pub fn segments<T: Copy + PartialEq>(ui: &mut Ui, t: &Tokens, current: T, all: &[(T, String)]) -> Option<T> {
    let mut clicked = None;
    ui.horizontal_wrapped(|ui| {
        ui.spacing_mut().item_spacing.x = 2.0;
        for (value, text) in all {
            let on = *value == current;
            let response = ui.add(button(t, text, on));
            response.widget_info(|| WidgetInfo::selected(Role::RadioButton, ui.is_enabled(), on, text));
            if response.clicked() {
                clicked = Some(*value);
            }
        }
    });
    clicked
}

/// A radio button. In a layout that truncates, its text stays on one row. With
/// `Spacing::interact_size` at 0 it is only as high as its text.
pub fn radio<'a>(t: &'a Tokens, on: bool, text: &'a str) -> impl Widget + 'a {
    move |ui: &mut Ui| choice(ui, t, true, on, text)
}

/// One of several values, each on its own row. Returns the one that was
/// clicked, which may be the current one.
pub fn radios<T: Clone + PartialEq>(ui: &mut Ui, t: &Tokens, current: &T, all: &[(T, String)]) -> Option<T> {
    let mut clicked = None;
    ui.scope(|ui| {
        ui.spacing_mut().item_spacing.y = 0.0;
        for (value, text) in all {
            if ui.add(radio(t, value == current, text)).clicked() {
                clicked = Some(value.clone());
            }
        }
    });
    clicked
}

pub fn checkbox<'a>(t: &'a Tokens, on: &'a mut bool, text: &'a str) -> impl Widget + 'a {
    move |ui: &mut Ui| {
        let mut response = choice(ui, t, false, *on, text);
        if response.clicked() {
            *on = !*on;
            response.mark_changed();
        }
        response
    }
}

fn choice(ui: &mut Ui, t: &Tokens, round: bool, on: bool, text: &str) -> Response {
    const INSIDE: f32 = 6.0;
    let size = t.sign();
    let whole = if ui.layout().main_wrap() { ui.max_rect().width() } else { ui.available_width() };
    let (font, most) = (TextStyle::Body.resolve(ui.style()), (whole - size - INSIDE).max(1.0));
    let galley = if ui.wrap_mode() == TextWrapMode::Truncate {
        lines(ui.painter(), LayoutJob::simple_singleline(clean(text), font, t.text), most, 1)
    } else {
        ui.painter().layout(text.to_owned(), font, t.text, most)
    };
    let words = if text.is_empty() { 0.0 } else { INSIDE + galley.size().x };
    let height = galley.size().y.max(size).max(ui.spacing().interact_size.y.min(t.choice()));
    let (rect, response) = ui.allocate_exact_size(vec2(size + words, height), Sense::click());
    let role = if round { Role::RadioButton } else { Role::CheckBox };
    response.widget_info(|| WidgetInfo::selected(role, ui.is_enabled(), on, text));

    // The mark fades in and out, so the fill and the line come from `shown`.
    let shown = motion::toggle(ui.ctx(), response.id, on);
    let painter = ui.painter();
    let sign = Rect::from_min_size(pos2(rect.left(), rect.center().y - size / 2.0), Vec2::splat(size));
    let radius = if round { size / 2.0 } else { f32::from(t.radius).min(size * 0.3) };
    let corners = CornerRadius::same(radius.round() as u8);
    let (fill, line) = sign_colors(t, response.hovered(), response.is_pointer_button_down_on(), shown);
    painter.rect(sign, corners, fill, Stroke::new(1.0, line), StrokeKind::Inside);
    if shown > 0.0 {
        let mark = mark_color(t, fill).gamma_multiply(shown);
        if round {
            painter.circle_filled(sign.center(), size * 0.2, mark);
        } else {
            Icon::Check.paint(painter, sign, mark);
        }
    }
    painter.galley(pos2(sign.right() + INSIDE, rect.center().y - galley.size().y / 2.0), galley, t.text);
    if response.has_focus() {
        if t.is_mac() {
            focus_ring(painter, t, sign, corners.nw);
        } else {
            focus_ring(painter, t, rect, t.radius.min(4));
        }
    }
    response
}

/// The mark on the fill of a box that is on. The fill is that of the state, so
/// the mark is what can be read on it, not only what is on the usual accent.
pub(in crate::design) fn mark_color(t: &Tokens, fill: Color32) -> Color32 {
    if t.is_fluent() { t.fluent.text_on(fill) } else { t.on_accent }
}

/// The fill and the line of a check box or a radio button. `shown` is 0 when
/// it is off and 1 when it is on.
pub(in crate::design) fn sign_colors(t: &Tokens, hovered: bool, pressed: bool, shown: f32) -> (Color32, Color32) {
    if t.is_fluent() {
        // WinUI: off is a line round a fill that is a little dark, on is the accent.
        let f = &t.fluent;
        let (off, on) = match (pressed, hovered) {
            (true, _) => (f.control_pressed, f.accent_pressed),
            (false, true) => (f.control_hover, f.accent_hover),
            _ => (f.control_alt, f.accent),
        };
        return (motion::mix(off, on, shown), motion::mix(f.strong_stroke, on, shown));
    }
    // The line is there even if the accent is like what is behind it.
    let off = if hovered { t.text } else { t.weak };
    (motion::mix(t.card, t.accent, shown), motion::mix(off, t.busy, shown))
}

/// A list to choose from, at least this wide, with the arrow of the system. Say
/// what is chosen with [`Response::accessible_name`].
pub fn combo<'a>(t: &Tokens, id: &'static str, width: f32) -> ComboBox<'a> {
    let (mac, color) = (t.is_mac(), t.text);
    ComboBox::from_id_salt(id).width(width).truncate().icon(move |ui, rect, _, _| {
        let icons = if mac { &[(Icon::Up, -3.5), (Icon::Down, 3.5)][..] } else { &[(Icon::Down, 0.0)] };
        let size = Vec2::splat(if mac { 10.0 } else { 14.0 });
        for (icon, down) in icons {
            icon.paint(ui.painter(), Rect::from_center_size(rect.center() + vec2(0.0, *down), size), color);
        }
    })
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, Window, press};
    use super::*;

    /// One row for each, with nothing between them, and each can be clicked.
    /// A long text has several rows in the window.
    #[test]
    fn choices_are_right_below_each_other_and_easy_to_click() {
        let all: Vec<_> = (0..3).map(|n| (n, format!("Choice {n}"))).collect();
        for preset in Preset::ALL {
            let mut window = Window::new(preset, "en", SMALLEST);
            let mut tops = Vec::new();
            for wanted in 0..3 {
                let draw = |ui: &mut Ui, t: &Tokens, _: &crate::i18n::I18n| radios(ui, t, &0, &all);
                window.frame(vec![], draw);
                window.frame(vec![], draw);
                tops = window.texts.iter().map(|(_, rect)| rect.center().y).collect();
                // Near the lower end of its row, at the sign.
                let pos = pos2(window.texts[wanted].1.left() - 12.0, tops[wanted] + 11.0);
                let clicked = press(pos).map(|event| window.frame(vec![event], draw));
                assert_eq!(clicked, [None, None, Some(wanted)], "{preset:?}");
            }
            for (above, below) in tops.iter().zip(&tops[1..]) {
                let pitch = below - above;
                let fits = (pitch - window.t.choice()).abs() < 1.0;
                assert!((24.0..=32.5).contains(&pitch) && fits, "{preset:?}: {pitch}");
            }
            window.frame(vec![], |ui, t, _| {
                let long = ui.add(radio(t, true, &"a long text ".repeat(30))).rect;
                assert!(long.right() <= 560.0 && long.height() >= 48.0, "{preset:?}: {long:?}");
                ui.style_mut().wrap_mode = Some(TextWrapMode::Truncate);
                let cut = ui.add(radio(t, true, &"a long\nname ".repeat(30))).rect;
                assert!(cut.right() <= 560.0 && cut.height() <= 32.0, "{preset:?}: {cut:?}");
            });
        }
    }

    /// The mark fades in when a box is checked; without motion it is there at
    /// once.
    #[test]
    fn a_mark_fades_in_unless_motion_is_off() {
        use super::super::rows::probe::Probe;
        for (moving, round) in [(true, false), (true, true), (false, false), (false, true)] {
            let probe = Probe::new(Preset::Mac, moving);
            let on = std::cell::Cell::new(false);
            let mut draw = |ui: &mut Ui, t: &Tokens| _ = ui.add(radio_or_check(t, round, on.get()));
            let off = probe.settle(&mut draw);
            on.set(true);
            let first = probe.frame(vec![], &mut draw).1;
            let end = probe.settle(&mut draw);
            assert_ne!(off, end, "CONTROL: it changes");
            assert_eq!(first == end, !moving, "round: {round}, moving: {moving}");
        }
    }

    fn radio_or_check(t: &Tokens, round: bool, on: bool) -> impl Widget + '_ {
        move |ui: &mut Ui| choice(ui, t, round, on, "Text")
    }

    /// WinUI: a box that is off has a line and a dark fill, and one that is on
    /// is the accent and has no line of its own.
    #[test]
    fn a_fluent_box_is_a_line_when_off_and_the_accent_when_on() {
        for dark in [true, false] {
            let t = Tokens::new(&Preset::Fluent.theme(dark));
            let f = &t.fluent;
            assert_eq!(sign_colors(&t, false, false, 0.0), (f.control_alt, f.strong_stroke));
            assert_eq!(sign_colors(&t, false, false, 1.0), (f.accent, f.accent));
            assert_eq!(sign_colors(&t, true, false, 1.0).0, f.accent_hover);
            assert_eq!(sign_colors(&t, true, true, 1.0).0, f.accent_pressed);
            assert_eq!(sign_colors(&t, true, false, 0.0).0, f.control_hover);
            assert_ne!(f.control_alt, f.accent);
        }
        let mac = Tokens::new(&Preset::Mac.theme(false));
        assert_eq!(sign_colors(&mac, false, false, 0.0), (mac.card, mac.weak), "the others are as they were");
    }
}
