use std::cell::RefCell;

use eframe::egui::{Align, Id, Layout, Popup, RichText, Ui, Vec2, vec2};
use tailsocks_backend::{Account, Link, Node};

use super::copy;
use super::device::{self, Details};
use super::exit_nodes::Changes;
use super::nodes::{self, Cache, Columns, Filter, Found, MenuRow, Place};
use super::ping_all::{Click, PingAll};
use super::share::{self, Sharing};
use super::tailnet_map;
use super::traffic::{Data, Traffic};
use super::whois;
use crate::design::layout::{self, Class};
use crate::design::{Icon, Tokens, Tone, motion, parts};
use crate::errors::Failure;
use crate::ssh::Cli;
use crate::ui::{Cx, Page};

#[derive(Default)]
pub struct Screen {
    filter: Filter,
    cache: Cache,
    ping: PingAll,
    traffic: Traffic,
    /// The device whose details are shown: instead of the list in a narrow
    /// window, and next to it in a wide one (see [`Screen::split`]).
    details: Option<Details>,
    cli: Option<Cli>,
    /// The map of the tailnet, which is shown instead of the list.
    map: tailnet_map::Screen,
    /// One that cannot share until the app sets it.
    pub sharing: Sharing,
    /// The IDs of an account and of its device, for the page that sends files.
    pub send_to: Option<(String, String)>,
    /// It is shown instead of the list, and never together with the details.
    whois: Option<whois::Page>,
    /// Shown instead of all of them. Its way back leads to what was there.
    remote: Option<super::remote::Screen>,
    /// The page is wide enough for the list and the details next to each
    /// other. The header says it, and the page does what the header did.
    split: bool,
    /// What the pane next to the list shows while nothing is chosen: this
    /// device. Only drawing: the window that gets narrow has the list, not a
    /// page of it. It belongs to the account whose ID it holds.
    fallback: Option<(String, Details)>,
    /// The bar above the page holds the search field, so the page does not.
    search_in_bar: bool,
}

/// About as high as the empty state of the pane, for centring it.
const EMPTY_HEIGHT: f32 = 110.0;

/// Narrower rows have no address. It is on the device's page and in the menu.
const ADDRESSES: f32 = 460.0;

/// What all rows need.
struct List<'a> {
    account: &'a Account,
    traffic: Option<&'a Data>,
    cli: Option<&'a Cli>,
    ping: &'a PingAll,
    now: i64,
    /// See [`nodes::state_width`].
    state_width: f32,
}

/// How the rows of a list look.
#[derive(Clone, Copy, Debug, PartialEq)]
enum Style {
    /// Name, and the rest in one weak line: for a narrow window.
    Classic,
    /// Columns that line up, for a list with the whole width.
    Columns,
    /// Name and mark of the state, for the list next to the details.
    Flat,
}

/// The row of a device. The rest has IDs from it.
fn row_id(account: &str, node: &str) -> Id {
    Id::unique(("device", account, node))
}

/// What every kind of row says about a device.
struct Facts {
    name: String,
    tone: Tone,
    state: String,
    /// The ping, and the full text of it.
    time: String,
    time_info: String,
    /// What a screen reader hears for the row.
    heard: String,
}

fn facts(cx: &Cx, list: &List, (node, own): (&Node, bool)) -> Facts {
    let List { account, traffic, ping, now, .. } = *list;
    let name = nodes::short_name(node, nodes::domain(account)).to_owned();
    let (tone, state) = nodes::row_state(cx, node);
    let (time, time_info) = ping.words(cx.i18n, node);
    let mut details = vec![nodes::was(cx, node), time_info.clone()];
    details.extend(device::summary(cx.i18n, node, own, traffic, now));
    let heard = format!("{name}, {state}, {}", nodes::join(&details));
    Facts { name, tone, state, time, time_info, heard }
}

/// The name of a device, with a note that it is this one.
fn name_cell(ui: &mut Ui, t: &Tokens, cx: &Cx, node: &Node, (name, own): (&str, bool)) {
    nodes::device_icon(ui, t, node);
    nodes::line(ui, name);
    if own && ui.available_width() > 60.0 {
        nodes::line(ui, RichText::new(cx.t("devices-this")).small().color(t.weak));
    }
}

/// The button that copies, with its menu. Draws from the right.
fn copy_button(ui: &mut Ui, t: &Tokens, cx: &Cx, list: &List, node: &Node, id: Id) {
    let (_, rect) = ui.allocate_space(Vec2::splat(t.control.max(24.0)));
    let what = cx.t("devices-copy");
    let button = parts::icon_button_at(ui, t, rect, id.with("copy"), (Icon::Copy, &what), true);
    Popup::menu(&button).show(|ui| copy::menu(ui, cx, list.cli, list.account, node));
}

/// A column of fixed width, which cuts what does not fit. Draws from the right.
fn column(ui: &mut Ui, t: &Tokens, width: f32, text: &str) {
    let size = vec2(width, ui.available_height());
    ui.allocate_ui_with_layout(size, Layout::left_to_right(Align::Center), |ui| {
        ui.set_min_width(width);
        if !text.is_empty() {
            nodes::line(ui, RichText::new(text).small().color(t.weak));
        }
    });
}

/// The row of a device. Says if its details were asked for.
fn device_row(
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    list: &List,
    (node, own): (&Node, bool),
    (place, style, chosen): (Place, Style, bool),
    columns: Columns,
) -> bool {
    let (id, account) = (row_id(&list.account.id, &node.id), list.account);
    let f = facts(cx, list, (node, own));
    let name_of_row = Some(f.heard.as_str());
    let row = match style {
        Style::Flat => {
            let right = |ui: &mut Ui| {
                nodes::mark(ui, t, f.tone);
                if !f.time.is_empty() {
                    nodes::line(ui, RichText::new(&f.time).small().color(t.weak));
                }
            };
            nodes::flat_row(ui, t, (id, chosen, place), name_of_row, right, |ui| {
                name_cell(ui, t, cx, node, (&f.name, own))
            })
        }
        Style::Columns => {
            let right = |ui: &mut Ui| {
                copy_button(ui, t, cx, list, node, id);
                nodes::state_at_end(ui, t, list.state_width, (f.tone, &f.state));
                let was = nodes::join(&[f.time.clone(), nodes::was(cx, node)]);
                let seen = device::seen(cx.i18n, node, list.now).unwrap_or_default();
                if columns.time {
                    column(ui, t, nodes::TIME, if was.is_empty() { &seen } else { &was });
                }
                if columns.address {
                    let address = share::address(node).map(|address| address.to_string());
                    column(ui, t, nodes::ADDRESS, &address.unwrap_or_default());
                }
                if columns.os {
                    column(ui, t, nodes::OS, nodes::os_name(&node.os));
                }
            };
            nodes::row(ui, t, (id, place), name_of_row, right, |ui| name_cell(ui, t, cx, node, (&f.name, own)))
        }
        Style::Classic => {
            let right = |ui: &mut Ui| {
                let wide = ui.available_width() >= ADDRESSES;
                copy_button(ui, t, cx, list, node, id);
                nodes::state_at_end(ui, t, list.state_width, (f.tone, &f.state));
                let address = share::address(node).filter(|_| wide).map(|address| address.to_string());
                let was = Some(nodes::was(cx, node)).filter(|was| !was.is_empty());
                let text = nodes::join(&[f.time.clone(), was.or(address).unwrap_or_default()]);
                if !text.is_empty() {
                    nodes::line(ui, RichText::new(text).small().color(t.weak));
                }
            };
            nodes::row(ui, t, (id, place), name_of_row, right, |ui| name_cell(ui, t, cx, node, (&f.name, own)))
        }
    };
    row.context_menu(|ui| copy::menu(ui, cx, list.cli, account, node));
    let open = row.clicked();
    row.on_hover_text([nodes::tooltip(node), f.time_info.clone()].join("\n").trim_end());
    open
}

