//! What lives longer than the window: the tray, the calls from its menu, and
//! the messages that the user must see.

use std::path::PathBuf;
use std::sync::mpsc::{Receiver, Sender, channel};
use std::sync::{Arc, Condvar, Mutex};
use std::time::{Duration, Instant, SystemTime};

use eframe::egui;
use serde_json::Value;
use tailsocks_backend::{Backend, Call, Error};

use crate::apps::Apps;
use crate::confirm::{Guard, Guarded};
use crate::errors::Failure;
use crate::general::notify::{self, Noted, Recent, Watch};
use crate::general::sender::Message;
use crate::general::store::NotSaved;
use crate::general::{General, Given};
use crate::hotkeys::{self, Hotkeys};
use crate::i18n::I18n;
use crate::instance::{Files, Request};
use crate::launch::{Launch, Step};
use crate::links;
use crate::popover::{Anchor, toggles};
use crate::program::Program;
use crate::quick::jump::Jump;
use crate::quick::{self, Quick};
use crate::screens::files;
use crate::share::Problem;
use crate::tray::{Busy, Command, Item, Tray, describe};
use crate::ui::Page;
use crate::widgets::{self, Widgets};

/// Closing the window ends its event loop, and opening makes a new one,
/// instead of hiding it: Wayland cannot hide a window. Only on Linux does the
/// tray need no event loop.
pub const CLOSE_TO_HIDE: bool = cfg!(target_os = "linux");

/// Wakes the app from any thread, with or without a window.
#[derive(Clone, Default)]
pub struct Waker(Arc<(Mutex<Wake>, Condvar)>);

#[derive(Default)]
struct Wake {
    window: Option<egui::Context>,
    woken: bool,
}

impl Waker {
    pub fn wake(&self) {
        let mut state = self.0.0.lock().unwrap();
        state.woken = true;
        self.0.1.notify_all();
        let window = state.window.clone();
        drop(state); // egui has its own lock
        if let Some(window) = window {
            window.request_repaint();
        }
    }

    pub fn set_window(&self, window: Option<egui::Context>) {
        self.0.0.lock().unwrap().window = window;
    }

    /// Returns at once if there was a [`Waker::wake`] since the last wait, and
    /// after `limit` in any case.
    fn wait(&self, limit: Option<Duration>) {
        let state = self.0.0.lock().unwrap();
        let mut state = match limit {
            Some(limit) => self.0.1.wait_timeout_while(state, limit, |state| !state.woken).unwrap().0,
            None => self.0.1.wait_while(state, |state| !state.woken).unwrap(),
        };
        state.woken = false;
    }
}

pub enum Event {
    Command(Command),
    /// A left click on the tray icon, where the popover opens.
    TrayClick(Anchor),
    /// A click in the popover. It is done only if the menu offers it now,
    /// because the popover may show what is no longer so.
    Popover(Command),
    Done(Command, Result<Value, Error>),
    /// A click on a notification: a page and the ID of an account.
    Open(Page, String),
    /// A notification could not be shown, for this reason.
    NotSent(String),
    /// Something was not shared.
    Share(Problem),
    /// A click on a quick toggle in the popover. It is done only if the
    /// toggle offers the same now.
    Toggle(toggles::Click),
    /// The answer to a call of a quick toggle.
    ToggleDone(toggles::Kind, Result<(), Failure>),
    /// From another start of the app.
    Request(Request),
    /// The Jump List or the Dock menu does not work, for this reason.
    NoList(String),
    /// A hotkey was pressed.
    Hotkey(Quick),
    /// A widget or a Shortcut has written a request, see [`crate::widgets`].
    #[cfg_attr(not(target_os = "macos"), allow(dead_code))]
    Widgets,
    /// The widgets could not be updated, for this reason.
    NoWidgets(String),
}

/// Sends events to [`Shell::poll`] and wakes the app.
#[derive(Clone)]
pub struct Events {
    sender: Sender<Event>,
    waker: Waker,
}

impl Events {
    pub fn send(&self, event: Event) {
        let _ = self.sender.send(event); // fails only while the app ends
        self.wake();
    }

    pub fn wake(&self) {
        self.waker.wake();
    }
}

/// What the window has to do.
#[derive(Debug, PartialEq)]
pub enum Wish {
    /// With a page and the ID of an account, if it is about one.
    Show(Option<(Page, String)>),
    /// The window for sending, see [`crate::send_window`].
    Send,
    /// The popover at the tray icon, see [`crate::popover`].
    Popover(Anchor),
    Quit,
}

/// What the next first window is.
#[derive(Debug, PartialEq)]
pub enum Open {
    /// The main one, see [`Wish::Show`].
    Main(Option<(Page, String)>),
    /// The one for sending.
    Send,
}

/// What closing the window means.
#[derive(Debug, PartialEq)]
pub enum Closing {
    Hide,
    Quit,
    /// The same, but first the user has to know it. `Err` is why there is no
    /// tray, so that closing means to quit.
    Explain(Result<(), String>),
}

/// Something that went wrong, until the user has seen it.
pub struct Notice {
    /// A message and its variables, so that it follows a new language.
    id: &'static str,
    args: Vec<(&'static str, String)>,
    pub reason: Failure,
}

impl Notice {
    pub fn is(&self, id: &str) -> bool {
        self.id == id
    }

    pub fn title(&self, i18n: &I18n) -> String {
        let args: Vec<_> = self.args.iter().map(|(name, value)| (*name, value.as_str().into())).collect();
        i18n.tf(self.id, &args)
    }
}

/// How long to wait for a tray icon after a hidden start. At login the app may
/// start before the desktop's panel.
const TRAY_TIME: Duration = Duration::from_secs(20);

pub struct Shell {
    pub backend: Arc<dyn Backend>,
    /// The confirmation of important actions that `backend` asks for.
    pub guard: Arc<Guard>,
    pub i18n: Arc<I18n>,
    /// What `i18n` was made from.
    language: Option<String>,
    pub general: Arc<General>,
    pub waker: Waker,
    pub notices: Vec<Notice>,
    pub events: Events,
    received: Receiver<Event>,
    /// See [`Shell::poll_for_later`].
    later: Vec<Wish>,
    /// The data folder. `None` for a demo, which has no tray either.
    root: Option<PathBuf>,
    tray: Option<Result<Tray, String>>,
    tray_error_shown: bool,
    busy: Busy,
    watch: Watch,
    recent: Arc<Recent>,
    not_sent_shown: bool,
    /// What the user may send, in all windows.
    pub sending: files::Shared,
    /// The window for sending is open, or must be opened with the next first
    /// window.
    pub send_open: bool,
    /// A pretended one until `main` sets it.
    pub apps: Apps,
    /// This program. Nothing of it is known until `main` sets it.
    pub own: Program,
    /// The last other one that was started while this one runs, until the
    /// user has seen that.
    pub other: Option<Program>,
    /// When the user was told that the system's proxy leads to accounts that
    /// will stop, and for which account. See [`EXPLAINED`].
    stop_explained: Option<(Instant, String)>,
    /// Where a link leads, until the main window goes there.
    pub link: Option<links::Target>,
    gate: links::Gate,
    /// Whether the layer still has to be started.
    pub launch: Launch,
    /// It is the first app with its data folder. `false` until `main` sets it.
    pub first: bool,
    /// Only on Windows, and only for the app that the system knows.
    jump: Option<Jump>,
    /// The same on every system. A demo has pretended ones.
    hotkeys: Option<Hotkeys>,
    /// Only in the packaged macOS app that the system knows.
    widgets: Option<Widgets>,
    /// The WebDAV proxy as a disk. One that does nothing until `main` sets it.
    pub disks: Arc<crate::disk::Disks>,
    disks_ended: bool,
    /// The quick toggles of the popover.
    pub toggles: toggles::Toggles,
}

/// How long the second choice of "stop all" counts as the answer. Later the
/// user may have forgotten the warning.
const EXPLAINED: Duration = Duration::from_secs(5 * 60);

impl Shell {
    /// Its [`General`] is a pretended one until [`Shell::with`].
    pub fn new(backend: Arc<dyn Backend>, i18n: I18n, waker: Waker, root: Option<PathBuf>) -> Shell {
        let (sender, received) = channel();
        let recent = Arc::new(Recent::default());
        let guard = Guard::new(crate::confirm::system());
        guard.speak(&i18n);
        Shell {
            backend: Arc::new(Noted {
                backend: Arc::new(Guarded { backend, guard: guard.clone() }),
                recent: recent.clone(),
            }),
            guard,
            i18n: Arc::new(i18n),
            language: None,
            general: Arc::new(General::pretended(Given::default())),
            notices: Vec::new(),
            events: Events { sender, waker: waker.clone() },
            waker,
            received,
            later: Vec::new(),
            root,
            tray: None,
            tray_error_shown: false,
            busy: Busy::default(),
            watch: Watch::default(),
            recent,
            not_sent_shown: false,
            sending: files::Shared::default(),
            send_open: false,
            apps: Apps::pretended(),
            own: Program::default(),
            other: None,
            stop_explained: None,
            link: None,
            gate: links::Gate::default(),
            launch: Launch::default(),
            first: false,
            jump: None,
            hotkeys: None,
            widgets: None,
            disks: Arc::default(),
            disks_ended: false,
            toggles: Default::default(),
        }
    }

