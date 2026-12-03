//! The devices by what their traffic goes through: directly, each relay by
//! itself, not known and offline. It is Android's grouping by route
//! (`groupPeers` in ui/TailnetMapSchemes.kt at a9dae8cc). Nothing here draws.
//!
//! Android finds out which device a peer relay is, if it can. Here it is known
//! only by its address, and no device is guessed for it.

use std::collections::BTreeMap;

use super::super::nodes;
use super::super::traffic::{Flow, Way};
use super::model::{Group, Plan, Ring, Title};
use super::routes;

/// In this order. A name is from the control server: only show it as text.
#[derive(Clone, Debug, PartialEq, Eq, Hash, PartialOrd, Ord)]
pub enum Hub {
    /// Another device, by its address without the port.
    Peer(String),
    /// A DERP region by its code and name.
    Derp(String, String),
}

/// The host of an address with a port. Without one it stays as it is.
fn host(address: &str) -> &str {
    let address = address.trim();
    if let Some((host, _)) = address.strip_prefix('[').and_then(|rest| rest.split_once(']')) {
        return host;
    }
    // More than one colon is IPv6 without a port.
    if address.matches(':').count() == 1 { address.split(':').next().unwrap_or(address) } else { address }
}

pub fn hub_of(ring: Ring, way: Way) -> Option<Hub> {
    match way {
        _ if ring != Ring::Relay => None,
        Way::Relay(code, name) => Some(Hub::Derp(code.to_owned(), name.to_owned())),
        Way::PeerRelay(address) => Some(Hub::Peer(host(address).to_owned())),
        _ => None,
    }
}

impl Hub {
    pub fn name(&self) -> String {
        match self {
            Hub::Peer(address) => address.clone(),
            Hub::Derp(code, name) => nodes::region(code, name),
        }
    }

    /// The message that says what it is, with its name as `name`.
    pub fn title(&self) -> &'static str {
        match self {
            Hub::Peer(_) => "tmap-hub-peer",
            Hub::Derp(..) => "tmap-hub-derp",
        }
    }
}

#[derive(Clone, Debug, PartialEq)]
pub struct Section {
    pub ring: Ring,
    pub hub: Option<Hub>,
    /// Numbers in [`Plan::devs`], in order.
    pub devs: Vec<usize>,
}

impl Section {
    pub fn group(self) -> Group {
        let title = self.hub.as_ref().map_or(Title::Message(self.ring.title()), |hub| Title::Text(hub.name()));
        let key = match &self.hub {
            Some(Hub::Peer(address)) => format!("route:peer:{address}"),
            Some(Hub::Derp(code, name)) => format!("route:derp:{code}:{name}"),
            None => format!("route:{}", self.ring.title()),
        };
        Group { key, title, devs: self.devs }
    }

    /// All of its traffic, also of devices that have no room. It is only
    /// known if that of each device is.
    pub fn total(&self, plan: &Plan) -> Option<f64> {
        self.devs.iter().map(|n| plan.devs[*n].flow).map(Flow::total).sum()
    }
}

/// Only those with devices.
pub fn of(plan: &Plan) -> Vec<Section> {
    let mut relays: BTreeMap<Option<&Hub>, Vec<usize>> = BTreeMap::new();
    for n in &plan.rings[Ring::Relay.index()] {
        relays.entry(plan.devs[*n].hub.as_ref()).or_default().push(*n);
    }
    let one = |ring: Ring| Section { ring, hub: None, devs: plan.rings[ring.index()].clone() };
    let relays = relays.into_iter().map(|(hub, devs)| Section { ring: Ring::Relay, hub: hub.cloned(), devs });
    let all = [one(Ring::Direct)].into_iter().chain(relays).chain([one(Ring::Unknown), one(Ring::Offline)]);
    all.filter(|section| !section.devs.is_empty()).collect()
}

