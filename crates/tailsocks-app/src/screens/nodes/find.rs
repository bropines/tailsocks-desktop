//! Finding and sorting the devices of an account.

use std::sync::Arc;

use tailsocks_backend::{Account, Node, Snapshot};

use super::super::traffic::Data;
use super::{domain, os_name, short_name};

#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub enum Sort {
    /// Online devices first, then by name.
    #[default]
    State,
    Name,
}

/// A category of devices. Its tab is there only if it has any.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub enum Kind {
    #[default]
    All,
    Online,
    /// This user's, as far as tailscaled says it.
    Mine,
    /// From another tailnet, or of somebody who may only connect to ours.
    Shared,
    Tagged,
    /// The exit nodes of Mullvad.
    Mullvad,
    /// Exit nodes that are not Mullvad's.
    Own,
}

impl Kind {
    const DEVICES: &[Kind] = &[Kind::All, Kind::Online, Kind::Mine, Kind::Shared, Kind::Tagged, Kind::Mullvad];
    const EXIT_NODES: &[Kind] = &[Kind::Own, Kind::Mullvad];

    /// The message with its title.
    pub fn title(self) -> &'static str {
        match self {
            Kind::All => "devices-kind-all",
            Kind::Online => "devices-kind-online",
            Kind::Mine => "devices-kind-mine",
            Kind::Shared => "devices-kind-shared",
            Kind::Tagged => "devices-kind-tagged",
            Kind::Mullvad => "devices-kind-mullvad",
            Kind::Own => "devices-kind-own",
        }
    }

    fn has(self, node: &Node) -> bool {
        match self {
            Kind::All => true,
            Kind::Online => node.online,
            // The owner is empty for this user's devices and those with tags.
            Kind::Mine => node.owner.is_empty() && node.tags.is_empty() && node.shared.is_empty() && !is_mullvad(node),
            Kind::Shared => matches!(node.shared.as_str(), "in" | "out"),
            // Those of Mullvad have tags too, but there are hundreds of them.
            Kind::Tagged => !node.tags.is_empty() && !is_mullvad(node),
            Kind::Mullvad => is_mullvad(node),
            Kind::Own => !is_mullvad(node),
        }
    }

    /// Whether this device is in it. The layer does not say if it has tags.
    fn has_this(self) -> bool {
        matches!(self, Kind::All | Kind::Online | Kind::Mine)
    }
}

/// The layer tells Mullvad's exit nodes by their names too. It is only good
/// for a tab: without a DNS name a device has any name that it likes.
pub fn is_mullvad(node: &Node) -> bool {
    node.exit_node_option && node.name.ends_with(".mullvad.ts.net")
}

#[derive(Clone, Default, PartialEq)]
pub struct Filter {
    /// Every word must be in the name, an address, the OS, the owner, a tag,
    /// the program or the way to the device.
    pub search: String,
    pub kind: Kind,
    /// Nobody knows now which devices are online, so there is no tab for it.
    pub stale: bool,
    /// Only other devices that offer an exit node, and not this device.
    pub exit_nodes: bool,
    pub sort: Sort,
}

/// Why no device is shown.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Empty {
    /// There is no other one, whatever the filter is.
    NoDevices,
    /// See also [`Found::elsewhere`].
    NotFound,
}

#[derive(Debug, Default, PartialEq)]
pub struct Found {
    /// This device is found too. It comes first in every order.
    pub own: bool,
    /// Indexes in [`Account::peers`].
    pub peers: Vec<usize>,
    /// The categories with all their devices, whatever the search is. Without
    /// a choice there are none.
    pub kinds: Vec<(Kind, usize)>,
    /// What is shown: the chosen category if it has any devices.
    pub kind: Kind,
    /// How many devices that are not in this category the search finds.
    pub elsewhere: usize,
    pub empty: Option<Empty>,
}

/// What the device says about itself, so it is only good for showing. Versions
/// of TailSocks for Android before 5.4 called themselves something else.
pub fn is_tailsocks(node: &Node) -> bool {
    node.app == "tailsocks" || node.app == "tailscale-cli" && node.os.eq_ignore_ascii_case("linux")
}

