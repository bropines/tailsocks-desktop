//! What sending a key does, for the question before it, and how it ended.

use fluent_bundle::FluentValue;
use tailsocks_backend::protocol::{TvPlan, TvStatus};

use super::fields::Kind;
use crate::design::Tone;
use crate::i18n::I18n;

/// All that the plan says, and what the key allows. Of the key only its kind
/// is known here.
pub fn question(i18n: &I18n, plan: &TvPlan, kind: Kind) -> Vec<(Tone, String)> {
    let text = |text: &str| -> FluentValue<'static> { text.to_owned().into() };
    let list = |all: &[String]| text(&all.join(", "));
    let mut out = vec![(Tone::Warn, i18n.tf("tv-plan-receiver", &[("id", text(&plan.id))]))];
    let mut add = |tone, text| out.push((tone, text));
    if !plan.addresses.is_empty() {
        add(Tone::Plain, i18n.tf("tv-plan-lan", &[("addresses", list(&plan.addresses))]));
    }
    if !plan.relays.is_empty() {
        let id = if plan.addresses.is_empty() { "tv-plan-relay" } else { "tv-plan-relay-after" };
        add(Tone::Plain, i18n.tf(id, &[("relays", list(&plan.relays))]));
        add(Tone::Warn, i18n.t("tv-plan-sees"));
        if plan.insecure {
            add(Tone::Bad, i18n.t("tv-plan-insecure"));
        }
        if plan.proxy.is_empty() {
            add(Tone::Plain, i18n.t("tv-plan-no-proxy"));
        } else {
            add(Tone::Plain, i18n.tf("tv-plan-proxy", &[("proxy", text(&plan.proxy))]));
        }
    }
    add(Tone::Warn, i18n.t("tv-plan-outside"));
    if !plan.protected.is_empty() {
        add(Tone::Bad, i18n.tf("tv-plan-protected", &[("names", list(&plan.protected))]));
    }
    add(Tone::Warn, i18n.t(kind.id()));
    if plan.server.is_empty() {
        add(Tone::Plain, i18n.t("tv-plan-no-server"));
    } else {
        add(Tone::Plain, i18n.tf("tv-plan-server", &[("server", text(&plan.server))]));
    }
    if !plan.name.is_empty() {
        add(Tone::Plain, i18n.tf("tv-plan-name", &[("name", text(&plan.name))]));
    }
    add(Tone::Plain, i18n.t("tv-plan-once"));
    out
}

/// What to do if it is not known what became of the key.
pub const UNKNOWN: [&str; 2] = ["tv-unknown-do", "tv-unknown-revoke"];

/// What became of the key, and why. Only an outcome that is known can be good,
/// and only with its state.
pub fn end(i18n: &I18n, status: &TvStatus) -> (Tone, String, String) {
    let (tone, title) = match (status.outcome.as_str(), status.state.as_str()) {
        ("accepted", "confirmed") => (Tone::Good, "tv-accepted"),
        ("refused", state) if state != "confirmed" => (Tone::Bad, "tv-refused"),
        ("not_sent", state) if state != "confirmed" => (Tone::Info, "tv-not-sent"),
        _ => (Tone::Unknown, "tv-unknown"),
    };
    let mut why = Vec::new();
    let id = format!("tv-end-{}", status.state.replace('_', "-"));
    // The others say what has become of the key.
    let fits = tone != Tone::Unknown || matches!(status.state.as_str(), "lost" | "no_answer");
    if fits && i18n.has(&id) {
        why.push(i18n.t(&id));
    }
    if tone == Tone::Unknown {
        why.extend(UNKNOWN.map(|id| i18n.t(id)));
    }
    if status.changed {
        why.push(i18n.t("tv-changed"));
    }
    if !status.problem.is_empty() {
        why.push(status.problem.clone());
    }
    (tone, i18n.t(title), why.join("\n"))
}

#[cfg(test)]
mod tests {
    use super::*;

    const KINDS: [Kind; 4] = [Kind::Tailscale, Kind::Client, Kind::Headscale, Kind::Other];

    fn plan() -> TvPlan {
        let all = |all: &[&str]| all.iter().map(|s| (*s).to_owned()).collect();
        TvPlan {
            token: "token".into(),
            id: "K7Q2M".into(),
            addresses: all(&["192.168.1.50:51234", "10.0.0.2:51234"]),
            relays: all(&["derp.lan (192.0.2.1)"]),
            insecure: true,
            proxy: "http://proxy.lan:3128".into(),
            server: "http://headscale.lan:8080".into(),
            name: "laptop".into(),
            protected: all(&["Home", "Work"]),
        }
    }

