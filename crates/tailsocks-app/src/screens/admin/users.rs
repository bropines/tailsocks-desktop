//! The users of a tailnet. The rules about what can be changed are in the
//! layer, which says in the question why something is left alone.

use eframe::egui::{Id, Ui};
use tailsocks_backend::protocol::admin::{Change, Profile, User, Users};

use super::super::device::now;
use super::super::nodes;
use super::super::settings::rows::{self, Words};
use super::find::matches;
use super::lists::{At, Entry, empty, headings, search, state_width};
use super::loaded::Loaded;
use super::text;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// Those that can be given. Only Tailscale's website can change the owner.
const ROLES: [&str; 6] = ["member", "admin", "network-admin", "it-admin", "billing-admin", "auditor"];

#[derive(Default)]
pub struct Screen {
    pub list: Loaded<Users>,
    pub invites: super::invites::Screen,
    is_invites: bool,
    /// One of [`FILTERS`].
    status: &'static str,
    search: String,
    /// The user whose details are shown, and a new name.
    open: Option<(String, Option<String>)>,
    /// The name of a new user, with a Headscale.
    new: Option<String>,
}

/// A role, a status or a type of the API. A new one is shown as it is.
fn word(i18n: &I18n, group: &str, value: &str) -> String {
    let id = text::id(group, value);
    if i18n.has(&id) { i18n.t(&id) } else { value.to_owned() }
}

fn state(i18n: &I18n, u: &User) -> (Tone, String) {
    match (u.status.as_str(), u.online) {
        ("needs-approval", _) => (Tone::Warn, i18n.t("admin-waiting")),
        ("suspended", _) => (Tone::Warn, i18n.t("admin-status-suspended")),
        (_, Some(true)) => (Tone::Good, i18n.t("admin-online")),
        (_, Some(false)) => (Tone::Idle, i18n.t("admin-offline")),
        (_, None) => (Tone::Unknown, i18n.t("admin-unknown")),
    }
}

const STATES: [&str; 5] = ["admin-waiting", "admin-status-suspended", "admin-online", "admin-offline", "admin-unknown"];

fn name(u: &User) -> &str {
    [&u.login, &u.name, &u.id].into_iter().map(String::as_str).find(|name| !name.is_empty()).unwrap_or_default()
}

/// The statuses that can be chosen, with their titles. The first one is all.
const FILTERS: [(&str, &str); 3] =
    [("", "apages-users-all"), ("needs-approval", "admin-waiting"), ("suspended", "admin-status-suspended")];

fn has_status(u: &User, status: &str) -> bool {
    status.is_empty() || u.status == status
}

/// Those that wait for an approval come first, then those that are online.
fn find<'a>(all: &'a [User], search: &str, status: &str) -> Vec<&'a User> {
    let texts = |u: &'a User| [&u.login, &u.name, &u.id, &u.role].into_iter().map(String::as_str);
    let mut found: Vec<_> = all.iter().filter(|u| has_status(u, status) && matches(search, texts(u))).collect();
    found.sort_by_cached_key(|u| (u.status != "needs-approval", u.online != Some(true), name(u).to_lowercase()));
    found
}

impl Screen {
    /// See [`super::devices::Screen::show`].
    pub fn show(&mut self, id: String) {
        (self.open, self.is_invites) = (Some((id, None)), false);
    }

    /// See [`super::devices::Screen::ui`].
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        let titles = [(false, cx.t("admin-users")), (true, cx.t("access-invites"))];
        let tabs =
            titles.each_ref().map(|(page, title)| parts::Tab { page: *page, title: title.as_str(), count: None });
        if let Some(page) = parts::tabs(ui, &Tokens::new(cx.theme), "admin people", self.is_invites, &tabs) {
            self.is_invites = page;
            ui.ctx().request_repaint();
        }
        if self.is_invites {
            return self.invites.ui(ui, cx, profile, again);
        }
        *again |= self.list.update(ui, cx, &profile.id);
        let t = Tokens::new(cx.theme);
        let (is_list, mut back) = (self.open.is_none(), false);
        self.list.status(ui, &t, cx, |ui| {
            if !is_list {
                back = ui.add(parts::button(&t, &cx.t("admin-back"), false)).clicked();
            }
        });
        if back {
            self.open = None;
            ui.ctx().request_repaint();
        }
        let data = self.list.data.as_ref()?;
        let at = At { profile, about: &data.list };
        if let Some((id, draft)) = &mut self.open {
            let Some(user) = data.users.iter().find(|u| u.id == *id) else {
                parts::empty_state(ui, &t, Icon::User, &cx.t("admin-gone"), "", None);
                return None;
            };
            return details(ui, cx, &at, user, draft);
        }

