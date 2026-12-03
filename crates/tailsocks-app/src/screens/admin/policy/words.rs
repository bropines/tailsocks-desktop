//! Words for the codes about the policy. See `go/internal/policy` and
//! `go/internal/protocol/adminpolicy.go`.

use tailsocks_backend::protocol::admin_policy::{Changed, Issue, Note, Way};
use tailsocks_backend::protocol::admin_policy_model::RELAYS;

use crate::design::Tone;
use crate::i18n::I18n;

/// The ID of the message for a code, such as `policy-risk-ssh-root`.
#[cfg(test)]
fn id(group: &str, code: &str) -> String {
    format!("policy-{group}-{}", code.replace('_', "-"))
}

/// The text for a code. A new one is shown as it is, and never left out.
pub fn known(i18n: &I18n, group: &str, code: &str) -> String {
    self::code(i18n, &format!("policy-{group}"), code)
}

/// The same for messages that begin with `prefix`.
pub fn code(i18n: &I18n, prefix: &str, code: &str) -> String {
    let id = format!("{prefix}-{}", code.replace('_', "-"));
    if i18n.has(&id) { i18n.t(&id) } else { i18n.tf("admin-new-code", &[("code", code.into())]) }
}

/// The name of a field. In a grant for peer relays, the sides are something
/// else than in other rules.
pub fn field(i18n: &I18n, section: &str, key: &str) -> String {
    let relays = format!("prelay-field-{key}");
    if section == RELAYS && i18n.has(&relays) { i18n.t(&relays) } else { code(i18n, "prules-field", key) }
}

fn at_line(i18n: &I18n, line: i64, words: String) -> String {
    if line > 0 { i18n.tf("policy-at-line", &[("line", line.into()), ("text", words.into())]) } else { words }
}

fn with(words: String, detail: &str) -> String {
    if detail.is_empty() { words } else { format!("{words}: {detail}") }
}

pub fn note(i18n: &I18n, group: &str, note: &Note) -> String {
    at_line(i18n, note.line, with(known(i18n, group, &note.code), &note.detail))
}

pub fn issue(i18n: &I18n, issue: &Issue) -> String {
    at_line(i18n, issue.line, with(known(i18n, "issue", &issue.kind), &issue.text))
}

pub fn level(level: &str) -> Tone {
    match level {
        "error" => Tone::Bad,
        "info" => Tone::Info,
        _ => Tone::Warn,
    }
}

pub fn change(i18n: &I18n, change: &Changed) -> String {
    let name = if change.name.is_empty() { String::new() } else { format!(" · {}", change.name) };
    let words = format!("{}{name}: {}", change.section, known(i18n, "change", &change.kind));
    at_line(i18n, change.line, words)
}

/// The code of an outcome. One that is not known here is never "stays".
fn outcome(outcome: &str) -> (Tone, &'static str) {
    match outcome {
        "stays" => (Tone::Good, "stays"),
        "lost" => (Tone::Bad, "lost"),
        "closed" => (Tone::Idle, "closed"),
        _ => (Tone::Unknown, "unknown"),
    }
}

/// The same for all ways together.
pub fn lockout(outcome: &str) -> (Tone, &'static str) {
    match outcome {
        "stays" => (Tone::Good, "policy-all-stays"),
        "lost" => (Tone::Bad, "policy-all-lost"),
        "absent" => (Tone::Idle, "policy-all-absent"),
        _ => (Tone::Unknown, "policy-all-unknown"),
    }
}

pub fn way(i18n: &I18n, way: &Way) -> (Tone, String) {
    let (tone, code) = outcome(&way.outcome);
    let what = with(known(i18n, "way", &way.kind), &way.target);
    (tone, format!("{} · {what}: {}", way.account, known(i18n, "outcome", code)))
}

/// What the server's own check said. Anything else counts as not checked.
pub fn check(result: &str) -> (Tone, &'static str) {
    match result {
        "ok" => (Tone::Good, "policy-check-ok"),
        "refused" => (Tone::Bad, "policy-check-refused"),
        "none" => (Tone::Warn, "policy-check-none"),
        _ => (Tone::Unknown, "policy-check-failed"),
    }
}

#[cfg(test)]
pub mod tests {
    use super::super::super::text;
    use super::*;

    /// The values of the constants of this type.
    pub fn codes(go: &'static str, kind: &str) -> Vec<&'static str> {
        let kind = format!(" {kind} = \"");
        let value = |line: &'static str| line.split_once(&kind)?.1.split('"').next();
        go.lines().filter_map(value).filter(|code| !code.is_empty()).collect()
    }

    /// Those of the constants whose names begin with `prefix`.
    fn named(prefix: &str) -> Vec<&'static str> {
        let go = include_str!("../../../../../../go/internal/protocol/adminpolicy.go");
        let value = |line: &'static str| line.trim().strip_prefix(prefix)?.split_once("= \"")?.1.split('"').next();
        go.lines().filter_map(value).collect()
    }

