//! The tray icon and its menu.

use std::collections::BTreeSet;
use std::sync::Arc;

use eframe::egui::Rect;
use serde::{Deserialize, Serialize};
use tailsocks_backend::{Account, Call, Link, Node, Process, View};
use tray_icon::menu::{CheckMenuItem, IsMenuItem, Menu, MenuEvent, MenuItem, PredefinedMenuItem, Submenu};
use tray_icon::{Icon, MouseButton, MouseButtonState, TrayIcon, TrayIconBuilder, TrayIconEvent};

use crate::design::Tone;
use crate::i18n::I18n;
use crate::icon::{self, State};
use crate::popover::{Anchor, Taskbar};

/// What a menu item does. Its JSON is the item's ID, so an item of an older
/// menu still does what its text says.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
pub enum Command {
    Show,
    ShowLogin(String),
    ShowExitNodes(String),
    Reconnect,
    Start(String),
    Stop(String),
    /// Connects or disconnects an account whose tailscaled runs.
    Connect(String, bool),
    /// An account and a node. "" is no node.
    ExitNode(String, String),
    Quit,
    StopAllAndQuit,
}

impl Command {
    /// What to ask the layer for, if anything.
    pub fn call(&self) -> Option<Call> {
        match self.clone() {
            Command::Start(id) => Some(Call::Start { id }),
            Command::Stop(id) => Some(Call::Stop { id }),
            Command::Connect(id, on) => Some(Call::Set { id, connected: Some(on), exit_node: None }),
            Command::ExitNode(id, node) => Some(Call::Set { id, connected: None, exit_node: Some(node) }),
            Command::StopAllAndQuit => Some(Call::Shutdown { stop_accounts: true }),
            Command::Show | Command::ShowLogin(_) | Command::ShowExitNodes(_) | Command::Reconnect | Command::Quit => {
                None
            }
        }
    }
}

/// The calls from the menu that still run. Their items are disabled.
#[derive(Default)]
pub struct Busy {
    /// The IDs of accounts.
    pub accounts: BTreeSet<String>,
    /// All accounts are being stopped.
    pub stopping: bool,
}

#[derive(Clone, Debug, PartialEq)]
pub enum Item {
    Text(String),
    Action { text: String, command: Command, enabled: bool },
    Choice { text: String, command: Command, enabled: bool, chosen: bool },
    Submenu(String, Vec<Item>),
    Separator,
}

/// Everything that the tray shows.
#[derive(Debug, PartialEq)]
pub struct Description {
    pub state: State,
    pub tooltip: String,
    pub menu: Vec<Item>,
}

/// Some tailnets have hundreds, which no screen can show.
const MAX_EXIT_NODES: usize = 15;
pub const MAX_NAME: usize = 48;
const MAX_TOOLTIP: usize = 120; // Windows shows 127

/// One line of at most `max` characters.
pub fn short(text: &str, max: usize) -> String {
    let chars = text.chars().map(|c| if c.is_control() { ' ' } else { c });
    if text.chars().count() <= max { chars.collect() } else { chars.take(max - 1).chain(['…']).collect() }
}

fn action(i18n: &I18n, text: &str, command: Command, enabled: bool) -> Item {
    Item::Action { text: i18n.t(text), command, enabled }
}

/// Something that can be clicked: an item of the menu, or a button of the
/// popover, which offers the same.
#[derive(Clone, Debug, PartialEq)]
pub struct Action {
    pub text: String,
    pub command: Command,
    pub enabled: bool,
}

impl Action {
    fn new(i18n: &I18n, text: &str, command: Command, enabled: bool) -> Action {
        Action { text: i18n.t(text), command, enabled }
    }

    fn item(self) -> Item {
        Item::Action { text: self.text, command: self.command, enabled: self.enabled }
    }
}

/// What the menu says about one account and offers for it. The popover shows
/// the same, so that it can never offer more.
#[derive(Clone, Debug, PartialEq)]
pub struct AccountMenu {
    pub id: String,
    pub name: String,
    /// What its state is, in words.
    pub state: String,
    pub tone: Tone,
    /// Turns it on or off, connects or disconnects it, or opens the login.
    pub button: Action,
    /// Only while its tailscaled runs, and if there is anything to choose.
    pub exit: Option<ExitMenu>,
}

/// The choice of an exit node.
#[derive(Clone, Debug, PartialEq)]
pub struct ExitMenu {
    /// "Exit node: …", with the chosen one.
    pub title: String,
    /// Each with its command and whether it is the chosen one.
    pub choices: Vec<(String, Command, bool)>,
    pub enabled: bool,
    /// "All exit nodes…", if not all of them have room.
    pub all: Option<Action>,
}

impl ExitMenu {
    fn item(self) -> Item {
        let enabled = self.enabled;
        let choice = |(text, command, chosen)| Item::Choice { text, command, enabled, chosen };
        let mut items: Vec<Item> = self.choices.into_iter().map(choice).collect();
        if let Some(all) = self.all {
            items.extend([Item::Separator, all.item()]);
        }
        Item::Submenu(self.title, items)
    }
}

