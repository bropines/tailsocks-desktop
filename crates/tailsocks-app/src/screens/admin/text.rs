//! Words for what the layer says with a code, and for times.

use eframe::egui::{Label, Ui};
use tailsocks_backend::protocol::admin::{Planned, Warning};
use tailsocks_backend::{Error, Link};

use super::super::device::span;
use crate::design::parts;
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::Cx;

/// The ID of the message for a code, such as `admin-do-device-delete`.
pub fn id(group: &str, code: &str) -> String {
    format!("admin-{group}-{}", code.replace(['.', '_'], "-"))
}

/// The text for a code. A new one is shown as it is, and never left out.
pub fn known(i18n: &I18n, group: &str, code: &str) -> String {
    let id = id(group, code);
    if i18n.has(&id) { i18n.t(&id) } else { i18n.tf("admin-new-code", &[("code", code.into())]) }
}

pub fn warning(i18n: &I18n, warning: &Warning) -> String {
    let id = id("warn", &warning.code);
    if !i18n.has(&id) {
        return known(i18n, "warn", &warning.code);
    }
    let args = [("account", warning.account.as_str().into()), ("count", i64::from(warning.count).into())];
    i18n.tf(&id, &args)
}

/// What becomes of a target, such as its tags or its name, before and after.
pub fn difference(i18n: &I18n, action: &str, planned: &Planned) -> String {
    if planned.before.is_empty() && planned.after.is_empty() {
        return String::new();
    }
    let list = |all: &[String]| match all {
        [] => i18n.t("admin-nothing"),
        _ => all.iter().map(|v| value(i18n, action, v)).collect::<Vec<_>>().join(", "),
    };
    format!("{} → {}", list(&planned.before), list(&planned.after))
}

/// A value of a setting, or an event of a webhook. Others are names, which
/// stay as they are.
pub fn value(i18n: &I18n, action: &str, value: &str) -> String {
    let group = match action.split_once('.') {
        Some(("dns" | "setting", _)) => match value {
            "true" => return i18n.t("tnet-on"),
            "false" => return i18n.t("tnet-off"),
            "?" => return i18n.t("admin-unknown"),
            _ if action == "setting.set" => "option",
            _ => return value.to_owned(),
        },
        Some(("webhook", _)) => "event",
        Some(("invite", _)) => "role",
        _ => return value.to_owned(),
    };
    let id = id(group, value);
    if i18n.has(&id) { i18n.t(&id) } else { value.to_owned() }
}

/// The name of a target. A setting's is the one of the API, and the whole
/// tailnet needs none.
pub fn target(i18n: &I18n, action: &str, name: &str) -> String {
    let id = id("setting", name);
    match action {
        "setting.set" if i18n.has(&id) => i18n.t(&id),
        _ if action.starts_with("dns.") && name == "tailnet" => String::new(),
        _ => name.to_owned(),
    }
}

/// How long ago something was.
pub fn ago(i18n: &I18n, at: i64, now: i64) -> String {
    let (unit, count) = span((now - at).max(0));
    i18n.tf("admin-ago", &[("unit", unit.into()), ("count", count.into())])
}

/// A name for a title, which would have too many lines otherwise. All of it
/// must also be somewhere else.
pub fn short(name: &str) -> String {
    const MOST: usize = 50;
    match name.char_indices().nth(MOST) {
        Some((end, _)) => format!("{}…", &name[..end]),
        None => name.to_owned(),
    }
}

/// How long something is, such as "5 min".
pub fn span_text(i18n: &I18n, seconds: i64) -> String {
    let (unit, count) = span(seconds);
    i18n.tf("apages-span", &[("unit", unit.into()), ("count", count.into())])
}

/// When a key ends, or that it has ended.
pub fn expiry(i18n: &I18n, at: i64, now: i64) -> (Tone, String) {
    const SOON: i64 = 7 * 86400;
    if at <= now {
        return (Tone::Warn, i18n.t("admin-expired"));
    }
    let (unit, count) = span(at - now);
    let tone = if at - now <= SOON { Tone::Warn } else { Tone::Plain };
    (tone, i18n.tf("admin-expires", &[("unit", unit.into()), ("count", count.into())]))
}

/// An error with its meaning, and the words of who reported it.
pub fn error(ui: &mut Ui, t: &Tokens, cx: &Cx, error: &Error) {
    let id = id("error", error.code.strip_prefix("admin_").unwrap_or(&error.code));
    if cx.i18n.has(&id) {
        parts::notice(ui, t, Tone::Bad, &cx.t(&id), |ui| ui.add(Label::new(&error.message).wrap()));
    } else {
        let failure = Failure::from(error.clone());
        parts::notice(ui, t, Tone::Bad, &cx.t("admin-failed"), |ui| failure.show(ui, cx));
    }
}

