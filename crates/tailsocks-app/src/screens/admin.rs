//! The admin console: a page that the accounts page opens. The layer makes all
//! requests, holds the secrets, and decides what may be changed.
//!
//! A new tab needs a variant of [`Tab`], and a screen with a `ui` like that of
//! [`devices::Screen`]. It shows a [`loaded::Loaded`] list, and returns a
//! change to ask about. The profile, the question, the results and the journal
//! work by themselves. Its codes need texts, see `text.rs`.

use eframe::egui::{Align, Context, Ui};
use tailsocks_backend::protocol::admin::{Profile, Profiles};
use tailsocks_backend::protocol::admin_policy::SAVE;
use tailsocks_backend::{Call, Error};

use super::device::now;
use crate::design::{Icon, Tokens, Tone};
use crate::design::{layout, parts};
use crate::ui::{Cx, Job};

mod asked;
mod attention;
mod change;
mod checks;
mod device;
mod devices;
mod filters;
mod find;
pub mod goal;
pub mod hosted;
mod invites;
mod journal;
mod keys;
mod lists;
mod loaded;
mod logs;
mod network;
mod new_client;
mod page;
mod policy;
mod profiles;
mod rights;
mod tag_list;
mod tailnet;
mod text;
mod users;
pub mod version;
mod web;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
enum Tab {
    #[default]
    Profiles,
    Attention,
    Devices,
    Users,
    Keys,
    Tailnet,
    Policy,
    Logs,
    Journal,
}

const TABS: [(Tab, &str); 9] = [
    (Tab::Profiles, "admin-profiles"),
    (Tab::Attention, "apages-attention"),
    (Tab::Devices, "admin-devices"),
    (Tab::Users, "admin-users"),
    (Tab::Keys, "admin-keys"),
    (Tab::Tailnet, "tnet-title"),
    (Tab::Policy, "policy-title"),
    (Tab::Logs, "apages-logs"),
    (Tab::Journal, "admin-journal"),
];

/// Empty while it is closed, so that it needs no memory.
#[derive(Default)]
pub struct Console(Option<Box<Open>>);

#[derive(Default)]
struct Open {
    tab: Tab,
    /// It was just opened, or shows another tab.
    top: bool,
    /// When it was drawn last.
    seen: Option<u64>,
    /// See [`Open::looked`].
    seen_checks: Option<(String, u64, bool)>,
    /// The ID of the chosen profile.
    chosen: String,
    profiles: Option<Profiles>,
    /// The warning of a delete that did not work. It is shown until it is read.
    left: Option<String>,
    error: Option<Error>,
    /// A call that answers with all profiles, and whether it is a change.
    job: Option<(bool, Job)>,
    section: profiles::Section,
    checks: checks::Section,
    flow: change::Flow,
    lists: Lists,
    policies: policy::Screens,
    /// The user is asked whether to lose a changed policy.
    leaving: bool,
    /// The user wants the template for Taildrive.
    goal: Option<goal::Goal>,
    /// The name of the account that it was opened for.
    opened_for: Option<String>,
}

/// What belongs to one profile.
#[derive(Default)]
struct Lists {
    attention: attention::Screen,
    devices: devices::Screen,
    users: users::Screen,
    keys: keys::Screen,
    tailnet: tailnet::Screen,
    logs: logs::Screen,
    journal: journal::Screen,
}

impl Lists {
    /// After a change nothing that was read before is certain.
    fn refresh(&mut self) {
        self.attention.look();
        self.devices.list.refresh();
        self.devices.refresh_shares();
        self.users.list.refresh();
        self.users.invites.list.refresh();
        self.keys.list.refresh();
        self.keys.users.refresh();
        self.tailnet.refresh();
        self.journal.forget();
    }
}

/// The lists stay as they are when only the checks do something.
fn without_checks(profile: &Profile) -> Profile {
    Profile { checks: None, ..profile.clone() }
}

/// Some systems never say whether the window is minimized.
pub fn is_unseen(hidden: bool, minimized: Option<bool>) -> bool {
    hidden || minimized == Some(true)
}

impl Console {
    pub fn open(&mut self) {
        self.0 = Some(Box::new(Open { top: true, ..Open::default() }));
    }

