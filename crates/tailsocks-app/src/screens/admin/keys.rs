//! The keys of a tailnet, and the form for a new auth key. The key itself is
//! only in the dialog of `change.rs`.

use eframe::egui::{Id, TextEdit, Ui};
use tailsocks_backend::protocol::admin::{Change, Key, Keys, NewKey, Profile, User, Users};
use tailsocks_backend::protocol::admin_scopes::CREATE;

use super::super::device::now;
use super::super::nodes;
use super::super::settings::rows::{self, Words};
use super::find::matches;
use super::lists::{At, Entry, empty, headings, search, state_width, tags};
use super::loaded::Loaded;
use super::{new_client, text};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// How long a new key can be valid, in days.
const DAYS: [u32; 5] = [1, 7, 30, 60, 90];

#[derive(Default)]
pub struct Screen {
    pub list: Loaded<Keys>,
    /// Only asked for if a new key needs a user.
    pub users: Loaded<Users>,
    search: String,
    /// The ID of the key whose details are shown.
    open: Option<String>,
    form: Option<Form>,
    client: Option<new_client::Form>,
}

#[derive(Default)]
struct Form {
    key: NewKey,
    tags: String,
    tag_list: super::tag_list::Picker,
}

impl Form {
    fn key(&self) -> NewKey {
        NewKey { tags: tags(&self.tags), ..self.key.clone() }
    }
}

fn kind(i18n: &I18n, key: &Key) -> String {
    let id = text::id("keytype", &key.kind);
    if i18n.has(&id) { i18n.t(&id) } else { key.kind.clone() }
}

fn name(key: &Key) -> &str {
    if key.description.is_empty() { &key.id } else { &key.description }
}

fn usable(key: &Key, now: i64) -> bool {
    key.revoked == 0 && !key.invalid && (key.expires == 0 || key.expires > now)
}

fn state(i18n: &I18n, key: &Key, now: i64) -> (Tone, String) {
    let id = match () {
        _ if key.revoked != 0 => "admin-key-revoked",
        _ if key.expires != 0 && key.expires <= now => "admin-expired",
        _ if key.invalid => "admin-key-used",
        _ => return (Tone::Good, i18n.t("admin-key-works")),
    };
    (Tone::Idle, i18n.t(id))
}

const STATES: [&str; 4] = ["admin-key-revoked", "admin-expired", "admin-key-used", "admin-key-works"];

/// Those that work come first, and of them the one that ends next. The others
/// come after them, the newest first.
fn find<'a>(all: &'a [Key], search: &str, now: i64) -> Vec<&'a Key> {
    let texts = |k: &'a Key| [&k.description, &k.id, &k.user, &k.kind].into_iter().chain(&k.tags).map(String::as_str);
    let mut found: Vec<_> = all.iter().filter(|k| matches(search, texts(k))).collect();
    found.sort_by_key(|k| match usable(k, now) {
        true => (false, if k.expires == 0 { i64::MAX } else { k.expires }),
        false => (true, -k.created),
    });
    found
}

impl Screen {
    /// See [`super::devices::Screen::show`].
    pub fn show(&mut self, id: String) {
        self.open = Some(id);
        self.close_form();
    }

    /// See [`super::devices::Screen::ui`].
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        *again |= self.list.update(ui, cx, &profile.id);
        let t = Tokens::new(cx.theme);
        let is_list = self.open.is_none() && self.form.is_none() && self.client.is_none();
        let mut back = false;
        self.list.status(ui, &t, cx, |ui| {
            if !is_list {
                back = ui.add(parts::button(&t, &cx.t("admin-back"), false)).clicked();
            }
        });
        if back {
            self.open = None;
            self.close_form();
            ui.ctx().request_repaint();
        }
        let data = self.list.data.as_ref()?;
        let at = At { profile, about: &data.list };
        if let Some(id) = &self.open {
            let Some(key) = data.keys.iter().find(|k| k.id == *id) else {
                parts::empty_state(ui, &t, Icon::Lock, &cx.t("admin-gone"), "", None);
                return None;
            };
            return details(ui, cx, &at, key);
        }
        if let Some(form) = &mut self.client {
            return form.ui(ui, cx, &at);
        }
        if let Some(form) = &mut self.form {
            let mut users: &[User] = &[];
            if data.list.key_owner {
                *again |= self.users.update(ui, cx, &profile.id);
                self.users.status(ui, &t, cx, |_| {});
                users = self.users.data.as_ref().map_or(users, |all| &all.users);
            }
            let change = form_ui(ui, cx, &at, form, users);
            if at.blocked(cx).is_none()
                && let Some(new) = form.tag_list.ui(ui, cx, &profile.id, "key", &form.tags)
            {
                form.tags = new;
            }
            return change;
        }