/// The search also finds the way to a device if `traffic` is known.
pub fn find(account: &Account, filter: &Filter, traffic: Option<&Data>) -> Found {
    let domain = domain(account);
    let search = filter.search.to_lowercase();
    let words: Vec<&str> = search.split_whitespace().collect();
    let matches = |node: &Node| {
        if words.is_empty() {
            return true;
        }
        let mut text = String::with_capacity(160);
        let app = if is_tailsocks(node) { "tailsocks" } else { &node.app };
        let place = [&node.country, &node.country_code, &node.city, &node.city_code];
        let parts = [short_name(node, domain), os_name(&node.os), &node.owner, app];
        for part in parts.into_iter().chain(place.map(String::as_str)) {
            text.push_str(part);
            text.push(' ');
        }
        for part in node.ips.iter().chain(&node.tags) {
            text.push_str(part);
            text.push(' ');
        }
        if let Some(device) = traffic.and_then(|t| t.get(&node.id)).filter(|d| d.path != "idle") {
            text.push_str(&device.path.replace('_', " "));
            text.push(' ');
            text.push_str(&device.addr);
            text.push(' ');
            text.push_str(&device.relay_name);
        }
        let text = text.to_lowercase();
        // The domain is in nearly every name, so only a word with a dot means it.
        let full = node.name.to_lowercase();
        words.iter().all(|w| text.contains(w) || w.contains('.') && full.contains(w))
    };

    let exit_nodes = filter.exit_nodes;
    let own = account.node.as_ref().filter(|_| !exit_nodes);
    let others = || account.peers.iter().enumerate().filter(move |(_, n)| n.exit_node_option || !exit_nodes);
    let count =
        |kind: Kind| others().filter(|(_, n)| kind.has(n)).count() + usize::from(own.is_some() && kind.has_this());
    let kinds = if exit_nodes { Kind::EXIT_NODES } else { Kind::DEVICES };
    let kinds = kinds.iter().copied().filter(|kind| *kind != Kind::Online || !filter.stale);
    let mut kinds: Vec<_> = kinds.map(|kind| (kind, count(kind))).collect();
    kinds.retain(|(kind, count)| *kind == Kind::All || *count > 0);
    if kinds.len() < 2 {
        kinds.clear();
    }
    let chosen = kinds.iter().find(|(kind, _)| *kind == filter.kind).or(kinds.first());
    let kind = chosen.map_or(Kind::All, |(kind, _)| *kind);

    let (mut peers, mut found) = (Vec::new(), 0);
    for (i, node) in others().filter(|(_, node)| matches(node)) {
        found += 1;
        if kind.has(node) {
            peers.push(i);
        }
    }
    peers.sort_by_cached_key(|&i| {
        let node = &account.peers[i];
        (filter.sort == Sort::State && !node.online, short_name(node, domain).to_lowercase())
    });

    let own_found = own.is_some_and(matches);
    let own = own_found && kind.has_this();
    let empty = match () {
        _ if others().next().is_none() => Some(Empty::NoDevices),
        _ if own || !peers.is_empty() => None,
        _ => Some(Empty::NotFound),
    };
    let shown = peers.len() + usize::from(own);
    let elsewhere = if words.is_empty() { 0 } else { found + usize::from(own_found) - shown };
    Found { own, peers, kinds, kind, elsewhere, empty }
}

/// Keeps what was found until the devices or the filter change.
#[derive(Default)]
pub struct Cache {
    key: Option<(Arc<Snapshot>, String, Filter)>,
    /// Set it before the update, if it is known. Only a search uses it.
    pub traffic: Option<Arc<Data>>,
    searched: Option<Arc<Data>>,
    pub found: Found,
    /// The last update looked for something else: the list starts at its top.
    pub restart: bool,
}

impl Cache {
    /// `account` must be in `snapshot`. Says if it had to look again.
    pub fn update(&mut self, snapshot: &Arc<Snapshot>, account: &Account, filter: &Filter) -> bool {
        self.restart = !self.key.as_ref().is_some_and(|(_, a, f)| *a == account.id && f == filter);
        let traffic = self.traffic.clone().filter(|_| !filter.search.trim().is_empty());
        // Both hold what they point to, so its address cannot be used again.
        let same_traffic = match (&self.searched, &traffic) {
            (None, None) => true,
            (Some(a), Some(b)) => Arc::ptr_eq(a, b),
            _ => false,
        };
        let same = self.key.as_ref().is_some_and(|(s, ..)| Arc::ptr_eq(s, snapshot));
        if !self.restart && same && same_traffic {
            return false;
        }
        self.found = find(account, filter, traffic.as_deref());
        self.searched = traffic;
        self.key = Some((snapshot.clone(), account.id.clone(), filter.clone()));
        true
    }
}

