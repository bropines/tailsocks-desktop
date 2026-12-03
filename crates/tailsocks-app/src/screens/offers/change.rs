//! What can be changed, and what needs a yes first.

use tailsocks_backend::Call;
use tailsocks_backend::protocol::NodeOptions;

#[derive(Clone, Debug, PartialEq)]
pub enum Change {
    ExitNode(bool),
    /// The whole list, as it was typed.
    Routes(String),
    Connector(bool),
    Ssh(bool),
    /// The whole list, as it was typed.
    Tags(String),
    Posture(bool),
    /// A port, or empty for off.
    Relay(String),
}

pub fn words(list: &str) -> impl Iterator<Item = &str> {
    list.split([',', ';', ' ', '\t', '\n']).filter(|word| !word.is_empty())
}

/// What a question is about.
#[derive(Debug, PartialEq)]
pub struct Question {
    /// Messages: the question, its text, and the button.
    pub texts: [&'static str; 3],
    /// For the text: the new subnets, the tags or the port.
    pub value: String,
}

impl Change {
    pub fn call(&self, id: &str) -> Call {
        let (mut exit_node, mut routes, mut tags, mut app_connector) = (None, None, None, None);
        let (mut relay, mut posture, mut ssh) = (None, None, None);
        match self {
            Change::ExitNode(on) => exit_node = Some(*on),
            Change::Routes(list) => routes = Some(list.clone()),
            Change::Connector(on) => app_connector = Some(*on),
            Change::Ssh(on) => ssh = Some(*on),
            Change::Tags(list) => tags = Some(list.clone()),
            Change::Posture(on) => posture = Some(*on),
            Change::Relay(port) => relay = Some(port.clone()),
        }
        Call::SetNodeOptions { id: id.to_owned(), exit_node, routes, tags, app_connector, relay, posture, ssh }
    }

    /// `None` only closes something.
    pub fn question(&self, now: &NodeOptions) -> Option<Question> {
        let ask = |texts, value: &str| Some(Question { texts, value: value.to_owned() });
        match self {
            Change::ExitNode(true) => ask(["offers-ask-exit", "offers-ask-exit-text", "offers-ask-offer"], ""),
            Change::Connector(true) => {
                ask(["offers-ask-connector", "offers-ask-connector-text", "offers-ask-offer"], "")
            }
            Change::Ssh(true) => ask(["offers-ask-ssh", "offers-ask-ssh-text", "offers-ask-on"], &now.ssh_user),
            Change::Posture(true) => ask(["offers-ask-posture", "offers-ask-posture-text", "offers-ask-on"], ""),
            Change::Relay(port) if !port.trim().is_empty() => {
                ask(["offers-ask-relay", "offers-ask-relay-text", "offers-ask-on"], port.trim())
            }
            Change::Routes(list) => {
                let new: Vec<_> = words(list).filter(|word| !now.routes.iter().any(|route| route == word)).collect();
                let texts = ["offers-ask-routes", "offers-ask-routes-text", "offers-ask-offer"];
                if new.is_empty() { None } else { ask(texts, &new.join(", ")) }
            }
            Change::Tags(list) if words(list).next().is_none() => {
                ask(["offers-ask-tags", "offers-ask-no-tags-text", "offers-ask-change"], "")
            }
            Change::Tags(list) => {
                let tags = words(list).collect::<Vec<_>>().join(", ");
                ask(["offers-ask-tags", "offers-ask-tags-text", "offers-ask-change"], &tags)
            }
            Change::ExitNode(false)
            | Change::Connector(false)
            | Change::Ssh(false)
            | Change::Posture(false)
            | Change::Relay(_) => None,
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{json, to_value};

    use super::*;

    #[test]
    fn everything_that_opens_something_is_asked_and_closing_is_not() {
        let now = NodeOptions { routes: vec!["10.0.0.0/8".into(), "fd00::/8".into()], ..NodeOptions::default() };
        let list = |text: &str| text.to_owned();
        for change in [
            Change::ExitNode(true),
            Change::Connector(true),
            Change::Ssh(true),
            Change::Posture(true),
            Change::Relay(list("0")),
            Change::Routes(list("10.0.0.0/8, 10.0.0.0/16")),
            Change::Tags(list("server")),
            Change::Tags(list("")), // it can end the login
        ] {
            assert!(change.question(&now).is_some(), "{change:?}");
        }
        for change in [
            Change::ExitNode(false),
            Change::Connector(false),
            Change::Ssh(false),
            Change::Posture(false),
            Change::Relay(list("")),
            Change::Routes(list("")),
            Change::Routes(list("fd00::/8 10.0.0.0/8")),
        ] {
            assert_eq!(change.question(&now), None, "{change:?}");
        }
        let question = Change::Routes(list("10.0.0.0/8; 192.0.2.0/24,198.51.100.0/24")).question(&now).unwrap();
        assert_eq!(question.value, "192.0.2.0/24, 198.51.100.0/24", "only the new ones");
    }

    #[test]
    fn sends_only_its_change() {
        for (change, params) in [
            (Change::ExitNode(true), json!({"id": "a1", "exit_node": true})),
            (Change::Routes("10.0.0.0/8".into()), json!({"id": "a1", "routes": "10.0.0.0/8"})),
            (Change::Connector(false), json!({"id": "a1", "app_connector": false})),
            (Change::Ssh(false), json!({"id": "a1", "ssh": false})),
            (Change::Tags(String::new()), json!({"id": "a1", "tags": ""})),
            (Change::Posture(true), json!({"id": "a1", "posture": true})),
            (Change::Relay(String::new()), json!({"id": "a1", "relay": ""})),
        ] {
            let sent = to_value(change.call("a1")).unwrap();
            assert_eq!(sent, json!({"method": "account.set_node_options", "params": params}));
        }
    }
}
