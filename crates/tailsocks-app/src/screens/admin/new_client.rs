//! The form for a new OAuth client, like Android's `CreateOAuthClientDialog`
//! (`CreateKeyDialogs.kt`, a9dae8cc). The layer checks what is chosen. The
//! question then has each scope and tag as they will be sent, and only the
//! dialog of `change.rs` has the secret.

use std::collections::BTreeMap;

use eframe::egui::{TextEdit, Ui};
use tailsocks_backend::protocol::admin::Change;
use tailsocks_backend::protocol::admin_scopes::{ALL, CREATE, NewClient, READ, SCOPES};

use super::super::settings::rows::{self, Words};
use super::lists::{At, tags};
use super::rights;
use super::tag_list::Picker;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
enum Level {
    #[default]
    Off,
    Read,
    Write,
}

/// Whoever can change these needs tags, see `checkNewClient` in the layer.
const NEED_TAGS: [&str; 3] = [ALL, "devices:core", "auth_keys"];

#[derive(Default)]
pub struct Form {
    description: String,
    /// Without one, it is off.
    levels: BTreeMap<&'static str, Level>,
    tags: String,
    tag_list: Picker,
}

/// What the question says about a scope or a tag that will be sent.
pub fn line(i18n: &I18n, sent: &str) -> String {
    if sent.starts_with("tag:") {
        return i18n.tf("aclient-tag", &[("name", sent.into())]);
    }
    let (scope, access) = match sent.strip_suffix(READ) {
        Some(scope) => (scope, "arights-read"),
        None => (sent, "arights-write"),
    };
    let args = [("name", rights::scope(i18n, scope).into()), ("access", i18n.t(access).into()), ("scope", sent.into())];
    i18n.tf("aclient-right", &args)
}

impl Form {
    fn level(&self, scope: &str) -> Level {
        self.levels.get(scope).copied().unwrap_or_default()
    }

    fn scopes(&self) -> Vec<String> {
        let all = std::iter::once(ALL).chain(SCOPES.map(|(scope, _)| scope));
        let scope = |scope: &str| match self.level(scope) {
            Level::Off => None,
            Level::Read => Some(format!("{scope}{READ}")),
            Level::Write => Some(scope.to_owned()),
        };
        all.filter_map(scope).collect()
    }