        search(ui, cx, &mut self.search);
        let counts = FILTERS
            .map(|(status, title)| (status, cx.t(title), data.users.iter().filter(|u| has_status(u, status)).count()));
        let mut tabs = Vec::new();
        for (page, title, count) in counts.iter().filter(|(status, _, count)| status.is_empty() || *count > 0) {
            tabs.push(parts::Tab { page: *page, title: title.as_str(), count: Some(*count) });
        }
        if tabs.iter().all(|tab| tab.page != self.status) {
            self.status = ""; // nobody is left in it
        }
        if tabs.len() > 1
            && let Some(status) = parts::tabs(ui, &t, "admin user filters", self.status, &tabs)
        {
            self.status = status;
        }
        let found = find(&data.users, &self.search, self.status);
        let (width, mut opened) = (state_width(ui, cx, &STATES), None);
        headings(ui, &t, cx, "admin-name", &["admin-role", "admin-devices"], width);
        nodes::rows(ui, &t, found.len(), |ui, n, place| {
            let u = found[n];
            let (tone, state) = state(cx.i18n, u);
            let devices = u.devices.map(|count| count.to_string()).unwrap_or_default();
            let entry = Entry {
                id: Id::unique(("admin user", &profile.id, &u.id)),
                name: name(u),
                columns: &[word(cx.i18n, "role", &u.role), devices],
                state: (tone, &state),
                state_width: width,
                chosen: None,
            };
            if entry.show(ui, &t, place) {
                opened = Some((u.id.clone(), None));
            }
        });
        if found.is_empty() {
            empty(ui, &t, cx, !data.users.is_empty());
        }
        if opened.is_some() {
            self.open = opened;
            return None;
        }
        if !at.knows("user.create") {
            return None;
        }
        let words = ("admin-user-create", "admin-user-name-info", "user.create");
        rows::group(ui, cx, "", false, |group| at.text(group, cx, words, (&mut self.new, ""), ""))
    }
}

