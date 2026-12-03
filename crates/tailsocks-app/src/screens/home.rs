//! The home page in its four views, and the page where the user arranges it.
//! What it says comes from [`crate::home`], and where it is from
//! [`crate::home::layout`]. Drawing only collects what the user does, and this
//! is done when the page is drawn.

use std::sync::Arc;

use eframe::egui::{Button, Context, DragAndDrop, Event, Id, Key, Modifiers, Popup, Ui};
use serde_json::Value;
use tailsocks_backend::{Account, Link};

use super::account_form::Jobs;
use super::goto::Goto;
use super::speed::glance::{self, Glances};
use super::{accounts, alerts};
use crate::apps::Apps;
use crate::design::{Icon, Tokens, Tone, layout as page_layout, parts};
use crate::experimental::{self, Feature};
use crate::general::{General, Given};
use crate::home::layout::{Change, HomeView, Kind, Layout, List, Placed};
use crate::home::mode::ModeCall;
use crate::home::tiles::{self, Command, Home, SystemProxy};
use crate::home::wait::{Timer, Wait};
use crate::i18n::I18n;
use crate::ui::{Cx, Page};

mod arrange;
mod blocks;
mod edit;
mod extra;
mod grid;
mod live;
mod look;
mod mode;
mod phone;
pub mod probes;
#[cfg(test)]
mod testing;
mod top;

use super::exit_nodes::Changes;
use arrange::Dragged;
pub use look::settings;
use probes::Probes;
pub use probes::remember_netcheck;

/// How many changes can be undone, until the window is closed.
const UNDO: usize = 50;
/// How long a button says that it has copied, in seconds.
const COPIED: f64 = 2.0;
/// More of the other accounts would push the tiles out of a small window.
const MOST_OTHERS: usize = 3;
/// The height of the buttons on a tile that is arranged.
const TOOLS: f32 = 34.0;
const SMALL: f32 = 28.0;

fn view_text(view: HomeView) -> &'static str {
    match view {
        HomeView::Phone => "home-view-phone",
        HomeView::Accounts => "home-view-accounts",
        HomeView::One => "home-view-one",
        HomeView::All => "home-view-all",
    }
}

/// What the home page wants from another page, which it has opened.
#[derive(Debug, PartialEq)]
pub enum Wish {
    AddAccount,
    /// A page inside of the one that was opened, and the account's ID.
    Go(Goto, Option<String>),
    /// The title of a setting.
    FindSetting(&'static str),
    /// Of the chosen account.
    ShowLog,
}

#[derive(Clone, Copy, Debug, PartialEq)]
enum Dialog {
    Add,
    Reset,
}

#[derive(Clone, Debug, PartialEq)]
enum Act {
    Do(Command),
    Change(Change),
    Undo,
    Ask(Dialog),
    Close,
    Edit,
    Done,
    /// Shows or hides the details of a warning.
    Unfold(Id),
    /// Gives a tile the focus, and scrolls to it.
    Reveal(Id),
    /// A mode chosen in the account's card, see [`crate::home::mode`].
    Mode(ModeCall),
}

pub struct Screen {
    general: Arc<General>,
    apps: Apps,
    /// What each change has changed, the newest last.
    history: Vec<(HomeView, Value)>,
    dialog: Option<Dialog>,
    /// The dialog has not been drawn yet.
    opened: bool,
    reveal: Option<Id>,
    /// The warnings whose details are shown, until the window is closed.
    open: Vec<Id>,
    /// What was copied, and when.
    copied: Option<(String, f64)>,
    /// A tile was dragged in the last frame, so Escape only ends that.
    dragging: bool,
    timer: Timer,
    /// See [`Timer::update`].
    wait: Option<(Wait, f64)>,
    glances: Glances,
    /// The tiles for `glances` that could be seen in the last frame.
    seen: Vec<glance::Key>,
    probes: Probes,
    /// The same for `probes`.
    probed: Vec<probes::Key>,
    /// The switch for the mode in the account's card.
    modes: mode::Modes,
    pub wish: Option<Wish>,
}

impl Default for Screen {
    fn default() -> Screen {
        Screen::new(Arc::new(General::pretended(Given::default())), Apps::pretended())
    }
}

impl Screen {
    pub fn new(general: Arc<General>, apps: Apps) -> Screen {
        Screen {
            general,
            apps,
            history: Vec::new(),
            dialog: None,
            opened: false,
            reveal: None,
            open: Vec::new(),
            copied: None,
            dragging: false,
            timer: Timer::default(),
            wait: None,
            glances: Glances::default(),
            seen: Vec::new(),
            probes: Probes::default(),
            probed: Vec::new(),
            modes: mode::Modes::default(),
            wish: None,
        }
    }

