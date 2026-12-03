//! The small window for sending files. It has its own account, theme and
//! place in egui's memory, but what it sends is the same [`Sending`] as on the
//! files page.
//!
//! Files from another program open it without the main window. If no window
//! is open then, it is the app's first one. Nothing else works on Wayland,
//! which cannot hide a first window. It becomes the main window when that is
//! wanted, and the rest of this goes into a second one.
//!
//! The second one is a deferred viewport of egui. With an immediate one, egui
//! ends the app if the system cannot make the window. Here this is noticed,
//! and the files page of the main window does the same.
//!
//! [`Sending`]: files::Sending

use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::time::{Duration, Instant};

use eframe::egui::{
    CentralPanel, Context, Frame, InputState, Margin, Panel, ScrollArea, Ui, ViewportBuilder, ViewportCommand,
    ViewportId,
};
use pinus_egui_kit::theme::Theme;
use tailsocks_backend::{Backend, Link, Snapshot, View};

use crate::design::{Icon, Tokens, Tone, parts};
use crate::i18n::I18n;
use crate::screens::files::{self, Form, Problem, Transfers};
use crate::screens::page;
use crate::shell::Shell;
use crate::ui::{Cx, Page};

pub const MAIN_SIZE: [f32; 2] = [900.0, 620.0];
pub const MAIN_LEAST: [f32; 2] = [560.0, 420.0];
const SIZE: [f32; 2] = [460.0, 560.0];
const LEAST: [f32; 2] = [360.0, 380.0];

/// A new window that has drawn nothing for so long does not work.
const LATE: Duration = Duration::from_secs(5);

fn id() -> ViewportId {
    ViewportId::from_hash_of("the window for sending files")
}

pub fn builder(i18n: &I18n) -> ViewportBuilder {
    // Without its own material it must never be see-through like the main one.
    let window = ViewportBuilder::default().with_title(i18n.t("files-window-title")).with_transparent(false);
    window.with_app_id(crate::APP_ID).with_inner_size(SIZE).with_min_inner_size(LEAST)
}

/// Gives the first window the size and the title of the main one.
pub fn make_main(ctx: &Context) {
    for command in [
        ViewportCommand::Title("TailSocks".into()),
        ViewportCommand::MinInnerSize(MAIN_LEAST.into()),
        ViewportCommand::InnerSize(MAIN_SIZE.into()),
    ] {
        ctx.send_viewport_cmd_to(ViewportId::ROOT, command);
    }
}

/// egui draws the first window only if it is needed. This makes sure that it
/// does, also while that window is minimized, because it must say in each of
/// its frames that there is a second one.
fn wake_first(ctx: &Context) {
    let hidden = ctx.input(|i| i.raw.viewports.get(&ViewportId::ROOT).and_then(|w| w.visible())) == Some(false);
    if hidden {
        ctx.send_viewport_cmd_to(ViewportId::ROOT, ViewportCommand::RequestPaintWhileHidden);
    }
    ctx.request_repaint_of(ViewportId::ROOT);
}

/// Whether the system has made the second window: then its scale is known.
/// `None` is not yet.
fn made(ctx: &Context) -> Option<bool> {
    ctx.input(|i| i.raw.viewports.get(&id()).map(|window| window.native_pixels_per_point.is_some()))
}

#[derive(Clone, Copy, Debug, Default, PartialEq)]
enum Closing {
    #[default]
    No,
    /// As soon as the layer has the files. If it refuses them, the window
    /// stays and says why.
    Waits,
    Now,
}

struct Content {
    sending: files::Shared,
    form: Form,
    transfers: Transfers,
    backend: Arc<dyn Backend>,
    i18n: Arc<I18n>,
    /// An opaque one.
    theme: Theme,
    account: Option<String>,
    /// How many messages only the main window would show.
    notices: usize,
    /// What the main window has to show.
    wanted: Option<(Page, Option<String>)>,
    closing: Closing,
    /// See [`Content::close_clicked`].
    clicked: bool,
    drawn: bool,
}

/// A panic is already shown, and what it left here can still be drawn.
fn lock<T>(mutex: &Mutex<T>) -> MutexGuard<'_, T> {
    mutex.lock().unwrap_or_else(PoisonError::into_inner)
}

fn opaque(theme: &Theme) -> Theme {
    let mut theme = theme.clone();
    theme.window.back = theme.window.back.with_alpha(255);
    theme
}

