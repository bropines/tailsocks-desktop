//! The profiles of the admin console: what each one needs before it can be
//! used, and the form for a new or another one. Nothing here sends a call
//! itself: it returns them, because each one answers with all profiles.

use std::collections::HashMap;

use eframe::egui::text_edit::TextEditState;
use eframe::egui::{Context, Id, Label, TextEdit, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::{Ask, HEADSCALE, OAUTH, Profile, ProfileParams, TOKEN, VIA_SOCKS};

use super::super::page::Question;
use super::super::settings::rows::{self, Words};
use super::text;
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

fn kind_text(kind: &str) -> &'static str {
    match kind {
        TOKEN => "admin-kind-token",
        OAUTH => "admin-kind-oauth",
        HEADSCALE => "admin-kind-headscale",
        _ => "admin-kind-new",
    }
}

fn params(p: &Profile) -> ProfileParams {
    let Profile {
        id, name, kind, url, tailnet, client_id, writable, via, socks_address, socks_user, keep_secret, ..
    } = p.clone();
    let keep_secret = Some(keep_secret);
    ProfileParams {
        profile: id,
        name,
        kind,
        url,
        tailnet,
        client_id,
        writable,
        via,
        socks_address,
        socks_user,
        keep_secret,
    }
}

/// The key of what is typed as the password of a profile's proxy. It is only
/// for this proxy and this name.
fn password_key(profile: &str, address: &str, user: &str) -> String {
    format!("{profile}/{address}/{user}")
}

/// What the question says before a request takes a risky way.
fn risks(i18n: &I18n, ask: &Ask) -> Vec<String> {
    let mut out = Vec::new();
    if !ask.guards.is_empty() {
        let names = ask.guards.iter().map(|guard| guard.name.as_str()).collect::<Vec<_>>().join(", ");
        out.push(i18n.tf("admin-ask-guards", &[("names", names.into())]));
    }
    if ask.plain {
        out.push(i18n.t("admin-ask-plain"));
    }
    if out.is_empty() {
        out.push(i18n.t("admin-ask-new")); // a newer layer has another reason
    }
    out
}

fn secret_field(profile: &str) -> Id {
    Id::unique(("admin secret", profile))
}

/// What has to be agreed to.
enum Asking {
    Remove(Box<Profile>),
    /// The profile may change something from now on.
    Writable,
    Way(String, Ask),
}

#[derive(Default)]
pub struct Section {
    /// The form, and whether the profile could already change something.
    form: Option<(ProfileParams, bool)>,
    /// What is typed, by the ID of the profile, until it is sent.
    secrets: HashMap<String, String>,
    asking: Option<Asking>,
    rights: super::rights::Section,
}

impl Section {
    pub fn add(&mut self) {
        let form = ProfileParams { kind: TOKEN.into(), ..ProfileParams::default() };
        self.form = Some((form, false));
    }

    /// It was saved.
    pub fn close_form(&mut self) {
        self.form = None;
    }

    pub fn has_form(&self) -> bool {
        self.form.is_some()
    }

    #[cfg(test)]
    pub fn type_secret(&mut self, profile: &str, text: &str) {
        self.secrets.insert(profile.to_owned(), text.to_owned());
    }

    #[cfg(test)]
    pub fn has_typed(&self) -> bool {
        self.secrets.values().any(|text| !text.is_empty())
    }

    /// Forgets what is typed, also what Undo would bring back.
    pub fn forget(&mut self, ctx: &Context) {
        for (profile, _) in std::mem::take(&mut self.secrets) {
            clear(ctx, &profile);
        }
    }

