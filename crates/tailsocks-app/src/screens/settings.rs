//! The settings: a list of categories, the page that each of them opens, and
//! the search. In a wide window the list is at the left and the page at the
//! right, and in a narrow one there is only one of them. All categories are in
//! [`table`].

use std::cell::{Cell, RefCell};
use std::collections::HashMap;

use eframe::egui::{
    Align, Context, CornerRadius, Key, Label, Layout, Modifiers, PointerButton, Popup, Rect, ScrollArea, Ui, vec2,
};

use super::search::{self, Answer, Search};
use super::{
    agents, control, drive_guard, extra_args, general, http_proxy, lan, managed, more, netmap_cache, networks, nodes,
    offers as offered, page, ports, protection as protect,
};
use crate::design::layout::{self, Class};
use crate::design::look::Os;
use crate::design::{Icon, Tokens, Tone, parts};
use crate::experimental::{self as features, Feature};
use crate::general::General;
use crate::i18n::I18n;
use crate::ui::{Cx, Page};
use rows::Words;
use table::{Category, Opens};

pub mod about;
mod account;
mod background;
mod backup;
pub(crate) mod byedpi;
mod bypass;
mod connection;
mod console;
mod diagnostics;
mod dns;
pub(crate) mod dns_bridge;
mod dns_filter;
pub mod edit;
mod entries;
mod experimental;
mod hotkeys;
mod icon;
mod lock;
mod look;
pub mod mcp;
mod offers;
mod protection;
mod proxies;
pub mod rows;
mod source;
pub mod stop_all;
pub mod table;
mod trusted_pac;
mod updates;

/// Of both then, also in a window that is too low for it: see
/// [`layout::split`].
/// The scroll bar lies over so much of what scrolls, also in the window.
const SCROLL_BAR: f32 = 12.0;
/// A page of a category is one flow of groups, in an order that means
/// something, so it is never wider than this.
const MEASURE: f32 = 760.0;
/// How long a setting that was searched for is marked, in seconds.
const MARKED: f64 = 2.5;

/// All of it is only in memory: it is gone when the app quits.
#[derive(Default)]
pub struct Screen {
    /// By account, so a running call or an error is still there after a look
    /// at another account. The others do the same themselves.
    accounts: HashMap<String, account::Form>,
    connections: HashMap<String, connection::Form>,
    trusted_pac: HashMap<String, trusted_pac::Form>,
    control: HashMap<String, control::Section>,
    byedpi: HashMap<String, byedpi::Form>,
    ports: HashMap<String, ports::Form>,
    protection: protect::Section,
    networks: networks::Section,
    more: more::Section,
    pub general: general::Section,
    pub stop_all: stop_all::StopAll,
    pictures: icon::Pictures,
    query: String,
    search: Search,
    /// The title of the category that the user has opened.
    open: Option<&'static str>,
    mark: Option<Mark>,
    /// In the last frame something else needed the key for "Back".
    taken: bool,
    locks: HashMap<String, lock::Form>,
    offers: offered::Section,
    netmap_cache: netmap_cache::Section,
    http_proxy: http_proxy::Section,
    extra_args: extra_args::Section,
    backup: backup::Section,
    /// The title of what was opened last, until [`Screen::lead`] has looked at
    /// it.
    asked: Option<&'static str>,
    drive_guards: drive_guard::Forms,
    lan: lan::Section,
    managed: managed::Section,
    pub agents: agents::Section,
    entries: entries::Section,
    hotkeys: hotkeys::Section,
    dns_bridge: dns_bridge::Form,
}

/// A setting to show.
struct Mark {
    title: &'static str,
    /// Its page was drawn so often. Until it has its final layout, it has to
    /// be scrolled again.
    frames: u8,
    /// When the mark goes away. `None` until its page is drawn.
    until: Option<f64>,
}

