use std::collections::HashMap;
use std::sync::{Arc, Mutex, MutexGuard};
use std::time::Duration;

use eframe::egui::{self, Context, Id, RichText, Ui};
use tailsocks_backend::{Account, Call, Link, Node};

use super::exit_guard::Guards;
use super::exit_places::Places;
use super::nodes::{self, Cache, Filter, Place};
use super::ping_all::PingAll;
use super::suggest::Suggest;
use super::world_map;
use super::{page, protection};
use crate::design::layout::{self, Class};
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens, Tone};

/// The column of the latency beside the main group, from [`Class::Wide`] on.
const LATENCY: f32 = 300.0;
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// How long the layer may take to report a change that it has accepted.
const REPORT_SECONDS: f64 = 5.0;

pub struct Screen {
    filter: Filter,
    cache: Cache,
    suggest: Suggest,
    /// The Mullvad tab by country and city.
    places: Places,
    /// Turning the kill switch on beside an exit node that is gone.
    guards: Guards,
    ping: PingAll,
    /// The world map, which is shown instead of the list.
    map: world_map::Screen,
    /// The bar above the page holds the search field, so the page does not.
    search_in_bar: bool,
}

impl Default for Screen {
    fn default() -> Screen {
        let filter = Filter { exit_nodes: true, ..Filter::default() };
        let (suggest, places, guards) = (Suggest::default(), Places::default(), Guards::default());
        let (ping, map) = (PingAll::exit_nodes(), world_map::Screen::default());
        Screen { filter, cache: Cache::default(), suggest, places, guards, ping, map, search_in_bar: false }
    }
}

