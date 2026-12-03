//! The popover at the tray icon: a small window with the state of the
//! accounts, their switches and exit nodes, and a search of the devices. It
//! offers only what the tray menu offers, see [`model`], and every click is a
//! [`Command`] that the shell checks against the menu again.
//!
//! It is a deferred viewport of egui, as the window for sending files (see
//! [`crate::send_window`]), so it works while the main window is hidden. Only
//! the main window makes it, in each of its frames, so the main window is
//! woken whenever the popover changes.

mod draw;
mod flyout;
mod model;
mod place;
pub mod toggles;

use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::time::Instant;

use eframe::egui::emath::TSTransform;
use eframe::egui::{
    CentralPanel, Context, Frame, Id, Key, Popup, ScrollArea, Ui, ViewportBuilder, ViewportCommand, ViewportId,
    WindowLevel, vec2,
};
use pinus_egui_kit::theme::Theme;
use tailsocks_backend::Snapshot;

use crate::design::{Tokens, motion};
use crate::i18n::I18n;
use crate::shell::{Event, Events, Shell};
use crate::tray::Command;
pub use draw::Panel;
use draw::{framed, framed_with};
use flyout::{Dress, material};
use model::{Model, build};
pub use place::{Anchor, Taskbar, gap};
use place::{Life, WIDTH, at, edge, most, opens};

/// How far it moves while it appears.
const SLIDE: f32 = 6.0;
/// The first height, until it knows its own.
const FIRST_HEIGHT: f32 = 360.0;
/// On Windows the kit finds the flyout's window by its title, so no other
/// window may have it.
const TITLE: &str = if cfg!(windows) { "TailSocks tray" } else { "TailSocks" };

fn id() -> ViewportId {
    ViewportId::from_hash_of("the tray popover")
}

/// A panic is already shown, and what it left here can still be drawn.
fn lock<T>(mutex: &Mutex<T>) -> MutexGuard<'_, T> {
    mutex.lock().unwrap_or_else(PoisonError::into_inner)
}

/// Without its own material it must never be see-through like the main window.
fn opaque(theme: &Theme) -> Theme {
    let mut theme = theme.clone();
    theme.window.back = theme.window.back.with_alpha(255);
    theme
}

/// How the flyout appears: the movements of its look, 250 ms on Fluent where
/// WinUI's flyouts take 167 to 250.
fn feel_of(t: &Tokens) -> motion::Feel {
    let feel = motion::feel(t);
    if t.is_fluent() { motion::Feel { appear: 0.25, ..feel } } else { feel }
}

/// The main window makes the popover, so it has to draw, also while it is
/// hidden.
fn wake_main(ctx: &Context) {
    ctx.send_viewport_cmd_to(ViewportId::ROOT, ViewportCommand::RequestPaintWhileHidden);
    ctx.request_repaint_of(ViewportId::ROOT);
}

/// `scale` is how many pixels a point has, as far as it is known.
fn builder(anchor: &Anchor, size: eframe::egui::Vec2, scale: f32) -> ViewportBuilder {
    // No title bar, no Dock or taskbar: the app stays as hidden as it was.
    // Transparent only for its round corners: its frame is opaque.
    ViewportBuilder::default()
        .with_title(TITLE)
        .with_app_id(crate::APP_ID)
        .with_decorations(false)
        .with_resizable(false)
        .with_transparent(true)
        .with_window_level(WindowLevel::AlwaysOnTop)
        .with_taskbar(false)
        .with_active(true)
        .with_inner_size(size)
        .with_position(at(anchor, size, scale))
}

struct Content {
    panel: Panel,
    model: Model,
    grid: toggles::Grid,
    snapshot: Arc<Snapshot>,
    i18n: Arc<I18n>,
    theme: Theme,
    events: Events,
    anchor: Anchor,
    /// Pixels to a point where it is, for an anchor in pixels.
    scale: f32,
    /// Whether the main window may be see-through ([`crate::design::look::Look::through`]),
    /// for acrylic on Windows.
    see_through: bool,
    dress: Dress,
    /// It stays the same while it is open, or egui would change the window.
    builder: ViewportBuilder,
    life: Life,
    /// Of this opening, so that it appears each time.
    appears: Id,
    height: f32,
    focus_asked: bool,
    /// When it closed itself.
    closed: Option<Instant>,
}