/// What the list needs besides the account, for one frame.
struct ListState<'a> {
    filter: &'a mut Filter,
    found: &'a Found,
    ping: &'a mut PingAll,
    /// The devices or the filter changed, see [`Cache::update`].
    again: bool,
    traffic: Option<&'a Data>,
    cli: Option<&'a Cli>,
    /// The title and the count of the row of what is managed, which is the
    /// first one of a list next to the details.
    managed: Option<(String, String)>,
    /// Set if that row was clicked.
    managed_clicked: &'a mut bool,
}

/// The hint about other filters, the test of all devices if it is open, and
/// the rows. Returns the device whose row was clicked.
fn list_body<'a>(
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    account: &'a Account,
    state: ListState,
    (style, chosen): (Style, Option<&str>),
) -> Option<&'a Node> {
    let ListState { filter, found, ping, again, traffic, cli, managed, managed_clicked } = state;
    nodes::kinds(ui, t, cx, found, filter);
    ping.update(ui, cx, account, &found.peers, again);
    if ping.open {
        let content = |group: &mut parts::Group| ping.row(group, cx, account, &found.peers);
        let row = ui.push_id("ping all", |ui| parts::setting_group(ui, t, cx.i18n, "", content));
        if let Some(click) = row.inner {
            ping.act(ui, account, &found.peers, click);
        }
    }

    let state_width = nodes::state_width(ui, cx);
    let list = List { account, traffic, cli, ping: &*ping, now: device::now(), state_width };
    let (pad, side) = (if t.is_mac() { 12.0 } else { 16.0 }, t.control.max(24.0));
    let columns = nodes::columns(ui.available_width() - 2.0 * pad, state_width, side);
    let mut opened = None;
    let mut one = |ui: &mut Ui, node: &'a Node, own: bool, place: Place| {
        let is_chosen = chosen == Some(node.id.as_str());
        if device_row(ui, t, cx, &list, (node, own), (place, style, is_chosen), columns) {
            opened = Some(node);
        }
    };
    let own = account.node.as_ref().filter(|_| found.own);
    if style == Style::Flat {
        // One list: the same pitch from the first row to the last.
        let lead = usize::from(managed.is_some());
        let first = lead + usize::from(own.is_some());
        nodes::rows(ui, t, first + found.peers.len(), |ui, n, place| {
            if let (Some((title, count)), true) = (&managed, n < lead) {
                *managed_clicked |= managed_row(ui, t, title, count, place);
            } else if let (Some(node), true) = (own, n == lead) {
                one(ui, node, true, place);
            } else {
                one(ui, &account.peers[found.peers[n - first]], false, place);
            }
        });
    } else {
        if let Some(node) = own {
            nodes::rows(ui, t, 1, |ui, _, place| one(ui, node, true, place));
        }
        nodes::rows(ui, t, found.peers.len(), |ui, n, place| one(ui, &account.peers[found.peers[n]], false, place));
    }
    nodes::empty(ui, t, cx, found, filter);
    opened
}

/// The row of what is managed, as the first one of the list next to the
/// details. Says whether it was clicked.
fn managed_row(ui: &mut Ui, t: &Tokens, title: &str, count: &str, place: Place) -> bool {
    let id = Id::unique("managed devices row");
    let right = |ui: &mut Ui| nodes::line(ui, RichText::new(count).small().color(t.weak));
    let left = |ui: &mut Ui| {
        let (_, icon) = ui.allocate_space(Vec2::splat(20.0));
        Icon::Devices.paint(ui.painter(), icon, t.icon);
        nodes::line(ui, title);
    };
    nodes::flat_row(ui, t, (id, false, place), Some(title), right, left).clicked()
}

/// What the details of a device need, and what they can do to the screen.
struct Open<'a> {
    details: &'a mut Option<Details>,
    send_to: &'a mut Option<(String, String)>,
    remote: &'a mut Option<super::remote::Screen>,
    cli: Option<&'a Cli>,
    problem: Option<&'a Failure>,
    traffic: Option<&'a Data>,
}

/// The details of the device that is chosen, if there are any.
fn show_details(ui: &mut Ui, cx: &mut Cx, account: &Account, open: &mut Open) {
    let Some(details) = open.details.as_mut() else { return };
    let stays = details.ui(ui, cx, open.cli, account, open.traffic, open.problem);
    if details.take_send() {
        *open.send_to = Some((account.id.clone(), details.node().to_owned()));
        *cx.page = Page::Files;
    }
    if std::mem::take(&mut details.manage) {
        *open.remote = Some(super::remote::Screen::device(account, details.node()));
        ui.ctx().request_repaint();
    }
    if !stays {
        *open.details = None;
        ui.ctx().request_repaint();
    }
}

/// The pane next to the list: the name of the chosen device, and its details
/// in the same way as on a page of their own. Nothing chosen and no device
/// of this computer, it says so in the middle of the pane.
fn inspector(ui: &mut Ui, cx: &mut Cx, account: &Account, open: &mut Open) {
    let t = Tokens::new(cx.theme);
    let Some(details) = open.details.as_ref() else {
        ui.add_space((ui.available_height() - EMPTY_HEIGHT).max(0.0) / 2.0);
        parts::empty_state(ui, &t, Icon::Devices, &cx.t("devices-choose"), "", None);
        return;
    };
    let title = details.title(Some(account)).map(str::to_owned);
    let id = Id::unique(("inspector", &account.id, details.node()));
    // Another device fades in; the same one does not do it again.
    ui.multiply_opacity(motion::appear(ui.ctx(), id));
    if let Some(title) = title {
        parts::sized_title(ui, &t, &title, 17.0);
    }
    show_details(ui, cx, account, open);
}