/// The same for the picture.
pub fn layout(sections: &[Section]) -> Vec<routes::Section> {
    let one = |section: &Section| routes::Section { hub: section.hub.is_some(), devices: section.devs.clone() };
    sections.iter().map(one).collect()
}

#[cfg(test)]
mod tests {
    use super::super::super::nodes::testing::account;
    use super::super::filter::Filter;
    use super::super::model::{Dev, Inputs, build};
    use super::*;
    use crate::screens::traffic;
    use tailsocks_backend::protocol::{DeviceTraffic, Traffic};

    #[test]
    fn the_host_of_an_address() {
        for (address, expected) in [
            ("203.0.113.9:7777", "203.0.113.9"),
            ("[2001:db8::1]:7777", "2001:db8::1"),
            ("2001:db8::1", "2001:db8::1"),
            ("203.0.113.9", "203.0.113.9"),
            ("", ""),
        ] {
            assert_eq!(host(address), expected);
        }
    }

    #[test]
    fn each_relay_has_its_own_section_between_direct_and_unknown() {
        let mut a = account(9);
        a.peers.iter_mut().take(8).for_each(|node| node.online = true); // n9 is offline
        let device = |(id, path, addr, relay_name): (&str, &str, &str, &str)| DeviceTraffic {
            id: id.into(),
            path: path.into(),
            addr: addr.into(),
            relay_name: relay_name.into(),
            ..Default::default()
        };
        let devices = [
            ("n1", "relay", "fra", "Frankfurt"),
            ("n2", "direct", "192.0.2.1:1", ""),
            ("n3", "peer_relay", "203.0.113.9:7777", ""),
            ("n4", "relay", "ams", ""),
            ("n5", "relay", "fra", "Frankfurt"),
            ("n6", "peer_relay", "203.0.113.9:8888", ""),
            ("n9", "relay", "fra", "Frankfurt"),
        ];
        let t = traffic::Data::new(Traffic { devices: devices.map(device).to_vec(), ..Default::default() });
        let plan = build(&a, Inputs { current: true, traffic: Some(&t), places: None }, &Filter::default());
        let shown = |section: Section| {
            let group = section.group();
            let title = match group.title {
                Title::Message(id) => id.to_owned(),
                Title::Text(text) => text,
            };
            let id = |n: &usize| a.peers[plan.devs[*n].index].id.as_str();
            (title, group.devs.iter().map(id).collect::<Vec<_>>().join(","))
        };
        let found: Vec<_> = of(&plan).into_iter().map(shown).collect();
        let expected = [
            ("tmap-ring-direct", "n2"),
            ("203.0.113.9", "n3,n6"),
            ("ams", "n4"),
            ("Frankfurt (fra)", "n1,n5"),
            ("tmap-ring-unknown", "n7,n8"),
            ("tmap-ring-offline", "n9"),
        ];
        assert_eq!(found, expected.map(|(title, ids)| (title.to_owned(), ids.to_owned())));
        let stale = build(&a, Inputs { current: false, traffic: Some(&t), places: None }, &Filter::default());
        assert!(stale.devs.iter().all(|dev| dev.hub.is_none()) && of(&stale).len() == 1, "nothing is current");
    }

    #[test]
    fn the_traffic_of_a_relay_is_only_known_with_that_of_all_its_devices() {
        let known = |rx| Flow::Known { rx, tx: 1.0 };
        let total = |flows: &[Flow]| {
            let dev = |(index, flow): (usize, &Flow)| {
                let (ring, exit, router, path) = (Ring::Relay, false, None, None);
                Dev { index, ring, exit, used: false, router, path, flow: *flow, hub: None }
            };
            let plan = Plan { devs: flows.iter().enumerate().map(dev).collect(), ..Plan::default() };
            Section { ring: Ring::Relay, hub: None, devs: (0..flows.len()).collect() }.total(&plan)
        };
        assert_eq!(total(&[known(5.0), known(10.0)]), Some(17.0));
        assert_eq!(total(&[known(5.0), Flow::Unknown]), None);
    }
}