        if at.knows("key.create") || at.knows(CREATE) {
            let mut clicked = None;
            rows::group(ui, cx, "", false, |group| {
                let all = [
                    ("key.create", "admin-key-create", "admin-key-create-info"),
                    (CREATE, "aclient-title", "aclient-info"),
                ];
                for (action, title, info) in all.into_iter().filter(|(action, ..)| at.knows(action)) {
                    let words = Words::new(cx, title, &[info]).blocked(at.blocked(cx));
                    if group.button(words.row(), &cx.t("admin-create")).clicked() {
                        clicked = Some(action);
                    }
                }
            });
            match clicked {
                Some(CREATE) => self.client = Some(new_client::Form::default()),
                Some(_) => {
                    let key = NewKey { days: 1, ..NewKey::default() };
                    self.form = Some(Form { key, ..Form::default() });
                }
                None => {}
            }
            if clicked.is_some() {
                ui.ctx().request_repaint();
            }
        }
        search(ui, cx, &mut self.search);
        let now = now();
        let found = find(&data.keys, &self.search, now);
        let (width, mut opened) = (state_width(ui, cx, &STATES), None);
        headings(ui, &t, cx, "admin-name", &["admin-type", "admin-tags"], width);
        nodes::rows(ui, &t, found.len(), |ui, n, place| {
            let key = found[n];
            let (tone, state) = state(cx.i18n, key, now);
            let entry = Entry {
                id: Id::unique(("admin key", &profile.id, &key.id)),
                name: name(key),
                columns: &[kind(cx.i18n, key), key.tags.join(", ")],
                state: (tone, &state),
                state_width: width,
                chosen: None,
            };
            if entry.show(ui, &t, place) {
                opened = Some(key.id.clone());
            }
        });
        if found.is_empty() {
            empty(ui, &t, cx, !data.keys.is_empty());
        }
        if opened.is_some() {
            self.open = opened;
        }
        None
    }

    /// After a new key or client was made. Its form must not make another one.
    pub fn close_form(&mut self) {
        (self.form, self.client) = (None, None);
    }
}

fn details(ui: &mut Ui, cx: &Cx, at: &At, key: &Key) -> Option<Change> {
    let (t, now) = (Tokens::new(cx.theme), now());
    let (tone, works) = state(cx.i18n, key, now);
    let ago = |at: i64| if at == 0 { String::new() } else { text::ago(cx.i18n, at, now) };
    let (expires_tone, expires) = match key.expires {
        0 => (Tone::Plain, String::new()),
        at => text::expiry(cx.i18n, at, now),
    };
    let can = [
        (key.reusable, "admin-key-reusable"),
        (key.ephemeral, "admin-key-ephemeral"),
        (key.preauthorized, "admin-key-preauthorized"),
    ];
    let can = can.into_iter().filter(|(on, _)| *on).map(|(_, id)| cx.t(id)).collect::<Vec<_>>().join(", ");
    let own = if key.own { cx.t("admin-own-key") } else { String::new() };
    let facts = [
        ("admin-state", tone, works),
        ("admin-own", Tone::Info, own),
        ("admin-type", Tone::Plain, kind(cx.i18n, key)),
        ("admin-key-can", Tone::Plain, can),
        ("admin-owner", Tone::Plain, key.user.clone()),
        ("admin-tags", Tone::Plain, key.tags.join(", ")),
        ("admin-scopes", Tone::Plain, key.scopes.join(", ")),
        ("admin-key", expires_tone, expires),
        ("admin-created", Tone::Plain, ago(key.created)),
        ("admin-key-revoked", Tone::Plain, ago(key.revoked)),
        ("admin-id", Tone::Plain, key.id.clone()),
    ];
    parts::setting_group(ui, &t, cx.i18n, name(key), |group| {
        for (id, tone, line) in facts.iter().filter(|(.., line)| !line.is_empty()) {
            group.fact(Row::new(&cx.t(id)).state(*tone, line));
        }
    });
    if key.own || !usable(key, now) {
        return None;
    }
    rows::group(ui, cx, "admin-changes", false, |group| {
        at.button(group, cx, ("admin-key-revoke", "key.revoke"), &key.id)
    })
}