    /// Opens it at the template for Taildrive, for the account with this name.
    /// If it is open, everything in it stays. See [`goal`].
    pub fn open_taildrive(&mut self, account: &str) {
        let open = self.0.get_or_insert_with(|| Box::new(Open { top: true, ..Open::default() }));
        open.goal = Some(goal::Goal { account: account.to_owned(), fresh: true });
    }

    /// The row that opens it. It asks nobody whether there are profiles.
    pub fn entry(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let (title, line) = (cx.t("admin-title"), cx.t("admin-line"));
        let row = parts::Row::new(&title).icon(Icon::Shield).line(&line);
        if parts::setting_group(ui, t, cx.i18n, "", |group| group.link(row).clicked()) {
            self.open();
            ui.ctx().request_repaint();
        }
    }

    pub fn is_open(&self) -> bool {
        self.0.is_some()
    }

    /// The window calls it with each step, not only when it draws something.
    /// `hidden` is what the app wants, and that the window is minimized only
    /// the system knows.
    pub fn watch(&mut self, ctx: &Context, hidden: bool) {
        if is_unseen(hidden, ctx.input(|i| i.viewport().minimized)) {
            self.forget(ctx);
        }
    }

    /// Nobody sees the window, so it must not keep a new key, or a token that
    /// somebody has begun to type.
    fn forget(&mut self, ctx: &Context) {
        if let Some(open) = &mut self.0 {
            open.flow.forget();
            open.section.forget(ctx);
            open.lists.tailnet.forget();
        }
    }

    /// Instead of the header of the accounts page.
    pub fn header(&mut self, ui: &mut Ui, cx: &Cx) {
        let Some(open) = &mut self.0 else { return };
        let t = Tokens::new(cx.theme);
        if parts::sub_header(ui, &t, cx.i18n, &cx.t("admin-title"), |ui| open.picker(ui, &t)) {
            self.leave(ui.ctx());
        }
    }

    /// The way back. With changes that are not saved it asks first, and
    /// returns false.
    pub fn leave(&mut self, ctx: &Context) -> bool {
        if let Some(open) = self.0.as_mut().filter(|open| open.policies.has_changes()) {
            open.leaving = true;
            ctx.request_repaint();
            return false;
        }
        if self.is_open() {
            self.close(ctx);
        }
        true
    }

    fn close(&mut self, ctx: &Context) {
        self.forget(ctx);
        self.0 = None;
        ctx.request_repaint();
    }

    /// Everything under the header.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        let Some(open) = &mut self.0 else { return };
        layout::measure(ui, 720.0, |ui| open.ui(ui, cx));
        if open.leaving
            && let Some(yes) = policy::ask_to_leave(ui.ctx(), &Tokens::new(cx.theme), cx)
        {
            open.leaving = false;
            if yes {
                self.close(ui.ctx());
            }
        }
    }
}

impl Open {
    fn profile(&self) -> Option<&Profile> {
        self.profiles.as_ref()?.profiles.iter().find(|profile| profile.id == self.chosen)
    }

    fn picker(&mut self, ui: &mut Ui, t: &Tokens) {
        let Some(all) = self.profiles.as_ref().filter(|all| all.profiles.len() > 1) else { return };
        let name = self.profile().map_or("", |profile| profile.name.as_str()).to_owned();
        let mut chosen = None;
        let list = parts::combo(t, "admin profile", 150.0).selected_text(&name).show_ui(ui, |ui| {
            for profile in &all.profiles {
                if ui.selectable_label(profile.id == self.chosen, &profile.name).clicked() {
                    chosen = Some(profile.id.clone());
                }
            }
        });
        list.response.accessible_name(name);
        if let Some(id) = chosen {
            self.choose(id);
        }
    }

    /// The lists of another profile must never be taken for those of this one.
    fn choose(&mut self, id: String) {
        if self.chosen != id {
            self.chosen = id;
            self.checks = checks::Section::default();
            self.lists = Lists::default();
        }
    }

    fn send(&mut self, ui: &Ui, cx: &Cx, call: Call) {
        let changes = !matches!(call, Call::AdminProfiles {});
        self.job = Some((changes, cx.call(ui, call)));
    }

