//! What the server says about this computer's access, before a save and after
//! it. It is not what TailSocks works out from the text, and neither of them
//! changes the other.

use eframe::egui::Ui;
use tailsocks_backend::protocol::admin_policy::{Note, Policy, Review};
use tailsocks_backend::protocol::admin_policy_reach::{ASK_IP_PORT, ASK_USER};
use tailsocks_backend::protocol::admin_policy_server::{Ask, Reach, Server};
use tailsocks_backend::{Call, Error};

use super::super::loaded::parse;
use super::super::text;
use super::{pick, words};
use crate::backup::file::short;
use crate::design::{Tokens, Tone, parts};
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// Two texts are compared: before a save the current one and the new one, and
/// after it what was expected and what there is now.
#[derive(Clone, Copy, PartialEq)]
enum When {
    Before,
    After,
}

/// Only these are known. Any other one is no answer.
fn result(result: &str) -> (Tone, &'static str) {
    match result {
        "lost" => (Tone::Bad, "lost"),
        "wider" => (Tone::Warn, "wider"),
        "same" => (Tone::Info, "same"),
        "absent" => (Tone::Idle, "absent"),
        _ => (Tone::Unknown, "unknown"),
    }
}

/// The result of all questions. A part that is not known never counts as one
/// that is the same.
fn whole(server: &Server) -> (Tone, &'static str) {
    let known = |ask: &Ask| matches!(result(&ask.result).1, "lost" | "wider" | "same");
    let complete = server.reasons.is_empty() && server.asks.iter().all(known);
    match result(&server.result) {
        lost @ (_, "lost") => lost,
        absent @ (_, "absent") if complete && server.asks.is_empty() => absent,
        found @ (_, "wider" | "same") if complete && !server.asks.is_empty() => found,
        _ => result("unknown"),
    }
}

fn whole_text(i18n: &I18n, when: When, code: &str) -> String {
    let prefix = if when == When::Before { "pserver-before" } else { "pserver-after" };
    words::code(i18n, prefix, code)
}

fn reason(i18n: &I18n, reason: &Note) -> String {
    let words = words::code(i18n, "pserver-why", &reason.code);
    if reason.detail.is_empty() { words } else { format!("{words}: {}", reason.detail) }
}

/// What was asked, as it was sent.
fn question(i18n: &I18n, ask: &Ask) -> String {
    let id = match ask.ask.as_str() {
        ASK_USER => "pserver-ask-user",
        ASK_IP_PORT => "pserver-ask-port",
        _ => return i18n.tf("admin-new-code", &[("code", ask.ask.as_str().into())]),
    };
    // The question about the save has all of it.
    let name = if ask.subject.is_empty() { i18n.t("pserver-nobody") } else { short(&ask.subject, 40) };
    i18n.tf(id, &[("name", name.into())])
}

/// Each thing that only one of the two answers has, as one line.
fn reach(i18n: &I18n, id: &str, reach: &Reach) -> Vec<String> {
    let line = |what: String| i18n.tf(id, &[("what", what.into())]);
    let mut out = Vec::new();
    if !reach.wildcard.is_empty() {
        out.push(line(i18n.tf("pserver-wildcard", &[("ports", reach.wildcard.as_str().into())])));
    }
    for device in &reach.devices {
        let args = [
            ("name", short(&device.name, pick::LONGEST).into()),
            ("ports", device.ports.as_str().into()),
            ("both", device.both.as_str().into()),
        ];
        let id = if device.both.is_empty() { "pserver-device" } else { "pserver-device-both" };
        out.push(line(i18n.tf(id, &args[..if device.both.is_empty() { 2 } else { 3 }])));
    }
    out.extend(reach.words.iter().map(|word| line(i18n.tf("pserver-word", &[("word", word.as_str().into())]))));
    if reach.more > 0 {
        out.push(line(i18n.tf("pserver-more", &[("count", reach.more.into())])));
    }
    out
}

fn draw(ui: &mut Ui, t: &Tokens, cx: &Cx, when: When, server: &Server) {
    let (tone, code) = whole(server);
    parts::status(ui, t, tone, &whole_text(cx.i18n, when, code));
    for why in &server.reasons {
        parts::status(ui, t, Tone::Unknown, &reason(cx.i18n, why));
    }
    let (less, more) = match when {
        When::Before => ("pserver-lost", "pserver-gained"),
        When::After => ("pserver-less", "pserver-extra"),
    };
    for ask in &server.asks {
        let (tone, code) = match result(&ask.result) {
            (_, "absent") => result("unknown"), // it is no answer to a question
            found => found,
        };
        let words = words::code(cx.i18n, "pserver-is", code);
        parts::status(ui, t, tone, &format!("{} · {}: {words}", ask.account, question(cx.i18n, ask)));
        if !ask.error.is_empty() {
            parts::hint(ui, t, &ask.error);
        }
        for (id, found) in [(less, &ask.lost), (more, &ask.gained)] {
            for line in found.iter().flat_map(|found| reach(cx.i18n, id, found)) {
                parts::hint(ui, t, &line);
            }
        }
        if ask.rewritten {
            parts::hint(ui, t, &cx.t("pserver-rewritten"));
        }
    }
    parts::hint(ui, t, &cx.t("pserver-not"));
}

/// A part of the review, next to the local one.
pub fn before(ui: &mut Ui, t: &Tokens, cx: &Cx, review: &Review) {
    parts::title(ui, t, &cx.t("pserver-title"));
    match &review.server {
        Some(server) => draw(ui, t, cx, When::Before, server),
        None => parts::status(ui, t, Tone::Unknown, &cx.t("pserver-not-asked")),
    }
}