impl Screen {
    pub fn new(cli: Option<Cli>) -> Screen {
        Screen { cli, ..Screen::default() }
    }

    /// Opens the page for managing the device that has shown this code.
    pub fn pair(&mut self, account: &str, code: crate::scan::pairing::Code) {
        self.remote = Some(super::remote::Screen::with_code(account, code));
    }

    /// Opens the map, or leaves it as it is.
    pub fn show_map(&mut self) {
        (self.details, self.whois, self.remote) = (None, None, None);
        self.map.open();
    }

    /// Opens the list of what is managed, above what is open.
    pub fn show_managed(&mut self, account: Option<&str>) {
        self.remote = account.map(super::remote::Screen::list_of);
    }

    /// Whether something is shown instead of the list: a device in a window
    /// that is too narrow for both, whose an address is, the map, or what is
    /// managed. The window remembers how far each of them is scrolled.
    pub fn shows_one(&self) -> bool {
        (self.details.is_some() && !self.split) || self.whois.is_some() || self.map.is_open() || self.remote.is_some()
    }

    /// The title. For one device in a narrow window it has the way back, and
    /// why the last change of the exit node failed. They do not scroll away.
    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let t = Tokens::new(cx.theme);
        let class = nodes::page_class(ui.available_width());
        (self.split, self.search_in_bar) = (class >= Class::Wide, class >= Class::Regular);
        if let Some(remote) = &mut self.remote {
            let title = remote.title(cx);
            if parts::sub_header(ui, &t, cx.i18n, &title, |_| {}) {
                if remote.back() {
                    self.remote = None;
                }
                ui.ctx().request_repaint();
            }
            return;
        }
        let title = self.details.as_ref().and_then(|details| details.title(cx.account()));
        let usual = if self.whois.is_some() { "device-who" } else { "app-devices" };
        let title = title.map_or_else(|| cx.t(usual), str::to_owned);
        if self.details.is_none() && self.whois.is_none() && self.map.is_open() {
            if parts::sub_header(ui, &t, cx.i18n, &cx.t("tmap-title"), |_| {}) {
                self.map.close();
                ui.ctx().request_repaint();
            }
            return;
        }
        if !self.shows_one() {
            self.list_header(ui, cx, &t);
            if self.details.is_some() {
                Changes::of(ui.ctx()).failure(ui, cx); // the details are next to the list
            }
            return;
        }
        let back = parts::sub_header(ui, &t, cx.i18n, &title, |_| {});
        Changes::of(ui.ctx()).failure(ui, cx);
        if back {
            (self.details, self.whois) = (None, None);
            ui.ctx().request_repaint();
        }
    }

    /// From the right: the account, the menu with the rest, the filter, and
    /// the search if the bar has room for it.
    fn list_header(&mut self, ui: &mut Ui, cx: &mut Cx, t: &Tokens) {
        let (has, current) = cx.account().map_or((false, false), |account| (true, nodes::is_current(cx, account)));
        let (who, map, all, more) =
            (cx.t("device-who"), cx.t("tmap-open"), cx.t("net-all-start"), cx.t("devices-more"));
        let rows = [
            MenuRow { enabled: has, ..MenuRow::new(&who) },
            MenuRow { enabled: has, ..MenuRow::new(&map) },
            MenuRow { enabled: current && !self.ping.open, ..MenuRow::new(&all) },
        ];
        let (title, mut choice) = (cx.t("app-devices"), None);
        let Screen { filter, cache, search_in_bar, .. } = &mut *self;
        parts::page_header(ui, t, cx.i18n, &title, |ui| {
            nodes::picker(ui, cx);
            choice = nodes::more_button(ui, t, &more, &rows);
            nodes::filter_button(ui, t, cx, &cache.found, filter, true);
            if *search_in_bar {
                nodes::search_in_bar(ui, t, cx, filter);
            }
        });
        let Some(account) = cx.account().filter(|_| choice.is_some()) else { return };
        match choice {
            Some(0) => {
                (self.details, self.whois) = (None, Some(whois::Page::new(account)));
            }
            Some(1) => {
                self.details = None;
                self.map.open();
            }
            _ => {
                self.ping.open = true;
                self.ping.act(ui, account, &self.cache.found.peers, Click::Start);
            }
        }
        ui.ctx().request_repaint();
    }

    /// Everything under the header. It is as high as it needs to be.
    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        layout::page(ui, |ui| self.content(ui, cx));
    }

    /// The whole page, as the window draws it.
    #[cfg(test)]
    fn page(&mut self, ui: &mut Ui, cx: &mut Cx) {
        self.header(ui, cx);
        let area = eframe::egui::ScrollArea::vertical().id_salt(self.shows_one()).auto_shrink(false);
        area.show(ui, |ui| self.ui(ui, cx));
    }

    fn content(&mut self, ui: &mut Ui, cx: &mut Cx) {
        ui.spacing_mut().item_spacing.y = 10.0;
        // Before the account has to be connected: a pairing can always be ended.
        if let Some(remote) = &mut self.remote {
            if !remote.ui(ui, cx) {
                self.remote = None;
                ui.ctx().request_repaint();
            }
            return;
        }
        let view = cx.view;
        let shown = view.snapshot.accounts.iter().find(|a| Some(&a.id) == cx.account.as_ref());
        // Next to the details it is the first row of the list.
        if let Some(account) = shown.filter(|_| !self.shows_one() && !self.split)
            && super::remote::list_row(ui, &Tokens::new(cx.theme), cx, account)
        {
            self.remote = Some(super::remote::Screen::list(account));
            ui.ctx().request_repaint();
            return;
        }
        let Some(account) = nodes::ready(ui, cx) else { return };
        if let Some(page) = &mut self.whois {
            let node =
                layout::measure(ui, 720.0, |ui| if page.is_of(account) { page.ui(ui, cx, account) } else { None });
            let node = account.node.iter().chain(&account.peers).find(|n| node.as_ref() == Some(&n.id));
            if node.is_some() || !page.is_of(account) {
                self.details = node.map(|node| Details::new(account, node, self.sharing.clone()));
                self.whois = None;
                ui.ctx().request_repaint();
            }
            return;
        }
        self.traffic.update(ui, cx, account);
        let traffic = self.traffic.data(cx, account).cloned();
        if !self.split && self.details.is_some() {
            let problem = self.traffic.problem.as_ref();
            let mut open = Open {
                details: &mut self.details,
                send_to: &mut self.send_to,
                remote: &mut self.remote,
                cli: self.cli.as_ref(),
                problem,
                traffic: traffic.as_deref(),
            };
            layout::measure(ui, 720.0, |ui| show_details(ui, cx, account, &mut open));
            return;
        }

        let t = Tokens::new(cx.theme);
        if self.map.is_open() {
            if let Some(id) = self.map.ui(ui, cx, account, traffic.as_ref()) {
                let node = account.node.iter().chain(&account.peers).find(|node| node.id == id);
                self.details = node.map(|node| Details::new(account, node, self.sharing.clone()));
                if self.split && self.details.is_some() {
                    self.map.close(); // the device is shown next to the list
                }
            }
            return;
        }
        // In a narrow window the bar has no room for the field.
        let field = (!self.search_in_bar).then(|| nodes::search_in_bar(ui, &t, cx, &mut self.filter));
        self.cache.traffic = traffic.clone();
        let filter = Filter { stale: cx.view.link != Link::Connected, ..self.filter.clone() };
        let again = self.cache.update(&cx.view.snapshot, account, &filter);
        nodes::back_to_top(ui, self.cache.restart, &field.unwrap_or_else(|| nodes::top(ui)));

        let mut managed_clicked = false;
        let managed = self.split.then_some(account).and_then(|a| super::remote::listed(ui, cx, a));
        let state = ListState {
            managed,
            managed_clicked: &mut managed_clicked,
            filter: &mut self.filter,
            found: &self.cache.found,
            ping: &mut self.ping,
            again,
            traffic: traffic.as_deref(),
            cli: self.cli.as_ref(),
        };
        if !self.split {
            let style = if Class::of_ui(ui) < Class::Regular { Style::Classic } else { Style::Columns };
            let opened = list_body(ui, &t, cx, account, state, (style, None));
            self.details = opened.map(|node| Details::new(account, node, self.sharing.clone()));
            return;
        }
        // Nothing chosen: this device, but only for the eyes.
        let own = account.node.as_ref().map(|node| node.id.as_str());
        let default = self.details.is_none() && own.is_some();
        if default {
            let kept = self.fallback.take().filter(|(id, held)| *id == account.id && Some(held.node()) == own);
            self.details = kept
                .map(|(_, held)| held)
                .or_else(|| account.node.as_ref().map(|node| Details::new(account, node, self.sharing.clone())));
        }
        let chosen = self.details.as_ref().map(|details| details.node().to_owned());
        let mut open = Open {
            details: &mut self.details,
            send_to: &mut self.send_to,
            remote: &mut self.remote,
            cli: self.cli.as_ref(),
            problem: self.traffic.problem.as_ref(),
            traffic: traffic.as_deref(),
        };
        // Both panes need the window, one after the other.
        let both = RefCell::new(&mut *cx);
        let list = |ui: &mut Ui| {
            let guard = both.borrow();
            let cx: &Cx = &guard;
            list_body(ui, &t, cx, account, state, (Style::Flat, chosen.as_deref()))
        };
        let detail = |ui: &mut Ui| {
            let mut guard = both.borrow_mut();
            let cx: &mut Cx = &mut guard;
            inspector(ui, cx, account, &mut open);
        };
        let (opened, ()) = layout::split(ui, "devices", layout::LIST, list, detail);
        if default && opened.is_none_or(|node| Some(node.id.as_str()) == own) {
            self.fallback = self.details.take().map(|held| (account.id.clone(), held));
        }
        if managed_clicked {
            self.remote = Some(super::remote::Screen::list(account));
            ui.ctx().request_repaint();
        }
        if let Some(node) = opened.filter(|node| chosen.as_deref() != Some(node.id.as_str())) {
            self.details = Some(Details::new(account, node, self.sharing.clone()));
        }
    }
}