    /// Every one of these calls answers with all profiles. An error keeps the
    /// old ones.
    fn update(&mut self, ui: &Ui, cx: &Cx) {
        let answer = self.job.as_ref().and_then(|(changes, job)| Some((*changes, job.take()?)));
        if let Some((changes, answer)) = answer {
            self.job = None;
            match answer.and_then(loaded::parse::<Profiles>) {
                Ok(profiles) => {
                    if changes {
                        self.section.close_form();
                    }
                    self.take(profiles);
                }
                Err(e) => self.error = Some(e),
            }
        }
        if self.profiles.is_none() && self.error.is_none() && self.job.is_none() && !text::offline(cx) {
            self.send(ui, cx, Call::AdminProfiles {});
        }
    }

    fn take(&mut self, profiles: Profiles) {
        let first = self.profiles.is_none();
        let old = self.profile().cloned();
        self.error = None;
        if !profiles.left.is_empty() {
            self.left = Some(profiles.left.clone());
        }
        self.profiles = Some(profiles);
        if self.profile().is_none() {
            let all = self.profiles.iter().flat_map(|all| &all.profiles);
            let usable = all.clone().find(|profile| profile.secret);
            let id = usable.or(all.clone().next()).map_or(String::new(), |profile| profile.id.clone());
            if first && usable.is_some() {
                self.tab = Tab::Devices;
            }
            self.choose(id);
        } else if self.profile().map(without_checks) != old.as_ref().map(without_checks) {
            self.lists = Lists::default();
            self.policies.refresh();
        }
    }

    fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        ui.spacing_mut().item_spacing.y = 10.0;
        let frame = ui.ctx().cumulative_frame_nr();
        if self.seen.replace(frame).is_some_and(|last| frame > last + 1) {
            self.flow.forget(); // the user was on another page
            self.section.forget(ui.ctx());
            self.lists.tailnet.forget();
        }
        if std::mem::take(&mut self.top) {
            ui.scroll_to_cursor(Some(Align::TOP));
        }
        self.update(ui, cx);
        let t = Tokens::new(cx.theme);
        if let Some(error) = &self.error {
            text::error(ui, &t, cx, error);
        }
        let (busy, mut call, mut again) = (self.job.is_some(), None, false);
        match &self.profiles {
            None if text::offline(cx) => parts::hint(ui, &t, &cx.t("settings-offline")),
            None if self.error.is_some() => {
                if ui.add(parts::button(&t, &cx.t("admin-refresh"), true)).clicked() {
                    self.error = None;
                    ui.ctx().request_repaint();
                }
            }
            None => parts::waiting(ui, &cx.t("admin-loading")),
            Some(profiles) => {
                let all = profiles.profiles.clone();
                self.reach_goal(ui, &t, cx, &all);
                (call, again) = self.content(ui, &t, cx, &all, busy);
            }
        }
        if self.flow.ui(ui, cx) {
            self.lists.refresh();
            self.policies.refresh();
            if let Some(profile) = self.flow.done(SAVE) {
                self.policies.saved(profile);
            }
            self.lists.keys.close_form();
            self.lists.users.invites.close_form();
            self.lists.tailnet.forget();
            ui.ctx().request_repaint();
        }
        if let Some(call) = call {
            self.error = None;
            self.send(ui, cx, call);
        } else if again && self.job.is_none() {
            self.send(ui, cx, Call::AdminProfiles {});
        }
    }

    /// Opens the template for Taildrive with the only profile that fits. If
    /// there is none or several, only a click opens it.
    fn reach_goal(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, all: &[Profile]) {
        let Some(goal) = &mut self.goal else { return };
        let mut open = None;
        if std::mem::take(&mut goal.fresh) {
            open = goal::only(all).map(|profile| profile.id.clone());
            if open.is_none() {
                (self.tab, self.top) = (Tab::Profiles, true);
            }
        }
        if open.is_none() {
            match goal::ui(ui, t, cx, goal, all) {
                None => return,
                Some(goal::Click::Open(id)) => open = Some(id),
                Some(goal::Click::Close) => {}
            }
        }
        let account = self.goal.take().map(|goal| goal.account);
        if let Some(profile) = all.iter().find(|profile| Some(&profile.id) == open.as_ref()) {
            self.choose(profile.id.clone());
            self.policies.open_template(profile, goal::TEMPLATE);
            (self.tab, self.top, self.opened_for) = (Tab::Policy, true, account);
        }
        ui.ctx().request_repaint();
    }

    /// Returns a call, and whether the profiles have to be read again.
    fn content(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, all: &[Profile], busy: bool) -> (Option<Call>, bool) {
        let titles = TABS.map(|(tab, id)| (tab, cx.t(id)));
        // The journal stays also without a profile.
        let shown = titles.iter().filter(|(tab, _)| !all.is_empty() || matches!(tab, Tab::Profiles | Tab::Journal));
        let tabs: Vec<_> =
            shown.map(|(page, title)| parts::Tab { page: *page, title: title.as_str(), count: None }).collect();
        if let Some(tab) = parts::tabs(ui, t, "admin", self.tab, &tabs) {
            (self.tab, self.top, self.opened_for) = (tab, true, None);
            self.section.close_form();
            self.section.forget(ui.ctx());
            self.lists.tailnet.forget();
            match tab {
                Tab::Journal => self.lists.journal.forget(),
                Tab::Attention => self.lists.attention.look(),
                _ => {}
            }
            ui.ctx().request_repaint();
        }
        let profile = all.iter().find(|profile| profile.id == self.chosen);
        if let Some((account, profile)) = self.opened_for.as_ref().zip(profile) {
            let name = |text: &str| crate::backup::file::short(text, 60).into();
            let args = [("profile", name(&profile.name)), ("name", name(account))];
            parts::status(ui, t, Tone::Warn, &cx.i18n.tf("xfer-policy-check", &args));
        }
        let (tab, profile) = match (self.tab, profile) {
            (Tab::Journal, _) => {
                self.lists.journal.ui(ui, cx);
                return (None, false);
            }
            (Tab::Profiles, _) | (_, None) => {
                if let Some(left) = self.left.clone() {
                    parts::status(ui, t, Tone::Warn, &left);
                    if ui.add(parts::button(t, &cx.t("admin-left-read"), false)).clicked() {
                        self.left = None;
                    }
                }
                if !all.is_empty() && !self.section.has_form() {
                    if ui.add_enabled(!busy, parts::button(t, &cx.t("admin-add"), true)).clicked() {
                        self.section.add();
                    }
                    let lasting = self.profiles.as_ref().is_some_and(|all| all.lasting);
                    if !lasting && !all.iter().all(|profile| profile.keep_secret) {
                        parts::hint(ui, t, &cx.t("admin-secrets-not-kept"));
                    }
                }
                return (self.section.ui(ui, cx, all, busy), false);
            }
            (tab, Some(profile)) => (tab, profile),
        };
        if !profile.secret || profile.ask.is_some() || !profile.problem.is_empty() {
            return (self.section.gate(ui, cx, profile, busy), false);
        }
        if !profile.writable {
            parts::status(ui, t, Tone::Info, &cx.t("admin-read-only"));
        }
        let mut again = false;
        let change = match tab {
            Tab::Devices => self.lists.devices.ui(ui, cx, profile, &mut again),
            Tab::Users => self.lists.users.ui(ui, cx, profile, &mut again),
            Tab::Keys => self.lists.keys.ui(ui, cx, profile, &mut again),
            Tab::Tailnet => self.lists.tailnet.ui(ui, cx, profile, &mut again),
            Tab::Attention => {
                if let Some(goal) = self.lists.attention.ui(ui, cx, profile, &mut again) {
                    self.go_to(goal);
                    ui.ctx().request_repaint();
                    return (None, again);
                }
                let call = self.checks.ui(ui, cx, profile, busy);
                again |= self.looked(ui, cx, profile);
                return (call, again);
            }
            Tab::Policy => self.policies.ui(ui, cx, profile, &mut again),
            Tab::Logs => {
                self.lists.logs.ui(ui, cx, profile, &mut again);
                None
            }
            Tab::Profiles | Tab::Journal => None,
        };
        if let Some(change) = change {
            self.flow.start(ui, cx, &profile.name, change);
            ui.ctx().request_repaint();
        }
        (None, again)
    }

    /// Whether a check may have done something since the profiles were read.
    /// Asking for them again asks no server.
    fn looked(&mut self, ui: &Ui, cx: &Cx, profile: &Profile) -> bool {
        let found = cx.view.snapshot.admin.iter().find(|found| found.profile == profile.id);
        let next = profile.checks.as_ref().map_or(0, |checks| checks.next);
        if next > now() {
            ui.ctx().request_repaint_after(std::time::Duration::from_secs((next - now()).unsigned_abs()));
        }
        // The view also changes if a kill switch or the way may have changed.
        let state = (profile.id.clone(), cx.view.snapshot.seq, next != 0 && next <= now());
        let changed = profile.checks.is_some() || found.is_some();
        changed && self.seen_checks.replace(state.clone()).is_some_and(|last| last != state)
    }

    /// A list that this version does not know leads nowhere.
    fn go_to(&mut self, goal: attention::Goal) {
        self.tab = match goal.part.as_str() {
            "devices" => {
                self.lists.devices.show(goal.id);
                Tab::Devices
            }
            "users" => {
                self.lists.users.show(goal.id);
                Tab::Users
            }
            "keys" => {
                self.lists.keys.show(goal.id);
                Tab::Keys
            }
            "credential" => Tab::Profiles,
            "server_keys" => {
                self.lists.tailnet.show_server();
                Tab::Tailnet
            }
            _ => return,
        };
        self.top = true;
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::protocol::admin::Change;

    use super::*;
    use crate::screens::nodes::testing::{Window, account};

    fn profile(id: &str) -> Value {
        json!({"id": id, "name": format!("Profile {id}"), "kind": "tailscale_token", "secret": true, "writable": true})
    }

    #[test]
    fn a_stored_secret_that_was_left_is_a_warning_until_it_is_read() {
        let mut open = Open::default();
        let left = "the stored secret could not be deleted".to_owned();
        open.take(Profiles { left: left.clone(), ..Profiles::default() });
        assert_eq!(open.left.as_deref(), Some(left.as_str()));
        // A later answer without it does not hide it before it is read.
        open.take(Profiles::default());
        assert_eq!(open.left.as_deref(), Some(left.as_str()));
        let old: Profiles = serde_json::from_value(json!({"profiles": []})).unwrap();
        assert!(old.left.is_empty());
    }

    fn devices() -> Value {
        let list = json!({"at": crate::screens::device::now(), "actions": ["device.delete"]});
        json!({"list": list, "devices": [{"id": "nA", "name": "nas.x"}]})
    }

    fn run(window: &mut Window, console: &mut Console, clicks: &[&str]) {
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            console.header(ui, cx);
            console.ui(ui, cx);
        };
        window.settle(&mut draw);
        for click in clicks {
            window.click(click, &mut draw);
        }
    }

    fn open(answers: Vec<Value>) -> (Window, Console) {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 800.0);
        *window.fake.answers.lock().unwrap() = answers.into_iter().map(Ok).collect();
        let mut console = Console::default();
        console.open();
        run(&mut window, &mut console, &[]);
        (window, console)
    }

    fn methods(window: &Window) -> Vec<String> {
        let calls = window.fake.calls.lock().unwrap();
        calls.iter().map(|call| to_value(call).unwrap()["method"].as_str().unwrap().to_owned()).collect()
    }

    #[test]
    fn nothing_is_asked_while_it_is_closed() {
        let mut window = Window::new(vec![account(0)]);
        let mut console = Console::default();
        run(&mut window, &mut console, &[]);
        assert!(!console.is_open() && methods(&window).is_empty());

        let (window, _) = open(vec![json!({"profiles": []})]);
        assert_eq!(methods(&window), ["admin.profiles"], "without a profile there is no server");
        assert!(window.shows("No profiles yet") && !window.shows("Devices"));
    }

    #[test]
    fn a_change_is_asked_about_and_then_everything_is_read_again() {
        let preview = json!({"plan": "plan1", "action": "device.delete", "targets": [{"id": "nA", "name": "nas.x"}]});
        let applied = json!({"results": [{"id": "nA", "name": "nas.x", "result": "unknown"}]});
        let profiles = json!({"profiles": [profile("p1")]});
        let (mut window, mut console) = open(vec![profiles, devices(), preview, applied, devices()]);
        assert_eq!(methods(&window), ["admin.profiles", "admin.devices"]);
        run(&mut window, &mut console, &["nas", "Look…"]);
        assert_eq!(methods(&window)[2..], ["admin.preview"]);
        assert!(window.shows("Profile: Profile p1"), "{:?}", window.texts());
        run(&mut window, &mut console, &["Change"]);
        assert_eq!(methods(&window)[3..], ["admin.apply", "admin.devices"]);
        let calls = window.fake.calls.lock().unwrap();
        assert!(matches!(&calls[4], Call::AdminDevices { refresh: true, .. }));
    }

    #[test]
    fn a_profile_that_needs_something_shows_that_and_no_list() {
        for (change, text) in [
            (json!({"secret": false}), "Enter it first"),
            (json!({"ask": {"key": "k", "plain": true}}), "without encryption"),
            (json!({"problem": "the account is gone"}), "the account is gone"),
        ] {
            let mut one = profile("p1");
            one.as_object_mut().unwrap().extend(change.as_object().unwrap().clone());
            let (mut window, mut console) = open(vec![json!({"profiles": [one]})]);
            run(&mut window, &mut console, &["Devices"]);
            assert!(window.shows(text), "{text}: {:?}", window.texts());
            assert_eq!(methods(&window), ["admin.profiles"], "{text}");
        }
    }

    /// For example after a kill switch was turned on.
    #[test]
    fn an_error_about_the_profile_reads_it_again() {
        let (_, mut console) = open(vec![json!({"profiles": [profile("p1")]})]);
        let mut window = Window::new(vec![account(0)]);
        let mut asking = profile("p1");
        asking["ask"] = json!({"key": "k", "guards": [{"id": "a1", "name": "Personal"}]});
        let ask = Error { reason_code: String::new(), code: "admin_ask".into(), message: "first your answer".into() };
        console.0.as_mut().unwrap().lists = Lists::default();
        *window.fake.answers.lock().unwrap() = vec![Err(ask), Ok(json!({"profiles": [asking]}))];
        run(&mut window, &mut console, &[]);
        assert_eq!(methods(&window), ["admin.devices", "admin.profiles"]);
        assert!(window.shows("Personal"), "{:?}", window.texts());
    }

    #[test]
    fn another_profile_has_its_own_lists() {
        let (_, mut console) = open(vec![json!({"profiles": [profile("p1"), profile("p2")]}), devices()]);
        let open = console.0.as_mut().unwrap();
        assert!(open.chosen == "p1" && open.lists.devices.list.data.is_some());
        open.choose("p2".into());
        assert!(open.lists.devices.list.data.is_none());
    }

    #[test]
    fn what_waits_leads_to_its_page() {
        let item = |part: &str, id: &str| json!({"kind": "update", "part": part, "id": id, "name": format!("to {id}")});
        let items = [
            item("devices", "nA"),
            item("users", "u1"),
            item("keys", "k1"),
            item("credential", "own"),
            item("new", "x"),
        ];
        let attention = json!({"parts": [], "items": items});
        for (id, tab, call) in [
            ("nA", Tab::Devices, Some("admin.devices")),
            ("u1", Tab::Users, Some("admin.users")),
            ("k1", Tab::Keys, Some("admin.keys")),
            ("own", Tab::Profiles, None),
            ("x", Tab::Attention, None),
        ] {
            let profiles = json!({"profiles": [profile("p1")]});
            let (mut window, mut console) = open(vec![profiles, devices(), attention.clone()]);
            run(&mut window, &mut console, &["Attention"]);
            assert_eq!(methods(&window)[2..], ["admin.attention"]);
            run(&mut window, &mut console, &[format!("to {id}").as_str()]);
            assert!(console.0.as_ref().unwrap().tab == tab, "{id}");
            let now = methods(&window)[3..].first().cloned();
            // The devices have already been read.
            assert_eq!(now.as_deref(), call.filter(|call| *call != "admin.devices"), "{id}");
            assert!(!window.shows("not there any more"), "{id}: {:?}", window.texts());
        }
    }

    /// The window's own steps, with what the system says about it.
    #[test]
    fn a_window_that_nobody_sees_forgets_the_secrets() {
        const KEY: &str = "tskey-auth-example";
        let preview = json!({"plan": "plan1", "action": "key.create", "targets": [{"name": ""}]});
        let applied = json!({"results": [{"name": "", "result": "done"}], "secret": KEY});
        for (hidden, minimized, forgotten) in [
            (false, None, false),
            (false, Some(false), false),
            (false, Some(true), true),
            (true, None, true),
            (true, Some(false), true),
        ] {
            assert_eq!(is_unseen(hidden, minimized), forgotten);
            let at = format!("hidden {hidden}, minimized {minimized:?}");
            let profiles = json!({"profiles": [profile("p1")]});
            let (mut window, mut console) = open(vec![profiles, devices(), preview.clone(), applied.clone()]);
            let key = Some(Default::default());
            let mut change =
                Some(Change { profile: "p1".into(), action: "key.create".into(), key, ..Change::default() });
            let open = console.0.as_mut().unwrap();
            window.frame(vec![], &mut |ui, cx| {
                if let Some(change) = change.take() {
                    open.flow.start(ui, cx, "Work", change);
                }
            });
            run(&mut window, &mut console, &["Change"]);
            assert!(window.shows(KEY), "CONTROL: {at}: {:?}", window.texts());
            let typed = |console: &Console| console.0.as_ref().unwrap().section.has_typed();
            console.0.as_mut().unwrap().section.type_secret("p1", "tskey-api-example");
            assert!(typed(&console));
            console.0.as_mut().unwrap().lists.tailnet.webhooks.type_url("https://hooks.example.com/x");
            console.0.as_mut().unwrap().lists.tailnet.posture.type_secret("example");

            window.minimized = minimized;
            window.frame(vec![], &mut |ui, cx| {
                console.watch(ui.ctx(), hidden);
                console.ui(ui, cx); // otherwise it would seem to be another page
            });
            window.minimized = None;
            assert_eq!(typed(&console), !forgotten, "{at}");
            assert_eq!(console.0.as_ref().unwrap().lists.tailnet.webhooks.has_form(), !forgotten, "{at}");
            assert_eq!(console.0.as_ref().unwrap().lists.tailnet.posture.has_typed(), !forgotten, "{at}");
            assert_eq!(console.0.as_ref().unwrap().flow.has_secret(), !forgotten, "{at}");
            run(&mut window, &mut console, &[]);
            assert_eq!(window.shows(KEY), !forgotten, "{at}");
            assert_eq!(window.shows("revoke it"), forgotten, "{at}: {:?}", window.texts());
        }
    }

    /// Not by another profile, a change of this one, or Back.
    #[test]
    fn a_changed_policy_is_not_lost_without_a_question() {
        let policy = json!({"text": "{}", "rev": "r1", "at": 1, "place": "tailscale"});
        let profiles = json!({"profiles": [profile("p1"), profile("p2")]});
        let (mut window, mut console) = open(vec![profiles, devices(), policy.clone()]);
        run(&mut window, &mut console, &["Policy"]);
        console.0.as_mut().unwrap().policies.write("p1", "MINE");
        run(&mut window, &mut console, &[]);
        assert!(window.shows("MINE"), "{:?}", window.texts());

        let open = console.0.as_mut().unwrap();
        open.choose("p2".into());
        open.choose("p1".into());
        let mut renamed = profile("p1");
        renamed["name"] = json!("Another name");
        open.take(serde_json::from_value(json!({"profiles": [renamed]})).unwrap());
        window.fake.answers.lock().unwrap().push(Ok(policy));
        run(&mut window, &mut console, &[]);
        assert!(window.shows("MINE"), "{:?}", window.texts());

        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            console.header(ui, cx);
            console.ui(ui, cx);
        };
        window.click_named("Back", &mut draw);
        assert!(window.shows("Close without saving?") && window.shows("MINE"));
        window.click("Cancel", &mut draw);
        assert!(window.shows("MINE"));
        window.click_named("Back", &mut draw);
        window.click("Close", &mut draw);
        assert!(!console.is_open());
    }

    /// The server is only asked again after a save that is certainly done, and
    /// nothing else is sent, whatever it says.
    #[test]
    fn a_saved_policy_is_checked_once() {
        let version = |text: &str, rev: &str| json!({"text": text, "rev": rev, "at": 1, "place": "tailscale"});
        let review = json!({"review": "token", "check": {"result": "ok"}});
        let warnings = json!([{"code": "policy_server_unknown"},
            {"code": "policy_server_after", "account": "me@example.com, 100.64.0.1:22"}]);
        let preview = json!({"plan": "plan1", "action": "policy.save", "targets": [{"id": "policy", "name": "", "warnings": warnings}]});
        for (result, checked) in [("done", true), ("unknown", false), ("failed", false), ("not_sent", false)] {
            let profiles = json!({"profiles": [profile("p1")]});
            let (mut window, mut console) = open(vec![profiles, devices()]);
            window.size = eframe::egui::vec2(670.0, 2600.0);
            let after =
                Error { reason_code: String::new(), code: "admin_no_answer".into(), message: "AFTERERROR".into() };
            let (review, preview) = (review.clone(), preview.clone());
            let versions = std::sync::Mutex::new(vec![version("MINE", "r2"), version("{}", "r1")]);
            let answer = move |call: &Call| match call {
                Call::AdminPolicy { .. } => Some(Ok(versions.lock().unwrap().pop().expect("it is read twice"))),
                Call::AdminPolicyLint(_) => Some(Ok(json!({}))),
                Call::AdminPolicyReview(_) => Some(Ok(review.clone())),
                Call::AdminPreview(_) => Some(Ok(preview.clone())),
                Call::AdminApply { .. } => {
                    Some(Ok(json!({"results": [{"id": "policy", "name": "", "result": result}]})))
                }
                Call::AdminPolicyAfter { .. } => Some(Err(after.clone())),
                _ => None,
            };
            std::sync::Arc::get_mut(&mut window.fake).expect("only the window has it").answer = Some(Box::new(answer));
            run(&mut window, &mut console, &["Policy"]);
            console.0.as_mut().unwrap().policies.write("p1", "MINE");
            run(&mut window, &mut console, &["Check the changes", "Save…"]);
            for text in ["what the server would say", "me@example.com, 100.64.0.1:22", "I understand"] {
                assert!(window.shows(text), "{text}: {:?}", window.texts());
            }
            let sent = |window: &Window, method: &str| methods(window).iter().filter(|m| *m == method).count();
            run(&mut window, &mut console, &["Change"]);
            assert_eq!(sent(&window, "admin.apply"), 0, "what is not known needs its own yes");
            let understood = window.i18n.t("admin-understood");
            run(&mut window, &mut console, &[understood.as_str(), "Change"]);
            run(&mut window, &mut console, &["Close"]);
            let at = format!("{result}: {:?}", window.texts());
            assert_eq!(window.shows("Check after the save"), checked, "{at}");
            if checked {
                for text in ["AFTERERROR", "It is unknown whether access is as expected", "The policy was saved"] {
                    assert!(window.shows(text), "{text}: {at}");
                }
                assert!(!window.shows("The server's answers to these questions are as expected"), "{at}");
                let calls = window.fake.calls.lock().unwrap();
                let params =
                    calls.iter().map(|call| to_value(call).unwrap()).find(|c| c["method"] == "admin.policy_after");
                assert_eq!(params.unwrap()["params"], json!({"profile": "p1", "review": "token"}));
            }
            run(&mut window, &mut console, &[]);
            let count = ["admin.policy_after", "admin.apply", "admin.preview"].map(|method| sent(&window, method));
            assert_eq!(count, [usize::from(checked), 1, 1], "{at}");
        }
    }

    #[test]
    fn closing_it_forgets_everything() {
        let (mut window, mut console) = open(vec![json!({"profiles": []})]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            console.header(ui, cx);
            console.ui(ui, cx);
        };
        window.click_named("Back", &mut draw);
        assert!(!console.is_open());
    }
}