    /// This is the app of the user's own data folder, and no demo. Only that
    /// one may be known to the system, which has one place for it.
    pub fn is_known_to_system(&self) -> bool {
        self.first && self.root.is_some() && self.general.login_item.is_some()
    }

    /// Makes the Dock menu or the Jump List, and what asks for hotkeys. Call
    /// it with each new window, and on Linux also without one.
    pub fn make_lists(&mut self) {
        if !self.is_known_to_system() {
            if self.general.is_demo() && self.hotkeys.is_none() {
                self.hotkeys = Some(Hotkeys::new(Some(Box::new(hotkeys::Pretended))));
            }
            return;
        }
        self.hotkeys.get_or_insert_with(|| Hotkeys::new(hotkeys::system()));
        self.jump = self.jump.take().or_else(Jump::real);
        #[cfg(target_os = "macos")]
        if let Err(why) = crate::quick::dock::install() {
            self.notice("quick-no-list", why);
        }
        #[cfg(target_os = "macos")]
        self.make_widgets();
    }

    #[cfg(target_os = "macos")]
    fn make_widgets(&mut self) {
        let (Some(root), None) = (&self.root, &self.widgets) else { return };
        let Some(helper) = widgets::mac::helper() else { return };
        match Widgets::new(root, widgets::mac::reload(helper)) {
            Ok(made) => {
                self.widgets = Some(made);
                let events = self.events.clone();
                widgets::mac::watch(move || events.send(Event::Widgets));
            }
            Err(e) => self.notice("widget-problem", e),
        }
    }

    /// Removes the Jump List, when the app quits. The widgets say that it
    /// does not run.
    pub fn end_lists(&mut self) {
        if let Some(jump) = &mut self.jump {
            jump.end();
        }
        if let Some(widgets) = &mut self.widgets {
            widgets.end();
        }
    }

    /// Asks the system for the hotkeys that the user has chosen.
    fn update_hotkeys(&mut self) {
        let Some(hotkeys) = &mut self.hotkeys else { return };
        let (view, chosen) = (self.backend.view(), self.general.store().settings().hotkeys.clone());
        let name = |action: &Quick| quick::name(&self.i18n, &view.snapshot.accounts, action);
        let events = self.events.clone();
        let pressed = move |action| match action {
            Some(action) => events.send(Event::Hotkey(action)),
            None => events.wake(),
        };
        hotkeys.update((&chosen, &view), &self.general.hotkeys, name, pressed);
    }

    /// Shows the actions of the tray menu in the other lists.
    fn update_lists(&mut self, menu: &[Item]) {
        #[cfg(target_os = "macos")]
        crate::quick::dock::update(menu);
        if let Some(jump) = &mut self.jump {
            let events = self.events.clone();
            let tasks = quick::tasks(menu, &self.backend.view(), &self.i18n);
            jump.update(tasks, move |why| events.send(Event::NoList(why)));
        }
        if let Some(widgets) = &mut self.widgets {
            let state = widgets::state::state(&self.backend.view(), &self.i18n, &self.busy);
            let events = self.events.clone();
            if let Err(e) = widgets.update(state, move |why| events.send(Event::NoWidgets(why))) {
                self.events.send(Event::NoWidgets(e.to_string()));
            }
        }
    }

    /// Does the requests of the widgets and Shortcuts as those of the Jump
    /// List: only what the tray menu offers now.
    fn widget_requests(&mut self) -> Vec<Wish> {
        let Some(widgets) = &self.widgets else { return Vec::new() };
        let mut wishes = Vec::new();
        for action in widgets::requests::take(&widgets.requests(), SystemTime::now()) {
            wishes.extend(match action {
                widgets::requests::Action::Quick(quick) => self.ask(quick.command()),
                widgets::requests::Action::ExitNode(command) => self.ask(command),
                widgets::requests::Action::Send(paths) => self.request(Request::files(paths).limited()),
            });
        }
        wishes
    }

    /// Does what was chosen without a look at the tray menu, but only if that
    /// offers it now. Otherwise the user has to see that nothing was done.
    pub(crate) fn ask(&mut self, command: Command) -> Option<Wish> {
        self.notices.retain(|notice| notice.id != "quick-not-now");
        if quick::offers(&describe(&self.backend.view(), &self.i18n, &self.busy).menu, &command) {
            return self.run(command);
        }
        self.notice("quick-not-now", "");
        Some(Wish::Show(None))
    }

    /// Starts the layer if it has waited for what started the app, and it was
    /// nothing from outside. Returns when to call this again. Call it after
    /// [`Shell::poll`].
    pub fn finish_launch(&mut self, ordinary: Option<bool>, now: Instant) -> Option<Duration> {
        match self.launch.step(ordinary, now) {
            Step::Nothing => None,
            Step::Start => {
                self.backend.reconnect();
                None
            }
            Step::Wait(rest) => Some(rest),
        }
    }

    /// `i18n` must have been made from the same [`General::language`]. If the
    /// file of the settings is broken, every page says so.
    pub fn with(mut self, mut general: General) -> Shell {
        self.language = general.language();
        general.confirm = self.guard.clone();
        let broken = general.store().broken().map(str::to_owned);
        if let Some(why) = broken {
            self.notice("general-broken-notice", why);
        }
        self.general = Arc::new(general);
        self
    }

    /// Uses the language that the user has chosen. What is kept does not need
    /// more: notices have only IDs, and the tray compares its texts.
    pub fn update_language(&mut self) {
        let language = self.general.language();
        if language != self.language {
            self.i18n = Arc::new(I18n::new(language.as_deref()));
            self.guard.speak(&self.i18n);
            crate::design::fonts::prefer_cjk(self.i18n.code());
            crate::fatal::speak(language.clone());
            self.language = language;
        }
    }