/// Whether the key goes back. On macOS ⌘[ does that, and elsewhere Alt and the
/// arrow.
fn goes_back(key: Key, with: Modifiers, mac: bool) -> bool {
    match key {
        Key::Escape => !with.any(),
        Key::BrowserBack => true,
        Key::OpenBracket => mac && with.command_only(),
        Key::ArrowLeft => !mac && with.alt && !with.ctrl && !with.shift,
        _ => false,
    }
}

fn asks_to_go_back(ctx: &Context, mac: bool) -> bool {
    const KEYS: [Key; 4] = [Key::Escape, Key::BrowserBack, Key::OpenBracket, Key::ArrowLeft];
    ctx.input(|i| {
        let key = KEYS.iter().any(|key| i.key_pressed(*key) && goes_back(*key, i.modifiers, mac));
        key || i.pointer.button_pressed(PointerButton::Extra1)
    })
}

/// With so much room, the list is next to the page.
fn is_split(width: f32) -> bool {
    Class::of(width) >= Class::Wide
}

impl Screen {
    /// Opens the page of a setting and shows it there, also if something else
    /// was open here. `title` is its message.
    pub fn show(&mut self, title: &str) {
        self.general.close_page();
        let category = table::category_of(title);
        let setting = category.and_then(|c| c.settings.iter().find(|setting| setting.title == title));
        self.open = category.map(|category| category.title);
        self.mark = setting.map(|setting| Mark { title: setting.title, frames: 0, until: None });
        self.asked = setting.map(|setting| setting.title);
    }

    /// Opens the page of a category, also if something else was open here.
    pub fn show_category(&mut self, title: &'static str) {
        self.general.close_page();
        (self.open, self.mark, self.asked) = (Some(title), None, Some(title));
    }

    /// Whatever has opened something that is hidden now, its switch is shown
    /// instead. Only what was just opened counts, so a page that is open stays.
    /// That is decided once, as soon as it is known. Until then the page is
    /// shown, and what the user begins there stays too.
    fn lead(&mut self, ui: &Ui, cx: &Cx) {
        let Some(title) = self.asked.take() else { return };
        if self.open != Some(table::category_of(title).map_or(title, |category| category.title)) {
            return; // the user has left it
        }
        let held = Cell::new(false);
        let switch = features::switch_instead(ui, cx, title, |feature| {
            held.set(self.holds(ui, cx, feature));
            held.get()
        });
        if let Some(switch) = switch {
            self.show(switch);
            self.asked = None;
        } else if !held.get() && features::is_awaited(ui, cx, title) {
            self.asked = Some(title);
        }
    }