    /// What is missing, as a message.
    fn missing(&self) -> Option<&'static str> {
        let needs_tags = NEED_TAGS.iter().any(|scope| self.level(scope) == Level::Write);
        match () {
            _ if self.description.trim().is_empty() => Some("aclient-needs-description"),
            _ if self.scopes().is_empty() => Some("aclient-needs-scope"),
            _ if needs_tags && tags(&self.tags).is_empty() => Some("aclient-needs-tags"),
            _ => None,
        }
    }

    /// Returns a change to ask about.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, at: &At) -> Option<Change> {
        parts::status(ui, &Tokens::new(cx.theme), Tone::Info, &cx.t("aclient-forever"));
        rows::group(ui, cx, "aclient-title", false, |group| {
            let words = Words::new(cx, "admin-description", &["admin-description-info"]);
            group.custom(words.row(), rows::FIELD, |ui| {
                rows::field(ui, cx, "admin-description", TextEdit::singleline(&mut self.description));
            });
            let words = Words::new(cx, "admin-tags", &["admin-tags-info", "aclient-tags-info"]);
            group.custom(words.row(), rows::FIELD, |ui| {
                rows::field(ui, cx, "admin-tags", TextEdit::singleline(&mut self.tags).hint_text("tag:server"));
            });
        });
        if at.blocked(cx).is_none()
            && let Some(new) = self.tag_list.ui(ui, cx, &at.profile.id, "client", &self.tags)
        {
            self.tags = new;
        }
        rows::group(ui, cx, "aclient-scopes", false, |group| {
            let levels = [(Level::Off, "aclient-off"), (Level::Read, "aclient-read"), (Level::Write, "aclient-write")];
            let levels = levels.map(|(level, id)| (level, cx.t(id)));
            for (scope, read_only) in std::iter::once((ALL, false)).chain(SCOPES) {
                let levels = if read_only { &levels[..2] } else { &levels[..] };
                let title = rights::scope(cx.i18n, scope);
                if let Some(level) = group.choice(Row::new(&title).info(scope), &self.level(scope), levels) {
                    self.levels.insert(scope, level);
                }
            }
        });
        let missing = self.missing();
        let clicked = rows::group(ui, cx, "", false, |group| {
            let line = missing.map(|id| cx.t(id)).unwrap_or_default();
            let words = Words::new(cx, "admin-look", &[]).line(line).blocked(at.blocked(cx));
            let can = missing.is_none() && at.blocked(cx).is_none();
            group.button_if(can, words.row(), &cx.t("admin-ask-change")).clicked()
        });
        clicked.then(|| {
            let client = NewClient {
                description: self.description.trim().to_owned(),
                scopes: self.scopes(),
                tags: tags(&self.tags),
            };
            Change { client: Some(client), ..at.change(CREATE, "") }
        })
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};
    use tailsocks_backend::protocol::admin::{Listed, Profile};

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn form(description: &str, tags: &str, levels: &[(&'static str, Level)]) -> Form {
        let (description, tags) = (description.into(), tags.into());
        Form { description, tags, levels: levels.iter().copied().collect(), ..Form::default() }
    }

    fn run(form: &mut Form, writable: bool) -> (Vec<serde_json::Value>, Window) {
        let profile = Profile { id: "p1".into(), writable, ..Profile::default() };
        let about = Listed::default();
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(700.0, 2200.0);
        let mut changes = Vec::new();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let at = At { profile: &profile, about: &about };
            changes.extend(form.ui(ui, cx, &at).map(|change| to_value(change).unwrap()));
        };
        window.settle(&mut draw);
        if window.texts().contains(&"Look…") {
            window.click("Look…", &mut draw);
        }
        (changes, window)
    }

    #[test]
    fn nothing_is_asked_before_everything_is_there() {
        use Level::{Read, Write};
        for (mut form, text) in [
            (form("", "", &[("dns", Read)]), "Enter a description"),
            (form("ci", "", &[]), "Choose at least one right"),
            (form("ci", "", &[("dns", Level::Off)]), "Choose at least one right"),
            (form("ci", " , ", &[("auth_keys", Write)]), "needs tags"),
            (form("ci", "", &[("devices:core", Write)]), "needs tags"),
            (form("ci", "", &[(ALL, Write)]), "needs tags"),
        ] {
            let (changes, window) = run(&mut form, true);
            assert!(changes.is_empty() && window.shows(text), "{text}: {:?}", window.texts());
        }
        let (changes, window) = run(&mut form("ci", "", &[("dns", Read)]), false);
        assert!(changes.is_empty() && window.shows("The profile is read-only"), "{:?}", window.texts());
    }

    #[test]
    fn the_change_has_exactly_what_was_chosen() {
        use Level::{Off, Read, Write};
        let levels = [("users", Off), ("auth_keys", Write), ("logs:configuration", Read), (ALL, Read)];
        let (changes, window) = run(&mut form(" ci ", "ci", &levels), true);
        let client = json!({"description": "ci", "scopes": ["all:read", "auth_keys", "logs:configuration:read"],
            "tags": ["ci"]});
        assert_eq!(changes, [json!({"profile": "p1", "action": "client.create", "client": client})]);
        assert!(window.shows("never expires") && window.fake.calls.lock().unwrap().is_empty());
        let (changes, _) = run(&mut form("ci", "", &[("dns", Write)]), true);
        assert_eq!(changes[0]["client"], json!({"description": "ci", "scopes": ["dns"]}));
        assert!(Form::default().scopes().is_empty(), "nothing is chosen at first");
    }

    #[test]
    fn each_scope_and_tag_is_named() {
        let i18n = I18n::new(Some("en"));
        assert_eq!(line(&i18n, "dns:read"), "DNS: Read (dns:read)");
        assert_eq!(line(&i18n, "auth_keys"), "Auth keys: Read and change (auth_keys)");
        assert_eq!(line(&i18n, "all"), "Everything: Read and change (all)");
        assert_eq!(line(&i18n, "tag:ci"), "Tag: tag:ci");
        assert!(line(&i18n, "a_new_one").contains("Read and change (a_new_one)"));
    }

    #[test]
    fn everything_fits() {
        let profile = Profile { id: "p1".into(), writable: true, ..Profile::default() };
        let about = Listed::default();
        for (at, mut window) in Window::all(&[account(0)]) {
            let mut form = form("ci", "", &[(ALL, Level::Write)]);
            window.walk(&at, &mut |ui, cx| _ = form.ui(ui, cx, &At { profile: &profile, about: &about }));
        }
    }
}
