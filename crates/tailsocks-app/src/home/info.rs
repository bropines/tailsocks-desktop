//! What a tile says beyond its two lines: a few devices, the last network
//! test, DNS, what is shared. Plain functions of the snapshot and of answers
//! of the layer. Drawing is in `screens/home/extra.rs`, and the questions
//! are asked in `screens/home/probes.rs`, only while a tile can be seen.
//!
//! Nothing here says more than the answer: what it does not say is not known,
//! and never "fine".

use std::collections::HashMap;

use tailsocks_backend::diagnostics::{Health, Logs};
use tailsocks_backend::protocol::{DeviceTraffic, Dns, Exposure, Netcheck, Traffic};
use tailsocks_backend::{Account, Node};

use crate::design::{OsIcon, Tone, os_icons};
use crate::i18n::I18n;
use crate::screens::nodes;

/// How many devices a tile lists.
pub const PEERS: usize = 3;
/// How many the list next to the big button has.
pub const ACTIVE: usize = 8;
/// How many exit nodes the quick menu has. The selected one is always there.
pub const EXIT_CHOICES: usize = 12;
/// How many dots the small map has.
pub const DOTS: usize = 60;

/// One line under the texts of a tile.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Line {
    /// Of the dot before it. `Plain` has no dot.
    pub tone: Tone,
    pub text: String,
    /// At the right, weak.
    pub tag: String,
    /// It stays the same when its texts change, for its motion.
    pub key: String,
    /// What its button copies. Empty is no button.
    pub copy: String,
    /// The system of a device: its icon, in the colour of `tone`, is before
    /// the text and replaces the dot.
    pub os: Option<OsIcon>,
}

/// A point of the small map: `x` and `y` from -1 to 1, this device at 0.
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Dot {
    pub x: f32,
    pub y: f32,
    pub tone: Tone,
    /// This device, or the selected exit node.
    pub big: bool,
}

/// What is drawn under the texts.
#[derive(Clone, Debug, Default, PartialEq)]
pub enum Extra {
    #[default]
    None,
    Lines(Vec<Line>),
    /// From 0 to 1, with a line under it.
    Progress(f32, Line),
    Dots(Vec<Dot>),
}

/// The answers that a tile of one account can use. `None` is not known: not
/// asked yet, an old answer, a failure or no layer.
#[derive(Clone, Copy, Debug, Default)]
pub struct Known<'a> {
    pub traffic: Option<&'a Traffic>,
    pub dns: Option<&'a Dns>,
    pub exposure: Option<&'a Exposure>,
    pub logs: Option<&'a Logs>,
    pub netcheck: Option<&'a Netcheck>,
    /// Why the last question failed, for the tooltip.
    pub problem: &'a str,
}

/// An amount of bytes, in the words of the files page.
pub fn size(i18n: &I18n, bytes: i64) -> String {
    let mut value = bytes.max(0) as f64;
    let mut unit = "files-size-b";
    for next in ["files-size-kb", "files-size-mb", "files-size-gb"] {
        if value < 1000.0 {
            break;
        }
        (value, unit) = (value / 1000.0, next);
    }
    let digits = usize::from(unit != "files-size-b" && value < 100.0);
    i18n.tf(unit, &[("n", format!("{value:.digits$}").into())])
}

fn by_id(traffic: Option<&Traffic>) -> HashMap<&str, &DeviceTraffic> {
    traffic.map(|t| t.devices.iter().map(|d| (d.id.as_str(), d)).collect()).unwrap_or_default()
}

fn bytes(device: Option<&&DeviceTraffic>) -> i64 {
    device.map_or(0, |d| d.rx.max(0) + d.tx.max(0))
}

/// The devices that matter most now: those with traffic, the most first, then
/// the others online by name, then the offline ones seen last first.
pub fn pick<'a>(peers: &'a [Node], traffic: Option<&Traffic>, most: usize) -> Vec<&'a Node> {
    let traffic = by_id(traffic);
    let mut all: Vec<&Node> = peers.iter().collect();
    all.sort_by(|a, b| {
        let (ta, tb) = (bytes(traffic.get(a.id.as_str())), bytes(traffic.get(b.id.as_str())));
        let group = |node: &Node, bytes: i64| match (bytes > 0, node.online) {
            (true, _) => 0,
            (false, true) => 1,
            (false, false) => 2,
        };
        group(a, ta)
            .cmp(&group(b, tb))
            .then(tb.cmp(&ta))
            .then_with(|| if a.online { a.name.cmp(&b.name) } else { b.last_seen.cmp(&a.last_seen) })
            .then_with(|| a.name.cmp(&b.name))
    });
    all.truncate(most);
    all
}

