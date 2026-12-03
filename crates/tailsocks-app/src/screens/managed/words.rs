//! What is said about managing this computer. The names of devices come from
//! the tailnet, so they are only short texts.

use tailsocks_backend::Account;
use tailsocks_backend::protocol::{Managed, ManagedChange, ManagedDevice, ManagedEnded, ManagedEvent, ManagedRights};

use super::super::{device, ping};
use crate::design::Tone;
use crate::i18n::I18n;

/// Its setting, to which everything else leads.
pub const TITLE: &str = "managed-on";

/// One short line, whatever the text is.
pub fn short(text: &str) -> String {
    const MOST: usize = 40;
    let mut out: String = text.chars().take(MOST).map(|c| if c.is_control() { ' ' } else { c }).collect();
    if text.chars().nth(MOST).is_some() {
        out.push('…');
    }
    out
}

/// Something of it is on, paired, active or wrong. A state that only a newer
/// layer knows counts too.
pub fn in_use(m: &Managed) -> bool {
    let wrong = !m.problem.is_empty() || !m.unsaved.is_empty() || !m.change_lost.is_empty();
    m.on || m.change.is_some()
        || m.paired > 0
        || m.code
        || wrong
        || !m.notices.is_empty()
        || m.state != "off"
        || m.elevate_asks > 0
}

/// Only the layer says what is open, and an old answer says nothing. `None` is
/// an older layer.
pub fn summary(i18n: &I18n, account: &Account, connected: bool) -> (Tone, String) {
    let Some(m) = account.managed.as_ref().filter(|_| connected) else {
        return (Tone::Unknown, i18n.t("managed-state-unknown"));
    };
    let closed = account.prefs.as_ref().is_some_and(|prefs| prefs.shields_up);
    let (tone, id) = match (m.on, m.state.as_str()) {
        (false, "off") if !m.problem.is_empty() => (Tone::Bad, "managed-state-off-unsaved"),
        (false, "off") if !m.unsaved.is_empty() => (Tone::Bad, "managed-state-unsaved"),
        (false, "off") => (Tone::Idle, "managed-state-off"),
        (true, "open") if closed => (Tone::Info, "managed-state-no-incoming"),
        (true, "open") => (Tone::Warn, "managed-state-open"),
        (true, "waiting") => (Tone::Info, "managed-state-waiting"),
        (true, "starting") => (Tone::Busy, "managed-state-starting"),
        (true, "failed") => (Tone::Bad, "managed-state-failed"),
        _ => (Tone::Unknown, "managed-state-unknown"),
    };
    (tone, i18n.t(id))
}

/// What nobody may miss: its tone, its title, its text and a reason. `None`
/// only if nothing of it is there.
pub fn warning(i18n: &I18n, account: &Account) -> Option<(Tone, [String; 3])> {
    let m = account.managed.as_ref().filter(|m| in_use(m))?;
    let count = |id: &str, count: u32| i18n.tf(id, &[("count", count.into())]);
    let (tone, state) = summary(i18n, account, true);
    let not_undone =
        m.change.as_ref().map(|change| problem(i18n, &change.problem_code, &change.problem)).unwrap_or_default();
    let reasons = [&m.problem, &m.unsaved, &m.change_lost, &not_undone];
    let reason: Vec<_> = reasons.into_iter().filter(|text| !text.is_empty()).cloned().collect();
    let tone = match tone {
        _ if !reason.is_empty() => Tone::Bad,
        Tone::Unknown => tone,
        _ if !m.notices.is_empty() || m.code || m.change.is_some() || m.elevate_asks > 0 => Tone::Warn,
        _ => Tone::Info,
    };
    let title = match m.paired {
        0 => i18n.t("managed-title"),
        paired => count("managed-from", paired),
    };
    let news = m.notices.first().map(|last| event(i18n, last));
    // The seconds are only right on its page.
    let open = m.change.as_ref().map(|open| {
        let [who, values, _] = change(i18n, account, open);
        format!("{}\n{who} · {values}", i18n.t("managed-change-open"))
    });
    let text = [Some(state), open, news].into_iter().flatten().collect::<Vec<_>>().join("\n");
    Some((tone, [title, text, reason.join("\n")]))
}

/// An unknown class is not called one of the others.
pub fn class(i18n: &I18n, class: &str) -> String {
    i18n.t(match class {
        "owner" => "remote-owner",
        "guest" => "remote-guest",
        _ => "remote-class-unknown",
    })
}

fn operations(i18n: &I18n, all: &[String]) -> String {
    all.iter().map(|op| named(i18n, "can", op)).collect::<Vec<_>>().join(", ")
}