    /// Does everything but showing the window, which it returns. New files are
    /// added to those that are already chosen. Nothing is shown for a start of
    /// this same program, whose request has already come.
    pub fn request(&mut self, request: Request) -> Option<Wish> {
        if !matches!(request, Request::Show | Request::Started(_)) {
            self.launch.asked();
        }
        let files = match request {
            Request::Show => return Some(Wish::Show(None)),
            Request::Link(link) => return self.follow(&link, Instant::now()),
            Request::Do(quick) => return self.ask(quick.command()),
            Request::Started(program) if program.is_other(&self.own) => {
                self.other = Some(program);
                return Some(Wish::Show(None));
            }
            Request::Started(_) => return None,
            Request::Files(files) => files,
        };
        let mut sending = self.sending.lock().unwrap();
        match files {
            Files::Choose(files) => sending.choose(files),
            Files::TooMany(count) => sending.problem(files::Problem::TooMany(count)),
        }
        Some(Wish::Send)
    }

    /// Nothing happens for a link that comes too soon, see [`links::Gate`],
    /// but there is one notice about all of them. No notice has anything of
    /// the link.
    fn follow(&mut self, link: &str, now: Instant) -> Option<Wish> {
        if !self.gate.lets_in(now) {
            if self.notices.iter().all(|notice| notice.id != "links-many") {
                self.notice("links-many", "");
            }
            return None;
        }
        self.notices.retain(|notice| !notice.id.starts_with("links-"));
        self.link = links::parse(link);
        if self.link.is_none() {
            self.notice("links-unknown", "");
        }
        Some(Wish::Show(None))
    }

    /// Call it when the event loop runs.
    pub fn make_tray(&mut self) {
        if self.root.is_some() && self.tray.is_none() {
            let events = self.events.clone();
            let clicked = events.clone();
            let on_popover = move |anchor| clicked.send(Event::TrayClick(anchor));
            self.tray = Some(Tray::new(move |command| events.send(Event::Command(command)), on_popover));
        }
    }

    pub fn notice(&mut self, title: &'static str, reason: impl ToString) {
        self.notices.push(Notice { id: title, args: Vec::new(), reason: reason.to_string().into() });
    }

    /// The newest problem of each kind stays, also after several clicks. The
    /// window is not brought to the front: the user may be in another program
    /// by now.
    fn not_shared(&mut self, problem: Problem) {
        let (id, args, reason) = match problem {
            Problem::Missing(path) => ("share-missing", vec![("path", path.display().to_string())], String::new()),
            Problem::NoMenu => ("share-none", vec![("os", std::env::consts::OS.into())], String::new()),
            Problem::NoAnswer => ("share-no-answer", vec![], String::new()),
            Problem::Failed(why) => ("share-failed", vec![], why),
        };
        self.notices.retain(|notice| notice.id != id);
        self.notices.push(Notice { id, args, reason: reason.into() });
    }

    /// Handles what has happened since the last time.
    pub fn poll(&mut self) -> Vec<Wish> {
        let mut wishes = std::mem::take(&mut self.later);
        // Once per run: this computer cannot confirm, so the action went on.
        if let Some(why) = self.guard.take_unable() {
            self.notice("confirm-no-os", why);
        }
        while let Ok(event) = self.received.try_recv() {
            match event {
                Event::Command(command) => {
                    if let Some(Ok(tray)) = &mut self.tray {
                        tray.clicked();
                    }
                    wishes.extend(self.run(command));
                }
                Event::TrayClick(anchor) => wishes.push(Wish::Popover(anchor)),
                Event::Popover(command) => {
                    if let Some(Ok(tray)) = &mut self.tray {
                        tray.clicked();
                    }
                    wishes.extend(self.ask(command));
                }
                Event::Done(command, result) => wishes.extend(self.done(command, result)),
                Event::Open(page, account) => wishes.push(Wish::Show(Some((page, account)))),
                Event::NotSent(why) if !self.not_sent_shown => {
                    self.not_sent_shown = true;
                    self.notice("general-notifications-not-sent", why);
                }
                Event::NotSent(_) => {}
                Event::Share(problem) => self.not_shared(problem),
                Event::Toggle(click) => {
                    if let Some(Ok(tray)) = &mut self.tray {
                        tray.clicked();
                    }
                    wishes.extend(toggles::click(self, click));
                }
                Event::ToggleDone(kind, result) => toggles::done(self, kind, result),
                Event::Request(request) => wishes.extend(self.request(request)),
                Event::Hotkey(action) => wishes.extend(self.ask(action.command())),
                Event::NoList(why) => {
                    self.notices.retain(|notice| notice.id != "quick-no-list");
                    self.notice("quick-no-list", why);
                }
                Event::Widgets => wishes.extend(self.widget_requests()),
                Event::NoWidgets(why) => {
                    self.notices.retain(|notice| notice.id != "widget-problem");
                    self.notice("widget-problem", why);
                }
            }
        }
        wishes
    }

    /// The same, but the next [`Shell::poll`] returns the wishes: the window
    /// is already closing. Returns whether there are any.
    pub fn poll_for_later(&mut self) -> bool {
        self.later = self.poll();
        !self.later.is_empty()
    }

    /// The calls from the menu and the popover that still run.
    pub fn busy(&self) -> &Busy {
        &self.busy
    }

    /// Whether [`Command::StopAllAndQuit`] waits for its answer.
    pub fn stopping(&self) -> bool {
        self.busy.stopping
    }

    fn run(&mut self, command: Command) -> Option<Wish> {
        match &command {
            Command::Show => return Some(Wish::Show(None)),
            Command::ShowLogin(id) => return Some(Wish::Show(Some((Page::Accounts, id.clone())))),
            Command::ShowExitNodes(id) => return Some(Wish::Show(Some((Page::ExitNodes, id.clone())))),
            Command::Quit => return Some(Wish::Quit),
            Command::Reconnect => self.backend.reconnect(),
            Command::StopAllAndQuit => {
                // It counts once, and only for the account it was about.
                let explained = self.stop_explained.take().filter(|(at, _)| at.elapsed() < EXPLAINED);
                if let Some(id) = self.apps.system_proxy_account()
                    && explained.is_none_or(|(_, account)| account != id)
                {
                    self.stop_explained = Some((Instant::now(), id.clone()));
                    self.notices.retain(|notice| notice.id != "apps-system-quit");
                    self.notice("apps-system-quit", "");
                    return Some(Wish::Show(Some((Page::Apps, id))));
                }
            }
            _ => {}
        }
        let call = command.call()?;
        match account(&call) {
            Some(id) => drop(self.busy.accounts.insert(id.to_owned())),
            None => self.busy.stopping = true,
        }
        let events = self.events.clone();
        self.backend.call(call, Box::new(move |result| events.send(Event::Done(command, result))));
        None
    }

    fn done(&mut self, command: Command, result: Result<Value, Error>) -> Option<Wish> {
        let call = command.call()?;
        let Some(id) = account(&call) else {
            self.busy.stopping = false;
            let Err(e) = result else { return Some(Wish::Quit) };
            self.notices.push(Notice { id: "tray-error-stop", args: Vec::new(), reason: e.into() });
            return Some(Wish::Show(None));
        };
        self.busy.accounts.remove(id);
        let e = result.err()?;
        let view = self.backend.view();
        let name = view.snapshot.accounts.iter().find(|a| a.id == id).map_or(id, |a| &a.name);
        let args = vec![("name", name.to_owned())];
        self.notices.push(Notice { id: "tray-error-account", args, reason: e.into() });
        Some(Wish::Show(None))
    }

