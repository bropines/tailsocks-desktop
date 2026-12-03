//! The settings of a tailnet, each changed alone.

use eframe::egui::Ui;
use tailsocks_backend::protocol::admin::{Change, HEADSCALE, Profile};
use tailsocks_backend::protocol::admin_tailnet::Settings;

use super::super::super::settings::rows::{self, Words};
use super::super::lists::At;
use super::super::loaded::Loaded;
use super::super::text;
use crate::design::parts::{self, Group};
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

const DAYS: &str = "devicesKeyDurationDays";
const LINK: &str = "aclsExternalLink";

/// The values of each setting. One without any is a switch. These are the same
/// as in `go/internal/admin/settings.go`.
const ALL: [(&str, &[&str]); 11] = [
    ("devicesApprovalOn", &[]),
    ("usersApprovalOn", &[]),
    (DAYS, &["1", "7", "14", "30", "60", "90", "180"]),
    ("usersRoleAllowedToJoinExternalTailnets", &["none", "admin", "member"]),
    ("devicesAutoUpdatesOn", &[]),
    ("routeSelection", &["active-passive-failover", "regional-routing", "regional-routing-failover"]),
    ("postureIdentityCollectionOn", &[]),
    ("networkFlowLoggingOn", &[]),
    ("httpsEnabled", &[]),
    ("aclsExternallyManagedOn", &[]),
    (LINK, &[]),
];

#[derive(Default)]
pub struct Screen {
    pub list: Loaded<Settings>,
    link: Option<String>,
}

impl Screen {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        let t = Tokens::new(cx.theme);
        *again |= self.list.update(ui, cx, &profile.id);
        self.list.status(ui, &t, cx, |_| {});
        let data = self.list.data.as_ref()?;
        let at = At { profile, about: &data.list };
        if profile.kind == HEADSCALE {
            parts::hint(ui, &t, &cx.t("tnet-headscale-settings"));
        }
        let mut change = None;
        rows::group(ui, cx, "", false, |group| {
            for (name, values) in ALL {
                let value = data.settings.iter().find(|s| s.name == name).map(|s| s.value.as_str());
                // Headscale has no others, so they are not unknown.
                if value.is_some() || profile.kind != HEADSCALE {
                    change = row(group, cx, &at, (name, values, value), &mut self.link).or(change.take());
                }
            }
        });
        change
    }
}

fn row(
    group: &mut Group,
    cx: &Cx,
    at: &At,
    (name, values, value): (&str, &[&str], Option<&str>),
    link: &mut Option<String>,
) -> Option<Change> {
    const ACTION: &str = "setting.set";
    let title = text::id("setting", name);
    let words = || Words::new(cx, &title, &[format!("{title}-info").as_str()]);
    let Some(value) = value else {
        group.fact(words().state(Tone::Unknown, cx.t("admin-unknown")).row());
        return None;
    };
    if !at.knows(ACTION) {
        group.fact(words().line(text::value(cx.i18n, ACTION, value)).row());
        return None;
    }
    if name == LINK {
        return at.text(group, cx, (&title, &format!("{title}-info"), ACTION), (link, value), name);
    }
    let words = words().blocked(at.blocked(cx));
    let new = if values.is_empty() {
        rows::switch(group, &words, Some(value == "true")).map(|on| on.to_string())
    } else {
        let mut all: Vec<_> = values.iter().map(|v| ((*v).to_owned(), text::value(cx.i18n, ACTION, v))).collect();
        if !values.contains(&value) {
            all.insert(0, (value.to_owned(), text::value(cx.i18n, ACTION, value)));
        }
        group.choice(words.row(), &value.to_owned(), &all)
    };
    new.map(|value| Change { value, ..at.change(ACTION, name) })
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::testing::{about, run};
    use super::*;
    use crate::i18n::I18n;

    fn shown(actions: &[&str], settings: Value, clicks: &[&str]) -> (Vec<Value>, String) {
        let mut screen = Screen::default();
        let answer = json!({"list": about(actions), "settings": settings});
        let headscale = actions.is_empty();
        let (changes, window) = run(answer, true, clicks, &mut |ui, cx, profile| {
            let kind = if headscale { HEADSCALE.into() } else { String::new() };
            screen.ui(ui, cx, &Profile { kind, ..profile.clone() }, &mut false)
        });
        (changes, window.texts().join("\n"))
    }

    #[test]
    fn a_switch_asks_about_its_setting() {
        let (changes, texts) =
            shown(&["setting.set"], json!([{"name": "devicesApprovalOn", "value": "true"}]), &["Approve new devices"]);
        let want =
            json!({"profile": "p1", "action": "setting.set", "targets": ["devicesApprovalOn"], "value": "false"});
        assert_eq!(changes, [want]);
        assert_eq!(texts.matches("Not known").count(), ALL.len() - 1, "{texts}");
    }

    #[test]
    fn an_unknown_setting_cannot_be_switched() {
        let (changes, _) = shown(&["setting.set"], json!([]), &[]);
        assert!(changes.is_empty());
    }

    #[test]
    fn a_headscale_shows_only_what_it_says() {
        let (_, texts) = shown(&[], json!([{"name": "aclsExternallyManagedOn", "value": "false"}]), &[]);
        assert!(texts.contains("off") && !texts.contains("Not known") && !texts.contains("Approve new devices"));
        assert!(texts.contains("configuration file"), "{texts}");
    }

    #[test]
    fn every_setting_and_value_is_the_same_as_in_the_layer() {
        let go = include_str!("../../../../../../go/internal/admin/settings.go");
        for (name, values) in ALL {
            assert!(go.contains(&format!("\"{name}\"")), "{name}");
            for language in ["en", "ru"] {
                let (i18n, id) = (I18n::new(Some(language)), text::id("setting", name));
                assert!(i18n.has(&id) && i18n.has(&format!("{id}-info")), "{language}: {id}");
                for value in values.iter().filter(|_| name != DAYS) {
                    assert!(go.contains(&format!("\"{value}\"")), "{value}");
                    assert_ne!(text::value(&i18n, "setting.set", value), *value, "{language}");
                }
            }
        }
    }
}