    macro_rules! go {
        ($file:literal, $kind:literal) => {
            codes(include_str!(concat!("../../../../../../go/internal/policy/", $file)), $kind)
        };
    }

    #[test]
    fn every_code_has_a_text() {
        let mut reasons = go!("access.go", "ReasonCode");
        reasons.extend(["account", "server_version"]); // of go/internal/admin
        let mut lint = go!("lint.go", "LintCode");
        lint.extend(go!("selectors.go", "Problem"));
        let outcomes = ["stays", "lost", "unknown", "closed"];
        let groups = [
            ("why", reasons, 40),
            ("lint", lint, 31),
            ("risk", go!("risk.go", "RiskKind"), 21),
            ("issue", go!("parse.go", "IssueKind"), 14),
            ("change", go!("diff.go", "ChangeKind"), 4),
            ("way", go!("lockout.go", "WayKind"), 5),
            ("outcome", outcomes.to_vec(), 4),
            ("locked", named("AdminPolicyLocked"), 4),
            ("place", vec!["tailscale", "elsewhere", "database", "file", "unknown"], 5),
        ];
        assert_eq!(go!("lockout.go", "Outcome"), outcomes[..3]);
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for (group, all, least) in &groups {
                assert!(all.len() >= *least, "{group}: {}: {all:?}", all.len());
                for code in all {
                    assert!(i18n.has(&id(group, code)), "{language}: {}", id(group, code));
                }
                assert!(known(&i18n, group, "a_new_one").contains("a_new_one"), "it is never hidden");
            }
            let aspects = include_str!("../../../../../../go/internal/policy/access.go");
            let aspects = aspects.split_once("return []Aspect{").unwrap().1.split_once("\n\t}").unwrap().0;
            let aspects: Vec<&str> = aspects.lines().filter_map(|line| line.trim().split('"').nth(1)).collect();
            assert_eq!(aspects.len(), 7, "{aspects:?}");
            for code in aspects {
                assert!(i18n.has(&format!("whocan-not-{}", code.replace('_', "-"))), "{language}: {code}");
            }
            let results = named("AdminPolicyCheck");
            assert_eq!(results.len(), 4, "{results:?}");
            for result in results {
                assert_eq!(check(result).1, format!("policy-check-{result}"));
                assert!(i18n.has(check(result).1), "{language}: {result}");
            }
            let warnings = named("AdminWarnPolicy");
            assert_eq!(warnings.len(), 6, "{warnings:?}");
            for code in warnings {
                assert!(i18n.has(&text::id("warn", code)), "{language}: {code}");
            }
            let paths = include_str!("../../../../../../go/internal/protocol/adminpolicypaths.go");
            let value = |line: &'static str| line.trim().strip_prefix("AdminWarn")?.split('"').nth(1);
            let paths: Vec<&str> = paths.lines().filter_map(value).collect();
            assert_eq!(paths.len(), 2, "{paths:?}");
            for code in paths {
                assert!(i18n.has(&text::id("warn", code)), "{language}: {code}");
            }
            for id in ["admin-do-policy-save", "admin-effect-policy-save", "admin-skip-newer"] {
                assert!(i18n.has(id), "{language}: {id}");
            }
        }
    }

    #[test]
    fn what_is_not_known_is_never_good() {
        for new in ["", "a_new_one", "unknown"] {
            assert_eq!((outcome(new).0, lockout(new).0), (Tone::Unknown, Tone::Unknown), "{new}");
            assert_eq!(check(new).0, Tone::Unknown, "{new}");
        }
        assert_eq!((level("error"), level("a_new_one")), (Tone::Bad, Tone::Warn));
    }

    #[test]
    fn says_the_place_and_the_details() {
        let i18n = I18n::new(Some("en"));
        let mut one = Note { code: "bad_address".into(), detail: "10.x".into(), line: 7, ..Note::default() };
        let words = note(&i18n, "lint", &one);
        assert!(words.starts_with("Line 7") && words.ends_with(": 10.x"), "{words}");
        one.line = 0;
        assert!(!note(&i18n, "lint", &one).contains("Line"));
        let port = Way { account: "Home".into(), kind: "port".into(), target: "22".into(), ..Way::default() };
        let (tone, words) = way(&i18n, &port);
        assert!(tone == Tone::Unknown && words.starts_with("Home") && words.contains(": 22: "), "{words}");
    }
}
