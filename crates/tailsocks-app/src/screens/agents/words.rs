//! What is said about the tokens and the calls of AI agents.

use tailsocks_backend::protocol::{AgentEvent, AgentToken, Agents};
use tailsocks_backend::{Account, Call};

pub use super::super::managed::words::short;
use super::super::{device, ping};
use super::form::LEVELS;
use crate::design::Tone;
use crate::i18n::I18n;

/// `None` is an older layer, or not known.
pub fn summary(i18n: &I18n, agents: Option<&Agents>, connected: bool) -> (Tone, String) {
    match agents {
        _ if !connected => (Tone::Unknown, i18n.t("agents-unknown")),
        None => (Tone::Unknown, i18n.t("agents-older")),
        Some(agents) if !agents.problem.is_empty() => (Tone::Bad, i18n.t("agents-refused")),
        Some(agents) if !agents.unsaved.is_empty() => (Tone::Bad, i18n.t("agents-unsaved")),
        Some(agents) if !agents.questions.is_empty() => (Tone::Warn, i18n.t("agents-waits")),
        Some(Agents { tokens: 0, .. }) => (Tone::Idle, i18n.t("agents-off")),
        Some(Agents { tokens, .. }) => (Tone::Info, i18n.tf("agents-count", &[("count", (*tokens).into())])),
    }
}

/// A level that only a newer layer knows stays visible as it is.
pub fn level(i18n: &I18n, level: &str) -> String {
    let id = format!("agents-level-{level}");
    if i18n.has(&id) { i18n.t(&id) } else { i18n.tf("agents-level-other", &[("level", short(level).into())]) }
}

pub fn lifetime(i18n: &I18n, seconds: i64) -> String {
    match seconds {
        0 => i18n.t("agents-lifetime-never"),
        _ => i18n.tf("agents-lifetime-days", &[("count", (seconds / (24 * 60 * 60)).into())]),
    }
}

fn account_name(id: &str, accounts: &[Account]) -> Option<String> {
    accounts.iter().find(|account| account.id == id).map(|account| short(&account.name))
}

fn names(i18n: &I18n, ids: &[String], accounts: &[Account]) -> String {
    let name = |id: &String| account_name(id, accounts).unwrap_or_else(|| i18n.t("agents-account-gone"));
    ids.iter().map(name).collect::<Vec<_>>().join(", ")
}

/// The line of a token: what it may do, and until when.
pub fn token(i18n: &I18n, token: &AgentToken) -> (Tone, String) {
    if token.expired {
        return (Tone::Idle, i18n.t("agents-expired"));
    }
    let end = match token.expires {
        0 => i18n.t("agents-until-never"),
        at => {
            let (unit, count) = device::span((at - device::now()).max(0));
            i18n.tf("agents-until", &[("unit", unit.into()), ("count", count.into())])
        }
    };
    (Tone::Plain, format!("{} · {end}", level(i18n, &token.level)))
}

/// The rest, behind the "i". Each text is a paragraph.
pub fn more(i18n: &I18n, token: &AgentToken, accounts: &[Account]) -> Vec<String> {
    let about = match token.accounts.as_slice() {
        [] => i18n.t("agents-for-all"),
        ids => i18n.tf("agents-for", &[("names", names(i18n, ids, accounts).into())]),
    };
    let last = match &token.last_call {
        Some(call) => i18n.tf("agents-last", &[("call", event(i18n, call, accounts).into())]),
        None => i18n.t("agents-last-none"),
    };
    vec![about, i18n.tf("agents-made", &[("ago", ping::ago(i18n, token.created).into())]), last]
}

/// A line of the journal. What is not known stays visible.
pub fn event(i18n: &I18n, event: &AgentEvent, accounts: &[Account]) -> String {
    let id = format!("agents-result-{}", event.result.replace('_', "-"));
    let result = if i18n.has(&id) { i18n.t(&id) } else { short(&event.result) };
    let who = if event.name.is_empty() { i18n.t("agents-who-unknown") } else { short(&event.name) };
    let about = match event.account.as_str() {
        "" => String::new(),
        id => names(i18n, &[id.to_owned()], accounts),
    };
    let count = if event.count > 1 { format!("×{}", event.count) } else { String::new() };
    let parts = [ping::ago(i18n, event.at), who, short(&event.tool), about, result, count];
    parts.into_iter().filter(|part| !part.is_empty()).collect::<Vec<_>>().join(" · ")
}