impl Content {
    /// May be called again for the same click.
    fn close(&mut self) {
        if self.closing == Closing::No {
            let waits = lock(&self.sending).is_asking();
            self.closing = if waits { Closing::Waits } else { Closing::Now };
        }
    }

    /// Both windows tell this what they see of the second one's close button.
    /// The click stays there until that window is drawn, so a minimized one
    /// keeps it. It must not count again after the layer has refused the
    /// files, because then nobody would see why.
    fn close_clicked(&mut self, clicked: bool) {
        if clicked && !self.clicked {
            self.close();
        }
        self.clicked = clicked;
    }

    fn is_closed(&mut self) -> bool {
        if self.closing == Closing::Waits {
            let mut sending = lock(&self.sending);
            sending.poll(); // if the form has not done it
            if !sending.is_asking() {
                self.closing = if sending.failed() { Closing::No } else { Closing::Now };
            }
        }
        self.closing == Closing::Now
    }

    fn waits(&self) -> bool {
        self.transfers.waits() || lock(&self.sending).waits()
    }

    fn ui(&mut self, ui: &mut Ui) {
        self.drawn = true;
        let ctx = ui.ctx().clone();
        let clicked = ctx.input(|i| i.viewport().close_requested());
        self.close_clicked(clicked);
        if clicked {
            wake_first(&ctx);
        }
        let view = self.backend.view();
        let accounts = &view.snapshot.accounts;
        if !accounts.iter().any(|a| Some(&a.id) == self.account.as_ref()) {
            self.account = accounts.first().map(|a| a.id.clone());
        }
        let (shared, mut page) = (self.sending.clone(), Page::Files);
        let mut sending = lock(&shared);
        let before = sending.version();
        sending.take_dropped(&ctx);
        let closes = self.closing == Closing::Waits;
        let (mut close_now, mut open_main) = (false, false);
        let t = Tokens::new(&self.theme);
        let mut cx = Cx {
            backend: &self.backend,
            view: &view,
            i18n: &self.i18n,
            theme: &self.theme,
            account: &mut self.account,
            page: &mut page,
        };

        let (frame, side) = (Frame::new().fill(t.layer), t.side(true));
        let bar = Panel::top("header").show_separator_line(t.is_mac());
        bar.frame(frame.inner_margin(Margin::symmetric(side, 0)))
            .show(ui, |ui| page::header(ui, &mut cx, "files-window-title", true, |_| {}));
        let bar = Panel::bottom("closing").show_separator_line(true);
        bar.frame(frame.inner_margin(Margin::symmetric(side, 8))).show(ui, |ui| {
            let (text, about) = if closes {
                ("files-window-asking", "files-window-asking-info")
            } else {
                ("files-window-close", "files-window-close-info")
            };
            let about = |ui: &mut Ui| _ = parts::info(ui, &t, cx.i18n, &cx.t("files-window-title"), &cx.t(about));
            page::row(ui, about, |ui| match closes {
                true => parts::waiting(ui, &cx.t(text)),
                false => parts::hint(ui, &t, &cx.t(text)),
            });
            if !closes {
                return;
            }
            close_now = ui.add(parts::button(&t, &cx.t("files-window-close-now"), false)).clicked();
        });
        let (form, transfers, notices) = (&mut self.form, &mut self.transfers, self.notices);
        let central = CentralPanel::default().frame(frame.inner_margin(Margin::symmetric(side, 8)));
        central.show(ui, |ui| {
            ScrollArea::vertical().auto_shrink(false).show(ui, |ui| {
                ui.set_max_width(ui.available_width() - 12.0); // the scroll bar lies over the rest
                open_main = news(ui, &cx, &t, notices);
                form.ui(ui, &mut cx, &mut sending);
                let account = view.snapshot.accounts.iter().find(|a| Some(&a.id) == cx.account.as_ref());
                let Some(account) = account else { return };
                ui.add_space(12.0);
                match &account.taildrop {
                    Some(taildrop) => {
                        let all: Vec<_> = taildrop.sends.iter().collect();
                        transfers.ui(ui, &cx, account, &all);
                    }
                    None => {
                        let (title, why) = (cx.t("files-old"), cx.t("files-no-taildrop"));
                        parts::empty_state(ui, &t, Icon::Info, &title, &why, None);
                    }
                }
            });
            files::drop_hint(ui, &cx);
        });

        let changed = sending.version() != before;
        drop(sending);
        if close_now {
            self.closing = Closing::Now;
        }
        if open_main {
            page = Page::Home;
        }
        if page != Page::Files {
            self.wanted = Some((page, self.account.clone()));
        }
        // The main window may show the same, and only it closes this one.
        if changed || close_now || self.wanted.is_some() {
            wake_first(&ctx);
        }
    }
}