/// How many devices there is a way to now: directly, and through a relay.
/// Only the answer about the traffic knows it.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Ways {
    pub direct: usize,
    pub relayed: usize,
}

pub fn ways(traffic: &Traffic) -> Ways {
    let count = |paths: &[&str]| traffic.devices.iter().filter(|d| paths.contains(&d.path.as_str())).count();
    Ways { direct: count(&["direct"]), relayed: count(&["relay", "peer_relay"]) }
}

/// "1 direct · 2 via relays", or empty without any.
pub fn ways_text(i18n: &I18n, ways: Ways) -> String {
    let direct = (ways.direct > 0).then(|| i18n.tf("home-info-direct-count", &[("count", ways.direct.into())]));
    let relayed = (ways.relayed > 0).then(|| i18n.tf("home-info-relayed-count", &[("count", ways.relayed.into())]));
    nodes::join(&[direct.unwrap_or_default(), relayed.unwrap_or_default()])
}

/// How the way to a device goes, in a few words.
fn way(i18n: &I18n, device: &DeviceTraffic) -> String {
    match device.path.as_str() {
        "direct" => i18n.t("home-info-direct"),
        "relay" => i18n.tf("home-info-relay", &[("where", nodes::region(&device.addr, &device.relay_name).into())]),
        "peer_relay" => i18n.t("home-info-peer-relay"),
        _ => String::new(), // idle, or something new
    }
}

/// A device in a list: its state as the dot, and how it is reached or when
/// it was seen.
pub fn peer_line(i18n: &I18n, node: &Node, domain: &str, traffic: Option<&Traffic>) -> Line {
    let device = traffic.and_then(|t| t.devices.iter().find(|d| d.id == node.id));
    let tag = match device {
        Some(device) if node.online => nodes::join(&[way(i18n, device), traffic_text(i18n, device)]),
        _ if node.online => String::new(),
        _ if node.last_seen > 0 => crate::screens::ping::ago(i18n, node.last_seen),
        _ => i18n.t("home-info-offline"),
    };
    let tone = if node.online { Tone::Good } else { Tone::Idle };
    Line {
        tone,
        text: nodes::short_name(node, domain).to_owned(),
        tag,
        key: node.id.clone(),
        os: Some(os_icons::of(&node.os, "")),
        ..Line::default()
    }
}

fn traffic_text(i18n: &I18n, device: &DeviceTraffic) -> String {
    let all = device.rx.max(0) + device.tx.max(0);
    if all > 0 { size(i18n, all) } else { String::new() }
}

/// Where a device says it is, or empty.
pub fn place(node: &Node) -> String {
    let parts = [node.city.trim(), node.country.trim()];
    parts.into_iter().filter(|part| !part.is_empty()).collect::<Vec<_>>().join(", ")
}

/// An exit node in the quick menu. `node` "" is none.
#[derive(Clone, Debug, PartialEq)]
pub struct Choice {
    pub node: String,
    pub name: String,
    pub online: bool,
    pub selected: bool,
}

/// The exit nodes of the quick menu, and whether there are more than it has.
/// None is first. The selected one is there even if it is gone.
pub fn exit_choices(account: &Account, most: usize) -> (Vec<Choice>, bool) {
    let domain = nodes::domain(account);
    let mut found: Vec<&Node> = account.peers.iter().filter(|p| p.exit_node_option).collect();
    found.sort_by_key(|p| (p.id != account.exit_node, !p.online, p.name.clone()));
    let more = found.len() > most;
    found.truncate(most);
    found.sort_by_key(|p| (!p.online, p.name.clone()));
    let none =
        Choice { node: String::new(), name: String::new(), online: true, selected: account.exit_node.is_empty() };
    let mut all = vec![none];
    if !account.exit_node.is_empty() && !found.iter().any(|p| p.id == account.exit_node) {
        let name = account.exit_node.clone();
        all.push(Choice { node: name.clone(), name, online: false, selected: true });
    }
    all.extend(found.into_iter().map(|p| Choice {
        node: p.id.clone(),
        name: nodes::short_name(p, domain).to_owned(),
        online: p.online,
        selected: p.id == account.exit_node,
    }));
    (all, more)
}