    /// The title of the page with its buttons. It does not scroll away, so it
    /// always says which account is chosen.
    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let (t, i18n) = (Tokens::new(cx.theme), cx.i18n);
        let accounts = &cx.view.snapshot.accounts;
        let editing = *cx.page == Page::HomeEdit;
        let narrow = parts::is_narrow(ui.ctx());
        let one = self.general.home_view().is_of_one();
        parts::page_header(ui, &t, i18n, &i18n.t("home-title"), |ui| {
            if accounts.is_empty() {
                return;
            }
            if editing {
                if ui.add(parts::button(&t, &i18n.t("home-done"), true)).clicked() {
                    *cx.page = Page::Home;
                }
            } else {
                let name = i18n.t("home-edit");
                let edit = if narrow {
                    parts::icon_button(ui, &t, Icon::Edit, &name, true)
                } else {
                    ui.add(parts::button(&t, &i18n.t("home-edit-short"), false)).on_hover_text(name)
                };
                if edit.clicked() {
                    *cx.page = Page::HomeEdit;
                }
            }
            if one && accounts.len() > 1 {
                let home = Home { view: cx.view, i18n, system_proxy: &SystemProxy::Off };
                let chosen = cx.account().map_or(String::new(), |account| account.name.clone());
                let width = ui.available_width().min(if narrow { 150.0 } else { 220.0 });
                let list = parts::combo(&t, "home-account", width).selected_text(chosen);
                list.show_ui(ui, |ui| {
                    for account in accounts {
                        let text = format!("{}: {}", account.name, home.state(account).1);
                        ui.selectable_value(cx.account, Some(account.id.clone()), text);
                    }
                });
            }
        });
    }

    /// The worst warning of all accounts, above everything else on the home
    /// page, in one line with the number of the others. Call it on every page,
    /// so that it is known how long an account waits.
    pub fn worst(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let current = cx.account().filter(|_| cx.view.link == Link::Connected);
        self.wait = self.timer.update(ui.input(|i| i.time), current);
        if !matches!(*cx.page, Page::Home | Page::HomeEdit) {
            return;
        }
        let (ctx, general, system_proxy) = (ui.ctx().clone(), self.general.clone(), SystemProxy::Off);
        let mut draw = self.draw(&ctx, cx, &general, &system_proxy);
        let view = draw.view;
        draw.top(ui);
        let acts = draw.acts;
        self.act_all(&ctx, cx, view, acts);
    }

    /// For one frame.
    fn draw<'a>(&self, ctx: &Context, cx: &'a Cx<'_>, general: &'a General, system_proxy: &'a SystemProxy) -> Draw<'a> {
        let home = Home { view: cx.view, i18n: cx.i18n, system_proxy };
        let view = general.home_view();
        Draw {
            t: Tokens::new(cx.theme),
            home,
            general,
            view,
            layout: Layout::read(&general.settings().home, view),
            ids: home.accounts().iter().map(|account| account.id.as_str()).collect(),
            selected: cx.account.as_ref().and_then(|id| home.account(id)),
            jobs: Jobs::of(ctx),
            root: Id::unique(("home", ctx.viewport_id())),
            narrow: parts::is_narrow(ctx),
            editing: *cx.page == Page::HomeEdit,
            can_undo: self.history.iter().any(|(changed, _)| *changed == view),
            open: self.open.clone(),
            copied: self.copied.as_ref().map(|(text, _)| text.clone()),
            wait: self.wait,
            off: Vec::new(),
            glances: None,
            seen: Vec::new(),
            probes: None,
            probed: Vec::new(),
            tun: None,
            mode_busy: false,
            mode_error: None,
            reveal: None,
            acts: Vec::new(),
        }
    }

    /// Everything under the header. It is as high as it needs to be.
    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        if cx.view.snapshot.accounts.is_empty() && *cx.page == Page::HomeEdit {
            *cx.page = Page::Home;
        }
        let ctx = ui.ctx().clone();
        // All of this has its own keys.
        let busy = self.dialog.is_some() || Popup::is_any_open(&ctx) || ctx.memory(|m| m.top_modal_layer().is_some());
        let now = ui.input(|i| i.time);
        self.copied.take_if(|(_, at)| now >= *at + COPIED);

