//! What the user wants to see on the tailnet map, as plain data. It follows
//! `MapFilter` and `osFamily` of Android (ui/TailnetMapSchemes.kt at a9dae8cc)
//! with its tests: each part narrows the map, and within a part the choices
//! add up. What is not known never hides a device: a part that nobody knows
//! anything about now does nothing.

use std::collections::BTreeSet;

use tailsocks_backend::{Account, Node};

use super::super::nodes;
use super::super::traffic::Way;
use super::model::{Dev, Ring};

/// The ways to a device that can be chosen. One that is offline has none.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Path {
    Direct,
    Relay,
    PeerRelay,
    /// Nothing was sent to it lately, or the way is not known.
    Unknown,
}

pub const PATHS: [(Path, &str); 4] = [
    (Path::Direct, "tmap-ring-direct"),
    (Path::Relay, "tmap-path-relay"),
    (Path::PeerRelay, "tmap-path-peer"),
    (Path::Unknown, "tmap-ring-unknown"),
];

pub fn path_of(ring: Ring, way: Way) -> Option<Path> {
    match (ring, way) {
        (Ring::Offline, _) => None,
        (Ring::Unknown, _) => Some(Path::Unknown),
        (Ring::Direct, _) => Some(Path::Direct),
        (Ring::Relay, Way::PeerRelay(_)) => Some(Path::PeerRelay),
        (Ring::Relay, _) => Some(Path::Relay),
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
pub enum Os {
    Android,
    Ios,
    Windows,
    Mac,
    Linux,
    AppleTv,
    /// Another one, or the device does not say it.
    Other,
}

/// Their names, or the message for [`Os::Other`].
pub const SYSTEMS: [(Os, &str); 7] = [
    (Os::Android, "Android"),
    (Os::Ios, "iOS"),
    (Os::Windows, "Windows"),
    (Os::Mac, "macOS"),
    (Os::Linux, "Linux"),
    (Os::AppleTv, "tvOS"),
    (Os::Other, "tmap-os-other"),
];

/// What is in the name that the device says, in lower case. The first one
/// counts: "tvos" is not "ios", and "ipados" is.
const PARTS: [(&str, Os); 8] = [
    ("android", Os::Android),
    ("tvos", Os::AppleTv),
    ("ios", Os::Ios),
    ("ipados", Os::Ios),
    ("windows", Os::Windows),
    ("macos", Os::Mac),
    ("darwin", Os::Mac),
    ("linux", Os::Linux),
];

pub fn os_of(node: &Node) -> Os {
    let os = node.os.to_lowercase();
    PARTS.iter().find(|(part, _)| os.contains(part)).map_or(Os::Other, |(_, os)| *os)
}

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Filter {
    /// Every word must be in the name, an address or the system.
    pub query: String,
    /// Only devices that are online. Without current information it does
    /// nothing, because nobody knows which they are.
    pub online: bool,
    /// An owner as the layer names it. "" is this user's own devices.
    pub owner: Option<String>,
    pub tag: Option<String>,
    /// The same as for `online`, also without information about the traffic.
    pub paths: Vec<Path>,
    pub systems: Vec<Os>,
    /// Exit nodes, or subnet routers. With both, one of them is enough.
    pub exits: bool,
    pub routers: bool,
    /// Only devices with traffic now, or for which that is not known.
    pub busy: bool,
    /// Set by a group on the map, which leads to the devices that it holds.
    pub ring: Option<Ring>,
}

/// Puts it in or takes it out.
pub fn toggle<T: PartialEq>(all: &mut Vec<T>, one: T) {
    match all.iter().position(|other| *other == one) {
        Some(n) => _ = all.remove(n),
        None => all.push(one),
    }
}

impl Filter {
    pub fn is_empty(&self) -> bool {
        Filter { query: String::new(), ..self.clone() } == Filter::default() && self.query.trim().is_empty()
    }

    /// How many choices there are in the list of more filters.
    pub fn more(&self) -> usize {
        let one = [self.exits, self.routers, self.busy].into_iter().filter(|on| *on).count();
        self.paths.len() + self.systems.len() + one
    }

    /// `words` are those of the query, see [`Filter::words`]. `current` says
    /// that it is known what is online, and `ways` how traffic goes.
    pub fn matches(
        &self,
        node: &Node,
        domain: &str,
        words: &[String],
        dev: &Dev,
        (current, ways): (bool, bool),
    ) -> bool {
        let owner = |wanted: &str| match wanted {
            "" => node.owner.is_empty() && node.tags.is_empty() && node.shared.is_empty(),
            other => node.owner == other,
        };
        // A device that may be a router is not left out.
        let role = (self.exits && dev.exit) || (self.routers && dev.router != Some(false));
        (!self.online || !current || node.online)
            && self.owner.as_deref().is_none_or(owner)
            && self.tag.as_ref().is_none_or(|tag| node.tags.contains(tag))
            && self.ring.is_none_or(|wanted| wanted == dev.ring)
            && (self.paths.is_empty() || !ways || dev.path.is_some_and(|path| self.paths.contains(&path)))
            && (self.systems.is_empty() || self.systems.contains(&os_of(node)))
            && (role || !(self.exits || self.routers))
            && !(self.busy && dev.flow.is_quiet())
            && has_words(node, domain, words)
    }

    pub fn words(&self) -> Vec<String> {
        self.query.to_lowercase().split_whitespace().map(str::to_owned).collect()
    }
}

fn has_words(node: &Node, domain: &str, words: &[String]) -> bool {
    if words.is_empty() {
        return true;
    }
    let parts = [nodes::short_name(node, domain), nodes::os_name(&node.os), node.os.as_str()];
    let parts = parts.into_iter().chain(node.ips.iter().map(String::as_str));
    let text = parts.collect::<Vec<_>>().join(" ").to_lowercase();
    // The domain is in nearly every name, so only a word with a dot means it.
    let full = node.name.to_lowercase();
    words.iter().all(|word| text.contains(word) || (word.contains('.') && full.contains(word)))
}

/// What the devices have, so that a filter never offers what nobody has. At
/// most this many owners and tags, which is far more than a person can choose
/// from.
pub const MOST_OPTIONS: usize = 200;

#[derive(Debug, Default, PartialEq)]
pub struct Options {
    /// Sorted. "" is this user's own devices and comes first if there are any.
    pub owners: Vec<String>,
    pub tags: Vec<String>,
    /// In the order of [`SYSTEMS`].
    pub systems: Vec<Os>,
    pub exits: bool,
}

pub fn options(account: &Account) -> Options {
    let (mut owners, mut tags, mut systems) = (BTreeSet::new(), BTreeSet::new(), BTreeSet::new());
    let (mut mine, mut exits) = (false, false);
    for node in &account.peers {
        if !node.owner.is_empty() {
            owners.insert(node.owner.clone());
        } else if node.tags.is_empty() && node.shared.is_empty() {
            mine = true;
        }
        tags.extend(node.tags.iter().cloned());
        systems.insert(os_of(node));
        exits |= node.exit_node_option;
    }
    let owners = mine.then(String::new).into_iter().chain(owners).take(MOST_OPTIONS).collect();
    let tags = tags.into_iter().take(MOST_OPTIONS).collect();
    Options { owners, tags, systems: systems.into_iter().collect(), exits }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::{DevicePlace, DeviceTraffic, Places, SpeedReading, Traffic};

    use super::super::super::nodes::testing::{account, node};
    use super::super::super::{places, traffic};
    use super::super::model::{Inputs, build};
    use super::*;

    fn ids(account: &Account, inputs: Inputs, filter: &Filter) -> String {
        let plan = build(account, inputs, filter);
        plan.devs.iter().map(|dev| account.peers[dev.index].id.as_str()).collect::<Vec<_>>().join(",")
    }

    fn ways() -> traffic::Data {
        let device = |(id, path): (&str, &str)| DeviceTraffic {
            id: id.into(),
            path: path.into(),
            addr: "x".into(),
            ..Default::default()
        };
        let all = [("n2", "direct"), ("n4", "relay"), ("n6", "peer_relay"), ("n8", "a new one"), ("n1", "direct")];
        traffic::Data::new(Traffic { devices: all.map(device).to_vec(), ..Default::default() })
    }

    /// The cases of Android's test about systems.
    #[test]
    fn the_system_is_found_in_what_the_device_says() {
        for (os, expected) in [
            ("android", Os::Android),
            ("Linux (Android)", Os::Android),
            ("iOS", Os::Ios),
            ("iPadOS", Os::Ios),
            ("tvOS", Os::AppleTv),
            ("windows", Os::Windows),
            ("macOS", Os::Mac),
            ("darwin", Os::Mac),
            ("linux", Os::Linux),
            ("freebsd", Os::Other),
            ("", Os::Other),
        ] {
            assert_eq!(os_of(&node("n", "n", os, 1, true)), expected, "{os:?}");
        }
        assert!(
            SYSTEMS
                .iter()
                .zip(PATHS)
                .all(|((os, _), (path, _))| SYSTEMS[*os as usize].0 == *os && PATHS[path as usize].0 == path)
        );
    }

    #[test]
    fn choices_within_a_part_add_up_and_the_parts_narrow() {
        let mut a = account(8); // the even ones are online
        for (n, os) in ["windows", "linux", "linux", "android", "macOS", "", "linux", "windows"].iter().enumerate() {
            a.peers[n].os = (*os).into();
        }
        let t = ways();
        let inputs = Inputs { current: true, traffic: Some(&t), places: None };
        let found = |filter: Filter| ids(&a, inputs, &filter);
        let paths = |paths: &[Path]| Filter { paths: paths.to_vec(), ..Filter::default() };
        assert_eq!(found(paths(&[Path::Direct])), "n2", "n1 is offline, whatever its traffic says");
        assert_eq!(found(paths(&[Path::Relay, Path::PeerRelay])), "n4,n6");
        assert_eq!(found(paths(&[Path::Unknown])), "n8", "offline devices have no way");
        let systems = vec![Os::Linux, Os::Other];
        assert_eq!(found(Filter { systems: systems.clone(), ..Filter::default() }), "n2,n3,n6,n7");
        assert_eq!(found(Filter { systems, ..paths(&[Path::Direct, Path::Relay]) }), "n2");
        let mut both = paths(&[Path::Direct]);
        assert!(!both.is_empty() && both.more() == 1);
        toggle(&mut both.paths, Path::Relay);
        toggle(&mut both.paths, Path::Direct);
        assert_eq!(both.paths, [Path::Relay]);
    }

    #[test]
    fn what_is_not_known_hides_nothing() {
        let a = account(6);
        let (all, t) = ("n1,n2,n3,n4,n5,n6", ways());
        let filter = Filter { paths: vec![Path::Direct], ..Filter::default() };
        assert_eq!(ids(&a, Inputs { current: true, traffic: None, places: None }, &filter), all);
        assert_eq!(ids(&a, Inputs { current: false, traffic: Some(&t), places: None }, &filter), all);

        let routers = Filter { routers: true, ..Filter::default() };
        assert_eq!(ids(&a, Inputs { current: true, ..Inputs::default() }, &routers), all, "nobody knows who routes");
        let place = DevicePlace { id: "n3".into(), routes: vec!["10.0.0.0/8".into()], ..Default::default() };
        let places = places::Data::new(Places { devices: vec![place] });
        let known = Inputs { current: true, traffic: None, places: Some(&places) };
        assert_eq!(ids(&a, known, &routers), "n3");
        let mut exit = a.clone();
        exit.peers[4].exit_node_option = true;
        assert_eq!(ids(&exit, known, &Filter { exits: true, ..routers }), "n3,n5", "one of them is enough");
        assert_eq!(ids(&exit, known, &Filter { exits: true, ..Filter::default() }), "n5");
    }

    /// n2 has traffic, n4 has none, n6 began a new session, and the others
    /// are idle.
    #[test]
    fn only_devices_that_are_known_to_be_quiet_are_without_traffic() {
        let a = account(8);
        let filter = Filter { busy: true, ..Filter::default() };
        let answer = |at: i64, all: [(&str, i64, i64); 3]| {
            let device = |(id, rx, session): (&str, i64, i64)| {
                let path = "direct".into();
                DeviceTraffic { id: id.into(), path, rx, session, ..Default::default() }
            };
            let (clock, run) = ("c".into(), "r".into());
            let read = SpeedReading { clock, run, at, unix: at, within: 1, ..Default::default() };
            Traffic { devices: all.map(device).to_vec(), read }
        };
        let first = traffic::Data::new(answer(1, [("n2", 1, 7), ("n4", 5, 7), ("n6", 5, 7)]));
        let second = answer(5_000_001, [("n2", 9, 7), ("n4", 5, 7), ("n6", 99, 8)]);
        let both = traffic::Data::after(Some(&first), second);
        let known = Inputs { current: true, traffic: Some(&both), places: None };
        assert_eq!(ids(&a, known, &filter), "n2,n6");
        assert_eq!(build(&a, known, &filter).time, Some(5_000_000));
        let all = "n1,n2,n3,n4,n5,n6,n7,n8";
        let unknown = Inputs { traffic: Some(&first), ..known };
        assert_eq!((ids(&a, unknown, &filter).as_str(), build(&a, unknown, &filter).time), (all, None));
        assert_eq!(ids(&a, Inputs { current: false, ..known }, &filter), all, "nothing is current");
    }

    #[test]
    fn every_word_is_in_the_name_an_address_or_the_system() {
        let mut a = account(3);
        a.peers.iter_mut().for_each(|node| node.os = "linux".into());
        a.peers[1].os = "windows".into();
        let found = |query: &str| {
            let filter = Filter { query: query.into(), ..Filter::default() };
            assert_eq!(filter.is_empty(), query.trim().is_empty());
            ids(&a, Inputs::default(), &filter)
        };
        assert_eq!(found("  "), "n1,n2,n3");
        assert_eq!(found("HOST-0002"), "n2");
        assert_eq!(found("host windows"), "n2");
        assert_eq!(found("100.64.0.3"), "n3");
        assert_eq!(found("host-0001.example"), "n1");
        assert_eq!(found("example"), "", "the domain is in every name");
    }
}