/// What the last network test found. `None` is no test yet.
pub fn netcheck(i18n: &I18n, check: Option<&Netcheck>) -> (Tone, String, String) {
    let Some(check) = check else {
        return (Tone::Plain, i18n.t("home-info-not-measured"), i18n.t("home-info-measure-hint"));
    };
    let ago = crate::screens::ping::ago(i18n, check.at);
    match check.status.as_str() {
        "done" => {}
        "no_relays" => return (Tone::Warn, i18n.t("net-no-relays"), ago),
        "no_report" => return (Tone::Warn, i18n.t("net-no-report"), ago),
        _ => return (Tone::Unknown, i18n.t("net-not-understood"), ago),
    }
    let (tone, value) = match check.udp {
        Some(true) => (Tone::Good, i18n.t("home-info-udp")),
        Some(false) => (Tone::Warn, i18n.t("home-info-udp-blocked")),
        None => (Tone::Unknown, i18n.t("home-info-udp-unknown")),
    };
    let nat = match check.hard_nat {
        Some(true) => i18n.t("home-info-nat-hard"),
        Some(false) => i18n.t("home-info-nat-easy"),
        None => String::new(),
    };
    // The nearest is first, see `Netcheck::relays`.
    let nearest = check.relays.iter().find(|relay| relay.latency_ms.is_some()).map(|relay| {
        let name = if relay.name.is_empty() { relay.code.clone() } else { relay.name.clone() };
        let ms = crate::screens::ping::millis(i18n, relay.latency_ms.unwrap_or_default());
        format!("{} {ms}", crate::screens::ping::short(&name))
    });
    (tone, value, nodes::join(&[nat, nearest.unwrap_or_default(), ago]))
}

/// MagicDNS, who answers the other names, and the split DNS.
pub fn dns(i18n: &I18n, dns: &Dns) -> (Tone, String, String, Vec<Line>) {
    if dns.off {
        return (Tone::Idle, i18n.t("home-info-dns-off"), i18n.t("home-info-dns-off-hint"), Vec::new());
    }
    let value = i18n.t(if dns.magic_dns { "home-info-magic-on" } else { "home-info-magic-off" });
    let who = match dns.proxies.as_str() {
        "tailscaled" => i18n.t("home-info-dns-tailscaled"),
        "doh" => i18n.t("home-info-dns-doh"),
        "system" => i18n.t("home-info-dns-system"),
        "exit" => i18n.t("home-info-dns-exit"),
        "exit_or_system" => i18n.t("home-info-dns-exit-or-system"),
        _ => i18n.t("home-unknown"),
    };
    let mut lines = Vec::new();
    if let Some(first) = dns.servers.first() {
        let text = if dns.servers.len() > 1 {
            i18n.tf(
                "home-info-dns-servers",
                &[("name", first.addr.as_str().into()), ("count", (dns.servers.len() - 1).into())],
            )
        } else {
            first.addr.clone()
        };
        lines.push(Line { text, key: "servers".into(), ..Line::default() });
    }
    if !dns.routes.is_empty() {
        let text = i18n.tf("home-info-dns-split", &[("count", dns.routes.len().into())]);
        let tag = dns.routes.first().map(|route| route.domain.clone()).unwrap_or_default();
        lines.push(Line { text, tag, key: "split".into(), ..Line::default() });
    }
    let tone = if dns.cut { Tone::Unknown } else { Tone::Plain };
    (tone, value, who, lines)
}

