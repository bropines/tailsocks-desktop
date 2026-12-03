//! The tiles that open a page, and what some of them say. They change nothing.
//! Only what the snapshot has is said, so nothing is asked for them. The speed
//! and the history are drawn by `screens/home/live.rs`.

use tailsocks_backend::Account;

use super::{Button, Command, Content, Home};
use crate::apps::browser::is_connected;
use crate::design::{Icon, Tone};
use crate::experimental::Feature;
use crate::home::info::{self, Extra};
use crate::home::layout::Kind;
use crate::screens::goto::Goto;
use crate::screens::nodes;

enum Leads {
    Page(Goto),
    Log,
    /// The title of a setting.
    Setting(&'static str),
}

const PAGES: [(Kind, Icon, Leads); 14] = [
    (Kind::Log, Icon::File, Leads::Log),
    (Kind::Dns, Icon::Devices, Leads::Page(Goto::Dns)),
    (Kind::Netcheck, Icon::Diagnostics, Leads::Page(Goto::Netcheck)),
    (Kind::Serve, Icon::Widen, Leads::Page(Goto::Serve)),
    (Kind::TailnetMap, Icon::Devices, Leads::Page(Goto::TailnetMap)),
    (Kind::Drive, Icon::File, Leads::Page(Goto::Drive)),
    (Kind::Managed, Icon::Settings, Leads::Page(Goto::Managed)),
    (Kind::Lock, Icon::Lock, Leads::Setting("lock-state")),
    (Kind::DnsSettings, Icon::Settings, Leads::Setting("more-dns")),
    (Kind::Speed, Icon::Down, Leads::Page(Goto::Speed)),
    (Kind::History, Icon::Diagnostics, Leads::Page(Goto::History)),
    (Kind::Tailcat, Icon::Tunnel, Leads::Page(Goto::Tailcat)),
    (Kind::Admin, Icon::Shield, Leads::Page(Goto::Admin)),
    (Kind::Scan, Icon::File, Leads::Page(Goto::Scan)),
];

fn page(kind: Kind) -> Option<&'static (Kind, Icon, Leads)> {
    PAGES.iter().find(|(page, ..)| *page == kind)
}

pub(super) fn icon(kind: Kind) -> Option<Icon> {
    page(kind).map(|(_, icon, _)| *icon)
}

/// The page tiles that say something about the account, which may be old.
const SAYS: [Kind; 7] =
    [Kind::Managed, Kind::Log, Kind::Dns, Kind::Netcheck, Kind::Serve, Kind::TailnetMap, Kind::Drive];

/// It says nothing about the account that could be old.
pub(super) fn has_no_state(kind: Kind) -> bool {
    kind == Kind::Check || (page(kind).is_some() && !SAYS.contains(&kind))
}

/// The experimental feature that the page belongs to. Without its switch, the
/// tile is only there while something of it is in use, or if that is unknown.
pub fn feature(kind: Kind) -> Option<Feature> {
    match kind {
        Kind::Tailcat => Some(Feature::Tailcat),
        Kind::Admin => Some(Feature::Admin),
        _ => None,
    }
}

/// As on Android, the tile is only there once something is managed. That
/// alone also shows the list, see `screens/remote.rs`.
pub fn has_something(kind: Kind, account: &Account) -> bool {
    kind != Kind::Managed || account.remote_paired > 0
}

