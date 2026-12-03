//! Invitations to the tailnet, and to one device. The link of a new one is
//! only in the dialog of `change.rs`, like a new key.

use eframe::egui::{Id, TextEdit, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::{Change, Listed, OAUTH, Profile};
use tailsocks_backend::protocol::admin_access::{ALLOW_EXIT, ALLOW_MANY, Invite, Invites, Share, Shares};

use super::super::device::now;
use super::super::nodes;
use super::super::settings::rows::{self, Words};
use super::asked::Asked;
use super::lists::{At, Entry, empty, state_width};
use super::loaded::{List, Loaded};
use super::text;
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// The same as in the layer, the one with the fewest rights first.
const ROLES: [&str; 6] = ["member", "auditor", "billing-admin", "it-admin", "network-admin", "admin"];

impl List for Invites {
    fn call(profile: String, refresh: bool) -> Call {
        Call::AdminInvites { profile, refresh }
    }

    fn about(&self) -> &Listed {
        &self.list
    }
}

#[derive(Default)]
pub struct Screen {
    pub list: Loaded<Invites>,
    open: Option<String>,
    form: Option<Form>,
}

struct Form {
    email: String,
    role: String,
}

fn role(i18n: &I18n, role: &str) -> String {
    let id = text::id("role", role);
    if i18n.has(&id) { i18n.t(&id) } else { role.to_owned() }
}

fn name<'a>(email: &'a str, id: &'a str) -> &'a str {
    if email.is_empty() { id } else { email }
}

/// An OAuth client can read invitations, but the server lets it make none.
fn only_tokens(ui: &mut Ui, cx: &Cx, profile: &Profile) {
    if profile.kind == OAUTH {
        parts::status(ui, &Tokens::new(cx.theme), Tone::Info, &cx.t("access-only-tokens"));
    }
}

fn email_row(group: &mut Group, cx: &Cx, email: &mut String) {
    let words = Words::new(cx, "access-email", &["access-email-info"]);
    group.custom(words.row(), rows::FIELD, |ui| {
        rows::field(ui, cx, "access-email", TextEdit::singleline(email));
    });
}

/// The button that asks about what is typed.
fn look(group: &mut Group, cx: &Cx, at: &At) -> bool {
    let words = Words::new(cx, "admin-look", &[]).blocked(at.blocked(cx));
    group.button(words.row(), &cx.t("admin-ask-change")).clicked()
}

impl Screen {
    pub fn close_form(&mut self) {
        self.form = None;
    }

    /// See [`super::devices::Screen::ui`].
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        *again |= self.list.update(ui, cx, &profile.id);
        let t = Tokens::new(cx.theme);
        let (is_list, mut back) = (self.open.is_none() && self.form.is_none(), false);
        self.list.status(ui, &t, cx, |ui| {
            if !is_list {
                back = ui.add(parts::button(&t, &cx.t("admin-back"), false)).clicked();
            }
        });
        if back {
            (self.open, self.form) = (None, None);
            ui.ctx().request_repaint();
        }
        let data = self.list.data.as_ref()?;
        let at = At { profile, about: &data.list };
        if let Some(id) = &self.open {
            let Some(invite) = data.invites.iter().find(|i| i.id == *id) else {
                parts::empty_state(ui, &t, Icon::Send, &cx.t("admin-gone"), "", None);
                return None;
            };
            return details(ui, cx, &at, invite);
        }
        only_tokens(ui, cx, profile);
        if let Some(form) = &mut self.form {
            let all = ROLES.map(|id| (id.to_owned(), role(cx.i18n, id)));
            let clicked = rows::group(ui, cx, "access-invite-new", false, |group| {
                email_row(group, cx, &mut form.email);
                let words = Words::new(cx, "access-role", &["access-role-info"]);
                if let Some(role) = group.choice(words.row(), &form.role, &all) {
                    form.role = role;
                }
                look(group, cx, &at)
            });
            return clicked.then(|| Change {
                value: form.email.trim().to_owned(),
                values: vec![form.role.clone()],
                ..at.change("invite.create", "")
            });
        }
        if at.knows("invite.create") {
            let clicked = rows::group(ui, cx, "", false, |group| {
                let words = Words::new(cx, "access-invite-new", &["access-invite-new-info"]).blocked(at.blocked(cx));
                group.button(words.row(), &cx.t("admin-create")).clicked()
            });
            if clicked {
                self.form = Some(Form { email: String::new(), role: ROLES[0].to_owned() });
                ui.ctx().request_repaint();
            }
        }
        let (width, mut opened) = (state_width(ui, cx, &["access-emailed", "access-link"]), None);
        nodes::rows(ui, &t, data.invites.len(), |ui, n, place| {
            let invite = &data.invites[n];
            let state = cx.t(if invite.email.is_empty() { "access-link" } else { "access-emailed" });
            let entry = Entry {
                id: Id::unique(("admin invitation", &profile.id, &invite.id)),
                name: name(&invite.email, &invite.id),
                columns: &[role(cx.i18n, &invite.role)],
                state: (Tone::Plain, &state),
                state_width: width,
                chosen: None,
            };
            if entry.show(ui, &t, place) {
                opened = Some(invite.id.clone());
            }
        });
        if data.invites.is_empty() {
            empty(ui, &t, cx, false);
        }
        if opened.is_some() {
            self.open = opened;
        }
        None
    }
}