/// What can only be changed in the main window. Says whether to open it.
fn news(ui: &mut Ui, cx: &Cx, t: &Tokens, notices: usize) -> bool {
    let mut open = false;
    let mut show = |ui: &mut Ui, tone: Tone, text: &str, detail: &str| {
        open |= parts::notice(ui, t, tone, text, |ui| {
            if !detail.is_empty() {
                parts::hint(ui, t, detail);
            }
            ui.add(parts::button(t, &cx.t("files-window-main"), false)).clicked()
        });
        ui.add_space(8.0);
    };
    match &cx.view.link {
        Link::Connected if cx.view.snapshot.accounts.is_empty() => {
            show(ui, Tone::Info, &cx.t("files-window-no-account"), "");
        }
        Link::Connected => {}
        Link::Connecting => show(ui, Tone::Unknown, &cx.t("app-link-connecting"), ""),
        Link::Stopped => show(ui, Tone::Unknown, &cx.t("app-link-stopped"), ""),
        Link::WrongVersion(why) => show(ui, Tone::Unknown, &cx.t("app-link-version"), why),
        Link::Failed(why) => show(ui, Tone::Unknown, &cx.t("app-link-failed"), why),
    }
    if notices > 0 {
        show(ui, Tone::Warn, &cx.i18n.tf("files-window-notices", &[("count", notices.into())]), "");
    }
    open
}

/// What the app has to do.
#[derive(Debug, PartialEq)]
pub enum Happened {
    /// It is closed. `first` if it was the first window, which then shows
    /// nothing any more.
    Closed { first: bool },
    /// Show this page in the main window, with this account.
    Main(Page, Option<String>),
}

/// Without `content` it is closed, and costs nothing.
#[derive(Default)]
pub struct SendWindow {
    content: Option<Arc<Mutex<Content>>>,
    /// It is the app's first window.
    first: bool,
    /// The system could not make a second window. It is not tried again until
    /// there is a new first one.
    failed: bool,
    /// Since when the system has been asked for the second window, and in how
    /// many frames.
    asked: Option<(Instant, u8)>,
    /// What the second window has got.
    told: Option<(Link, Arc<Snapshot>, u64)>,
}

impl SendWindow {
    pub fn is_open(&self) -> bool {
        self.content.is_some()
    }

    pub fn is_first(&self) -> bool {
        self.first && self.is_open()
    }

    fn make(&mut self, shell: &mut Shell, theme: &Theme, account: Option<String>) {
        shell.send_open = true;
        self.content = Some(Arc::new(Mutex::new(Content {
            sending: shell.sending.clone(),
            form: Form::default(),
            transfers: Transfers::default(),
            backend: shell.backend.clone(),
            i18n: shell.i18n.clone(),
            theme: opaque(theme),
            account,
            notices: 0,
            wanted: None,
            closing: Closing::No,
            clicked: false,
            drawn: false,
        })));
        (self.asked, self.told) = (None, None);
    }

    /// In the first window, which was made with [`builder`].
    pub fn open_first(&mut self, shell: &mut Shell, theme: &Theme, account: Option<String>) {
        self.first = true;
        self.make(shell, theme, account);
    }

    /// Opens it, or brings it to the front. What was chosen before stays, so
    /// files from another start are added. `false` means that there can be no
    /// second window: then the files page has to do it, and says so.
    pub fn open(&mut self, ctx: &Context, shell: &mut Shell, theme: &Theme, account: Option<String>) -> bool {
        if let Some(content) = &self.content {
            lock(content).closing = Closing::No; // there may be new files
            self.to_front(ctx);
            return true;
        }
        if self.failed || ctx.embed_viewports() {
            lock(&shell.sending).problem(Problem::NoWindow);
            return false;
        }
        self.first = false;
        self.make(shell, theme, account);
        wake_first(ctx);
        true
    }

    fn to_front(&self, ctx: &Context) {
        let id = if self.first { ViewportId::ROOT } else { id() };
        for command in [ViewportCommand::Minimized(false), ViewportCommand::Focus] {
            ctx.send_viewport_cmd_to(id, command);
        }
        ctx.request_repaint_of(id);
    }