/// What each class may do now, as the layer says it.
pub fn rights(i18n: &I18n, all: &ManagedRights) -> [String; 2] {
    let line = |id: &str, all: &[String]| i18n.tf(id, &[("all", operations(i18n, all).into())]);
    [line("managed-rights-owner", &all.owner), line("managed-rights-guest", &all.guest)]
}

/// Its class and how long it stays paired.
pub fn device(i18n: &I18n, d: &ManagedDevice) -> String {
    let left = match d.left {
        ..0 => i18n.t("managed-until-removed"),
        left => {
            let (unit, count) = device::span(left);
            i18n.tf("managed-left", &[("unit", unit.into()), ("count", count.into())])
        }
    };
    format!("{} · {left}", class(i18n, &d.class))
}

/// The rest, behind the "i". Each text is a paragraph.
pub fn device_more(i18n: &I18n, d: &ManagedDevice, all: &ManagedRights) -> Vec<String> {
    let ago = |id: &str, at: i64| i18n.tf(id, &[("ago", ping::ago(i18n, at).into())]);
    let [owner, guest] = rights(i18n, all);
    let mut out: Vec<_> = match d.class.as_str() {
        "owner" => vec![owner],
        "guest" => vec![guest],
        _ => vec![],
    };
    out.push(ago("managed-paired-at", d.created));
    if d.last_used > 0 {
        out.push(ago("managed-used-at", d.last_used));
    }
    out.extend([short(&d.login), short(&d.node)].into_iter().filter(|text| !text.is_empty()));
    out
}

/// The length that a guest asks for. 0 is until its pairing ends.
pub fn elevate_length(i18n: &I18n, seconds: i64) -> String {
    match seconds {
        ..1 => i18n.t("managed-elevate-until-pairing"),
        seconds => {
            let (unit, count) = device::span(seconds);
            i18n.tf("managed-elevate-for", &[("unit", unit.into()), ("count", count.into())])
        }
    }
}

/// How long a guest still has the rights.
pub fn elevated_left(i18n: &I18n, seconds: i64) -> String {
    let (unit, count) = device::span(seconds);
    i18n.tf("managed-elevated-left", &[("unit", unit.into()), ("count", count.into())])
}

/// How a code has ended. `None` if the user has ended it.
pub fn ended(i18n: &I18n, ended: &ManagedEnded) -> Option<(Tone, String)> {
    let args = [("name", short(&ended.name).into()), ("class", class(i18n, &ended.class).into())];
    Some(match ended.result.as_str() {
        "paired" => (Tone::Good, i18n.tf("managed-ended-paired", &args)),
        "locked" => (Tone::Bad, i18n.tf("managed-ended-locked", &args)),
        "expired" => (Tone::Idle, i18n.t("managed-ended-expired")),
        "cancelled" => return None,
        _ => (Tone::Unknown, i18n.t("managed-ended-other")),
    })
}

/// The words of something that has a name in the protocol. What is not known
/// stays visible.
fn named(i18n: &I18n, kind: &str, name: &str) -> String {
    let id = format!("managed-{kind}-{}", name.replace(['.', '_'], "-"));
    if !name.is_empty() && i18n.has(&id) { i18n.t(&id) } else { short(name) }
}

/// A line of the journal without its time.
pub fn event(i18n: &I18n, e: &ManagedEvent) -> String {
    let what = named(i18n, "event", &e.op);
    let (why, about) = match e.op.as_str() {
        // The name of a device, so it is never a reason.
        "exit_node" if e.detail.is_empty() => (i18n.t("managed-none-exit"), String::new()),
        "exit_node" => (short(&e.detail), String::new()),
        "setting" => {
            let (key, text) = e.detail.split_once('=').unwrap_or((&e.detail, ""));
            (named(i18n, "key", key), plain(i18n, text))
        }
        "action" => (named(i18n, "action", &e.detail), String::new()),
        // Its detail is the length, in seconds.
        "elevate_asked" | "elevated" => match e.detail.parse::<i64>() {
            Ok(seconds) => (elevate_length(i18n, seconds), String::new()),
            Err(_) => (short(&e.detail), String::new()),
        },
        // What is there now, if it is known. Here a name may have any text.
        "confirmed" | "kept" if e.detail.contains('=') => {
            let (key, text) = e.detail.split_once('=').unwrap_or_default();
            let none = key == "exit_node" && text.is_empty();
            (named(i18n, "key", key), if none { i18n.t("managed-none-exit") } else { plain(i18n, text) })
        }
        // What has become of a change has its key, and maybe a reason.
        "confirmed" | "kept" | "taken" | "gone" | "reverted" | "not_reverted" => {
            let (why, key) = e.detail.split_once(": ").unwrap_or(("", &e.detail));
            (named(i18n, "key", key), named(i18n, "why", why))
        }
        _ => {
            let (why, about) = e.detail.split_once(": ").unwrap_or((&e.detail, ""));
            (named(i18n, "why", why), short(about))
        }
    };
    let failed = if ["exit_node", "setting", "action"].contains(&e.op.as_str()) && !e.ok {
        i18n.t("managed-event-unsure")
    } else {
        String::new()
    };
    let count = if e.count > 1 { format!("×{}", e.count) } else { String::new() };
    let parts = [short(if e.name.is_empty() { &e.node } else { &e.name }), what, why, about, failed, count];
    parts.into_iter().filter(|part| !part.is_empty()).collect::<Vec<_>>().join(" · ")
}

