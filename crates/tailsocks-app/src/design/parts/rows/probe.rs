//! For the tests of the motion of a part: draws it frame after frame, with
//! motion on or off, and says what was filled in each frame.

use eframe::egui::{Color32, Context, Event, Pos2, RawInput, Rect, Shape, Ui, Vec2};
use pinus_egui_kit::theme::Preset;

use crate::design::{Tokens, apply, motion};

pub struct Probe {
    ctx: Context,
    pub t: Tokens,
}

impl Probe {
    /// `moving` is whether motion is on, which tests have off at first.
    pub fn new(preset: Preset, moving: bool) -> Probe {
        motion::force_reduced(Some(!moving));
        let ctx = Context::default();
        let t = Tokens::new(&apply(&ctx, preset.theme(true), Default::default()));
        Probe { ctx, t }
    }

    /// One frame. Returns what `draw` returns, and the fills of everything
    /// that was painted, in the order of painting.
    pub fn frame<R>(&self, events: Vec<Event>, mut draw: impl FnMut(&mut Ui, &Tokens) -> R) -> (R, Vec<Color32>) {
        let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, Vec2::new(600.0, 400.0)));
        let mut result = None;
        let mut out = self.ctx.run_ui(RawInput { screen_rect, events, ..RawInput::default() }, |ui| {
            result = Some(draw(ui, &self.t));
        });
        out.textures_delta.clear(); // nothing is painted
        let mut fills = Vec::new();
        out.shapes.iter().for_each(|shape| collect(&shape.shape, &mut fills));
        (result.expect("it was drawn"), fills)
    }

    /// Enough frames for any movement to end. Returns the last fills.
    pub fn settle<R>(&self, mut draw: impl FnMut(&mut Ui, &Tokens) -> R) -> Vec<Color32> {
        let mut last = Vec::new();
        for _ in 0..40 {
            last = self.frame(vec![], &mut draw).1;
        }
        last
    }
}

impl Drop for Probe {
    fn drop(&mut self) {
        motion::force_reduced(Some(true));
    }
}

fn collect(shape: &Shape, fills: &mut Vec<Color32>) {
    match shape {
        Shape::Vec(all) => all.iter().for_each(|shape| collect(shape, fills)),
        Shape::Rect(rect) => fills.push(rect.fill),
        Shape::Circle(circle) => fills.push(circle.fill),
        _ => {}
    }
}
