//! What the tiles of one account show under their texts, from the snapshot
//! alone. Answers of the layer are added by [`super::super::info`] later.

use tailsocks_backend::Account;
use tailsocks_backend::protocol::{DownloadState, SendState, Traffic};

use super::{Button, Command, Content, Extra, Home, Line, info};
use crate::apps::browser::is_connected;
use crate::design::{Icon, Tone};
use crate::home::info::Known;
use crate::home::layout::Kind;
use crate::screens::exit_nodes::{self, Selected};
use crate::screens::{files, nodes};

impl Home<'_> {
    /// A few devices, those that matter most first. Nothing while they are
    /// not known.
    pub fn peers(&self, a: &Account, traffic: Option<&Traffic>) -> Extra {
        if nodes::not_ready(a).is_some() || a.peers.is_empty() {
            return Extra::None;
        }
        let domain = nodes::domain(a);
        let lines = info::pick(&a.peers, traffic, info::PEERS).into_iter();
        Extra::Lines(lines.map(|node| info::peer_line(self.i18n, node, domain, traffic)).collect())
    }

    /// Where the selected exit node says it is.
    pub(super) fn exit_place(&self, a: &Account) -> Extra {
        let Selected::Available(node) = exit_nodes::selected(a) else { return Extra::None };
        let place = info::place(node);
        if place.is_empty() || nodes::not_ready(a).is_some() {
            return Extra::None;
        }
        Extra::Lines(vec![Line { text: place, key: node.id.clone(), ..Line::default() }])
    }

    /// The button for the quick menu of exit nodes, only while they are known.
    pub(super) fn exit_menu(&self, a: &Account) -> Option<Button> {
        let known = self.is_current() && nodes::not_ready(a).is_none() && is_connected(a);
        let any = a.peers.iter().any(|peer| peer.exit_node_option) || !a.exit_node.is_empty();
        (known && any).then(|| Button {
            icon: Icon::Exit,
            text: self.t("home-info-change-exit"),
            name: self.named("home-info-change-exit-of", &a.name),
            primary: false,
            command: Command::ExitMenu(a.id.clone()),
        })
    }

    /// How far the first file that is being sent is, or what is shared.
    pub(super) fn files_extra(&self, a: &Account) -> Extra {
        let sending = a.taildrop.as_ref().and_then(|t| t.sends.iter().find(|send| send.state == SendState::Sending));
        if let Some(send) = sending
            && let Some(part) = files::fraction(send.sent, send.size)
        {
            let line = Line {
                text: send.name.clone(),
                tag: send.node_name.clone(),
                key: send.name.clone(),
                ..Line::default()
            };
            return Extra::Progress(part, line);
        }
        let mut lines = Vec::new();
        if let Some(sharing) = a.sharing.as_ref().filter(|sharing| sharing.on) {
            let (tone, text) = if sharing.problem.is_empty() {
                (Tone::Good, self.count("home-info-sharing", sharing.served as usize))
            } else {
                (Tone::Warn, self.t("home-info-sharing-problem"))
            };
            lines.push(Line { tone, text, key: "sharing".into(), ..Line::default() });
        }
        if let Some(drive) = &a.drive {
            let running = drive
                .downloads
                .iter()
                .filter(|d| matches!(d.state, DownloadState::Loading | DownloadState::Queued))
                .count();
            if running > 0 {
                let text = self.count("home-info-downloads", running);
                lines.push(Line { tone: Tone::Busy, text, key: "downloads".into(), ..Line::default() });
            }
        }
        if lines.is_empty() { Extra::None } else { Extra::Lines(lines) }
    }

    /// Adds what the layer has answered to what the snapshot says. Without
    /// the layer, and while the account's devices are not known, it changes
    /// nothing: the tile then says that it is not known.
    pub fn answered(&self, kind: Kind, a: &Account, known: &Known, content: &mut Content) {
        if !self.is_current() || nodes::not_ready(a).is_some() {
            return;
        }
        let failed = |content: &mut Content, problem: &str| {
            if !problem.is_empty() {
                (content.tone, content.value) = (Tone::Unknown, self.t("home-unknown"));
                (content.detail, content.reason) = (self.t("home-see-why"), problem.to_owned());
            }
        };
        match kind {
            Kind::Devices => {
                if let Some(traffic) = known.traffic {
                    content.extra = self.peers(a, Some(traffic));
                    let ways = info::ways_text(self.i18n, info::ways(traffic));
                    if !ways.is_empty() {
                        content.detail = ways;
                    }
                }
            }
            Kind::Dns => match known.dns {
                Some(dns) => {
                    let (tone, value, detail, lines) = info::dns(self.i18n, dns);
                    (content.tone, content.value, content.detail) = (tone, value, detail);
                    content.extra = Extra::Lines(lines);
                }
                None => failed(content, known.problem),
            },
            Kind::Serve => match known.exposure {
                Some(exposure) => {
                    let (tone, value, detail, lines) = info::exposure(self.i18n, exposure);
                    (content.tone, content.value, content.detail) = (tone, value, detail);
                    content.extra = Extra::Lines(lines);
                    let problems = [exposure.serve_problem.as_str(), exposure.node_problem.as_str()];
                    content.reason = problems.into_iter().filter(|p| !p.is_empty()).collect::<Vec<_>>().join("\n");
                }
                None => failed(content, known.problem),
            },
            Kind::Log => {
                if let Some(line) = known.logs.and_then(info::last_line) {
                    let line = Line { text: line, key: "log".into(), ..Line::default() };
                    content.extra = Extra::Lines(vec![line]);
                }
            }
            Kind::Netcheck => {
                if let Some(check) = known.netcheck {
                    (content.tone, content.value, content.detail) = info::netcheck(self.i18n, Some(check));
                } else if !known.problem.is_empty() {
                    (content.tone, content.reason) = (Tone::Bad, known.problem.to_owned());
                    (content.value, content.detail) = (self.t("home-info-measure-failed"), self.t("home-see-why"));
                }
            }
            _ => {}
        }
    }
}