/// The exit node that the layer reports. It may be one that cannot be used.
#[derive(Debug, PartialEq)]
pub enum Selected<'a> {
    None,
    Available(&'a Node),
    Offline(&'a Node),
    /// The device is there, but offers no exit node (any more).
    NotOffered(&'a Node),
    /// No device has this ID.
    Missing(&'a str),
}

/// Only for an account whose devices are known.
pub fn selected(account: &Account) -> Selected<'_> {
    let id = account.exit_node.as_str();
    match account.peers.iter().find(|n| n.id == id) {
        _ if id.is_empty() => Selected::None,
        None => Selected::Missing(id),
        Some(n) if !n.exit_node_option => Selected::NotOffered(n),
        Some(n) if !n.online => Selected::Offline(n),
        Some(n) => Selected::Available(n),
    }
}

/// A change to `target`, a node ID or "" for none.
struct Change {
    target: String,
    step: Step,
}

enum Step {
    Sent(Job),
    /// The layer said yes at this time, but does not report it yet.
    Accepted(f64),
    /// `None`: the layer accepted it, but goes on reporting something else.
    Failed(Option<Failure>),
}

impl Change {
    fn is_pending(&self) -> bool {
        !matches!(self.step, Step::Failed(_))
    }

    /// `reported` is the layer's exit node, or `None` while it is not known.
    /// Says if there is still something to show.
    fn update(&mut self, reported: Option<&str>, now: f64) -> bool {
        if let Step::Sent(job) = &self.step {
            match job.take() {
                None => return true,
                Some(Ok(_)) => self.step = Step::Accepted(now),
                Some(Err(e)) => self.step = Step::Failed(Some(e.into())),
            }
        }
        match (&mut self.step, reported) {
            (_, Some(id)) if id == self.target => return false,
            (Step::Accepted(since), None) => *since = now,
            (Step::Accepted(since), Some(_)) if now - *since >= REPORT_SECONDS => self.step = Step::Failed(None),
            _ => {}
        }
        true
    }
}

/// The name to show for a node ID, which may be gone.
pub(super) fn name<'a>(account: &'a Account, id: &'a str) -> &'a str {
    let node = account.peers.iter().find(|n| n.id == id);
    node.map_or(id, |n| nodes::short_name(n, nodes::domain(account)))
}

/// The last change of each account, by its ID, until the layer reports it. It
/// is in egui's memory, because the page of exit nodes and the page of a
/// device both change it: there is only one way to do that.
#[derive(Clone, Default)]
pub struct Changes(Arc<Mutex<HashMap<String, Change>>>);

impl Changes {
    pub fn of(ctx: &Context) -> Changes {
        ctx.data_mut(|d| d.get_temp_mut_or_default::<Changes>(Id::unique("exit node changes")).clone())
    }

    fn lock(&self) -> MutexGuard<'_, HashMap<String, Change>> {
        self.0.lock().unwrap()
    }

    /// Looks for the answers. Call it before anything here is shown.
    pub fn update(&self, ui: &Ui, cx: &Cx) {
        let now = ui.input(|i| i.time);
        let accounts = &cx.view.snapshot.accounts;
        let mut changes = self.lock();
        changes.retain(|id, change| {
            let account = accounts.iter().find(|a| a.id == *id);
            let reported = account.filter(|a| nodes::is_current(cx, a)).map(|a| a.exit_node.as_str());
            change.update(reported, now)
        });
        if changes.values().any(Change::is_pending) {
            ui.ctx().request_repaint_after(Duration::from_secs(1));
        }
    }

    /// What the account is changing to: a node ID, or "" for none.
    pub fn pending(&self, account: &Account) -> Option<String> {
        let changes = self.lock();
        changes.get(&account.id).filter(|change| change.is_pending()).map(|change| change.target.clone())
    }

    /// Selects a device, or none with "". Nothing is sent if it is selected
    /// already, if another change goes on, or if nothing is known now.
    pub fn select(&self, ui: &Ui, cx: &Cx, account: &Account, target: &str) {
        if target != account.exit_node {
            let call = Call::Set { id: account.id.clone(), connected: None, exit_node: Some(target.into()) };
            self.send(ui, cx, account, target, call);
        }
    }

    /// For what the app offers, and the user has not looked for: a suggestion,
    /// or the best of a country. It may be old, so the layer asks tailscaled
    /// once more whether it can be used, and else changes nothing.
    fn use_offered(&self, ui: &Ui, cx: &Cx, account: &Account, target: &str) {
        let call = Call::UseExitNode { id: account.id.clone(), node: target.into() };
        self.send(ui, cx, account, target, call);
    }

    fn send(&self, ui: &Ui, cx: &Cx, account: &Account, target: &str, call: Call) {
        if self.pending(account).is_none() && nodes::is_current(cx, account) {
            let change = Change { target: target.into(), step: Step::Sent(cx.call(ui, call)) };
            self.lock().insert(account.id.clone(), change);
        }
    }

    /// Why the last change of the chosen account failed. It stays until the
    /// user closes it or tries again, so do not let it scroll away.
    pub fn failure(&self, ui: &mut Ui, cx: &Cx) {
        self.update(ui, cx);
        let Some(account) = cx.account() else { return };
        let text = match self.lock().get(&account.id) {
            Some(Change { target, step: Step::Failed(why) }) => {
                let why = why.as_ref().map_or_else(|| cx.t("devices-exit-not-reported"), |why| why.reason(cx.i18n));
                let args = [("name", name(account, target).into()), ("reason", why.into())];
                cx.i18n.tf(if target.is_empty() { "devices-exit-none-failed" } else { "devices-exit-failed" }, &args)
            }
            _ => return,
        };
        let t = Tokens::new(cx.theme);
        let close = |ui: &mut Ui| ui.add(parts::button(&t, &cx.t("devices-exit-close"), false)).clicked();
        if parts::notice(ui, &t, Tone::Bad, &text, close) {
            self.lock().remove(&account.id);
        }
        ui.add_space(8.0);
    }
}

/// Says that a change to `target` goes on.
pub fn progress(i18n: &I18n, account: &Account, target: &str) -> String {
    if target.is_empty() {
        i18n.t("devices-exit-turning-off")
    } else {
        i18n.tf("devices-exit-switching", &[("name", name(account, target).into())])
    }
}

/// What is selected, and how sure that is. It may be what an account changes
/// to, see [`Changes::pending`].
fn now(cx: &Cx, account: &Account, pending: Option<&str>) -> (Tone, String) {
    let reported = match account.exit_node.as_str() {
        "" => cx.t("devices-exit-none"),
        id => name(account, id).to_owned(),
    };
    match pending {
        Some(target) => (Tone::Busy, progress(cx.i18n, account, target)),
        None if !nodes::is_current(cx, account) => {
            (Tone::Unknown, cx.i18n.tf("devices-exit-last", &[("name", reported.into())]))
        }
        None => match unavailable(cx, account) {
            Some(why) => (Tone::Warn, why),
            None if account.exit_node.is_empty() => (Tone::Idle, cx.t("devices-exit-selected-none")),
            None => (Tone::Plain, cx.i18n.tf("devices-exit-selected", &[("name", reported.into())])),
        },
    }
}

/// Why the selected exit node cannot be used, if it is known that it can't.
pub fn unavailable(cx: &Cx, account: &Account) -> Option<String> {
    let (why, name) = match selected(account) {
        _ if !nodes::is_current(cx, account) => return None,
        Selected::None | Selected::Available(_) => return None,
        Selected::Offline(n) => ("devices-exit-offline", name(account, &n.id)),
        Selected::NotOffered(n) => ("devices-exit-not-offered", name(account, &n.id)),
        Selected::Missing(id) => ("devices-exit-missing", id),
    };
    Some(cx.i18n.tf(why, &[("name", name.into())]))
}

/// One thing that is true about the protection now.
#[derive(Debug, PartialEq)]
pub struct Note {
    /// The message of its title. No other note has it.
    title: &'static str,
    tone: Tone,
    line: String,
    info: String,
}

/// What the kill switch does now, or what can happen without it: in short, and
/// all of it in the words of the settings. The rows are next to each place
/// where an exit node is chosen, see [`Note::row`].
pub fn kill_switch(i18n: &I18n, account: &Account, connected: bool) -> Vec<Note> {
    let mut notes: Vec<Note> = Vec::new();
    if !account.options.kill_switch && connected {
        let (line, info) = (i18n.t("devices-kill-off"), i18n.t("devices-exit-no-kill"));
        notes.push(Note { title: "devices-kill", tone: Tone::Idle, line, info });
    }
    for (id, warning) in protection::kill_switch(account, connected) {
        let (title, tone) = match id {
            "protection-kill-unknown" => ("devices-kill", Tone::Unknown),
            "protection-kill-no-exit" => ("devices-kill", Tone::Warn),
            "protection-kill-direct-dns" => ("devices-kill-dns", Tone::Warn),
            _ if warning => ("devices-kill", Tone::Warn),
            _ => ("devices-kill", Tone::Plain),
        };
        let (short, info) = (id.replacen("protection-", "devices-", 1), i18n.t(id));
        let line = if i18n.has(&short) { i18n.t(&short) } else { info.clone() };
        match notes.iter_mut().find(|note| note.title == title) {
            // The worst comes first.
            Some(note) => {
                note.line = format!("{} · {line}", note.line);
                note.info = format!("{}\n{info}", note.info);
            }
            None => notes.push(Note { title, tone, line, info }),
        }
    }
    notes
}

impl Note {
    pub fn row(&self, group: &mut Group, i18n: &I18n) {
        group.fact(Row::new(&i18n.t(self.title)).state(self.tone, &self.line).info(&self.info));
    }
}

/// Whether a device can be selected on its own page.
#[derive(Debug, PartialEq)]
pub enum Use {
    Yes,
    Selected,
    /// It offers none, so there is nothing to select.
    NotOffered,
    /// Not now, for the reason in this message.
    NotNow(&'static str),
}

/// `current` and `pending` say whether the account's state is known, and
/// whether a change of its exit node goes on.
pub fn can_use(account: &Account, node: &Node, current: bool, pending: bool) -> Use {
    match () {
        // What it offers may have changed too.
        _ if !current => Use::NotNow("devices-reason-not-current"),
        // With an empty ID it would turn the exit node off.
        _ if node.id.is_empty() => Use::NotNow("devices-reason-no-id"),
        _ if account.exit_node == node.id => Use::Selected,
        _ if !node.exit_node_option => Use::NotOffered,
        _ if pending => Use::NotNow("devices-reason-busy"),
        _ if !node.online => Use::NotNow("devices-reason-offline"),
        _ => Use::Yes,
    }
}

/// One exit node. `wanted` is that the account changes to it, and the last
/// two are from [`PingAll::words`]. Says if it was clicked.
pub fn choice(
    ui: &mut Ui,
    t: &Tokens,
    cx: &Cx,
    account: &Account,
    (node, place, state_width): (&Node, Place, f32),
    wanted: bool,
    (ping, ping_info): (String, String),
) -> bool {
    let connected = cx.view.link == Link::Connected;
    let is_selected = account.exit_node == node.id && !node.id.is_empty();
    let (tone, state) = nodes::row_state(cx, node);
    let right = |ui: &mut Ui| {
        nodes::state_at_end(ui, t, state_width, (tone, &state));
        if wanted {
            ui.spinner();
        }
        let chosen = if is_selected && !connected { cx.t("devices-exit-was") } else { String::new() };
        nodes::line(ui, RichText::new(nodes::join(&[chosen, nodes::was(cx, node), ping])).small().color(t.weak));
    };
    let mut clicked = false;
    let id = Id::unique(("exit-node", &account.id, &node.id));
    let row = nodes::row(ui, t, (id, place), None, right, |ui| {
        let name = nodes::short_name(node, nodes::domain(account));
        ui.style_mut().wrap_mode = Some(egui::TextWrapMode::Truncate);
        nodes::device_icon(ui, t, node);
        // Without the layer nobody knows which one is selected.
        let radio = ui.add(parts::radio(t, is_selected && connected, name));
        if radio.gained_focus() {
            radio.scroll_to_me(None);
        }
        clicked = radio.clicked();
    });
    clicked |= row.clicked();
    row.on_hover_text([nodes::tooltip(node), ping_info].join("\n").trim_end());
    clicked
}

/// What is selected, with the button for none. Says if that was clicked.
fn selected_row(group: &mut Group, cx: &Cx, account: &Account, pending: Option<&str>, can_choose: bool) -> bool {
    let (tone, line) = now(cx, account, pending);
    let mut info = vec![cx.t("devices-exit-proxy")];
    if tone == Tone::Warn {
        info.insert(0, cx.t("devices-exit-unavailable"));
        if account.peers.iter().any(|n| n.exit_node_option && n.id != account.exit_node) {
            info.insert(1, cx.t("devices-exit-choose"));
        }
    }
    let (title, info, none) = (cx.t("devices-exit-now"), info.join("\n"), cx.t("devices-exit-none"));
    let row = Row::new(&title).state(tone, &line).info(&info);
    if account.exit_node.is_empty() && pending.is_none() {
        group.fact(row); // there is nothing to turn off
        return false;
    }
    group.button_if(can_choose, row, &none).clicked()
}

impl Screen {
    /// The title and the last failure. They do not scroll away.
    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        if self.map.is_open() {
            return self.map.header(ui, cx);
        }
        let t = Tokens::new(cx.theme);
        self.search_in_bar = nodes::page_class(ui.available_width()) >= Class::Regular;
        let Screen { filter, cache, search_in_bar, .. } = self;
        parts::page_header(ui, &t, cx.i18n, &cx.t("app-exit-nodes"), |ui| {
            nodes::picker(ui, cx);
            nodes::filter_button(ui, &t, cx, &cache.found, filter, false);
            if *search_in_bar {
                nodes::search_in_bar(ui, &t, cx, filter);
            }
        });
        Changes::of(ui.ctx()).failure(ui, cx);
    }

    /// Everything under the header. It is as high as it needs to be.
    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let changes = Changes::of(ui.ctx());
        changes.update(ui, cx);
        layout::page(ui, |ui| self.content(ui, cx, &changes));
    }

    fn content(&mut self, ui: &mut Ui, cx: &mut Cx, changes: &Changes) {
        ui.spacing_mut().item_spacing.y = 10.0;
        let Some(account) = nodes::ready(ui, cx) else { return };
        if self.map.is_open() {
            return self.map.ui(ui, cx, account);
        }
        let t = Tokens::new(cx.theme);
        let (current, pending) = (nodes::is_current(cx, account), changes.pending(account));
        let can_choose = pending.is_none() && current;
        self.suggest.update(ui, account);

        // Everything of the screen apart, so that the closures use their own parts of it.
        let Screen { filter, cache, suggest, places, guards, ping, map, search_in_bar } = self;
        let wide = Class::of_ui(ui) >= Class::Wide;
        let (mut chosen, mut clicked) = (None, None);
        let mut first = |ui: &mut Ui| {
            parts::setting_group(ui, &t, cx.i18n, "", |group| {
                if selected_row(group, cx, account, pending.as_deref(), can_choose) {
                    chosen = Some("");
                }
                for note in kill_switch(cx.i18n, account, cx.view.link == Link::Connected) {
                    note.row(group, cx.i18n);
                }
                clicked = suggest.row(group, cx, account, can_choose);
                guards.of(cx, account).row(group, cx, account);
                let (title, line) = (cx.t("wmap-open"), cx.t("wmap-open-line"));
                if group.link(Row::new(&title).icon(Icon::Exit).line(&line)).clicked() {
                    map.open();
                }
            });
            guards.of(cx, account).after(ui, cx, account);
        };
        // In a narrow window the bar has no room for the field.
        let mut prepare = |ui: &mut Ui| {
            let field = (!*search_in_bar).then(|| nodes::search_in_bar(ui, &t, cx, filter));
            let again = cache.update(&cx.view.snapshot, account, filter);
            nodes::back_to_top(ui, cache.restart, &field.unwrap_or_else(|| nodes::top(ui)));
            ping.update(ui, cx, account, &cache.found.peers, again);
            again
        };
        let again;
        if wide {
            // The group and the latency are side by side, and the list is below
            // them.
            again = prepare(ui);
            let found = &cache.found;
            let latency = |ui: &mut Ui| {
                if ping.runs() || !found.peers.is_empty() {
                    let content = |group: &mut Group| ping.row(group, cx, account, &found.peers);
                    let row = ui.push_id("ping all", |ui| parts::setting_group(ui, &t, cx.i18n, "", content));
                    if let Some(click) = row.inner {
                        ping.act(ui, account, &found.peers, click);
                    }
                }
            };
            // The latency is one short row: a narrow column beside the group.
            layout::beside(ui, page::MEASURE, LATENCY, first, latency);
            nodes::kinds(ui, &t, cx, found, filter);
        } else {
            first(ui);
            again = prepare(ui);
            let found = &cache.found;
            nodes::kinds(ui, &t, cx, found, filter);
            if ping.runs() || !found.peers.is_empty() {
                let content = |group: &mut Group| ping.row(group, cx, account, &found.peers);
                let row = ui.push_id("ping all", |ui| parts::setting_group(ui, &t, cx.i18n, "", content));
                if let Some(click) = row.inner {
                    ping.act(ui, account, &found.peers, click);
                }
            }
        }
        let suggested = clicked.and_then(|click| suggest.act(ui, cx, account, click));
        let (found, state_width) = (&cache.found, nodes::state_width(ui, cx));
        let grouped = places.update(account, found, again, &filter.search);
        let mut one = |ui: &mut Ui, i: usize, place: Place| {
            let node = &account.peers[i];
            let target = node.id.as_str();
            let wanted = pending.as_deref() == Some(target);
            let words = ping.words(cx.i18n, node);
            let clicked = choice(ui, &t, cx, account, (node, place, state_width), wanted, words);
            // With an empty ID it would turn the exit node off.
            if clicked && !target.is_empty() {
                chosen = Some(target);
            }
        };
        let mut best = None;
        if grouped {
            // The headers can be opened while a change goes on.
            let clicked = places.list(ui, &t, cx, account, can_choose, |ui, i, place| {
                ui.add_enabled_ui(can_choose, |ui| one(ui, i, place));
            });
            best = clicked.and_then(|i| account.peers.get(i));
        } else {
            let order = ping.rows(&found.peers);
            ui.add_enabled_ui(can_choose, |ui| {
                let cut = order.len().div_ceil(2);
                nodes::columns_of(ui, &t, order.len(), cut, |ui, n, place| one(ui, order[n], place));
            });
        }
        nodes::empty(ui, &t, cx, found, filter);

        if let Some(target) = suggested {
            changes.use_offered(ui, cx, account, &target);
        } else if let Some(node) = best.filter(|node| can_use(account, node, current, pending.is_some()) == Use::Yes) {
            changes.use_offered(ui, cx, account, &node.id);
        } else if let Some(target) = chosen {
            changes.select(ui, cx, account, target);
        }
    }

    /// The whole page, as the window draws it.
    #[cfg(test)]
    pub fn page(&mut self, ui: &mut Ui, cx: &mut Cx) {
        self.header(ui, cx);
        egui::ScrollArea::vertical().auto_shrink(false).show(ui, |ui| self.ui(ui, cx));
    }

    #[cfg(test)]
    pub fn guards(&mut self) -> &mut Guards {
        &mut self.guards
    }
}