/// What this device makes reachable: its subnets, what it shares, and
/// whether anything is open to the internet.
pub fn exposure(i18n: &I18n, exposure: &Exposure) -> (Tone, String, String, Vec<Line>) {
    let serve = exposure.serve.as_ref();
    let shared = serve.map(|serve| serve.entries.len());
    let funnel = serve.map(|serve| serve.entries.iter().any(|entry| entry.internet));
    let routes = exposure.node.as_ref().map(|node| node.routes.len());
    let (tone, value) = match (shared, funnel) {
        (Some(_), Some(true)) => (Tone::Warn, i18n.t("home-info-funnel-on")),
        (Some(0), _) => (Tone::Plain, i18n.t("home-info-shared-none")),
        (Some(count), _) => (Tone::Plain, i18n.tf("home-info-shared", &[("count", count.into())])),
        (None, _) => (Tone::Unknown, i18n.t("home-unknown")),
    };
    let detail = match (shared, funnel) {
        (Some(count), Some(true)) => i18n.tf("home-info-shared", &[("count", count.into())]),
        _ => String::new(),
    };
    let mut lines = Vec::new();
    match routes {
        Some(0) => {}
        Some(count) => {
            let tag = exposure.node.as_ref().and_then(|node| node.routes.first()).cloned().unwrap_or_default();
            let text = i18n.tf("home-info-routes", &[("count", count.into())]);
            lines.push(Line { text, tag, key: "routes".into(), ..Line::default() });
        }
        None => lines.push(Line {
            tone: Tone::Unknown,
            text: i18n.t("home-info-routes-unknown"),
            key: "routes".into(),
            ..Line::default()
        }),
    }
    if let Some(serve) = serve.filter(|serve| !serve.funnel.ports.is_empty()) {
        let ports: Vec<String> = serve.funnel.ports.iter().map(u16::to_string).collect();
        let text = i18n.tf("home-info-funnel-ports", &[("name", ports.join(", ").into())]);
        lines.push(Line { text, key: "funnel".into(), ..Line::default() });
    }
    (tone, value, detail, lines)
}

/// The newest line of a log without private data, without the time at its
/// beginning, and without what cannot be shown. `None` if there is none.
pub fn last_line(logs: &Logs) -> Option<String> {
    let line = logs.lines.iter().rev().map(|line| line.get(true).trim()).find(|line| !line.is_empty())?;
    // tailscaled writes "2026/11/30 21:54:02 " first.
    let mut words = line.splitn(3, ' ');
    let (date, time, rest) = (words.next(), words.next(), words.next());
    let dated = date.is_some_and(|d| d.len() == 10 && d.as_bytes()[4] == b'/')
        && time.is_some_and(|t| t.len() >= 8 && t.as_bytes()[2] == b':');
    let text = if dated { rest.unwrap_or_default() } else { line };
    let shown: String = text.chars().filter(|c| !c.is_control()).collect();
    let shown = without_colours(&shown);
    (!shown.trim().is_empty()).then(|| shown.trim().to_owned())
}

/// Without terminal colours such as "[31m", also when they were written out
/// as "\\x1b[31m".
fn without_colours(text: &str) -> String {
    let mut out = text.replace("\\x1b", "");
    let mut from = 0;
    while let Some(start) = out[from..].find('[').map(|at| from + at) {
        let rest = &out[start + 1..];
        match rest.find(|c: char| !(c.is_ascii_digit() || c == ';')) {
            Some(n) if n > 0 && rest[n..].starts_with('m') => out.replace_range(start..start + n + 2, ""),
            _ => from = start + 1,
        }
    }
    out
}

/// How many warnings tailscaled has, and the first one.
pub fn health(i18n: &I18n, health: &[Health]) -> (Tone, String, String) {
    match health.first() {
        None => (Tone::Plain, i18n.t("home-info-no-warnings"), String::new()),
        Some(first) => {
            let worst = health.iter().any(|h| h.severity == "high");
            let tone = if worst { Tone::Bad } else { Tone::Warn };
            let title = if first.title.is_empty() { first.code.clone() } else { first.title.clone() };
            (tone, i18n.tf("home-info-warnings", &[("count", health.len().into())]), title)
        }
    }
}

/// Places for the small map of the tailnet: this device in the middle, the
/// others around it, the online ones nearer. The same devices always have
/// the same places.
pub fn dots(account: &Account, most: usize) -> Vec<Dot> {
    let mut all = vec![Dot { x: 0.0, y: 0.0, tone: Tone::Info, big: true }];
    let mut peers: Vec<&Node> = account.peers.iter().collect();
    peers.sort_by(|a, b| b.online.cmp(&a.online).then_with(|| a.name.cmp(&b.name)));
    peers.truncate(most);
    let count = peers.len().max(1) as f32;
    for (n, peer) in peers.iter().enumerate() {
        // A spiral at the golden angle fills the round evenly.
        let part = (n as f32 + 0.5) / count;
        let radius = 0.3 + 0.7 * part.sqrt();
        let angle = n as f32 * 2.399_963 + seed(&peer.id);
        let exit = peer.id == account.exit_node && !account.exit_node.is_empty();
        let tone = if exit {
            Tone::Busy
        } else if peer.online {
            Tone::Good
        } else {
            Tone::Idle
        };
        all.push(Dot { x: radius * angle.cos(), y: radius * angle.sin(), tone, big: exit });
    }
    all
}

