//! The way to GitHub for the check for a new version: what the user chose.
//! The layer decides and checks it, see `go/internal/update/route.go`. Here
//! it is only kept and sent.

use serde::{Deserialize, Serialize};
use tailsocks_backend::protocol::UpdateRoute;

use super::store::known;

/// How the question reaches GitHub.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Way {
    /// The proxy variables of the layer, then the proxy of the system.
    #[default]
    Auto,
    System,
    /// The HTTP proxy of one account.
    Account,
    Direct,
    Custom,
}

impl Way {
    pub const ALL: [Way; 5] = [Way::Auto, Way::System, Way::Account, Way::Direct, Way::Custom];

    /// The word of the protocol, also the one in the file.
    pub fn word(self) -> &'static str {
        match self {
            Way::Auto => "auto",
            Way::System => "system",
            Way::Account => "account",
            Way::Direct => "direct",
            Way::Custom => "custom",
        }
    }

    /// The message of its name.
    pub fn title(self) -> &'static str {
        match self {
            Way::Auto => "updates-way-auto",
            Way::System => "updates-way-system",
            Way::Account => "updates-way-account",
            Way::Direct => "updates-way-direct",
            Way::Custom => "updates-way-custom",
        }
    }
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Route {
    #[serde(deserialize_with = "known")]
    pub way: Way,
    /// The ID of the account for [`Way::Account`]. It stays when another way
    /// is chosen.
    pub account: String,
    /// For [`Way::Custom`]. The layer checks it, so a wrong one is shown with
    /// its reason and nothing is asked.
    pub address: String,
}

impl Route {
    /// What the layer is told. Nothing is the automatic way, which an older
    /// layer also does.
    pub fn to_protocol(&self) -> Option<UpdateRoute> {
        let mut route = UpdateRoute { mode: self.way.word().into(), ..UpdateRoute::default() };
        match self.way {
            Way::Auto => return None,
            Way::Account => route.account = self.account.clone(),
            Way::Custom => route.address = self.address.clone(),
            Way::System | Way::Direct => {}
        }
        Some(route)
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::*;

    #[test]
    fn sends_only_what_its_way_needs() {
        let auto = Route { way: Way::Auto, account: "a".into(), address: "x".into() };
        assert_eq!(auto.to_protocol(), None);
        let route = |way| Route { way, account: "a1".into(), address: "socks5h://p:1".into() }.to_protocol().unwrap();
        assert_eq!(
            route(Way::Account),
            UpdateRoute { mode: "account".into(), account: "a1".into(), ..Default::default() }
        );
        assert_eq!(
            route(Way::Custom),
            UpdateRoute { mode: "custom".into(), address: "socks5h://p:1".into(), ..Default::default() }
        );
        for way in [Way::System, Way::Direct] {
            assert_eq!(route(way), UpdateRoute { mode: way.word().into(), ..Default::default() });
        }
    }

    #[test]
    fn is_read_from_the_file_and_forgives_a_newer_way() {
        assert_eq!(serde_json::from_value::<Route>(json!({})).unwrap(), Route::default());
        for way in Way::ALL {
            let saved = serde_json::to_value(Route { way, ..Route::default() }).unwrap();
            assert_eq!(saved["way"], way.word());
            assert_eq!(serde_json::from_value::<Route>(saved).unwrap().way, way);
        }
        let newer = serde_json::from_value::<Route>(json!({"way": "tor", "address": "x"})).unwrap();
        assert_eq!((newer.way, newer.address.as_str()), (Way::Auto, "x"));
    }
}
