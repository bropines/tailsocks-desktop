//! Draws the home page without a window.

use std::sync::{Arc, Mutex};
use std::time::Duration;

use eframe::egui::accesskit::Node;
use eframe::egui::{
    Context, Event, Id, Key, Modifiers, OutputCommand, PointerButton, Pos2, RawInput, Rect, ScrollArea, Shape,
    UiBuilder, Vec2, ViewportId, pos2, vec2,
};
use pinus_egui_kit::theme::Preset;
use serde_json::Value;
use tailsocks_backend::{Account, Backend, Call, Fake, Link, Process, Snapshot, View};

use super::Screen;
use super::grid::cell_id;
use crate::apps::Apps;
use crate::general::{General, Given};
use crate::home::layout::{HomeView, Layout, List};
use crate::i18n::I18n;
use crate::ui::{Cx, Page};

pub(super) struct Window {
    pub(super) ctx: Context,
    pub(super) fake: Arc<Fake>,
    pub(super) screen: Screen,
    pub(super) account: Option<String>,
    pub(super) page: Page,
    pub(super) size: Vec2,
    pub(super) language: &'static str,
    pub(super) preset: Preset,
    /// The width of the navigation at the left.
    pub(super) side: f32,
    /// At both sides of the page.
    pub(super) margin: f32,
    /// In seconds. Otherwise egui counts the frames.
    pub(super) time: Option<f64>,
    /// Instead of `fake`.
    pub(super) backend: Option<Arc<dyn Backend>>,
    /// What the last frame drew.
    pub(super) texts: Vec<(String, Rect)>,
    /// The same texts, see [`Window::place`].
    pub(super) rows: Vec<(String, Rect)>,
    /// The same texts with the number of their lines.
    pub(super) lines: Vec<(String, usize)>,
    /// What is filled behind them.
    pub(super) fills: Vec<Rect>,
    /// The filled circles, with what is around them.
    pub(super) circles: Vec<Rect>,
    /// The names for a screen reader, once accesskit is enabled.
    pub(super) heard: Vec<String>,
    /// The same names with their places.
    pub(super) places: Vec<(String, Rect)>,
    /// After what time there is another frame.
    pub(super) next: Duration,
    pub(super) copied: Option<String>,
}

pub(super) fn account(id: &str, name: &str, state: &str) -> Account {
    let (id, name, state) = (id.into(), name.into(), state.into());
    let process = Process::Running;
    Account { id, name, process, state, socks_addr: "127.0.0.1:1055".into(), ..Account::default() }
}

/// What the tiles ask while they can be seen. See `probes.rs`.
pub(super) fn is_question(call: &Call) -> bool {
    matches!(
        call,
        Call::Traffic { .. } | Call::Dns { .. } | Call::Exposure { .. } | Call::Logs { .. } | Call::TunStatus {}
    )
}

/// Empty answers to them, so that they take none of `Fake::answers`.
fn question(call: &Call) -> Option<Result<Value, tailsocks_backend::Error>> {
    let empty = match call {
        Call::Traffic { .. } => serde_json::json!({"devices": []}),
        Call::Dns { .. } => serde_json::json!({"proxies": "system"}),
        Call::Exposure { .. } => serde_json::json!({}),
        // Without a TUN service the switch for the mode is not there.
        Call::TunStatus {} => serde_json::json!({"service": "absent"}),
        Call::Logs { .. } => {
            serde_json::json!({"lines": [], "start": {"file": "", "offset": 0}, "end": {"file": "", "offset": 0}})
        }
        _ => return None,
    };
    Some(Ok(empty))
}

pub(super) fn two() -> Vec<Account> {
    vec![account("a1", "Alpha", "Running"), account("a2", "Beta", "Stopped")]
}