impl Content {
    fn close(&mut self, ctx: &Context) {
        self.closed.get_or_insert_with(Instant::now);
        wake_main(ctx);
    }

    fn ui(&mut self, ui: &mut Ui) {
        let ctx = ui.ctx().clone();
        if self.closed.is_some() {
            return; // until the main window removes it
        }
        if !std::mem::replace(&mut self.focus_asked, true) {
            ctx.send_viewport_cmd(ViewportCommand::Focus); // for Escape and the search
        }
        // Escape first empties the search, and closes a list that is open.
        let escape =
            ctx.input(|i| i.key_pressed(Key::Escape)) && self.panel.query.is_empty() && !Popup::is_any_open(&ctx);
        if self.life.closes(ctx.input(|i| i.viewport().focused), escape) {
            return self.close(&ctx);
        }
        let t = Tokens::new(&self.theme);
        // Only a flyout of Windows has a taskbar, and a window to dress.
        let skin = match self.anchor.taskbar {
            Some(_) => {
                let window = flyout::System { title: TITLE };
                self.dress.update(&window, material(t.is_fluent(), self.see_through), self.theme.dark)
            }
            None => flyout::Skin::default(),
        };
        let side = self.anchor.taskbar.map(|bar| edge(bar.monitor, bar.work, self.anchor.icon));
        let shown = motion::appear_with(&ctx, self.appears, &feel_of(&t));
        let below = TSTransform::from_translation(flyout::entrance(side, shown, SLIDE));
        let (mut clicked, mut height) = (None, self.height);
        CentralPanel::default().frame(Frame::NONE).show(ui, |ui| {
            ui.with_visual_transform(below, |ui| {
                ui.multiply_opacity(shown);
                framed_with(ui, &t, skin, |ui| {
                    ui.set_min_height(ui.available_height());
                    let scroll = ScrollArea::vertical().auto_shrink([false, true]);
                    let (accounts, grid) = (&self.snapshot.accounts, &self.grid);
                    let out = scroll.show(ui, |ui| self.panel.ui(ui, &t, &self.i18n, (&self.model, grid), accounts));
                    clicked = out.inner;
                    height = out.content_size.y + 2.0 * (draw::MARGIN + 1.0);
                });
            });
        });
        self.fit(&ctx, height);
        if let Some(clicked) = clicked {
            self.events.send(Event::Popover(clicked.command));
            if clicked.closes {
                self.close(&ctx);
            }
        }
        if let Some(click) = self.panel.toggled.take() {
            let closes = draw::toggle_closes(&click);
            self.events.send(Event::Toggle(click));
            if closes {
                self.close(&ctx);
            }
        }
    }

    /// As high as its content, up to [`place::MOST`] or the room there is,
    /// and still at its place. On Windows its own window knows the scale of
    /// its monitor, which the main window may not.
    fn fit(&mut self, ctx: &Context, height: f32) {
        let scale = ctx.pixels_per_point();
        let height = height.clamp(80.0, most(&self.anchor, scale)).ceil();
        let rescaled = self.anchor.taskbar.is_some() && scale != self.scale;
        if (height - self.height).abs() < 1.0 && !rescaled {
            return;
        }
        (self.height, self.scale) = (height, scale);
        let size = vec2(WIDTH, height);
        ctx.send_viewport_cmd(ViewportCommand::InnerSize(size));
        ctx.send_viewport_cmd(ViewportCommand::OuterPosition(at(&self.anchor, size, scale)));
    }
}

/// Without `content` it is closed, and costs nothing.
#[derive(Default)]
pub struct Popover {
    content: Option<Arc<Mutex<Content>>>,
    /// When it last closed.
    closed: Option<Instant>,
    /// How often it was opened.
    opened: u64,
    /// Its toggles ask the layer, until it closes.
    asks: bool,
}

impl Popover {
    pub fn is_open(&self) -> bool {
        self.content.is_some()
    }