/// A small turn that depends only on the ID.
fn seed(id: &str) -> f32 {
    let sum = id.bytes().fold(0u32, |sum, b| sum.wrapping_mul(31).wrapping_add(u32::from(b)));
    (sum % 628) as f32 / 1000.0
}

/// The ways an account can carry the traffic of programs. The switch for
/// them is in [`crate::home::mode`].
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Mode {
    Proxy,
    TunHev,
    TunNative,
}

impl Mode {
    pub const ALL: [Mode; 3] = [Mode::Proxy, Mode::TunHev, Mode::TunNative];

    pub fn text(self) -> &'static str {
        match self {
            Mode::Proxy => "home-info-mode-proxy",
            Mode::TunHev => "home-info-mode-hev",
            Mode::TunNative => "home-info-mode-native",
        }
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::diagnostics::LogLine;
    use tailsocks_backend::protocol::{DnsRoute, DnsServer, ExposedNode, Relay, Serve, ServeEntry, ServeFunnel};

    use super::*;

    fn en() -> I18n {
        I18n::new(Some("en"))
    }

    fn node(id: &str, online: bool, last_seen: i64) -> Node {
        Node { id: id.into(), name: format!("{id}.ts.example"), online, last_seen, ..Node::default() }
    }

    fn device(id: &str, path: &str, rx: i64) -> DeviceTraffic {
        DeviceTraffic { id: id.into(), path: path.into(), addr: "fra".into(), rx, ..DeviceTraffic::default() }
    }

    #[test]
    fn a_device_line_has_the_icon_of_its_system() {
        let i18n = en();
        let mut mac = node("m", true, 0);
        mac.os = "macOS".into();
        assert_eq!(peer_line(&i18n, &mac, "ts.example", None).os, Some(OsIcon::Apple));
        assert_eq!(peer_line(&i18n, &node("u", true, 0), "ts.example", None).os, Some(OsIcon::Generic));
    }

    #[test]
    fn the_busiest_devices_come_first_then_online_then_seen_last() {
        let peers = [node("c", true, 0), node("old", false, 100), node("a", true, 0), node("new", false, 900)];
        let traffic =
            Traffic { devices: vec![device("c", "direct", 10), device("a", "relay", 500)], ..Traffic::default() };
        let ids = |traffic: Option<&Traffic>, most| {
            pick(&peers, traffic, most).iter().map(|n| n.id.clone()).collect::<Vec<_>>()
        };
        assert_eq!(ids(Some(&traffic), 9), ["a", "c", "new", "old"]);
        assert_eq!(ids(None, 9), ["a", "c", "new", "old"], "by name without traffic");
        assert_eq!(ids(None, 3), ["a", "c", "new"]);
        let idle = Traffic { devices: vec![device("c", "direct", 0)], ..Traffic::default() };
        assert_eq!(ids(Some(&idle), 1), ["a"], "no bytes is no activity");
    }

    #[test]
    fn ways_count_only_what_the_traffic_says() {
        let traffic = Traffic {
            devices: vec![
                device("a", "direct", 1),
                device("b", "relay", 1),
                device("c", "peer_relay", 1),
                device("d", "idle", 0),
                device("e", "something new", 1),
            ],
            ..Traffic::default()
        };
        assert_eq!(ways(&traffic), Ways { direct: 1, relayed: 2 });
        assert_eq!(ways_text(&en(), ways(&traffic)), "1 direct · 2 via relays");
        assert_eq!(ways_text(&en(), Ways::default()), "");
    }

    #[test]
    fn a_device_line_says_how_it_is_reached_or_when_it_was_seen() {
        let i18n = en();
        let traffic = Traffic { devices: vec![device("a", "relay", 2_500_000)], ..Traffic::default() };
        let line = peer_line(&i18n, &node("a", true, 0), "ts.example", Some(&traffic));
        assert_eq!((line.tone, line.text.as_str(), line.tag.as_str()), (Tone::Good, "a", "relay fra · 2.5 MB"));
        let seen = crate::screens::device::now() - 3 * 3600;
        let line = peer_line(&i18n, &node("b", false, seen), "ts.example", None);
        assert_eq!((line.tone, line.tag.as_str()), (Tone::Idle, "3 h ago"));
        assert_eq!(peer_line(&i18n, &node("c", false, 0), "", None).tag, "Offline");
        assert_eq!(peer_line(&i18n, &node("d", true, 0), "", None).tag, "", "nothing is made up");
    }

