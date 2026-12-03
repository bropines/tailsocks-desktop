//! What is only known about one device when its page asks for it.

use tailsocks_backend::Node;
use tailsocks_backend::protocol::{Device, Service};

use super::{Fact, files, nodes, span};
use crate::i18n::I18n;

/// How long ago it was, or an empty text if that is not known.
fn ago(i18n: &I18n, at: i64, now: i64) -> String {
    if at <= 0 {
        return String::new();
    }
    // The clocks of two computers are never quite the same.
    let (unit, count) = span((now - at).max(0));
    i18n.tf("device-ago", &[("unit", unit.into()), ("count", count.into())])
}

fn service(service: &Service) -> String {
    if service.name.is_empty() { service.port.to_string() } else { format!("{} ({})", service.port, service.name) }
}

/// Only what is known, as messages that name it and the text.
pub fn facts(i18n: &I18n, node: &Node, own: bool, more: &Device, now: i64) -> Vec<Fact> {
    // Without another owner it is the user's own device.
    let user = if node.owner.is_empty() { more.user.clone() } else { String::new() };
    let ssh = if more.ssh { i18n.t("device-ssh-yes") } else { String::new() };
    let taildrop = match files::refusal(node) {
        _ if own || node.taildrop.is_empty() => String::new(),
        Some(why) => i18n.t(why),
        None if node.taildrop == "available" => i18n.t("device-taildrop-yes"),
        None => String::new(), // another reason than those that are known here
    };
    let to = |at: i64| if own { String::new() } else { ago(i18n, at, now) };
    let all = [
        ("device-relay", nodes::region(&more.relay, &more.relay_name)),
        ("device-handshake", to(more.last_handshake)),
        ("device-write", to(more.last_write)),
        ("device-routes", more.routes.join(", ")),
        ("device-peer-api", more.peer_api.join(", ")),
        ("device-services", more.services.iter().map(service).collect::<Vec<_>>().join(", ")),
        ("device-user", user),
        ("device-created", ago(i18n, more.created, now)),
        ("device-node-key", more.node_key.clone()),
        ("device-taildrop", taildrop),
        ("device-ssh", ssh),
        ("device-capabilities", more.capabilities.join(", ")),
        ("device-grants", more.grants.join(", ")),
    ];
    all.into_iter().filter(|(_, text)| !text.trim().is_empty()).collect()
}

/// The message that explains a fact, if it needs that.
pub fn about(what: &str) -> Option<&'static str> {
    Some(match what {
        "device-relay" => "device-relay-hint",
        "device-peer-api" => "device-peer-api-hint",
        "device-services" => "device-services-hint",
        "device-ssh" => "device-ssh-hint",
        "device-capabilities" => "device-capabilities-hint",
        "device-grants" => "device-grants-hint",
        _ => return None,
    })
}

#[cfg(test)]
mod tests {
    use super::super::super::nodes::testing::node;
    use super::*;

    const NOW: i64 = 1_800_000_000;

    fn full() -> Device {
        Device {
            user: "me@example.com".into(),
            node_key: "nodekey:01".into(),
            routes: vec!["192.0.2.0/24".into(), "… +3".into()],
            relay: "fra".into(),
            peer_api: vec!["http://100.64.0.1:1".into()],
            ssh: true,
            capabilities: vec!["a".into(), "b".into()],
            grants: vec!["example.com/cap/x".into()],
            services: vec![Service { port: 80, name: "nginx".into() }, Service { port: 8443, ..Service::default() }],
            created: NOW - 200_000,
            last_write: NOW - 60,
            last_handshake: NOW + 100,
            ..Device::default()
        }
    }

    #[test]
    fn says_everything_that_is_known_and_nothing_else() {
        let i18n = I18n::new(Some("en"));
        let plain = node("n1", "a", "linux", 1, true);
        assert!(facts(&i18n, &plain, false, &Device::default(), NOW).is_empty(), "nothing is known yet");

        let peer = Node { taildrop: "available".into(), ..plain };
        let all = facts(&i18n, &peer, false, &full(), NOW);
        let expected = [
            ("device-relay", "fra"),
            ("device-handshake", "1 min ago"),
            ("device-write", "1 min ago"),
            ("device-routes", "192.0.2.0/24, … +3"),
            ("device-peer-api", "http://100.64.0.1:1"),
            ("device-services", "80 (nginx), 8443"),
            ("device-user", "me@example.com"),
            ("device-created", "2 d ago"),
            ("device-node-key", "nodekey:01"),
            ("device-taildrop", "can receive files"),
            ("device-ssh", "runs there"),
            ("device-capabilities", "a, b"),
            ("device-grants", "example.com/cap/x"),
        ];
        assert_eq!(all, expected.map(|(what, text)| (what, text.to_owned())));

        // Files and packets never go to this device itself.
        let has = |all: &[Fact], what: &str| all.iter().any(|(is, _)| *is == what);
        let own = facts(&i18n, &peer, true, &full(), NOW);
        for what in ["device-handshake", "device-write", "device-taildrop"] {
            assert!(!has(&own, what), "{what}");
        }
        // Its owner is already there, and an unknown reason is not "can".
        let other = Node { owner: "bob@example.com".into(), taildrop: "a new one".into(), ..peer };
        let all = facts(&i18n, &other, false, &full(), NOW);
        assert!(!has(&all, "device-user") && !has(&all, "device-taildrop"));
        let refused = Node { taildrop: "other_user".into(), ..other };
        let all = facts(&i18n, &refused, false, &Device::default(), NOW);
        assert_eq!(all, [("device-taildrop", i18n.t("files-other-user"))]);
    }

    #[test]
    fn every_explanation_is_there() {
        let i18n = I18n::new(Some("en"));
        let all = facts(&i18n, &node("n1", "a", "linux", 1, true), false, &full(), NOW);
        assert_eq!(all.iter().filter_map(|(what, _)| about(what)).filter(|text| i18n.has(text)).count(), 6);
    }
}