    /// See [`features::switch_instead`].
    fn switch_instead(&self, ui: &Ui, cx: &Cx, title: &str) -> Option<&'static str> {
        features::switch_instead(ui, cx, title, |feature| self.holds(ui, cx, feature))
    }

    /// Something of the feature is open here for the chosen account, such as a
    /// call that runs, an error, or what the user has typed.
    fn holds(&self, ui: &Ui, cx: &Cx, feature: Feature) -> bool {
        if feature == Feature::Agents {
            return self.agents.holds(); // it is about no account
        }
        let Some(id) = cx.account.as_deref() else { return false };
        match feature {
            Feature::Offer => self.offers.holds(id),
            Feature::ByeDpi => self.byedpi.get(id).is_some_and(|form| form.holds(ui.ctx())),
            Feature::ExtraArgs => self.extra_args.holds(id),
            Feature::WebDav => self.drive_guards.holds(ui.ctx(), id),
            Feature::Lan => self.lan.holds(id),
            Feature::Managed => self.managed.holds(id),
            _ => false,
        }
    }

    /// See [`features::shown`].
    fn shows(&self, ui: &Ui, cx: &Cx, feature: Feature) -> bool {
        features::shown(ui, cx, feature, self.holds(ui, cx, feature))
    }

    /// What is open here, or an empty text. Each has its own place to which it
    /// is scrolled.
    pub fn open_part(&self) -> &'static str {
        self.general.open_page().or(self.open).unwrap_or_default()
    }

    fn opened(&self, cx: &Cx) -> Option<&'static Category> {
        let open = self.open?;
        table::all().find(|category| category.title == open && (category.available)(cx))
    }

    fn click(&mut self, cx: &mut Cx, category: &'static Category) {
        match category.opens {
            Opens::Page(page) => *cx.page = page,
            _ => (self.open, self.asked) = (Some(category.title), Some(category.title)),
        }
        self.mark = None;
    }

    /// The title. With a page it begins with "Back", unless the list is next to
    /// that page.
    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        self.lead(ui, cx);
        let (t, i18n) = (Tokens::new(cx.theme), cx.i18n);
        let page = self.general.open_page();
        // Below, the scroll bar takes some of the same width.
        let wide = is_split(ui.available_width() - SCROLL_BAR);
        let category = self.opened(cx).filter(|_| !wide);
        let Some(title) = page.or(category.map(|category| category.title)) else {
            return page::header(ui, cx, "app-settings", false, |_| {});
        };
        let back = parts::sub_header(ui, &t, i18n, &i18n.t(title), |_| {});
        if back || (!self.taken && asks_to_go_back(ui.ctx(), Os::THIS == Os::Mac)) {
            if page.is_some() {
                self.general.leave_page();
            } else {
                (self.open, self.mark) = (None, None);
            }
        }
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        self.lead(ui, cx);
        if !self.general.page(ui, cx) {
            self.general.problems(ui, cx);
            if is_split(ui.available_width()) {
                layout::page(ui, |ui| self.both(ui, cx));
            } else {
                layout::page(ui, |ui| {
                    layout::measure(ui, MEASURE, |ui| match self.opened(cx) {
                        Some(category) => self.page(ui, cx, category),
                        None => self.list(ui, cx, None),
                    })
                });
            }
        }
        // Those that Escape closes are still there when it is pressed.
        let ctx = ui.ctx();
        let others = ctx.memory(|memory| memory.focused().is_some() || memory.top_modal_layer().is_some());
        self.taken = others || Popup::is_any_open(ctx);
    }

    /// The list, and at its right the page. Each of them scrolls, and the
    /// place of the page belongs to the category that it shows.
    fn both(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let open = self.opened(cx).or_else(|| table::all().find(|category| (category.available)(cx)));
        let Some(open) = open else { return };
        // Each side needs all of them, one after the other.
        let this = RefCell::new((self, cx));
        let list = |ui: &mut Ui| {
            let (screen, cx) = &mut *this.borrow_mut();
            screen.list(ui, cx, Some(open));
        };
        let detail = |ui: &mut Ui| {
            let (screen, cx) = &mut *this.borrow_mut();
            screen.detail(ui, cx, open);
        };
        layout::split(ui, "settings", layout::LIST, list, detail);
    }

    /// The page of a category, in a scroll area of its own: the one of the
    /// split is the same for all categories.
    fn detail(&mut self, ui: &mut Ui, cx: &mut Cx, open: &'static Category) {
        let room = ui.clip_rect().height();
        ui.set_max_width(ui.available_width() + SCROLL_BAR); // this one has the bar
        let area = ScrollArea::vertical().id_salt(("settings page", open.title)).auto_shrink(false);
        area.max_height(room).min_scrolled_height(room).show(ui, |ui| {
            ui.set_max_width(ui.available_width() - SCROLL_BAR);
            layout::measure(ui, MEASURE, |ui| self.page(ui, cx, open));
        });
    }

    /// The search, and what it has found, or else all categories. `open` is
    /// the one that is shown next to the list.
    fn list(&mut self, ui: &mut Ui, cx: &mut Cx, open: Option<&Category>) {
        let (t, hint) = (page::tokens(ui.ctx(), cx), cx.t("more-search"));
        let field = parts::search_field(ui, &t, &mut self.query, &hint);
        let enter = field.lost_focus() && ui.input(|i| i.key_pressed(Key::Enter));
        // What is typed is never longer than the search takes.
        if let Some((end, _)) = self.query.char_indices().nth(search::LONGEST) {
            self.query.truncate(end);
        }
        self.search.update(cx.i18n, &self.query, field.has_focus());
        parts::gap(ui);
        if let Some(answer) = self.search.answer() {
            let hidden = |ui: &Ui, title: &str| self.switch_instead(ui, cx, title).is_some();
            let clicked = results(ui, cx, answer, &self.general.general, hidden);
            let available = || answer.available(|found| (found.category.available)(cx));
            let first = || available().first().map(|found| found.place());
            match clicked.or_else(|| first().filter(|_| enter)) {
                Some((_, Some(setting))) => self.show(setting.title),
                Some((category, None)) => self.click(cx, category),
                None => return,
            }
            return ui.ctx().request_repaint();
        }
        let mut clicked = None;
        for (n, card) in table::CARDS.iter().enumerate() {
            if n > 0 {
                parts::gap(ui);
            }
            let listed = |title| self.switch_instead(ui, cx, title).is_none();
            let all = card.iter().filter(|category| (category.available)(cx) && listed(category.title));
            let all: Vec<_> = all.map(|category| (category, (category.line)(cx, &self.general.general))).collect();
            if let (Some(open), true) = (open, t.is_mac()) {
                // A source list: the state of a category is on its page.
                ui.scope(|ui| {
                    ui.spacing_mut().item_spacing.y = 2.0;
                    for (category, _) in all {
                        let name = cx.t(category.title);
                        let named = (category.title, category.icon, name.as_str());
                        if source::row(ui, &t, named, open.title == category.title).clicked() {
                            clicked = Some(category);
                        }
                    }
                });
                continue;
            }
            let mut place = None;
            rows::group(ui, cx, "", false, |group| {
                for (category, (tone, line)) in all {
                    let words = Words::new(cx, category.title, &[]).state(tone, line);
                    let response = group.link(words.row().icon(category.icon));
                    if response.clicked() {
                        clicked = Some(category);
                    }
                    if let Some(open) = open {
                        let is_open = open.title == category.title;
                        response.ctx.accesskit_node_builder(response.id, |node| node.set_selected(is_open));
                        place = if is_open { Some(response.rect) } else { place };
                    }
                }
            });
            if let Some(place) = place {
                let line = Rect::from_x_y_ranges(place.left()..=place.left() + 3.0, place.shrink(8.0).y_range());
                // The colour that can be seen on a card, whatever the accent is.
                let color = page::tokens(ui.ctx(), cx).tone(Tone::Busy);
                ui.painter().rect_filled(line, CornerRadius::same(2), color);
            }
        }
        if let Some(category) = clicked {
            self.click(cx, category);
        }
    }

    /// The page "AI agents (MCP)" as a page of its own, in the navigation. It is
    /// what the category of the settings shows.
    pub fn agents_page(&mut self, ui: &mut Ui, cx: &mut Cx) {
        layout::page(ui, |ui| layout::measure(ui, MEASURE, |ui| mcp::ui(self, ui, cx)));
    }

    /// Draws the page of a category, with the mark of a setting.
    fn page(&mut self, ui: &mut Ui, cx: &mut Cx, category: &Category) {
        let mark = self.marked(ui.ctx(), cx.i18n);
        let draw = |ui: &mut Ui| match category.opens {
            Opens::App(draw) => draw(self, ui, cx),
            Opens::Account(draw) => {
                let view = cx.view;
                let account = view.snapshot.accounts.iter().find(|a| Some(&a.id) == cx.account.as_ref());
                let Some(account) = account else { return no_account(ui, cx) };
                whose(ui, cx);
                parts::gap(ui);
                ui.push_id(&account.id, |ui| draw(self, ui, cx, account));
            }
            Opens::Page(page) => *cx.page = page,
        };
        parts::marked(ui, mark, draw);
        parts::gap(ui);
    }

    /// The title of the marked setting, and whether to scroll to it.
    fn marked(&mut self, ctx: &Context, i18n: &I18n) -> Option<(String, bool)> {
        let now = ctx.input(|i| i.time);
        let mark = self.mark.as_mut()?;
        let until = *mark.until.get_or_insert(now + MARKED);
        if now >= until {
            self.mark = None;
            return None;
        }
        mark.frames = mark.frames.saturating_add(1);
        let scroll = mark.frames <= 3;
        let title = i18n.t(mark.title);
        if scroll {
            ctx.request_repaint();
        } else {
            ctx.request_repaint_after_secs((until - now) as f32);
        }
        Some((title, scroll))
    }
}