    /// All profiles, or the form. `busy` is while a call runs.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, all: &[Profile], busy: bool) -> Option<Call> {
        let t = Tokens::new(cx.theme);
        if self.form.is_some() {
            return self.form_ui(ui, cx, busy);
        }
        if all.is_empty() {
            let (title, line, add) = (cx.t("admin-no-profiles"), cx.t("admin-no-profiles-line"), cx.t("admin-add"));
            if parts::empty_state(ui, &t, Icon::User, &title, &line, Some(&add)) {
                self.add();
            }
            return None;
        }
        let mut call = None;
        for profile in all {
            ui.push_id(&profile.id, |ui| {
                let mut edit = false;
                rows::group(ui, cx, "", busy, |group| {
                    group.fact(Row::new(&profile.name).icon(Icon::User).line(&server(cx.i18n, profile)));
                    call = self.needs(group, cx, profile).or(call.take());
                    let access = if profile.writable { "admin-writable" } else { "admin-read-only" };
                    let words = Words::new(cx, "admin-access", &["admin-access-info"]).line(cx.t(access));
                    edit = group.button(words.row(), &cx.t("admin-edit")).clicked();
                    let words = Words::new(cx, "admin-remove-title", &["admin-remove-info"]);
                    if group.button(words.blocked(rows::offline(cx)).row(), &cx.t("admin-remove")).clicked() {
                        self.asking = Some(Asking::Remove(Box::new(profile.clone())));
                    }
                });
                self.rights.ui(ui, cx, profile);
                if edit {
                    self.form = Some((params(profile), profile.writable));
                }
            });
        }
        clear_sent(ui.ctx(), call.as_ref());
        call.or(self.question(ui, cx))
    }

    /// What one profile still needs, instead of its lists. Nothing if it can
    /// be used: then this returns `None` as well.
    pub fn gate(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, busy: bool) -> Option<Call> {
        let call = rows::group(ui, cx, "", busy, |group| self.needs(group, cx, profile));
        clear_sent(ui.ctx(), call.as_ref());
        call.or(self.question(ui, cx))
    }

    /// The rows for the secret, the question and the problem.
    fn needs(&mut self, group: &mut Group, cx: &Cx, profile: &Profile) -> Option<Call> {
        let offline = rows::offline(cx);
        let titles = ("admin-secret", "admin-secret-new");
        let secret = self.secret(group, cx, titles, &profile.id, (profile.secret, profile.keep_secret));
        let mut call =
            secret.map(|secret| Call::AdminSecret { profile: profile.id.clone(), secret: secret.trim().to_owned() });
        if profile.via == VIA_SOCKS && !profile.socks_user.is_empty() {
            let (address, user) = (profile.socks_address.clone(), profile.socks_user.clone());
            let key = password_key(&profile.id, &address, &user);
            let titles = ("asocks-password", "asocks-password-new");
            if let Some(password) = self.secret(group, cx, titles, &key, (profile.socks_password, profile.keep_secret))
            {
                call = Some(Call::AdminSocksPassword { profile: profile.id.clone(), address, user, password });
            }
        }
        if !profile.proxy.is_empty() {
            group.fact(Row::new(&cx.t("admin-proxy")).line(&profile.proxy));
        }
        if !profile.problem.is_empty() {
            group.fact(Row::new(&cx.t("admin-problem")).state(Tone::Bad, &profile.problem));
        }
        if let Some(ask) = &profile.ask {
            let risks = risks(cx.i18n, ask);
            let words = Words::new(cx, "admin-ask", &[]).state(Tone::Warn, risks[0].clone());
            let words = risks[1..].iter().fold(words, |words, risk| words.more(risk)).blocked(offline);
            if group.button(words.row(), &cx.t("admin-ask-answer")).clicked() {
                self.asking = Some(Asking::Way(profile.id.clone(), ask.clone()));
            }
        }
        call
    }

    /// The rows for a secret that only the layer keeps. Returns a new one, or
    /// an empty one to forget it. `has` says that the layer has it.
    fn secret(
        &mut self,
        group: &mut Group,
        cx: &Cx,
        (title, new): (&str, &str),
        key: &str,
        (has, kept): (bool, bool),
    ) -> Option<String> {
        let offline = rows::offline(cx);
        let info = if kept { format!("{title}-info-kept") } else { format!("{title}-info") };
        let words = Words::new(cx, title, &[info.as_str()]);
        if has {
            let state = cx.t(if kept { "admin-secret-kept" } else { "admin-secret-in-memory" });
            let words = words.state(Tone::Good, state).blocked(offline);
            return group.button(words.row(), &cx.t("admin-secret-forget")).clicked().then(String::new);
        }
        let words = words.state(Tone::Info, cx.t("admin-secret-missing"));
        let text = self.secrets.entry(key.to_owned()).or_default();
        group.custom(words.row(), rows::FIELD, |ui| {
            rows::field(ui, cx, title, TextEdit::singleline(text).password(true).id(secret_field(key)));
        });
        if text.trim().is_empty() {
            return None;
        }
        let words = Words::new(cx, new, &[]).blocked(offline.clone());
        let (use_it, cancel) = (cx.t("admin-secret-use"), cx.t("settings-cancel"));
        match rows::two_buttons(group, cx, words.row(), (&use_it, offline.is_none()), (&cancel, true))? {
            true => Some(std::mem::take(text)),
            false => {
                text.clear();
                None
            }
        }
    }

    fn form_ui(&mut self, ui: &mut Ui, cx: &Cx, busy: bool) -> Option<Call> {
        let (form, could_write) = self.form.as_mut()?;
        let could_write = *could_write;
        let mut clicked = None;
        rows::group(
            ui,
            cx,
            if form.profile.is_empty() { "admin-new-profile" } else { "admin-edit-profile" },
            busy,
            |group| {
                let field = |group: &mut Group, title: &str, info: &[&str], hint: &str, text: &mut String| {
                    group.custom(Words::new(cx, title, info).row(), rows::FIELD, |ui| {
                        rows::field(ui, cx, title, TextEdit::singleline(text).hint_text(hint));
                    });
                };
                field(group, "admin-name", &[], "", &mut form.name);
                let kinds = [TOKEN, OAUTH, HEADSCALE].map(|kind| (kind.to_owned(), cx.t(kind_text(kind))));
                let words = Words::new(cx, "admin-kind", &["admin-kind-info"]);
                if let Some(kind) = group.choice(words.row(), &form.kind, &kinds) {
                    form.kind = kind;
                }
                if form.kind == HEADSCALE {
                    field(group, "admin-url", &["admin-url-info"], "http://headscale.lan:8080", &mut form.url);
                } else {
                    field(group, "admin-tailnet", &["admin-tailnet-info"], "-", &mut form.tailnet);
                }
                if form.kind == OAUTH {
                    field(group, "admin-client-id", &["admin-client-id-info"], "", &mut form.client_id);
                }
                let direct = (String::new(), cx.t("admin-via-direct"));
                let accounts = cx.view.snapshot.accounts.iter().map(|a| (a.id.clone(), a.name.clone()));
                let socks = (VIA_SOCKS.to_owned(), cx.t("asocks-title"));
                let ways: Vec<_> = [direct, socks].into_iter().chain(accounts).collect();
                let words = Words::new(cx, "admin-via", &["admin-via-info", "asocks-info"]);
                if let Some(via) = group.choice(words.row(), &form.via, &ways) {
                    form.via = via;
                }
                if form.via == VIA_SOCKS {
                    let hint = "proxy.lan:1080";
                    field(group, "asocks-address", &["asocks-address-info"], hint, &mut form.socks_address);
                    field(group, "asocks-user", &["asocks-user-info"], "", &mut form.socks_user);
                }
                let words = Words::new(cx, "admin-may-change", &["admin-access-info"]);
                if let Some(writable) = rows::switch(group, &words, Some(form.writable)) {
                    form.writable = writable;
                }
                let words = Words::new(cx, "admin-keep", &["admin-keep-info"]);
                if let Some(keep) = rows::switch(group, &words, Some(form.keep_secret.unwrap_or(false))) {
                    form.keep_secret = Some(keep);
                }
                let has_way = form.via != VIA_SOCKS || !form.socks_address.trim().is_empty();
                let can = !form.name.trim().is_empty() && has_way && rows::offline(cx).is_none() && !busy;
                let words = Words::new(cx, "admin-save-title", &[]).line(rows::offline(cx).unwrap_or_default());
                let (save, cancel) = (cx.t("settings-save"), cx.t("settings-cancel"));
                clicked = rows::two_buttons(group, cx, words.row(), (&save, can), (&cancel, true));
            },
        );
        match clicked {
            Some(true) if form.writable && !could_write => self.asking = Some(Asking::Writable),
            Some(true) => return Some(Call::AdminSave(form.clone())),
            Some(false) => self.form = None,
            None => {}
        }
        self.question(ui, cx)
    }

    fn question(&mut self, ui: &Ui, cx: &Cx) -> Option<Call> {
        let t = Tokens::new(cx.theme);
        let (title, yes, words) = match self.asking.as_ref()? {
            Asking::Remove(profile) => {
                let title = cx.i18n.tf("admin-remove-ask", &[("name", profile.name.as_str().into())]);
                (title, "admin-remove", vec![cx.t("admin-remove-info")])
            }
            Asking::Writable => (cx.t("admin-writable-ask"), "admin-writable-yes", vec![cx.t("admin-writable-info")]),
            Asking::Way(_, ask) => (cx.t("admin-ask"), "admin-ask-yes", risks(cx.i18n, ask)),
        };
        let (yes, cancel) = (cx.t(yes), cx.t("app-cancel"));
        let question =
            Question { id: "admin profile", title: &title, yes: &yes, cancel: &cancel, can: !text::offline(cx) };
        let answer = question.ask(ui.ctx(), &t, |ui| {
            for words in &words {
                ui.add(Label::new(words).wrap());
            }
        })?;
        let asking = self.asking.take().filter(|_| answer)?;
        Some(match asking {
            Asking::Remove(profile) => {
                let Profile { id, socks_address, socks_user, .. } = *profile;
                for key in [password_key(&id, &socks_address, &socks_user), id.clone()] {
                    self.secrets.remove(&key);
                    clear(ui.ctx(), &key);
                }
                Call::AdminRemove { profile: id }
            }
            Asking::Writable => Call::AdminSave(self.form.as_ref()?.0.clone()),
            Asking::Way(profile, ask) => Call::AdminAllow { profile, key: ask.key },
        })
    }
}

