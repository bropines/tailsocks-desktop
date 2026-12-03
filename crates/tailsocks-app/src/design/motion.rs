//! Short movements: a page that appears, a row under the pointer, a switch.
//!
//! Every helper returns how far the movement is, from 0 to 1, and egui only
//! draws again while something moves, so a window that stands still costs
//! nothing. When the system asks for reduced motion, see [`reduced`], every
//! helper returns its end at once and nothing moves at all.

use std::cell::Cell;
use std::sync::Mutex;
use std::time::{Duration, Instant};

use eframe::egui::{Color32, Context, Id, emath::easing};

use super::Tokens;

/// How long a movement takes, in seconds. Small things are fast.
pub const FAST: f32 = 0.15;
pub const USUAL: f32 = 0.20;
pub const SLOW: f32 = 0.25;

/// A cubic Bézier curve of CSS and XAML, as the easing of a movement: `t` goes
/// from 0 to 1 and so does the answer. `x1, y1, x2, y2` are its two points.
pub fn bezier(x1: f32, y1: f32, x2: f32, y2: f32, t: f32) -> f32 {
    if t <= 0.0 || t >= 1.0 {
        return t.clamp(0.0, 1.0); // the ends are exactly 0 and 1
    }
    let at = |s: f32, a: f32, b: f32| {
        let u = 1.0 - s;
        3.0 * u * u * s * a + 3.0 * u * s * s * b + s * s * s
    };
    // Which point of the curve has this x: bisection, which cannot fail.
    let (mut low, mut high) = (0.0_f32, 1.0_f32);
    for _ in 0..24 {
        let mid = (low + high) / 2.0;
        if at(mid, x1, x2) < t { low = mid } else { high = mid }
    }
    at((low + high) / 2.0, y1, y2)
}

/// Fluent: fast out, slow in. What appears and what moves to its place.
pub fn decelerate(t: f32) -> f32 {
    bezier(0.0, 0.0, 0.0, 1.0, t)
}

/// Fluent: what goes away.
pub fn accelerate(t: f32) -> f32 {
    bezier(1.0, 0.0, 1.0, 1.0, t)
}

/// Fluent: from one place to another, such as the line in the navigation.
pub fn point_to_point(t: f32) -> f32 {
    bezier(0.55, 0.55, 0.0, 1.0, t)
}

/// How the movements of one look feel: how long they take and with which
/// curve. A look has one, see [`feel`].
#[derive(Clone, Copy, Debug)]
pub struct Feel {
    /// A colour under the pointer.
    pub faster: f32,
    /// A switch, a selection, a mark.
    pub fast: f32,
    pub normal: f32,
    /// A page, an expander that opens.
    pub slow: f32,
    /// What appears, and what moves to its place.
    pub enter: fn(f32) -> f32,
    /// What goes away.
    pub leave: fn(f32) -> f32,
    /// How long a page takes to appear.
    pub appear: f32,
    /// How far a page comes from below while it appears.
    pub page: f32,
}

/// What the looks of the other systems have.
pub const USUAL_FEEL: Feel =
    Feel { faster: FAST, fast: USUAL, normal: SLOW, slow: SLOW, enter: ease, leave: ease, appear: FAST, page: 8.0 };

/// WinUI's: 83, 167, 250 and 333 ms, and its curves. A page comes 24 points
/// from below, a third of the 40 to 140 that WinUI itself moves, because a
/// whole window moves more than a page of a phone does.
pub const FLUENT_FEEL: Feel = Feel {
    faster: 0.083,
    fast: 0.167,
    normal: 0.250,
    slow: 0.333,
    enter: decelerate,
    leave: accelerate,
    appear: 0.333,
    page: 24.0,
};

/// The movements of this look. Only Fluent has its own.
pub fn feel(t: &Tokens) -> Feel {
    if t.is_fluent() { FLUENT_FEEL } else { USUAL_FEEL }
}

/// How often the system is asked again whether to reduce motion.
const ASK_AGAIN: Duration = Duration::from_secs(1);

thread_local! {
    /// What a test wants instead of the system. Tests have no motion unless
    /// they ask for it, so that each frame shows the end.
    static FORCED: Cell<Option<bool>> = const { Cell::new(if cfg!(test) { Some(true) } else { None }) };
}

/// The answer of the system, and when it was given.
static ASKED: Mutex<Option<(Instant, bool)>> = Mutex::new(None);