    /// A left click on the tray icon: opens it there, or closes it.
    /// `see_through`: the look lets windows be see-through, which Solid, the
    /// system's transparency switch and high contrast all turn off.
    pub fn clicked(&mut self, ctx: &Context, anchor: Anchor, shell: &mut Shell, theme: &Theme, see_through: bool) {
        if !opens(self.is_open(), self.closed.map(|at| at.elapsed())) {
            return self.close(ctx);
        }
        if ctx.embed_viewports() {
            // There can be no second window, so the main one has to do.
            return shell.events.send(Event::Command(Command::Show));
        }
        toggles::opened(shell);
        self.asks = true;
        let view = shell.backend.view();
        let size = vec2(WIDTH, FIRST_HEIGHT);
        let scale = ctx.pixels_per_point(); // of the main window, until its own is known
        self.opened += 1;
        let content = Content {
            panel: Panel::default(),
            model: build(&view, &shell.i18n, shell.busy()),
            grid: toggles::grid(shell),
            snapshot: view.snapshot.clone(),
            i18n: shell.i18n.clone(),
            theme: opaque(theme),
            events: shell.events.clone(),
            anchor,
            scale,
            see_through,
            dress: Dress::default(),
            builder: builder(&anchor, size, scale),
            life: Life::default(),
            appears: Id::unique(("the tray popover appears", self.opened)),
            height: FIRST_HEIGHT,
            focus_asked: false,
            closed: None,
        };
        self.content = Some(Arc::new(Mutex::new(content)));
        wake_main(ctx);
    }

    pub fn close(&mut self, ctx: &Context) {
        if self.content.take().is_some() {
            self.closed = Some(Instant::now());
            wake_main(ctx); // a frame without it removes the window
        }
    }

    /// Call it in each frame of the main window, also while that is hidden.
    /// The popover gets what is new: answers and snapshots only wake the main
    /// window.
    pub fn show(&mut self, ctx: &Context, shell: &mut Shell, theme: &Theme, through: bool) {
        let Some(shared) = self.content.clone() else {
            if std::mem::take(&mut self.asks) {
                shell.toggles.closed(); // nothing more is asked
            }
            return;
        };
        let mut content = lock(&shared);
        if let Some(at) = content.closed {
            drop(content);
            (self.content, self.closed) = (None, Some(at));
            self.asks = false;
            shell.toggles.closed();
            return; // this frame does not show it, so egui removes it
        }
        toggles::refresh(shell, false);
        let view = shell.backend.view();
        let model = build(&view, &shell.i18n, shell.busy());
        let grid = toggles::grid(shell);
        let theme = opaque(theme);
        let same = content.model == model
            && content.grid == grid
            && content.see_through == through
            && content.theme == theme
            && Arc::ptr_eq(&content.i18n, &shell.i18n)
            && Arc::ptr_eq(&content.snapshot, &view.snapshot);
        if !same {
            (content.model, content.theme, content.i18n) = (model, theme, shell.i18n.clone());
            content.grid = grid;
            content.see_through = through;
            content.snapshot = view.snapshot.clone();
            ctx.request_repaint_of(id());
        }
        let builder = content.builder.clone();
        drop(content);
        ctx.show_viewport_deferred(id(), builder, move |ui, _| lock(&shared).ui(ui));
    }
}

/// The demo page: the same content in a card of the same width, for
/// screenshots and tests. A click does what it does in the popover.
pub fn demo(ui: &mut Ui, shell: &mut Shell, panel: &mut Panel, theme: &Theme) {
    if !shell.toggles.is_open() {
        toggles::opened(shell); // as if it had opened
    }
    toggles::refresh(shell, false);
    let view = shell.backend.view();
    let model = build(&view, &shell.i18n, shell.busy());
    let grid = toggles::grid(shell);
    let t = Tokens::new(&opaque(theme));
    ui.scope(|ui| {
        ui.set_max_width(WIDTH);
        let clicked = framed(ui, &t, |ui| panel.ui(ui, &t, &shell.i18n, (&model, &grid), &view.snapshot.accounts));
        if let Some(clicked) = clicked {
            shell.events.send(Event::Popover(clicked.command));
        }
        if let Some(click) = panel.toggled.take() {
            shell.events.send(Event::Toggle(click));
        }
    });
}

#[cfg(test)]
mod tests {
    use std::sync::Mutex;