#[cfg(test)]
mod tests {
    use std::slice::from_ref;

    use tailsocks_backend::diagnostics::{LogLine, Logs};
    use tailsocks_backend::protocol::{DeviceTraffic, Dns, Netcheck, Sharing};
    use tailsocks_backend::{Link, Process};

    use super::super::testing::{LOST, account, in_state, tile, with};
    use super::super::{Content, SystemProxy};
    use super::*;

    fn lines(content: &Content) -> Vec<(Tone, String, String)> {
        match &content.extra {
            Extra::Lines(lines) => lines.iter().map(|l| (l.tone, l.text.clone(), l.tag.clone())).collect(),
            other => panic!("{other:?}"),
        }
    }

    fn answered(link: Link, kind: Kind, a: &Account, known: &Known) -> Content {
        with(link, from_ref(a), &SystemProxy::Off, |home| {
            let mut content = home.content(kind, Some(a)).unwrap();
            home.answered(kind, a, known, &mut content);
            content
        })
    }

    #[test]
    fn the_devices_tile_lists_the_devices_and_how_they_are_reached() {
        let shown = tile(Link::Connected, Kind::Devices, &account());
        assert_eq!(lines(&shown)[0], (Tone::Good, "berlin".into(), String::new()), "online first, no made-up way");
        assert_eq!(lines(&shown)[1].0, Tone::Idle);
        let device = |id: &str, path: &str| DeviceTraffic {
            id: id.into(),
            path: path.into(),
            addr: "fra".into(),
            rx: 2000,
            ..DeviceTraffic::default()
        };
        let traffic = Traffic { devices: vec![device("berlin", "direct")], ..Traffic::default() };
        let known = Known { traffic: Some(&traffic), ..Known::default() };
        let content = answered(Link::Connected, Kind::Devices, &account(), &known);
        assert_eq!(content.detail, "1 direct");
        assert_eq!(lines(&content)[0].2, "direct · 2.0 kB");
        // A stopped account says that its devices are not known, and lists none.
        let stopped = in_state(Process::Stopped, "");
        let content = answered(Link::Connected, Kind::Devices, &stopped, &known);
        assert!(content.tone == Tone::Unknown && content.extra == Extra::None);
    }

