//! What the tailnet map shows, as plain data: which ring a device is on, which
//! devices the filters leave, and how the list groups them. Nothing here draws.

use std::collections::HashMap;

use tailsocks_backend::{Account, Node};

use super::super::nodes;
use super::super::places;
use super::super::traffic::{self, Flow, Way};
use super::filter::{self, Filter, Path, SYSTEMS};
use super::layout::RINGS;
use super::sections::{self, Hub};
use crate::design::Tone;

/// How far a device is from this one, in the way that traffic goes to it.
/// Inner rings are better.
#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Ring {
    Direct,
    /// Through a relay of Tailscale (DERP) or of another device.
    Relay,
    /// Online, but its way is not known: nothing was sent to it lately, or
    /// there is no current information.
    Unknown,
    Offline,
}

impl Ring {
    pub const ALL: [Ring; RINGS] = [Ring::Direct, Ring::Relay, Ring::Unknown, Ring::Offline];

    pub fn index(self) -> usize {
        Ring::ALL.iter().position(|r| *r == self).unwrap_or(0)
    }

    /// The message with its name.
    pub fn title(self) -> &'static str {
        match self {
            Ring::Direct => "tmap-ring-direct",
            Ring::Relay => "tmap-ring-relay",
            Ring::Unknown => "tmap-ring-unknown",
            Ring::Offline => "tmap-ring-offline",
        }
    }

    pub fn tone(self) -> Tone {
        match self {
            Ring::Direct => Tone::Good,
            Ring::Relay => Tone::Info,
            Ring::Unknown => Tone::Unknown,
            Ring::Offline => Tone::Idle,
        }
    }
}

/// What the map knows now. Without the layer's current word nobody knows what
/// is online, so nothing is called offline then.
#[derive(Clone, Copy, Default)]
pub struct Inputs<'a> {
    pub current: bool,
    pub traffic: Option<&'a traffic::Data>,
    pub places: Option<&'a places::Data>,
}

impl Inputs<'_> {
    /// `None` while the routes are not known.
    pub fn is_router(&self, node: &Node) -> Option<bool> {
        self.places.map(|p| p.get(&node.id).is_some_and(|d| !d.routes.is_empty()))
    }
}

pub fn ring_of(node: &Node, current: bool, way: Way) -> Ring {
    match way {
        _ if !current => Ring::Unknown,
        _ if !node.online => Ring::Offline,
        Way::Direct(_) => Ring::Direct,
        Way::Relay(..) | Way::PeerRelay(_) => Ring::Relay,
        Way::Idle | Way::Unknown => Ring::Unknown,
    }
}

/// A device on the map.
#[derive(Clone, Debug, PartialEq)]
pub struct Dev {
    /// In [`Account::peers`].
    pub index: usize,
    pub ring: Ring,
    pub exit: bool,
    /// It is the exit node that this device uses now.
    pub used: bool,
    /// `None` while the routes are not known.
    pub router: Option<bool>,
    /// `None` for one that is offline.
    pub path: Option<Path>,
    pub flow: Flow,
    /// What its traffic goes through: only with [`Ring::Relay`].
    pub hub: Option<Hub>,
}

/// The devices that the filter leaves, in the order of their names, and the
/// rings that they are on.
#[derive(Debug, Default, PartialEq)]
pub struct Plan {
    pub devs: Vec<Dev>,
    /// For each ring, the numbers in `devs` of its devices, in order.
    pub rings: [Vec<usize>; RINGS],
    /// All the other devices of the account, before the filter.
    pub of: usize,
    /// The layer's word is current. If not, nothing is known of any device.
    pub current: bool,
    /// How long the speeds were measured, in microseconds. `None` if none can
    /// be known.
    pub time: Option<i64>,
}