/// What the tray says when the layer is not connected: the state of the icon,
/// the text, and the text of a button that tries again, if there is one.
/// Without the layer, what was last known may be wrong, so it is not shown.
pub fn broken(link: &Link) -> Option<(State, &'static str, &'static str)> {
    match link {
        Link::Connected => None,
        Link::Connecting => Some((State::Off, "app-link-connecting", "")),
        Link::Stopped => Some((State::Off, "app-link-stopped", "app-link-start")),
        // Only the window says what replacing does, and which one is newer.
        Link::WrongVersion(_) => Some((State::Problem, "tray-link-version", "")),
        Link::Failed(_) => Some((State::Problem, "tray-link-failed", "app-link-retry")),
    }
}

/// The state of all accounts: the icon, and how many are connected and have
/// problems.
pub fn overall(accounts: &[Account]) -> (State, usize, usize) {
    let connected = accounts.iter().filter(|a| a.process == Process::Running && a.state == "Running").count();
    let problems = accounts.iter().filter(|a| has_problem(a)).count();
    let state = match (problems, connected) {
        (0, 0) => State::Off,
        (0, _) => State::Connected,
        _ => State::Problem,
    };
    (state, connected, problems)
}

/// "Quit" and "Stop all and quit", which are always at the end.
pub fn quitting(view: &View, i18n: &I18n, busy: &Busy) -> [Action; 2] {
    let text = if busy.stopping { "tray-stopping" } else { "tray-stop-all" };
    let can_stop = !busy.stopping && view.link == Link::Connected;
    [
        Action::new(i18n, "tray-quit", Command::Quit, !busy.stopping),
        Action::new(i18n, text, Command::StopAllAndQuit, can_stop),
    ]
}

pub fn describe(view: &View, i18n: &I18n, busy: &Busy) -> Description {
    let mut menu = vec![action(i18n, "tray-show", Command::Show, true), Item::Separator];
    let (state, tooltip) = if let Some((state, text, button)) = broken(&view.link) {
        menu.push(Item::Text(i18n.t(text)));
        if !button.is_empty() {
            menu.push(action(i18n, button, Command::Reconnect, true));
        }
        menu.push(Item::Separator);
        (state, i18n.tf("tray-tooltip-link", &[("state", i18n.t(text).into())]))
    } else {
        let accounts = &view.snapshot.accounts;
        for account in accounts {
            add_account(&mut menu, account, i18n, busy);
        }
        let (state, connected, problems) = overall(accounts);
        let numbers =
            [("connected", connected.into()), ("total", accounts.len().into()), ("problems", problems.into())];
        (state, i18n.tf("tray-tooltip", &numbers))
    };
    menu.extend([Item::Text(i18n.t("apps-scope-tray")), Item::Separator]);
    menu.extend(quitting(view, i18n, busy).map(Action::item));
    Description { state, tooltip: short(&tooltip, MAX_TOOLTIP), menu }
}

fn has_problem(a: &Account) -> bool {
    !a.problem.is_empty()
        || a.control_problem.is_some()
        || a.reach_stopped.is_some()
        || matches!(a.process, Process::Waiting | Process::Failed)
}

/// See [`AccountMenu`].
pub fn account_menu(a: &Account, i18n: &I18n, busy: &Busy) -> AccountMenu {
    use Tone::{Bad, Busy as Moving, Good, Idle, Info, Unknown, Warn};

    let id = || a.id.clone();
    let connect = |on| (if on { "tray-connect" } else { "tray-disconnect" }, Command::Connect(id(), on));
    let (state, tone, (button, command)) = match (a.process, a.state.as_str()) {
        (Process::Stopped, _) => ("tray-state-off", Idle, ("tray-turn-on", Command::Start(id()))),
        (Process::Failed, _) => ("tray-state-failed", Bad, ("tray-turn-on", Command::Start(id()))),
        (Process::Starting, _) => ("tray-state-starting", Moving, ("tray-turn-off", Command::Stop(id()))),
        (Process::Waiting, _) => ("tray-state-waiting", Warn, ("tray-turn-off", Command::Stop(id()))),
        (Process::Running, "Running") => ("tray-state-connected", Good, connect(false)),
        (Process::Running, "Stopped") => ("tray-state-disconnected", Idle, connect(true)),
        // Without the control server a login cannot work now.
        (Process::Running, "NeedsLogin") if a.control_problem.is_some() => {
            ("tray-state-connecting", Moving, connect(false))
        }
        (Process::Running, "NeedsLogin") => ("tray-state-login", Info, ("tray-login", Command::ShowLogin(id()))),
        (Process::Running, "NeedsMachineAuth") => ("tray-state-approval", Info, connect(false)),
        (Process::Running, "" | "NoState" | "Starting") => ("tray-state-connecting", Moving, connect(false)),
        (Process::Running, _) => ("tray-state-other", Unknown, connect(false)),
    };
    let (mut state, mut tone) = (i18n.tf(state, &[("state", a.state.clone().into())]), tone);
    if has_problem(a) && !matches!(a.process, Process::Waiting | Process::Failed) {
        state = i18n.tf("tray-state-problem", &[("state", state.into())]);
        tone = if tone == Unknown { Unknown } else { Warn };
    }
    let enabled = !busy.stopping && !busy.accounts.contains(&a.id);
    let exit = if a.process == Process::Running { exit_nodes(a, i18n, enabled) } else { None };
    let button = Action::new(i18n, button, command, enabled);
    AccountMenu { id: id(), name: short(&a.name, MAX_NAME), state, tone, button, exit }
}