    /// Shows the current state in the tray. Returns whether this has to be
    /// called again soon.
    pub fn update_tray(&mut self) -> bool {
        let new = describe(&self.backend.view(), &self.i18n, &self.busy);
        self.update_lists(&new.menu);
        self.update_hotkeys();
        let Some(Ok(tray)) = &mut self.tray else { return false };
        match tray.show(new) {
            Ok(again) => {
                self.tray_error_shown = false;
                again
            }
            // For example while Windows restarts its taskbar.
            Err(e) => {
                if !self.tray_error_shown {
                    self.tray_error_shown = true;
                    self.notice("tray-error-update", e);
                }
                true
            }
        }
    }

    /// Shows the notifications that have become due. Returns how soon this
    /// has to be called again if nothing else happens. Call it with and
    /// without a window.
    pub fn watch(&mut self) -> Option<Duration> {
        let now = Instant::now();
        let unix = SystemTime::now().duration_since(SystemTime::UNIX_EPOCH).map_or(0, |t| t.as_secs());
        let wanted = self.general.settings().notifications;
        let recent = self.recent.clone();
        let accepted = |account: &str, kind| recent.accepted(account, kind, now);
        let view = self.backend.view();
        for event in self.watch.step(&view, now, unix, &wanted, accepted) {
            self.send(event.page(), &event);
        }
        self.disks.watch(&view);
        self.watch.due(now)
    }

    fn send(&self, page: Page, event: &notify::Event) {
        let message = Message { key: event.key(), title: event.title(), body: event.body(&self.i18n) };
        let (sender, account) = (self.general.sender.clone(), event.target().to_owned());
        let (events, failed) = (self.events.clone(), self.events.clone());
        // The system may take its time, or never answer.
        std::thread::spawn(move || {
            let clicked = move || events.send(Event::Open(page, account.clone()));
            if let Err(why) = sender.send(&message, Box::new(clicked)) {
                failed.send(Event::NotSent(why));
            }
        });
    }

    /// Disconnects the disks, if the user wants that, once, when the app
    /// quits. It waits a few seconds at most.
    pub fn quit_disks(&mut self) {
        if !std::mem::replace(&mut self.disks_ended, true) {
            self.disks.quit(&self.backend.view(), Duration::from_secs(5));
        }
    }

    /// Waits without a window, until one is wanted. `None` means to quit.
    pub fn wait(&mut self) -> Option<Open> {
        loop {
            let due = self.watch();
            if let Some(end) = self.wait_once(due) {
                return end;
            }
        }
    }

    /// See [`Shell::wait`]. `None` is "not yet", after one event or `limit`.
    fn wait_once(&mut self, limit: Option<Duration>) -> Option<Option<Open>> {
        let wishes = self.poll();
        if wishes.contains(&Wish::Quit) {
            return Some(None);
        }
        // If both are wanted, the one for sending is the second window.
        self.send_open |= wishes.contains(&Wish::Send);
        let mut open = self.send_open.then_some(Open::Send);
        for wish in wishes {
            match wish {
                Wish::Show(target) => open = Some(Open::Main(target)),
                // Without a window there is no popover either.
                Wish::Popover(_) => open = Some(Open::Main(None)),
                Wish::Send | Wish::Quit => {}
            }
        }
        if open.is_some() {
            return Some(open);
        }
        self.update_tray();
        self.waker.wait(limit);
        None
    }

    /// Like [`Shell::wait`], as the first thing after a hidden start, on
    /// systems where the tray needs no event loop.
    pub fn wait_hidden(&mut self) -> Option<Open> {
        self.make_lists();
        self.wait_for_tray(Instant::now() + TRAY_TIME, |shell| {
            if matches!(shell.tray, Some(Err(_))) {
                shell.tray = None; // for example, there was no D-Bus yet
            }
            shell.make_tray();
            shell.tray_visible()
        })
    }

    /// If there is no tray until `limit`, it says so and wants a window.
    fn wait_for_tray(&mut self, limit: Instant, visible: impl Fn(&mut Shell) -> Result<(), String>) -> Option<Open> {
        loop {
            match visible(self) {
                Ok(()) => return self.wait(),
                Err(why) if Instant::now() >= limit => {
                    self.notice("general-login-no-tray", why);
                    return Some(Open::Main(None));
                }
                Err(_) => {}
            }
            let due = self.watch().unwrap_or(Duration::MAX);
            if let Some(end) = self.wait_once(Some(due.min(Duration::from_millis(500)))) {
                return end;
            }
        }
    }

    /// Whether the user can reach the app without its window, or why not.
    pub fn tray_visible(&self) -> Result<(), String> {
        match &self.tray {
            None => Err("there is no tray icon".into()),
            Some(Ok(tray)) => tray.visible(),
            Some(Err(e)) => Err(e.clone()),
        }
    }

    pub fn closing(&self) -> Closing {
        if self.tray.is_none() {
            return Closing::Quit;
        }
        let tray = self.tray_visible();
        let seen = self.general.settings().seen;
        if !(if tray.is_ok() { seen.close_hides } else { seen.close_quits }) {
            return Closing::Explain(tray);
        }
        if tray.is_ok() { Closing::Hide } else { Closing::Quit }
    }

    /// The user knows what closing means, with or without a tray.
    pub fn explained(&mut self, with_tray: bool) {
        self.general.change(|s| if with_tray { s.seen.close_hides = true } else { s.seen.close_quits = true });
        let store = self.general.store();
        let why = match store.not_saved() {
            None => return,
            Some(NotSaved::Failed(why)) => why.clone(),
            Some(NotSaved::Broken) => store.broken().unwrap_or_default().to_owned(),
            Some(NotSaved::NotFirst) => "another TailSocks is running, and that one saves".into(),
        };
        drop(store);
        self.notice("app-close-not-saved", why);
    }
}

/// The account that a call from the menu changes. Only the call that stops
/// all of them has none.
fn account(call: &Call) -> Option<&str> {
    match call {
        Call::Start { id } | Call::Stop { id } | Call::Set { id, .. } => Some(id),
        _ => None,
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::{Account, Fake, Link, Process, Reply, Snapshot, View};

    use crate::general::sender::{Refused, Sender as Notifier};
    use crate::general::store::Language;

    use super::*;
    use crate::general::notify::What;

    fn shell(backend: Arc<dyn Backend>) -> Shell {
        Shell::new(backend, I18n::new(Some("en")), Waker::default(), None)
    }

    fn fake(answers: Vec<Result<Value, Error>>) -> Arc<Fake> {
        let accounts = vec![Account { id: "a1".into(), name: "Home".into(), ..Account::default() }];
        let snapshot = Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() });
        let view = View { link: Link::Connected, snapshot };
        Arc::new(Fake { view: Mutex::new(view), answers: Mutex::new(answers), ..Fake::default() })
    }

    fn failed() -> Result<Value, Error> {
        Err(Error { reason_code: String::new(), code: "failed".into(), message: "the disk is full".into() })
    }

    fn send(shell: &mut Shell, command: Command) -> Vec<Wish> {
        shell.events.send(Event::Command(command));
        shell.poll()
    }

    #[test]
    fn commands_for_the_window() {
        let backend = fake(vec![]);
        let mut shell = shell(backend.clone());
        assert_eq!(send(&mut shell, Command::Show), [Wish::Show(None)]);
        let target = Some((Page::ExitNodes, "a1".to_owned()));
        assert_eq!(send(&mut shell, Command::ShowExitNodes("a1".into())), [Wish::Show(target)]);
        assert_eq!(send(&mut shell, Command::Quit), [Wish::Quit]);
        assert_eq!(send(&mut shell, Command::Reconnect), []);
        assert_eq!(*backend.reconnects.lock().unwrap(), 1);
        assert!(backend.calls.lock().unwrap().is_empty());
    }