fn server(i18n: &I18n, profile: &Profile) -> String {
    let kind = i18n.t(kind_text(&profile.kind));
    let place = if profile.url.is_empty() { &profile.tailnet } else { &profile.url };
    if place.is_empty() { kind } else { format!("{kind} · {place}") }
}

fn clear_sent(ctx: &Context, call: Option<&Call>) {
    match call {
        Some(Call::AdminSecret { profile, .. }) => clear(ctx, profile),
        Some(Call::AdminSocksPassword { profile, address, user, .. }) => {
            clear(ctx, &password_key(profile, address, user));
        }
        _ => {}
    }
}

/// What Undo would bring back must be gone too.
fn clear(ctx: &Context, profile: &str) {
    if let Some(mut state) = TextEditState::load(ctx, secret_field(profile)) {
        state.clear_undoer();
        state.store(ctx, secret_field(profile));
    }
}

#[cfg(test)]
mod tests {
    use serde_json::to_value;
    use tailsocks_backend::protocol::admin::Guard;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn profile() -> Profile {
        Profile { id: "p1".into(), name: "Work".into(), kind: TOKEN.into(), ..Profile::default() }
    }

    /// The calls that a section returns while something is clicked.
    fn calls(section: &mut Section, all: &[Profile], clicks: &[&str]) -> (Vec<serde_json::Value>, Window) {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(536.0, 900.0);
        let mut calls = Vec::new();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            calls.extend(section.ui(ui, cx, all, false).map(|call| to_value(call).unwrap()));
        };
        window.settle(&mut draw);
        for click in clicks {
            window.click(click, &mut draw);
        }
        (calls, window)
    }

    #[test]
    fn a_new_profile_is_read_only_and_more_needs_a_yes() {
        let mut section = Section::default();
        section.add();
        section.form.as_mut().unwrap().0.name = "Work".into();
        let (sent, _) = calls(&mut section, &[], &["Save"]);
        let expected = serde_json::json!({"method": "admin.profile_save", "params": {"name": "Work", "kind": TOKEN}});
        assert_eq!(sent, [expected]);

        let (sent, window) = calls(&mut section, &[], &["Allow changes", "Save"]);
        assert!(sent.is_empty() && window.shows("Allow this profile to make changes?"), "{:?}", window.texts());
        let (sent, _) = calls(&mut section, &[], &["Cancel"]);
        assert!(sent.is_empty());
    }

    #[test]
    fn the_yes_allows_changes() {
        let mut section = Section { asking: Some(Asking::Writable), ..Section::default() };
        section.form = Some((ProfileParams { writable: true, ..params(&profile()) }, false));
        let (sent, _) = calls(&mut section, &[], &["Allow"]);
        assert_eq!(sent.len(), 1);
        assert_eq!(sent[0]["params"]["writable"], true);
    }

    #[test]
    fn a_secret_is_sent_once_and_forgotten() {
        let mut section = Section::default();
        section.secrets.insert("p1".into(), " tskey-api-example ".into());
        let (sent, window) = calls(&mut section, &[profile()], &["Use"]);
        assert_eq!(sent[0]["params"]["secret"], "tskey-api-example");
        assert!(section.secrets.values().all(String::is_empty));
        assert!(!window.shows("tskey-api-example"), "it is hidden: {:?}", window.texts());

        // Undo must not bring it back either.
        let ctx = Context::default();
        let typed = "tskey-api-example".to_owned();
        let has_undo = || {
            let state = TextEditState::load(&ctx, secret_field("p1")).unwrap();
            state.undoer().has_undo(&(state.cursor.char_range().unwrap_or_default(), typed.clone()))
        };
        let remember = || {
            let mut state = TextEditState::default();
            let mut undoer = state.undoer();
            undoer.add_undo(&(Default::default(), String::new()));
            state.set_undoer(undoer);
            state.store(&ctx, secret_field("p1"));
        };
        remember();
        assert!(has_undo(), "CONTROL: there is something to bring back");
        clear_sent(&ctx, Some(&Call::AdminSecret { profile: "p1".into(), secret: typed.clone() }));
        assert!(!has_undo());

        section.secrets.insert("p1".into(), typed.clone());
        remember();
        section.forget(&ctx);
        assert!(section.secrets.is_empty() && !has_undo());
        let has = Profile { secret: true, ..profile() };
        let (sent, window) = calls(&mut section, std::slice::from_ref(&has), &["Forget"]);
        assert_eq!(sent[0], serde_json::json!({"method": "admin.secret", "params": {"profile": "p1"}}));
        assert!(window.shows("until the background program ends"), "{:?}", window.texts());
    }

    #[test]
    fn keeping_secrets_is_off_unless_asked_and_a_missing_field_changes_nothing() {
        let mut section = Section::default();
        section.add();
        let form = &mut section.form.as_mut().unwrap().0;
        form.name = "Work".into();
        let (sent, _) = calls(&mut section, &[], &["Save"]);
        assert!(sent[0]["params"].get("keep_secret").is_none(), "a new profile asks for nothing: {sent:?}");
        let form = &mut section.form.as_mut().unwrap().0;
        form.keep_secret = Some(true);
        let (sent, _) = calls(&mut section, &[], &["Save"]);
        assert_eq!(sent[0]["params"]["keep_secret"], true);
        // Editing sends the state the layer showed, so it is not changed by accident.
        assert_eq!(params(&Profile { keep_secret: true, ..profile() }).keep_secret, Some(true));
        assert_eq!(params(&profile()).keep_secret, Some(false));
        // A layer that does not know the field: nothing is kept.
        let old: Profile = serde_json::from_value(serde_json::json!({"id": "p1", "name": "A", "kind": TOKEN})).unwrap();
        assert!(!old.keep_secret);
    }

    #[test]
    fn the_own_proxy_is_saved_as_a_whole() {
        let mut section = Section::default();
        section.add();
        let form = &mut section.form.as_mut().unwrap().0;
        (form.name, form.via) = ("Work".into(), VIA_SOCKS.into());
        let (sent, window) = calls(&mut section, &[], &["Save"]);
        assert!(sent.is_empty() && window.shows("Own SOCKS5 proxy"), "without an address: {:?}", window.texts());
        let form = &mut section.form.as_mut().unwrap().0;
        (form.socks_address, form.socks_user) = ("proxy.lan:1080".into(), "me".into());
        let (sent, _) = calls(&mut section, &[], &["Save"]);
        let way = serde_json::json!({"name": "Work", "kind": TOKEN, "via": "socks5", "socks_address": "proxy.lan:1080",
            "socks_user": "me"});
        assert_eq!(sent, [serde_json::json!({"method": "admin.profile_save", "params": way})]);
        // Editing something else keeps it.
        assert_eq!(params(&proxied()).socks_address, "proxy.lan:1080");
        assert_eq!((params(&proxied()).via.as_str(), params(&proxied()).socks_user.as_str()), (VIA_SOCKS, "me"));
    }

    fn proxied() -> Profile {
        let (socks_address, socks_user) = ("proxy.lan:1080".into(), "me".into());
        Profile { secret: true, via: VIA_SOCKS.into(), socks_address, socks_user, ..profile() }
    }

    #[test]
    fn the_password_of_the_proxy_is_only_for_this_proxy() {
        let mut section = Section::default();
        let typed = " pass word ";
        section.secrets.insert(password_key("p1", "proxy.lan:1080", "me"), typed.into());
        // The proxy changes before the password is sent.
        for other in [
            Profile { socks_address: "other.lan:1080".into(), ..proxied() },
            Profile { socks_user: "you".into(), ..proxied() },
        ] {
            let (sent, window) = calls(&mut section, &[other], &[]);
            assert!(sent.is_empty() && !window.shows("Use"), "{:?}", window.texts());
        }
        for other in [Profile { socks_user: String::new(), ..proxied() }, Profile { via: "a1".into(), ..proxied() }] {
            let (_, window) = calls(&mut section, &[other], &[]);
            assert!(!window.shows("Password of the proxy"), "{:?}", window.texts());
        }
        let (sent, window) = calls(&mut section, &[proxied()], &["Use"]);
        let expected = serde_json::json!({"method": "admin.socks_password", "params":
            {"profile": "p1", "address": "proxy.lan:1080", "user": "me", "password": typed}});
        assert_eq!(sent, [expected], "with its spaces");
        assert!(!section.has_typed() && !window.shows("pass word"), "{:?}", window.texts());

        section.secrets.insert(password_key("p1", "proxy.lan:1080", "me"), typed.into());
        section.forget(&Context::default());
        assert!(!section.has_typed());
        section.secrets.insert(password_key("p1", "proxy.lan:1080", "me"), typed.into());
        section.asking = Some(Asking::Remove(Box::new(proxied())));
        let mut window = Window::new(vec![account(0)]);
        window.click("Remove", &mut |ui, cx| _ = section.question(ui, cx));
        assert!(!section.has_typed());
    }

    #[test]
    fn a_risky_way_names_the_accounts_and_needs_a_yes() {
        let guards = vec![Guard { id: "a1".into(), name: "Personal".into() }];
        let ask = Some(Ask { key: "k1".into(), guards, plain: true });
        let risky = Profile { secret: true, ask, ..profile() };
        let mut section = Section::default();
        let (sent, window) = calls(&mut section, std::slice::from_ref(&risky), &["Decide…"]);
        assert!(sent.is_empty());
        for text in ["Personal", "without encryption"] {
            assert!(window.shows(text), "{text}: {:?}", window.texts());
        }
        let (sent, _) = calls(&mut section, std::slice::from_ref(&risky), &["Send anyway"]);
        assert_eq!(sent, [serde_json::json!({"method": "admin.allow", "params": {"profile": "p1", "key": "k1"}})]);
        assert_eq!(risks(&I18n::new(Some("en")), &Ask::default()).len(), 1, "an unknown reason is still a question");
    }

    #[test]
    fn only_a_yes_removes_a_profile() {
        let mut section = Section::default();
        let (sent, _) = calls(&mut section, &[profile()], &["Remove", "Cancel"]);
        assert!(sent.is_empty() && section.asking.is_none());
        section.asking = Some(Asking::Remove(Box::new(profile())));
        let mut window = Window::new(vec![account(0)]);
        let mut removed = Vec::new();
        let draw = &mut |ui: &mut Ui, cx: &mut Cx| removed.extend(section.question(ui, cx));
        window.click("Remove", draw);
        assert!(matches!(&removed[..], [Call::AdminRemove { profile }] if profile == "p1"));
    }

    #[test]
    fn everything_fits() {
        let long = "a-very-long-name-".repeat(5);
        let ask =
            Some(Ask { key: "k".into(), guards: vec![Guard { id: "a".into(), name: long.clone() }], plain: true });
        let all = [
            Profile { name: long.clone(), url: format!("https://{long}"), kind: HEADSCALE.into(), ask, ..profile() },
            Profile { id: "p2".into(), problem: long.clone(), proxy: long, secret: true, ..profile() },
            Profile { id: "p3".into(), ..proxied() },
        ];
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut section = Section::default();
            section.secrets.insert("p1".into(), "x".into());
            window.walk(&at, &mut |ui, cx| _ = section.ui(ui, cx, &all, false));
            for kind in [TOKEN, OAUTH, HEADSCALE] {
                section.add();
                let form = &mut section.form.as_mut().unwrap().0;
                (form.kind, form.via) = (kind.into(), VIA_SOCKS.into());
                window.walk(&at, &mut |ui, cx| _ = section.ui(ui, cx, &all, false));
            }
            section.close_form();
            assert!(!section.has_form());
            window.walk(&at, &mut |ui, cx| _ = section.ui(ui, cx, &[], false));
            window.walk(&at, &mut |ui, cx| _ = section.gate(ui, cx, &all[0], false));
        }
    }
}