fn add_account(menu: &mut Vec<Item>, a: &Account, i18n: &I18n, busy: &Busy) {
    let m = account_menu(a, i18n, busy);
    menu.push(Item::Text(i18n.tf("tray-account", &[("name", m.name.into()), ("state", m.state.into())])));
    menu.push(m.button.item());
    menu.extend(m.exit.map(ExitMenu::item));
    menu.push(Item::Separator);
}

/// `None` if there is nothing to choose from.
fn exit_nodes(a: &Account, i18n: &I18n, enabled: bool) -> Option<ExitMenu> {
    let mut nodes: Vec<&Node> = a.peers.iter().filter(|p| p.exit_node_option).collect();
    if nodes.is_empty() && a.exit_node.is_empty() {
        return None;
    }
    // If not all have room, the selected one has.
    nodes.sort_by_key(|p| (p.id != a.exit_node, !p.online, p.name.as_str()));
    let more = nodes.len() > MAX_EXIT_NODES;
    nodes.truncate(MAX_EXIT_NODES);
    nodes.sort_by_key(|p| (!p.online, p.name.as_str()));

    let first_part = |n: &Node| n.name.split('.').next().unwrap_or_default().to_owned();
    let mut choices = vec![(i18n.t("tray-exit-none"), "")];
    if !a.exit_node.is_empty() && !nodes.iter().any(|p| p.id == a.exit_node) {
        choices.push((i18n.t("tray-exit-unknown"), a.exit_node.as_str()));
    }
    for node in &nodes {
        // Nodes that other tailnets share may have the same first part.
        let same = nodes.iter().filter(|n| first_part(n) == first_part(node)).count() > 1;
        let mut name = short(&if same { node.name.clone() } else { first_part(node) }, MAX_NAME);
        if !node.online {
            name = i18n.tf("tray-exit-offline", &[("name", name.into())]);
        }
        choices.push((name, node.id.as_str()));
    }
    let selected = choices.iter().find(|(_, node)| *node == a.exit_node).map(|(name, _)| name.clone());
    let title = i18n.tf("tray-exit", &[("name", selected.unwrap_or_default().into())]);
    let choice =
        |(text, node): (String, &str)| (text, Command::ExitNode(a.id.clone(), node.to_owned()), node == a.exit_node);
    let choices = choices.into_iter().map(choice).collect();
    let all = more.then(|| Action::new(i18n, "tray-exit-all", Command::ShowExitNodes(a.id.clone()), true));
    Some(ExitMenu { title, choices, enabled, all })
}

/// The system the app runs on, for what a click on the icon does there.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Os {
    Mac,
    Windows,
    Linux,
}

impl Os {
    pub const CURRENT: Os = if cfg!(target_os = "macos") {
        Os::Mac
    } else if cfg!(windows) {
        Os::Windows
    } else {
        Os::Linux
    };
}

/// What a click on the icon does here. tray-icon itself opens the menu on a
/// right click, and on macOS also on a control-click.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Click {
    /// The popover, see [`crate::popover`].
    Popover,
    /// The window.
    Show,
    Nothing,
}

/// On macOS a left click opens the popover as soon as the button goes down,
/// as other icons of the menu bar do. tray-icon reports a control-click as
/// such a left click, and opens the menu for it. On Windows a left click
/// opens it as a flyout when the button goes up, as the system's icons do.
/// On Linux a left click shows the window when the button goes up.
pub fn click(os: Os, button: MouseButton, state: MouseButtonState, control: bool) -> Click {
    match (os, button, state) {
        (Os::Mac, MouseButton::Left, MouseButtonState::Down) if !control => Click::Popover,
        (Os::Windows, MouseButton::Left, MouseButtonState::Up) => Click::Popover,
        (Os::Linux, MouseButton::Left, MouseButtonState::Up) => Click::Show,
        _ => Click::Nothing,
    }
}

/// tray-icon reports a double click only on Windows. Its first click has
/// opened the flyout, and the window that this shows takes the focus from it,
/// which closes it.
pub fn double_click(os: Os, button: MouseButton) -> Click {
    match (os, button) {
        (Os::Windows, MouseButton::Left) => Click::Show,
        _ => Click::Nothing,
    }
}

/// The anchor of a flyout on Windows, all in pixels: the icon as tray-icon
/// gives it, and its monitor with and without the taskbar. `None` without an
/// icon to put it at.
#[cfg_attr(not(windows), allow(dead_code))] // tested everywhere
pub fn taskbar_anchor(icon: Rect, monitor: Rect, work: Rect, build: Option<u32>) -> Option<Anchor> {
    let usable = |rect: Rect| rect.is_finite() && rect.width() > 0.0 && rect.height() > 0.0;
    if !usable(icon) || !usable(monitor) || !usable(work) {
        return None;
    }
    let gap = crate::popover::gap(build);
    Some(Anchor { icon, screen: None, taskbar: Some(Taskbar { monitor, work, gap }) })
}

pub struct Tray {
    icon: TrayIcon,
    /// What it shows. `None` if the system may have changed that.
    shown: Option<Description>,
}