pub fn build(account: &Account, inputs: Inputs, filter: &Filter) -> Plan {
    let domain = nodes::domain(account);
    let mut found: Vec<(String, &str, Dev)> = Vec::new();
    let (words, known) = (filter.words(), (inputs.current, inputs.current && inputs.traffic.is_some()));
    let flows = inputs.traffic.filter(|_| inputs.current).and_then(|traffic| traffic.flows());
    for (index, node) in account.peers.iter().enumerate() {
        let way = traffic::way(inputs.traffic, &node.id);
        let ring = ring_of(node, inputs.current, way);
        let (exit, router) = (node.exit_node_option, inputs.is_router(node));
        let flow = flows.map_or(Flow::Unknown, |flows| flows.get(&node.id));
        let hub = sections::hub_of(ring, way);
        let used = !node.id.is_empty() && account.exit_node == node.id;
        let dev = Dev { index, ring, exit, used, router, path: filter::path_of(ring, way), flow, hub };
        if filter.matches(node, domain, &words, &dev, known) {
            found.push((nodes::short_name(node, domain).to_lowercase(), &node.id, dev));
        }
    }
    found.sort_by(|a, b| (&a.0, a.1).cmp(&(&b.0, b.1)));
    let time = flows.map(|flows| flows.time);
    let mut plan = Plan { of: account.peers.len(), current: inputs.current, time, ..Plan::default() };
    for (n, (.., dev)) in found.into_iter().enumerate() {
        plan.rings[dev.ring.index()].push(n);
        plan.devs.push(dev);
    }
    plan
}

impl Plan {
    /// The message that names a ring. Without current information a device
    /// that is "not checked yet" may be offline too: then it says only that
    /// nothing is known.
    pub fn ring_title(&self, ring: Ring) -> &'static str {
        match ring {
            Ring::Unknown if !self.current => "tmap-ring-stale",
            other => other.title(),
        }
    }

    pub fn count(&self, ring: Ring) -> usize {
        self.rings[ring.index()].len()
    }
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Grouping {
    /// By ring: how traffic goes to them.
    #[default]
    Way,
    /// Subnet routers, exit nodes and the rest.
    Role,
    /// By user, or by tag for devices that have one.
    Owner,
    System,
    /// Whether a way is used now.
    State,
    /// Like the way, with each relay by itself.
    Route,
}

/// All of them with their messages.
pub const GROUPINGS: [(Grouping, &str); 6] = [
    (Grouping::Way, "tmap-group-way"),
    (Grouping::Route, "tmap-group-route"),
    (Grouping::Role, "tmap-group-role"),
    (Grouping::Owner, "tmap-group-owner"),
    (Grouping::System, "tmap-group-system"),
    (Grouping::State, "tmap-group-state"),
];

/// The devices for which `has` is true, if there are any.
fn group_of(plan: &Plan, key: String, title: Title, has: impl Fn(&Dev) -> bool) -> Option<Group> {
    let devs: Vec<usize> = (0..plan.devs.len()).filter(|n| has(&plan.devs[*n])).collect();
    (!devs.is_empty()).then_some(Group { key, title, devs })
}

