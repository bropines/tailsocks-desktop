//! What a start does, for the question before it, and what a state means.

use fluent_bundle::FluentValue;
use tailsocks_backend::protocol::{TailcatPlan, TailcatTunnel};

use crate::design::Tone;
use crate::i18n::I18n;

/// All that the plan says. Names from outside are only drawn as text.
pub fn texts(i18n: &I18n, plan: &TailcatPlan) -> Vec<(Tone, String)> {
    let list = |all: &[String]| -> FluentValue<'static> { all.join(", ").into() };
    let mut out = Vec::new();
    let mut add = |tone, text| out.push((tone, text));
    for forward in &plan.forwards {
        let args = [("from", forward.from.clone().into()), ("to", forward.to.clone().into())];
        add(Tone::Plain, i18n.tf(if forward.udp { "tailcat-plan-forward-udp" } else { "tailcat-plan-forward" }, &args));
    }
    if !plan.forwards.is_empty() {
        add(Tone::Warn, i18n.t("tailcat-plan-users"));
    }
    if !plan.socks.is_empty() {
        add(Tone::Plain, i18n.tf("tailcat-plan-socks", &[("address", plan.socks.clone().into())]));
    }
    if !plan.targets.is_empty() {
        add(Tone::Warn, i18n.tf("tailcat-plan-targets", &[("targets", list(&plan.targets))]));
    }
    if !plan.udp_targets.is_empty() {
        add(Tone::Warn, i18n.tf("tailcat-plan-udp-targets", &[("targets", list(&plan.udp_targets))]));
    }
    if plan.kind == "server" {
        add(if is_listed(&plan.access) { Tone::Plain } else { Tone::Bad }, who(i18n, &plan.access, plan.keys));
    }
    add(Tone::Warn, i18n.t("tailcat-plan-outside"));
    if !plan.protected.is_empty() {
        add(Tone::Bad, i18n.tf("tailcat-plan-protected", &[("names", list(&plan.protected))]));
    }
    if !plan.site.is_empty() {
        add(Tone::Plain, i18n.tf("tailcat-plan-site", &[("site", plan.site.clone().into())]));
    }
    if !plan.relays.is_empty() {
        add(Tone::Plain, i18n.tf("tailcat-plan-relay", &[("relays", list(&plan.relays))]));
    }
    add(Tone::Plain, i18n.t("tailcat-plan-sees"));
    if plan.insecure {
        add(Tone::Bad, i18n.t("tailcat-plan-insecure"));
    }
    if !plan.proxy.is_empty() {
        add(Tone::Plain, i18n.tf("tailcat-plan-proxy", &[("proxy", plan.proxy.clone().into())]));
    }
    out
}

/// Everything else is "anyone", also what is not known.
pub fn is_listed(access: &str) -> bool {
    access == "listed"
}

/// Who may use a server.
pub fn who(i18n: &I18n, access: &str, keys: u32) -> String {
    if is_listed(access) {
        i18n.tf("tailcat-who-listed", &[("count", keys.into())])
    } else {
        i18n.t("tailcat-who-anyone")
    }
}

/// One short line. Without the layer, and for a state of a newer layer, it is
/// not known.
pub fn state(i18n: &I18n, tunnel: &TailcatTunnel, connected: bool) -> (Tone, String) {
    if !connected {
        return (Tone::Unknown, i18n.t("tailcat-state-offline"));
    }
    let latency = [("ms", tunnel.latency_ms.into())];
    match (tunnel.state.as_str(), tunnel.path.as_str()) {
        ("stopped", _) => (Tone::Idle, i18n.t("tailcat-state-stopped")),
        ("starting", _) if tunnel.problem.is_empty() => (Tone::Busy, i18n.t("tailcat-state-starting")),
        ("starting", _) => (Tone::Unknown, i18n.t("tailcat-state-silent")),
        ("connected", "direct") => (Tone::Good, i18n.tf("tailcat-state-direct", &latency)),
        ("connected", "relay") => (Tone::Good, i18n.tf("tailcat-state-relay", &latency)),
        ("connected", _) => (Tone::Good, i18n.t("tailcat-state-connected")),
        // Whether it has reached the relay is only known with a connection.
        ("serving", _) if tunnel.served == 0 => (Tone::Info, i18n.t("tailcat-state-no-client")),
        ("serving", _) if tunnel.clients > 0 => {
            let args = [("count", tunnel.active.into()), ("clients", tunnel.clients.into())];
            (Tone::Good, i18n.tf("cat-state-clients", &args))
        }
        // Either there are none now, or it is not known how many.
        ("serving", _) => (Tone::Good, i18n.tf("tailcat-state-serving", &[("count", tunnel.active.into())])),
        ("no_answer", _) => (Tone::Warn, i18n.t("tailcat-state-no-answer")),
        ("waiting", _) => (Tone::Warn, i18n.t("tailcat-state-waiting")),
        ("ask", _) => (Tone::Warn, i18n.t("tailcat-state-ask")),
        ("failed", _) => (Tone::Bad, i18n.t("tailcat-state-failed")),
        (other, _) => (Tone::Unknown, i18n.tf("tailcat-state-other", &[("state", other.to_owned().into())])),
    }
}

