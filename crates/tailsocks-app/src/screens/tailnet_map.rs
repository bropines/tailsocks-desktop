//! The map of the tailnet (F061): this device in the middle, the others around
//! it on rings by the way that traffic goes to them, and the same devices as a
//! tree of lines for a screen reader and the keyboard. A click on a device
//! leads to its page, which the devices page opens.
//!
//! Traffic comes only from [`super::traffic`], which asks while the page of the
//! devices is shown, and the routes and places from [`super::places`], which
//! asks once. Nothing here runs, asks or draws in the background. What the map
//! shows is worked out when the devices, the filters or the size change, not in
//! every frame.
//!
//! In the other app this is `TailnetMapScreen.kt` with rings, routes and a
//! tree. Here the rings are the four ways to a device, and the tree is a list:
//! see `docs/PARITY.md`.

use std::collections::HashMap;
use std::sync::Arc;

use eframe::egui::{Label, RichText, Sense, Ui, Vec2, vec2};
use tailsocks_backend::{Account, Snapshot};

use super::map_input::ZOOM_STEP;
use super::nodes;
use super::ping_all::{self, PingAll};
use super::places::{self, Asker};
use super::traffic;
use crate::design::layout as page_layout;
use crate::design::{Icon, OsIcon, Tokens, Tone, parts};
use crate::ui::Cx;
use canvas::{Canvas, Click, Scene};
use filter::{Filter, Options};
use marks::Mark;
use model::{GROUPINGS, Grouping, Inputs, Line, Plan, Ring};
use sections::Section;

mod canvas;
mod card;
mod check;
mod choose;
mod filter;
mod labels;
mod layout;
mod link;
mod list;
mod marks;
mod model;
mod routes;
mod sections;
#[cfg(test)]
mod tests;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
enum Kind {
    #[default]
    Map,
    /// The same with the relays in between.
    Routes,
    List,
}

/// What is chosen on the map. It is by the ID of the device, so that it stays
/// the same when the list of devices changes.
#[derive(Clone, Debug, PartialEq, Eq)]
enum Sel {
    This,
    Device(String),
}

/// What decides whether the plan is still right. The snapshot and the answers
/// are compared by their address, and held, so that it cannot be used again.
struct Basis {
    snapshot: Arc<Snapshot>,
    account: String,
    filter: Filter,
    current: bool,
    traffic: Option<Arc<traffic::Data>>,
    places: Option<Arc<places::Data>>,
}

fn same<T>(a: &Option<Arc<T>>, b: &Option<Arc<T>>) -> bool {
    match (a, b) {
        (None, None) => true,
        (Some(a), Some(b)) => Arc::ptr_eq(a, b),
        _ => false,
    }
}

impl Basis {
    fn same(&self, other: &Basis) -> bool {
        Arc::ptr_eq(&self.snapshot, &other.snapshot)
            && self.account == other.account
            && self.filter == other.filter
            && self.current == other.current
            && same(&self.traffic, &other.traffic)
            && same(&self.places, &other.places)
    }
}

/// [`Sel`] after it was looked for in the plan.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Chosen {
    Nobody,
    This,
    /// A number in [`Plan::devs`].
    Device(usize),
}

/// The card of what is chosen. With room for it, it is also there when nothing
/// is chosen, so that the map does not move.
#[allow(clippy::too_many_arguments)]
fn show_card(
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    account: &Account,
    plan: &Plan,
    ping: &PingAll,
    chosen: Chosen,
    room: bool,
) -> Option<card::Act> {
    let (node, who) = match chosen {
        Chosen::This => (account.node.as_ref()?, card::Who::This),
        Chosen::Device(n) => (&account.peers[plan.devs[n].index], card::Who::Device(&plan.devs[n])),
        Chosen::Nobody => {
            if room {
                card::empty(ui, t, cx);
            }
            return None;
        }
    };
    let words = ping.words(cx.i18n, node);
    let can_ping = who_can_ping(node, cx, account);
    let shown = card::Card { account, plan, node, who, ping: words, can_ping, busy: ping.runs() };
    card::show(ui, t, cx, &shown)
}

