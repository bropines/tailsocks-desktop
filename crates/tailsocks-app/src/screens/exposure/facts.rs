//! What an account makes reachable besides Serve, as rows that only say what
//! is so and lead to where it can be changed.

use tailsocks_backend::Account;
use tailsocks_backend::protocol::{ExposedNode, Settings};

use super::super::managed::words as managed;
use super::super::offers::has_ssh;
use super::super::{lan, reach};
use crate::design::Tone;
use crate::design::look::Os;
use crate::i18n::I18n;

/// Where something can be changed.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum To {
    /// The message of its title.
    Setting(&'static str),
    Files,
}

#[derive(Debug, PartialEq)]
pub struct Fact {
    pub title: String,
    pub tone: Tone,
    pub line: String,
    pub info: String,
    /// `None` if the app cannot change it.
    pub to: Option<To>,
}

/// The groups with the messages of their headings. `node` is `None` while it
/// is not known, and then nothing about it looks as if it was off.
pub fn groups(i18n: &I18n, account: &Account, node: Option<&ExposedNode>) -> [(&'static str, Vec<Fact>); 3] {
    [
        ("serve-group-ports", ports(i18n, account)),
        ("serve-group-device", device(i18n, account, node)),
        ("serve-group-others", others(i18n, node)),
    ]
}

fn fact(i18n: &I18n, title: &str, (tone, line): (Tone, String), to: Option<To>) -> Fact {
    Fact { title: i18n.t(title), tone, line, info: i18n.t(&format!("{title}-hint")), to }
}

fn unknown(i18n: &I18n) -> (Tone, String) {
    (Tone::Unknown, i18n.t("serve-unknown"))
}

/// What the settings say. While tailscaled may not follow them, that is what
/// counts.
fn ports(i18n: &I18n, account: &Account) -> Vec<Fact> {
    let state = |of: &dyn Fn(&Settings) -> (Tone, String)| match (reach::short(account), &account.settings) {
        (Some(problem), _) => (Tone::Bad, i18n.t(problem)),
        (None, Some(settings)) => of(settings),
        (None, None) => unknown(i18n),
    };
    let proxy = |open: bool| match (open, account.options.proxy_auth) {
        (false, _) => (Tone::Good, i18n.t("serve-closed")),
        (true, true) => (Tone::Warn, i18n.t("serve-open-password")),
        (true, false) => (Tone::Bad, i18n.t("serve-open-no-password")),
    };
    let udp = |s: &Settings| match (s.open_socks && !s.strict, s.open_udp) {
        (false, _) => (Tone::Good, i18n.t("serve-closed")),
        (true, None) => unknown(i18n), // an older layer
        (true, Some(false)) => (Tone::Warn, i18n.t("serve-udp-protected")),
        (true, Some(true)) => (Tone::Bad, i18n.t("serve-udp-open")),
    };
    let programs = |s: &Settings| match (s.strict, s.open_ports.as_str()) {
        (false, _) => (Tone::Info, i18n.t("serve-programs-open")),
        (true, "") => (Tone::Good, i18n.t("serve-programs-closed")),
        (true, ports) => {
            let ports = ports.replace(',', ", ");
            (Tone::Info, i18n.tf("serve-programs-ports", &[("ports", ports.into())]))
        }
    };
    let to = |title| Some(To::Setting(title));
    vec![
        fact(i18n, "serve-socks", state(&|s| proxy(s.open_socks)), to("more-open-socks")),
        fact(i18n, "serve-http", state(&|s| proxy(s.open_http)), to("more-open-http")),
        fact(i18n, "serve-udp", state(&udp), to("more-udp")),
        fact(i18n, "serve-programs", state(&programs), to("more-strict")),
        local_network(i18n, account),
    ]
}

/// What tailscaled says is open. An old answer is not shown here: this page
/// needs the layer.
fn local_network(i18n: &I18n, account: &Account) -> Fact {
    let (tone, line) = lan::summary(i18n, account, true);
    let to = Some(To::Setting("lan-title"));
    Fact { title: i18n.t("lan-title"), tone, line, info: i18n.t("lan-hint"), to }
}

/// A value of the node that is on, off or not known.
fn switch(i18n: &I18n, value: Option<bool>, on: (Tone, &str), off: (Tone, &str)) -> (Tone, String) {
    match value {
        Some(true) => (on.0, i18n.t(on.1)),
        Some(false) => (off.0, i18n.t(off.1)),
        None => unknown(i18n),
    }
}

/// The folders are what the layer serves now.
fn device(i18n: &I18n, account: &Account, node: Option<&ExposedNode>) -> Vec<Fact> {
    let folders = match &account.sharing {
        None => unknown(i18n),
        Some(sharing) if sharing.problem == "share_consent" => unknown(i18n),
        Some(sharing) if sharing.problem == "share_running" => (Tone::Bad, i18n.t("own-problem-share_running")),
        Some(sharing) if sharing.served > 0 => {
            (Tone::Warn, i18n.tf("own-fact-on", &[("count", sharing.served.into())]))
        }
        Some(sharing) if sharing.problem == "share_unsaved" => (Tone::Warn, i18n.t("own-problem-share_unsaved")),
        Some(sharing) if sharing.on || !sharing.problem.is_empty() => (Tone::Info, i18n.t("own-line-none")),
        Some(_) => (Tone::Idle, i18n.t("own-line-off")),
    };
    let shields = (Tone::Good, "serve-incoming-blocked");
    let shields = switch(i18n, node.map(|n| n.shields_up), shields, (Tone::Info, "serve-incoming-allowed"));
    let files = switch(i18n, node.map(|n| n.taildrop), (Tone::Info, "serve-files-on"), (Tone::Idle, "serve-files-off"));
    let ssh = switch(i18n, node.map(|n| n.ssh), (Tone::Warn, "serve-on"), (Tone::Idle, "serve-off"));
    vec![
        fact(i18n, "serve-incoming", shields, Some(To::Setting("settings-shields"))),
        fact(i18n, "serve-files", files, Some(To::Files)),
        fact(i18n, "own-fact", folders, Some(To::Files)),
        fact(i18n, "managed-fact", managed::summary(i18n, account, true), Some(To::Setting(managed::TITLE))),
        fact(i18n, "serve-ssh", ssh, has_ssh(Os::THIS).then_some(To::Setting("offers-ssh"))),
    ]
}

/// The setting of something else that the device offers.
fn more(what: &str) -> Option<To> {
    Some(To::Setting(match what {
        "app_connector" => "offers-connector",
        "peer_relay" => "offers-relay",
        _ => return None,
    }))
}

fn others(i18n: &I18n, node: Option<&ExposedNode>) -> Vec<Fact> {
    let routes = match node {
        None => unknown(i18n),
        Some(node) if node.routes.is_empty() => (Tone::Idle, i18n.t("serve-off")),
        Some(node) if node.routes_waiting.is_empty() => (Tone::Warn, node.routes.join(", ")),
        Some(node) => {
            let args = [("all", node.routes.join(", ").into()), ("waiting", node.routes_waiting.join(", ").into())];
            (Tone::Warn, i18n.tf("serve-routes-waiting", &args))
        }
    };
    let exit = match node {
        Some(node) if node.exit_node && node.exit_node_waiting => (Tone::Warn, i18n.t("serve-exit-waiting")),
        _ => switch(i18n, node.map(|n| n.exit_node), (Tone::Warn, "serve-on"), (Tone::Idle, "serve-off")),
    };
    let to = |title| Some(To::Setting(title));
    let routes = fact(i18n, "serve-routes", routes, to("offers-routes"));
    let mut all = vec![routes, fact(i18n, "serve-exit", exit, to("offers-exit"))];
    for what in node.into_iter().flat_map(|node| &node.more) {
        let id = format!("serve-more-{what}");
        let title = if i18n.has(&id) { i18n.t(&id) } else { what.chars().take(60).collect() };
        let to = more(what);
        let info = i18n.t(match () {
            _ if what == "services" => "svc-more-hint",
            _ if to.is_some() => "serve-more-here-hint",
            _ => "serve-more-hint",
        });
        all.push(Fact { title, tone: Tone::Warn, line: i18n.t("serve-on"), info, to });
    }
    all
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::{Lan, LanState, Options, Reach, Sharing};

    use super::*;

    fn find<'a>(all: &'a [(&'static str, Vec<Fact>); 3], title: &str) -> &'a Fact {
        all.iter().flat_map(|(_, facts)| facts).find(|fact| fact.title == title).unwrap()
    }

    #[test]
    fn unknown_is_never_off() {
        let i18n = I18n::new(Some("en"));
        let all = groups(&i18n, &Account::default(), None);
        for fact in all.iter().flat_map(|(_, facts)| facts) {
            assert_eq!((fact.tone, fact.line.as_str()), (Tone::Unknown, "Not known"), "{}", fact.title);
            assert!(!fact.info.is_empty());
        }
        // An older layer does not say whether UDP is protected.
        let settings = Some(Settings { open_socks: true, ..Settings::default() });
        let all = groups(&i18n, &Account { settings, ..Account::default() }, None);
        assert_eq!(find(&all, "UDP of SOCKS5").tone, Tone::Unknown);
    }

    #[test]
    fn what_is_open_is_never_shown_as_closed() {
        let i18n = I18n::new(Some("en"));
        let settings = Settings { open_udp: Some(false), ..Settings::default() };
        let account = |settings: &Settings, proxy_auth| Account {
            settings: Some(settings.clone()),
            options: Options { proxy_auth, ..Options::default() },
            ..Account::default()
        };
        let closed = groups(&i18n, &account(&settings, false), None);
        for title in ["SOCKS5 proxy", "HTTP proxy", "UDP of SOCKS5"] {
            assert_eq!(find(&closed, title).tone, Tone::Good, "{title}");
        }
        assert_eq!(find(&closed, "Other programs").tone, Tone::Info);

        let open = Settings { open_socks: true, ..settings.clone() };
        let all = groups(&i18n, &account(&open, false), None);
        assert_eq!(find(&all, "SOCKS5 proxy").tone, Tone::Bad);
        assert_eq!((find(&all, "HTTP proxy").tone, find(&all, "UDP of SOCKS5").tone), (Tone::Good, Tone::Warn));
        assert_eq!(find(&groups(&i18n, &account(&open, true), None), "SOCKS5 proxy").tone, Tone::Warn);
        let no_udp_check = Settings { open_udp: Some(true), ..open.clone() };
        assert_eq!(find(&groups(&i18n, &account(&no_udp_check, true), None), "UDP of SOCKS5").tone, Tone::Bad);

        let strict = Settings { strict: true, open_ports: "5555,udp:1".into(), ..settings };
        assert!(find(&groups(&i18n, &account(&strict, false), None), "Other programs").line.contains("5555, udp:1"));

        // The settings are not in force.
        let reach = Some(Reach { state: "may_be_open".into(), reason: "x".into(), ..Reach::default() });
        let all = groups(&i18n, &Account { reach, ..account(&Settings::default(), false) }, None);
        for title in ["SOCKS5 proxy", "HTTP proxy", "UDP of SOCKS5", "Other programs"] {
            assert_eq!(find(&all, title).tone, Tone::Bad, "{title}");
        }
    }

    #[test]
    fn says_whether_folders_are_shared() {
        let i18n = I18n::new(Some("en"));
        let line = |sharing: Sharing| {
            let all = groups(&i18n, &Account { sharing: Some(sharing), ..Account::default() }, None);
            let fact = find(&all, "Shared folders (Taildrive)");
            (fact.tone, fact.line.clone(), fact.to)
        };
        let on = Sharing { on: true, ..Sharing::default() };
        assert_eq!(line(Sharing::default()), (Tone::Idle, "Nothing is shared".into(), Some(To::Files)));
        assert_eq!(line(on.clone()).0, Tone::Info);
        let (tone, text, _) = line(Sharing { served: 3, ..on });
        assert!(tone == Tone::Warn && text.contains('3'), "{text}");
        let damaged = Sharing { problem: "share_failed".into(), ..Sharing::default() };
        assert_ne!(line(damaged).1, "Nothing is shared");
        let with = |problem: &str| line(Sharing { problem: problem.into(), ..Sharing::default() });
        assert_eq!(with("share_consent").0, Tone::Unknown, "it is neither on nor off");
        assert_eq!([with("share_running").0, with("share_unsaved").0], [Tone::Bad, Tone::Warn]);
    }

    #[test]
    fn the_local_network_is_open_only_if_tailscaled_says_so() {
        let i18n = I18n::new(Some("en"));
        let with = |state: Option<&str>| {
            let addresses = |state: &str| vec![LanState { state: state.into(), ..LanState::default() }];
            let lan = state.map(|state| Lan { addresses: addresses(state), ..Lan::default() });
            let settings = Some(Settings::default());
            let account = Account { settings, lan, lan_known: state != Some("old layer"), ..Account::default() };
            let account = if account.lan_known { account } else { Account { lan: None, ..account } };
            find(&groups(&i18n, &account, None), "Access from the local network").tone
        };
        assert_eq!(with(Some("old layer")), Tone::Unknown);
        assert_eq!([with(None), with(Some("open"))], [Tone::Good, Tone::Warn]);
        assert_eq!([with(Some("closed")), with(Some("new"))], [Tone::Info, Tone::Unknown]);
    }

    #[test]
    fn says_what_the_device_offers() {
        let i18n = I18n::new(Some("en"));
        let node = ExposedNode {
            routes: vec!["10.0.0.0/8".into(), "192.168.1.0/24".into()],
            routes_waiting: vec!["192.168.1.0/24".into()],
            exit_node: true,
            ssh: true,
            more: vec!["web_client".into(), "something_new".into()],
            ..ExposedNode::default()
        };
        let all = groups(&i18n, &Account::default(), Some(&node));
        let routes = &find(&all, "Subnets").line;
        assert!(routes.contains("10.0.0.0/8, 192.168.1.0/24") && routes.matches("192.168.1.0/24").count() == 2);
        assert_eq!(find(&all, "Exit node").line, "On");
        assert_eq!(find(&all, "Tailscale SSH").tone, Tone::Warn);
        assert_eq!(find(&all, "something_new").line, "On", "also if it is new");
        assert!(all.iter().flat_map(|(_, facts)| facts).any(|fact| fact.title.contains("5252")));
        let waiting = ExposedNode { exit_node_waiting: true, ..node };
        assert_ne!(find(&groups(&i18n, &Account::default(), Some(&waiting)), "Exit node").line, "On");
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for what in ["web_client", "app_connector", "peer_relay", "services"] {
                assert!(i18n.has(&format!("serve-more-{what}")), "{language}: {what}");
            }
        }
        // What has a setting here leads to it, and the rest does not.
        let to = |title: &str| find(&all, title).to;
        assert_eq!(to("Subnets"), Some(To::Setting("offers-routes")));
        assert_eq!(to("Exit node"), Some(To::Setting("offers-exit")));
        assert_eq!(to("Tailscale SSH").is_some(), has_ssh(Os::THIS));
        assert_eq!(to("something_new"), None);
        assert_eq!((more("app_connector"), more("web_client")), (Some(To::Setting("offers-connector")), None));
        // Each link leads to a setting that is there.
        for fact in all.iter().flat_map(|(_, facts)| facts) {
            if let Some(To::Setting(title)) = fact.to {
                assert!(super::super::super::settings::table::category_of(title).is_some(), "{title}");
            }
        }
    }
}