impl Home<'_> {
    /// `account` is the one of a tile that is about one.
    pub(super) fn page_tile(&self, kind: Kind, account: Option<&Account>) -> Option<Content> {
        let (_, _, leads) = page(kind)?;
        let id = account.map(|account| account.id.clone());
        let open = match (leads, &id) {
            (Leads::Page(to), _) => Command::Go { to: *to, account: id },
            (Leads::Log, Some(id)) => Command::ShowLog(id.clone()),
            (Leads::Setting(title), Some(id)) => Command::FindSetting { title, account: id.clone() },
            (_, None) => return None, // they are all about an account
        };
        let mut reason = String::new();
        let (mut side, mut extra, mut detail) = (None, Extra::None, String::new());
        let (tone, value) = match (kind, account) {
            (Kind::Managed, Some(account)) if account.remote_paired > 0 => {
                (Tone::Plain, self.count("remote-count", account.remote_paired as usize))
            }
            // The snapshot also says 0 if the list cannot be read.
            (Kind::Managed, _) => (Tone::Unknown, self.t("home-unknown")),
            (Kind::Tailcat, _) => self.tunnels(&mut reason),
            (kind, Some(a)) if SAYS.contains(&kind) && nodes::not_ready(a).is_some() => {
                let (tone, value, was) = self.no_data(a);
                detail = was;
                (tone, value)
            }
            (Kind::Log, Some(a)) => {
                let (tone, value, first) = info::health(self.i18n, &a.health);
                detail = first;
                (tone, value)
            }
            (Kind::Netcheck, Some(a)) => {
                side = self.measure(a);
                let (tone, value, hint) = info::netcheck(self.i18n, None);
                detail = hint;
                (tone, value)
            }
            (Kind::TailnetMap, Some(a)) => {
                extra = Extra::Dots(info::dots(a, info::DOTS));
                self.online(a)
            }
            (Kind::Drive, Some(a)) => self.sharing(a),
            // The answer comes while the tile can be seen.
            (Kind::Dns | Kind::Serve, Some(_)) => (Tone::Busy, self.t("home-info-asking")),
            _ => (Tone::Plain, self.t("home-open")),
        };
        Some(Content { tone, value, detail, reason, side, extra, open })
    }

    /// The button that starts the network test, while it can measure.
    fn measure(&self, a: &Account) -> Option<Button> {
        (self.is_current() && is_connected(a)).then(|| Button {
            icon: Icon::Diagnostics,
            text: self.t("home-info-measure"),
            name: self.named("home-info-measure-of", &a.name),
            primary: false,
            command: Command::Measure(a.id.clone()),
        })
    }

    fn online(&self, a: &Account) -> (Tone, String) {
        let online = a.peers.iter().filter(|peer| peer.online).count();
        let counts = [("online", online.into()), ("all", a.peers.len().into())];
        (Tone::Plain, self.i18n.tf("home-devices-online", &counts))
    }

    /// The folders of this computer that others can use.
    fn sharing(&self, a: &Account) -> (Tone, String) {
        match &a.sharing {
            None => (Tone::Unknown, self.t("home-unknown")),
            Some(sharing) if !sharing.problem.is_empty() => (Tone::Warn, self.t("home-info-sharing-problem")),
            Some(sharing) if sharing.on => (Tone::Plain, self.count("home-info-sharing", sharing.served as usize)),
            Some(_) => (Tone::Plain, self.t("home-info-sharing-off")),
        }
    }

    /// Of all accounts. With a problem, an empty list says nothing.
    fn tunnels(&self, reason: &mut String) -> (Tone, String) {
        let Some(all) = self.view.snapshot.tailcat.as_ref().filter(|_| self.is_current()) else {
            return (Tone::Unknown, self.t("home-unknown"));
        };
        reason.clone_from(&all.problem);
        let on = all.tunnels.iter().filter(|tunnel| tunnel.state != "stopped").count();
        let counts = [("on", on.into()), ("count", all.tunnels.len().into())];
        match (all.tunnels.is_empty(), all.problem.is_empty()) {
            (true, true) => (Tone::Plain, self.t("home-open")),
            (true, false) => (Tone::Unknown, self.t("home-unknown")),
            (false, ok) => (if ok { Tone::Plain } else { Tone::Warn }, self.i18n.tf("tailcat-row", &counts)),
        }
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use tailsocks_backend::protocol::{Tailcat, TailcatTunnel};
    use tailsocks_backend::{Link, Snapshot, View};

    use super::super::SystemProxy;
    use super::super::testing::{LOST, account, tile, with};
    use super::*;
    use crate::i18n::I18n;
    use crate::screens::settings::table;

    #[test]
    fn each_one_only_opens_its_page() {
        let account = account();
        with(Link::Connected, std::slice::from_ref(&account), &SystemProxy::Off, |home| {
            for (kind, icon, leads) in &PAGES {
                let open = home.content(*kind, Some(&account)).unwrap().open;
                let id = || account.id.clone();
                match leads {
                    // One that is about no account chooses none.
                    Leads::Page(to) => {
                        let account = kind.of_account().then(id);
                        assert_eq!(open, Command::Go { to: *to, account });
                    }
                    Leads::Log => assert_eq!(open, Command::ShowLog(id())),
                    Leads::Setting(title) => {
                        assert_eq!(open, Command::FindSetting { title, account: id() });
                        assert!(table::category_of(title).is_some(), "{title}");
                    }
                }
                assert_eq!(super::super::icon(*kind), *icon);
            }
        });
        assert_eq!(Kind::ALL.iter().filter(|kind| page(**kind).is_some()).count(), PAGES.len());
        assert_eq!(Kind::ALL[14..].len(), PAGES.len(), "each new kind opens one");
    }

    #[test]
    fn nothing_managed_is_not_said_because_the_list_may_be_unreadable() {
        let paired = |count| Account { remote_paired: count, ..account() };
        let shown = |link, count| tile(link, Kind::Managed, &paired(count));
        assert_eq!(shown(Link::Connected, 2).tone, Tone::Plain);
        assert!(shown(Link::Connected, 2).value.contains('2'));
        assert_eq!(
            (shown(Link::Connected, 0).tone, shown(Link::Connected, 0).value),
            (Tone::Unknown, "Unknown".into())
        );
        for link in LOST {
            let content = shown(link, 2);
            assert!(content.tone == Tone::Unknown && content.value == "Unknown" && content.detail.contains('2'));
        }
        assert!(has_something(Kind::Managed, &paired(1)) && !has_something(Kind::Managed, &paired(0)));
        assert!(has_something(Kind::Serve, &paired(0)));
    }

    #[test]
    fn tunnels_are_unknown_without_the_layer_or_its_list() {
        let shown = |link, tailcat| {
            let view = View { link, snapshot: Arc::new(Snapshot { tailcat, ..Snapshot::default() }) };
            let home = Home { view: &view, i18n: &I18n::new(Some("en")), system_proxy: &SystemProxy::Off };
            let content = home.content(Kind::Tailcat, None).unwrap();
            (content.tone, content.value)
        };
        let tunnel = |state: &str| TailcatTunnel { state: state.into(), ..TailcatTunnel::default() };
        let all = Tailcat { tunnels: vec![tunnel("stopped"), tunnel("a new one")], ..Tailcat::default() };
        let (tone, value) = shown(Link::Connected, Some(all.clone()));
        assert!(tone == Tone::Plain && value.contains('1') && value.contains('2'), "{value}");
        assert_eq!(shown(Link::Connected, Some(Tailcat::default())), (Tone::Plain, "Open".into()));
        let unknown = || (Tone::Unknown, "Unknown".to_owned());
        assert_eq!(shown(Link::Connected, None), unknown(), "an older layer");
        assert_eq!(shown(Link::Connecting, Some(all.clone())), unknown());
        let damaged = Tailcat { problem: "damaged".into(), ..Tailcat::default() };
        assert_eq!(shown(Link::Connected, Some(damaged.clone())), unknown());
        assert_eq!(shown(Link::Connected, Some(Tailcat { tunnels: all.tunnels, ..damaged })).0, Tone::Warn);
    }
}