#[cfg(test)]
mod tests {
    use std::time::Instant;

    use eframe::egui::{Event, Key, PointerButton};
    use serde_json::json;
    use tailsocks_backend::{Call, Error};

    use super::super::nodes::testing::{Draw, Window, account, node};
    use super::super::nodes::{Kind, Sort};
    use super::super::{exit_nodes, files};
    use super::*;

    /// A click on what is in the menu behind the button with the dots.
    fn from_more(window: &mut Window, name: &str, draw: Draw) {
        let more = window.i18n.t("devices-more");
        window.click_named(&more, &mut *draw);
        window.click_named(name, draw);
    }

    /// The list is there, with the filter above it.
    fn shows_list(window: &Window, screen: &Screen) -> bool {
        window.hears("Filter") && !screen.shows_one()
    }

    /// Each page that replaces the list has its own title and the way back to
    /// where it was opened, and its own place to scroll to.
    #[test]
    fn every_page_leads_back_to_where_it_was_opened() {
        let mut a = account(1);
        (a.peers[0].app, a.remote_paired) = ("tailsocks".into(), 1);
        let mut window = Window::new(vec![a]);
        window.size = vec2(670.0, 1600.0);
        let list = json!({ "devices": [{ "node": "n1", "name": "its own name", "class": "owner" }] });
        let fake = tailsocks_backend::Fake {
            view: std::sync::Mutex::new(window.fake.view.lock().unwrap().clone()),
            answer: Some(Box::new(move |call| matches!(call, Call::RemoteList { .. }).then(|| Ok(list.clone())))),
            ..tailsocks_backend::Fake::default()
        };
        window.fake = std::sync::Arc::new(fake);
        let screen = std::cell::RefCell::new(Screen::default());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.borrow_mut().page(ui, cx);

        // From a device, and back to it.
        window.click("host-0001", &mut draw);
        assert!(window.shows("Share address…") && screen.borrow().shows_one());
        window.click("Remote management", &mut draw);
        assert!(window.shows("End pairing") && screen.borrow().shows_one(), "{:?}", window.texts());
        window.click_named("Back", &mut draw);
        assert!(window.shows("Share address…") && !window.shows("End pairing") && screen.borrow().shows_one());
        window.click_named("Back", &mut draw);
        assert!(shows_list(&window, &screen.borrow()), "{:?}", window.texts());

        // From the list of those that are managed, and back to it.
        window.click("Managed devices", &mut draw);
        assert!(window.shows("Owner") && !window.hears("Filter") && screen.borrow().shows_one());
        window.click("host-0001", &mut draw);
        assert!(window.shows("End pairing"), "{:?}", window.texts());
        window.click_named("Back", &mut draw);
        assert!(window.shows("Managed devices") && !window.shows("End pairing") && screen.borrow().shows_one());
        window.click_named("Back", &mut draw);
        assert!(shows_list(&window, &screen.borrow()), "{:?}", window.texts());

        // The other pages do not have the row of the list above them.
        from_more(&mut window, "Whose address is it?", &mut draw);
        assert!(screen.borrow().shows_one() && !window.shows("Managed devices"), "{:?}", window.texts());
        window.click_named("Back", &mut draw);
        assert!(shows_list(&window, &screen.borrow()), "{:?}", window.texts());
        from_more(&mut window, "Tailnet map", &mut draw);
        assert!(screen.borrow().shows_one() && !window.shows("Managed devices") && !window.hears("Filter"));
        window.click_named("Back", &mut draw);
        assert!(shows_list(&window, &screen.borrow()) && window.shows("Managed devices"), "{:?}", window.texts());
        let asked = window.fake.calls.lock().unwrap();
        let asks_a_device = |call: &Call| {
            let method = serde_json::to_value(call).unwrap()["method"].clone();
            method.as_str().is_some_and(|method| method.starts_with("remote.") && method != "remote.list")
        };
        assert!(!asked.iter().any(asks_a_device), "opening pages asks no device");
    }