#[cfg(test)]
mod tests {
    use super::super::testing::{account, node};
    use super::*;

    fn names(account: &Account, filter: &Filter) -> Vec<String> {
        names_with(account, filter, None)
    }

    fn find(account: &Account, filter: &Filter) -> Found {
        super::find(account, filter, None)
    }

    fn names_with(account: &Account, filter: &Filter, traffic: Option<&Data>) -> Vec<String> {
        let found = super::find(account, filter, traffic);
        found.peers.iter().map(|&i| short_name(&account.peers[i], domain(account)).to_owned()).collect()
    }

    fn search(text: &str) -> Filter {
        Filter { search: text.into(), ..Filter::default() }
    }

    fn few() -> Account {
        let peers = vec![
            node("n1", "Zeta", "windows", 1, true),
            node("n2", "alpha", "linux", 2, false),
            Node { exit_node_option: true, ..node("n3", "alpha-2", "macOS", 3, true) },
            Node { name: "shared.other.ts.net".into(), ..node("n4", "", "linux", 4, true) },
        ];
        Account { peers, ..account(0) }
    }

    #[test]
    fn names_lose_only_the_own_domain() {
        let a = few();
        assert_eq!(domain(&a), "example.ts.net");
        assert_eq!(short_name(&a.peers[0], domain(&a)), "Zeta");
        assert_eq!(short_name(&a.peers[3], domain(&a)), "shared.other.ts.net");
        let n = |name: &str| Node { name: name.into(), ..Node::default() };
        assert_eq!(short_name(&n("pc.myexample.ts.net"), "example.ts.net"), "pc.myexample.ts.net");
        assert_eq!(short_name(&n("no-domain"), ""), "no-domain");
        assert_eq!(short_name(&n("dot."), ""), "dot.");
        assert_eq!(short_name(&n(".example"), "example"), ".example");
    }

    #[test]
    fn sorts() {
        assert_eq!(names(&few(), &Filter::default()), ["alpha-2", "shared.other.ts.net", "Zeta", "alpha"]);
        let by_name = Filter { sort: Sort::Name, ..Filter::default() };
        assert_eq!(names(&few(), &by_name), ["alpha", "alpha-2", "shared.other.ts.net", "Zeta"]);
    }

    #[test]
    fn searches_names_addresses_and_systems() {
        let names = |text| names(&few(), &search(text));
        assert_eq!(names(" ALPHA "), ["alpha-2", "alpha"]);
        assert_eq!(names("alpha linux"), ["alpha"]);
        assert_eq!(names("macos"), ["alpha-2"]);
        assert_eq!(names("100.64.0.1"), ["Zeta"]);
        assert_eq!(names("a1e0::2"), ["alpha"]);
        assert_eq!(names("zeta.example.ts.net"), ["Zeta"]);
        assert!(names("example").is_empty(), "the domain alone is in every name");
        assert!(find(&few(), &search("laptop")).own);
        assert!(!find(&few(), &search("zeta")).own);
    }

    #[test]
    fn searches_the_country_and_the_city() {
        let mut a = few();
        a.peers[2].country = "Sweden".into();
        a.peers[2].city = "Gothenburg".into();
        a.peers[2].city_code = "GOT".into();
        for text in ["sweden", "GOTHENBURG", "got", "swe goth"] {
            assert_eq!(names(&a, &search(text)), ["alpha-2"], "{text}");
        }
        assert!(names(&a, &search("norway")).is_empty());
    }

    fn traffic() -> Data {
        let device = |id: &str, path: &str, addr: &str| tailsocks_backend::protocol::DeviceTraffic {
            id: id.into(),
            path: path.into(),
            addr: addr.into(),
            ..Default::default()
        };
        let devices = vec![
            device("n1", "direct", "192.0.2.7:41641"),
            device("n2", "idle", ""),
            device("n3", "relay", "fra"),
            device("n4", "peer_relay", "192.0.2.8:1"),
        ];
        Data::new(tailsocks_backend::protocol::Traffic { devices, ..Default::default() })
    }