    #[test]
    fn the_question_says_everything() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for kind in KINDS {
                let all = question(&i18n, &plan(), kind);
                let text = all.iter().map(|(_, text)| text.as_str()).collect::<Vec<_>>().join("\n");
                for part in [
                    "K7Q2M",
                    "192.168.1.50:51234, 10.0.0.2:51234",
                    "derp.lan (192.0.2.1)",
                    "http://proxy.lan:3128",
                    "http://headscale.lan:8080",
                    "laptop",
                ] {
                    assert!(text.contains(part), "{language}: no {part:?} in {text}");
                }
                assert!(!text.contains("token"), "{language}");
                let bad = |part: &str| all.iter().any(|(tone, text)| *tone == Tone::Bad && text.contains(part));
                assert!(bad("Home, Work") && bad(&i18n.t("tv-plan-insecure")), "{language}: {all:?}");
                for id in ["tv-plan-outside", "tv-plan-sees", kind.id()] {
                    assert!(all.contains(&(Tone::Warn, i18n.t(id))), "{language}: no {id}");
                }
            }
        }
    }

    /// What goes around everything is said without a kill switch too.
    #[test]
    fn a_question_only_about_the_local_network() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let lan = TvPlan { id: "K7Q2M".into(), addresses: vec!["10.0.0.2:51234".into()], ..TvPlan::default() };
            let all = question(&i18n, &lan, Kind::Tailscale);
            assert!(all.contains(&(Tone::Warn, i18n.t("tv-plan-outside"))), "{language}");
            assert!(all.contains(&(Tone::Plain, i18n.t("tv-plan-no-server"))), "{language}");
            for id in ["tv-plan-sees", "tv-plan-no-proxy", "tv-plan-insecure"] {
                assert!(!all.iter().any(|(_, text)| *text == i18n.t(id)), "{language}: {id}");
            }
            let relay = TvPlan { relays: vec!["derp.lan".into()], ..TvPlan::default() };
            let all = question(&i18n, &relay, Kind::Tailscale);
            assert!(all.contains(&(Tone::Plain, i18n.t("tv-plan-no-proxy"))), "{language}: {all:?}");
        }
    }

    /// Never "done" without the TV's own answer.
    #[test]
    fn only_a_yes_of_the_tv_is_good() {
        let states = [
            "confirmed",
            "rejected",
            "expired",
            "cancelled",
            "lost",
            "taken",
            "unsupported",
            "closed",
            "unreachable",
            "wrong_network",
            "relay_unavailable",
            "no_answer",
            "invalid_payload",
            "stopped",
            "new",
        ];
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for state in states {
                for outcome in ["accepted", "refused", "not_sent", "unknown", "new"] {
                    let status = TvStatus { state: state.into(), outcome: outcome.into(), ..TvStatus::default() };
                    let (tone, title, why) = end(&i18n, &status);
                    let good = (state, outcome) == ("confirmed", "accepted");
                    assert_eq!(tone == Tone::Good, good, "{state} {outcome}");
                    assert_eq!(title == i18n.t("tv-accepted"), good, "{state} {outcome}");
                    assert_eq!(why.contains(&i18n.t("tv-end-confirmed")), good, "{state} {outcome}");
                    let unknown = title == i18n.t("tv-unknown");
                    assert_eq!(why.contains(&i18n.t("tv-unknown-do")), unknown, "{state} {outcome}");
                    assert!(state == "new" || !why.is_empty() || unknown, "{language}: {state} {outcome}");
                    let deleted = why.contains(&i18n.t("tv-end-expired"));
                    assert!(!(unknown && deleted), "{language}: {state} {outcome} says both");
                }
                assert_eq!(i18n.has(&format!("tv-end-{}", state.replace('_', "-"))), state != "new", "{state}");
            }
            let status =
                TvStatus { state: "lost".into(), outcome: "unknown".into(), changed: true, ..TvStatus::default() };
            let (_, _, why) = end(&i18n, &TvStatus { problem: "the reason".into(), ..status });
            assert!(why.contains(&i18n.t("tv-changed")) && why.ends_with("the reason"), "{why}");
        }
    }
}