#[cfg(test)]
mod tests {
    use serde_json::Value;
    use tailsocks_backend::protocol::{KillSwitch, Prefs};
    use tailsocks_backend::{Error, Fake, Process};

    use super::super::nodes::testing::{Window, account, node};
    use super::*;

    /// The whole page fits into it.
    fn tall(accounts: Vec<Account>) -> Window {
        let mut window = Window::new(accounts);
        window.size.y = 1600.0;
        window
    }

    /// Two exit nodes, the first one selected, and a phone.
    fn home() -> Account {
        let exit = |n| Node { exit_node_option: true, ..n };
        Account {
            exit_node: "nA".into(),
            peers: vec![
                exit(node("nA", "amsterdam", "linux", 1, true)),
                exit(node("nB", "berlin", "linux", 2, true)),
                node("nP", "phone", "android", 3, true),
            ],
            ..account(0)
        }
    }

    /// The exit nodes of all sent calls.
    fn sent(fake: &Fake) -> Vec<String> {
        let calls = fake.calls.lock().unwrap();
        let exit_node = |call: &Call| match call {
            Call::Set { id, connected: None, exit_node: Some(node) } if id == "a1" => node.clone(),
            _ => panic!("another call"),
        };
        calls.iter().map(exit_node).collect()
    }