    #[test]
    fn copies_from_the_button_and_from_the_context_menu() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(0)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click_id(row_id("a1", "self").with("copy"), &mut draw);
        window.click("Full name", &mut draw);
        assert_eq!(window.copied.as_deref(), Some("laptop.example.ts.net"));
        assert!(!window.shows("Full name"), "the menu is closed");

        window.click_with(PointerButton::Secondary, "laptop", &mut draw);
        window.click("IPv4 address", &mut draw);
        assert_eq!(window.copied.as_deref(), Some("100.64.19.136"));
    }

    /// nc cannot send a password. On Windows the command never uses nc.
    #[test]
    fn with_a_proxy_password_there_is_no_ssh_command() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(0)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.change(|a| a.options.proxy_auth = true);
        window.click_id(row_id("a1", "self").with("copy"), &mut draw);
        assert!(window.shows("Full name"));
        assert_eq!((window.shows("SSH command"), window.shows("nc cannot")), (true, cfg!(not(windows))));
        assert_eq!(window.texts().contains(&"SSH command"), cfg!(windows));
    }

    #[test]
    fn an_open_menu_stays_at_its_device() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![Account { node: None, ..account(0) }]);
        window.change(|a| {
            a.node = Some(node("self", "laptop", "macOS", 5000, false));
            a.peers = vec![node("n1", "first", "linux", 1, true), node("n2", "second", "linux", 2, true)];
        });
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click_with(PointerButton::Secondary, "first", &mut draw);
        window.change(|a| a.peers[0].online = false); // now it comes after the second one
        window.click("Full name", &mut draw);
        assert_eq!(window.copied.as_deref(), Some("first.example.ts.net"));
    }

    #[test]
    fn the_full_name_can_be_reached() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(2)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(!window.shows("host-0002.example.ts.net"));
        window.frame(vec![Event::PointerMoved(window.place("host-0002"))], &mut draw);
        (0..20).for_each(|_| window.frame(vec![], &mut draw));
        assert!(window.shows("host-0002.example.ts.net\n100.64.0.2"), "{:?}", window.texts());
    }

    #[test]
    fn says_why_it_is_empty_and_where_there_is_more() {
        let mut screen = Screen::default();
        (screen.filter.kind, screen.filter.search) = (Kind::Online, "host-0001".into());
        let mut window = Window::new(vec![account(2)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Nothing was found") && window.shows("In other filters: 1"), "{:?}", window.texts());
        window.click("Show", &mut draw);
        assert!(window.shows("host-0001") && !window.shows("host-0002") && !window.shows("In other filters"));

        // Some are here, and others are not.
        (screen.filter.kind, screen.filter.search) = (Kind::Online, "host".into());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("host-0002") && !window.shows("host-0001") && window.shows("In other filters: 1"));
        window.click("Show", &mut draw);
        assert!(window.shows("host-0002") && window.shows("host-0001"));

        screen.filter.search = "nothing like this".into();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("Clear the search", &mut draw);
        assert!(window.shows("host-0001") && window.shows("laptop"));
    }

    #[test]
    fn the_filter_lists_the_kinds_with_counts_and_none_is_there_without_any() {
        let mut screen = Screen::default();
        let mut a = account(4);
        (a.peers[0].owner, a.peers[0].shared) = ("bob@example.com".into(), "in".into());
        let mut window = Window::new(vec![a]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(!window.hears_role(eframe::egui::Role::Tab), "there are no tabs any more");
        assert!(!window.hears("All, 5"), "the menu is closed");
        window.click_named("Filter", &mut draw);
        for (name, there) in
            [("All, 5", true), ("Online, 3", true), ("Mine, 4", true), ("Shared, 1", true), ("With tags, 0", false)]
        {
            assert_eq!(window.hears(name), there, "{name}");
        }
        assert!(window.shows("Online first") && window.shows("By name"), "the order is in the same menu");
        window.click_named("Shared, 1", &mut draw);
        assert!(window.shows("host-0001") && !window.shows("host-0002") && !window.shows("laptop"));
        assert!(!window.hears("Shared, 1"), "a click closes the menu");
        assert!(!window.hears_role(eframe::egui::Role::Tab));
        window.change(|a| a.peers[0].shared.clear());
        window.settle(&mut draw);
        window.click_named("Filter", &mut draw);
        assert!(!window.hears("Shared, 1") && window.shows("host-0002"), "it is empty now");
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut draw);
        assert!(!window.hears("Online, 3") && window.hears("All, 5"), "nobody knows which are online");
        assert!(window.shows("was offline"));
    }

    #[test]
    fn the_filter_says_which_kind_is_chosen_and_the_order_is_chosen_in_it() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(4)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        let (offline, online) = (window.place("host-0001").y, window.place("host-0002").y);
        assert!(online < offline, "online ones first");
        window.click_named("Filter", &mut draw);
        window.click_named("By name", &mut draw);
        let (first, second) = (window.place("host-0001").y, window.place("host-0002").y);
        assert!(first < second, "by name now");
        window.click_named("Filter", &mut draw);
        window.click_named("Online, 3", &mut draw);
        assert!(!window.shows("host-0001") && window.shows("host-0002"));
        assert!(!window.shows("Mine"), "no row says it, and the button does not name the kind that shows all");
        window.click_named("Filter", &mut draw);
        window.click_named("Mine, 5", &mut draw);
        assert!(window.shows("Mine"), "the button names the kind: {:?}", window.texts());
        drop(draw);
        assert_eq!((screen.filter.sort, screen.filter.kind), (Sort::Name, Kind::Mine));
    }

    /// Only the devices of this search that are online, and no other call.
    #[test]
    fn ping_all_asks_only_what_is_shown_and_selects_nothing() {
        let mut a = account(6); // 2, 4 and 6 are online
        let mullvad = node("nM", "host-mullvad", "", 9, true);
        let name = "host.mullvad.ts.net".into();
        a.peers.push(Node { name, exit_node_option: true, ..mullvad });
        a.peers[5].name = "another.example.ts.net".into();
        let mut window = Window::new(vec![a]);
        window.size = vec2(670.0, 1600.0);
        let reply = |call: &Call| match call {
            Call::Ping { node, .. } if node == "n2" => Some(super::super::ping::testing::answered(12.0)),
            Call::Ping { .. } => Some(Ok(json!({ "status": "no_answer" }))),
            _ => None,
        };
        std::sync::Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(reply));
        let mut screen = Screen::default();
        screen.filter.search = "host".into();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        let pinged = |window: &Window| {
            let calls = window.fake.calls.lock().unwrap();
            let node = |call: &Call| match call {
                Call::Ping { node, .. } => Some(node.clone()),
                Call::Traffic { .. } => None,
                _ => panic!("another call"),
            };
            calls.iter().filter_map(node).collect::<Vec<_>>()
        };
        assert!(pinged(&window).is_empty(), "nothing without a click");
        from_more(&mut window, "Ping all", &mut draw);
        (0..60).for_each(|_| window.frame(vec![], &mut draw));
        let mut sent = pinged(&window);
        sent.sort();
        sent.dedup();
        assert_eq!(sent, ["n2", "n4"], "n6 is not shown, Mullvad's cannot answer, and this one is never pinged");
        assert!(window.shows("12 ms") && window.shows("no answer"), "{:?}", window.texts());
        assert_eq!(window.place("12 ms").y, window.place("100.64.0.2").y, "the time is in the row of its device");
        assert!(window.shows("answered: 1 of 2 · tested: 2 of 2"), "{:?}", window.texts());
        assert!(!window.shows("Fastest") && !window.shows("fastest"), "that is for exit nodes");
    }

    #[test]
    fn ping_all_fits_and_says_if_there_is_nothing_to_ask() {
        for (count, text) in [(6, "net-all-again"), (1, "net-all-none")] {
            for (at, mut window) in Window::all(&[account(count)]) {
                let silent =
                    |call: &Call| matches!(call, Call::Ping { .. }).then(|| Ok(json!({ "status": "no_answer" })));
                std::sync::Arc::get_mut(&mut window.fake).expect("it is new").answer = Some(Box::new(silent));
                let (mut screen, start) = (Screen::default(), window.i18n.t("net-all-start"));
                from_more(&mut window, &start, &mut |ui, cx| screen.page(ui, cx));
                window.frame(vec![Event::PointerGone], &mut |ui, cx| screen.ui(ui, cx)); // and no tooltip
                (0..40).for_each(|_| window.frame(vec![], &mut |ui, cx| screen.ui(ui, cx)));
                let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
                assert!(seen.contains(&window.i18n.t(text)), "{at}: no {text} in {seen:?}");
            }
        }
    }

    /// One line for each device, with very long names from other devices.
    #[test]
    fn everything_fits_with_many_devices_and_with_none() {
        let mut many = account(1500);
        for (n, node) in many.peers.iter_mut().enumerate() {
            match n % 4 {
                0 => node.name = format!("{}\n{n}.example.ts.net", "very-long-name-".repeat(9)),
                1 => (node.expired, node.tags) = (true, vec!["tag:server".repeat(20)]),
                2 => (node.shared, node.owner) = ("in".into(), "somebody@example.com".repeat(6)),
                _ => {}
            }
        }
        for (count, a) in [(1500, many), (0, account(0))] {
            for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
                let mut screen = Screen::default();
                window.settle(&mut |ui, cx| screen.ui(ui, cx));
                window.assert_readable(&at);
                let rows = window.texts().iter().filter(|text| text.starts_with("100.64.")).count();
                assert!(rows <= 20 && rows >= if count == 0 { 1 } else { 3 }, "{at}: {rows} rows");
                assert_eq!(window.shows(&window.i18n.t("devices-empty")), count == 0, "{at}");
                // The kinds are in the menu of the filter, in the bar of the page.
                let filter = window.i18n.t("devices-filter");
                window.click_named(&filter, &mut |ui, cx| screen.page(ui, cx));
                let all = format!("{}, {}", window.i18n.t("devices-kind-all"), count + 1);
                assert!(window.hears(&all), "{at}: no {all:?}");
            }
        }
    }

    #[test]
    fn the_page_of_a_device_fits_and_has_no_long_texts() {
        let mut berlin = Node { exit_node_option: true, ..node("nB", "berlin", "linux", 1, true) };
        (berlin.tags, berlin.owner) = (vec!["tag:server".repeat(20)], "somebody@example.com".repeat(6));
        for name in ["berlin.example.ts.net".to_owned(), "very-long-name-".repeat(9)] {
            let a = Account { peers: vec![Node { name, ..berlin.clone() }], exit_node: "nB".into(), ..account(0) };
            for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
                let mut details = Details::new(&a, &a.peers[0], Sharing::default());
                let seen = window.walk(&at, &mut |ui, cx| {
                    assert!(details.ui(ui, cx, None, &a, None, None));
                });
                let ids = ["devices-send", "devices-copy", "nodes-group-way", "nodes-group-system", "devices-kill-off"];
                for text in ids.map(|id| window.i18n.t(id)) {
                    assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
                }
            }
        }
    }

    #[test]
    fn shows_the_details_of_one_device() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(2), Account { id: "a2".into(), ..account(1) }]);
        window.size.y = 1600.0;
        window.change(|a| a.peers[1].owner = "bob@example.com".into());
        let traffic = json!({ "devices": [{ "id": "n2", "path": "direct", "addr": "192.0.2.7:1", "rx": 2000 }] });
        window.fake.answers.lock().unwrap().extend([Ok(traffic), Ok(json!({ "os_version": "10.0" }))]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(!window.shows("bob@example.com"), "a row is short: {:?}", window.texts());
        assert!(window.hears("host-0002, Online, direct · bob@example.com · macOS · 100.64.0.2 · fd7a:115c:a1e0::2"));
        assert!(window.texts().contains(&"Online") && window.texts().contains(&"Offline"));

        window.click("host-0002", &mut draw);
        let asked = |window: &Window| {
            let calls = window.fake.calls.lock().unwrap();
            calls.iter().filter(|c| matches!(c, Call::Device { id, node } if id == "a1" && node == "n2")).count()
        };
        assert_eq!(asked(&window), 1);
        for text in ["host-0002.example.ts.net", "direct 192.0.2.7:1", "2.0 kB", "bob@example.com", "10.0"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        assert!(!window.shows("host-0001"));
        window.change(|a| drop(a.peers.remove(1)));
        window.settle(&mut draw);
        assert!(window.shows("not in the network any more"));
        window.click_named("Back", &mut draw);
        assert!(window.shows("host-0001") && !window.hears("Back"));

        // With the keyboard, and then another account is selected.
        window.press(row_id("a1", "self").with("row"), Key::Enter, &mut draw);
        assert!(window.hears("Back") && window.shows("This device") && !window.shows("Send file"));
        window.account = Some("a2".into());
        window.settle(&mut draw);
        assert!(!window.hears("Back") && window.shows("host-0001"));
        assert_eq!(asked(&window), 1);
    }

    /// The list stays while a device is chosen, and a narrower window has the
    /// page of the device with the way back, with nothing lost.
    #[test]
    fn a_wide_window_has_the_details_next_to_the_list_and_a_narrow_one_a_page() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(3)]);
        window.size = vec2(1200.0, 800.0);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        // Nothing is chosen: the pane shows this device, and it is only drawn so.
        assert!(window.shows("laptop.example.ts.net") && window.shows("host-0003"), "{:?}", window.texts());
        assert!(!window.shows("Choose a device") && !window.hears("Back"));

        window.click("host-0001", &mut draw);
        assert!(window.shows("host-0001.example.ts.net") && !window.shows("laptop.example.ts.net"));
        assert!(window.shows("host-0002") && window.shows("host-0003") && window.shows("laptop"), "the list stays");
        assert!(window.hears("Filter") && !window.hears("Back"), "{:?}", window.texts());
        window.click("host-0002", &mut draw);
        assert!(window.shows("host-0002.example.ts.net") && !window.shows("host-0001.example.ts.net"));
        window.assert_readable("wide");

        window.size = vec2(670.0, 1600.0);
        window.settle(&mut draw);
        assert!(window.hears("Back") && window.shows("host-0002.example.ts.net"), "{:?}", window.texts());
        assert!(!window.shows("host-0003") && !window.hears("Filter"), "it is the page of the device");
        window.click_named("Back", &mut draw);
        assert!(window.shows("host-0003") && !window.hears("Back"));

        // And the other way round: the device that was chosen on the page is next to the list.
        window.click("host-0003", &mut draw);
        assert!(window.hears("Back"));
        window.size = vec2(1200.0, 800.0);
        window.settle(&mut draw);
        assert!(!window.hears("Back") && window.shows("host-0003.example.ts.net") && window.shows("host-0001"));
    }

    /// Without a choice the pane of a wide window shows this device, but a
    /// window that gets narrow has the list and not a page of that device.
    #[test]
    fn this_device_is_the_default_of_the_pane_and_not_a_choice() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(3)]);
        window.size = vec2(1200.0, 800.0);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("laptop.example.ts.net"), "{:?}", window.texts());
        window.size = vec2(670.0, 1600.0);
        window.settle(&mut draw);
        assert!(window.hears("Filter") && !window.hears("Back") && window.shows("host-0003"), "{:?}", window.texts());
        assert!(!window.shows("laptop.example.ts.net"), "the list, not the page of the device");
        window.size = vec2(1200.0, 800.0);
        window.settle(&mut draw);
        assert!(window.shows("laptop.example.ts.net") && window.shows("host-0003"));
    }

    /// A row of a wide list without a pane next to it has columns that line up.
    #[test]
    fn rows_have_columns_that_lose_the_os_first() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(2)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.size = vec2(700.0, 600.0);
        window.settle(&mut draw);
        let (os, address) = ("Windows", "100.64.0.1");
        assert!(window.shows(os) && window.shows(address), "{:?}", window.texts());
        let (os_x, address_x) = (window.place(os).x, window.place(address).x);
        assert!(os_x < address_x, "the OS is before the address");
        window.size = vec2(540.0, 600.0);
        window.settle(&mut draw);
        assert!(!window.shows(os) && window.shows(address), "{:?}", window.texts());
        window.size = vec2(400.0, 600.0);
        window.settle(&mut draw);
        assert!(!window.shows(os), "a narrow window has the old rows");
    }

    /// From the header to the address, its device, and back to the list.
    #[test]
    fn finds_the_device_of_an_address() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(2), Account { id: "a2".into(), ..account(1) }]);
        window.size = eframe::egui::vec2(600.0, 1600.0);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        from_more(&mut window, "Whose address is it?", &mut draw);
        assert!(window.shows("Whose address is it?") && !window.shows("host-0001"));
        let found = json!({ "found": true, "node": "n2", "name": "host-0002.example.ts.net" });
        *window.fake.answers.lock().unwrap() = vec![Ok(found)];
        window.click("127.0.0.1:50123", &mut draw); // the empty field
        window.frame(vec![Event::Text("100.64.0.2".into())], &mut draw);
        window.click("Find", &mut draw);
        window.click("Open the device", &mut draw);
        assert!(window.hears("Back") && window.shows("host-0002.example.ts.net") && !window.shows("Find"));
        window.click_named("Back", &mut draw);
        assert!(window.shows("host-0001") && !window.hears("Back"), "not to the address");

        from_more(&mut window, "Whose address is it?", &mut draw);
        window.account = Some("a2".into());
        window.settle(&mut draw);
        assert!(!window.hears("Back") && window.shows("host-0001"), "it is of another account");
    }

    /// "berlin" offers an exit node, and files can be sent to it.
    fn with_berlin() -> (Screen, Window) {
        let berlin = node("nB", "berlin", "linux", 1, true);
        let berlin = Node { exit_node_option: true, taildrop: "available".into(), ..berlin };
        let phone = Node { taildrop: "other_user".into(), ..node("nP", "phone", "android", 2, true) };
        let mut window = Window::new(vec![Account { peers: vec![berlin, phone], ..account(0) }]);
        window.size.y = 1600.0;
        (Screen::default(), window)
    }

    /// The exit nodes that were chosen. No other call changes one.
    fn chosen(window: &Window) -> Vec<String> {
        let calls = window.fake.calls.lock().unwrap();
        let choice = |call: &Call| match call {
            Call::Set { id, connected: None, exit_node: Some(node) } if id == "a1" => Some(node.clone()),
            Call::Traffic { .. } | Call::Device { .. } | Call::Version { .. } => None,
            _ => panic!("another call"),
        };
        calls.iter().filter_map(choice).collect()
    }

    /// The page of the device and the page of exit nodes are one way to change
    /// it: they send the same, and each shows what the other one does.
    #[test]
    fn a_device_becomes_the_exit_node_as_on_the_other_page() {
        let (mut screen, mut window) = with_berlin();
        let mut exit_nodes = exit_nodes::Screen::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("berlin", &mut draw);
        assert!(window.shows("Off: traffic can bypass") && chosen(&window).is_empty());
        window.click_named("More about “Kill switch”", &mut draw);
        assert!(window.shows("The kill switch is off") && window.shows("can go directly"));
        window.click_named("More about “Kill switch”", &mut draw);
        window.click("Use as exit node", &mut draw);
        assert_eq!(chosen(&window), ["nB"]);
        assert!(window.shows("Switching to berlin") && !window.shows("Selected as the exit node"));
        window.click("Use as exit node", &mut draw);
        window.settle(&mut |ui, cx| exit_nodes.page(ui, cx));
        assert!(window.shows("Switching to berlin"));
        window.click("No exit node", &mut |ui, cx| exit_nodes.page(ui, cx));
        window.click("berlin", &mut |ui, cx| exit_nodes.page(ui, cx));
        assert_eq!(chosen(&window), ["nB"], "one change at a time, whatever the page");

        window.change(|a| a.exit_node = "nB".into());
        window.settle(&mut draw);
        assert!(window.shows("Selected as the exit node") && !window.shows("Use as exit node"));
        window.change(|a| a.peers[0].online = false);
        window.settle(&mut draw);
        assert!(window.shows("berlin is offline") && !window.shows("Selected as the exit node"));
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut draw);
        assert!(window.shows("Last known choice: berlin") && !window.shows("berlin is offline"));
        window.click("Open exit nodes", &mut draw);
        assert_eq!((window.page, chosen(&window).len()), (Page::ExitNodes, 1));
    }

    #[test]
    fn a_failed_change_of_the_exit_node_is_shown_on_the_device_too() {
        let (mut screen, mut window) = with_berlin();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("berlin", &mut draw);
        let refused = Error { reason_code: String::new(), code: "failed".into(), message: "it was refused".into() };
        window.fake.answers.lock().unwrap().push(Err(refused));
        window.click("Use as exit node", &mut draw);
        assert!(window.shows("Could not switch to berlin: it was refused"), "{:?}", window.texts());
        window.click("Close", &mut draw);
        assert!(!window.shows("it was refused") && window.shows("Use as exit node"));
    }

    #[test]
    fn a_device_says_what_it_cannot_do_and_why() {
        let (mut screen, mut window) = with_berlin();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("phone", &mut draw);
        assert!(window.shows("No files can be sent to it") && window.shows("another user"));
        assert!(!window.shows("Use as exit node") && !window.shows("as an exit node"));
        window.click("Send file…", &mut draw);
        assert_eq!(window.page, Page::Devices);
        window.click_named("Back", &mut draw);

        window.click("berlin", &mut draw);
        assert!(!window.shows("No files can be sent to it") && !window.shows("cannot be used as"));
        window.change(|a| (a.peers[0].online, a.peers[0].taildrop) = (false, "offline".into()));
        window.click("Use as exit node", &mut draw);
        assert!(window.shows("No files can be sent to it") && window.shows("It cannot be used as an exit node"));
        window.change(|a| (a.peers[0].online, a.peers[0].taildrop) = (true, "available".into()));
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.click("Use as exit node", &mut draw);
        window.click("Send file…", &mut draw);
        assert!(window.shows("Unknown · was online") && window.shows("does not answer"), "{:?}", window.texts());
        assert!(chosen(&window).is_empty() && window.page == Page::Devices);
        assert_eq!(screen.send_to, None);
    }

    #[test]
    fn files_are_sent_on_the_page_for_that_with_this_device() {
        let (mut screen, mut window) = with_berlin();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("berlin", &mut draw);
        window.click("Send file…", &mut draw);
        assert_eq!(window.page, Page::Files);
        let (account, device) = screen.send_to.take().expect("the chosen device");
        assert_eq!((&*account, &*device), ("a1", "nB"));
        assert!(chosen(&window).is_empty(), "and nothing is sent");

        let mut files = files::Screen::default();
        files.send_to(account, device);
        let file = std::env::current_exe().unwrap().to_string_lossy().into_owned();
        files.sending.lock().unwrap().choose([file]);
        window.settle(&mut |ui, cx| files.ui(ui, cx));
        assert!(window.shows("Send to berlin"), "{:?}", window.texts());
        assert!(chosen(&window).is_empty(), "only a click there sends it");
    }

    #[test]
    fn draws_only_the_rows_that_can_be_seen() {
        let mut screen = Screen::default();
        let mut window = Window::new(vec![account(2000)]);
        window.size.y = 600.0;
        window.settle(&mut |ui, cx| screen.page(ui, cx));
        assert!(window.shows("laptop") && window.shows("host-0002"));
        let rows = window.texts().iter().filter(|t| t.starts_with("host-")).count();
        assert!((3..25).contains(&rows), "{rows} rows");
        window.click_named("Filter", &mut |ui, cx| screen.page(ui, cx));
        assert!(window.hears("All, 2001"), "all of them are counted, not only those that are drawn");
    }

    /// 2000 devices with all details and traffic.
    fn many() -> (Account, serde_json::Value) {
        let mut a = account(2000);
        for (n, p) in a.peers.iter_mut().enumerate() {
            p.owner = format!("user-{n}@example.com");
            p.tags = vec!["tag:server".into()];
            (p.key_expiry, p.last_seen) = (1_900_000_000, 1_700_000_000);
        }
        let device =
            |p: &Node| json!({ "id": p.id, "path": "direct", "addr": "192.0.2.7:41641", "rx": 123_456, "tx": 1 });
        let devices: Vec<_> = a.peers.iter().map(device).collect();
        (a, json!({ "devices": devices }))
    }

    /// cargo test --release -p tailsocks-app -- --ignored --nocapture measure
    #[test]
    #[ignore = "a measurement"]
    fn measure_2000_devices() {
        let time = |what: &str, f: &mut dyn FnMut()| {
            let mut run = || {
                let began = Instant::now();
                f();
                began.elapsed()
            };
            let mut times: Vec<_> = (0..200).map(|_| run()).collect();
            times.sort();
            // Other programs make the average longer, but hardly the fastest.
            let average = times.iter().sum::<std::time::Duration>() / 200;
            println!("{what}: {average:?}, the fastest {:?}", times[0]);
        };
        let (devices, answer) = many();
        println!("the account: {} bytes", serde_json::to_string(&devices).unwrap().len());
        println!("the answer about its traffic: {} bytes", answer.to_string().len());
        let data = Data::new(serde_json::from_value(answer.clone()).unwrap());
        let text = answer.to_string();
        time("reading that answer", &mut || {
            let value: serde_json::Value = serde_json::from_str(&text).unwrap();
            std::hint::black_box(Data::new(serde_json::from_value(value).unwrap()));
        });
        for search in ["", "host linux 100.64"] {
            let filter = Filter { search: search.into(), ..Filter::default() };
            time(&format!("find and sort, search {search:?}"), &mut || {
                std::hint::black_box(nodes::find(&devices, &filter, Some(&data)));
            });
        }
        for count in [10, 2000] {
            let mut screen = Screen::default();
            let mut window = Window::new(vec![Account { peers: devices.peers[..count].to_vec(), ..devices.clone() }]);
            window.fake.answers.lock().unwrap().push(Ok(answer.clone()));
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
            window.settle(&mut draw);
            time(&format!("a whole frame, {count} devices"), &mut || window.frame(vec![], &mut draw));
        }
    }
}