/// Each leads to its setting or category, or to the switch that shows it. The
/// last one says that of a title. Returns the one that was clicked.
fn results(
    ui: &mut Ui,
    cx: &Cx,
    answer: &Answer,
    general: &General,
    hidden: impl Fn(&Ui, &str) -> bool,
) -> Option<search::Place> {
    let found = answer.available(|found| (found.category.available)(cx));
    let found: Vec<_> = found.into_iter().map(|found| (found, hidden(ui, found.title()))).collect();
    if found.is_empty() {
        let t = page::tokens(ui.ctx(), cx);
        let (title, line) = (cx.t("more-search-none"), cx.t("more-search-none-line"));
        parts::empty_state(ui, &t, Icon::Settings, &title, &line, None);
        return None;
    }
    let note = match &answer.read_as {
        Some(query) => Some(cx.i18n.tf("find-read-as", &[("query", query.as_str().into())])),
        None => answer.closest.then(|| cx.t("find-closest")),
    };
    if let Some(note) = note {
        ui.add(Label::new(note).truncate());
        ui.add_space(4.0);
    }
    let mut clicked = None;
    rows::group(ui, cx, "", false, |group| {
        for (found, hidden) in found {
            let words = Words::new(cx, found.title(), &[]);
            let category = cx.t(found.category.title);
            let words = match (found.setting, &found.word) {
                _ if hidden => words.state(Tone::Idle, cx.t("exp-off")),
                (Some(_), Some(word)) => words.line(format!("{category} · {word}")),
                (Some(_), None) => words.line(category),
                (None, Some(word)) => words.line(word.clone()),
                (None, None) => {
                    let (tone, line) = (found.category.line)(cx, general);
                    words.state(tone, line)
                }
            };
            if group.link(words.row().icon(found.category.icon)).clicked() {
                clicked = Some(found.place());
            }
        }
    });
    clicked
}

/// Which account is changed, and the choice of another one.
fn whose(ui: &mut Ui, cx: &mut Cx) {
    let t = page::tokens(ui.ctx(), cx);
    let height = t.control;
    ui.allocate_ui_with_layout(vec2(ui.available_width(), height), Layout::left_to_right(Align::Center), |ui| {
        ui.add(Label::new(cx.t("settings-whose")));
        match cx.account() {
            Some(account) if cx.view.snapshot.accounts.len() < 2 => {
                ui.add(Label::new(account.name.replace(char::is_control, " ")).truncate());
            }
            _ => nodes::picker(ui, cx),
        }
    });
}

fn no_account(ui: &mut Ui, cx: &mut Cx) {
    let t = page::tokens(ui.ctx(), cx);
    let (tone, title) = table::no_account(cx);
    let (icon, line, action) = match tone {
        Tone::Unknown => (Icon::Unknown, "settings-offline", None),
        _ => (Icon::User, "settings-no-account-line", Some(cx.t("settings-add-account"))),
    };
    if parts::empty_state(ui, &t, icon, &cx.t(title), &cx.t(line), action.as_deref()) {
        *cx.page = Page::Accounts;
    }
}

#[cfg(test)]
mod testing;
#[cfg(test)]
mod tests;
