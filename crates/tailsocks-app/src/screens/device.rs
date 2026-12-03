//! What is known about a device: in short for its row, and all of it in a view
//! of its own.

use std::time::SystemTime;

use eframe::egui::Ui;
use tailsocks_backend::protocol::Device;
use tailsocks_backend::{Account, Call, Link, Node};

use super::exit_nodes::{self, Changes, Use};
use super::qr::show::{self, Shown};
use super::share::{self, Sharing};
use super::traffic::{Data, Way, way};
use super::{copy, files, nodes, ping, wake};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone, os_icons};
use crate::errors::Failure;
use crate::experimental::{self, Feature};
use crate::i18n::I18n;
use crate::share::Item;
use crate::ssh::Cli;
use crate::ui::{Cx, Job, Page};

mod more;

/// Unix time.
pub fn now() -> i64 {
    SystemTime::now().duration_since(SystemTime::UNIX_EPOCH).map_or(0, |d| d.as_secs() as i64)
}

/// What an amount of seconds is called, and how many of them it has.
pub(super) fn span(seconds: i64) -> (&'static str, i64) {
    match seconds {
        ..3600 => ("minutes", (seconds / 60).max(1)),
        3600..86400 => ("hours", seconds / 3600),
        _ => ("days", seconds / 86400),
    }
}

pub(super) fn seen(i18n: &I18n, node: &Node, now: i64) -> Option<String> {
    // The clocks of two computers are never quite the same.
    let (unit, count) = span((now - node.last_seen).max(0));
    let args = [("unit", unit.into()), ("count", count.into())];
    (!node.online && node.last_seen > 0).then(|| i18n.tf("nodes-seen", &args))
}

/// Also decimal, like the system's file managers.
pub(super) fn size(i18n: &I18n, bytes: i64) -> String {
    let (mut amount, mut unit) = (bytes as f64, 0);
    while amount >= 999.5 && unit < 4 {
        (amount, unit) = (amount / 1000.0, unit + 1);
    }
    let digits = usize::from(unit > 0 && amount < 99.95);
    let args = [("amount", format!("{amount:.digits$}").into()), ("unit", ["b", "kb", "mb", "gb", "tb"][unit].into())];
    i18n.tf("nodes-size", &args)
}

fn way_text(i18n: &I18n, way: Way, addr: bool) -> String {
    let (text, at) = match way {
        Way::Unknown => ("nodes-way-unknown", String::new()),
        Way::Idle => ("nodes-way-idle", String::new()),
        Way::Direct(at) => ("nodes-way-direct", at.to_owned()),
        Way::Relay(code, name) => ("nodes-way-relay", nodes::region(code, name)),
        Way::PeerRelay(at) => ("nodes-way-peer-relay", at.to_owned()),
    };
    // Without the region the way through a relay says too little.
    let at = if addr || matches!(way, Way::Relay(..)) { at } else { String::new() };
    if at.is_empty() { i18n.t(text) } else { format!("{} {at}", i18n.t(text)) }
}

fn shared(node: &Node) -> Option<&'static str> {
    match node.shared.as_str() {
        "in" => Some("nodes-shared-in"),
        "out" => Some("nodes-shared-out"),
        _ => None,
    }
}

/// What a row shows after online or offline. The most important comes first,
/// because the end may be cut off.
pub fn summary(i18n: &I18n, node: &Node, own: bool, data: Option<&Data>, now: i64) -> Vec<String> {
    let mut out = Vec::new();
    if own {
        out.push(i18n.t("devices-this"));
    } else if let way @ (Way::Direct(_) | Way::Relay(..) | Way::PeerRelay(_)) = way(data, &node.id) {
        out.push(way_text(i18n, way, false));
    }
    out.extend(seen(i18n, node, now));
    if node.expired {
        out.push(i18n.t("nodes-expired"));
    }
    if nodes::is_tailsocks(node) {
        out.push("TailSocks".into());
    }
    out.extend(shared(node).map(|id| i18n.t(id)));
    out.push(node.owner.clone());
    out.push(node.tags.join(" "));
    out.push(nodes::os_name(&node.os).to_owned());
    out.extend(node.ips.iter().cloned());
    out
}