/// Whether the token is for more accounts then.
fn more_accounts(old: &AgentToken, new: &[String]) -> bool {
    !old.accounts.is_empty() && (new.is_empty() || new.iter().any(|id| !old.accounts.contains(id)))
}

/// Whether it ends later then, in seconds from now. It works again too if it
/// has expired.
fn longer(old: &AgentToken, lifetime: i64) -> bool {
    old.expired || (old.expires != 0 && (lifetime == 0 || device::now() + lifetime > old.expires))
}

/// Lower is less. `None` is a level that only a newer layer knows, so it can
/// do nothing with this one.
fn rank(level: &str) -> Option<usize> {
    LEVELS.iter().position(|known| *known == level)
}

/// Whether the token can do more then, or for longer. The layer checks the
/// same, and refuses it without the user's yes.
pub fn wider(old: &AgentToken, level: Option<&str>, accounts: Option<&[String]>, lifetime: Option<i64>) -> bool {
    let more = level.is_some_and(|new| rank(new) > rank(&old.level));
    more || accounts.is_some_and(|new| more_accounts(old, new)) || lifetime.is_some_and(|new| longer(old, new))
}

/// What a level makes possible. "full" names what no other level allows
/// without a question, above all the ways around a protected exit node.
fn level_gains(level: &str) -> &'static [&'static str] {
    match level {
        "ask" => &["agents-gain-ask"],
        "normal" => &["agents-gain-normal", "agents-gain-risky"],
        "full" => {
            &["agents-gain-full", "agents-gain-exit", "agents-gain-stop", "agents-gain-open", "agents-gain-never"]
        }
        _ => &[],
    }
}

/// What becomes possible with a new token or a change, for its question. It
/// always says something.
pub fn gains(i18n: &I18n, call: &Call, tokens: &[AgentToken], all: &[Account]) -> Vec<String> {
    let for_level = |level: &str| {
        let mut out = vec![i18n.tf("agents-ask-new-level", &[("level", self::level(i18n, level).into())])];
        out.extend(level_gains(level).iter().map(|id| i18n.t(id)));
        out
    };
    if let Call::AgentsCreate { level, accounts, .. } = call {
        let mut out = for_level(level);
        out.push(match accounts.as_slice() {
            [] => i18n.t("agents-for-all"),
            ids => i18n.tf("agents-for", &[("names", names(i18n, ids, all).into())]),
        });
        return out;
    }
    let Call::AgentsChange { id, level, accounts, lifetime, .. } = call else { return Vec::new() };
    // Without it, the question has no yes, see `Section::question`.
    let Some(old) = tokens.iter().find(|token| token.id == *id) else { return Vec::new() };
    let mut out = Vec::new();
    if let Some(new) = level.as_deref().filter(|new| rank(new) > rank(&old.level)) {
        out.extend(for_level(new));
    }
    match accounts {
        Some(new) if !more_accounts(old, new) => {}
        Some(new) if new.is_empty() => out.push(i18n.t("agents-ask-all")),
        Some(new) => {
            let added: Vec<_> = new.iter().filter(|id| !old.accounts.contains(id)).cloned().collect();
            out.push(i18n.tf("agents-ask-accounts", &[("names", names(i18n, &added, all).into())]));
        }
        None => {}
    }
    if let Some(new) = lifetime.filter(|new| longer(old, *new)) {
        out.push(i18n.tf("agents-ask-longer", &[("lifetime", self::lifetime(i18n, new).into())]));
    }
    match level.as_deref() {
        None => out.push(i18n.tf("agents-ask-level", &[("level", self::level(i18n, &old.level).into())])),
        // More accounts together with a lower level.
        Some(new) if rank(new) <= rank(&old.level) => out.extend(for_level(new)),
        Some(_) => {}
    }
    // The question must also say what the level means for what is new.
    if level.is_none() {
        out.extend(level_gains(&old.level).iter().map(|id| i18n.t(id)));
    }
    out
}