impl Tray {
    /// Must be called on the main thread, and on macOS while the event loop
    /// runs. `on_command` and `on_popover` have to wake the app, whose window
    /// may be hidden. See [`click`] for what a click does.
    pub fn new(
        on_command: impl Fn(Command) + Clone + Send + Sync + 'static,
        on_popover: impl Fn(Anchor) + Send + Sync + 'static,
    ) -> Result<Tray, String> {
        let on_click = on_command.clone();
        MenuEvent::set_event_handler(Some(Arc::new(move |e: MenuEvent| {
            if let Ok(command) = serde_json::from_str(e.id.as_ref()) {
                on_command(command);
            }
        })));
        TrayIconEvent::set_event_handler(Some(move |e| {
            let (what, rect) = match e {
                TrayIconEvent::Click { button, button_state, rect, .. } => ((button, Some(button_state)), rect),
                TrayIconEvent::DoubleClick { button, rect, .. } => ((button, None), rect),
                _ => return,
            };
            let now = system::now();
            let wanted = match what {
                (button, Some(state)) => click(Os::CURRENT, button, state, now.control),
                (button, None) => double_click(Os::CURRENT, button),
            };
            match wanted {
                // Without a place for it, the window is better than nothing.
                Click::Popover => match now.anchor(&rect) {
                    Some(anchor) => on_popover(anchor),
                    None => on_click(Command::Show),
                },
                Click::Show => on_click(Command::Show),
                Click::Nothing => {}
            }
        }));
        let mut icon = TrayIconBuilder::new().with_id("tailsocks").with_menu_on_left_click(false);
        if cfg!(target_os = "linux") {
            icon = icon.with_title("TailSocks"); // a name there, but a text next to the icon on macOS
        }
        Ok(Tray { icon: icon.build().map_err(|e| e.to_string())?, shown: None })
    }

    /// The next [`Tray::show`] builds the menu again. A click on a choice
    /// moves its mark at once, even if the call then fails.
    pub fn clicked(&mut self) {
        self.shown = None;
    }

    /// Returns whether this has to be called again soon, with the same or
    /// something newer.
    pub fn show(&mut self, new: Description) -> Result<bool, String> {
        if self.shown.as_ref() == Some(&new) {
            return Ok(false);
        }
        if self.shown.as_ref().is_none_or(|old| old.menu != new.menu) {
            if menu_is_open() {
                return Ok(true); // a new menu would close it
            }
            let menu = build(&new.menu).map_err(|e| e.to_string())?;
            self.icon.set_menu(Some(Box::new(menu)));
        }
        set_image(&self.icon, new.state).map_err(|e| e.to_string())?;
        self.icon.set_tooltip(Some(&new.tooltip)).map_err(|e| e.to_string())?;
        self.shown = Some(new);
        Ok(false)
    }

    /// Whether the desktop shows tray icons, or why not.
    pub fn visible(&self) -> Result<(), String> {
        #[cfg(target_os = "linux")]
        return host();
        #[cfg(not(target_os = "linux"))]
        Ok(())
    }
}

fn set_image(icon: &TrayIcon, state: State) -> Result<(), Box<dyn std::error::Error>> {
    #[cfg(target_os = "macos")]
    icon.set_icon_templated(Some(Icon::from_rgba_with_scale(icon::tray(state, 36, true), 36, 36, 2.0)?))?;
    #[cfg(not(target_os = "macos"))]
    icon.set_icon(Some(Icon::from_rgba(icon::tray(state, 48, false), 48, 48)?))?;
    Ok(())
}

/// What AppKit knows about the click that is being handled.
#[cfg(target_os = "macos")]
mod system {
    use eframe::egui::{Rect, pos2, vec2};
    use objc2::msg_send;
    use objc2::runtime::{AnyClass, AnyObject};
    use objc2_foundation::NSRect;

    use crate::popover::Anchor;

    /// The flag of the control key in `NSEvent.modifierFlags`.
    const CONTROL: usize = 1 << 18;

    #[derive(Default)]
    pub struct Now {
        /// A control-click, which opens the menu.
        pub control: bool,
        /// Of the window of the icon.
        scale: Option<f64>,
        /// The part of the icon's screen without the menu bar and the Dock, in
        /// points from the top left corner of the first screen.
        screen: Option<Rect>,
    }

    impl Now {
        /// tray-icon gives pixels from that corner.
        pub fn anchor(&self, rect: &tray_icon::Rect) -> Option<Anchor> {
            let scale = self.scale.filter(|scale| *scale > 0.0)?;
            let (x, y) = (rect.position.x / scale, rect.position.y / scale);
            let size = vec2((f64::from(rect.size.width) / scale) as f32, (f64::from(rect.size.height) / scale) as f32);
            let icon = Rect::from_min_size(pos2(x as f32, y as f32), size);
            Some(Anchor { icon, screen: self.screen, taskbar: None })
        }
    }