fn form_ui(ui: &mut Ui, cx: &Cx, at: &At, form: &mut Form, users: &[User]) -> Option<Change> {
    let headscale = at.about.key_owner;
    let has_tags = !tags(&form.tags).is_empty();
    if has_tags {
        form.key.user.clear(); // a device with tags has no owner
    }
    let mut clicked = false;
    rows::group(ui, cx, "admin-key-create", false, |group| {
        // Headscale keeps it only together with tags, and not in every version.
        if !headscale {
            let words = Words::new(cx, "admin-description", &["admin-description-info"]);
            group.custom(words.row(), rows::FIELD, |ui| {
                rows::field(ui, cx, "admin-description", TextEdit::singleline(&mut form.key.description));
            });
        }
        let days = DAYS.map(|n| (n, cx.i18n.tf("admin-days", &[("count", i64::from(n).into())])));
        let words = Words::new(cx, "admin-key-days", &["admin-key-days-info"]);
        if let Some(days) = group.choice(words.row(), &form.key.days, &days) {
            form.key.days = days;
        }
        let words = Words::new(cx, "admin-tags", &["admin-tags-info"]);
        group.custom(words.row(), rows::FIELD, |ui| {
            rows::field(ui, cx, "admin-tags", TextEdit::singleline(&mut form.tags).hint_text("tag:server"));
        });
        if headscale && !has_tags {
            let all: Vec<_> = users.iter().map(|u| (u.id.clone(), u.login.clone())).collect();
            let words = Words::new(cx, "admin-owner", &["admin-key-owner-info"]);
            if let Some(user) = group.choice(words.row(), &form.key.user, &all) {
                form.key.user = user;
            }
        }
        let key = &mut form.key;
        let mut switches =
            vec![("admin-key-reusable-title", &mut key.reusable), ("admin-key-ephemeral-title", &mut key.ephemeral)];
        if !headscale {
            switches.push(("admin-key-preauthorized-title", &mut key.preauthorized));
        }
        for (title, on) in switches {
            let words = Words::new(cx, title, &[format!("{title}-info").as_str()]);
            group.switch(words.row(), on);
        }
        let can = at.blocked(cx).is_none() && (!headscale || has_tags || !key.user.is_empty());
        let line =
            if headscale && !has_tags && key.user.is_empty() { cx.t("admin-key-needs-owner") } else { String::new() };
        let words = Words::new(cx, "admin-look", &[]).line(line);
        clicked = group.button_if(can, words.row(), &cx.t("admin-ask-change")).clicked();
    });
    clicked.then(|| Change { key: Some(form.key()), ..at.change("key.create", "") })
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    const NOW: i64 = 1_800_000_000;

    fn run(screen: &mut Screen, key_owner: bool, keys: Value, clicks: &[&str]) -> (Vec<Value>, Window) {
        let profile = Profile { id: "p1".into(), writable: true, ..Profile::default() };
        let list = json!({"at": now(), "actions": ["key.create", "key.revoke"], "key_owner": key_owner});
        let users = json!({"list": {"at": now(), "actions": []}, "users": [{"id": "1", "login": "alice"}]});
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 900.0);
        *window.fake.answers.lock().unwrap() = vec![Ok(json!({"list": list, "keys": keys})), Ok(users)];
        let mut changes = Vec::new();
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
    fn a_new_key_is_as_careful_as_possible() {
        let mut screen = Screen::default();
        let (changes, _) = run(&mut screen, false, json!([]), &["Create", "Look…"]);
        assert_eq!(changes, [json!({"profile": "p1", "action": "key.create", "key": {"days": 1}})]);
        assert!(screen.form.is_some(), "it can still be changed after a no");
        screen.close_form();
        assert!(screen.form.is_none());
    }

    #[test]
    fn a_new_client_is_only_offered_if_the_server_knows_it() {
        let (_, window) = run(&mut Screen::default(), true, json!([]), &[]);
        assert!(window.shows("New auth key") && !window.shows("New OAuth client"));

        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 2200.0);
        let list = json!({"at": now(), "actions": [CREATE]});
        *window.fake.answers.lock().unwrap() = vec![Ok(json!({"list": list, "keys": []}))];
        let profile = Profile { id: "p1".into(), writable: true, ..Profile::default() };
        let mut screen = Screen::default();
        window.settle(&mut |ui, cx| _ = screen.ui(ui, cx, &profile, &mut false));
        assert!(window.shows("New OAuth client") && !window.shows("New auth key"));
        window.click("Create", &mut |ui, cx| _ = screen.ui(ui, cx, &profile, &mut false));
        assert!(screen.client.is_some() && screen.form.is_none());
        assert!(window.shows("Enter a description"), "{:?}", window.texts());
        screen.close_form();
        assert!(screen.client.is_none(), "its form must not make another one");
        assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "only the list was asked for");
    }

    #[test]
    fn a_headscale_needs_a_user_or_tags() {
        let mut screen = Screen::default();
        let (changes, window) = run(&mut screen, true, json!([]), &["Create", "Look…"]);
        assert!(changes.is_empty() && window.shows("Choose a user or tags"), "{:?}", window.texts());
        assert!(!window.shows("Needs no approval"), "it never does there");

        let key = NewKey { days: 7, user: "1".into(), ..NewKey::default() };
        let mut screen = Screen { form: Some(Form { key: key.clone(), ..Form::default() }), ..Screen::default() };
        let (changes, _) = run(&mut screen, true, json!([]), &["Look…"]);
        assert_eq!(changes[0]["key"], json!({"days": 7, "user": "1"}));
        let mut screen = Screen { form: Some(Form { key, tags: "ci".into(), ..Form::default() }), ..Screen::default() };
        let (changes, _) = run(&mut screen, true, json!([]), &["Look…"]);
        assert_eq!(changes[0]["key"], json!({"days": 7, "tags": ["ci"]}), "tags have no owner");
    }

    #[test]
    fn only_another_key_that_works_can_be_revoked() {
        let keys = json!([{"id": "k1", "type": "auth", "description": "ci"},
            {"id": "k2", "type": "api", "description": "mine", "own": true},
            {"id": "k3", "type": "a-new-type", "description": "old", "revoked": 1}]);
        let (changes, _) = run(&mut Screen::default(), false, keys.clone(), &["ci", "Look…"]);
        assert_eq!(changes, [json!({"profile": "p1", "action": "key.revoke", "targets": ["k1"]})]);
        for (name, text) in [("mine", "This profile uses it"), ("old", "a-new-type")] {
            let (_, window) = run(&mut Screen::default(), false, keys.clone(), &[name]);
            assert!(window.shows(text) && !window.shows("Look…"), "{name}: {:?}", window.texts());
        }
    }

    #[test]
    fn what_ends_next_comes_first() {
        let key = |id: &str, expires, created| Key { id: id.into(), expires, created, ..Key::default() };
        let revoked = Key { revoked: 1, ..key("revoked", NOW + 9, 5) };
        let used = Key { invalid: true, ..key("used", NOW + 9, 6) };
        let all =
            [key("never", 0, 9), key("later", NOW + 9, 1), key("over", NOW, 7), revoked, key("soon", NOW + 1, 2), used];
        let ids = |search: &str| find(&all, search, NOW).iter().map(|k| k.id.clone()).collect::<Vec<_>>().join(" ");
        assert_eq!(ids(""), "soon later never over used revoked");
        assert_eq!(ids("LATER"), "later");
    }
}