    /// The first window becomes the main one, and this gets its own.
    pub fn become_second(&mut self, ctx: &Context) {
        (self.first, self.asked) = (false, None);
        if let Some(content) = &self.content {
            lock(content).drawn = false;
        }
        make_main(ctx);
        wake_first(ctx);
    }

    /// It may take until the layer has answered. See [`SendWindow::update`].
    pub fn close(&self) {
        if let Some(content) = &self.content {
            lock(content).close();
        }
    }

    /// Call it whenever the first window runs, also while that is hidden. A
    /// second window is told what is new: answers and snapshots only wake the
    /// first one. `notices` are those that no other window shows.
    pub fn update(&mut self, ctx: &Context, view: &View, notices: usize) -> Option<Happened> {
        let shared = self.content.clone()?;
        let mut content = lock(&shared);
        // A minimized window does not run, so it cannot see this itself.
        if !self.first {
            let clicked = |i: &InputState| i.raw.viewports.get(&id()).is_some_and(|w| w.close_requested());
            content.close_clicked(ctx.input(clicked));
        }
        let waited = content.closing == Closing::Waits;
        let closed = content.is_closed();
        if waited && content.closing == Closing::No {
            self.to_front(ctx); // the user must see why nothing is sent
        }
        if closed {
            let first = self.first;
            (self.content, self.asked, self.told, self.first) = (None, None, None, false);
            wake_first(ctx); // a frame without it removes a second one
            return Some(Happened::Closed { first });
        }
        if let Some((page, account)) = content.wanted.take() {
            return Some(Happened::Main(page, account));
        }
        let more = std::mem::replace(&mut content.notices, notices) != notices;
        let waits = content.waits();
        drop(content);
        self.tell(ctx, view, more || waits);
        None
    }

    /// The same without a window to close. Call it after the main window is
    /// drawn, where the user may have changed what is sent.
    pub fn tell(&mut self, ctx: &Context, view: &View, anyway: bool) {
        let Some(content) = self.content.as_ref().filter(|_| !self.first) else { return };
        if made(ctx) != Some(true) {
            return; // egui would keep the request and never send it again
        }
        let version = lock(&lock(content).sending).version();
        let same = self.told.as_ref().is_some_and(|(link, snapshot, told)| {
            *link == view.link && Arc::ptr_eq(snapshot, &view.snapshot) && *told == version
        });
        if !same || anyway {
            self.told = Some((view.link.clone(), view.snapshot.clone(), version));
            ctx.request_repaint_of(id());
        }
    }

    /// Call it in each frame of the first window, also while that is hidden.
    /// `false` means that the system could not make the window. Then it is
    /// closed, and the files page has to do the same.
    pub fn show(&mut self, ctx: &Context, shell: &mut Shell, theme: &Theme) -> bool {
        let Some(shared) = self.content.clone() else { return true };
        let drawn = {
            let (mut content, theme) = (lock(&shared), opaque(theme));
            if content.theme != theme || !Arc::ptr_eq(&content.i18n, &shell.i18n) {
                (content.theme, content.i18n) = (theme, shell.i18n.clone());
                self.told = None;
            }
            content.drawn
        };
        if self.first {
            return true;
        }
        let (since, frames) = self.asked.unwrap_or((Instant::now(), 0));
        if !drawn && (made(ctx) == Some(false) || since.elapsed() >= LATE) {
            (self.content, self.asked, self.told, self.failed) = (None, None, None, true);
            shell.send_open = false;
            lock(&shell.sending).problem(Problem::NoWindow);
            return false;
        }
        self.asked = Some((since, frames.saturating_add(1)));
        if frames < 2 {
            ctx.request_repaint(); // to see whether there is a window
        } else if !drawn {
            ctx.request_repaint_after(LATE);
        }
        ctx.show_viewport_deferred(id(), builder(&shell.i18n), move |ui, _| lock(&shared).ui(ui));
        true
    }

