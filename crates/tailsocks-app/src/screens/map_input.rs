//! What the user does to a map with the mouse, the trackpad and the keyboard,
//! the same for both maps. It only says what was done, in the order that it
//! was done: how that moves a map is up to the map.

use eframe::egui::{Event, EventFilter, Key, MouseWheelUnit, Rect, Response, Ui, Vec2, vec2};

/// How far a key moves a map, in pixels, and how much a key or a button zooms.
pub const KEY_STEP: f32 = 48.0;
pub const ZOOM_STEP: f32 = 1.25;

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Op {
    /// The map follows this many pixels.
    Pan(Vec2),
    /// Zoom by this factor, so that what is under this point stays. The point
    /// is in pixels from the corner of the map.
    Zoom { factor: f32, at: Vec2 },
    /// Show all of it again.
    Home,
}

/// A wheel with steps zooms. A trackpad sends points, and its two fingers move
/// the map, as they do in every other map. A pinch and Ctrl with the wheel
/// zoom too, but egui says those another way.
pub fn wheel(unit: MouseWheelUnit, delta: Vec2, at: Vec2) -> Op {
    match unit {
        MouseWheelUnit::Point => Op::Pan(delta),
        MouseWheelUnit::Line | MouseWheelUnit::Page => Op::Zoom { factor: 1.2f32.powf(delta.y.clamp(-5.0, 5.0)), at },
    }
}

/// What was done to the map in `rect`, which `response` is the background of.
/// The keys only count while it has the focus, and then the arrows are not
/// used to move the focus. While the pointer is over the map, nothing else
/// scrolls under it.
pub fn read(ui: &mut Ui, response: &Response, rect: Rect) -> Vec<Op> {
    let mut ops = Vec::new();
    if response.dragged() {
        ops.push(Op::Pan(response.drag_delta()));
    }
    let middle = rect.size() / 2.0;
    if ui.rect_contains_pointer(rect) {
        let at = ui.input(|i| i.pointer.hover_pos()).map_or(middle, |p| p - rect.min);
        let (pinch, events) = ui.input(|i| (i.zoom_delta(), i.events.clone()));
        if pinch != 1.0 {
            ops.push(Op::Zoom { factor: pinch, at });
        }
        for event in events {
            let Event::MouseWheel { unit, delta, modifiers, .. } = event else { continue };
            if !modifiers.command && !modifiers.ctrl {
                ops.push(wheel(unit, delta, at));
            }
        }
        ui.ctx().input_mut(|i| i.smooth_scroll_delta = Vec2::ZERO);
    }
    if response.has_focus() {
        let id = response.id;
        let keep = EventFilter { tab: false, horizontal_arrows: true, vertical_arrows: true, escape: false };
        ui.memory_mut(|memory| memory.set_focus_lock_filter(id, keep));
        let pressed = |keys: &[Key]| ui.input(|i| keys.iter().any(|key| i.key_pressed(*key)));
        let step = |on: bool| if on { KEY_STEP } else { 0.0 };
        let (left, right) = (pressed(&[Key::ArrowLeft]), pressed(&[Key::ArrowRight]));
        let (up, down) = (pressed(&[Key::ArrowUp]), pressed(&[Key::ArrowDown]));
        let pan = vec2(step(left) - step(right), step(up) - step(down));
        if pan != Vec2::ZERO {
            ops.push(Op::Pan(pan));
        }
        if pressed(&[Key::Plus, Key::Equals]) {
            ops.push(Op::Zoom { factor: ZOOM_STEP, at: middle });
        }
        if pressed(&[Key::Minus]) {
            ops.push(Op::Zoom { factor: 1.0 / ZOOM_STEP, at: middle });
        }
        if pressed(&[Key::Num0, Key::Home]) {
            ops.push(Op::Home);
        }
    }
    ops
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_wheel_with_steps_zooms_and_a_trackpad_moves() {
        let at = vec2(5.0, 6.0);
        let factor = |op| match op {
            Op::Zoom { factor, at: found } => {
                assert_eq!(found, at);
                factor
            }
            other => panic!("{other:?}"),
        };
        assert!(factor(wheel(MouseWheelUnit::Line, vec2(0.0, 1.0), at)) > 1.0);
        assert!(factor(wheel(MouseWheelUnit::Line, vec2(0.0, -1.0), at)) < 1.0);
        assert_eq!(factor(wheel(MouseWheelUnit::Line, Vec2::ZERO, at)), 1.0);
        assert!(factor(wheel(MouseWheelUnit::Page, vec2(0.0, 1e9), at)) < 3.0, "a large wheel is bounded");
        assert_eq!(wheel(MouseWheelUnit::Point, vec2(3.0, -4.0), at), Op::Pan(vec2(3.0, -4.0)));
    }
}