    #[test]
    fn searches_the_details_and_the_way() {
        let mut a = few();
        a.peers[0].owner = "Bob@example.com".into();
        a.peers[1].tags = vec!["tag:server".into(), "tag:web".into()];
        a.peers[2].app = "tailsocks".into();
        // TailSocks for Android before 5.4, and something that only looks like it.
        a.peers[3].app = "tailscale-cli".into();
        let windows = Node { app: "tailscale-cli".into(), ..a.peers[0].clone() };
        assert!(is_tailsocks(&a.peers[3]) && !is_tailsocks(&windows) && !is_tailsocks(&a.peers[1]));
        assert_eq!(names(&a, &search("bob@")), ["Zeta"]);
        assert_eq!(names(&a, &search("tag:web linux")), ["alpha"]);
        assert_eq!(names(&a, &search("TailSocks")), ["alpha-2", "shared.other.ts.net"]);

        let traffic = traffic();
        let names = |text| names_with(&a, &search(text), Some(&traffic));
        assert_eq!(names("direct"), ["Zeta"]);
        assert_eq!(names("fra"), ["alpha-2"]);
        assert_eq!(names("192.0.2.7"), ["Zeta"]);
        assert_eq!(names("peer relay"), ["shared.other.ts.net"]);
        assert!(names_with(&a, &search("direct"), None).is_empty());
    }

    #[test]
    fn new_traffic_only_matters_for_a_search() {
        let snapshot = Arc::new(Snapshot { seq: 1, accounts: vec![few()], ..Snapshot::default() });
        let mut cache = Cache::default();
        cache.update(&snapshot, &snapshot.accounts[0], &search(""));
        cache.traffic = Some(Arc::new(traffic()));
        assert!(!cache.update(&snapshot, &snapshot.accounts[0], &search("")));
        assert!(cache.update(&snapshot, &snapshot.accounts[0], &search("direct")));
        assert!(!cache.update(&snapshot, &snapshot.accounts[0], &search("direct")));
        assert_eq!(cache.found.peers, [0]);
        cache.traffic = Some(Arc::new(Data::default()));
        assert!(cache.update(&snapshot, &snapshot.accounts[0], &search("direct")) && !cache.restart);
        assert!(cache.found.peers.is_empty());
    }

    fn of(kind: Kind) -> Filter {
        Filter { kind, ..Filter::default() }
    }

    /// One of each kind besides a plain one.
    fn all_kinds() -> Account {
        let peer = |id: &str, name: &str, online| node(id, name, "linux", 1, online);
        let tags = || vec!["tag:server".to_owned()];
        let mullvad = Node { exit_node_option: true, tags: tags(), ..peer("n4", "x", true) };
        let peers = vec![
            peer("n1", "mine", true),
            Node { owner: "bob@example.com".into(), shared: "in".into(), ..peer("n2", "bobs", false) },
            Node { exit_node_option: true, tags: tags(), ..peer("n3", "server", false) },
            Node { name: "se-got-wg-001.mullvad.ts.net".into(), ..mullvad },
            Node { owner: "carol@example.com".into(), ..peer("n5", "carols", true) },
            Node { shared: "out".into(), ..peer("n6", "visitor", false) },
        ];
        Account { peers, ..account(0) }
    }

    #[test]
    fn each_category_has_only_its_devices() {
        let a = all_kinds();
        let found = find(&a, &Filter::default());
        let kinds = [
            (Kind::All, 7),
            (Kind::Online, 4),
            (Kind::Mine, 2),
            (Kind::Shared, 2),
            (Kind::Tagged, 1),
            (Kind::Mullvad, 1),
        ];
        assert_eq!((found.kind, &*found.kinds), (Kind::All, &kinds[..]));
        for (kind, own, peers) in [
            (Kind::Online, true, vec![4, 0, 3]),
            (Kind::Mine, true, vec![0]),
            (Kind::Shared, false, vec![1, 5]),
            (Kind::Tagged, false, vec![2]),
            (Kind::Mullvad, false, vec![3]),
        ] {
            let found = find(&a, &of(kind));
            assert_eq!((found.kind, found.own, found.peers), (kind, own, peers));
            assert_eq!((found.elsewhere, found.empty), (0, None), "nothing is searched for");
        }
        // A name alone does not make a device an exit node of Mullvad.
        let named = Node { exit_node_option: false, ..a.peers[3].clone() };
        assert!(is_mullvad(&a.peers[3]) && !is_mullvad(&named) && !is_mullvad(&a.peers[2]));
    }