fn who_can_ping(node: &tailsocks_backend::Node, cx: &Cx, account: &Account) -> bool {
    check::can_ping(node) && nodes::is_current(cx, account)
}

#[derive(Default)]
pub struct Screen {
    open: bool,
    /// The account that the rest is about. Another one starts again.
    account: String,
    kind: Kind,
    filter: Filter,
    grouping: Grouping,
    asker: Asker,
    canvas: Canvas,
    /// What the user opened or closed in the list, by the key of the group.
    choices: HashMap<String, bool>,
    basis: Option<Basis>,
    options: Options,
    /// Some device is known to be a subnet router.
    routers: bool,
    plan: Plan,
    /// Of the plan.
    sections: Vec<Section>,
    /// What `lines` is made from: the plan, the grouping and the choices.
    lines_of: Option<(u64, Grouping, u64)>,
    lines: Vec<Line>,
    version: u64,
    choices_version: u64,
    /// This device was chosen, and its page is not open yet.
    this: bool,
    /// The device whose card is shown.
    selected: Option<Sel>,
    /// The pings of "Check paths" and of the card.
    ping: PingAll,
    /// The plan was made again since the pings were told about it.
    again: bool,
}

impl Screen {
    pub fn is_open(&self) -> bool {
        self.open
    }

    pub fn open(&mut self) {
        self.open = true;
    }

    pub fn close(&mut self) {
        self.open = false;
    }

    /// The map, under the header. Says the ID of the device that was chosen,
    /// which may be this one. Call it only while it is open.
    pub fn ui(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        account: &Account,
        traffic: Option<&Arc<traffic::Data>>,
    ) -> Option<String> {
        if self.account.is_empty() {
            // The first frame: what was chosen before it stays.
            self.account = account.id.clone();
        } else if self.account != account.id {
            *self = Screen { open: self.open, account: account.id.clone(), ..Screen::default() };
        }
        let t = Tokens::new(cx.theme);
        self.asker.update(ui, cx, account);
        let current = nodes::is_current(cx, account);
        self.refresh(cx, account, traffic, current);
        let testable = check::testable(&self.plan);
        self.ping.update(ui, cx, account, &testable, std::mem::take(&mut self.again));
        if account.peers.is_empty() {
            parts::empty_state(ui, &t, Icon::Devices, &cx.t("devices-empty"), "", None);
            return None;
        }
        self.controls(ui, &t, cx, current);
        self.problem(ui, &t, cx);
        if self.plan.devs.is_empty() {
            let (title, line) = (cx.t("tmap-empty"), cx.t("tmap-empty-line"));
            if parts::empty_state(ui, &t, Icon::Devices, &title, &line, Some(&cx.t("tmap-clear"))) {
                self.filter = Filter::default();
            }
            return None;
        }
        let chosen = match self.kind {
            Kind::Map | Kind::Routes => self.map(ui, &t, cx, account),
            Kind::List => self.list(ui, &t, cx, account),
        };
        if let Some(dev) = chosen.and_then(|n| self.plan.devs.get(n)) {
            return Some(account.peers[dev.index].id.clone());
        }
        if std::mem::take(&mut self.this) {
            return account.node.as_ref().map(|node| node.id.clone());
        }
        None
    }

    /// Works out what the map shows again, if anything that it depends on is
    /// not the same.
    fn refresh(&mut self, cx: &Cx, account: &Account, traffic: Option<&Arc<traffic::Data>>, current: bool) {
        let basis = Basis {
            snapshot: cx.view.snapshot.clone(),
            account: account.id.clone(),
            filter: self.filter.clone(),
            current,
            traffic: traffic.cloned(),
            places: self.asker.data().cloned(),
        };
        let old = self.basis.as_ref();
        if old.is_some_and(|old| old.same(&basis)) {
            return;
        }
        if !old.is_some_and(|old| Arc::ptr_eq(&old.snapshot, &basis.snapshot)) {
            self.options = filter::options(account);
        }
        let inputs = Inputs { current, traffic: basis.traffic.as_deref(), places: basis.places.as_deref() };
        self.routers = account.peers.iter().any(|node| inputs.is_router(node) == Some(true));
        self.plan = model::build(account, inputs, &self.filter);
        self.sections = sections::of(&self.plan);
        self.version += 1;
        self.canvas.changed();
        self.again = true;
        self.basis = Some(basis);
    }

