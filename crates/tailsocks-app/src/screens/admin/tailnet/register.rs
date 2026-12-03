//! The form for a device that waits at a Headscale, like the one in Android's
//! `HeadscaleTab.kt` (a9dae8cc). The link is only text here: nobody opens it,
//! the layer reads it, and the question says what is in it.

use eframe::egui::text_edit::TextEditState;
use eframe::egui::{Id, TextEdit, Ui};
use tailsocks_backend::protocol::admin::{Change, Planned, Profile, User, Users};
use tailsocks_backend::protocol::admin_server::{REFUSE, REGISTER, Register};

use super::super::super::settings::rows::{self, Words};
use super::super::lists::At;
use super::super::loaded::Loaded;
use crate::design::Tokens;
use crate::i18n::I18n;
use crate::ui::Cx;

#[derive(Default)]
pub struct Screen {
    users: Loaded<Users>,
    link: String,
    user: String,
}

fn field() -> Id {
    Id::unique("admin register link")
}

/// What the question says about the device.
pub fn lines(i18n: &I18n, planned: &Planned) -> Vec<String> {
    let Some(about) = &planned.register else { return vec![] };
    let all = [
        ("aserver-asks-server", &about.server),
        ("aserver-asks-link", &about.link),
        ("aserver-asks-user", &about.user),
        ("aserver-asks-key", &about.key),
    ];
    let all = all.into_iter().filter(|(_, value)| !value.is_empty());
    all.map(|(id, value)| i18n.tf(id, &[("value", value.as_str().into())])).collect()
}

impl Screen {
    /// Forgets the link, which lets a device in.
    pub fn forget(&mut self) {
        self.link = String::new();
    }

    pub fn refresh(&mut self) {
        self.users.refresh();
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        *again |= self.users.update(ui, cx, &profile.id);
        self.users.status(ui, &Tokens::new(cx.theme), cx, |_| {});
        let data = self.users.data.as_ref()?;
        let at = At { profile, about: &data.list };
        form(ui, cx, &at, &data.users, (&mut self.link, &mut self.user))
    }
}

fn form(ui: &mut Ui, cx: &Cx, at: &At, users: &[User], (link, user): (&mut String, &mut String)) -> Option<Change> {
    if !users.iter().any(|one| one.id == *user) {
        user.clear();
    }
    let mut action = None;
    rows::group(ui, cx, "aserver-register", false, |group| {
        let words = Words::new(cx, "aserver-link", &["aserver-link-info"]);
        group.custom(words.row(), rows::FIELD, |ui| {
            rows::field(ui, cx, "aserver-link", TextEdit::singleline(link).id(field()));
            // Undo must never know it, whatever happens to this page.
            if let Some(mut state) = TextEditState::load(ui.ctx(), field()) {
                state.clear_undoer();
                state.store(ui.ctx(), field());
            }
        });
        let all: Vec<_> = users.iter().map(|one| (one.id.clone(), one.login.clone())).collect();
        let words = Words::new(cx, "admin-owner", &["aserver-owner-info"]);
        if let Some(id) = group.choice(words.row(), user, &all) {
            *user = id;
        }
        let has_link = !link.trim().is_empty();
        for (title, what, ready) in
            [("aserver-let-in", REGISTER, has_link && !user.is_empty()), ("aserver-refuse", REFUSE, has_link)]
        {
            let blocked = at.blocked(cx).or_else(|| (!at.knows(what)).then(|| cx.t("aserver-needs-029")));
            let can = ready && blocked.is_none();
            let words = Words::new(cx, title, &[format!("{title}-info").as_str()]).blocked(blocked);
            if group.button_if(can, words.row(), &cx.t("admin-ask-change")).clicked() {
                action = Some(what);
            }
        }
    });
    let action = action?;
    let user = if action == REGISTER { user.clone() } else { String::new() };
    Some(Change { register: Some(Register { link: link.trim().to_owned(), user }), ..at.change(action, "") })
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};
    use tailsocks_backend::protocol::admin_server::Registering;

    use super::super::testing::{about, run};
    use super::*;

    const LINK: &str = "https://hs.example.com/register/hskey-authreq-example";

    fn shown(screen: &mut Screen, actions: &[&str], writable: bool, clicks: &[&str]) -> (Vec<Value>, bool) {
        let answer = json!({"list": about(actions), "users": [{"id": "4", "login": "carol"}]});
        let (changes, window) =
            run(answer, writable, clicks, &mut |ui, cx, profile| screen.ui(ui, cx, profile, &mut false));
        assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "only the users were asked for");
        (changes, window.shows("Needs Headscale 0.29"))
    }

    fn filled(user: &str) -> Screen {
        Screen { link: format!(" {LINK}\n"), user: user.into(), ..Screen::default() }
    }

    #[test]
    fn a_link_only_fills_in_the_form() {
        let mut screen = filled("4");
        let (changes, old) = shown(&mut screen, &[REGISTER, REFUSE], true, &[]);
        assert!(changes.is_empty() && !old && !screen.link.is_empty());
        screen.forget();
        assert!(screen.link.is_empty());
    }

    #[test]
    fn the_change_has_the_link_and_the_chosen_user() {
        let all = [REGISTER, REFUSE];
        let (changes, _) = shown(&mut filled("4"), &all, true, &["Look…: Let it in"]);
        let register = json!({"link": LINK, "user": "4"});
        assert_eq!(changes, [json!({"profile": "p1", "action": REGISTER, "register": register})]);
        let (changes, _) = shown(&mut filled("4"), &all, true, &["Look…: Refuse it"]);
        assert_eq!(changes, [json!({"profile": "p1", "action": REFUSE, "register": {"link": LINK}})]);
    }

    #[test]
    fn nothing_is_asked_without_all_of_it() {
        let all = [REGISTER, REFUSE];
        for (mut screen, actions, writable, click) in [
            (filled(""), &all[..], true, "Look…: Let it in"),
            (filled("9"), &all, true, "Look…: Let it in"), // this user is not there any more
            (Screen { user: "4".into(), ..Screen::default() }, &all, true, "Look…: Let it in"),
            (filled("4"), &all, false, "Look…: Let it in"),
            (Screen::default(), &all, true, "Look…: Refuse it"),
        ] {
            assert!(shown(&mut screen, actions, writable, &[click]).0.is_empty(), "{click}");
        }
        let (changes, old) = shown(&mut filled("4"), &[REGISTER], true, &["Look…: Refuse it"]);
        assert!(changes.is_empty() && old, "an older one cannot refuse, and says why");
    }

    #[test]
    fn the_question_names_everything() {
        let i18n = I18n::new(Some("en"));
        let mut about = Registering {
            server: "http://headscale.lan".into(),
            link: "https://hs.example.com".into(),
            key: "…12345678".into(),
            user: "carol".into(),
        };
        let mut planned = Planned { register: Some(about.clone()), ..Planned::default() };
        let all = lines(&i18n, &planned).join("\n");
        for text in [&about.server, &about.link, &about.key, &about.user] {
            assert!(all.contains(text.as_str()), "{text}: {all}");
        }
        (about.link, about.user) = Default::default();
        planned.register = Some(about);
        assert_eq!(lines(&i18n, &planned).len(), 2);
    }

    #[test]
    fn a_link_is_not_in_a_log() {
        assert!(!format!("{:?}", Register { link: LINK.into(), user: "4".into() }).contains("example"));
    }
}
