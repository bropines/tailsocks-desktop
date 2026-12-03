//! How much an account makes reachable, and how far, for the line at the top.
//! It is like the summary in Android's core/Exposure.kt at c2224f4b.

use tailsocks_backend::Account;
use tailsocks_backend::protocol::Exposure;

use crate::design::Tone;
use crate::i18n::I18n;

#[derive(Debug, Default, PartialEq)]
pub struct Summary {
    internet: usize,
    tailnet: usize,
    /// Something is not known, so there can be more.
    incomplete: bool,
}

/// With blocked incoming connections, the tailnet reaches nothing but the
/// relay, which has a UDP port of its own.
pub fn summary(account: &Account, exposure: Option<&Exposure>) -> Summary {
    let mut out = Summary::default();
    let serve = exposure.and_then(|exposure| exposure.serve.as_ref());
    let node = exposure.and_then(|exposure| exposure.node.as_ref());
    let unknown = serve.is_none_or(|serve| !serve.fixed.is_empty()) || node.is_none();
    out.incomplete = unknown || account.settings.is_none() || account.reach.is_some();

    let shared = serve.into_iter().flat_map(|serve| &serve.entries).filter(|entry| !entry.unused);
    let (internet, tailnet): (Vec<_>, Vec<_>) = shared.partition(|entry| entry.internet);
    out.internet = internet.len();
    out.tailnet = tailnet.len();
    if let Some(settings) = &account.settings {
        let others = !settings.strict || !settings.open_ports.is_empty();
        out.tailnet += [settings.open_socks, settings.open_http, others].into_iter().filter(|open| *open).count();
    }
    if let Some(node) = node {
        let relay = node.more.iter().filter(|what| *what == "peer_relay").count();
        if node.shields_up {
            (out.internet, out.tailnet) = (0, relay);
            return out;
        }
        // Services are counted by what they share.
        let more = node.more.iter().filter(|what| *what != "services").count();
        let offered = [!node.routes.is_empty(), node.exit_node, node.ssh, node.taildrop];
        out.tailnet += more + offered.into_iter().filter(|on| *on).count();
    }
    out
}

impl Summary {
    pub fn line(&self, i18n: &I18n) -> (Tone, String) {
        let args = [("internet", self.internet.into()), ("tailnet", self.tailnet.into())];
        match () {
            _ if self.internet > 0 && self.incomplete => (Tone::Bad, i18n.tf("exposed-some", &args)),
            _ if self.internet > 0 => (Tone::Bad, i18n.tf("exposed-all", &args)),
            _ if self.incomplete => (Tone::Unknown, i18n.tf("exposed-some", &args)),
            _ if self.tailnet > 0 => (Tone::Info, i18n.tf("exposed-all", &args)),
            _ => (Tone::Good, i18n.t("exposed-nothing")),
        }
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::{ExposedNode, Reach, Serve, ServeEntry, Settings};

    use super::*;

    fn known(node: ExposedNode, entries: Vec<ServeEntry>) -> Exposure {
        Exposure { serve: Some(Serve { entries, ..Serve::default() }), node: Some(node), ..Exposure::default() }
    }

    fn account(settings: Settings) -> Account {
        Account { settings: Some(settings), ..Account::default() }
    }

    fn counts(summary: &Summary) -> (usize, usize) {
        (summary.internet, summary.tailnet)
    }

    #[test]
    fn counts_what_the_internet_and_the_tailnet_reach() {
        let public = ServeEntry { internet: true, ..ServeEntry::default() };
        let unused = ServeEntry { internet: true, unused: true, ..ServeEntry::default() };
        let node = ExposedNode {
            routes: vec!["10.0.0.0/8".into(), "192.168.1.0/24".into()],
            exit_node: true,
            ssh: true,
            taildrop: true,
            more: vec!["web_client".into(), "peer_relay".into(), "services".into()],
            ..ExposedNode::default()
        };
        let entries = vec![public, unused, ServeEntry::default()];
        let open = account(Settings { open_socks: true, open_http: true, ..Settings::default() });
        let all = summary(&open, Some(&known(node.clone(), entries.clone())));
        // One of Serve, two proxies, other programs, four offers, two more.
        assert_eq!((counts(&all), all.incomplete), ((1, 10), false));

        let blocked = ExposedNode { shields_up: true, ..node };
        assert_eq!(counts(&summary(&open, Some(&known(blocked, entries)))), (0, 1), "only the relay");

        let strict = account(Settings { strict: true, ..Settings::default() });
        let nothing = summary(&strict, Some(&known(ExposedNode::default(), vec![])));
        assert_eq!(nothing, Summary::default());
        assert_eq!(nothing.line(&I18n::new(Some("en"))).0, Tone::Good);
        let ports = account(Settings { strict: true, open_ports: "22".into(), ..Settings::default() });
        assert_eq!(counts(&summary(&ports, Some(&known(ExposedNode::default(), vec![])))), (0, 1));
    }

    /// Nothing that is not known may look as if all was closed.
    #[test]
    fn it_never_says_nothing_if_something_is_not_known() {
        let i18n = I18n::new(Some("en"));
        let strict = account(Settings { strict: true, ..Settings::default() });
        let full = known(ExposedNode::default(), vec![]);
        let without_serve = Exposure { serve: None, ..full.clone() };
        let without_node = Exposure { node: None, ..full.clone() };
        let mut strange = full.clone();
        strange.serve.as_mut().unwrap().fixed = "unknown_parts".into();
        let reach = Some(Reach { state: "may_be_open".into(), reason: "x".into(), ..Reach::default() });
        let not_in_force = Account { reach, ..strict.clone() };
        for (account, exposure) in [
            (&strict, None),
            (&strict, Some(&without_serve)),
            (&strict, Some(&without_node)),
            (&strict, Some(&strange)),
            (&not_in_force, Some(&full)),
            (&Account::default(), Some(&full)),
        ] {
            assert_eq!(summary(account, exposure).line(&i18n).0, Tone::Unknown, "{exposure:?}");
        }
        let public = ServeEntry { internet: true, ..ServeEntry::default() };
        let without_node = Exposure { node: None, ..known(ExposedNode::default(), vec![public]) };
        assert_eq!(summary(&strict, Some(&without_node)).line(&i18n).0, Tone::Bad, "the internet comes first");
    }
}