    fn controls(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, current: bool) {
        ui.horizontal_wrapped(|ui| {
            let all =
                [(Kind::Map, "tmap-view-map"), (Kind::Routes, "tmap-view-routes"), (Kind::List, "tmap-view-list")];
            let all = all.map(|(kind, title)| (kind, cx.t(title)));
            if let Some(kind) = parts::segments(ui, t, self.kind, &all) {
                self.kind = kind;
            }
            if self.kind != Kind::List {
                for (icon, name, factor) in
                    [(Icon::Plus, "tmap-zoom-in", ZOOM_STEP), (Icon::Minus, "tmap-zoom-out", 1.0 / ZOOM_STEP)]
                {
                    if parts::icon_button(ui, t, icon, &cx.t(name), true).clicked() {
                        self.canvas.zoom(factor);
                    }
                }
                if parts::icon_button(ui, t, Icon::Home, &cx.t("tmap-zoom-home"), true).clicked() {
                    self.canvas.home();
                }
            }
            parts::info(ui, t, cx.i18n, &cx.t("tmap-title"), &cx.t("tmap-info"));
        });
        let known = choose::Known {
            ways: self.basis.as_ref().is_some_and(|basis| basis.current && basis.traffic.is_some()),
            speeds: self.plan.time.is_some(),
            routers: self.routers,
        };
        ui.horizontal_wrapped(|ui| {
            choose::search(ui, cx, &mut self.filter);
            choose::more(ui, t, cx, &mut self.filter, &self.options, known);
            if current {
                ui.add(parts::checkbox(t, &mut self.filter.online, &cx.t("tmap-online-only")));
            }
            self.pickers(ui, t, cx);
            if let Some(ring) = self.filter.ring {
                let text = cx.i18n.tf("tmap-ring-only", &[("ring", cx.t(ring.title()).into())]);
                if ui.add(parts::button(t, &text, false)).clicked() {
                    self.filter.ring = None;
                }
            }
            if self.kind == Kind::List {
                let chosen = GROUPINGS.iter().find(|(grouping, _)| *grouping == self.grouping);
                let text = chosen.map_or(String::new(), |(_, title)| cx.t(title));
                let shown = parts::combo(t, "tmap-grouping", 130.0).selected_text(text.clone());
                let list = shown.show_ui(ui, |ui| {
                    for (grouping, title) in GROUPINGS {
                        ui.selectable_value(&mut self.grouping, grouping, cx.t(title));
                    }
                });
                let name = cx.i18n.tf("tmap-group-by", &[("by", text.into())]);
                list.response.accessible_name(name);
            }
        });
        if !self.filter.is_empty() {
            let args = [("count", self.plan.devs.len().into()), ("of", self.plan.of.into())];
            parts::hint(ui, t, &cx.i18n.tf("tmap-showing", &args));
        }
    }

    /// The owners and the tags that the devices have.
    fn pickers(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let mine = cx.t("tmap-owner-mine");
        if self.options.owners.len() > 1 || self.filter.owner.is_some() {
            let name = |owner: &str| if owner.is_empty() { mine.clone() } else { owner.to_owned() };
            let shown = self.filter.owner.as_deref().map_or_else(|| cx.t("tmap-owner-all"), name);
            let list = parts::combo(t, "tmap-owner", 150.0).selected_text(shown.clone()).show_ui(ui, |ui| {
                ui.selectable_value(&mut self.filter.owner, None, cx.t("tmap-owner-all"));
                for owner in &self.options.owners {
                    ui.selectable_value(&mut self.filter.owner, Some(owner.clone()), name(owner));
                }
            });
            list.response.accessible_name(cx.i18n.tf("tmap-owner-name", &[("owner", shown.into())]));
        }
        if !self.options.tags.is_empty() || self.filter.tag.is_some() {
            let shown = self.filter.tag.clone().unwrap_or_else(|| cx.t("tmap-tag-all"));
            let list = parts::combo(t, "tmap-tag", 150.0).selected_text(shown.clone()).show_ui(ui, |ui| {
                ui.selectable_value(&mut self.filter.tag, None, cx.t("tmap-tag-all"));
                for tag in &self.options.tags {
                    ui.selectable_value(&mut self.filter.tag, Some(tag.clone()), tag);
                }
            });
            list.response.accessible_name(cx.i18n.tf("tmap-tag-name", &[("tag", shown.into())]));
        }
    }