fn details(ui: &mut Ui, cx: &Cx, at: &At, u: &User, draft: &mut Option<String>) -> Option<Change> {
    let t = Tokens::new(cx.theme);
    let devices = u.devices.map(|count| count.to_string()).unwrap_or_default();
    let seen = if u.last_seen == 0 { String::new() } else { text::ago(cx.i18n, u.last_seen, now()) };
    let own = if u.own { cx.t("admin-own-user") } else { String::new() };
    let (tone, state) = state(cx.i18n, u);
    let facts = [
        ("admin-state", tone, state),
        ("admin-own", Tone::Info, own),
        ("admin-full-name", Tone::Plain, u.name.clone()),
        ("admin-status", Tone::Plain, word(cx.i18n, "status", &u.status)),
        ("admin-type", Tone::Plain, word(cx.i18n, "type", &u.kind)),
        ("admin-devices", Tone::Plain, devices),
        ("admin-seen", Tone::Plain, seen),
        ("admin-id", Tone::Plain, u.id.clone()),
    ];
    parts::setting_group(ui, &t, cx.i18n, name(u), |group| {
        for (id, tone, line) in facts.iter().filter(|(.., line)| !line.is_empty()) {
            group.fact(Row::new(&cx.t(id)).state(*tone, line));
        }
    });
    let mut change = None;
    rows::group(ui, cx, "admin-changes", u.own, |group| {
        if at.knows("user.role") {
            let all = ROLES.map(|role| (role.to_owned(), word(cx.i18n, "role", role)));
            let words = Words::new(cx, "admin-role", &["admin-role-info"]).blocked(at.blocked(cx));
            if let Some(value) = group.choice(words.row(), &u.role, &all) {
                change = Some(Change { value, ..at.change("user.role", &u.id) });
            }
        }
        let words = ("admin-user-name", "admin-user-rename-info", "user.rename");
        change = at.text(group, cx, words, (draft, &u.login), &u.id).or(change.take());
        let mut buttons = Vec::new();
        if u.status == "needs-approval" {
            buttons.push(("admin-user-approve", "user.approve"));
        }
        if u.status == "suspended" {
            buttons.push(("admin-user-restore", "user.restore"));
        } else {
            buttons.push(("admin-user-suspend", "user.suspend"));
        }
        buttons.push(("admin-user-delete", "user.delete"));
        for button in buttons {
            change = at.button(group, cx, button, &u.id).or(change.take());
        }
    });
    change
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn run(actions: &[&str], clicks: &[&str]) -> (Vec<serde_json::Value>, Window) {
        let profile = Profile { id: "p1".into(), writable: true, ..Profile::default() };
        let users = json!([
            {"id": "u1", "login": "me@x", "role": "owner", "own": true, "online": true},
            {"id": "u2", "login": "bob@x", "role": "a-new-role", "status": "needs-approval", "devices": 3}]);
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 900.0);
        let answer = json!({"list": {"at": now(), "actions": actions}, "users": users});
        window.fake.answers.lock().unwrap().push(Ok(answer));
        let (mut screen, mut changes) = (Screen::default(), Vec::new());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let change = screen.ui(ui, cx, &profile, &mut false);
            changes.extend(change.map(|change| to_value(change).unwrap()));
        };
        window.settle(&mut draw);
        for click in clicks {
            window.click(click, &mut draw);
        }
        (changes, window)
    }

    #[test]
    fn who_waits_comes_first_and_new_words_are_shown() {
        let (_, window) = run(&[], &[]);
        assert!(window.place("bob@x").y < window.place("me@x").y);
        assert!(window.shows("a-new-role") && window.shows("Owner"), "{:?}", window.texts());
        assert!(!window.shows("New user"), "only a Headscale has it");
        assert!(run(&["user.create"], &[]).1.shows("New user"));
    }

    #[test]
    fn a_user_has_only_what_is_possible() {
        let (changes, window) = run(&["user.approve", "user.delete"], &["bob@x", "Look…"]);
        assert_eq!(changes, [json!({"profile": "p1", "action": "user.approve", "targets": ["u2"]})]);
        assert!(window.shows("Delete the user") && !window.shows("Suspend the user"));
        let (changes, window) = run(&["user.delete"], &["me@x", "Look…"]);
        assert!(changes.is_empty() && window.shows("This is you"), "the own user cannot be changed");
    }

    #[test]
    fn users_can_be_filtered_by_their_status() {
        let user = |id: &str, status: &str| User { id: id.into(), status: status.into(), ..User::default() };
        let all = [user("a", "active"), user("b", "needs-approval"), user("c", "suspended"), user("d", "a-new-one")];
        let ids = |status: &str| find(&all, "", status).iter().map(|u| u.id.clone()).collect::<Vec<_>>().concat();
        assert_eq!(FILTERS.map(|(status, _)| ids(status).len()), [4, 1, 1], "a new status is only in all");

        let (_, window) = run(&[], &["Needs approval"]);
        assert!(window.shows("bob@x") && !window.shows("me@x"), "{:?}", window.texts());
        assert!(!window.shows("Suspended"), "nobody is in it");
    }

    #[test]
    fn finds_by_name_and_role() {
        let user = |id: &str, role: &str| User { id: id.into(), role: role.into(), ..User::default() };
        let all = [user("bob", "member"), user("amy", "admin")];
        let ids = |search: &str| find(&all, search, "").iter().map(|u| u.id.clone()).collect::<Vec<_>>().join(" ");
        assert_eq!(
            (ids(""), ids("BOB"), ids("admin"), ids("x")),
            ("amy bob".into(), "bob".into(), "amy".into(), "".into())
        );
    }
}