impl Window {
    pub(super) fn new(view: HomeView, accounts: Vec<Account>) -> Window {
        let snapshot = Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() });
        let shown = Mutex::new(View { link: Link::Connected, snapshot });
        let fake = Fake { view: shown, answer: Some(Box::new(question)), ..Fake::default() };
        let general = Arc::new(General::pretended(Given::default()).showing(Some(view)));
        let ctx = Context::default();
        ctx.all_styles_mut(|style| style.animation_time = 0.0);
        Window {
            ctx,
            fake: Arc::new(fake),
            screen: Screen::new(general, Apps::pretended()),
            account: Some("a1".into()),
            page: Page::Home,
            size: vec2(900.0, 2400.0),
            language: "en",
            preset: Preset::Fluent,
            side: 0.0,
            margin: 0.0,
            time: None,
            backend: None,
            texts: Vec::new(),
            rows: Vec::new(),
            lines: Vec::new(),
            fills: Vec::new(),
            circles: Vec::new(),
            heard: Vec::new(),
            places: Vec::new(),
            next: Duration::MAX,
            copied: None,
        }
    }

    pub(super) fn editing(view: HomeView) -> Window {
        Window { page: Page::HomeEdit, ..Window::new(view, two()) }
    }

    pub(super) fn frame(&mut self, events: Vec<Event>) {
        let backend: Arc<dyn Backend> = self.backend.clone().unwrap_or_else(|| self.fake.clone());
        let (view, i18n, theme) = (backend.view(), I18n::new(Some(self.language)), self.preset.theme(true));
        let (screen_rect, time) = (Some(Rect::from_min_size(Pos2::ZERO, self.size)), self.time);
        let mut out = self.ctx.run_ui(RawInput { screen_rect, time, events, ..RawInput::default() }, |ui| {
            let mut cx = Cx {
                backend: &backend,
                view: &view,
                i18n: &i18n,
                theme: &theme,
                account: &mut self.account,
                page: &mut self.page,
            };
            let mut right = ui.max_rect();
            right.min.x += self.side;
            let inside = right.shrink2(vec2(self.margin, 0.0));
            ui.scope_builder(UiBuilder::new().max_rect(inside), |ui| {
                self.screen.header(ui, &mut cx);
                ScrollArea::vertical().auto_shrink(false).show(ui, |ui| {
                    self.screen.worst(ui, &mut cx);
                    self.screen.ui(ui, &mut cx);
                });
            });
        });
        out.textures_delta.clear(); // nothing is painted
        self.next = out.viewport_output.get(&ViewportId::ROOT).map_or(Duration::MAX, |output| output.repaint_delay);
        for command in &out.platform_output.commands {
            if let OutputCommand::CopyText(text) = command {
                self.copied = Some(text.clone());
            }
        }
        if let Some(update) = &out.platform_output.accesskit_update {
            self.heard = update.nodes.iter().filter_map(|(_, node)| node.label()).map(str::to_owned).collect();
            let place = |node: &Node| {
                let (name, bounds) = (node.label()?.to_owned(), node.bounds()?);
                let corner = |x: f64, y: f64| pos2(x as f32, y as f32);
                Some((name, Rect::from_min_max(corner(bounds.x0, bounds.y0), corner(bounds.x1, bounds.y1))))
            };
            self.places = update.nodes.iter().filter_map(|(_, node)| place(node)).collect();
        }
        for all in [&mut self.texts, &mut self.rows] {
            all.clear();
        }
        self.lines.clear();
        self.fills.clear();
        self.circles.clear();
        out.shapes.iter().for_each(|shape| self.collect(&shape.shape));
    }

    pub(super) fn collect(&mut self, shape: &Shape) {
        match shape {
            Shape::Vec(all) => all.iter().for_each(|shape| self.collect(shape)),
            Shape::Text(text) => {
                let shown = || text.galley.text().to_owned();
                self.texts.push((shown(), text.visual_bounding_rect()));
                self.rows.push((shown(), text.galley.rect.translate(text.pos.to_vec2()))); // it may be centred
                self.lines.push((shown(), text.galley.rows.len()));
            }
            Shape::Rect(rect) if rect.fill.a() > 0 => self.fills.push(rect.rect),
            Shape::Circle(circle) if circle.fill.a() > 0 => {
                self.circles.push(Rect::from_center_size(circle.center, Vec2::splat(2.0 * circle.radius)));
            }
            _ => {}
        }
    }

    /// The big round button.
    pub(super) fn power(&mut self) -> Rect {
        self.settle();
        let big: Vec<_> = self.circles.iter().filter(|circle| circle.width() > 80.0).collect();
        assert_eq!(big.len(), 1, "{:?}", self.circles);
        *big[0]
    }

    /// With the whole height of its rows.
    pub(super) fn place(&self, text: &str) -> Rect {
        let found = self.rows.iter().find(|(shown, _)| shown == text);
        found.unwrap_or_else(|| panic!("no {text:?} in {:?}", self.rows)).1
    }

    pub(super) fn settle(&mut self) {
        (0..4).for_each(|_| self.frame(vec![]));
    }

    pub(super) fn shows(&mut self, text: &str) -> bool {
        self.settle();
        self.texts.iter().any(|(shown, _)| shown.contains(text))
    }

    pub(super) fn click_at(&mut self, pos: Pos2) {
        let (button, modifiers) = (PointerButton::Primary, Modifiers::NONE);
        let press = |pressed| Event::PointerButton { pos, button, pressed, modifiers };
        for event in [Event::PointerMoved(pos), press(true), press(false)] {
            self.frame(vec![event]);
        }
        self.settle();
    }

    /// Clicks the last one: a dialog is drawn after the page.
    pub(super) fn click(&mut self, text: &str) {
        self.settle();
        let found = self.texts.iter().rfind(|(shown, _)| shown == text).map(|(_, rect)| rect.center());
        self.click_at(found.unwrap_or_else(|| panic!("no {text:?} in {:?}", self.texts)));
    }

    /// Where something with this name for a screen reader is. Enable accesskit
    /// before.
    pub(super) fn named(&mut self, name: &str) -> Rect {
        self.settle();
        let found = self.places.iter().rfind(|(heard, _)| heard == name);
        found.unwrap_or_else(|| panic!("nothing is called {name:?}: {:?}", self.heard)).1
    }

    pub(super) fn click_named(&mut self, name: &str) {
        let place = self.named(name);
        self.click_at(place.center());
    }

    pub(super) fn root(&self) -> Id {
        Id::unique(("home", self.ctx.viewport_id()))
    }

    pub(super) fn id(&self, list: List, tile: &str) -> Id {
        cell_id(self.root(), list, tile, if list == List::Account { "a1" } else { "" })
    }

    pub(super) fn rect(&mut self, id: Id) -> Rect {
        self.settle();
        self.ctx.read_response(id).expect("it is on the page").rect
    }

    pub(super) fn focus(&mut self, id: Id) {
        self.settle();
        self.ctx.memory_mut(|memory| memory.request_focus(id));
        self.settle();
    }

    pub(super) fn focused(&self) -> Option<Id> {
        self.ctx.memory(|memory| memory.focused())
    }

    pub(super) fn key(&mut self, key: Key, modifiers: Modifiers) {
        self.frame(vec![Event::Key { key, physical_key: None, pressed: true, repeat: false, modifiers }]);
        self.frame(vec![Event::Key { key, physical_key: None, pressed: false, repeat: false, modifiers }]);
        self.settle();
    }

    pub(super) fn tiles(&self, list: List) -> Vec<String> {
        let view = HomeView::ALL.into_iter().find(|view| view.lists().contains(&list)).unwrap();
        let layout = Layout::read(&self.screen.general.settings().home, view);
        layout.shown(list, &["a1", "a2"]).into_iter().map(|tile| tile.id).collect()
    }

    /// Without the questions of the tiles, which change nothing.
    pub(super) fn calls(&self) -> usize {
        self.changes().len()
    }

    pub(super) fn changes(&self) -> Vec<Call> {
        self.fake.calls.lock().unwrap().iter().filter(|call| !is_question(call)).cloned().collect()
    }

    pub(super) fn saved(&self) -> Value {
        self.screen.general.settings().home
    }
}

pub(super) const COMMAND: Modifiers = Modifiers { command: true, ..Modifiers::NONE };