    /// Call it only while AppKit handles the click, on the main thread.
    pub fn now() -> Now {
        let (Some(application), Some(screens)) = (AnyClass::get(c"NSApplication"), AnyClass::get(c"NSScreen")) else {
            return Now::default();
        };
        // SAFETY: these methods have these types, the objects live while the
        // event is handled, and this runs on the main thread.
        unsafe {
            let app: *mut AnyObject = msg_send![application, sharedApplication];
            let event: *mut AnyObject = if app.is_null() { app } else { msg_send![app, currentEvent] };
            if event.is_null() {
                return Now::default();
            }
            let flags: usize = msg_send![event, modifierFlags];
            let control = flags & CONTROL != 0;
            let window: *mut AnyObject = msg_send![event, window];
            if window.is_null() {
                return Now { control, ..Now::default() };
            }
            let scale: f64 = msg_send![window, backingScaleFactor];
            let screen: *mut AnyObject = msg_send![window, screen];
            let all: *mut AnyObject = msg_send![screens, screens];
            let first: *mut AnyObject = if all.is_null() { all } else { msg_send![all, firstObject] };
            let screen = (!screen.is_null() && !first.is_null()).then(|| {
                let visible: NSRect = msg_send![screen, visibleFrame];
                let whole: NSRect = msg_send![first, frame];
                // AppKit counts from the bottom left corner, upwards.
                let top = whole.size.height - (visible.origin.y + visible.size.height);
                let size = vec2(visible.size.width as f32, visible.size.height as f32);
                Rect::from_min_size(pos2(visible.origin.x as f32, top as f32), size)
            });
            Now { control, scale: Some(scale), screen }
        }
    }
}

/// Where the icon and its taskbar are on Windows.
#[cfg(windows)]
mod system {
    use eframe::egui::{Rect, pos2};
    use windows_sys::Win32::Foundation::{POINT, RECT};
    use windows_sys::Win32::Graphics::Gdi::{GetMonitorInfoW, MONITOR_DEFAULTTONEAREST, MONITORINFO, MonitorFromPoint};

    use crate::popover::Anchor;

    #[derive(Default)]
    pub struct Now {
        pub control: bool,
    }

    fn rect(r: RECT) -> Rect {
        Rect::from_min_max(pos2(r.left as f32, r.top as f32), pos2(r.right as f32, r.bottom as f32))
    }

    impl Now {
        /// tray-icon gives the icon in pixels of the screens
        /// (Shell_NotifyIconGetRect), also in the overflow window; the
        /// monitor under its centre says where the taskbar is.
        pub fn anchor(&self, icon: &tray_icon::Rect) -> Option<Anchor> {
            let (x, y) = (icon.position.x, icon.position.y);
            let (w, h) = (f64::from(icon.size.width), f64::from(icon.size.height));
            let icon = Rect::from_min_max(pos2(x as f32, y as f32), pos2((x + w) as f32, (y + h) as f32));
            let centre = POINT { x: (x + w / 2.0) as i32, y: (y + h / 2.0) as i32 };
            let mut info = MONITORINFO { cbSize: size_of::<MONITORINFO>() as u32, ..Default::default() };
            // SAFETY: plain calls; info is writable and knows its size.
            let known = unsafe {
                let monitor = MonitorFromPoint(centre, MONITOR_DEFAULTTONEAREST);
                !monitor.is_null() && GetMonitorInfoW(monitor, &mut info) != 0
            };
            if !known {
                return None; // the window is shown instead
            }
            let build = pinus_egui_kit::platform::backdrop::windows_build();
            super::taskbar_anchor(icon, rect(info.rcMonitor), rect(info.rcWork), build)
        }
    }

    pub fn now() -> Now {
        Now::default()
    }
}

/// No popover on Linux, see [`click`].
#[cfg(target_os = "linux")]
mod system {
    use crate::popover::Anchor;

    #[derive(Default)]
    pub struct Now {
        pub control: bool,
    }

    impl Now {
        pub fn anchor(&self, _: &tray_icon::Rect) -> Option<Anchor> {
            None
        }
    }

    pub fn now() -> Now {
        Now::default()
    }
}

/// `&` alone would underline the next letter.
fn label(text: &str) -> String {
    text.replace('&', "&&")
}

pub fn build(items: &[Item]) -> tray_icon::menu::Result<Menu> {
    let menu = Menu::new();
    for item in items {
        menu.append(&*build_item(item)?)?;
    }
    Ok(menu)
}

fn build_item(item: &Item) -> tray_icon::menu::Result<Box<dyn IsMenuItem>> {
    let id = |command| serde_json::to_string(command).expect("a command has only texts and flags");
    Ok(match item {
        Item::Text(text) => Box::new(MenuItem::new(label(text), false, None)),
        Item::Action { text, command, enabled } => {
            Box::new(MenuItem::with_id(id(command), label(text), *enabled, None))
        }
        Item::Choice { text, command, enabled, chosen } => {
            Box::new(CheckMenuItem::with_id(id(command), label(text), *enabled, *chosen, None))
        }
        Item::Submenu(text, items) => {
            let submenu = Submenu::new(label(text), true);
            for item in items {
                submenu.append(&*build_item(item)?)?;
            }
            Box::new(submenu)
        }
        Item::Separator => Box::new(PredefinedMenuItem::separator()),
    })
}

/// The app goes on running while its menu is open.
#[cfg(target_os = "macos")]
fn menu_is_open() -> bool {
    use objc2_foundation::NSRunLoop;

    let mode = NSRunLoop::mainRunLoop().currentMode();
    mode.is_some_and(|mode| mode.to_string() == "NSEventTrackingRunLoopMode")
}