    use eframe::egui::{RawInput, Rect, pos2};
    use tailsocks_backend::{Account, Backend, Fake, Link, Process, View};

    use super::*;
    use crate::shell::{Waker, Wish};

    fn shell() -> Shell {
        let account = Account { id: "a1".into(), name: "Home".into(), process: Process::Stopped, ..Account::default() };
        let snapshot = Arc::new(Snapshot { seq: 1, accounts: vec![account], ..Snapshot::default() });
        let fake = Fake { view: Mutex::new(View { link: Link::Connected, snapshot }), ..Fake::default() };
        let backend: Arc<dyn Backend> = Arc::new(fake);
        Shell::new(backend, I18n::new(Some("en")), Waker::default(), None)
    }

    fn anchor() -> Anchor {
        let screen = Rect::from_min_size(pos2(0.0, 25.0), vec2(1440.0, 875.0));
        let icon = Rect::from_min_size(pos2(1300.0, 0.0), vec2(24.0, 24.0));
        Anchor { icon, screen: Some(screen), taskbar: None }
    }

    /// A frame of the main window: whether it wants the popover.
    fn frame(ctx: &Context, popover: &mut Popover, shell: &mut Shell, theme: &Theme) -> bool {
        let mut out = ctx.run_ui(RawInput::default(), |ui| popover.show(ui.ctx(), shell, theme, false));
        out.textures_delta.clear();
        out.viewport_output.contains_key(&id())
    }

    #[test]
    fn it_opens_closes_and_opens_again() {
        let (ctx, mut shell) = (Context::default(), shell());
        ctx.set_embed_viewports(false); // as eframe does
        let theme = pinus_egui_kit::platform::appearance::native_preset().theme(true);
        let mut popover = Popover::default();
        assert!(!frame(&ctx, &mut popover, &mut shell, &theme));
        popover.clicked(&ctx, anchor(), &mut shell, &theme, false);
        assert!(popover.is_open() && frame(&ctx, &mut popover, &mut shell, &theme));
        popover.clicked(&ctx, anchor(), &mut shell, &theme, false);
        assert!(!popover.is_open() && !frame(&ctx, &mut popover, &mut shell, &theme), "a second click closes it");
        popover.clicked(&ctx, anchor(), &mut shell, &theme, false);
        assert!(!popover.is_open(), "too soon: it was that same click");
        popover.closed = None;
        popover.clicked(&ctx, anchor(), &mut shell, &theme, false);
        assert!(popover.is_open());

        // It closed itself, for example on Escape.
        let content = popover.content.clone().unwrap();
        lock(&content).close(&ctx);
        assert!(!frame(&ctx, &mut popover, &mut shell, &theme) && !popover.is_open());
    }

    #[test]
    fn the_flyout_takes_its_feel_from_the_look() {
        use pinus_egui_kit::platform::appearance::native_preset;
        let theme = native_preset().theme(true);
        let (feel, own) = (feel_of(&Tokens::new(&theme)), motion::feel(&Tokens::new(&theme)));
        assert_eq!(feel.faster, own.faster);
        assert_eq!(feel.appear, if Tokens::new(&theme).is_fluent() { 0.25 } else { own.appear });
        let fluent = Tokens::new(&pinus_egui_kit::theme::Preset::Fluent.theme(true));
        assert!(fluent.is_fluent() && feel_of(&fluent).appear == 0.25 && feel_of(&fluent).page == own_fluent_page());
        let mac = Tokens::new(&pinus_egui_kit::theme::Preset::Mac.theme(true));
        assert_eq!(feel_of(&mac).appear, motion::USUAL_FEEL.appear, "other looks keep theirs");
    }

    fn own_fluent_page() -> f32 {
        motion::FLUENT_FEEL.page
    }

    #[test]
    fn without_a_second_window_the_main_one_opens() {
        let (ctx, mut shell) = (Context::default(), shell());
        let theme = pinus_egui_kit::platform::appearance::native_preset().theme(true);
        let mut popover = Popover::default();
        popover.clicked(&ctx, anchor(), &mut shell, &theme, false);
        assert!(!popover.is_open());
        assert_eq!(shell.poll(), [Wish::Show(None)]);
    }
}
