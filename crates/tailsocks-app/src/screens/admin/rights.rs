//! What the OAuth client of a profile may do, as far as that is known. It is
//! only read after a click, and it blocks nothing: the server decides. The
//! areas are those of Android's `Capabilities.kt` (a9dae8cc).

use eframe::egui::Ui;
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::{OAUTH, Profile};
use tailsocks_backend::protocol::admin_scopes::Rights;

use super::super::device::now;
use super::super::settings::rows::{self, Words};
use super::asked::Asked;
use super::{text, without_checks};
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

#[derive(Default)]
pub struct Section {
    /// The profile as it was when it was asked about.
    open: Option<Box<Profile>>,
    answer: Asked<Rights>,
}

/// The name of what a scope is for. A new one is shown as it is.
pub fn scope(i18n: &I18n, scope: &str) -> String {
    let id = format!("arights-scope-{}", scope.replace([':', '_'], "-"));
    if i18n.has(&id) { i18n.t(&id) } else { scope.to_owned() }
}

/// Anything that is not known here is "unknown".
fn access(access: &str) -> (Tone, &'static str) {
    match access {
        "none" => (Tone::Idle, "arights-none"),
        "read" => (Tone::Plain, "arights-read"),
        "write" => (Tone::Plain, "arights-write"),
        "read_more" => (Tone::Unknown, "arights-read-more"),
        _ => (Tone::Unknown, "arights-unknown"),
    }
}