/// The check after a save. The question about the save was also about it. It
/// is sent once, and whatever it says, it saves and undoes nothing.
#[derive(Default)]
pub enum After {
    #[default]
    None,
    /// The user was asked about a save of this review.
    Asked(String),
    /// It was saved.
    Wanted(String),
    Waiting(Job),
    Got(Result<Server, Error>),
    /// There was an answer, or there would be, but nothing is certain now.
    Outdated,
}

impl After {
    pub fn saved(&mut self) {
        if let After::Asked(review) = self {
            *self = After::Wanted(std::mem::take(review));
        }
    }

    /// The profile, or how it connects, may be another one now.
    pub fn forget(&mut self) {
        if matches!(self, After::Waiting(_) | After::Got(_)) {
            *self = After::Outdated;
        }
    }

    /// Call it in each frame. Returns whether the profile has to be looked at
    /// again.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, profile: &str) -> bool {
        match self {
            After::Wanted(review) if !text::offline(cx) => {
                let call = Call::AdminPolicyAfter { profile: profile.to_owned(), review: std::mem::take(review) };
                *self = After::Waiting(cx.call(ui, call));
                false
            }
            After::Waiting(job) => {
                let Some(answer) = job.take() else { return false };
                let answer = answer.and_then(parse::<Server>);
                let about_profile = answer.as_ref().err().is_some_and(text::is_about_profile);
                *self = After::Got(answer);
                about_profile
            }
            _ => false,
        }
    }

    /// `base` is the server's version on the page, or `None` while it is read.
    pub fn ui(&self, ui: &mut Ui, t: &Tokens, cx: &Cx, base: Option<&Policy>) {
        if matches!(self, After::None | After::Asked(_)) {
            return;
        }
        parts::card(ui, t, |ui| {
            parts::title(ui, t, &cx.t("pserver-after-title"));
            match (self, base) {
                (After::Got(Err(error)), _) => {
                    parts::status(ui, t, Tone::Unknown, &whole_text(cx.i18n, When::After, "unknown"));
                    text::error(ui, t, cx, error);
                }
                (After::Wanted(_) | After::Waiting(_), _) | (After::Got(_), None) => {
                    parts::waiting(ui, &cx.t("pserver-asking"));
                }
                (After::Got(Ok(server)), Some(base)) if server.rev.is_empty() || server.rev == base.rev => {
                    draw(ui, t, cx, When::After, server);
                }
                _ => parts::status(ui, t, Tone::Unknown, &cx.t("pserver-outdated")),
            }
            parts::hint(ui, t, &cx.t("pserver-after-info"));
        });
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn ask(result: &str) -> Ask {
        Ask { result: result.into(), ask: ASK_USER.into(), ..Ask::default() }
    }

    #[test]
    fn what_is_not_known_never_looks_as_if_nothing_changed() {
        let server = |result: &str, asks: &[&str]| Server {
            result: result.into(),
            asks: asks.iter().map(|result| ask(result)).collect(),
            ..Server::default()
        };
        for (found, code) in [
            (server("same", &["same"]), "same"),
            (server("wider", &["same", "wider"]), "wider"),
            (server("absent", &[]), "absent"),
            (server("lost", &["lost", "unknown"]), "lost"),
            (server("same", &[]), "unknown"),
            (server("same", &["same", "unknown"]), "unknown"),
            (server("same", &["same", "a_new_one"]), "unknown"),
            (server("wider", &["wider", ""]), "unknown"),
            (server("absent", &["same"]), "unknown"),
            (server("a_new_one", &["same"]), "unknown"),
            (Server::default(), "unknown"),
        ] {
            assert_eq!(whole(&found).1, code, "{} with {}", found.result, found.asks.len());
            let reasons = vec![Note { code: "limit".into(), ..Note::default() }];
            let partly = Server { reasons, ..found };
            assert!(["lost", "unknown"].contains(&whole(&partly).1));
        }
        assert_eq!(whole(&Server::default()).0, Tone::Unknown);
    }

    #[test]
    fn every_code_has_a_text() {
        let go = include_str!("../../../../../../go/internal/protocol/adminpolicyserver.go");
        let values = |prefix: &str| -> Vec<&str> {
            let value = |line: &'static str| line.trim().strip_prefix(prefix)?.split_once("= \"")?.1.split('"').next();
            go.lines().filter_map(value).collect()
        };
        let (results, whys) = (values("AdminPolicyServer"), values("AdminPolicyWhy"));
        let warnings = values("AdminWarn");
        assert_eq!((results.len(), whys.len(), warnings.len()), (5, 9, 6));
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for code in &results {
                assert_eq!(result(code).1, *code);
                for prefix in ["pserver-before", "pserver-after"] {
                    assert!(i18n.has(&format!("{prefix}-{code}")), "{language}: {prefix}-{code}");
                }
                let is = format!("pserver-is-{code}");
                assert!(*code == "absent" || i18n.has(&is), "{language}: {is}");
            }
            for why in &whys {
                let id = format!("pserver-why-{}", why.replace('_', "-"));
                assert!(i18n.has(&id), "{language}: {id}");
            }
            for code in &warnings {
                assert!(i18n.has(&text::id("warn", code)), "{language}: {code}");
            }
            assert!(i18n.has("admin-skip-used"), "{language}");
            let new = Note { code: "a_new_one".into(), detail: "WHY".into(), ..Note::default() };
            assert!(reason(&i18n, &new).contains("a_new_one") && reason(&i18n, &new).ends_with(": WHY"));
        }
    }
}