    #[test]
    fn the_quick_menu_always_has_none_and_the_selected_node() {
        let exit = |id: &str, online| Node { exit_node_option: true, ..node(id, online, 0) };
        let mut account =
            Account { peers: (0..20).map(|n| exit(&format!("n{n:02}"), n % 2 == 0)).collect(), ..Account::default() };
        account.exit_node = "n19".into();
        let (all, more) = exit_choices(&account, 5);
        assert!(more && all.len() == 6 && all[0].node.is_empty() && !all[0].selected);
        assert!(all.iter().any(|c| c.node == "n19" && c.selected && !c.online), "the selected one has room");
        assert!(all[1].online, "online ones first");
        account.exit_node = "gone".into();
        let (all, _) = exit_choices(&account, 5);
        assert!(all.iter().any(|c| c.node == "gone" && c.selected));
        account.exit_node.clear();
        assert!(exit_choices(&account, 50).0[0].selected);
        assert!(!exit_choices(&account, 50).1);
    }

    #[test]
    fn the_network_test_says_only_what_was_measured() {
        let i18n = en();
        assert_eq!(netcheck(&i18n, None).1, "Not measured yet");
        let relay = |name: &str, ms| Relay { name: name.into(), code: "x".into(), latency_ms: ms, ..Relay::default() };
        let mut check = Netcheck {
            status: "done".into(),
            at: crate::screens::device::now() - 300,
            udp: Some(true),
            hard_nat: Some(false),
            relays: vec![relay("Nowhere", None), relay("Amsterdam", Some(12.1))],
            ..Netcheck::default()
        };
        assert_eq!(
            netcheck(&i18n, Some(&check)),
            (Tone::Good, "UDP works".into(), "Easy NAT · Amsterdam 12 ms · 5 min ago".into())
        );
        check.udp = None;
        check.hard_nat = None;
        check.relays.clear();
        assert_eq!(netcheck(&i18n, Some(&check)), (Tone::Unknown, "UDP: not known".into(), "5 min ago".into()));
        check.udp = Some(false);
        assert_eq!(netcheck(&i18n, Some(&check)).0, Tone::Warn);
        check.status = "something new".into();
        assert_eq!(netcheck(&i18n, Some(&check)).0, Tone::Unknown);
    }

    #[test]
    fn dns_says_who_answers() {
        let i18n = en();
        let server = |addr: &str| DnsServer { addr: addr.into(), ..DnsServer::default() };
        let mut all = Dns {
            magic_dns: true,
            servers: vec![server("192.0.2.53"), server("9.9.9.9")],
            routes: vec![DnsRoute { domain: "corp.example".into(), servers: vec![] }],
            proxies: "exit".into(),
            ..Dns::default()
        };
        let (tone, value, detail, lines) = dns(&i18n, &all);
        assert_eq!((tone, value.as_str(), detail.as_str()), (Tone::Plain, "MagicDNS on", "Through the exit node"));
        assert_eq!(lines[0].text, "192.0.2.53 and 1 more");
        assert_eq!((lines[1].text.as_str(), lines[1].tag.as_str()), ("Split DNS: 1 domain", "corp.example"));
        all.proxies = "tailscaled".into();
        assert_eq!(dns(&i18n, &all).2, "Proxies: Tailscale DNS");
        all.proxies = "doh".into();
        assert_eq!(dns(&i18n, &all).2, "Proxies: your DNS-over-HTTPS");
        all.proxies = "something new".into();
        assert_eq!(dns(&i18n, &all).2, "Unknown");
        all.cut = true;
        assert_eq!(dns(&i18n, &all).0, Tone::Unknown, "something is missing");
        assert_eq!(dns(&i18n, &Dns { off: true, ..all }).0, Tone::Idle);
    }