/// A value of a setting. An empty one is a list without networks.
fn plain(i18n: &I18n, value: &str) -> String {
    match value {
        "true" => i18n.t("managed-value-on"),
        "false" => i18n.t("managed-value-off"),
        "" => i18n.t("managed-value-none"),
        text => short(text),
    }
}

/// A value of [`ManagedChange`].
fn value(i18n: &I18n, account: &Account, key: &str, value: &str) -> String {
    match value {
        _ if key != "exit_node" => plain(i18n, value),
        "" => i18n.t("managed-none-exit"),
        auto if auto.starts_with("auto:") => i18n.t("managed-value-auto"),
        id => match account.peers.iter().find(|node| node.id == id && !node.name.is_empty()) {
            Some(node) => short(node.name.split('.').next().unwrap_or_default()),
            None => short(id),
        },
    }
}

/// Who has changed what, the values, and what happens to it.
pub fn change(i18n: &I18n, account: &Account, change: &ManagedChange) -> [String; 3] {
    let name = short(if change.name.is_empty() { &change.node } else { &change.name });
    let who = format!("{name} ({}): {}", class(i18n, &change.class), named(i18n, "key", &change.key));
    let value = |text: &str| value(i18n, account, &change.key, text);
    let next = match change.left {
        _ if change.waits => i18n.t("managed-change-waits"),
        _ if !change.problem.is_empty() => i18n.t("managed-change-again"),
        ..1 => i18n.t("managed-change-undoing"),
        left => i18n.tf("managed-change-left", &[("seconds", left.into())]),
    };
    [who, format!("{} → {}", value(&change.old), value(&change.new)), next]
}

/// The same with when it was.
pub fn line(i18n: &I18n, e: &ManagedEvent) -> String {
    format!("{} · {}", ping::ago(i18n, e.time), event(i18n, e))
}

/// The layer's words retain details such as an underlying error.
pub fn problem(i18n: &crate::i18n::I18n, code: &str, text: &str) -> String {
    let id = format!("managed-reason-{code}");
    if !text.is_empty() && !code.is_empty() && i18n.has(&id) {
        format!("{}\n{text}", i18n.t(&id))
    } else {
        text.to_owned()
    }
}

#[cfg(test)]
mod reason_tests {
    use super::*;
    #[test]
    fn managed_reason_codes_have_translations_and_unknown_falls_back() {
        let source = include_str!("../../../../../go/internal/protocol/managed_reasons.go");
        let codes: Vec<_> = source
            .lines()
            .filter_map(|line| line.trim().strip_prefix("ManagedReason")?.split_once("= \"")?.1.split('\"').next())
            .collect();
        assert_eq!(codes.len(), 17);
        for lang in ["en", "ru", "ja", "ko", "zh-CN", "zh-TW"] {
            let i18n = crate::i18n::I18n::new(Some(lang));
            for code in &codes {
                let id = format!("managed-reason-{code}");
                assert!(i18n.has(&id), "{lang}: {code}");
                let translated = i18n.t(&id);
                assert!(!translated.is_empty());
                assert_eq!(problem(&i18n, code, "layer details"), format!("{translated}\nlayer details"));
                let failure: crate::errors::Failure = tailsocks_backend::Error {
                    code: "failed".into(),
                    message: "layer details".into(),
                    reason_code: (*code).into(),
                }
                .into();
                assert_eq!(failure.reason(&i18n), format!("{translated}\nlayer details"));
            }
            assert_eq!(problem(&i18n, "future", "layer text"), "layer text");
            let failure: crate::errors::Failure = tailsocks_backend::Error {
                code: "failed".into(),
                message: "layer text".into(),
                reason_code: "future".into(),
            }
            .into();
            assert_eq!(failure.reason(&i18n), "layer text");
        }
    }
}