        let (general, system_proxy) = (self.general.clone(), SystemProxy::of(&self.apps));
        let reveal = self.reveal.take();
        self.glances.update(ui, cx, &self.seen);
        self.probes.update(ui, cx, &self.probed);
        // Only the card of the phone's view has the switch.
        let mode_seen = general.home_view() == HomeView::Phone
            && matches!(*cx.page, Page::Home | Page::HomeEdit)
            && experimental::shown(ui, cx, Feature::Tun, false);
        self.modes.update(ui, cx, mode_seen);
        Changes::of(&ctx).update(ui, cx); // the quick menu of exit nodes waits for it
        let mut draw = Draw { reveal, ..self.draw(&ctx, cx, &general, &system_proxy) };
        draw.glances = Some(&self.glances);
        draw.probes = Some(&self.probes);
        if mode_seen {
            draw.tun = self.modes.tun();
        }
        draw.mode_busy = self.modes.busy();
        draw.mode_error = self.modes.error.clone();
        draw.off = switched_off(ui, cx, &draw, self.dialog == Some(Dialog::Add));
        let (view, editing) = (draw.view, draw.editing);
        page_layout::page(ui, |ui| {
            ui.spacing_mut().item_spacing.y = 12.0;
            draw.bar(ui);
            draw.page(ui);
        });
        if let Some(dialog) = self.dialog {
            draw.dialog(&ctx, dialog, std::mem::take(&mut self.opened));
        }
        draw.dragged(ui);
        let (mut acts, seen, probed) = (draw.acts, draw.seen, draw.probed);
        if self.seen != seen || self.probed != probed {
            (self.seen, self.probed) = (seen, probed);
            ctx.request_repaint(); // with what the new ones say
        }
        // These need the place in the window for their questions.
        acts.retain(|act| match act {
            Act::Do(Command::Measure(id)) => {
                self.probes.measure(ui, cx, id);
                false
            }
            Act::Mode(call) => {
                self.modes.choose(ui, cx, call.clone());
                false
            }
            Act::Do(Command::SelectExit { account, node }) => {
                if let Some(account) = cx.view.snapshot.accounts.iter().find(|a| a.id == *account) {
                    Changes::of(&ctx).select(ui, cx, account, node);
                }
                false
            }
            _ => true,
        });
        if !busy {
            let keys = pressed(ui);
            if keys.iter().any(|(key, with)| *key == Key::Z && with.command && !with.shift && !with.alt) {
                acts.push(Act::Undo);
            }
            if editing && !self.dragging && keys.iter().any(|(key, _)| *key == Key::Escape) {
                acts.push(Act::Done);
            }
        }
        self.modes.question(ui, cx);
        self.dragging = DragAndDrop::has_payload_of_type::<Dragged>(&ctx);
        self.act_all(&ctx, cx, view, acts);
    }

    fn act_all(&mut self, ctx: &Context, cx: &mut Cx, view: HomeView, acts: Vec<Act>) {
        for act in acts {
            self.act(ctx, cx, view, act);
            ctx.request_repaint();
        }
    }

    fn act(&mut self, ctx: &Context, cx: &mut Cx, view: HomeView, act: Act) {
        match act {
            Act::Do(command) => self.run(ctx, cx, command),
            Act::Change(change) => {
                let ids: Vec<&str> = cx.view.snapshot.accounts.iter().map(|account| account.id.as_str()).collect();
                if let Some(before) = self.general.change_home(view, &ids, &change) {
                    self.history.push((view, before));
                    let too_many = self.history.len().saturating_sub(UNDO);
                    self.history.drain(..too_many);
                }
            }
            Act::Undo => {
                if let Some(last) = self.history.iter().rposition(|(changed, _)| *changed == view) {
                    let (view, before) = self.history.remove(last);
                    self.general.undo_home(view, before);
                }
            }
            Act::Ask(dialog) => (self.dialog, self.opened) = (Some(dialog), true),
            Act::Close => self.dialog = None,
            Act::Edit => *cx.page = Page::HomeEdit,
            Act::Done => *cx.page = Page::Home,
            Act::Unfold(id) => match self.open.iter().position(|open| *open == id) {
                Some(n) => _ = self.open.swap_remove(n),
                None => self.open.push(id),
            },
            Act::Reveal(id) => {
                ctx.memory_mut(|memory| memory.request_focus(id));
                self.reveal = Some(id);
            }
            Act::Mode(_) => {} // see `Screen::ui`
        }
    }

    fn run(&mut self, ctx: &Context, cx: &mut Cx, command: Command) {
        match command {
            Command::Open { page, account } => {
                if account.is_some() {
                    *cx.account = account;
                }
                *cx.page = page;
            }
            Command::Go { to, account } => {
                if account.is_some() {
                    cx.account.clone_from(&account);
                }
                *cx.page = to.page();
                self.wish = Some(Wish::Go(to, account));
            }
            Command::FindSetting { title, account } => {
                (*cx.account, *cx.page) = (Some(account), Page::Settings);
                self.wish = Some(Wish::FindSetting(title));
            }
            Command::ShowLog(account) => {
                (*cx.account, *cx.page) = (Some(account), Page::Logs);
                self.wish = Some(Wish::ShowLog);
            }
            Command::AddAccount => {
                *cx.page = Page::Accounts;
                self.wish = Some(Wish::AddAccount);
            }
            Command::Copy(text) => {
                ctx.copy_text(text.clone());
                self.copied = Some((text, ctx.input(|i| i.time)));
                ctx.request_repaint_after_secs(COPIED as f32);
            }
            // See `Screen::ui`, and the menu of the tile.
            Command::Measure(_) | Command::SelectExit { .. } | Command::ExitMenu(_) => {}
            Command::Do(action, id) => {
                let jobs = Jobs::of(ctx);
                let account = cx.view.snapshot.accounts.iter().find(|account| account.id == id);
                if let Some(account) = account.filter(|_| !jobs.get(&id).running) {
                    jobs.send(cx.backend, ctx, account, accounts::button(action, &id).0);
                }
            }
        }
    }
}