fn sent(i18n: &I18n, at: i64) -> String {
    if at == 0 { String::new() } else { text::ago(i18n, at, now()) }
}

fn details(ui: &mut Ui, cx: &Cx, at: &At, invite: &Invite) -> Option<Change> {
    let t = Tokens::new(cx.theme);
    let facts = [
        ("access-email", invite.email.clone()),
        ("access-role", role(cx.i18n, &invite.role)),
        ("access-sent", sent(cx.i18n, invite.sent)),
        ("admin-id", invite.id.clone()),
    ];
    let title = text::short(name(&invite.email, &invite.id));
    parts::setting_group(ui, &t, cx.i18n, &title, |group| {
        for (id, line) in facts.iter().filter(|(_, line)| !line.is_empty()) {
            group.fact(Row::new(&cx.t(id)).state(Tone::Plain, line));
        }
    });
    rows::group(ui, cx, "admin-changes", false, |group| {
        let mut change = None;
        if !invite.email.is_empty() {
            change = at.button(group, cx, ("access-resend", "invite.resend"), &invite.id);
        }
        at.button(group, cx, ("access-delete", "invite.delete"), &invite.id).or(change)
    })
}

/// The invitations to one device, in its details. They are only read when
/// somebody wants to see them.
#[derive(Default)]
pub struct Section {
    answer: Asked<Shares>,
    is_open: bool,
    email: String,
    many: bool,
    exit: bool,
}

impl Section {
    /// After a change. What is open is read again.
    pub fn refresh(&mut self) {
        *self = Section { is_open: self.is_open, ..Section::default() };
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, at: &At, device: &str) -> Option<Change> {
        if !at.knows("share.create") {
            return None;
        }
        let t = Tokens::new(cx.theme);
        self.answer.update(); // the list of devices notices errors about the profile
        if !self.is_open {
            let words = Words::new(cx, "access-shares", &["access-shares-info"]).blocked(rows::offline(cx));
            if rows::group(ui, cx, "", false, |group| group.link(words.row()).clicked()) {
                self.is_open = true;
                ui.ctx().request_repaint();
            }
            return None;
        }
        if self.answer.is_new() {
            let call = Call::AdminShares { profile: at.profile.id.clone(), id: device.to_owned() };
            self.answer.ask(ui, cx, call);
        }
        parts::title(ui, &t, &cx.t("access-shares"));
        only_tokens(ui, cx, at.profile);
        if self.answer.is_busy() {
            parts::waiting(ui, &cx.t("admin-loading"));
        }
        self.answer.show_error(ui, &t, cx);
        let mut change = None;
        if let Some(data) = &self.answer.data {
            if data.unread > 0 {
                let words = cx.i18n.tf("admin-unread", &[("count", data.unread.into())]);
                parts::status(ui, &t, Tone::Warn, &words);
            }
            if data.shares.is_empty() {
                parts::hint(ui, &t, &cx.t("access-shares-none"));
            }
            for share in &data.shares {
                change = share_ui(ui, cx, at, share, device).or(change.take());
            }
        }
        let new = rows::group(ui, cx, "access-share-new", false, |group| {
            email_row(group, cx, &mut self.email);
            for (id, on) in [("access-many", &mut self.many), ("access-exit", &mut self.exit)] {
                let words = Words::new(cx, id, &[format!("{id}-info").as_str()]);
                group.switch(words.row(), on);
            }
            look(group, cx, at)
        });
        if !new {
            return change;
        }
        let allowed = [(self.many, ALLOW_MANY), (self.exit, ALLOW_EXIT)];
        let values = allowed.into_iter().filter(|(on, _)| *on).map(|(_, value)| value.to_owned()).collect();
        Some(Change { value: self.email.trim().to_owned(), values, ..at.change("share.create", device) })
    }
}