    #[test]
    fn nothing_that_was_answered_is_shown_without_the_layer() {
        let dns = Dns { magic_dns: true, proxies: "exit".into(), ..Dns::default() };
        let check = Netcheck { status: "done".into(), udp: Some(true), ..Netcheck::default() };
        let known = Known { dns: Some(&dns), netcheck: Some(&check), ..Known::default() };
        for link in LOST {
            for kind in [Kind::Dns, Kind::Netcheck, Kind::Devices, Kind::TailnetMap, Kind::Log, Kind::Serve] {
                let content = answered(link.clone(), kind, &account(), &known);
                assert_eq!((content.tone, content.value.as_str()), (Tone::Unknown, "Unknown"), "{kind:?} {link:?}");
                assert_eq!(content.extra, Extra::None, "{kind:?}");
                assert!(content.side.is_none(), "{kind:?}: nothing can be done");
            }
        }
        let now = answered(Link::Connected, Kind::Dns, &account(), &known);
        assert_eq!((now.value.as_str(), now.detail.as_str()), ("MagicDNS on", "Through the exit node"));
        assert_eq!(answered(Link::Connected, Kind::Netcheck, &account(), &known).value, "UDP works");
    }

    #[test]
    fn a_tile_waiting_for_its_answer_says_so_and_a_failure_says_why() {
        let asking = tile(Link::Connected, Kind::Dns, &account());
        assert_eq!((asking.tone, asking.value.as_str()), (Tone::Busy, "Asking…"));
        let failed = Known { problem: "it broke", ..Known::default() };
        let content = answered(Link::Connected, Kind::Serve, &account(), &failed);
        assert_eq!(
            (content.tone, content.value.as_str(), content.reason.as_str()),
            (Tone::Unknown, "Unknown", "it broke")
        );
    }

    #[test]
    fn the_network_test_starts_only_with_its_button() {
        let content = tile(Link::Connected, Kind::Netcheck, &account());
        assert_eq!(content.value, "Not measured yet");
        assert_eq!(content.side.map(|side| side.command), Some(Command::Measure("a1".into())));
        assert_eq!(content.open, Command::Go { to: crate::screens::goto::Goto::Netcheck, account: Some("a1".into()) });
        assert!(tile(Link::Connected, Kind::Netcheck, &in_state(Process::Stopped, "")).side.is_none());
    }

    #[test]
    fn the_log_tile_has_the_warnings_and_the_newest_line() {
        let warned = Account {
            health: vec![tailsocks_backend::diagnostics::Health {
                title: "No relay".into(),
                severity: "medium".into(),
                ..Default::default()
            }],
            ..account()
        };
        let logs = Logs {
            lines: vec![LogLine { text: "2026/11/30 21:54:00 hello".into(), hidden: String::new() }],
            ..Logs::default()
        };
        let content = answered(Link::Connected, Kind::Log, &warned, &Known { logs: Some(&logs), ..Known::default() });
        assert_eq!(
            (content.tone, content.value.as_str(), content.detail.as_str()),
            (Tone::Warn, "1 warning", "No relay")
        );
        assert_eq!(lines(&content)[0].1, "hello");
        assert_eq!(content.open, Command::ShowLog("a1".into()));
    }

    #[test]
    fn the_other_tiles_say_more_from_the_snapshot() {
        let mut a = account();
        a.peers[0].city = "Berlin".into();
        a.peers[0].country = "Germany".into();
        let exit = tile(Link::Connected, Kind::Exit, &a);
        assert_eq!(lines(&exit)[0].1, "Berlin, Germany");
        assert_eq!(exit.side.map(|side| side.command), Some(Command::ExitMenu("a1".into())));
        assert!(tile(Link::Connecting, Kind::Exit, &a).side.is_none(), "it needs the layer");
        let proxy = tile(Link::Connected, Kind::Proxy, &a);
        let Extra::Lines(http) = &proxy.extra else { panic!() };
        assert_eq!((http[0].text.as_str(), http[0].copy.as_str()), ("HTTP 127.0.0.1:1056", "127.0.0.1:1056"));
        let map = tile(Link::Connected, Kind::TailnetMap, &a);
        assert!(matches!(&map.extra, Extra::Dots(dots) if dots.len() == 3));
        assert_eq!(map.value, "1 of 2 online");
        let sharing = Account { sharing: Some(Sharing { on: true, served: 2, ..Sharing::default() }), ..account() };
        assert_eq!(lines(&tile(Link::Connected, Kind::Files, &sharing))[0].1, "Shares 2 folders");
        assert_eq!(tile(Link::Connected, Kind::Drive, &sharing).value, "Shares 2 folders");
        assert_eq!(tile(Link::Connected, Kind::Drive, &account()).value, "Unknown", "an older layer");
    }
}
