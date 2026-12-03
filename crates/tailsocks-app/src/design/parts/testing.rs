//! Draws parts without a window.

use eframe::egui::accesskit::Node;
use eframe::egui::{
    Color32, Context, Event, Key, Modifiers, PointerButton, Pos2, RawInput, Rect, Shape, Ui, Vec2, pos2, vec2,
};
use pinus_egui_kit::theme::Preset;

use crate::design::{Tokens, apply};
use crate::i18n::I18n;

/// The sizes that everything has to work in.
pub const SMALLEST: Vec2 = vec2(560.0, 420.0);
pub const USUAL: Vec2 = vec2(900.0, 620.0);

pub struct Window {
    pub ctx: Context,
    pub t: Tokens,
    pub i18n: I18n,
    pub size: Vec2,
    /// What the last frame drew, with the whole height of its rows.
    pub texts: Vec<(String, Rect)>,
    pub fills: Vec<(Rect, Color32)>,
    /// How many rows each of the texts has.
    pub rows: Vec<usize>,
    /// What a screen reader got from the last frame.
    pub heard: Vec<Node>,
}

impl Window {
    pub fn new(preset: Preset, language: &str, size: Vec2) -> Window {
        let ctx = Context::default();
        ctx.enable_accesskit();
        let t = Tokens::new(&apply(&ctx, preset.theme(true), Default::default()));
        ctx.all_styles_mut(|style| style.animation_time = 0.0);
        let i18n = I18n::new(Some(language));
        let (texts, rows) = (Vec::new(), Vec::new());
        Window { ctx, t, i18n, size, texts, rows, fills: Vec::new(), heard: Vec::new() }
    }

    pub fn frame<R>(&mut self, events: Vec<Event>, mut draw: impl FnMut(&mut Ui, &Tokens, &I18n) -> R) -> R {
        let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, self.size));
        let mut result = None;
        let mut out = self.ctx.run_ui(RawInput { screen_rect, events, ..RawInput::default() }, |ui| {
            result = Some(draw(ui, &self.t, &self.i18n));
        });
        out.textures_delta.clear(); // nothing is painted
        self.texts.clear();
        self.rows.clear();
        self.fills.clear();
        out.shapes.iter().for_each(|shape| self.collect(&shape.shape));
        let update = out.platform_output.accesskit_update.take();
        self.heard = update.map_or(Vec::new(), |update| update.nodes.into_iter().map(|(_, node)| node).collect());
        result.expect("it was drawn")
    }

    fn collect(&mut self, shape: &Shape) {
        match shape {
            Shape::Vec(all) => all.iter().for_each(|shape| self.collect(shape)),
            Shape::Text(text) => {
                let rect = text.galley.rect.translate(text.pos.to_vec2()); // it may be centred
                self.texts.push((text.galley.text().to_owned(), rect));
                self.rows.push(text.galley.rows.len());
            }
            Shape::Rect(rect) => self.fills.push((rect.rect, rect.fill)),
            _ => {}
        }
    }

    /// Where the last frame drew exactly this text.
    pub fn place(&self, text: &str) -> Rect {
        let found = self.texts.iter().rfind(|(shown, _)| shown == text);
        found.unwrap_or_else(|| panic!("no {text:?} in {:?}", self.texts)).1
    }

    pub fn shows(&self, text: &str) -> bool {
        self.texts.iter().any(|(shown, _)| shown.contains(text))
    }

    /// The node with this name.
    pub fn named(&self, name: &str) -> &Node {
        let found = self.heard.iter().find(|node| node.label() == Some(name));
        let all = || self.heard.iter().filter_map(|node| node.label()).collect::<Vec<_>>();
        found.unwrap_or_else(|| panic!("nothing is called {name:?}: {:?}", all()))
    }

    /// Everything is inside of the window, and not cut off at its sides.
    pub fn assert_fits(&self, at: &str) {
        for (text, rect) in &self.texts {
            let fits = rect.left() >= 0.0 && rect.right() <= self.size.x;
            assert!(fits, "{at}: {text:?} is cut off, {rect:?}");
        }
        for node in self.heard.iter().filter(|node| node.label().is_some()) {
            let Some(bounds) = node.bounds() else { continue };
            let fits = bounds.x0 >= -0.5 && bounds.x1 <= f64::from(self.size.x) + 0.5;
            assert!(fits, "{at}: {:?} is cut off, {bounds:?}", node.label());
        }
    }
}

/// A click, each event for its own frame. The last one is the click.
pub fn press(pos: Pos2) -> [Event; 3] {
    let (button, modifiers) = (PointerButton::Primary, Modifiers::NONE);
    let press = |pressed| Event::PointerButton { pos, button, pressed, modifiers };
    [Event::PointerMoved(pos), press(true), press(false)]
}

pub fn key(key: Key) -> Event {
    Event::Key { key, physical_key: None, pressed: true, repeat: false, modifiers: Modifiers::NONE }
}

/// The middle of a node.
pub fn middle(node: &Node) -> Pos2 {
    let bounds = node.bounds().expect("it has a place");
    pos2(((bounds.x0 + bounds.x1) / 2.0) as f32, ((bounds.y0 + bounds.y1) / 2.0) as f32)
}