/// What is known about an invitation to a device. Unknown is not "no".
fn share_facts(i18n: &I18n, share: &Share) -> (Tone, Vec<String>) {
    let (tone, state) = match share.accepted {
        Some(true) if share.by.is_empty() => (Tone::Info, i18n.t("access-accepted")),
        Some(true) => (Tone::Info, i18n.tf("access-accepted-by", &[("name", share.by.as_str().into())])),
        Some(false) => (Tone::Plain, i18n.t("access-pending")),
        None => (Tone::Unknown, i18n.t("access-accepted-unknown")),
    };
    let mut all = vec![state];
    for (value, yes, unknown) in [
        (share.multi, "access-can-many", "access-can-many-unknown"),
        (share.exit, "access-can-exit", "access-can-exit-unknown"),
    ] {
        match value {
            Some(true) => all.push(i18n.t(yes)),
            Some(false) => {}
            None => all.push(i18n.t(unknown)),
        }
    }
    for (at, id) in [(share.created, "access-created"), (share.sent, "access-sent-at")] {
        if at != 0 {
            all.push(i18n.tf(id, &[("ago", text::ago(i18n, at, now()).into())]));
        }
    }
    (tone, all)
}

fn share_ui(ui: &mut Ui, cx: &Cx, at: &At, share: &Share, device: &str) -> Option<Change> {
    let (tone, facts) = share_facts(cx.i18n, share);
    let title = text::short(name(&share.email, &share.id));
    ui.push_id(&share.id, |ui| {
        let t = Tokens::new(cx.theme);
        parts::setting_group(ui, &t, cx.i18n, &title, |group| {
            group.fact(Row::new(&cx.t("admin-state")).state(tone, &facts[0]).info(&facts.join("\n")));
            let mut change = None;
            if !share.email.is_empty() && share.accepted != Some(true) {
                change = at.button(group, cx, ("access-resend", "share.resend"), &share.id);
            }
            at.button(group, cx, ("access-delete", "share.delete"), &share.id).or(change)
        })
    })
    .inner
    .map(|change| Change { value: device.to_owned(), ..change })
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    const BOB: &str = "bob@example.com";

    fn about() -> Value {
        let actions =
            ["invite.create", "invite.resend", "invite.delete", "share.create", "share.resend", "share.delete"];
        json!({"at": now(), "actions": actions})
    }

    fn profile(kind: &str) -> Profile {
        Profile { id: "p1".into(), kind: kind.into(), writable: true, ..Profile::default() }
    }

    fn run(window: &mut Window, clicks: &[&str], draw: &mut dyn FnMut(&mut Ui, &Cx) -> Option<Change>) -> Vec<Value> {
        let mut changes = Vec::new();
        let mut frame = |ui: &mut Ui, cx: &mut Cx| changes.extend(draw(ui, cx).map(|change| to_value(change).unwrap()));
        window.settle(&mut frame);
        for click in clicks {
            window.click_named(click, &mut frame);
        }
        changes
    }

    fn window(answers: Vec<Value>) -> Window {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(700.0, 1800.0);
        *window.fake.answers.lock().unwrap() = answers.into_iter().map(Ok).collect();
        window
    }

    fn invites() -> Value {
        json!({"list": about(), "invites": [{"id": "1", "email": BOB, "role": "member"}, {"id": "2", "role": "a-new-one"}]})
    }

    #[test]
    fn an_invitation_has_a_role_and_may_have_no_email() {
        for (email, role) in [("", "member"), (" bob@example.com ", "admin")] {
            let form = Some(Form { email: email.into(), role: role.into() });
            let mut screen = Screen { form, ..Screen::default() };
            let (profile, mut window) = (profile("tailscale_token"), window(vec![invites()]));
            let look = ["Look…: See what would change"];
            let changes = run(&mut window, &look, &mut |ui, cx| screen.ui(ui, cx, &profile, &mut false));
            let mut want = json!({"profile": "p1", "action": "invite.create", "values": [role]});
            if !email.is_empty() {
                want["value"] = json!(BOB);
            }
            assert_eq!(changes, [want]);
            assert!(!window.shows("needs an API token"));
        }
        let (profile, mut window) = (profile(OAUTH), window(vec![invites()]));
        let mut screen = Screen::default();
        run(&mut window, &[], &mut |ui, cx| screen.ui(ui, cx, &profile, &mut false));
        assert!(window.shows("needs an API token"), "{:?}", window.texts());
    }

    #[test]
    fn only_an_email_can_be_sent_again() {
        for (id, resend) in [("1", true), ("2", false)] {
            let (profile, mut window) = (profile(""), window(vec![invites()]));
            let mut screen = Screen { open: Some(id.into()), ..Screen::default() };
            let mut draw = |ui: &mut Ui, cx: &Cx| screen.ui(ui, cx, &profile, &mut false);
            let changes = run(&mut window, &["Look…: Delete the invitation"], &mut draw);
            assert_eq!(changes, [json!({"profile": "p1", "action": "invite.delete", "targets": [id]})]);
            assert_eq!(window.shows("Send the email again"), resend, "{id}");
        }
    }

    #[test]
    fn a_device_asks_for_its_invitations_only_if_it_is_opened() {
        let shares = json!({"at": 1, "shares": [
            {"id": "1", "email": BOB, "accepted": false, "multi": false, "exit": false},
            {"id": "2", "accepted": true, "by": "carol@example.com", "multi": true, "exit": true}, {"id": "3"}]});
        let (profile, mut window) = (profile(""), window(vec![shares.clone(), shares]));
        let list: Listed = serde_json::from_value(about()).unwrap();
        let mut section = Section::default();
        let at = At { profile: &profile, about: &list };
        run(&mut window, &[], &mut |ui, cx| section.ui(ui, cx, &at, "nA"));
        assert!(window.fake.calls.lock().unwrap().is_empty());
        let title = "Invitations to this device";
        run(&mut window, &[title], &mut |ui, cx| section.ui(ui, cx, &at, "nA"));
        assert_eq!(window.fake.calls.lock().unwrap().len(), 1);
        for text in ["carol@example.com", "Not accepted yet", "It's not known"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        (section.many, section.exit, section.email) = (true, true, format!(" {BOB} "));
        let look = ["Look…: See what would change"];
        let changes = run(&mut window, &look, &mut |ui, cx| section.ui(ui, cx, &at, "nA"));
        let want = json!({"profile": "p1", "action": "share.create", "targets": ["nA"], "value": BOB,
            "values": ["multi_use", "exit_node"]});
        assert_eq!(changes, [want]);
        let resend = ["Look…: Send the email again"];
        let changes = run(&mut window, &resend, &mut |ui, cx| section.ui(ui, cx, &at, "nA"));
        assert_eq!(changes, [json!({"profile": "p1", "action": "share.resend", "targets": ["1"], "value": "nA"})]);
        section.refresh();
        run(&mut window, &[], &mut |ui, cx| section.ui(ui, cx, &at, "nA"));
        assert_eq!(window.fake.calls.lock().unwrap().len(), 2);
        assert!(section.email.is_empty() && !section.many);
    }

    #[test]
    fn unknown_is_not_no() {
        let i18n = I18n::new(Some("en"));
        let facts = |share: Value| share_facts(&i18n, &serde_json::from_value(share).unwrap());
        assert_eq!(facts(json!({"id": "1"})).0, Tone::Unknown);
        assert_eq!(facts(json!({"id": "1"})).1.len(), 3);
        assert_eq!(facts(json!({"id": "1", "accepted": false, "multi": false, "exit": false})).1.len(), 1);
    }

    #[test]
    fn it_fits() {
        let long = format!("{}@example.com", "long-name-".repeat(20));
        let list: Listed = serde_json::from_value(about()).unwrap();
        let shares =
            json!({"at": 1, "unread": 2, "shares": [{"id": "1", "email": long, "accepted": true, "by": long}]});
        let profile = profile(OAUTH);
        for (at, mut window) in Window::all(&[account(0)]) {
            *window.fake.answers.lock().unwrap() = vec![
                Ok(json!({"list": about(), "invites": [{"id": "1", "email": long, "role": "member"}]})),
                Ok(shares.clone()),
            ];
            let mut screen = Screen::default();
            let mut section = Section { is_open: true, ..Section::default() };
            let device = At { profile: &profile, about: &list };
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                screen.ui(ui, cx, &profile, &mut false);
                section.ui(ui, cx, &device, "nA");
            };
            window.settle(&mut draw);
            window.assert_readable(&at);
            window.walk(&at, &mut draw);
        }
    }
}