    fn fails(window: &Window) {
        let e = Error { reason_code: String::new(), code: "state".into(), message: "it is not running".into() };
        window.fake.answers.lock().unwrap().push(Err(e));
    }

    #[test]
    fn knows_if_the_selected_one_can_be_used() {
        let mut a = home();
        assert_eq!(selected(&a), Selected::Available(&a.peers[0]));
        a.peers[0].online = false;
        assert_eq!(selected(&a), Selected::Offline(&a.peers[0]));
        a.peers[0].exit_node_option = false;
        assert_eq!(selected(&a), Selected::NotOffered(&a.peers[0]));
        a.peers.remove(0);
        assert_eq!(selected(&a), Selected::Missing("nA"));
        a.exit_node.clear();
        assert_eq!(selected(&a), Selected::None);
        a.peers[0].id.clear();
        assert_eq!(selected(&a), Selected::None, "an empty ID is never a device");
    }

    #[test]
    fn a_change_ends_when_the_layer_reports_it() {
        let job = Job::default();
        let mut change = Change { target: "nB".into(), step: Step::Sent(job) };
        assert!(change.update(Some("nA"), 1.0) && change.is_pending());
        assert!(change.update(Some("nB"), 1.0) && change.is_pending(), "its answer is still needed");
        change.step = Step::Accepted(1.0);
        assert!(change.update(Some("nA"), 5.9) && change.is_pending());
        assert!(change.update(None, 100.0) && change.is_pending(), "nothing is known");
        assert!(change.update(Some("nA"), 104.9) && change.is_pending());
        assert!(change.update(Some("nA"), 105.0) && matches!(change.step, Step::Failed(None)));
        assert!(!change.update(Some("nB"), 106.0), "it worked after all");
    }