    /// Why the routes and the places are not known, with a way to ask again.
    fn problem(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let Some(problem) = self.asker.problem.as_ref() else { return };
        let text = cx.i18n.tf("tmap-places-failed", &[("reason", problem.reason(cx.i18n).into())]);
        let retry = |ui: &mut Ui| ui.add(parts::button(t, &cx.t("tmap-retry"), false)).clicked();
        if parts::notice(ui, t, Tone::Warn, &text, retry) {
            self.asker.retry();
        }
    }

    /// What a screen reader says about the map as a whole.
    fn summary(&self, cx: &Cx) -> String {
        let items: Vec<String> = Ring::ALL
            .iter()
            .filter(|ring| self.plan.count(**ring) > 0)
            .map(|ring| {
                cx.i18n
                    .tf("tmap-legend", &[("ring", cx.t(ring.title()).into()), ("count", self.plan.count(*ring).into())])
            })
            .collect();
        cx.i18n.tf(
            "tmap-map-name",
            &[("count", (self.plan.devs.len() + 1).into()), ("summary", nodes::join(&items).into())],
        )
    }

    /// The legend, which uses the marks of the map, and the check of paths.
    fn legend(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
        let plan = &self.plan;
        ui.horizontal_wrapped(|ui| {
            let entry = |ui: &mut Ui, draw: &dyn Fn(&eframe::egui::Painter, eframe::egui::Pos2), text: String| {
                let (rect, _) = ui.allocate_exact_size(Vec2::splat(28.0), Sense::hover());
                draw(ui.painter(), rect.center());
                ui.add(Label::new(RichText::new(text).color(t.text)).extend());
            };
            for ring in Ring::ALL {
                let mark = Mark::of(ring, plan.current);
                let text = cx.i18n.tf(
                    "tmap-legend",
                    &[("ring", cx.t(plan.ring_title(ring)).into()), ("count", plan.count(ring).into())],
                );
                entry(ui, &|painter, at| marks::paint(painter, t, mark, at, (0.0, Some(OsIcon::Generic))), text);
            }
            entry(ui, &|painter, at| marks::paint_this(painter, t, at, (0.8, OsIcon::Generic)), cx.t("tmap-this"));
            if plan.devs.iter().any(|dev| dev.used) {
                let badges = marks::Badges { exit: true, router: false };
                let draw = |painter: &eframe::egui::Painter, at| {
                    marks::paint_badges(painter, t, badges, at + vec2(-marks::BADGE, marks::BADGE))
                };
                entry(ui, &draw, cx.t("tmap-badge-exit-used"));
            }
            if plan.devs.iter().any(|dev| dev.router == Some(true)) {
                let badges = marks::Badges { exit: false, router: true };
                let draw = |painter: &eframe::egui::Painter, at| {
                    marks::paint_badges(painter, t, badges, at + vec2(marks::BADGE, marks::BADGE))
                };
                entry(ui, &draw, cx.t("tmap-role-router"));
            }
        });
        self.check_row(ui, t, cx, account);
    }

    /// "Check paths": pings the devices that are online, a few at a time, so
    /// that tailscaled finds their way. The marks change when its status says
    /// so, not when a ping has answered.
    fn check_row(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
        let current = self.plan.current;
        let testable = check::testable(&self.plan);
        let (done, count) = self.ping.progress();
        let state =
            check::State::of(self.ping.runs(), done, count, self.ping.answered(), current && !testable.is_empty());
        ui.horizontal_wrapped(|ui| {
            match state {
                check::State::Running { .. } => {
                    if ui.add(parts::button(t, &cx.t("tmap-check-stop"), false)).clicked() {
                        self.ping.act(ui, account, &testable, ping_all::Click::Stop);
                    }
                }
                _ => {
                    let can = state != check::State::Blocked;
                    let start = ui.add_enabled(can, parts::button(t, &cx.t("tmap-check"), false));
                    if start.clicked() {
                        self.ping.act(ui, account, &testable, ping_all::Click::Start);
                    }
                }
            }
            if let Some((id, n, count)) = state.words() {
                parts::hint(ui, t, &cx.i18n.tf(id, &[("n", n.into()), ("count", count.into())]));
            }
            parts::info(ui, t, cx.i18n, &cx.t("tmap-check"), &cx.t("tmap-check-info"));
        });
    }