    /// Draws it in the first window.
    pub fn draw_first(&self, ui: &mut Ui) {
        if let Some(content) = &self.content {
            lock(content).ui(ui);
        }
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{
        Event, FullOutput, Modifiers, PointerButton, Pos2, RawInput, Rect, Shape, ViewportEvent, ViewportInfo, pos2,
    };
    use tailsocks_backend::protocol::{Send, SendState, Taildrop};
    use tailsocks_backend::{Account, Call, Error, Fake, Node, Reply};

    use super::*;
    use crate::screens::nodes::testing::{account, node};
    use crate::shell::Waker;

    /// Answers only when the test says so.
    #[derive(Default)]
    struct Slow {
        fake: Fake,
        replies: Mutex<Vec<Reply>>,
    }

    impl Backend for Slow {
        fn view(&self) -> View {
            self.fake.view()
        }

        fn call(&self, call: Call, reply: Reply) {
            self.fake.calls.lock().unwrap().push(call);
            self.replies.lock().unwrap().push(reply);
        }

        fn reconnect(&self) {}
    }

    /// What eframe does for both windows, without a system.
    struct Windows {
        ctx: Context,
        backend: Arc<Slow>,
        shell: Shell,
        theme: Theme,
        send: SendWindow,
        happened: Vec<Happened>,
        shown: Vec<bool>,
        time: f64,
        /// What the system says about the second window.
        info: Option<ViewportInfo>,
        /// Of the second window.
        size: [f32; 2],
        texts: Vec<(String, Rect)>,
    }

    fn own_file() -> String {
        std::env::current_exe().unwrap().to_str().unwrap().to_owned()
    }

    fn accounts() -> Vec<Account> {
        let mut first = account(0);
        first.peers = vec![Node { taildrop: "available".into(), ..node("n1", "phone", "android", 1, true) }];
        first.taildrop = Some(Taildrop { folder: "/files".into(), ..Taildrop::default() });
        let second = Account { id: "a2".into(), name: "Work".into(), ..first.clone() };
        vec![first, second]
    }

    impl Windows {
        fn new(accounts: Vec<Account>) -> Windows {
            let snapshot = Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() });
            let view = View { link: Link::Connected, snapshot };
            let fake = Fake { view: Mutex::new(view), ..Fake::default() };
            let backend = Arc::new(Slow { fake, ..Slow::default() });
            let ctx = Context::default();
            ctx.set_embed_viewports(false); // as eframe does
            Windows {
                ctx,
                shell: Shell::new(backend.clone(), I18n::new(Some("en")), Waker::default(), None),
                backend,
                theme: pinus_egui_kit::platform::appearance::native_preset().theme(true),
                send: SendWindow::default(),
                happened: Vec::new(),
                shown: Vec::new(),
                time: 0.0,
                info: None,
                size: SIZE,
                texts: Vec::new(),
            }
        }

        fn opened(accounts: Vec<Account>, files: &[&str]) -> Windows {
            let mut windows = Windows::new(accounts);
            windows.choose(files);
            assert!(windows.open());
            windows.first();
            windows.info = Some(ViewportInfo { native_pixels_per_point: Some(1.0), ..ViewportInfo::default() });
            windows
        }

        fn choose(&self, files: &[&str]) {
            lock(&self.shell.sending).choose(files.iter().map(|file| file.to_string()));
        }

        fn open(&mut self) -> bool {
            self.send.open(&self.ctx, &mut self.shell, &self.theme, Some("a1".into()))
        }