#[cfg(windows)]
fn menu_is_open() -> bool {
    use windows_sys::Win32::System::Threading::GetCurrentThreadId;
    use windows_sys::Win32::UI::WindowsAndMessaging::{GUI_POPUPMENUMODE, GUITHREADINFO, GetGUIThreadInfo};

    let mut info = GUITHREADINFO { cbSize: size_of::<GUITHREADINFO>() as u32, ..Default::default() };
    // SAFETY: info is writable and knows its size.
    unsafe { GetGUIThreadInfo(GetCurrentThreadId(), &mut info) != 0 && info.flags & GUI_POPUPMENUMODE != 0 }
}

/// The desktop draws the menu and takes a new one as a change of it.
#[cfg(target_os = "linux")]
fn menu_is_open() -> bool {
    false
}

/// tray-icon does not tell when nothing shows its icon, which is so in GNOME
/// without the AppIndicator extension.
#[cfg(target_os = "linux")]
fn host() -> Result<(), String> {
    use std::sync::mpsc;
    use std::time::Duration;

    use zbus::blocking::{Connection, Proxy};

    const WATCHER: &str = "org.kde.StatusNotifierWatcher";
    let (tx, rx) = mpsc::channel();
    // On its own thread, because D-Bus has no time limit here.
    std::thread::spawn(move || {
        let ask = || -> zbus::Result<bool> {
            let bus = Connection::session()?;
            let watcher = Proxy::new(&bus, WATCHER, "/StatusNotifierWatcher", WATCHER)?;
            watcher.get_property("IsStatusNotifierHostRegistered")
        };
        tx.send(ask())
    });
    match rx.recv_timeout(Duration::from_secs(2)) {
        Ok(Ok(true)) => Ok(()),
        Ok(Ok(false)) => Err(format!("{WATCHER}: IsStatusNotifierHostRegistered is false")),
        Ok(Err(e)) => Err(e.to_string()),
        Err(_) => Err(format!("{WATCHER} does not answer")),
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;
    use tailsocks_backend::Snapshot;

    use super::*;

    fn view(accounts: Vec<Account>) -> View {
        View { link: Link::Connected, snapshot: Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() }) }
    }

    fn account(process: Process, state: &str) -> Account {
        Account { id: "a1".into(), name: "Home".into(), process, state: state.into(), ..Account::default() }
    }

    fn exit(id: &str, name: &str, online: bool) -> Node {
        Node { id: id.into(), name: name.into(), online, exit_node_option: true, ..Node::default() }
    }

    fn describe_with(view: &View, busy: &Busy) -> Description {
        describe(view, &I18n::new(Some("en")), busy)
    }

    /// The menu as text: `[action]`, `<choice>`, `*` chosen, `!` disabled.
    fn lines(items: &[Item]) -> Vec<String> {
        let mut out = Vec::new();
        for item in items {
            let off = |enabled: &bool| if *enabled { "" } else { "!" };
            match item {
                Item::Text(text) => out.push(text.clone()),
                Item::Action { text, enabled, .. } => out.push(format!("{}[{text}]", off(enabled))),
                Item::Choice { text, enabled, chosen, .. } => {
                    out.push(format!("{}{}<{text}>", off(enabled), if *chosen { "*" } else { "" }));
                }
                Item::Submenu(text, items) => {
                    out.push(format!("{text}:"));
                    out.extend(lines(items));
                }
                Item::Separator => out.push("-".into()),
            }
        }
        out
    }

    fn menu(view: &View) -> Vec<String> {
        lines(&describe_with(view, &Busy::default()).menu)
    }

    #[test]
    fn whole_menu() {
        let mut first = account(Process::Running, "Running");
        first.exit_node = "n1".into();
        first.peers = vec![
            exit("n2", "berlin.x.ts.net", false),
            exit("n1", "amsterdam.x.ts.net", true),
            Node { id: "n3".into(), name: "phone.x.ts.net".into(), ..Node::default() },
        ];
        let second = Account { id: "a2".into(), name: "Work".into(), ..account(Process::Stopped, "") };
        let d = describe_with(&view(vec![first, second]), &Busy::default());
        let want = [
            "[Open TailSocks]",
            "-",
            "Home: connected",
            "[Disconnect]",
            "Exit node: amsterdam:",
            "<none>",
            "*<amsterdam>",
            "<berlin (offline)>",
            "-",
            "Work: off",
            "[Turn on]",
            "-",
            "Through Tailscale: only apps that use the proxy",
            "-",
            "[Quit, accounts keep running]",
            "[Stop all accounts and quit]",
        ];
        assert_eq!(lines(&d.menu), want);
        assert_eq!((d.state, d.tooltip.as_str()), (State::Connected, "TailSocks: 1 of 2 connected"));
    }

    #[test]
    fn states_and_what_can_be_done() {
        let id = || "a1".to_owned();
        let cases = [
            (Process::Stopped, "", State::Off, "off", Command::Start(id())),
            (Process::Failed, "", State::Problem, "not working", Command::Start(id())),
            (Process::Starting, "", State::Off, "starting", Command::Stop(id())),
            (Process::Waiting, "", State::Problem, "not working, trying again", Command::Stop(id())),
            (Process::Running, "Running", State::Connected, "connected", Command::Connect(id(), false)),
            (Process::Running, "Stopped", State::Off, "disconnected", Command::Connect(id(), true)),
            (Process::Running, "NeedsLogin", State::Off, "you need to log in", Command::ShowLogin(id())),
            (Process::Running, "", State::Off, "connecting", Command::Connect(id(), false)),
            (Process::Running, "New", State::Off, "state: New", Command::Connect(id(), false)),
        ];
        for (process, state, icon, words, wanted) in cases {
            let d = describe_with(&view(vec![account(process, state)]), &Busy::default());
            assert_eq!(d.state, icon, "{process:?} {state}");
            assert_eq!(lines(&d.menu)[2], format!("Home: {words}"));
            let Item::Action { command, enabled: true, .. } = &d.menu[3] else { panic!("{:?}", d.menu[3]) };
            assert_eq!(*command, wanted);
        }
    }

    #[test]
    fn a_problem_is_also_seen_while_connected() {
        let first = Account { problem: "the port is in use".into(), ..account(Process::Running, "Running") };
        let second = account(Process::Running, "Running");
        let d = describe_with(&view(vec![first, second]), &Busy::default());
        assert_eq!((d.state, d.tooltip.as_str()), (State::Problem, "TailSocks: 2 of 2 connected, problems: 1"));
        assert_eq!(lines(&d.menu)[2], "Home: connected, there is a problem");
    }

    #[test]
    fn nothing_old_is_shown_without_the_layer() {
        let mut view = view(vec![account(Process::Running, "Running")]);
        let cases = [
            (Link::Connecting, State::Off, "-"),
            (Link::Stopped, State::Off, "[Turn on]"),
            (Link::WrongVersion("reason".into()), State::Problem, "-"),
            (Link::Failed("reason".into()), State::Problem, "[Try now]"),
        ];
        for (link, state, after) in cases {
            view.link = link;
            let d = describe_with(&view, &Busy::default());
            let lines = lines(&d.menu);
            assert_eq!((d.state, lines[3].as_str()), (state, after), "{:?}", view.link);
            assert!(!lines.iter().any(|line| line.contains("Home")), "{lines:?}");
            assert_eq!(lines.last().unwrap(), "![Stop all accounts and quit]");
        }
    }

    #[test]
    fn a_running_call_disables_its_items() {
        let mut first = account(Process::Running, "Running");
        first.peers = vec![exit("n1", "one", true)];
        let second = Account { id: "a2".into(), ..account(Process::Stopped, "") };
        let view = view(vec![first, second]);

        let busy = Busy { accounts: ["a1".to_owned()].into(), stopping: false };
        let menu = lines(&describe_with(&view, &busy).menu);
        for line in ["![Disconnect]", "!*<none>", "!<one>", "[Turn on]", "[Stop all accounts and quit]"] {
            assert!(menu.iter().any(|l| l == line), "{line} in {menu:?}");
        }

        let busy = Busy { stopping: true, ..Busy::default() };
        let menu = lines(&describe_with(&view, &busy).menu);
        for line in ["![Disconnect]", "![Turn on]", "![Quit, accounts keep running]", "![Stopping all accounts…]"] {
            assert!(menu.iter().any(|l| l == line), "{line} in {menu:?}");
        }
    }

    #[test]
    fn a_long_list_keeps_the_selected_exit_node() {
        let mut a = account(Process::Running, "Running");
        a.peers = (0..200).map(|n| exit(&format!("n{n}"), &format!("node{n:03}.x.ts.net"), n % 2 == 0)).collect();
        a.exit_node = "n199".into(); // offline, and the last one
        let menu = menu(&view(vec![a]));
        for line in ["Exit node: node199 (offline):", "*<node199 (offline)>", "[All exit nodes…]"] {
            assert!(menu.iter().any(|l| l == line), "{line} in {menu:?}");
        }
        assert_eq!(menu.iter().filter(|line| line.contains("<node")).count(), MAX_EXIT_NODES);
    }

    #[test]
    fn exit_nodes_that_are_gone_or_share_a_name() {
        let mut a = account(Process::Running, "Running");
        a.exit_node = "gone".into();
        a.peers = vec![exit("n1", "nas.one.ts.net", true), exit("n2", "nas.two.ts.net", true)];
        let want = ["Exit node: unavailable:", "<none>", "*<unavailable>", "<nas.one.ts.net>", "<nas.two.ts.net>"];
        assert_eq!(menu(&view(vec![a]))[4..9], want);
    }

    /// They come and go all the time, and each new menu is work for the system.
    #[test]
    fn other_devices_change_nothing() {
        let mut a = account(Process::Running, "Running");
        a.peers = vec![Node { id: "phone".into(), name: "phone".into(), online: true, ..Node::default() }];
        let before = describe_with(&view(vec![a.clone()]), &Busy::default());
        a.peers[0].online = false;
        assert_eq!(describe_with(&view(vec![a]), &Busy::default()), before);
    }

    #[test]
    fn calls() {
        let id = || "a1".to_owned();
        let cases = [
            (Command::Start(id()), json!({"method": "account.start", "params": {"id": "a1"}})),
            (Command::Stop(id()), json!({"method": "account.stop", "params": {"id": "a1"}})),
            (
                Command::Connect(id(), false),
                json!({"method": "account.set", "params": {"id": "a1", "connected": false}}),
            ),
            (
                Command::ExitNode(id(), String::new()),
                json!({"method": "account.set", "params": {"id": "a1", "exit_node": ""}}),
            ),
            (Command::StopAllAndQuit, json!({"method": "shutdown", "params": {"stop_accounts": true}})),
        ];
        for (command, call) in cases {
            assert_eq!(serde_json::to_value(command.call().unwrap()).unwrap(), call);
        }
        assert!(Command::Quit.call().is_none());
    }

    /// On macOS and Windows a left click is for the popover and the right
    /// one, or a control-click on macOS, for the menu that tray-icon opens
    /// itself. On Linux it stays as it was: a left click shows the window.
    #[test]
    fn what_a_click_on_the_icon_does() {
        use MouseButton::{Left, Middle, Right};
        use MouseButtonState::{Down, Up};

        let cases = [
            (Os::Mac, Left, Down, false, Click::Popover),
            (Os::Mac, Left, Down, true, Click::Nothing),
            (Os::Mac, Left, Up, false, Click::Nothing),
            (Os::Mac, Right, Down, false, Click::Nothing),
            (Os::Mac, Right, Up, false, Click::Nothing),
            (Os::Mac, Middle, Down, false, Click::Nothing),
        ];
        for (os, button, state, control, want) in cases {
            assert_eq!(click(os, button, state, control), want, "{os:?} {button:?} {state:?} {control}");
        }
        for (os, left) in [(Os::Windows, Click::Popover), (Os::Linux, Click::Show)] {
            for control in [false, true] {
                assert_eq!(click(os, Left, Up, control), left, "{os:?}");
                assert_eq!(click(os, Left, Down, control), Click::Nothing, "{os:?}");
                assert_eq!(click(os, Right, Up, control), Click::Nothing, "{os:?}");
                assert_eq!(click(os, Right, Down, control), Click::Nothing, "{os:?}");
                assert_eq!(click(os, Middle, Up, control), Click::Nothing, "{os:?}");
            }
        }
        let here = if cfg!(target_os = "macos") { Click::Popover } else { Click::Nothing };
        assert_eq!(click(Os::CURRENT, Left, Down, false), here);

        // A double click shows the window, only on Windows.
        assert_eq!(double_click(Os::Windows, Left), Click::Show);
        assert_eq!(double_click(Os::Windows, Right), Click::Nothing);
        for os in [Os::Mac, Os::Linux] {
            assert_eq!(double_click(os, Left), Click::Nothing, "{os:?}");
        }
    }

    #[test]
    fn a_flyout_needs_an_icon_and_its_monitor() {
        use eframe::egui::{Rect, pos2, vec2};

        let monitor = Rect::from_min_size(pos2(0.0, 0.0), vec2(1920.0, 1080.0));
        let work = Rect::from_min_size(pos2(0.0, 0.0), vec2(1920.0, 1032.0));
        let icon = Rect::from_min_size(pos2(1700.0, 1044.0), vec2(24.0, 24.0));
        let anchor = taskbar_anchor(icon, monitor, work, Some(26100)).unwrap();
        assert_eq!((anchor.icon, anchor.screen), (icon, None));
        let bar = anchor.taskbar.unwrap();
        assert_eq!((bar.monitor, bar.work, bar.gap), (monitor, work, 12.0));
        assert_eq!(taskbar_anchor(icon, monitor, work, Some(19045)).unwrap().taskbar.unwrap().gap, 0.0);
        let nothing = Rect::from_min_size(pos2(0.0, 0.0), vec2(0.0, 0.0));
        assert_eq!(taskbar_anchor(nothing, monitor, work, None), None, "the window instead");
        assert_eq!(taskbar_anchor(icon, monitor, nothing, None), None);
    }

    /// The popover takes these from the menu, so they must be its items.
    #[test]
    fn an_account_is_described_once_for_the_menu_and_the_popover() {
        let mut a = account(Process::Running, "Running");
        a.peers = vec![exit("n1", "one.x.ts.net", true)];
        let i18n = I18n::new(Some("en"));
        let m = account_menu(&a, &i18n, &Busy::default());
        assert_eq!((m.name.as_str(), m.state.as_str(), m.tone), ("Home", "connected", Tone::Good));
        assert_eq!((m.button.text.as_str(), &m.button.command), ("Disconnect", &Command::Connect("a1".into(), false)));
        let exit = m.exit.unwrap();
        assert_eq!(exit.title, "Exit node: none");
        let chosen: Vec<_> = exit.choices.iter().map(|(text, _, chosen)| (text.as_str(), *chosen)).collect();
        assert_eq!(chosen, [("none", true), ("one", false)]);
        assert!(exit.all.is_none());

        let broken = Account { problem: "the port is in use".into(), ..account(Process::Running, "Running") };
        assert_eq!(account_menu(&broken, &i18n, &Busy::default()).tone, Tone::Warn);
        let other = account(Process::Running, "Somewhere");
        assert_eq!(account_menu(&other, &i18n, &Busy::default()).tone, Tone::Unknown, "never off");
    }

    #[test]
    fn texts_fit_into_a_menu() {
        assert_eq!(short("a\nb", 3), "a b");
        assert_eq!(short("привет", 6), "привет");
        assert_eq!(short("привет!", 6), "приве…");
        assert_eq!(label("R&D"), "R&&D");
    }
}