    /// The device that is chosen, if it is still on the map.
    fn chosen(&self, account: &Account) -> Chosen {
        match &self.selected {
            Some(Sel::This) if account.node.is_some() => Chosen::This,
            Some(Sel::Device(id)) => {
                let found = self.plan.devs.iter().position(|dev| account.peers[dev.index].id == *id);
                found.map_or(Chosen::Nobody, Chosen::Device)
            }
            _ => Chosen::Nobody,
        }
    }

    fn map(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) -> Option<usize> {
        self.legend(ui, t, cx, account);
        let chosen = self.chosen(account);
        let sections = (self.kind == Kind::Routes).then_some(self.sections.as_slice());
        let scene = Scene {
            account,
            plan: &self.plan,
            sections,
            name: self.summary(cx),
            selected: match chosen {
                Chosen::Device(n) => Some(n),
                _ => None,
            },
            this_selected: chosen == Chosen::This,
        };
        let (mut act, mut click) = (None, None);
        let (plan, ping) = (&self.plan, &self.ping);
        let wide = page_layout::Class::of_ui(ui) >= page_layout::Class::Wide;
        if wide {
            // The card at the left, as the list of a page with details, and
            // the map in the room that is left.
            page_layout::split(
                ui,
                "tailnet map",
                page_layout::LIST,
                |ui| {
                    act = show_card(ui, t, cx, account, plan, ping, chosen, true);
                },
                |ui| click = self.canvas.show(ui, t, cx, &scene),
            );
        } else {
            act = show_card(ui, t, cx, account, plan, ping, chosen, false);
            click = self.canvas.show(ui, t, cx, &scene);
        }
        if let Some(card::Act::Close) = act {
            self.selected = None;
        }
        if let Some(card::Act::Ping) = act
            && let Chosen::Device(n) = chosen
        {
            self.ping.act(ui, account, &[self.plan.devs[n].index], ping_all::Click::Start);
        }
        if let Some(card::Act::Open) = act {
            match chosen {
                Chosen::Device(n) => return Some(n),
                Chosen::This => self.this = true,
                Chosen::Nobody => {}
            }
        }
        match click? {
            Click::Device(n) => self.selected = Some(Sel::Device(account.peers[self.plan.devs[n].index].id.clone())),
            Click::This => self.selected = Some(Sel::This),
            Click::Ground => self.selected = None,
            Click::Group(ring) => {
                // Zooming in splits the group, and the list holds all of it.
                (self.filter.ring, self.kind) = (Some(ring), Kind::List);
                self.grouping = Grouping::Way;
            }
            Click::Section(ring) => {
                (self.filter.ring, self.kind, self.grouping) = (Some(ring), Kind::List, Grouping::Route);
            }
        }
        None
    }

    fn list(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) -> Option<usize> {
        let key = (self.version, self.grouping, self.choices_version);
        if self.lines_of != Some(key) {
            let groups = model::groups(account, &self.plan, self.grouping);
            self.lines = model::lines(&groups, &self.plan, &self.choices);
            self.lines_of = Some(key);
        }
        let places = self.asker.data().cloned();
        if self.grouping == Grouping::Role && places.is_none() {
            parts::hint(ui, t, &cx.t("tmap-routes-unknown"));
        }
        if list::this_row(ui, t, cx, account) {
            self.this = true;
        }
        let shown = list::List { account, plan: &self.plan, lines: &self.lines, places: places.as_deref() };
        match list::show(ui, t, cx, &shown)? {
            list::Act::Open(n) => Some(n),
            list::Act::Toggle(key, open) => {
                self.choices.insert(key, open);
                self.choices_version += 1;
                None
            }
        }
    }
}