#[derive(Clone, Debug, PartialEq)]
pub enum Title {
    Message(&'static str),
    /// From the tailnet: only to be drawn as text.
    Text(String),
}

#[derive(Clone, Debug, PartialEq)]
pub struct Group {
    /// Tells it from the others of the list, whatever its words.
    pub key: String,
    pub title: Title,
    /// Numbers in [`Plan::devs`].
    pub devs: Vec<usize>,
}

pub fn groups(account: &Account, plan: &Plan, grouping: Grouping) -> Vec<Group> {
    let mut out: Vec<Group> = Vec::new();
    match grouping {
        Grouping::Way => {
            for ring in Ring::ALL {
                let devs = plan.rings[ring.index()].clone();
                out.extend((!devs.is_empty()).then(|| Group {
                    key: format!("way:{}", ring.title()),
                    title: Title::Message(plan.ring_title(ring)),
                    devs,
                }));
            }
        }
        Grouping::Role => {
            type Has = fn(&Dev) -> bool;
            let all: [(&str, &str, Has); 3] = [
                ("router", "tmap-role-routers", |d: &Dev| d.router == Some(true)),
                ("exit", "tmap-role-exits", |d: &Dev| d.router != Some(true) && d.exit),
                ("other", "tmap-role-others", |d: &Dev| d.router != Some(true) && !d.exit),
            ];
            for (key, title, has) in all {
                out.extend(group_of(plan, format!("role:{key}"), Title::Message(title), has));
            }
        }
        Grouping::System => {
            let systems: Vec<_> = plan.devs.iter().map(|dev| filter::os_of(&account.peers[dev.index])).collect();
            for (os, name) in SYSTEMS {
                let title = if os == filter::Os::Other { Title::Message(name) } else { Title::Text(name.to_owned()) };
                let devs: Vec<usize> = (0..systems.len()).filter(|n| systems[*n] == os).collect();
                out.extend((!devs.is_empty()).then(|| Group { key: format!("os:{name}"), title, devs }));
            }
        }
        Grouping::Route => out.extend(sections::of(plan).into_iter().map(|section| section.group())),
        Grouping::State => {
            type Has = fn(Ring) -> bool;
            let all: [(&str, Has); 3] = [
                ("tmap-state-used", |ring| matches!(ring, Ring::Direct | Ring::Relay)),
                ("tmap-ring-unknown", |ring| ring == Ring::Unknown),
                ("tmap-ring-offline", |ring| ring == Ring::Offline),
            ];
            for (title, has) in all {
                out.extend(group_of(plan, format!("state:{title}"), Title::Message(title), |dev| has(dev.ring)));
            }
        }
        Grouping::Owner => {
            // Mine, then other users, then tags. A device with several tags
            // is under the first.
            let mut by: Vec<(u8, String, Vec<usize>)> = Vec::new();
            for (n, dev) in plan.devs.iter().enumerate() {
                let node = &account.peers[dev.index];
                let (rank, name) = match (node.tags.first(), node.owner.as_str()) {
                    (Some(tag), _) => (2, tag.clone()),
                    (None, "") => (0, String::new()),
                    (None, owner) => (1, owner.to_owned()),
                };
                match by.iter_mut().find(|(r, s, _)| *r == rank && *s == name) {
                    Some((.., devs)) => devs.push(n),
                    None => by.push((rank, name, vec![n])),
                }
            }
            by.sort_by(|a, b| (a.0, &a.1).cmp(&(b.0, &b.1)));
            for (rank, name, devs) in by {
                let title = if rank == 0 { Title::Message("tmap-owner-mine") } else { Title::Text(name.clone()) };
                out.push(Group { key: format!("owner:{rank}:{name}"), title, devs });
            }
        }
    }
    out
}

/// A group with more devices than this is closed until it is opened. A
/// tailnet of Mullvad's exit nodes would otherwise be one very long page.
pub const OPEN_UP_TO: usize = 40;

#[derive(Clone, Debug, PartialEq)]
pub enum Line {
    Group {
        key: String,
        title: Title,
        count: usize,
        open: bool,
    },
    /// A number in [`Plan::devs`].
    Device(usize),
    /// The routes of this device, which is a subnet router.
    Routes(usize),
}

/// The tree as lines, so that a list can draw only those that are seen.
/// `choices` are what the user opened or closed, by the group's key.
pub fn lines(groups: &[Group], plan: &Plan, choices: &HashMap<String, bool>) -> Vec<Line> {
    let mut out = Vec::new();
    for group in groups {
        let open = choices.get(&group.key).copied().unwrap_or(group.devs.len() <= OPEN_UP_TO);
        out.push(Line::Group { key: group.key.clone(), title: group.title.clone(), count: group.devs.len(), open });
        if !open {
            continue;
        }
        for &n in &group.devs {
            out.push(Line::Device(n));
            if group.key == "role:router" && plan.devs[n].router == Some(true) {
                out.push(Line::Routes(n));
            }
        }
    }
    out
}

/// Some routes of a device in one line, and how many are not in it.
pub fn routes_line(routes: &[String], more: u32) -> String {
    const SHOWN: usize = 4;
    let mut text = routes.iter().take(SHOWN).map(String::as_str).collect::<Vec<_>>().join(", ");
    let rest = routes.len().saturating_sub(SHOWN) as u32 + more;
    if rest > 0 {
        text.push_str(&format!(" +{rest}"));
    }
    text
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::{DevicePlace, DeviceTraffic, Places, Traffic};

    use super::super::super::nodes::testing::{account, node};
    use super::super::filter::{MOST_OPTIONS, Options, Os, options};
    use super::*;

    fn data(devices: &[(&str, &str)]) -> traffic::Data {
        let device = |(id, path): &(&str, &str)| DeviceTraffic {
            id: (*id).into(),
            path: (*path).into(),
            addr: "x".into(),
            ..Default::default()
        };
        traffic::Data::new(Traffic { devices: devices.iter().map(device).collect(), ..Default::default() })
    }

    fn places(routers: &[&str]) -> places::Data {
        let device =
            |id: &&str| DevicePlace { id: (*id).into(), routes: vec!["10.0.0.0/8".into()], ..Default::default() };
        places::Data::new(Places { devices: routers.iter().map(device).collect() })
    }

    fn ring(plan: &Plan, account: &Account, name: &str) -> Option<Ring> {
        plan.devs.iter().find(|d| account.peers[d.index].name.starts_with(name)).map(|d| d.ring)
    }

    #[test]
    fn a_device_is_on_the_ring_of_its_way() {
        let mut a = account(5); // host-0001 .. host-0005; the even ones are online
        a.peers[0].online = true;
        let t = data(&[("n1", "direct"), ("n2", "relay"), ("n3", "peer_relay"), ("n4", "idle")]);
        let inputs = Inputs { current: true, traffic: Some(&t), places: None };
        let plan = build(&a, inputs, &Filter::default());
        let at = |name| ring(&plan, &a, name);
        assert_eq!(at("host-0001"), Some(Ring::Direct));
        assert_eq!(at("host-0002"), Some(Ring::Relay));
        assert_eq!(at("host-0003"), Some(Ring::Offline), "the control server says it is gone, whatever traffic says");
        assert_eq!(at("host-0004"), Some(Ring::Unknown), "online, and nothing was sent to it");
        assert_eq!(at("host-0005"), Some(Ring::Offline));
        a.peers[2].online = true;
        let plan = build(&a, inputs, &Filter::default());
        assert_eq!(ring(&plan, &a, "host-0003"), Some(Ring::Relay), "through another device");
        assert_eq!(plan.count(Ring::Relay), 2);
    }

    #[test]
    fn unknown_is_never_offline_or_direct() {
        let a = account(4);
        // No current information: nothing is online or offline, whatever the snapshot says.
        let plan = build(&a, Inputs { current: false, ..Inputs::default() }, &Filter::default());
        assert_eq!((plan.count(Ring::Unknown), plan.devs.len()), (4, 4));
        // Current, but without any traffic information.
        let plan = build(&a, Inputs { current: true, ..Inputs::default() }, &Filter::default());
        assert_eq!((plan.count(Ring::Direct), plan.count(Ring::Relay)), (0, 0));
        assert_eq!((plan.count(Ring::Unknown), plan.count(Ring::Offline)), (2, 2));
        // An unknown way text from a newer layer.
        let t = data(&[("n2", "teleport")]);
        let plan = build(&a, Inputs { current: true, traffic: Some(&t), places: None }, &Filter::default());
        assert_eq!(ring(&plan, &a, "host-0002"), Some(Ring::Unknown));
    }

    #[test]
    fn devices_are_in_the_order_of_their_names_whatever_the_order_of_the_account() {
        let mut a = account(6);
        let names = |a: &Account| {
            let plan = build(a, Inputs { current: true, ..Inputs::default() }, &Filter::default());
            plan.devs.iter().map(|d| a.peers[d.index].id.clone()).collect::<Vec<_>>()
        };
        let before = names(&a);
        a.peers.reverse();
        assert_eq!(names(&a), before);
        assert_eq!(before[0], "n1");
    }

    #[test]
    fn filters_by_online_owner_tag_and_ring() {
        let mut a = account(6);
        (a.peers[0].owner, a.peers[0].shared) = ("bob@example.com".into(), "in".into());
        a.peers[1].tags = vec!["tag:server".into()];
        a.peers[2].tags = vec!["tag:server".into(), "tag:db".into()];
        a.peers[3].owner = "bob@example.com".into();
        let inputs = Inputs { current: true, ..Inputs::default() };
        let ids = |f: Filter| {
            let plan = build(&a, inputs, &f);
            plan.devs.iter().map(|d| a.peers[d.index].id.as_str()).collect::<Vec<_>>().join(",")
        };
        assert_eq!(ids(Filter::default()), "n1,n2,n3,n4,n5,n6");
        assert_eq!(ids(Filter { online: true, ..Filter::default() }), "n2,n4,n6");
        let owner = |name: &str| Filter { owner: Some(name.into()), ..Filter::default() };
        assert_eq!(ids(owner("bob@example.com")), "n1,n4");
        assert_eq!(ids(owner("")), "n5,n6", "mine: no other owner, no tag, not shared");
        let tag = |name: &str| Filter { tag: Some(name.into()), ..Filter::default() };
        assert_eq!(ids(tag("tag:server")), "n2,n3");
        assert_eq!(ids(tag("tag:db")), "n3");
        assert_eq!(ids(Filter { tag: Some("tag:server".into()), online: true, ..Filter::default() }), "n2");
        assert_eq!(ids(Filter { ring: Some(Ring::Offline), ..Filter::default() }), "n1,n3,n5");
        assert_eq!(ids(tag("tag:none")), "");
        // Nobody knows which are online, so the filter cannot leave them out.
        let stale = Inputs { current: false, ..Inputs::default() };
        let plan = build(&a, stale, &Filter { online: true, ..Filter::default() });
        assert_eq!(plan.devs.len(), 6);
        assert_eq!(plan.of, 6);
    }

    #[test]
    fn offers_only_what_the_devices_have() {
        let mut a = account(4);
        a.peers.iter_mut().for_each(|node| node.os = "linux".into());
        let found = Options { owners: vec![String::new()], systems: vec![Os::Linux], ..Options::default() };
        assert_eq!(options(&a), found);
        (a.peers[0].os, a.peers[3].exit_node_option) = (String::new(), true);
        assert_eq!((options(&a).systems, options(&a).exits), (vec![Os::Linux, Os::Other], true));
        (a.peers[0].owner, a.peers[1].owner) = ("zed@example.com".into(), "bob@example.com".into());
        a.peers[2].tags = vec!["tag:b".into(), "tag:a".into()];
        a.peers[3].tags = vec!["tag:a".into()];
        let options = options(&a);
        assert_eq!(options.owners, ["bob@example.com", "zed@example.com"], "nobody is mine");
        assert_eq!(options.tags, ["tag:a", "tag:b"]);
        let many = Account {
            peers: (0..500).map(|n| Node { owner: format!("u{n}"), ..node("n", "n", "", n, true) }).collect(),
            ..a
        };
        assert_eq!(filter::options(&many).owners.len(), MOST_OPTIONS);
    }

    #[test]
    fn groups_by_way_role_and_owner() {
        let mut a = account(10); // n10 offers an exit node
        a.peers[1].exit_node_option = true; // n2
        a.peers[2].tags = vec!["tag:x".into()];
        a.peers[3].owner = "bob@example.com".into();
        let p = places(&["n2", "n3"]);
        let t = data(&[("n2", "direct")]);
        let inputs = Inputs { current: true, traffic: Some(&t), places: Some(&p) };
        let plan = build(&a, inputs, &Filter::default());
        let names = |grouping| {
            let groups = groups(&a, &plan, grouping);
            groups
                .iter()
                .map(|g| {
                    let title = match &g.title {
                        Title::Message(id) => (*id).to_owned(),
                        Title::Text(text) => text.clone(),
                    };
                    format!("{title}:{}", g.devs.len())
                })
                .collect::<Vec<_>>()
        };
        assert_eq!(names(Grouping::Way), ["tmap-ring-direct:1", "tmap-ring-unknown:4", "tmap-ring-offline:5"]);
        // n2 and n3 route; n10 only offers an exit node.
        assert_eq!(names(Grouping::Role), ["tmap-role-routers:2", "tmap-role-exits:1", "tmap-role-others:7"]);
        assert_eq!(names(Grouping::Owner), ["tmap-owner-mine:8", "bob@example.com:1", "tag:x:1"]);
        assert_eq!(names(Grouping::State), ["tmap-state-used:1", "tmap-ring-unknown:4", "tmap-ring-offline:5"]);
        let mut systems = a.clone();
        systems.peers.iter_mut().for_each(|node| node.os = "linux".into());
        (systems.peers[0].os, systems.peers[1].os) = ("windows".into(), "a new one".into());
        let count = |g: &Group| (g.title.clone(), g.devs.len());
        let found: Vec<_> = groups(&systems, &plan, Grouping::System).iter().map(count).collect();
        let text = |text: &str| Title::Text(text.into());
        assert_eq!(found, [(text("Windows"), 1), (text("Linux"), 8), (Title::Message("tmap-os-other"), 1)]);
        for (grouping, _) in GROUPINGS {
            let grouped: usize = groups(&a, &plan, grouping).iter().map(|g| g.devs.len()).sum();
            assert_eq!(grouped, 10, "{grouping:?} has every device once");
        }
        // Without the routes nobody knows who routes.
        let unknown = Inputs { places: None, ..inputs };
        let plan = build(&a, unknown, &Filter::default());
        let roles: Vec<_> = groups(&a, &plan, Grouping::Role).iter().map(|g| g.devs.len()).collect();
        assert_eq!(roles, [2, 8], "the exit nodes n2 and n10, and the rest");
        assert!(plan.devs.iter().all(|d| d.router.is_none()));
    }

    #[test]
    fn a_long_group_is_closed_until_it_is_opened() {
        let a = account(OPEN_UP_TO * 2 + 1); // 40 online and 41 offline
        let inputs = Inputs { current: true, ..Inputs::default() };
        let plan = build(&a, inputs, &Filter::default());
        let g = groups(&a, &plan, Grouping::Way);
        let state = |choices: &HashMap<String, bool>| {
            let all = lines(&g, &plan, choices);
            let open: Vec<bool> =
                all.iter().filter_map(|l| if let Line::Group { open, .. } = l { Some(*open) } else { None }).collect();
            (open, all.len())
        };
        assert_eq!(state(&HashMap::new()), (vec![true, false], 2 + 40));
        let choices =
            HashMap::from([("way:tmap-ring-offline".to_owned(), true), ("way:tmap-ring-unknown".to_owned(), false)]);
        assert_eq!(state(&choices), (vec![false, true], 2 + 41));
    }

    #[test]
    fn the_routes_of_a_router_follow_it() {
        let a = account(3);
        let p = places(&["n2"]);
        let inputs = Inputs { current: true, places: Some(&p), ..Inputs::default() };
        let plan = build(&a, inputs, &Filter::default());
        let g = groups(&a, &plan, Grouping::Role);
        let all = lines(&g, &plan, &HashMap::new());
        let at = all.iter().position(|l| matches!(l, Line::Routes(_))).unwrap();
        assert!(matches!(all[at - 1], Line::Device(n) if a.peers[plan.devs[n].index].id == "n2"));
        assert_eq!(all.iter().filter(|l| matches!(l, Line::Routes(_))).count(), 1);
        let closed = HashMap::from([("role:router".to_owned(), false)]);
        assert!(!lines(&g, &plan, &closed).iter().any(|l| matches!(l, Line::Routes(_) | Line::Device(1))));
    }

    #[test]
    fn some_routes_in_one_line() {
        let routes: Vec<String> = (0..6).map(|n| format!("10.{n}.0.0/16")).collect();
        assert_eq!(routes_line(&routes[..2], 0), "10.0.0.0/16, 10.1.0.0/16");
        assert_eq!(routes_line(&routes, 3), "10.0.0.0/16, 10.1.0.0/16, 10.2.0.0/16, 10.3.0.0/16 +5");
        assert_eq!(routes_line(&[], 0), "");
    }
}