    #[test]
    fn selects_what_was_clicked_but_shows_what_is_reported() {
        let mut screen = Screen::default();
        let mut window = tall(vec![home()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Selected: amsterdam") && !window.shows("phone"));
        let about = "More about “Exit node”";
        window.click_named(about, &mut draw);
        assert!(window.shows("programs that use this account's proxy"));
        window.click_named(about, &mut draw);

        window.click("amsterdam", &mut draw);
        assert!(sent(&window.fake).is_empty(), "it is already selected");
        window.click("berlin", &mut draw);
        assert!(window.shows("Switching to berlin") && !window.shows("Selected:"));
        window.click("No exit node", &mut draw);
        assert_eq!(sent(&window.fake), ["nB"], "one change at a time");

        window.change(|a| a.exit_node = "nB".into());
        window.settle(&mut draw);
        assert!(window.shows("Selected: berlin") && !window.shows("Switching"));
        window.click("No exit node", &mut draw);
        assert!(window.shows("Turning the exit node off"));
        window.change(|a| a.exit_node.clear());
        window.settle(&mut draw);
        assert!(window.shows("No exit node is selected"));
        assert_eq!(sent(&window.fake), ["nB", ""]);
    }

    #[test]
    fn shows_the_reason_of_a_failure() {
        let mut screen = Screen::default();
        let mut window = tall(vec![home()]);
        fails(&window);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("berlin", &mut draw);
        assert!(window.shows("Could not switch to berlin: it is not running"), "{:?}", window.texts());
        assert!(window.shows("Selected: amsterdam"));
        window.change(|a| a.state = "Stopped".into());
        window.settle(&mut draw);
        assert!(window.shows("it is not running"), "the account's state does not hide it");
        window.change(|a| a.state = "Running".into());
        window.click("Close", &mut draw);
        assert!(!window.shows("it is not running"));

        fails(&window);
        window.click("No exit node", &mut draw);
        assert!(window.shows("Could not turn the exit node off: it is not running"));
        window.click("berlin", &mut draw);
        assert!(window.shows("Switching to berlin") && !window.shows("it is not running"));
        window.time += REPORT_SECONDS;
        window.settle(&mut draw);
        assert!(window.shows("Could not switch to berlin: TailSocks accepted"));
        assert_eq!(sent(&window.fake), ["nB", "", "nB"]);
    }

    #[test]
    fn an_unavailable_exit_node_is_shown_and_can_be_left() {
        type Break = fn(&mut Account);
        let cases: [(Break, &str); 3] = [
            (|a| a.peers[0].online = false, "amsterdam is offline"),
            (|a| a.peers[0].exit_node_option = false, "amsterdam does not offer an exit node"),
            (|a| drop(a.peers.remove(0)), "does not see a device with the ID nA"),
        ];
        for (make, why) in cases {
            let mut a = home();
            make(&mut a);
            let mut screen = Screen::default();
            let mut window = tall(vec![a]);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
            window.settle(&mut draw);
            assert!(window.shows(why) && !window.shows("Selected:"), "{:?}", window.texts());
            window.click_named("More about “Exit node”", &mut draw);
            assert!(window.shows("is not available") && window.shows("Select another one"));
            window.click_named("More about “Exit node”", &mut draw);
            window.click("No exit node", &mut draw);
            window.change(|a| a.exit_node.clear());
            window.settle(&mut draw);
            assert!(!window.shows(why) && window.shows("No exit node is selected"));
            window.click("berlin", &mut draw);
            assert_eq!(sent(&window.fake), ["", "nB"]);
        }
    }

    #[test]
    fn nothing_can_be_chosen_without_the_layer() {
        let mut screen = Screen::default();
        let mut window = tall(vec![home()]);
        window.fake.view.lock().unwrap().link = Link::Connecting;
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("berlin", &mut draw);
        window.click("No exit node", &mut draw);
        assert!(sent(&window.fake).is_empty());
        // Nothing here may look as if it were so now.
        assert!(window.shows("Last known choice: amsterdam"));
        assert!(window.shows("Unknown") && window.shows("last known choice · was online"));
        for text in ["Selected:", "is offline", "Off: traffic"] {
            assert!(!window.shows(text), "{text}: {:?}", window.texts());
        }
        window.change(|a| a.exit_node.clear());
        window.settle(&mut draw);
        assert!(window.shows("Last known choice: No exit node") && !window.shows("No exit node is selected"));
    }

    /// The same words wherever an exit node is chosen: the line that is always
    /// there, and all of it behind its "i".
    #[test]
    fn says_what_the_kill_switch_does() {
        let mut a = home();
        let says = |a: &Account, connected: bool, expected: &[(&str, Tone, &str, &str)]| {
            let notes = kill_switch(&I18n::new(Some("en")), a, connected);
            assert_eq!(notes.len(), expected.len(), "{notes:?}");
            for (note, (title, tone, line, info)) in notes.iter().zip(expected) {
                assert_eq!((note.title, note.tone), (*title, *tone), "{note:?}");
                assert!(note.line.contains(line) && note.info.contains(info), "{note:?}");
            }
            // Every state has its short line in both languages.
            for note in kill_switch(&I18n::new(Some("ru")), a, connected) {
                assert!(note.line.split(" · ").all(|part| part.chars().count() <= 60), "{note:?}");
            }
        };
        let kill = "devices-kill";
        says(&a, true, &[(kill, Tone::Idle, "Off: traffic can bypass", "can go directly")]);
        says(&a, false, &[]);
        a.options.kill_switch = true;
        says(&a, true, &[(kill, Tone::Unknown, "Not known", "It is not known")]);
        says(
            &Account { process: Process::Stopped, ..a.clone() },
            true,
            &[(kill, Tone::Warn, "Not running", "nothing")],
        );
        a.prefs = Some(Prefs::default());
        a.kill_switch = Some(KillSwitch::default());
        says(&a, true, &[(kill, Tone::Plain, "On", "does not report that it is blocking")]);
        a.kill_switch = Some(KillSwitch { blocking: true, direct_dns: true });
        let blocks = (kill, Tone::Warn, "Blocks connections", "is blocking connections");
        let dns = ("devices-kill-dns", Tone::Warn, "asked directly", "were looked up directly");
        says(&a, true, &[blocks, dns]);
        says(&a, false, &[(kill, Tone::Unknown, "Not known", "It is not known")]);
        a.exit_node.clear();
        says(&a, true, &[blocks, dns]);
        let all = kill_switch(&I18n::new(Some("en")), &a, true);
        assert!(all[0].line.contains("may be direct") && all[0].info.contains("no exit node is selected"), "{all:?}");
        a.kill_switch = Some(KillSwitch::default());
        says(&a, true, &[(kill, Tone::Warn, "no exit node", "may go out directly")]);
    }

    #[test]
    fn the_short_line_of_the_kill_switch_is_always_there() {
        for (at, mut window) in Window::all(&[home()]) {
            let mut screen = Screen::default();
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            for text in ["devices-kill", "devices-kill-off", "nodes-suggest", "nodes-suggest-ask", "devices-exit-none"]
            {
                let text = window.i18n.t(text);
                assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
            }
        }
    }

    /// Hundreds of exit nodes, Mullvad's and others, with very long names.
    #[test]
    fn everything_fits_with_many_exit_nodes_and_with_none() {
        let mut many = account(400);
        for (n, node) in many.peers.iter_mut().enumerate() {
            node.exit_node_option = true;
            match n % 3 {
                0 => node.name = format!("se-got-wg-{n:03}.mullvad.ts.net"),
                1 => node.name = format!("{}-{n}.example.ts.net", "very-long-name".repeat(6)),
                _ => {}
            }
        }
        many.exit_node = many.peers[1].id.clone();
        many.options.kill_switch = true;
        let none = Account { peers: Vec::new(), exit_node: "x".repeat(90), ..account(0) };
        for (n, a) in [many, none].into_iter().enumerate() {
            for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
                let mut screen = Screen::default();
                window.settle(&mut |ui, cx| screen.ui(ui, cx));
                window.assert_readable(&at);
                // The kinds are in the menu of the filter, in the bar of the page.
                let filter = window.i18n.t("devices-filter");
                window.click_named(&filter, &mut |ui, cx| screen.page(ui, cx));
                let kinds = [("devices-kind-own", 266), ("devices-kind-mullvad", 134)];
                for (id, count) in kinds {
                    let name = format!("{}, {count}", window.i18n.t(id));
                    assert_eq!(window.hears(&name), n == 0, "{at}: {name:?}");
                }
            }
        }
    }

    #[test]
    fn the_kinds_are_in_the_filter_of_the_bar_next_to_the_search_and_not_in_tabs() {
        let exit = |n| Node { exit_node_option: true, ..n };
        let mullvad =
            Node { name: "se-got-wg-001.mullvad.ts.net".into(), ..node("nM", "se-got-wg-001", "linux", 4, true) };
        let a = Account { peers: vec![exit(node("nA", "amsterdam", "linux", 1, true)), exit(mullvad)], ..account(0) };
        for width in [1200.0, 600.0] {
            let mut screen = Screen::default();
            let mut window = tall(vec![a.clone()]);
            window.size.x = width;
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
            window.settle(&mut draw);
            assert!(!window.hears_role(egui::Role::Tab) && !window.hears("Own, 1"), "the menu is closed");
            assert!(window.shows("Search"), "{width}: the search field is there");
            window.click_named("Filter", &mut draw);
            assert!(window.hears("Own, 1") && window.hears("Mullvad, 1"), "{:?}", window.texts());
            assert!(!window.shows("By name"), "the exit nodes have no order to choose");
            window.click_named("Mullvad, 1", &mut draw);
            assert!(window.shows("se-got-wg-001") && !window.shows("amsterdam"), "{:?}", window.texts());
        }
    }

    #[test]
    fn only_a_device_that_offers_one_now_can_be_selected() {
        let a = home();
        let (amsterdam, berlin, phone) = (&a.peers[0], &a.peers[1], &a.peers[2]);
        assert_eq!(can_use(&a, berlin, true, false), Use::Yes);
        assert_eq!(can_use(&a, amsterdam, true, false), Use::Selected);
        assert_eq!(can_use(&a, phone, true, false), Use::NotOffered);
        assert_eq!(can_use(&a, berlin, true, true), Use::NotNow("devices-reason-busy"));
        for node in [amsterdam, berlin, phone] {
            assert_eq!(can_use(&a, node, false, false), Use::NotNow("devices-reason-not-current"));
        }
        let offline = Node { online: false, ..berlin.clone() };
        assert_eq!(can_use(&a, &offline, true, false), Use::NotNow("devices-reason-offline"));
        let nameless = Node { id: String::new(), ..berlin.clone() };
        for exit_node in ["nA", ""] {
            let a = Account { exit_node: exit_node.into(), ..a.clone() };
            assert_eq!(can_use(&a, &nameless, true, false), Use::NotNow("devices-reason-no-id"));
        }
    }

    /// Whatever draws the button, nothing is sent twice or without knowledge.
    #[test]
    fn a_selection_is_sent_once_and_only_if_it_changes_something() {
        let mut window = tall(vec![home()]);
        let select = |window: &mut Window, target: &str| {
            window.frame(vec![], &mut |ui, cx| {
                Changes::of(ui.ctx()).select(ui, cx, &cx.account().unwrap().clone(), target);
            });
            sent(&window.fake).len()
        };
        assert_eq!(select(&mut window, "nA"), 0, "it is selected");
        window.fake.view.lock().unwrap().link = Link::Connecting;
        assert_eq!(select(&mut window, "nB"), 0, "nothing is known");
        window.fake.view.lock().unwrap().link = Link::Connected;
        assert_eq!(select(&mut window, "nB"), 1);
        assert_eq!(select(&mut window, ""), 1, "another one goes on");
    }

    #[test]
    fn a_change_belongs_to_its_account() {
        let mut screen = Screen::default();
        let mut window = tall(vec![home(), Account { id: "a2".into(), ..home() }]);
        window.fake.answers.lock().unwrap().push(Ok(Value::Null));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.page(ui, cx);
        window.click("berlin", &mut draw);
        window.account = Some("a2".into());
        window.settle(&mut draw);
        assert!(window.shows("Selected: amsterdam") && !window.shows("Switching"));
        window.account = Some("a1".into());
        window.settle(&mut draw);
        assert!(window.shows("Switching to berlin"));
    }

    #[test]
    fn says_if_there_is_no_exit_node() {
        let mut screen = Screen::default();
        let mut window = tall(vec![Account { peers: vec![node("n", "phone", "", 1, true)], ..account(0) }]);
        window.settle(&mut |ui, cx| screen.page(ui, cx));
        assert!(window.shows("No device offers an exit node") && window.shows("administrator"));
        window.change(|a| a.exit_node = "gone".into());
        window.click_named("More about “Exit node”", &mut |ui, cx| screen.page(ui, cx));
        assert!(window.shows("is not available") && !window.shows("Select another one"));
    }
}
