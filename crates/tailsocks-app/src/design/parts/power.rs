//! The big round button of the home page.

use eframe::egui::{
    Color32, Context, Id, Label, Pos2, Rect, Response, RichText, Role, Sense, Shape, Stroke, TextStyle, Ui, Vec2,
    WidgetInfo, vec2,
};

use super::focus_ring;
use crate::design::{Icon, Tokens, Tone, fonts, motion};

/// What the layer says about an account, and never what was clicked. See
/// `Home::power`.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Power {
    /// Stopped or disconnected.
    Off,
    Connecting,
    Connected,
    /// Connected, but the kill switch blocks. It must not look as if all works.
    Blocked,
    /// It waits for a login, or until the device is approved.
    NeedsLogin,
    Error,
    /// Not known now. It does not look like [`Power::Off`].
    Unknown,
}

/// The line around the button.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Ring {
    Whole,
    /// With a gap. It does not move, which would cost power.
    Open,
    Dashed,
    /// All of the button has the accent.
    Filled,
}

/// Each state has its own line and sign, so the colour is never all.
fn look(power: Power) -> (Ring, Icon, Tone) {
    match power {
        Power::Off => (Ring::Whole, Icon::Power, Tone::Idle),
        Power::Connecting => (Ring::Open, Icon::Power, Tone::Busy),
        Power::Connected => (Ring::Filled, Icon::Power, Tone::Good),
        Power::Blocked => (Ring::Whole, Icon::Shield, Tone::Warn),
        Power::NeedsLogin => (Ring::Whole, Icon::User, Tone::Warn),
        Power::Error => (Ring::Whole, Icon::Bad, Tone::Bad),
        Power::Unknown => (Ring::Dashed, Icon::Unknown, Tone::Unknown),
    }
}

/// Where the parts of the line begin and end, in degrees clockwise from the
/// right.
fn arcs(ring: Ring) -> Vec<(f32, f32)> {
    match ring {
        Ring::Whole | Ring::Filled => vec![(0.0, 360.0)],
        Ring::Open => vec![(-60.0, 210.0)],
        Ring::Dashed => (0..12).map(|n| (n as f32 * 30.0, n as f32 * 30.0 + 18.0)).collect(),
    }
}

fn arc(center: Pos2, radius: f32, (from, to): (f32, f32), stroke: Stroke) -> Shape {
    let steps = ((to - from) / 5.0).ceil().max(1.0) as usize;
    let angle = |step: usize| (from + (to - from) * step as f32 / steps as f32).to_radians();
    let points = (0..=steps).map(|step| center + radius * vec2(angle(step).cos(), angle(step).sin()));
    Shape::line(points.collect(), stroke)
}

/// The colours of the button in one state, apart from the pointer: its fill,
/// its line and its sign.
type Colors = [Color32; 3];

/// A change of those, and which way the switch of [`motion::toggle`] goes for
/// the next one.
#[derive(Clone, Copy)]
struct Fade {
    from: Colors,
    to: Colors,
    phase: bool,
}

fn mix_all(from: Colors, to: Colors, x: f32) -> Colors {
    [0, 1, 2].map(|n| motion::mix(from[n], to[n], x))
}

/// The colours that are shown now, on their way to `to`. When `to` is not what
/// they were going to, they go on from where they are. The first time, and
/// with reduced motion, they are `to` at once, and nothing asks for another
/// frame once they are there. A change in the middle of another one makes
/// a small jump.
fn faded(ctx: &Context, id: Id, to: Colors) -> Colors {
    let key = id.with("fade");
    let mut fade = ctx.data(|data| data.get_temp::<Fade>(key)).unwrap_or(Fade { from: to, to, phase: false });
    let phase_id = id.with("fade phase");
    let progress = |phase: bool, moved: f32| if phase { moved } else { 1.0 - moved };
    let mut moved = motion::toggle(ctx, phase_id, fade.phase);
    if fade.to != to {
        let from = mix_all(fade.from, fade.to, progress(fade.phase, moved));
        fade = Fade { from, to, phase: !fade.phase };
        moved = motion::toggle(ctx, phase_id, fade.phase);
    }
    ctx.data_mut(|data| data.insert_temp(key, fade));
    mix_all(fade.from, fade.to, progress(fade.phase, moved))
}

/// The button in the middle, with the state in words below it, which `state`
/// must always say. `action` is what a click does, for a screen reader and the
/// tooltip. Without one, for example while a call runs, it cannot be clicked,
/// and its look still only depends on `power`.
pub fn power_button(ui: &mut Ui, t: &Tokens, power: Power, state: &str, action: Option<&str>) -> Response {
    let size = if ui.ctx().content_rect().height() < 500.0 { 88.0 } else { 112.0 };
    let (ring, icon, tone) = look(power);
    ui.vertical_centered(|ui| {
        // The focus ring has room too.
        let (_, all) = ui.allocate_space(Vec2::splat(size + 8.0));
        let rect = Rect::from_center_size(all.center(), Vec2::splat(size));
        let id = ui.make_persistent_id("power button");
        let can = action.is_some() && ui.is_enabled();
        let response = ui.interact(rect, id, if can { Sense::click() } else { Sense::hover() });
        response.widget_info(|| WidgetInfo::labeled(Role::Button, can, action.unwrap_or(state)));
        ui.ctx().accesskit_node_builder(id, |node| node.set_description(state));

        let (center, radius) = (rect.center(), size / 2.0 - 2.0);
        let color = if power == Power::Connected { t.busy } else { t.tone(tone) };
        let (base, sign, hovered) = match ring {
            Ring::Filled => (t.accent, t.on_accent, t.accent_hover),
            _ => (t.card, color, t.hover),
        };
        let [fill, color, sign] = faded(ui.ctx(), id, [base, color, sign]);
        let fill = motion::mix(fill, hovered, motion::hover(ui.ctx(), id, can && response.hovered()));
        let painter = ui.painter();
        painter.circle_filled(center, radius, fill);
        for part in arcs(ring) {
            painter.add(arc(center, radius, part, Stroke::new(4.0, color)));
        }
        icon.paint(painter, Rect::from_center_size(center, Vec2::splat(size * 0.42)), sign);
        if response.has_focus() {
            focus_ring(painter, t, rect, (size / 2.0) as u8);
        }

        let font = fonts::semibold(ui.style(), TextStyle::Body.resolve(ui.style()).size + 1.0);
        ui.add(Label::new(RichText::new(state).font(font).color(t.text)).wrap());
        match action {
            Some(action) => response.on_hover_text(action),
            None => response,
        }
    })
    .inner
}