fn pressed(ui: &Ui) -> Vec<(Key, Modifiers)> {
    ui.input(|i| {
        let key = |event: &Event| match event {
            Event::Key { key, pressed: true, modifiers, .. } => Some((*key, *modifiers)),
            _ => None,
        };
        i.events.iter().filter_map(key).collect()
    })
}

/// Says whether it was clicked. The keyboard does not close a menu by itself.
fn menu_item(ui: &mut Ui, text: String, enabled: bool) -> bool {
    let clicked = ui.add_enabled(enabled, Button::new(text)).clicked();
    if clicked {
        ui.close();
    }
    clicked
}

/// One frame.
struct Draw<'a> {
    t: Tokens,
    home: Home<'a>,
    general: &'a General,
    view: HomeView,
    layout: Layout,
    /// Of the accounts, in the order of the layer.
    ids: Vec<&'a str>,
    selected: Option<&'a Account>,
    jobs: Jobs,
    /// Of this window's home page.
    root: Id,
    narrow: bool,
    editing: bool,
    can_undo: bool,
    /// See [`Screen::open`].
    open: Vec<Id>,
    copied: Option<String>,
    /// Of the chosen account, see [`Timer::update`].
    wait: Option<(Wait, f64)>,
    /// See [`switched_off`].
    off: Vec<Kind>,
    /// Of the tiles that could be seen in the last frame.
    glances: Option<&'a Glances>,
    /// The same of this frame, for the next one.
    seen: Vec<glance::Key>,
    probes: Option<&'a Probes>,
    /// See [`Screen::probed`].
    probed: Vec<probes::Key>,
    /// The TUN service's state for the switch for the mode, `None` where it
    /// is not shown. See [`crate::home::mode::mode_switch`].
    tun: Option<tailsocks_backend::protocol::Tun>,
    /// A change of the mode is under way.
    mode_busy: bool,
    mode_error: Option<tailsocks_backend::Error>,
    reveal: Option<Id>,
    acts: Vec<Act>,
}

/// The kinds whose experimental feature is not shown now. This may ask the
/// layer, so it is only about tiles that are there, or that can be `adding`.
fn switched_off(ui: &Ui, cx: &Cx, draw: &Draw, adding: bool) -> Vec<Kind> {
    let placed = draw.view.lists().iter().flat_map(|list| draw.layout.shown(*list, &draw.ids));
    let placed: Vec<Kind> = placed.map(|tile| tile.kind).collect();
    let wanted = |kind: &Kind| adding || placed.contains(kind);
    let is_off = |kind: &Kind| tiles::feature(*kind).is_some_and(|f| !experimental::shown(ui, cx, f, false));
    Kind::ALL.into_iter().filter(wanted).filter(is_off).collect()
}