    #[test]
    fn a_category_without_devices_has_no_tab() {
        let mut a = all_kinds();
        a.peers.remove(3);
        let found = find(&a, &of(Kind::Mullvad));
        assert!(found.kinds.iter().all(|(kind, count)| *kind != Kind::Mullvad && *count > 0));
        assert_eq!((found.kind, found.peers.len()), (Kind::All, 5), "what was chosen is gone");
        let stale = find(&a, &Filter { stale: true, ..of(Kind::Online) });
        assert!(stale.kinds.iter().all(|(kind, _)| *kind != Kind::Online), "nobody knows which are online");
        assert_eq!((stale.kind, stale.peers.len()), (Kind::All, 5));
    }

    #[test]
    fn only_exit_nodes_of_mullvad_make_a_choice_of_exit_nodes() {
        let exits = |kind| Filter { exit_nodes: true, ..of(kind) };
        let found = find(&few(), &exits(Kind::All));
        let only = Found { peers: vec![2], ..Found::default() };
        assert_eq!(found, only, "one category is no choice, and this device is none");

        let mut a = all_kinds();
        let found = find(&a, &exits(Kind::All));
        assert_eq!(found.kinds, [(Kind::Own, 1), (Kind::Mullvad, 1)]);
        assert_eq!((found.kind, found.peers), (Kind::Own, vec![2]));
        assert_eq!(find(&a, &exits(Kind::Mullvad)).peers, [3]);
        let missed = find(&a, &Filter { search: "got".into(), ..exits(Kind::Own) });
        assert_eq!((missed.elsewhere, missed.empty), (1, Some(Empty::NotFound)));
        a.peers.remove(2);
        assert_eq!(find(&a, &exits(Kind::Own)).peers, [2], "all that are left");
    }

    #[test]
    fn says_why_it_is_empty_and_what_is_in_other_categories() {
        let shared = |text: &str| Filter { kind: Kind::Shared, ..search(text) };
        let mut a = all_kinds();
        let missed = find(&a, &shared("nothing"));
        assert_eq!((missed.elsewhere, missed.empty), (0, Some(Empty::NotFound)));
        let missed = find(&a, &shared("mine"));
        assert_eq!((missed.elsewhere, missed.empty, missed.kinds[0]), (1, Some(Empty::NotFound), (Kind::All, 7)));
        let found = find(&a, &shared("linux"));
        assert_eq!((found.peers.len(), found.elsewhere, found.empty), (2, 4, None));
        let this = find(&a, &shared("laptop"));
        assert_eq!((this.own, this.elsewhere, this.empty), (false, 1, Some(Empty::NotFound)));
        assert_eq!(find(&a, &search("laptop")).empty, None, "this device is found");
        a.peers.iter_mut().for_each(|p| p.exit_node_option = false);
        assert_eq!(find(&a, &Filter { exit_nodes: true, ..search("x") }).empty, Some(Empty::NoDevices));
        a.peers.clear();
        let found = find(&a, &search(""));
        assert!(found.own && found.empty == Some(Empty::NoDevices));
    }

    #[test]
    fn looks_again_only_after_a_change() {
        let other = Account { id: "a2".into(), ..few() };
        let mut snapshot = Arc::new(Snapshot { seq: 1, accounts: vec![few(), other], ..Snapshot::default() });
        let (mut cache, mut filter) = (Cache::default(), Filter::default());
        let mut update = |s: &Arc<Snapshot>, account: usize, f: &Filter| {
            let again = cache.update(s, &s.accounts[account], f);
            (again, cache.restart, cache.found.peers.len())
        };
        assert_eq!(update(&snapshot, 0, &filter), (true, true, 4));
        assert_eq!(update(&snapshot, 0, &filter), (false, false, 4));
        filter.search = "alpha".into();
        assert_eq!(update(&snapshot, 0, &filter), (true, true, 2));
        assert_eq!(update(&snapshot, 1, &filter), (true, true, 2));
        Arc::make_mut(&mut snapshot).accounts[1].peers.remove(1);
        assert_eq!(update(&snapshot, 1, &filter), (true, false, 1), "the list stays where it is");
        assert_eq!(update(&snapshot, 1, &filter), (false, false, 1));
    }
}