/// The profile itself has to be looked at again after such an error.
pub fn is_about_profile(error: &Error) -> bool {
    ["admin_ask", "admin_no_secret", "admin_changed", "admin_read_only", "wrong_state", "not_found"]
        .contains(&error.code.as_str())
}

pub fn offline(cx: &Cx) -> bool {
    cx.view.link != Link::Connected
}

#[cfg(test)]
mod tests {
    use super::*;

    /// The values of the constants in Go whose names begin with `prefix`.
    fn codes(prefix: &str) -> Vec<&'static str> {
        let go = concat!(
            include_str!("../../../../../go/internal/protocol/admin.go"),
            include_str!("../../../../../go/internal/protocol/admintailnet.go"),
            include_str!("../../../../../go/internal/protocol/adminpages.go"),
            include_str!("../../../../../go/internal/protocol/adminaccess.go"),
            include_str!("../../../../../go/internal/protocol/adminchecks.go"),
            include_str!("../../../../../go/internal/protocol/adminscopes.go"),
            include_str!("../../../../../go/internal/protocol/adminserver.go"),
        );
        let value = |line: &'static str| line.trim().strip_prefix(prefix)?.split_once("= \"")?.1.split('"').next();
        go.lines().filter_map(value).collect()
    }

    #[test]
    fn every_code_has_a_text() {
        let groups = [
            ("warn", "AdminWarn", 43),
            ("skip", "AdminSkip", 9),
            ("error", "CodeAdmin", 17),
            ("wait", "AdminWait", 11),
            ("part", "AdminPart", 5),
            ("unsure", "AdminUnsure", 9),
            ("flow", "AdminFlow", 4),
            ("stop", "AdminStop", 4),
        ];
        let actions = [
            ("do", "AdminDevice", 15),
            ("do", "AdminUser", 7),
            ("do", "AdminKey", 2),
            ("do", "AdminDNS", 5),
            ("do", "AdminSetting", 1),
            ("do", "AdminWebhook", 5),
            ("do", "AdminService", 6),
            ("do", "AdminInvite", 3),
            ("do", "AdminShare", 3),
            ("do", "AdminPosture", 4),
            ("do", "AdminClient", 1),
            ("do", "AdminServerKey", 2),
        ];
        let effects = actions.map(|(_, prefix, count)| ("effect", prefix, count));
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for (group, prefix, count) in groups.into_iter().chain(actions).chain(effects) {
                let all = codes(prefix);
                assert_eq!(all.len(), count, "{prefix}: {all:?}");
                for code in all {
                    let id = id(group, code.strip_prefix("admin_").unwrap_or(code));
                    assert!(i18n.has(&id), "{language}: {id}");
                }
            }
            for result in ["done", "failed", "unknown", "not_sent"] {
                assert!(i18n.has(&id("result", result)), "{language}: {result}");
            }
            assert!(known(&i18n, "warn", "a_new_one").contains("a_new_one"));
            let new = Warning { code: "a_new_one".into(), ..Warning::default() };
            assert!(warning(&i18n, &new).contains("a_new_one"), "it is never hidden");
            let home = Warning { code: "this_device".into(), account: "Home".into(), count: 0 };
            assert!(warning(&i18n, &home).contains("Home"));
        }
    }

    #[test]
    fn says_what_changes_and_when_something_ends() {
        let i18n = I18n::new(Some("en"));
        let planned = |before: &[&str], after: &[&str]| {
            let list = |all: &[&str]| all.iter().map(|s| (*s).to_owned()).collect();
            difference(
                &i18n,
                "device.set_tags",
                &Planned { before: list(before), after: list(after), ..Planned::default() },
            )
        };
        assert_eq!(planned(&[], &[]), "");
        assert_eq!(planned(&["tag:a", "tag:b"], &[]), "tag:a, tag:b → nothing");
        assert_eq!(planned(&["a"], &["b"]), "a → b");
        let unknown = Planned { before: vec!["?".into()], after: vec!["false".into()], ..Planned::default() };
        assert_eq!(difference(&i18n, "dns.magic", &unknown), "Not known → off");
        assert_eq!(difference(&i18n, "user.rename", &unknown), "? → false", "these are names");
        assert_eq!(target(&i18n, "dns.magic", "tailnet"), "");
        assert_eq!(target(&i18n, "device.rename", "tailnet"), "tailnet");
        assert_eq!(expiry(&i18n, 100, 100).0, Tone::Warn);
        assert_eq!(expiry(&i18n, 8 * 86400, 100), (Tone::Plain, "expires in 7 d".into()));
        assert_eq!(expiry(&i18n, 7 * 86400, 0).0, Tone::Warn);
        assert_eq!(ago(&i18n, 200, 100), "1 min ago", "the clocks differ");
        assert_eq!((short("имя"), short(&"я".repeat(51))), ("имя".into(), format!("{}…", "я".repeat(50))));
    }
}