impl<'a> Draw<'a> {
    /// Of those that the user has not hidden and that have something to show.
    /// Where they are arranged, also those with nothing to show are there,
    /// dimmed, so that they can be moved and removed.
    fn is_here(&self, tile: &Placed, account: Option<&Account>) -> bool {
        let owner = tile.account.as_ref().map_or(account, |id| self.home.account(id));
        let has_something = self.editing || owner.is_none_or(|owner| tiles::has_something(tile.kind, owner));
        !self.off.contains(&tile.kind) && has_something
    }

    fn i18n(&self) -> &'a I18n {
        self.home.i18n
    }

    fn text(&self, id: &str) -> String {
        self.i18n().t(id)
    }

    fn named(&self, id: &str, name: &str) -> String {
        self.i18n().tf(id, &[("name", name.into())])
    }

    fn button(&mut self, ui: &mut Ui, text: &str, primary: bool, act: Act) {
        if ui.add(parts::button(&self.t, text, primary)).clicked() {
            self.acts.push(act);
        }
    }

    /// One line, which `details` are below after a click.
    fn line(
        &mut self,
        ui: &mut Ui,
        id: Id,
        tone: Tone,
        [owner, title, more]: [&str; 3],
        details: impl FnOnce(&mut Draw<'a>, &mut Ui),
    ) {
        let (t, i18n, open) = (self.t.clone(), self.i18n(), self.open.contains(&id));
        if alerts::line(ui, &t, i18n, (id, tone, open), [owner, title, more], |ui| details(self, ui)) {
            self.acts.push(Act::Unfold(id));
        }
    }

    fn count(&self, id: &str, count: usize) -> String {
        self.i18n().tf(id, &[("count", count.into())])
    }

    fn page(&mut self, ui: &mut Ui) {
        match self.view {
            HomeView::Phone => self.phone(ui),
            HomeView::Accounts => {
                let worst = self.account_on_top().map(|account| account.id.as_str());
                for (n, id) in self.layout.order(&self.ids).into_iter().enumerate() {
                    if let Some(account) = self.home.account(id) {
                        // That of the first block is right above it.
                        self.block(ui, account, n > 0 || Some(id) != worst);
                    }
                }
                if self.ids.len() > 1 {
                    parts::title(ui, &self.t, &self.text("home-shared"));
                }
                self.grid(ui, List::Shared, None);
            }
            HomeView::One => {
                if let Some(account) = self.selected {
                    self.failure(ui, account);
                }
                self.others(ui);
                self.grid(ui, List::One, self.selected);
            }
            HomeView::All => {
                for account in self.home.accounts() {
                    self.failure(ui, account);
                }
                self.grid(ui, List::All, None);
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::vec2;
    use pinus_egui_kit::theme::Preset;

    use super::testing::{Window, two};
    use super::*;

    #[test]
    fn drawing_sends_and_saves_nothing_and_fits() {
        let demo = crate::demo::backend(false).view();
        for view in HomeView::ALL {
            for page in [Page::Home, Page::HomeEdit] {
                for (language, preset) in [("en", Preset::Fluent), ("ru", Preset::Mac), ("ru", Preset::Adwaita)] {
                    for link in [Link::Connected, Link::Failed("gone".into())] {
                        let mut window = Window::new(view, demo.snapshot.accounts.clone());
                        window.fake.view.lock().unwrap().link = link;
                        (window.page, window.language, window.preset) = (page, language, preset);
                        window.account = demo.snapshot.accounts.first().map(|account| account.id.clone());
                        window.size = vec2(560.0, 420.0);
                        window.settle();
                        assert_eq!((window.calls(), window.saved()), (0, Value::Null));
                        let wide = window.texts.iter().find(|(_, rect)| rect.right() > 561.0 || rect.left() < -1.0);
                        assert_eq!(wide, None, "{view:?} {page:?} {language} {preset:?}");
                    }
                }
            }
        }
    }

    #[test]
    fn without_the_layer_nothing_is_current_and_nothing_can_be_done() {
        for view in HomeView::ALL {
            let mut window = Window::new(view, two());
            window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
            assert!(window.shows("Unknown"), "{view:?}");
            for text in ["Connected", "Disconnected", "Disconnect", "Connect"] {
                assert!(!window.texts.iter().any(|(shown, _)| shown == text), "{view:?}: {text}");
            }
            assert!(window.shows("Last known state: Connected"), "{view:?}");
        }
    }
}