/// It needs a secret, and a way that was agreed to.
fn can_ask(profile: &Profile) -> bool {
    profile.kind == OAUTH && profile.secret && profile.ask.is_none() && profile.problem.is_empty()
}

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile) {
        let asked = self.open.as_ref().filter(|open| open.id == profile.id);
        if asked.is_some_and(|open| **open != without_checks(profile)) {
            *self = Section::default(); // it can be another client now
        }
        if !can_ask(profile) {
            return;
        }
        let is_open = self.open.as_ref().is_some_and(|open| open.id == profile.id);
        let title = if is_open { "arights-close" } else { "arights-title" };
        let blocked = rows::offline(cx).filter(|_| !is_open);
        let words = Words::new(cx, title, &["arights-info"]).blocked(blocked);
        if rows::group(ui, cx, "", false, |group| group.link(words.row()).clicked()) {
            let open = (!is_open).then(|| Box::new(without_checks(profile)));
            *self = Section { open, ..Section::default() };
            ui.ctx().request_repaint();
            return;
        }
        if is_open {
            self.answer(ui, cx, profile);
        }
    }

    fn answer(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile) {
        let t = Tokens::new(cx.theme);
        self.answer.update();
        if self.answer.is_new() {
            self.answer.ask(ui, cx, Call::AdminRights { profile: profile.id.clone() });
        }
        if self.answer.is_busy() {
            parts::waiting(ui, &cx.t("admin-loading"));
        }
        if self.answer.has_failed() {
            parts::status(ui, &t, Tone::Unknown, &cx.t("arights-not-known"));
        }
        self.answer.show_error(ui, &t, cx);
        let Some(rights) = &self.answer.data else { return };
        let ago = text::ago(cx.i18n, rights.at, now());
        parts::hint(ui, &t, &cx.i18n.tf("arights-at", &[("ago", ago.into())]));
        if !rights.why.is_empty() || rights.areas.is_empty() {
            parts::status(ui, &t, Tone::Unknown, &cx.t("arights-not-known"));
            let why = format!("arights-why-{}", rights.why.replace('_', "-"));
            if cx.i18n.has(&why) {
                parts::hint(ui, &t, &cx.t(&why));
            }
        }
        rows::group(ui, cx, "", false, |group| {
            for right in &rights.areas {
                let (tone, id) = access(&right.access);
                group.fact(Row::new(&scope(cx.i18n, &right.scope)).state(tone, &cx.t(id)).info(&right.scope));
            }
            for (id, tone, all) in
                [("arights-other", Tone::Unknown, &rights.other), ("admin-tags", Tone::Plain, &rights.tags)]
            {
                if !all.is_empty() {
                    group.fact(Row::new(&cx.t(id)).state(tone, &all.join(", ")));
                }
            }
        });
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::Error;
    use tailsocks_backend::protocol::admin::{Ask, HEADSCALE, TOKEN};
    use tailsocks_backend::protocol::admin_scopes::{ALL, SCOPES};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn profile() -> Profile {
        Profile { id: "p1".into(), kind: OAUTH.into(), secret: true, ..Profile::default() }
    }

    fn run(section: &mut Section, profile: &Profile, window: &mut Window, clicks: &[&str]) {
        let mut draw = |ui: &mut Ui, cx: &mut Cx| section.ui(ui, cx, profile);
        window.settle(&mut draw);
        for click in clicks {
            window.click(click, &mut draw);
        }
    }

    fn window(answers: Vec<Result<Value, Error>>) -> Window {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 900.0);
        *window.fake.answers.lock().unwrap() = answers;
        window
    }

    const OPEN: &str = "What this client may do";

    #[test]
    fn it_is_only_read_after_a_click_and_only_for_a_client_that_can_be_used() {
        let areas = json!([{"scope": "dns", "access": "write"}, {"scope": "users", "access": "none"},
            {"scope": "services", "access": "unknown"}, {"scope": "a_new_one", "access": "a new one"}]);
        let mut usual = window(vec![Ok(json!({"at": now(), "areas": areas, "other": ["x:read"], "tags": ["tag:ci"]}))]);
        let mut section = Section::default();
        run(&mut section, &profile(), &mut usual, &[]);
        assert!(usual.fake.calls.lock().unwrap().is_empty());
        run(&mut section, &profile(), &mut usual, &[OPEN]);
        let calls: Vec<_> = usual.fake.calls.lock().unwrap().iter().map(|c| to_value(c).unwrap()).collect();
        assert_eq!(calls, [json!({"method": "admin.rights", "params": {"profile": "p1"}})]);
        for text in ["DNS", "Read and change", "Nothing", "a_new_one", "x:read", "tag:ci"] {
            assert!(usual.shows(text), "{text}: {:?}", usual.texts());
        }
        assert_eq!(usual.texts().iter().filter(|text| **text == "Not known").count(), 2, "{:?}", usual.texts());

        for unusable in [
            Profile { kind: TOKEN.into(), ..profile() },
            Profile { kind: HEADSCALE.into(), ..profile() },
            Profile { secret: false, ..profile() },
            Profile { ask: Some(Ask::default()), ..profile() },
            Profile { problem: "no account".into(), ..profile() },
        ] {
            let mut window = window(vec![]);
            run(&mut Section::default(), &unusable, &mut window, &[]);
            assert!(window.texts().is_empty(), "{unusable:?}");
        }
    }

    #[test]
    fn what_is_not_known_never_looks_like_no_rights() {
        let failed = Error { reason_code: String::new(), code: "admin_forbidden".into(), message: "status 403".into() };
        for (answer, text) in [
            (Err(failed), "status 403"),
            (Ok(json!({"at": now(), "why": "no_scopes"})), "didn't list any"),
            (Ok(json!({"at": now(), "why": "no_id"})), "Enter its ID"),
            (Ok(json!({"at": now(), "why": "a new one"})), "aren't known"),
            (Ok(json!({"at": now()})), "aren't known"),
        ] {
            let mut window = window(vec![answer]);
            run(&mut Section::default(), &profile(), &mut window, &[OPEN]);
            assert!(window.shows(text) && window.shows("aren't known"), "{text}: {:?}", window.texts());
            assert!(!window.shows("Nothing"), "{text}");
            assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "{text}: it is not asked again by itself");
        }
    }

    #[test]
    fn it_is_only_about_the_profile_that_was_asked() {
        let answer = json!({"at": now(), "areas": [{"scope": "dns", "access": "write"}]});
        for other in [
            Profile { client_id: "kOTHER".into(), ..profile() },
            Profile { tailnet: "other.example".into(), ..profile() },
            Profile { secret: false, ..profile() },
        ] {
            let mut window = window(vec![Ok(answer.clone())]);
            let mut section = Section::default();
            run(&mut section, &profile(), &mut window, &[OPEN]);
            assert!(window.shows("DNS"));
            run(&mut section, &other, &mut window, &[]);
            assert!(!window.shows("DNS"), "{other:?}");
            run(&mut section, &profile(), &mut window, &[]);
            assert!(!window.shows("DNS"), "it does not come back");
        }
        // Checks in the background change nothing about the client.
        let mut window = window(vec![Ok(answer)]);
        let mut section = Section::default();
        run(&mut section, &profile(), &mut window, &[OPEN]);
        run(&mut section, &Profile { checks: Some(Default::default()), ..profile() }, &mut window, &[]);
        assert!(window.shows("DNS"));
    }

    #[test]
    fn everything_fits() {
        let scopes = ["devices:posture_attributes", "federated_keys", "networking_settings", "logs:configuration"];
        let levels = ["none", "read", "write", "read_more"];
        let areas: Vec<_> = scopes.iter().zip(levels).map(|(s, a)| json!({"scope": s, "access": a})).collect();
        let long = vec!["a_very_long_scope_name:read"; 20];
        let known = json!({"at": now(), "areas": areas, "other": long, "tags": long});
        for answer in [known, json!({"at": now(), "why": "no_scopes"}), json!({"at": now(), "why": "no_id"})] {
            for (at, mut window) in Window::all(&[account(0)]) {
                *window.fake.answers.lock().unwrap() = vec![Ok(answer.clone())];
                let mut section = Section { open: Some(Box::new(profile())), ..Section::default() };
                window.walk(&at, &mut |ui, cx| section.ui(ui, cx, &profile()));
            }
        }
    }

    /// The same list as in the layer.
    #[test]
    fn every_scope_has_a_name() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for name in SCOPES.map(|(name, _)| name).into_iter().chain([ALL]) {
                assert_ne!(scope(&i18n, name), name, "{language}");
            }
        }
        assert_eq!(scope(&I18n::new(Some("en")), "a_new:one"), "a_new:one");
    }
}