/// All that is known, as messages that name it and the text.
fn details(
    i18n: &I18n,
    node: &Node,
    own: bool,
    data: Option<&Data>,
    more: &Device,
    now: i64,
) -> Vec<(&'static str, String)> {
    let mut out = Vec::new();
    let mut add = |what, text: String| {
        if !text.trim().is_empty() {
            out.push((what, text.trim().to_owned()));
        }
    };
    add("nodes-name", node.name.clone());
    let state = if node.online { "devices-online" } else { "devices-offline" };
    add(
        "nodes-state",
        [Some(i18n.t(state)), seen(i18n, node, now)].into_iter().flatten().collect::<Vec<_>>().join(" · "),
    );
    if !own {
        add("nodes-way", way_text(i18n, way(data, &node.id), true));
        let count = |bytes: fn(&tailsocks_backend::protocol::DeviceTraffic) -> i64| match data {
            Some(data) => size(i18n, data.get(&node.id).map_or(0, bytes)),
            None => i18n.t("nodes-not-known"),
        };
        add("nodes-received", count(|d| d.rx));
        add("nodes-sent", count(|d| d.tx));
    }
    add("nodes-addresses", node.ips.join(", "));
    add("nodes-owner", node.owner.clone());
    add("nodes-tags", node.tags.join(", "));
    add("nodes-shared", shared(node).map(|id| i18n.t(id)).unwrap_or_default());
    let (unit, count) = span(node.key_expiry - now);
    add(
        "nodes-key",
        match node.key_expiry {
            _ if node.expired => i18n.t("nodes-expired"),
            0 if own => String::new(), // only known about other devices
            0 => i18n.t("nodes-key-never"),
            at if at <= now => i18n.t("nodes-key-over"), // but tailscaled does not say "expired"
            _ => i18n.tf("nodes-key-in", &[("unit", unit.into()), ("count", count.into())]),
        },
    );
    add("nodes-system", format!("{} {} {}", nodes::os_name(&node.os), more.distro, more.os_version));
    add("nodes-model", more.model.clone());
    add("nodes-program", if nodes::is_tailsocks(node) { "TailSocks".into() } else { node.app.clone() });
    add("nodes-version", more.version.clone());
    if node.exit_node_option {
        add("nodes-exit-node", i18n.t("nodes-exit-node-offered"));
    }
    add("nodes-id", node.id.clone());
    out.extend(more::facts(i18n, node, own, more, now));
    out
}

/// The headings of the groups, and what is in them. What is in none of them is
/// in the last one.
static GROUPS: [(&str, &[&str]); 5] = [
    (
        "nodes-group-way",
        &[
            "nodes-state",
            "nodes-way",
            "nodes-received",
            "nodes-sent",
            "device-relay",
            "device-handshake",
            "device-write",
        ],
    ),
    (
        "nodes-group-addresses",
        &["nodes-name", "nodes-addresses", "device-routes", "device-peer-api", "device-services"],
    ),
    ("nodes-group-owner", &["nodes-owner", "nodes-tags", "nodes-shared", "nodes-key", "device-user", "device-created"]),
    ("device-group-can", &["nodes-exit-node", "device-taildrop", "device-ssh", "device-capabilities", "device-grants"]),
    ("nodes-group-system", &[]),
];

