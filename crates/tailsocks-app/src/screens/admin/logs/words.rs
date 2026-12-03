//! The words of the logs' API. What is new to us stays as the API says it, but
//! easier to read, as in Android's `AuditText.kt` (c2224f4b).

use tailsocks_backend::protocol::admin_pages::{Event, EventChange};

use super::super::text;
use crate::i18n::I18n;

/// `MACHINE_NAME` becomes "Machine name".
fn readable(code: &str) -> String {
    let words = code.replace('_', " ").to_lowercase();
    let mut letters = words.chars();
    letters.next().map(|first| first.to_uppercase().chain(letters).collect()).unwrap_or_default()
}

/// A word such as `admin-property-machine-name`.
pub fn word(i18n: &I18n, group: &str, code: &str) -> String {
    let id = text::id(group, &code.to_lowercase());
    let is_code = !code.is_empty() && code.chars().all(|c| c.is_ascii_alphanumeric() || c == '_');
    match is_code {
        true if i18n.has(&id) => i18n.t(&id),
        true => readable(code),
        false => code.to_owned(),
    }
}

pub fn event_name(i18n: &I18n, event: &Event) -> String {
    let action = word(i18n, "action", &event.action);
    match word(i18n, "property", &event.property) {
        property if property.is_empty() => format!("{action}: {}", word(i18n, "target", &event.kind)),
        property => format!("{action}: {property}"),
    }
}

/// One change in one line.
pub fn change_line(change: &EventChange) -> String {
    let path = if change.path.is_empty() { String::new() } else { format!("{}: ", change.path) };
    match (change.before.as_str(), change.after.as_str()) {
        (before, "") => format!("− {path}{before}"),
        ("", after) => format!("+ {path}{after}"),
        (before, after) => format!("{path}{before} → {after}"),
    }
}

pub fn flow_kind(i18n: &I18n, kind: &str) -> String {
    word(i18n, "flow", kind)
}

pub fn protocol(number: u32) -> String {
    match number {
        0 => String::new(),
        1 => "ICMP".into(),
        6 => "TCP".into(),
        17 => "UDP".into(),
        58 => "ICMPv6".into(),
        number => number.to_string(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn known_words_have_a_text_and_new_ones_stay() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for (group, all) in [
                ("action", &["LOGIN", "CREATE", "UPDATE", "DELETE", "REVOKE", "APPROVE", "INVITE"][..]),
                ("target", &["TAILNET", "USER", "NODE", "API_KEY", "INVITE", "SHARE", "WEBHOOK_ENDPOINT"]),
                ("actor", &["USER", "NODE", "OAUTH_CLIENT", "AUTOMATED_WORKER"]),
                ("origin", &["ADMIN_CONSOLE", "CONFIG_API", "CONTROL", "IDENTITY_PROVIDER"]),
                ("property", &["ACL", "ACL_TAGS", "ALLOWED_IPS", "DNS_CONFIG", "KEY_EXPIRY", "MACHINE_NAME"]),
                ("flow", &["virtual", "subnet", "exit", "physical"]),
            ] {
                for code in all {
                    assert!(i18n.has(&text::id(group, &code.to_lowercase())), "{language}: {group} {code}");
                }
            }
            assert_eq!(word(&i18n, "action", "A_NEW_ONE"), "A new one");
            assert_eq!(word(&i18n, "action", ""), "");
            assert_eq!(word(&i18n, "action", "no { code }"), "no { code }");
        }
    }

    #[test]
    fn lines() {
        let line = |path: &str, before: &str, after: &str| {
            change_line(&EventChange { path: path.into(), before: before.into(), after: after.into() })
        };
        assert_eq!(line("a", "1", "2"), "a: 1 → 2");
        assert_eq!(line("", "", "2"), "+ 2");
        assert_eq!(line("a", "1", ""), "− a: 1");
    }
}