/// The system asks for less motion: "Reduce motion" on macOS, "Show
/// animations in Windows" off. Linux: never known, so false.
pub fn reduced() -> bool {
    FORCED.with(Cell::get).unwrap_or_else(|| {
        let mut asked = ASKED.lock().unwrap_or_else(|poisoned| poisoned.into_inner());
        match *asked {
            Some((when, reduced)) if when.elapsed() < ASK_AGAIN => reduced,
            _ => {
                let reduced = system::reduced();
                *asked = Some((Instant::now(), reduced));
                reduced
            }
        }
    })
}

/// For the tests of this thread: `Some(false)` moves, `Some(true)` does not,
/// and `None` asks the system.
#[cfg(test)]
pub fn force_reduced(reduced: Option<bool>) {
    FORCED.with(|forced| forced.set(reduced));
}

/// Fast at first, slow at the end.
pub fn ease(t: f32) -> f32 {
    easing::cubic_out(t)
}

fn animate(ctx: &Context, id: Id, on: bool, seconds: f32) -> f32 {
    animate_with(ctx, id, on, seconds, ease)
}

fn animate_with(ctx: &Context, id: Id, on: bool, seconds: f32, curve: fn(f32) -> f32) -> f32 {
    if reduced() {
        return if on { 1.0 } else { 0.0 };
    }
    ctx.animate_bool_with_time_and_easing(id, on, seconds, curve)
}

/// [`toggle`] with the feel of a look.
pub fn toggle_with(ctx: &Context, id: Id, on: bool, feel: &Feel) -> f32 {
    animate_with(ctx, id.with("toggle"), on, feel.fast, if on { feel.enter } else { feel.leave })
}

/// [`hover`] with the feel of a look.
pub fn hover_with(ctx: &Context, id: Id, hovered: bool, feel: &Feel) -> f32 {
    animate_with(ctx, id.with("hover"), hovered, feel.faster, if hovered { feel.enter } else { feel.leave })
}

/// A switch or a selection: 1 when `on`, 0 when not, and in between while it
/// changes. The first time it is at its end at once.
pub fn toggle(ctx: &Context, id: Id, on: bool) -> f32 {
    animate(ctx, id.with("toggle"), on, USUAL)
}

/// How much something is under the pointer, for its fill.
pub fn hover(ctx: &Context, id: Id, hovered: bool) -> f32 {
    animate(ctx, id.with("hover"), hovered, FAST)
}

/// When something with this ID began to be drawn, and the last pass that drew
/// it.
#[derive(Clone, Copy)]
struct Shown {
    since: f64,
    pass: u64,
}

/// Something new, such as a page, a popover or a row: from 0 to 1 once, from
/// the first frame that draws it. Call it in each frame that draws it. If a
/// frame does not draw it, it appears again the next time.
pub fn appear(ctx: &Context, id: Id) -> f32 {
    appear_with(ctx, id, &USUAL_FEEL)
}

/// [`appear`] with the feel of a look.
pub fn appear_with(ctx: &Context, id: Id, feel: &Feel) -> f32 {
    let seconds = feel.appear;
    let (now, pass, key) = (ctx.input(|i| i.time), ctx.cumulative_pass_nr(), id.with("appear"));
    let since = ctx.data_mut(|data| {
        let last = data.get_temp::<Shown>(key).filter(|shown| shown.pass + 1 >= pass);
        let since = last.map_or(now, |shown| shown.since);
        data.insert_temp(key, Shown { since, pass });
        since
    });
    if reduced() {
        return 1.0;
    }
    let t = ((now - since) as f32 / seconds).clamp(0.0, 1.0);
    if t < 1.0 {
        ctx.request_repaint();
    }
    (feel.enter)(t)
}

/// How far something is still away while it appears: `distance` at 0, and
/// nothing at 1. A page comes 8 points from below, a popover 6.
pub fn slide(t: f32, distance: f32) -> f32 {
    (1.0 - t.clamp(0.0, 1.0)) * distance
}

/// `a` at 0, `b` at 1.
pub fn mix(a: Color32, b: Color32, t: f32) -> Color32 {
    a.lerp_to_gamma(b, t.clamp(0.0, 1.0))
}

#[cfg(target_os = "macos")]
mod system {
    use objc2::msg_send;
    use objc2::rc::Retained;
    use objc2::runtime::{AnyClass, AnyObject};