type Fact = (&'static str, String);

/// Only the groups with something in them.
fn grouped(all: &[Fact]) -> Vec<(&'static str, Vec<&Fact>)> {
    let group = |what: &str| GROUPS.iter().position(|(_, has)| has.contains(&what)).unwrap_or(GROUPS.len() - 1);
    let groups = GROUPS.iter().enumerate().map(|(n, (heading, _))| {
        let facts: Vec<&Fact> = all.iter().filter(|(what, _)| group(what) == n).collect();
        (*heading, facts)
    });
    groups.filter(|(_, facts)| !facts.is_empty()).collect()
}

/// The view of one device.
pub struct Details {
    account: String,
    node: String,
    asked: Option<Job>,
    answered: bool,
    more: Result<Device, Failure>,
    /// If `more` does not have it, like most devices.
    version: super::admin::version::Asked,
    sharing: Sharing,
    /// See [`Details::take_send`].
    send: bool,
    qr: Option<Shown>,
    ping: ping::Section,
    wake: wake::Section,
    /// Whether the page for managing it should open. The list takes it.
    pub manage: bool,
}

impl Details {
    pub fn new(account: &Account, node: &Node, sharing: Sharing) -> Details {
        let (account, node) = (account.id.clone(), node.id.clone());
        let (more, version) = (Ok(Device::default()), Default::default());
        let (ping, wake) = (ping::Section::default(), wake::Section::default());
        Details {
            account,
            node,
            asked: None,
            answered: false,
            more,
            version,
            sharing,
            send: false,
            qr: None,
            ping,
            wake,
            manage: false,
        }
    }

    /// The device's name, if it is about this account and the device is there.
    pub fn title<'a>(&self, account: Option<&'a Account>) -> Option<&'a str> {
        let account = account.filter(|account| account.id == self.account)?;
        let node = account.node.iter().chain(&account.peers).find(|node| node.id == self.node)?;
        Some(nodes::short_name(node, nodes::domain(account)))
    }

    /// The device's ID.
    pub fn node(&self) -> &str {
        &self.node
    }

    /// Whether files should be sent to it. It is said once.
    pub fn take_send(&mut self) -> bool {
        std::mem::take(&mut self.send)
    }

    /// Says if it stays open. `problem` is why nothing is known about the
    /// traffic.
    pub fn ui(
        &mut self,
        ui: &mut Ui,
        cx: &mut Cx,
        cli: Option<&Cli>,
        account: &Account,
        data: Option<&Data>,
        problem: Option<&Failure>,
    ) -> bool {
        if self.account != account.id {
            return false; // the user has selected another account
        }
        let t = Tokens::new(cx.theme);
        let own = account.node.as_ref().filter(|n| n.id == self.node);
        let node = own.or_else(|| account.peers.iter().find(|n| n.id == self.node));
        if cx.view.snapshot.accounts.len() > 1 {
            parts::hint(ui, &t, &cx.i18n.tf("devices-of-account", &[("name", account.name.as_str().into())]));
        }
        let Some(node) = node else {
            self.qr = None;
            parts::empty_state(ui, &t, Icon::Devices, &cx.t("nodes-gone"), "", None);
            return true;
        };
        self.actions(ui, &t, cx, cli, account, (node, own.is_some()));
        if own.is_none() {
            self.ping.ui(ui, &t, cx, account, node);
            self.wake.ui(ui, &t, cx, account, node);
        }
        if super::remote::offered(own.is_some(), node) && experimental::shown(ui, cx, Feature::Remote, false) {
            self.manage |= super::remote::row(ui, &t, cx);
        }
        if self.asked.is_none() && nodes::is_current(cx, account) {
            let call = Call::Device { id: account.id.clone(), node: node.id.clone() };
            self.asked = Some(cx.call(ui, call));
        }
        if let Some(result) = self.asked.as_ref().and_then(Job::take) {
            self.answered = true;
            self.more = result
                .map_err(Failure::from)
                .and_then(|value| serde_json::from_value(value).map_err(|e| e.to_string().into()));
        }
        let mut more = self.more.clone().unwrap_or_default();
        if self.answered && own.is_none() && more.version.is_empty() && nodes::is_current(cx, account) {
            self.version.fill(ui, cx, account, node, &mut more.version);
        }
        if self.qr.as_ref().is_some_and(|qr| !qr.ui(ui.ctx(), cx)) {
            self.qr = None;
        }
        let all = details(cx.i18n, node, own.is_some(), data, &more, now());
        let mut copied = None;
        for (heading, facts) in grouped(&all) {
            parts::setting_group(ui, &t, cx.i18n, &cx.t(heading), |group| {
                for (what, text) in facts {
                    let (tone, line) = match nodes::state(cx, node) {
                        _ if *what != "nodes-state" => (Tone::Plain, text.clone()),
                        (Tone::Unknown, unknown) => (Tone::Unknown, nodes::join(&[unknown, nodes::was(cx, node)])),
                        (tone, _) => (tone, text.clone()),
                    };
                    let (title, info) = (cx.t(what), more::about(what).map(|id| cx.t(id)).unwrap_or_default());
                    let name = format!("{}: {title}", cx.t("devices-copy"));
                    let row = Row::new(&title).state(tone, &line).info(&info);
                    let row =
                        if *what == "nodes-system" { row.os_icon(os_icons::of(&node.os, &more.distro)) } else { row };
                    let copy = |ui: &mut Ui| parts::icon_button(ui, &t, Icon::Copy, &name, true).clicked();
                    if group.custom(row, t.control.max(24.0), copy) {
                        copied = Some(line);
                    }
                }
            });
        }
        if let Some(text) = copied {
            ui.copy_text(text);
        }
        let problems = [
            ("nodes-way", "nodes-way-problem", problem.filter(|_| data.is_none())),
            ("nodes-system", "nodes-more-problem", self.more.as_ref().err()),
        ];
        if problems.iter().any(|(.., why)| why.is_some()) {
            parts::setting_group(ui, &t, cx.i18n, "", |group| {
                for (title, text, why) in problems {
                    let Some(why) = why else { continue };
                    let line = cx.i18n.tf(text, &[("reason", why.reason(cx.i18n).into())]);
                    group.fact(Row::new(&cx.t(title)).state(Tone::Unknown, &line));
                }
            });
        }
        true
    }

    /// What can be done with it. What can't be done says why.
    fn actions(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &mut Cx,
        cli: Option<&Cli>,
        account: &Account,
        (node, own): (&Node, bool),
    ) {
        let (changes, current) = (Changes::of(ui.ctx()), nodes::is_current(cx, account));
        changes.update(ui, cx);
        let pending = changes.pending(account);
        let cannot_send = if current { files::refusal(node) } else { Some("devices-reason-not-current") };
        let exit = exit_nodes::can_use(account, node, current, pending.is_some());
        let mut select = false;
        ui.horizontal_wrapped(|ui| {
            if !own {
                let send = cx.t("devices-send");
                self.send |= ui.add_enabled(cannot_send.is_none(), parts::button(t, &send, false)).clicked();
            }
            let services = self.more.as_ref().map(|more| more.services.as_slice()).unwrap_or_default();
            ui.menu_button(cx.t("devices-copy"), |ui| {
                copy::menu(ui, cx, cli, account, node);
                copy::services(ui, cx, account, node, services);
            });
            if let Some(ip) = share::address(node) {
                self.sharing.button(ui, cx, &Item::Address(ip));
            }
            let codes = show::of(cx.i18n, node, services);
            if !codes.is_empty() {
                ui.menu_button(cx.t("device-qr"), |ui| {
                    for code in codes {
                        if ui.button(code.title()).clicked() {
                            self.qr = Some(Shown::new(code));
                            ui.close();
                        }
                    }
                });
            }
            if !own && node.exit_node_option && exit != Use::Selected {
                let text = cx.t("devices-use-as-exit");
                select = ui.add_enabled(exit == Use::Yes, parts::button(t, &text, false)).clicked();
            }
        });
        if own {
            parts::hint(ui, t, &cx.t("devices-this"));
            return;
        }
        let no_exit = match exit {
            Use::NotNow(why) if node.exit_node_option => Some(why),
            // If it offers none, there is no button for it either.
            Use::NotNow(_) | Use::Yes | Use::Selected | Use::NotOffered => None,
        };
        for (text, why) in [("devices-send-not", cannot_send), ("devices-use-as-exit-not", no_exit)] {
            if let Some(why) = why {
                parts::hint(ui, t, &cx.i18n.tf(text, &[("reason", cx.t(why).into())]));
            }
        }
        let is_selected = !node.id.is_empty() && account.exit_node == node.id;
        if pending.is_some() || is_selected || node.exit_node_option {
            let mut open = false;
            parts::setting_group(ui, t, cx.i18n, "", |group| {
                let name = nodes::short_name(node, nodes::domain(account));
                let (tone, line, info) = match exit_nodes::unavailable(cx, account) {
                    _ if pending.is_some() => {
                        let target = pending.as_deref().unwrap_or_default();
                        (Tone::Busy, exit_nodes::progress(cx.i18n, account, target), "devices-exit-proxy")
                    }
                    _ if is_selected && !current => {
                        let last = cx.i18n.tf("devices-exit-last", &[("name", name.into())]);
                        (Tone::Unknown, last, "devices-exit-proxy")
                    }
                    Some(why) if is_selected => (Tone::Warn, why, "devices-exit-unavailable"),
                    _ if is_selected => (Tone::Plain, cx.t("devices-exit-this"), "devices-exit-proxy"),
                    _ => (Tone::Plain, cx.t("nodes-exit-node-offered"), "devices-exit-proxy"),
                };
                let (title, info) = (cx.t("devices-exit-now"), cx.t(info));
                let row = Row::new(&title).state(tone, &line).info(&info);
                open = group.button(row, &cx.t("devices-open-exit-nodes")).clicked();
                if is_selected || node.exit_node_option {
                    for note in exit_nodes::kill_switch(cx.i18n, account, cx.view.link == Link::Connected) {
                        note.row(group, cx.i18n);
                    }
                }
            });
            if open {
                *cx.page = Page::ExitNodes;
            }
        }
        if select {
            changes.select(ui, cx, account, &node.id);
        }
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::{DeviceTraffic, Traffic};

    use super::super::nodes::testing::{Window, account, node};
    use super::super::share::testing::FakeShare;
    use super::*;

    #[test]
    fn shares_the_address_and_not_the_name() {
        let fake = FakeShare::default();
        let a = account(2);
        let mut details = Details::new(&a, &a.peers[0], fake.sharing());
        let mut window = Window::new(vec![a.clone()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(details.ui(ui, cx, None, &a, None, None));
        window.click("Share address…", &mut draw);
        assert_eq!(fake.items(), [Item::Address("100.64.0.1".parse().unwrap())]);
    }

    /// Also what is only asked for here. A code is not there before the click.
    #[test]
    fn copies_every_fact_and_shows_codes_of_the_device() {
        let a = account(2);
        let mut details = Details::new(&a, &a.peers[0], FakeShare::default().sharing());
        let mut window = Window::new(vec![a.clone()]);
        window.size = eframe::egui::vec2(600.0, 2000.0);
        let more = serde_json::json!({ "node_key": "nodekey:01", "ssh": true, "services": [{ "port": 3000 }] });
        window.fake.answers.lock().unwrap().push(Ok(more));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(details.ui(ui, cx, None, &a, None, None));
        for (title, text) in [("Public key", "nodekey:01"), ("Addresses", "100.64.0.1, fd7a:115c:a1e0::1")] {
            window.click_named(&format!("Copy: {title}"), &mut draw);
            assert_eq!(window.copied.as_deref(), Some(text));
        }
        assert!(window.shows("Tailscale SSH") && !window.shows("http://host-0001.example.ts.net:3000/"));
        window.click("QR code", &mut draw);
        window.click("Service on port 3000", &mut draw);
        assert!(window.shows("http://host-0001.example.ts.net:3000/"), "{:?}", window.texts());
        window.click("Close", &mut draw);
        assert!(!window.shows("http://host-0001.example.ts.net:3000/"));
        // The same addresses as Android's "Copy as…".
        window.click(&window.i18n.t("devices-copy"), &mut draw);
        window.click("Service on port 3000", &mut draw);
        assert_eq!(window.copied.as_deref(), Some("http://host-0001.example.ts.net:3000/"));
    }

    const NOW: i64 = 1_800_000_000;

    fn english() -> I18n {
        I18n::new(Some("en"))
    }

    fn traffic(path: &str) -> Data {
        let (id, addr, relay_name) = ("n1".into(), "fra".into(), "Frankfurt".into());
        let device = DeviceTraffic { id, path: path.into(), addr, rx: 1_234_567, tx: 999, relay_name, session: 0 };
        Data::new(Traffic { devices: vec![device], ..Traffic::default() })
    }

    #[test]
    fn spans_and_sizes() {
        let i18n = english();
        for (seconds, expected) in [(0, "1 min"), (119, "1 min"), (3600, "1 h"), (86399, "23 h"), (200_000, "2 d")] {
            let n = Node { last_seen: NOW - seconds, ..node("n1", "a", "", 1, false) };
            assert_eq!(seen(&i18n, &n, NOW).unwrap(), format!("seen {expected} ago"));
        }
        let n = Node { last_seen: NOW + 100, ..node("n1", "a", "", 1, false) };
        assert_eq!(seen(&i18n, &n, NOW).unwrap(), "seen 1 min ago", "its clock is wrong");
        assert_eq!(seen(&i18n, &Node { online: true, ..n }, NOW), None);
        assert_eq!(seen(&i18n, &node("n1", "a", "", 1, false), NOW), None, "never is not known");
        for (bytes, expected) in [
            (0, "0 B"),
            (999, "999 B"),
            (1000, "1.0 kB"),
            (999_499, "999 kB"),
            (999_500, "1.0 MB"),
            (12_345_678, "12.3 MB"),
            (1_500_000_000, "1.5 GB"),
            (i64::MAX, "9223372 TB"),
        ] {
            assert_eq!(size(&i18n, bytes), expected);
        }
    }

    #[test]
    fn a_row_shows_only_a_way_that_is_used_now() {
        let i18n = english();
        let n = node("n1", "a", "linux", 1, true);
        let first = |data: Option<&Data>, own| summary(&i18n, &n, own, data, NOW).remove(0);
        assert_eq!(first(Some(&traffic("direct")), false), "direct");
        assert_eq!(first(Some(&traffic("relay")), false), "relay Frankfurt (fra)");
        assert_eq!(first(Some(&traffic("peer_relay")), false), "peer relay");
        for data in [Some(traffic("idle")), Some(traffic("new")), Some(Data::default()), None] {
            let all = summary(&i18n, &n, false, data.as_ref(), NOW).join(" ");
            assert!(!all.contains("direct") && !all.contains("relay") && all.contains("Linux"), "{all}");
        }
        assert_eq!(first(Some(&traffic("direct")), true), "This device");
    }

    #[test]
    fn every_fact_is_in_exactly_one_group() {
        let all = ["nodes-key", "nodes-state", "something-new", "nodes-name"].map(|what| (what, "x".to_owned()));
        let groups = grouped(&all);
        let titles: Vec<_> = groups.iter().map(|(title, facts)| (*title, facts.len())).collect();
        let expected = ["nodes-group-way", "nodes-group-addresses", "nodes-group-owner", "nodes-group-system"];
        assert_eq!(titles, expected.map(|title| (title, 1)));
        assert_eq!(groups[3].1[0].0, "something-new");
        assert_eq!(grouped(&all[..1]).len(), 1, "an empty group is not there");
    }

    #[test]
    fn says_everything_that_is_known_and_nothing_else() {
        let i18n = english();
        let get = |n: &Node, own, data: Option<&Data>, more: &Device, what: &str| {
            details(&i18n, n, own, data, more, NOW).into_iter().find(|(w, _)| *w == what).map(|(_, text)| text)
        };
        let none = Device::default();
        let plain = node("n1", "a", "linux", 1, true);
        for what in ["nodes-owner", "nodes-tags", "nodes-shared", "nodes-model", "nodes-program", "nodes-version"] {
            assert_eq!(get(&plain, false, None, &none, what), None, "{what}");
        }
        assert_eq!(get(&plain, false, None, &none, "nodes-key").unwrap(), "does not expire");
        assert_eq!(get(&plain, true, None, &none, "nodes-key"), None);
        assert_eq!(get(&plain, true, None, &none, "nodes-way"), None);

        let data = traffic("direct");
        for (what, known, idle, unknown) in [
            ("nodes-way", "direct fra", "idle", "not known"),
            ("nodes-received", "1.2 MB", "0 B", "not known"),
            ("nodes-sent", "999 B", "0 B", "not known"),
        ] {
            assert_eq!(get(&plain, false, Some(&data), &none, what).unwrap(), known);
            assert_eq!(get(&plain, false, Some(&Data::default()), &none, what).unwrap(), idle);
            assert_eq!(get(&plain, false, None, &none, what).unwrap(), unknown);
        }
        assert_eq!(get(&plain, false, Some(&traffic("idle")), &none, "nodes-received").unwrap(), "1.2 MB");

        let full = Node {
            online: false,
            last_seen: NOW - 7200,
            key_expiry: NOW + 3 * 86400,
            owner: "bob@example.com".into(),
            tags: vec!["tag:a".into(), "tag:b".into()],
            shared: "in".into(),
            app: "tailsocks".into(),
            exit_node_option: true,
            ..plain
        };
        let device = |os: &str, distro: &str| Device {
            os_version: os.into(),
            distro: distro.into(),
            model: "Model".into(),
            version: "1.90".into(),
            ..Device::default()
        };
        let more = device("6.1", "debian 12");
        for (what, expected) in [
            ("nodes-state", "Offline · seen 2 h ago"),
            ("nodes-key", "expires in 3 d"),
            ("nodes-owner", "bob@example.com"),
            ("nodes-tags", "tag:a, tag:b"),
            ("nodes-shared", "shared with you"),
            ("nodes-system", "Linux debian 12 6.1"),
            ("nodes-model", "Model"),
            ("nodes-program", "TailSocks"),
            ("nodes-version", "1.90"),
        ] {
            assert_eq!(get(&full, false, None, &more, what).unwrap(), expected, "{what}");
        }
        let over = Node { key_expiry: NOW - 1, ..full.clone() };
        assert_eq!(get(&over, false, None, &none, "nodes-key").unwrap(), "the time is over");
        let expired = Node { expired: true, ..full };
        assert_eq!(get(&expired, false, None, &none, "nodes-key").unwrap(), "key expired");
        let new = Node { shared: "a new one".into(), app: "other".into(), ..expired };
        assert_eq!(get(&new, false, None, &none, "nodes-shared"), None);
        assert_eq!(get(&new, false, None, &none, "nodes-program").unwrap(), "other");
    }
}