    #[test]
    fn files_from_another_start() {
        let mut shell = shell(fake(vec![]));
        let mut ask = |request, wish| {
            shell.events.send(Event::Request(request));
            assert_eq!(shell.poll(), [wish]);
            let sending = shell.sending.lock().unwrap();
            (sending.paths().len(), sending.problems().to_vec())
        };
        assert_eq!(ask(Request::Show, Wish::Show(None)), (0, vec![]));
        // The test of the files page checks its text.
        let too_many = files::Problem::TooMany(9);
        assert_eq!(ask(Request::Files(Files::TooMany(9)), Wish::Send), (0, vec![too_many]));
        for file in ["/a", "/b"] {
            ask(Request::Files(Files::Choose(vec![file.into()])), Wish::Send);
        }
        assert_eq!(shell.sending.lock().unwrap().paths(), ["/a", "/b"]);
        assert!(!shell.send_open, "only a window can say that");
    }

    /// An item of the Jump List may be old, and a hotkey has no menu at all.
    #[test]
    fn only_what_the_tray_menu_offers_now_is_done() {
        const ID: &str = "0123456789ab";
        let backend = fake(vec![]);
        let set = |link, state: &str| {
            let account =
                Account { id: ID.into(), process: Process::Running, state: state.into(), ..Account::default() };
            let snapshot = Snapshot { seq: 1, accounts: vec![account], ..Snapshot::default() };
            *backend.view.lock().unwrap() = View { link, snapshot: Arc::new(snapshot) };
        };
        let mut shell = shell(backend.clone());
        let mut ask = |code: &str| {
            shell.events.send(Event::Request(Request::Do(quick::Quick::parse(code).unwrap())));
            let wishes = shell.poll();
            let refused = shell.notices.iter().filter(|notice| notice.id == "quick-not-now").count();
            (wishes, refused, std::mem::take(&mut *backend.calls.lock().unwrap()).len())
        };
        let refused = || (vec![Wish::Show(None)], 1, 0);
        let disconnect = format!("disconnect:{ID}");
        // As in an app that has just been started for it.
        for link in [Link::Connecting, Link::Stopped, Link::Failed("x".into())] {
            set(link, "Running");
            assert_eq!(ask(&disconnect), refused());
        }
        set(Link::Connected, "Stopped");
        assert_eq!(ask(&disconnect), refused(), "the menu offers to connect now");
        assert_eq!(ask(&format!("start:{ID}")), refused());
        assert_eq!(ask("stop:ba9876543210"), refused(), "another account");
        assert_eq!(ask("show"), (vec![Wish::Show(None)], 0, 0), "the notice is gone too");
        set(Link::Connected, "Running");
        assert_eq!(ask(&disconnect), (vec![], 0, 1));
        assert_eq!(*backend.reconnects.lock().unwrap(), 0);
    }

    /// The popover may show an old state, so it is checked like a hotkey.
    #[test]
    fn the_popover_does_only_what_the_tray_menu_offers_now() {
        let backend = fake(vec![]);
        let mut shell = shell(backend.clone());
        let mut click = |command| {
            shell.events.send(Event::Popover(command));
            let wishes = shell.poll();
            let refused = shell.notices.iter().filter(|notice| notice.id == "quick-not-now").count();
            (wishes, refused, std::mem::take(&mut *backend.calls.lock().unwrap()).len())
        };
        // The account is off, so the menu offers to turn it on.
        assert_eq!(click(Command::Stop("a1".into())), (vec![Wish::Show(None)], 1, 0));
        assert_eq!(click(Command::Start("a2".into())), (vec![Wish::Show(None)], 1, 0), "another account");
        assert_eq!(click(Command::Start("a1".into())), (vec![], 0, 1));
        assert_eq!(click(Command::Show), (vec![Wish::Show(None)], 0, 0));
        assert_eq!(click(Command::Quit), (vec![Wish::Quit], 0, 0));
    }

    #[test]
    fn a_click_on_the_icon_wants_the_popover_there() {
        let mut shell = shell(fake(vec![]));
        let icon = egui::Rect::from_min_size(egui::pos2(900.0, 0.0), egui::vec2(24.0, 24.0));
        let anchor = Anchor { icon, screen: None, taskbar: None };
        shell.events.send(Event::TrayClick(anchor));
        assert_eq!(shell.poll(), [Wish::Popover(anchor)]);
    }

    /// Off at first. A press does the same as the Jump List, with its checks.
    #[test]
    fn a_hotkey_does_only_what_the_tray_menu_offers() {
        const ID: &str = "0123456789ab";
        let account =
            Account { id: ID.into(), process: Process::Running, state: "Running".into(), ..Account::default() };
        let snapshot = Snapshot { seq: 1, accounts: vec![account], ..Snapshot::default() };
        let backend = fake(vec![]);
        *backend.view.lock().unwrap() = View { link: Link::Connected, snapshot: Arc::new(snapshot) };
        let mut shell = shell(backend.clone());
        shell.update_tray();
        assert!(!shell.general.hotkeys.here(), "a shell without a window has asked for none");
        shell.make_lists(); // pretended ones, as in a demo
        shell.update_tray();
        let action = |on| Quick::of(&Command::Connect(ID.into(), on)).unwrap();
        assert!(shell.general.hotkeys.here() && shell.general.hotkeys.of(&action(false)).is_none());
        shell.general.change(|s| s.hotkeys.set(&action(false), "Ctrl+Alt+D".parse().ok()));
        shell.update_tray();
        assert!(matches!(shell.general.hotkeys.of(&action(false)), Some(hotkeys::State::On(_))));
        for (on, calls) in [(true, 0), (false, 1)] {
            shell.events.send(Event::Hotkey(action(on)));
            let wishes = shell.poll();
            assert_eq!((wishes.len(), backend.calls.lock().unwrap().len()), (1 - calls, calls), "{on}");
        }
    }