    pub fn reduced() -> bool {
        // Without AppKit there is nothing to reduce.
        let Some(workspace) = AnyClass::get(c"NSWorkspace") else { return false };
        // SAFETY: these methods of NSWorkspace have these types, and both may
        // be called on any thread.
        unsafe {
            let workspace: Retained<AnyObject> = msg_send![workspace, sharedWorkspace];
            msg_send![&workspace, accessibilityDisplayShouldReduceMotion]
        }
    }
}

#[cfg(windows)]
mod system {
    use windows_sys::Win32::UI::WindowsAndMessaging::{SPI_GETCLIENTAREAANIMATION, SystemParametersInfoW};

    pub fn reduced() -> bool {
        let mut on = 1_i32;
        // SAFETY: this one writes a BOOL to the place that it is given.
        let read = unsafe { SystemParametersInfoW(SPI_GETCLIENTAREAANIMATION, 0, (&raw mut on).cast(), 0) };
        read != 0 && on == 0
    }
}

#[cfg(not(any(target_os = "macos", windows)))]
mod system {
    /// Asking GTK or a portal would need another process or a bus.
    pub fn reduced() -> bool {
        false
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{RawInput, ViewportId};

    use super::*;

    /// Runs one frame and returns the value, and whether egui wants another
    /// frame.
    fn frame(ctx: &Context, mut value: impl FnMut(&Context) -> f32) -> (f32, bool) {
        let mut result = 0.0;
        let mut out = ctx.run_ui(RawInput::default(), |ui| result = value(ui.ctx()));
        out.textures_delta.clear(); // nothing is painted
        let again = out.viewport_output.get(&ViewportId::ROOT).is_some_and(|v| v.repaint_delay < Duration::MAX);
        (result, again)
    }

    /// A few frames of nothing, after which egui wants no more.
    fn idle() -> Context {
        let ctx = Context::default();
        for _ in 0..5 {
            frame(&ctx, |_| 0.0);
        }
        assert!(!frame(&ctx, |_| 0.0).1, "egui itself is idle");
        ctx
    }

    #[test]
    fn with_reduced_motion_everything_is_at_its_end_at_once() {
        force_reduced(Some(true));
        let ctx = idle();
        let id = Id::unique("row");
        assert_eq!(frame(&ctx, |ctx| hover(ctx, id, false)), (0.0, false));
        assert_eq!(frame(&ctx, |ctx| hover(ctx, id, true)), (1.0, false));
        assert_eq!(frame(&ctx, |ctx| toggle(ctx, id, false)), (0.0, false));
        assert_eq!(frame(&ctx, |ctx| toggle(ctx, id, true)), (1.0, false));
        assert_eq!(frame(&ctx, |ctx| appear(ctx, id)), (1.0, false));
    }

    /// Goes on until the end, and then wants no more frames.
    fn moves(ctx: &Context, mut value: impl FnMut(&Context) -> f32) {
        let mut last = frame(ctx, &mut value);
        assert!(last.0 < 1.0 && last.1, "it begins to move: {last:?}");
        for _ in 0..60 {
            let now = frame(ctx, &mut value);
            assert!(now.0 >= last.0, "only forward");
            last = now;
            if !last.1 {
                break;
            }
        }
        assert_eq!(last, (1.0, false), "it ends, and then costs nothing");
        assert_eq!(frame(ctx, &mut value), (1.0, false));
    }

    #[test]
    fn without_it_values_move_to_their_end_and_stop() {
        force_reduced(Some(false));
        let ctx = idle();
        let id = Id::unique("row");
        assert_eq!(frame(&ctx, |ctx| hover(ctx, id, false)).0, 0.0, "the first time it is there at once");
        moves(&ctx, |ctx| hover(ctx, id, true));
        assert_eq!(frame(&ctx, |ctx| toggle(ctx, id, false)).0, 0.0);
        moves(&ctx, |ctx| toggle(ctx, id, true));
        assert_eq!(frame(&ctx, |ctx| appear(ctx, id)), (0.0, true), "it begins invisible");
        moves(&ctx, |ctx| appear(ctx, id));
        force_reduced(Some(true));
    }

    #[test]
    fn something_appears_again_after_a_frame_without_it() {
        force_reduced(Some(false));
        let ctx = idle();
        let id = Id::unique("page");
        moves(&ctx, |ctx| appear(ctx, id));
        frame(&ctx, |_| 0.0);
        assert!(frame(&ctx, |ctx| appear(ctx, id)).0 < 1.0);
        force_reduced(Some(true));
    }

    #[test]
    fn slide_and_mix_go_from_start_to_end() {
        assert_eq!((slide(0.0, 8.0), slide(1.0, 8.0), slide(0.5, 8.0)), (8.0, 0.0, 4.0));
        let (a, b) = (Color32::BLACK, Color32::WHITE);
        assert_eq!((mix(a, b, 0.0), mix(a, b, 1.0), mix(a, b, 2.0)), (a, b, b));
    }

    #[test]
    fn a_bezier_curve_goes_from_start_to_end_and_the_fluent_ones_are_as_expected() {
        for curve in [decelerate, accelerate, point_to_point, ease] {
            assert!(curve(0.0).abs() < 1e-3 && (curve(1.0) - 1.0).abs() < 1e-3);
            let steps: Vec<f32> = (0..=20).map(|n| curve(n as f32 / 20.0)).collect();
            assert!(steps.windows(2).all(|w| w[1] >= w[0] - 1e-4), "only forward");
        }
        // Fast out, slow in: far at the start. And the reverse.
        assert!(decelerate(0.25) > 0.6, "{}", decelerate(0.25));
        assert!(accelerate(0.25) < 0.1, "{}", accelerate(0.25));
        // A straight line is the same curve as a straight line.
        assert!((bezier(0.0, 0.0, 1.0, 1.0, 0.3) - 0.3).abs() < 1e-3);
        assert!((bezier(0.25, 0.25, 0.75, 0.75, 0.7) - 0.7).abs() < 1e-3);
    }

    #[test]
    fn only_fluent_has_its_own_feel_and_its_times_are_those_of_winui() {
        use pinus_egui_kit::theme::Preset;
        let feel_of = |preset: Preset| feel(&Tokens::new(&preset.theme(true)));
        let same = |a: Feel, b: Feel| {
            (a.faster, a.fast, a.normal, a.slow, a.appear, a.page)
                == (b.faster, b.fast, b.normal, b.slow, b.appear, b.page)
                && (a.enter)(0.3) == (b.enter)(0.3)
                && (a.leave)(0.3) == (b.leave)(0.3)
        };
        assert!(same(feel_of(Preset::Fluent), FLUENT_FEEL));
        for preset in [Preset::Mac, Preset::Breeze, Preset::Adwaita] {
            assert!(same(feel_of(preset), USUAL_FEEL), "{preset:?}");
        }
        let times = [FLUENT_FEEL.faster, FLUENT_FEEL.fast, FLUENT_FEEL.normal, FLUENT_FEEL.slow];
        assert_eq!(times, [0.083, 0.167, 0.250, 0.333]);
        const { assert!(FLUENT_FEEL.page > USUAL_FEEL.page) };
    }

    #[test]
    fn with_a_feel_things_still_end_and_stop_and_reduced_motion_still_wins() {
        force_reduced(Some(false));
        let ctx = idle();
        let id = Id::unique("fluent row");
        assert_eq!(frame(&ctx, |ctx| hover_with(ctx, id, false, &FLUENT_FEEL)).0, 0.0);
        moves(&ctx, |ctx| hover_with(ctx, id, true, &FLUENT_FEEL));
        assert_eq!(frame(&ctx, |ctx| toggle_with(ctx, id, false, &FLUENT_FEEL)).0, 0.0);
        moves(&ctx, |ctx| toggle_with(ctx, id, true, &FLUENT_FEEL));
        let page = Id::unique("fluent page");
        assert_eq!(frame(&ctx, |ctx| appear_with(ctx, page, &FLUENT_FEEL)), (0.0, true));
        moves(&ctx, |ctx| appear_with(ctx, page, &FLUENT_FEEL));
        force_reduced(Some(true));
        let reduced_ctx = idle();
        assert_eq!(frame(&reduced_ctx, |ctx| toggle_with(ctx, id, true, &FLUENT_FEEL)), (1.0, false));
        assert_eq!(frame(&reduced_ctx, |ctx| appear_with(ctx, Id::unique("p"), &FLUENT_FEEL)), (1.0, false));
    }
}