    #[test]
    fn exposure_never_says_nothing_when_it_is_not_known() {
        let i18n = en();
        let unknown = exposure(&i18n, &Exposure::default());
        assert_eq!((unknown.0, unknown.1.as_str()), (Tone::Unknown, "Unknown"));
        assert_eq!(unknown.3[0].tone, Tone::Unknown);
        let entry = |internet| ServeEntry { internet, ..ServeEntry::default() };
        let serve = Serve {
            entries: vec![entry(false), entry(true)],
            funnel: ServeFunnel { ports: vec![443], ..ServeFunnel::default() },
            ..Serve::default()
        };
        let node = ExposedNode { routes: vec!["192.168.1.0/24".into()], ..ExposedNode::default() };
        let all = Exposure { serve: Some(serve), node: Some(node), ..Exposure::default() };
        let (tone, value, detail, lines) = exposure(&i18n, &all);
        assert_eq!((tone, value.as_str(), detail.as_str()), (Tone::Warn, "Open to the internet", "2 shared"));
        assert_eq!((lines[0].text.as_str(), lines[0].tag.as_str()), ("1 subnet", "192.168.1.0/24"));
        assert_eq!(lines[1].text, "Funnel ports: 443");
        let nothing =
            Exposure { serve: Some(Serve::default()), node: Some(ExposedNode::default()), ..Exposure::default() };
        let (tone, value, _, lines) = exposure(&i18n, &nothing);
        assert_eq!((tone, value.as_str(), lines.len()), (Tone::Plain, "Nothing shared", 0));
    }

    #[test]
    fn the_last_log_line_has_no_private_data_and_no_time() {
        let line = |text: &str, hidden: &str| LogLine { text: text.into(), hidden: hidden.into() };
        let logs = Logs {
            lines: vec![
                line("2026/11/30 21:54:00 login: alice@example.com", "2026/11/30 21:54:00 login: [email]"),
                line("  ", ""),
            ],
            ..Logs::default()
        };
        assert_eq!(last_line(&logs).as_deref(), Some("login: [email]"));
        let colour =
            Logs { lines: vec![line("2026/11/30 21:54:02 netcheck: timeout \x1b[31m", "")], ..Logs::default() };
        assert_eq!(last_line(&colour).as_deref(), Some("netcheck: timeout"));
        let written =
            Logs { lines: vec![line("2026/11/30 21:54:02 netcheck: \\x1b[1;31mtimeout", "")], ..Logs::default() };
        assert_eq!(last_line(&written).as_deref(), Some("netcheck: timeout"));
        let brackets = Logs { lines: vec![line("peers [a b]", "")], ..Logs::default() };
        assert_eq!(last_line(&brackets).as_deref(), Some("peers [a b]"), "only colours");
        let plain = Logs { lines: vec![line("no time here", "")], ..Logs::default() };
        assert_eq!(last_line(&plain).as_deref(), Some("no time here"));
        assert_eq!(last_line(&Logs::default()), None);
    }

    #[test]
    fn health_counts_and_names_the_first_warning() {
        let i18n = en();
        let warning = |severity: &str, title: &str| Health {
            severity: severity.into(),
            title: title.into(),
            code: "c".into(),
            ..Health::default()
        };
        assert_eq!(health(&i18n, &[]).0, Tone::Plain);
        let (tone, value, detail) = health(&i18n, &[warning("medium", "No relay"), warning("high", "")]);
        assert_eq!((tone, value.as_str(), detail.as_str()), (Tone::Bad, "2 warnings", "No relay"));
        assert_eq!(health(&i18n, &[warning("low", "")]).2, "c");
    }

    #[test]
    fn the_map_has_this_device_in_the_middle_and_stays_the_same() {
        let account = Account {
            peers: vec![node("a", true, 0), node("b", false, 0), node("x", true, 0)],
            exit_node: "x".into(),
            ..Account::default()
        };
        let all = dots(&account, DOTS);
        assert_eq!(all.len(), 4);
        assert!(all[0].big && all[0].x == 0.0 && all[0].y == 0.0);
        assert!(all.iter().all(|d| d.x.abs() <= 1.0 && d.y.abs() <= 1.0));
        assert!(all.iter().any(|d| d.big && d.tone == Tone::Busy), "the exit node");
        assert!(all.iter().any(|d| d.tone == Tone::Idle));
        assert_eq!(all, dots(&account, DOTS));
        assert_eq!(dots(&account, 1).len(), 2);
    }

    #[test]
    fn sizes_are_those_of_the_files_page() {
        assert_eq!(size(&en(), 999), "999 B");
        assert_eq!(size(&en(), 1_234_567_890), "1.2 GB");
    }
}