#[cfg(test)]
mod tests {
    use eframe::egui::Key;
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, USUAL, Window, key, middle, press};
    use super::*;
    use crate::i18n::I18n;

    const ALL: [Power; 7] = [
        Power::Off,
        Power::Connecting,
        Power::Connected,
        Power::Blocked,
        Power::NeedsLogin,
        Power::Error,
        Power::Unknown,
    ];

    #[test]
    fn no_state_looks_like_another_one_without_colours() {
        for (n, power) in ALL.into_iter().enumerate() {
            let (ring, icon, _) = look(power);
            let same = ALL[..n].iter().find(|other| (look(**other).0, look(**other).1) == (ring, icon));
            assert_eq!(same, None, "{power:?}");
        }
        assert_ne!(look(Power::Unknown).0, look(Power::Off).0);
        assert_ne!(look(Power::Unknown).1, look(Power::Off).1);
        assert!(arcs(Ring::Dashed).len() > 5 && arcs(Ring::Whole) == [(0.0, 360.0)]);
        let (from, to) = arcs(Ring::Open)[0];
        assert!(to - from < 300.0, "it has a gap");
    }

    /// A click only says that it was clicked. Nothing here keeps anything.
    #[test]
    fn a_click_does_not_change_its_look() {
        for (action, clicks) in [(Some("Connect"), 2), (None, 0)] {
            let mut window = Window::new(Preset::Mac, "en", SMALLEST);
            let mut clicked = 0;
            let mut draw = |ui: &mut Ui, t: &Tokens, _: &I18n| {
                clicked += usize::from(power_button(ui, t, Power::Off, "Disconnected", action).clicked());
            };
            (0..2).for_each(|_| window.frame(vec![], &mut draw));
            let node = window.named(action.unwrap_or("Disconnected"));
            assert_eq!((node.is_disabled(), node.description()), (action.is_none(), Some("Disconnected")));
            let pos = middle(node);
            press(pos).into_iter().for_each(|event| window.frame(vec![event], &mut draw));
            window.frame(vec![key(Key::Tab)], &mut draw);
            window.frame(vec![key(Key::Enter)], &mut draw);
            (0..2).for_each(|_| window.frame(vec![], &mut draw));
            assert!(window.shows("Disconnected") && !window.shows("Connecting"));
            assert_eq!(clicked, clicks, "with the mouse and with the keyboard");
        }
    }

    #[test]
    fn it_is_in_the_middle_with_its_state_below() {
        for (preset, size) in Preset::ALL.into_iter().flat_map(|preset| [(preset, SMALLEST), (preset, USUAL)]) {
            for (language, state) in [("en", "Kill switch is blocking"), ("ru", "Устройство ждёт одобрения")]
            {
                for power in ALL {
                    let mut window = Window::new(preset, language, size);
                    let draw =
                        |ui: &mut Ui, t: &Tokens, _: &I18n| power_button(ui, t, power, state, Some("Action")).rect;
                    window.frame(vec![], draw);
                    let rect = window.frame(vec![], draw);
                    let at = format!("{power:?} {preset:?} {language} {size:?}: {rect:?}");
                    window.assert_fits(&at);
                    let words = window.place(state);
                    assert!((rect.center().x - size.x / 2.0).abs() < 2.0 && words.top() > rect.bottom(), "{at}");
                    assert!((words.center().x - rect.center().x).abs() < 2.0, "{at}: {words:?}");
                    assert!(rect.width() >= 80.0 && words.bottom() < size.y / 2.0, "{at}: tiles have room too");
                }
            }
        }
    }

    /// The colours move from one state to the next, and without motion they
    /// are there at once. Standing still, nothing asks for another frame.
    #[test]
    fn the_colours_move_to_the_next_state_unless_motion_is_off() {
        use super::super::rows::probe::Probe;
        for moving in [true, false] {
            let probe = Probe::new(Preset::Mac, moving);
            let power = std::cell::Cell::new(Power::Off);
            let mut draw = |ui: &mut Ui, t: &Tokens| _ = power_button(ui, t, power.get(), "State", Some("Action"));
            let off = probe.settle(&mut draw);
            power.set(Power::Connected);
            let first = probe.frame(vec![], &mut draw).1;
            let end = probe.settle(&mut draw);
            assert_ne!(off, end, "CONTROL: the states differ");
            assert_eq!(first == end, !moving, "moving: {moving}");
            assert_eq!(probe.frame(vec![], &mut draw).1, end, "it stays");
        }
    }
}