    /// The same checks as the Jump List: only what the tray menu offers now,
    /// also for an exit node. The state file has what the menu shows.
    #[test]
    fn a_widget_does_only_what_the_tray_menu_offers() {
        const ID: &str = "0123456789ab";
        let node = tailsocks_backend::Node {
            id: "n1".into(),
            name: "exit.ts.net".into(),
            online: true,
            exit_node_option: true,
            ..Default::default()
        };
        let account = Account {
            id: ID.into(),
            process: Process::Running,
            state: "Running".into(),
            peers: vec![node],
            ..Account::default()
        };
        let snapshot = Snapshot { seq: 1, accounts: vec![account], ..Snapshot::default() };
        let backend = fake(vec![Ok(Value::Null), Ok(Value::Null)]);
        *backend.view.lock().unwrap() = View { link: Link::Connected, snapshot: Arc::new(snapshot) };
        let mut shell = shell(backend.clone());
        let root = std::env::temp_dir().join(format!("tailsocks-shell-widgets-{}", std::process::id()));
        let _ = std::fs::remove_dir_all(&root);
        let reload = widgets::reload::Reload::new(Arc::new(|| Ok(())), Duration::from_millis(1));
        shell.widgets = Some(Widgets::new(&root, reload).unwrap());
        shell.update_tray();
        let written = std::fs::read(root.join(widgets::FOLDER).join("state.json")).unwrap();
        let state: widgets::state::State = serde_json::from_slice(&written).unwrap();
        assert_eq!(state.accounts[0].action.as_ref().unwrap().code, format!("disconnect:{ID}"));

        let requests = root.join(widgets::FOLDER).join(widgets::REQUESTS);
        let mut ask = |name: &str, text: String| {
            std::fs::write(requests.join(name), text).unwrap();
            shell.events.send(Event::Widgets);
            let wishes = shell.poll();
            assert!(!requests.join(name).exists());
            (wishes, backend.calls.lock().unwrap().len())
        };
        let not_now = || vec![Wish::Show(None)];
        assert_eq!(ask("1.json", format!(r#"{{"do":"connect:{ID}"}}"#)), (not_now(), 0), "it is connected");
        assert_eq!(ask("2.json", format!(r#"{{"exit":{{"account":"{ID}","node":"n2"}}}}"#)), (not_now(), 0));
        assert_eq!(ask("3.json", format!(r#"{{"exit":{{"account":"{ID}","node":"n1"}}}}"#)), (vec![], 1));
        assert_eq!(ask("4.json", format!(r#"{{"do":"disconnect:{ID}"}}"#)), (vec![], 2));
        assert_eq!(ask("5.json", r#"{"do":"quit"}"#.into()), (vec![], 2), "no request");
        let file = if cfg!(windows) { r"C:\a\b.txt" } else { "/a/b.txt" }; // absolute on this system
        let send = format!(r#"{{"send":[{}]}}"#, serde_json::to_string(file).unwrap());
        assert_eq!(ask("6.json", send), (vec![Wish::Send], 2));
        std::fs::remove_dir_all(&root).unwrap();
    }

    #[test]
    fn a_list_that_does_not_work_is_told() {
        let mut shell = shell(fake(vec![]));
        for why in ["first", "second"] {
            shell.events.send(Event::NoList(why.into()));
            assert_eq!(shell.poll(), []);
        }
        assert_eq!(shell.notices.len(), 1);
        assert_eq!(shell.notices[0].id, "quick-no-list");
    }

    /// The layer would also start what is left on there, such as a tunnel.
    #[test]
    fn what_comes_from_outside_starts_nothing() {
        let start = Instant::now();
        let files = || Request::Files(Files::Choose(vec!["/a".into()]));
        let action = Request::Do(quick::Quick::parse("show").unwrap());
        let link = || Request::link("tailsocks://peers");
        for request in [files(), Request::Files(Files::TooMany(9)), link(), action, Request::Show] {
            let backend = fake(vec![]);
            let mut shell = shell(backend.clone());
            shell.launch = Launch::waits(start);
            assert_eq!(shell.finish_launch(None, start), Some(Duration::from_secs(5)));
            let ordinary = request == Request::Show; // the app was opened once more
            shell.events.send(Event::Request(request));
            shell.poll();
            for at in [start, start + Duration::from_secs(60)] {
                shell.finish_launch(Some(true), at);
            }
            assert_eq!(*backend.reconnects.lock().unwrap(), usize::from(ordinary));
            assert!(backend.calls.lock().unwrap().is_empty());
        }
    }

    /// What comes while the window closes, such as a click on the tray icon.
    #[test]
    fn wishes_wait_for_the_next_window() {
        let mut shell = shell(fake(vec![]));
        assert!(!shell.poll_for_later());
        shell.events.send(Event::NotSent("no service".into()));
        assert!(!shell.poll_for_later() && shell.notices.len() == 1, "that is no wish");
        shell.events.send(Event::Command(Command::ShowExitNodes("a1".into())));
        assert!(shell.poll_for_later());
        shell.events.send(Event::Request(Request::Files(Files::Choose(vec!["/a".into()]))));
        assert!(shell.poll_for_later() && shell.poll_for_later(), "none is lost");
        let target = Some((Page::ExitNodes, "a1".to_owned()));
        assert_eq!((shell.wait(), shell.send_open), (Some(Open::Main(target)), true));
        assert_eq!(shell.poll(), [], "and none comes twice");

        shell.send_open = false;
        shell.events.send(Event::Command(Command::Quit));
        assert!(shell.poll_for_later());
        assert_eq!(shell.wait(), None);
    }

    /// The user must learn why a newer one only shows this window. Nothing
    /// else happens.
    #[test]
    fn a_start_of_another_program_shows_the_window_and_is_kept() {
        let backend = fake(vec![]);
        let mut shell = shell(backend.clone());
        let program = |version: &str| Program { version: version.into(), ..Program::default() };
        shell.own = program("0.1.0");
        for same in ["0.1.0", ""] {
            shell.events.send(Event::Request(Request::Started(program(same))));
            assert_eq!((shell.poll(), shell.other.clone()), (vec![], None));
        }
        for other in ["0.2.0", "0.0.9"] {
            shell.events.send(Event::Request(Request::Started(program(other))));
            assert_eq!(shell.poll(), [Wish::Show(None)]);
            assert_eq!(shell.other, Some(program(other)));
        }
        assert!(backend.calls.lock().unwrap().is_empty() && !shell.stopping());

        // Also without a window. The one for sending opens too.
        for request in [Request::Files(Files::Choose(vec!["/a".into()])), Request::Started(program("0.2.0"))] {
            shell.events.send(Event::Request(request));
        }
        assert_eq!((shell.wait(), shell.send_open), (Some(Open::Main(None)), true));
    }

    /// It changes nothing, and no notice has anything of it.
    #[test]
    fn a_link_only_opens_a_page() {
        let backend = fake(vec![]);
        let notices = |shell: &Shell| shell.notices.iter().map(|notice| notice.id).collect::<Vec<_>>();
        let (mut shell, start) = (shell(backend.clone()), Instant::now());
        let follow = |shell: &mut Shell, link: &str, seconds: u64| {
            shell.follow(link, start + Duration::from_secs(seconds)).is_some()
        };
        assert!(follow(&mut shell, "tailsocks://peers", 0));
        assert_eq!((shell.link.take(), notices(&shell)), (Some(links::Target::Page(Page::Devices)), vec![]));
        assert!((1..4).all(|second| !follow(&mut shell, "tailsocks://files", second)));
        assert_eq!((shell.link, notices(&shell)), (None, vec!["links-many"]), "one for all of them");
        for seconds in [10, 20] {
            assert!(follow(&mut shell, "tailsocks://secret?key=secret", seconds));
            assert_eq!((shell.link, notices(&shell)), (None, vec!["links-unknown"]));
        }
        assert!(shell.notices[0].reason.is_empty());
        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            assert!(!shell.notices[0].title(&i18n).contains("secret"));
            assert!(["links-many", "links-question"].iter().all(|id| i18n.has(id)));
        }
        assert!(backend.calls.lock().unwrap().is_empty());
    }

    /// Many at once show the window once, with and without one.
    #[test]
    fn many_links_show_the_window_once() {
        let events = || (0..100).map(|_| Event::Request(Request::link("tailsocks://peers")));
        let mut open = shell(fake(vec![]));
        events().for_each(|event| open.events.send(event));
        assert_eq!(open.poll(), [Wish::Show(None)]);
        let mut waiting = shell(fake(vec![]));
        events().for_each(|event| waiting.events.send(event));
        assert_eq!(waiting.wait(), Some(Open::Main(None)));
        assert_eq!(waiting.link, Some(links::Target::Page(Page::Devices)), "the next window goes there");
    }

    /// Where the app has no hidden window, as on Wayland.
    #[test]
    fn files_open_only_their_window() {
        let files = || Event::Request(Request::Files(Files::Choose(vec!["/a".into()])));
        let mut waiting = shell(fake(vec![]));
        waiting.events.send(files());
        assert_eq!((waiting.wait(), waiting.send_open), (Some(Open::Send), true));

        for show_first in [true, false] {
            let mut waiting = shell(fake(vec![]));
            let show = || Event::Request(Request::Show);
            for event in if show_first { [show(), files()] } else { [files(), show()] } {
                waiting.events.send(event);
            }
            assert_eq!((waiting.wait(), waiting.send_open), (Some(Open::Main(None)), true), "both are wanted");
        }
        let mut waiting = shell(fake(vec![]));
        waiting.events.send(files());
        waiting.events.send(Event::Command(Command::Quit));
        assert_eq!(waiting.wait(), None);
    }

    /// They may come without a window, and wait for the next one.
    #[test]
    fn problems_with_sharing_are_notices() {
        let mut shell = shell(fake(vec![]));
        let failed = |why: &str| Problem::Failed(why.into());
        let problems =
            [failed("first"), Problem::Missing("/a.txt".into()), Problem::NoMenu, Problem::NoAnswer, failed("last")];
        for problem in problems {
            shell.events.send(Event::Share(problem));
        }
        assert_eq!(shell.poll(), [], "the window stays where it is");
        let notices: Vec<_> = shell.notices.iter().map(|n| (n.id, n.reason.text.as_str())).collect();
        let expected = [("share-missing", ""), ("share-none", ""), ("share-no-answer", ""), ("share-failed", "last")];
        assert_eq!(notices, expected);
        assert!(shell.notices[0].title(&shell.i18n).contains("/a.txt"));
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            assert!(shell.notices.iter().all(|n| n.title(&i18n) != n.id && !n.title(&i18n).contains('{')));
        }
    }

    #[test]
    fn stop_all_quits_only_if_it_worked() {
        let backend = fake(vec![failed(), Ok(Value::Null)]);
        let mut shell = shell(backend.clone());
        assert_eq!(send(&mut shell, Command::StopAllAndQuit), [Wish::Show(None)]);
        assert_eq!(shell.notices.len(), 1);
        assert_eq!(shell.notices[0].reason.text, "the disk is full");
        assert!(!shell.busy.stopping, "it can be tried again");

        assert_eq!(send(&mut shell, Command::StopAllAndQuit), [Wish::Quit]);
        assert!(matches!(backend.calls.lock().unwrap()[..], [Call::Shutdown { stop_accounts: true }, _]));
    }

    /// Otherwise the user could lose the internet and not know why.
    #[test]
    fn stop_all_first_speaks_of_the_system_proxy() {
        let backend = fake(vec![failed(), Ok(Value::Null)]);
        let mut shell = shell(backend.clone());
        let proxy = shell.apps.system_proxy.clone().unwrap();
        let turn_on = |id: &str| {
            proxy.turn_on(id, crate::apps::system_proxy::Proxy::Http("127.0.0.1:1056".parse().unwrap())).unwrap()
        };
        turn_on("a1");
        let page = |id: &str| [Wish::Show(Some((Page::Apps, id.to_owned())))];
        assert_eq!(send(&mut shell, Command::StopAllAndQuit), page("a1"));
        assert!(shell.notices[0].title(&shell.i18n).contains("choose “Stop all accounts and quit” again"));

        // Hours later, or for another account, the user has to hear it again.
        let old = Instant::now().checked_sub(EXPLAINED).expect("the computer has run for some minutes");
        shell.stop_explained = Some((old, "a1".into()));
        assert_eq!(send(&mut shell, Command::StopAllAndQuit), page("a1"));
        proxy.restore().unwrap();
        turn_on("a2");
        assert_eq!(send(&mut shell, Command::StopAllAndQuit), page("a2"));
        assert_eq!(shell.notices.len(), 1, "only the last one");
        assert!(backend.calls.lock().unwrap().is_empty());

        // The answer counts once, also if it did not work.
        assert_eq!(send(&mut shell, Command::StopAllAndQuit), [Wish::Show(None)]);
        assert_eq!(backend.calls.lock().unwrap().len(), 1);
        assert_eq!(send(&mut shell, Command::StopAllAndQuit), page("a2"));
        assert_eq!(send(&mut shell, Command::StopAllAndQuit), [Wish::Quit]);
    }

    #[test]
    fn an_account_error_is_shown_with_its_name() {
        let mut shell = shell(fake(vec![Ok(Value::Null), failed()]));
        assert_eq!(send(&mut shell, Command::Start("a1".into())), []);
        assert!(shell.notices.is_empty());
        assert_eq!(send(&mut shell, Command::Stop("a1".into())), [Wish::Show(None)]);
        assert!(shell.notices[0].title(&shell.i18n).starts_with("Home:"));
        let russian = shell.notices[0].title(&I18n::new(Some("ru")));
        assert!(russian.starts_with("Home:") && russian != shell.notices[0].title(&shell.i18n));
        assert!(shell.busy.accounts.is_empty());
    }

    /// Answers only later, as the real one does.
    struct Slow(Mutex<Vec<Reply>>);

    impl Backend for Slow {
        fn view(&self) -> View {
            View::default()
        }

        fn call(&self, _: Call, reply: Reply) {
            self.0.lock().unwrap().push(reply);
        }

        fn reconnect(&self) {}
    }

    #[test]
    fn a_call_is_busy_until_its_answer() {
        let backend = Arc::new(Slow(Mutex::default()));
        let mut shell = shell(backend.clone());
        assert_eq!(send(&mut shell, Command::Connect("a1".into(), true)), []);
        assert_eq!(send(&mut shell, Command::StopAllAndQuit), []);
        assert!(shell.busy.accounts.contains("a1") && shell.stopping());

        for reply in backend.0.lock().unwrap().drain(..) {
            reply(Ok(Value::Null));
        }
        assert_eq!(shell.poll(), [Wish::Quit]);
        assert!(shell.busy.accounts.is_empty() && !shell.stopping());
    }

    #[test]
    fn events_end_the_wait_without_a_window() {
        for (command, wanted) in [(Command::Show, Some(Open::Main(None))), (Command::Quit, None)] {
            let mut shell = shell(fake(vec![]));
            let events = shell.events.clone();
            let waiter = std::thread::spawn(move || {
                std::thread::sleep(Duration::from_millis(50));
                events.waker.wake(); // a new snapshot alone opens nothing
                std::thread::sleep(Duration::from_millis(50));
                events.send(Event::Command(command));
            });
            assert_eq!(shell.wait(), wanted);
            waiter.join().unwrap();
        }
    }

    #[test]
    fn closing_is_explained_once() {
        let root = std::env::temp_dir().join(format!("tailsocks-shell-test-{}", std::process::id()));
        std::fs::create_dir_all(&root).unwrap();
        let open = || General::open(&root, true, false, Given::default());
        let mut shell = shell(fake(vec![])).with(open());
        shell.tray = Some(Err("no bus".into()));
        assert_eq!(shell.closing(), Closing::Explain(Err("no bus".into())));
        shell.explained(true);
        assert_eq!(shell.closing(), Closing::Explain(Err("no bus".into())), "that was about the tray");
        shell.explained(false);
        assert_eq!(shell.closing(), Closing::Quit);
        assert!(shell.notices.is_empty());
        shell = shell.with(open());
        assert_eq!(shell.closing(), Closing::Quit, "also after the next start");

        shell.general.change(|s| s.seen.close_quits = false);
        std::fs::remove_dir_all(&root).unwrap();
        shell.explained(false);
        assert_eq!(shell.notices.len(), 1, "the folder is gone, so it cannot be saved");
        assert_eq!(shell.closing(), Closing::Quit, "but until the end it is known");
    }

    #[test]
    fn a_broken_settings_file_is_shown_at_the_start() {
        let root = std::env::temp_dir().join(format!("tailsocks-shell-broken-{}", std::process::id()));
        std::fs::create_dir_all(&root).unwrap();
        std::fs::write(root.join("app.json"), "{").unwrap();
        let shell = shell(fake(vec![])).with(General::open(&root, true, false, Given::default()));
        std::fs::remove_dir_all(&root).unwrap();
        assert_eq!(shell.notices.len(), 1);
        assert!(shell.notices[0].reason.text.contains("app.json"));
    }

    #[test]
    fn a_new_language_changes_all_texts() {
        let mut shell = shell(fake(vec![])).with(General::pretended(Given { language: Some("en".into()), dark: None }));
        shell.notice("app-link-stopped", "");
        shell.update_language();
        let texts = |shell: &Shell| {
            let tray = describe(&shell.backend.view(), &shell.i18n, &shell.busy);
            (shell.i18n.t("app-settings"), shell.notices[0].title(&shell.i18n), tray)
        };
        let english = texts(&shell);
        shell.general.choose_language(Language::Russian);
        shell.update_language();
        let russian = texts(&shell);
        assert_eq!(russian.0, "Настройки");
        assert!(english.1 != russian.1 && english.2 != russian.2);
        shell.general.choose_language(Language::English);
        shell.update_language();
        assert_eq!(texts(&shell), english);
    }

    #[test]
    fn a_hidden_start_needs_a_tray() {
        let mut shell = shell(fake(vec![]));
        let wanted = shell.wait_for_tray(Instant::now(), |_| Err("no host".into()));
        assert_eq!((wanted, shell.notices[0].reason.text.as_str()), (Some(Open::Main(None)), "no host"));

        // It may come later than the app.
        let (start, events) = (Instant::now(), shell.events.clone());
        let waiter = std::thread::spawn(move || {
            std::thread::sleep(Duration::from_millis(1200));
            events.send(Event::Command(Command::Quit));
        });
        let tray_at = start + Duration::from_millis(600);
        let wanted = shell.wait_for_tray(start + Duration::from_secs(1), |_| {
            if Instant::now() < tray_at { Err("not yet".into()) } else { Ok(()) }
        });
        assert_eq!((wanted, shell.notices.len()), (None, 1), "then it waits as usual, with nothing to say");
        assert!(start.elapsed() >= Duration::from_millis(1200));
        waiter.join().unwrap();

        // A second start shows the window in the meantime.
        shell.events.send(Event::Command(Command::Show));
        let wanted = shell.wait_for_tray(Instant::now() + Duration::from_secs(60), |_| Err("not yet".into()));
        assert_eq!((wanted, shell.notices.len()), (Some(Open::Main(None)), 1));
        assert!(shell.tray_visible().is_err());
    }

    type Click = Box<dyn Fn() + Send + Sync>;

    /// Keeps what would be shown.
    #[derive(Default)]
    struct Shown {
        all: Mutex<Vec<(Message, Click)>>,
        error: Option<String>,
    }

    impl Notifier for Shown {
        fn allow(&self) -> Result<(), Refused> {
            panic!("only the user's click asks for permission")
        }

        fn send(&self, message: &Message, clicked: Click) -> Result<(), String> {
            let message =
                Message { key: message.key.clone(), title: message.title.clone(), body: message.body.clone() };
            self.all.lock().unwrap().push((message, clicked));
            self.error.clone().map_or(Ok(()), Err)
        }
    }

    fn shell_with(shown: Arc<Shown>) -> (Arc<Fake>, Shell) {
        let backend = fake(vec![]);
        let given = Given { language: Some("en".into()), dark: None };
        let shell = shell(backend.clone()).with(General::pretended(given).with_sender(shown));
        (backend, shell)
    }

    fn until(mut done: impl FnMut() -> bool) {
        let limit = Instant::now() + Duration::from_secs(10);
        while !done() {
            assert!(Instant::now() < limit, "it never came");
            std::thread::sleep(Duration::from_millis(5));
        }
    }

    fn files_arrived(shell: &Shell) {
        let account = &shell.backend.view().snapshot.accounts[0];
        let event = notify::Event::new(account, What::Files(2));
        shell.send(event.page(), &event);
    }

    #[test]
    fn a_click_on_a_notification_opens_its_page() {
        let shown = Arc::new(Shown::default());
        let (_, mut shell) = shell_with(shown.clone());
        files_arrived(&shell);
        until(|| !shown.all.lock().unwrap().is_empty());
        std::thread::sleep(Duration::from_millis(50));
        let all = shown.all.lock().unwrap();
        assert_eq!(all.len(), 1);
        assert_eq!((all[0].0.title.as_str(), all[0].0.body.as_str()), ("Home", "2 files have arrived."));
        assert_eq!(shell.poll(), []);
        (all[0].1)();
        (all[0].1)();
        let wish = || Wish::Show(Some((Page::Files, "a1".to_owned())));
        assert_eq!(shell.poll(), [wish(), wish()]);
    }

    #[test]
    fn a_failed_notification_is_shown_once_in_the_app() {
        let shown = Arc::new(Shown { error: Some("no service".into()), ..Shown::default() });
        let (_, mut shell) = shell_with(shown);
        shell.general.change(|s| s.notifications.on = true);
        for _ in 0..2 {
            files_arrived(&shell);
        }
        until(|| {
            assert_eq!(shell.poll(), [], "it opens no window");
            !shell.notices.is_empty()
        });
        std::thread::sleep(Duration::from_millis(50));
        shell.poll();
        assert_eq!(shell.notices.len(), 1);
        assert_eq!(shell.notices[0].reason.text, "no service");
    }

    /// The watch gets the views, the clock and the calls of this app.
    #[test]
    fn the_shell_watches_the_accounts() {
        let (backend, mut shell) = shell_with(Arc::default());
        let set = |process| {
            let mut view = backend.view.lock().unwrap();
            let account = Account { id: "a1".into(), process, ..Account::default() };
            view.snapshot = Arc::new(Snapshot { seq: 2, accounts: vec![account], ..Snapshot::default() });
        };
        set(Process::Running);
        assert_eq!(shell.watch(), None);
        set(Process::Waiting);
        let due = shell.watch().expect("it waits whether this lasts");
        assert!(due > Duration::from_secs(50) && due <= Duration::from_secs(60), "{due:?}");
        // The same after a click is no news, so there is nothing to wait for.
        set(Process::Running);
        shell.watch();
        send(&mut shell, Command::Start("a1".into()));
        set(Process::Waiting);
        assert_eq!(shell.watch(), None);
    }

    #[test]
    fn the_wait_ends_at_its_limit() {
        let waker = Waker::default();
        let start = Instant::now();
        waker.wait(Some(Duration::from_millis(50)));
        assert!(start.elapsed() >= Duration::from_millis(50));
        waker.wake();
        waker.wait(Some(Duration::from_secs(60)));
        assert!(start.elapsed() < Duration::from_secs(30));
    }

    #[test]
    fn a_demo_has_no_tray_and_just_closes() {
        let mut shell = shell(fake(vec![]));
        shell.make_tray();
        assert!(shell.tray.is_none());
        assert_eq!(shell.closing(), Closing::Quit);
    }
}