        fn input(&mut self, id: ViewportId, size: [f32; 2], events: Vec<Event>) -> RawInput {
            self.time += 0.1;
            let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, size.into()));
            let mut input =
                RawInput { viewport_id: id, screen_rect, time: Some(self.time), events, ..RawInput::default() };
            input.viewports.entry(ViewportId::ROOT).or_default();
            if let Some(info) = &self.info {
                input.viewports.insert(super::id(), info.clone());
            }
            input
        }

        fn run_first(&mut self) -> FullOutput {
            let input = self.input(ViewportId::ROOT, MAIN_SIZE, vec![]);
            let view = self.backend.view();
            let mut out = self.ctx.run_ui(input, |ui| {
                let ctx = ui.ctx().clone();
                self.happened.extend(self.send.update(&ctx, &view, 0));
                self.shown.push(self.send.show(&ctx, &mut self.shell, &self.theme));
                self.send.tell(&ctx, &view, false);
            });
            out.textures_delta.clear(); // nothing is painted
            out
        }

        /// A frame of the first window. Says whether it wants the second one,
        /// and whether that has to be drawn.
        fn first(&mut self) -> (bool, bool) {
            let out = self.run_first();
            let second = out.viewport_output.get(&id());
            (second.is_some(), second.is_some_and(|window| window.repaint_delay.is_zero()))
        }

        /// A frame of both windows. The second one is drawn as egui kept it.
        /// `None` if it is not there.
        fn second(&mut self, events: Vec<Event>) -> Option<FullOutput> {
            let out = self.run_first();
            let draw = out.viewport_output.get(&id())?.viewport_ui_cb.clone()?;
            let input = self.input(id(), self.size, events);
            let mut out = self.ctx.run_ui(input, &*draw);
            out.textures_delta.clear();
            if let Some(info) = &mut self.info {
                info.events.clear(); // as eframe does after a frame
            }
            self.texts.clear();
            for clipped in &out.shapes {
                collect(&clipped.shape, clipped.clip_rect, &mut self.texts);
            }
            Some(out)
        }

        fn settle(&mut self) {
            (0..4).for_each(|_| drop(self.second(vec![])));
        }

        fn shows(&self, text: &str) -> bool {
            self.texts.iter().any(|(t, _)| t.contains(text))
        }

        fn click(&mut self, text: &str) {
            self.settle();
            let place = self.texts.iter().find(|(t, _)| t == text);
            let pos = place.unwrap_or_else(|| panic!("no {text:?} in {:?}", self.texts)).1.center();
            let modifiers = Modifiers::NONE;
            let press = |pressed| Event::PointerButton { pos, button: PointerButton::Primary, pressed, modifiers };
            for event in [Event::PointerMoved(pos), press(true), press(false), Event::PointerMoved(pos2(1.0, 1.0))] {
                self.second(vec![event]);
            }
        }

        fn close(&mut self) {
            let info = self.info.as_mut().expect("there is a window");
            info.events.push(ViewportEvent::Close);
        }

        fn sent(&self) -> Vec<(String, Vec<String>)> {
            let calls = self.backend.fake.calls.lock().unwrap();
            let sent = |call: &Call| match call {
                Call::TaildropSend { id, files, .. } => Some((id.clone(), files.clone())),
                _ => None,
            };
            calls.iter().filter_map(sent).collect()
        }

        fn answer(&self, answer: Result<serde_json::Value, Error>) {
            let reply = self.backend.replies.lock().unwrap().remove(0);
            reply(answer);
        }
    }

    /// What can be seen, with the place of all of it.
    fn collect(shape: &Shape, clip: Rect, out: &mut Vec<(String, Rect)>) {
        match shape {
            Shape::Vec(shapes) => shapes.iter().for_each(|shape| collect(shape, clip, out)),
            Shape::Text(text) => {
                let rect = text.visual_bounding_rect();
                if rect.intersect(clip).is_positive() {
                    out.push((text.galley.text().to_owned(), rect));
                }
            }
            _ => {}
        }
    }

    fn refused() -> Error {
        Error { reason_code: String::new(), code: "failed".into(), message: "the disk".into() }
    }

    #[test]
    fn it_shows_the_files_and_sends_only_after_both_clicks() {
        let file = own_file();
        let mut windows = Windows::opened(accounts(), &[&file]);
        windows.settle();
        let name = std::path::Path::new(&file).file_name().unwrap().to_str().unwrap().to_owned();
        assert!(windows.shows("Choose a device.") && windows.shows("goes on"), "{:?}", windows.texts);
        assert!(windows.shows(&name), "{:?}", windows.texts);
        windows.click("Send");
        windows.click("phone");
        assert!(windows.sent().is_empty());
        windows.click("Send to phone");
        assert_eq!(windows.sent(), [("a1".to_owned(), vec![file])]);
        windows.answer(Ok(serde_json::Value::Null));
        windows.settle();
        assert!(lock(&windows.shell.sending).paths().is_empty() && windows.send.is_open());
        assert!(windows.happened.is_empty() && windows.shown.iter().all(|shown| *shown));
    }

    #[test]
    fn a_second_start_adds_its_files() {
        let mut windows = Windows::opened(accounts(), &["/a"]);
        windows.choose(&["/b", "/a"]);
        assert!(windows.open());
        windows.settle();
        assert!(windows.shows("Chosen: 2"), "{:?}", windows.texts);
        assert_eq!(lock(&windows.shell.sending).paths(), ["/a", "/b"]);
    }

    /// Neither of them changes the other.
    #[test]
    fn it_has_its_own_account() {
        let mut windows = Windows::opened(accounts(), &["/a"]);
        windows.settle();
        windows.click("Personal");
        windows.click("Work: Connected");
        let content = windows.send.content.clone().unwrap();
        assert_eq!(lock(&content).account.as_deref(), Some("a2"));
        assert!(windows.open(), "it is only brought to the front");
        assert_eq!(lock(&content).account.as_deref(), Some("a2"));
    }

    #[test]
    fn transfers_go_on_when_it_is_closed() {
        let mut all = accounts();
        let send = Send { id: "S1".into(), name: "a.iso".into(), state: SendState::Sending, ..Send::default() };
        all[0].taildrop.as_mut().unwrap().sends = vec![send];
        let mut windows = Windows::opened(all, &[]);
        windows.settle();
        assert!(windows.shows("a.iso") && windows.shows("sending · to"), "{:?}", windows.texts);
        windows.close();
        assert!(!windows.first().0, "egui removes the window");
        assert_eq!(windows.happened, [Happened::Closed { first: false }]);
        assert!(!windows.send.is_open() && windows.backend.fake.calls.lock().unwrap().is_empty());
        assert_eq!(windows.first(), (false, false), "it costs nothing any more");
    }

    /// Otherwise nobody would learn that nothing is sent.
    #[test]
    fn it_stays_until_the_layer_has_the_files() {
        for (answer, closes) in [(Ok(serde_json::Value::Null), true), (Err(refused()), false)] {
            let mut windows = Windows::opened(accounts(), &[&own_file()]);
            windows.click("phone");
            windows.click("Send to phone");
            windows.close();
            windows.settle();
            assert!(windows.happened.is_empty() && windows.shows("Close without waiting"), "{:?}", windows.texts);
            windows.answer(answer);
            windows.settle();
            assert_eq!(windows.happened.len(), usize::from(closes));
            assert_eq!(windows.send.is_open(), !closes);
            if !closes {
                assert!(windows.shows("the disk") && !windows.shows("Close without waiting"));
                windows.close();
                windows.first();
                assert!(!windows.send.is_open(), "the user has seen the old error");
            }
        }
    }

    #[test]
    fn it_can_be_closed_without_the_answer() {
        let mut windows = Windows::opened(accounts(), &[&own_file()]);
        windows.click("phone");
        windows.click("Send to phone");
        windows.close();
        windows.click("Close without waiting");
        windows.first();
        assert_eq!(windows.happened, [Happened::Closed { first: false }]);
    }

    /// It gets no frames then, so the first window has to see it.
    #[test]
    fn a_minimized_one_can_be_closed() {
        let mut windows = Windows::opened(accounts(), &[]);
        windows.settle();
        windows.info.as_mut().unwrap().minimized = Some(true);
        windows.close();
        assert!(!windows.first().0);
        assert_eq!(windows.happened, [Happened::Closed { first: false }]);
    }

    /// The click that closes it is still there, because it was not drawn.
    #[test]
    fn a_minimized_one_comes_back_if_the_files_are_refused() {
        let mut windows = Windows::opened(accounts(), &[&own_file()]);
        windows.click("phone");
        windows.click("Send to phone");
        windows.info.as_mut().unwrap().minimized = Some(true);
        windows.close();
        windows.first();
        windows.answer(Err(refused()));
        let commands = windows.run_first().viewport_output.remove(&id()).map(|window| window.commands);
        assert!(commands.is_some_and(|all| all.contains(&ViewportCommand::Minimized(false))));
        (0..3).for_each(|_| {
            windows.first();
        });
        assert!(windows.send.is_open() && windows.happened.is_empty());
        windows.settle();
        assert!(windows.send.is_open() && windows.shows("the disk"), "{:?}", windows.texts);
        windows.close();
        windows.first();
        assert!(!windows.send.is_open(), "CONTROL: a new click closes it");
    }

    #[test]
    fn without_a_second_window_the_files_page_does_it() {
        // egui says that there are none.
        let mut windows = Windows::new(accounts());
        windows.ctx.set_embed_viewports(true);
        windows.choose(&["/a"]);
        assert!(!windows.open() && !windows.send.is_open() && !windows.shell.send_open);
        assert_eq!(lock(&windows.shell.sending).problems(), [Problem::NoWindow]);
        assert_eq!(lock(&windows.shell.sending).paths(), ["/a"], "nothing is lost");

        // The system could not make it, so its information is empty.
        let mut windows = Windows::opened(accounts(), &["/a"]);
        assert!(windows.first().0, "CONTROL: there is a window");
        let mut windows = Windows::new(accounts());
        windows.choose(&["/a"]);
        assert!(windows.open() && windows.first().0);
        windows.info = Some(ViewportInfo::default());
        assert!(!windows.first().0, "egui removes it");
        assert_eq!(windows.shown.last(), Some(&false));
        assert!(!windows.send.is_open() && !windows.shell.send_open);
        assert_eq!(lock(&windows.shell.sending).problems(), [Problem::NoWindow]);
        assert_eq!(lock(&windows.shell.sending).paths(), ["/a"], "nothing is lost");
        assert!(!windows.open(), "it is not tried again and again");

        // There is a window, but it never draws anything.
        let mut windows = Windows::opened(accounts(), &["/a"]);
        let long_ago = Instant::now().checked_sub(LATE).expect("the computer has run for some seconds");
        windows.send.asked = Some((long_ago, 3));
        windows.first();
        assert_eq!((windows.shown.last(), windows.send.is_open()), (Some(&false), false));
        let mut windows = Windows::opened(accounts(), &["/a"]);
        windows.settle();
        windows.send.asked = Some((long_ago, 3));
        windows.first();
        assert!(windows.send.is_open(), "CONTROL: this one has drawn something");
    }

    /// Only the first window hears of answers and snapshots.
    #[test]
    fn it_is_drawn_again_for_news_and_not_all_the_time() {
        let mut windows = Windows::opened(accounts(), &["/a"]);
        let calm = |windows: &mut Windows| {
            (0..6).for_each(|_| drop(windows.second(vec![])));
            assert!(!windows.first().1, "there is nothing new");
        };
        calm(&mut windows);
        {
            let mut view = windows.backend.fake.view.lock().unwrap();
            view.snapshot = Arc::new((*view.snapshot).clone());
        }
        assert!(windows.first().1, "a new snapshot");
        calm(&mut windows);
        windows.choose(&["/b"]);
        assert!(windows.first().1, "a file was added elsewhere");
        calm(&mut windows);
        windows.theme = pinus_egui_kit::platform::appearance::native_preset().theme(false);
        assert!(windows.first().1, "another theme");
        calm(&mut windows);
        windows.backend.fake.view.lock().unwrap().link = Link::Stopped;
        assert!(windows.first().1, "no layer");
        windows.settle();
        assert!(windows.shows("Open TailSocks"));
    }

    #[test]
    fn it_opens_the_main_window_where_that_is_needed() {
        let mut windows = Windows::opened(vec![], &["/a"]);
        windows.settle();
        assert!(windows.shows("no account yet"), "{:?}", windows.texts);
        windows.click("Open TailSocks");
        windows.first();
        assert_eq!(windows.happened, [Happened::Main(Page::Home, None)]);
        assert!(windows.send.is_open());
    }

    /// Without any other window it is the first one, and can give way.
    #[test]
    fn the_first_window_becomes_the_main_one() {
        let mut windows = Windows::new(accounts());
        windows.choose(&["/a"]);
        windows.send.open_first(&mut windows.shell, &windows.theme, None);
        assert!(windows.send.is_first() && windows.shell.send_open);
        assert!(!windows.first().0, "there is only one window");
        assert!(windows.open() && windows.send.is_first(), "it is brought to the front");

        windows.send.become_second(&windows.ctx);
        assert!(windows.first().0 && !windows.send.is_first());
        windows.info = Some(ViewportInfo { native_pixels_per_point: Some(1.0), ..ViewportInfo::default() });
        windows.settle();
        assert!(windows.shows("Send files") && windows.send.is_open());
        assert_eq!(lock(&windows.shell.sending).paths(), ["/a"]);

        let mut windows = Windows::new(accounts());
        windows.send.open_first(&mut windows.shell, &windows.theme, None);
        windows.send.close();
        windows.first();
        assert_eq!(windows.happened, [Happened::Closed { first: true }]);
        assert!(!windows.send.is_first());
    }

    /// The main window may be see-through. This one has nothing behind it.
    #[test]
    fn it_is_always_opaque_and_nothing_is_cut_off() {
        let mut windows = Windows::opened(accounts(), &[&own_file(), "/no/such/file"]);
        windows.theme.window.back = windows.theme.window.back.with_alpha(100);
        windows.size = LEAST;
        for language in ["en", "ru"] {
            windows.shell.i18n = Arc::new(I18n::new(Some(language)));
            windows.settle();
            let content = windows.send.content.clone().unwrap();
            assert_eq!(Tokens::new(&lock(&content).theme).base.a(), 255);
            assert!(windows.texts.len() > 5);
            // An empty text has no place.
            for (text, rect) in windows.texts.iter().filter(|(text, _)| !text.is_empty()) {
                assert!(rect.right() <= LEAST[0] && rect.left() >= 0.0, "{language}: {text:?} is at {rect:?}");
            }
        }
        assert_eq!(builder(&windows.shell.i18n).transparent, Some(false));
    }
}