/// It does not follow its process, so it can be started or changed. The layer
/// checks again that there is none.
pub fn can_change(tunnel: &TailcatTunnel) -> bool {
    matches!(tunnel.state.as_str(), "stopped" | "ask" | "failed")
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::TailcatForward;

    use super::*;

    fn plan() -> TailcatPlan {
        TailcatPlan {
            forwards: vec![TailcatForward { from: "127.0.0.1:8080".into(), to: "80".into(), udp: false }],
            socks: "127.0.0.1:1080".into(),
            relays: vec!["derp.lan (192.0.2.1)".into(), "derp2.lan".into()],
            insecure: true,
            protected: vec!["Home".into(), "Work".into()],
            proxy: "http://proxy.lan:3128".into(),
            ..TailcatPlan::default()
        }
    }

    #[test]
    fn the_question_says_everything() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let all = texts(&i18n, &plan());
            let text = all.iter().map(|(_, text)| text.as_str()).collect::<Vec<_>>().join("\n");
            for part in [
                "127.0.0.1:8080",
                "127.0.0.1:1080",
                "derp.lan (192.0.2.1), derp2.lan",
                "Home, Work",
                "http://proxy.lan:3128",
            ] {
                assert!(text.contains(part), "{language}: no {part:?} in {text}");
            }
            for (tone, id) in [
                (Tone::Warn, "tailcat-plan-users"),
                (Tone::Warn, "tailcat-plan-outside"),
                (Tone::Plain, "tailcat-plan-sees"),
                (Tone::Bad, "tailcat-plan-insecure"),
            ] {
                assert!(all.contains(&(tone, i18n.t(id))), "{language}: no {id}");
            }
            assert!(all.iter().any(|(tone, text)| *tone == Tone::Bad && text.contains("Home")), "{language}");

            let lookup = TailcatPlan { site: "tailcat.dev".into(), ..TailcatPlan::default() };
            let all = texts(&i18n, &lookup);
            assert!(all.iter().any(|(_, text)| text.contains("tailcat.dev")), "{language}: {all:?}");
            assert!(all.contains(&(Tone::Warn, i18n.t("tailcat-plan-outside"))), "{language}: it is always there");
            assert!(!all.iter().any(|(tone, _)| *tone == Tone::Bad), "{language}: {all:?}");
        }
    }

    #[test]
    fn only_a_list_is_not_everybody() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let anyone = (Tone::Bad, i18n.t("tailcat-who-anyone"));
            for (access, listed) in [("listed", true), ("anyone", false), ("", false), ("new", false)] {
                let plan = TailcatPlan {
                    kind: "server".into(),
                    targets: vec!["127.0.0.1:22".into()],
                    access: access.into(),
                    keys: 2,
                    ..TailcatPlan::default()
                };
                let all = texts(&i18n, &plan);
                assert_eq!(all.contains(&anyone), !listed, "{language}: {access:?}");
                assert!(all.iter().any(|(_, text)| text.contains("127.0.0.1:22")), "{language}: {all:?}");
            }
            assert!(!texts(&i18n, &plan()).contains(&anyone), "{language}: a client has nobody");
        }
    }

    #[test]
    fn a_server_is_good_only_after_a_connection() {
        let i18n = I18n::new(Some("en"));
        let server = |served| TailcatTunnel { state: "serving".into(), served, ..TailcatTunnel::default() };
        assert_eq!((state(&i18n, &server(0), true).0, state(&i18n, &server(1), true).0), (Tone::Info, Tone::Good));
    }

    #[test]
    fn only_a_known_number_of_clients_is_shown() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let text = |active, clients| {
                let server = TailcatTunnel { state: "serving".into(), served: 9, active, clients, ..<_>::default() };
                state(&i18n, &server, true).1
            };
            assert_eq!(text(7, 3), i18n.tf("cat-state-clients", &[("count", 7.into()), ("clients", 3.into())]));
            for active in [0, 7] {
                let without = i18n.tf("tailcat-state-serving", &[("count", active.into())]);
                assert_eq!(text(active, 0), without, "{language}: an older program does not say it");
            }
        }
    }

    #[test]
    fn what_is_not_known_is_neither_good_nor_off() {
        let i18n = I18n::new(Some("en"));
        let tunnel = |state: &str| TailcatTunnel { state: state.into(), latency_ms: 12, ..TailcatTunnel::default() };
        assert_eq!(state(&i18n, &tunnel("stopped"), true).0, Tone::Idle);
        for (name, connected) in [("stopped", false), ("connected", false), ("new", true), ("", true)] {
            assert_eq!(state(&i18n, &tunnel(name), connected).0, Tone::Unknown, "{name:?}, {connected}");
        }
        let silent = TailcatTunnel { problem: "it says nothing".into(), ..tunnel("starting") };
        assert_eq!(state(&i18n, &silent, true).0, Tone::Unknown);
        assert_eq!(state(&i18n, &tunnel("starting"), true).0, Tone::Busy);
        let direct = TailcatTunnel { path: "direct".into(), ..tunnel("connected") };
        assert!(state(&i18n, &direct, true).1.contains("12"));
        assert!(!state(&i18n, &tunnel("connected"), true).1.contains("12"), "the path is not known");
        for (name, can) in [("stopped", true), ("ask", true), ("failed", true), ("connected", false), ("new", false)] {
            assert_eq!(can_change(&tunnel(name)), can, "{name}");
        }
    }
}
