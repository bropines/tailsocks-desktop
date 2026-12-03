//! Every setting that can be in a file. A new one is left out until it has an
//! entry here. Left out on purpose: keys, logins, passwords and the names for
//! them, the ports of the proxies, the control server, the name of this
//! computer in the tailnet, the exit node, saved proxies, folders, the hotkeys
//! and the quick toggles of the tray popover (they have IDs of accounts, and
//! the toggles are a choice for this computer's tray), what the menus of the system have, what the
//! home page says about single accounts, the start at login and the
//! main switch of notifications (the system has to allow both), TUN, what the
//! user has already seen, and the addresses of the local network where the
//! proxies are open: the user opens them after a look at that network.

use serde_json::{Value, json};
use tailsocks_backend::{Account, Process};

use crate::design::look::Os;
use crate::general::General;
use crate::general::store::SCALES;
use crate::home::layout::{HomeView, portable};
use crate::home::tiles;
use crate::i18n::I18n;

/// Settings with their values, in the order of the list. Each value fits its
/// [`Kind`].
pub type Values = Vec<(&'static Field, Value)>;

pub struct Field {
    /// In the file, so it never changes.
    pub key: &'static str,
    /// The message of its title on the settings page.
    pub title: &'static str,
    pub kind: Kind,
    /// The settings page shows the opposite of the value.
    pub opposite: bool,
    /// Only in the file if the user wants this kind of data there.
    pub private: Option<Private>,
    pub risk: Risk,
    /// The message that says what the risk is.
    pub why: &'static str,
    pub sends: Sends,
}

#[derive(Clone, Copy)]
pub enum Kind {
    Flag,
    /// Up to this one.
    Number(u64),
    /// One of [`SCALES`].
    Scale,
    /// Words, each with its message.
    Word(Words),
    /// Ports, networks or addresses with commas. The layer checks them.
    List,
    /// For the control server, without a name and a password.
    Proxy,
    /// A DNS-over-HTTPS address, or empty. The layer checks it.
    Doh,
    /// The tiles of a view of the home page, see [`portable`].
    Layout(HomeView),
}

type Words = &'static [(&'static str, &'static str)];

/// What may say something about the user and their networks.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Private {
    /// Those that the user gave the accounts here.
    Names,
    Networks,
    Dns,
    Proxy,
}

/// When a change makes something less safe.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Risk {
    Never,
    /// When it becomes true.
    On,
    /// When it becomes false.
    Off,
    /// When a list gets something that it did not have.
    More,
    Any,
}

/// How it is changed.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Sends {
    /// Where it is in the app's own settings.
    App(&'static str),
    HomeView,
    Layout(HomeView),
    Prefs,
    Settings,
    /// The WebDAV proxy. It is opened again if it is on.
    DriveProxy,
    /// This and the next ones restart a running account.
    Options,
    Control,
    Networks,
    Lan,
}

impl Sends {
    pub fn restarts(self) -> bool {
        matches!(self, Sends::Options | Sends::Control | Sends::Networks | Sends::Lan)
    }
}

const fn flag(key: &'static str, title: &'static str, sends: Sends) -> Field {
    Field { key, title, kind: Kind::Flag, opposite: false, private: None, risk: Risk::Never, why: "", sends }
}

const fn risky(field: Field, risk: Risk, why: &'static str) -> Field {
    Field { risk, why, ..field }
}

const fn word(key: &'static str, title: &'static str, sends: Sends, words: Words) -> Field {
    Field { kind: Kind::Word(words), ..flag(key, title, sends) }
}

const fn layout(key: &'static str, title: &'static str, view: HomeView) -> Field {
    Field { kind: Kind::Layout(view), ..flag(key, title, Sends::Layout(view)) }
}

const LANGUAGES: Words =
    &[("system", "general-language-system"), ("ru", "general-language-ru"), ("en", "general-language-en")];
const THEMES: Words =
    &[("system", "general-theme-system"), ("light", "general-theme-light"), ("dark", "general-theme-dark")];
const VIEWS: Words = &[
    ("phone", "home-view-phone"),
    ("accounts", "home-view-accounts"),
    ("one", "home-view-one"),
    ("all", "home-view-all"),
];
const ICONS: Words = &[
    ("fox_sock", "look-icon-fox-sock"),
    ("flat_curl", "look-icon-flat-curl"),
    ("line_tail", "look-icon-line-tail"),
    ("pixel_sock", "look-icon-pixel-sock"),
    ("pixel_fox", "look-icon-pixel-fox"),
    ("sleepy_fox", "look-icon-sleepy-fox"),
    ("facet_fox", "look-icon-facet-fox"),
    ("sock_thief", "look-icon-sock-thief"),
    ("mesh_paw", "look-icon-mesh-paw"),
    ("stocking", "look-icon-stocking"),
    ("pumpkin", "look-icon-pumpkin"),
    ("knit", "look-icon-knit"),
    ("hex_tile", "look-icon-hex-tile"),
];
const MAC_STYLES: Words =
    &[("auto", "home-mac-style-auto"), ("previous", "home-mac-style-previous"), ("new", "home-mac-style-new")];
const TRANSPARENCIES: Words =
    &[("system", "home-transparency-system"), ("less", "home-transparency-less"), ("off", "home-transparency-off")];
const BACKS: Words = &[
    ("auto", "home-back-auto"),
    ("mica", "home-back-mica"),
    ("micaalt", "home-back-mica-alt"),
    ("acrylic", "home-back-acrylic"),
    ("blur", "home-back-blur"),
];

/// Of a notification that warns about something.
const fn warning(key: &'static str, title: &'static str, path: &'static str) -> Field {
    risky(flag(key, title, Sends::App(path)), Risk::Off, "backup-risk-notify")
}

pub static APP: &[Field] = &[
    word("language", "general-language", Sends::App("/language"), LANGUAGES),
    word("theme", "general-theme", Sends::App("/theme"), THEMES),
    Field { kind: Kind::Scale, ..flag("scale", "general-scale", Sends::App("/scale")) },
    word("home_view", "home-view", Sends::HomeView, VIEWS),
    layout("home_layout_phone", "backup-layout-phone", HomeView::Phone),
    layout("home_layout_accounts", "backup-layout-accounts", HomeView::Accounts),
    layout("home_layout_one", "backup-layout-one", HomeView::One),
    layout("home_layout_all", "backup-layout-all", HomeView::All),
    word("icon", "look-icon", Sends::App("/icon"), ICONS),
    word("mac_style", "home-mac-style", Sends::App("/mac_style"), MAC_STYLES),
    word("transparency", "home-transparency", Sends::App("/transparency"), TRANSPARENCIES),
    word("window_back", "home-back", Sends::App("/window_back"), BACKS),
    flag("show_news", "general-show-news", Sends::App("/show_news")),
    flag("start_hidden", "general-login-hidden", Sends::App("/start_hidden")),
    flag("disk_disconnect", "disk-auto", Sends::App("/disk_disconnect")),
    flag("notify_login", "general-kind-login", Sends::App("/notifications/login")),
    flag("notify_key_expiry", "general-kind-key-expiry", Sends::App("/notifications/key_expiry")),
    flag("notify_files", "general-kind-files", Sends::App("/notifications/files")),
    flag("notify_admin", "general-kind-admin", Sends::App("/notifications/admin")),
    warning("notify_stopped", "general-kind-stopped", "/notifications/stopped"),
    warning("notify_exit_node", "general-kind-exit-node", "/notifications/exit_node"),
    warning("notify_kill_switch", "general-kind-kill-switch", "/notifications/kill_switch"),
    warning("notify_managed_changes", "general-kind-managed-changes", "/notifications/managed_changes"),
    risky(
        flag("update_on_launch", "updates-on-launch", Sends::App("/updates/on_launch")),
        Risk::Any,
        "backup-risk-updates",
    ),
    flag("update_betas", "updates-betas", Sends::App("/updates/betas")),
    flag("experimental_share", "exp-share", Sends::App("/experimental/share")),
    flag("experimental_offer", "exp-offer", Sends::App("/experimental/offer")),
    flag("experimental_tailcat", "exp-tailcat", Sends::App("/experimental/tailcat")),
    flag("experimental_admin", "exp-admin", Sends::App("/experimental/admin")),
    flag("experimental_remote", "exp-remote", Sends::App("/experimental/remote")),
    flag("experimental_byedpi", "exp-byedpi", Sends::App("/experimental/byedpi")),
    flag("experimental_lock_sign", "exp-lock", Sends::App("/experimental/lock_sign")),
    flag("experimental_extra_args", "exp-extra", Sends::App("/experimental/extra_args")),
    flag("experimental_webdav", "exp-webdav", Sends::App("/experimental/webdav")),
    flag("experimental_tv", "exp-tv", Sends::App("/experimental/tv")),
    flag("experimental_folders", "exp-folders", Sends::App("/experimental/folders")),
    flag("experimental_lan", "exp-lan", Sends::App("/experimental/lan")),
    flag("experimental_managed", "exp-managed", Sends::App("/experimental/managed")),
    flag("experimental_agents", "exp-agents", Sends::App("/experimental/agents")),
    flag("experimental_tun", "exp-tun", Sends::App("/experimental/tun")),
];

pub static ACCOUNT: &[Field] = &[
    risky(flag("kill_switch", "protection-kill-switch", Sends::Options), Risk::Off, "backup-risk-kill-switch"),
    risky(flag("kill_switch_dns", "protection-kill-dns", Sends::Options), Risk::On, "backup-risk-kill-dns"),
    risky(flag("kill_switch_cgnat", "protection-kill-cgnat", Sends::Options), Risk::On, "backup-risk-around"),
    risky(flag("kill_switch_search", "protection-kill-search", Sends::Options), Risk::On, "backup-risk-search"),
    Field {
        kind: Kind::List,
        private: Some(Private::Networks),
        ..risky(flag("kill_switch_allow", "networks", Sends::Networks), Risk::More, "backup-risk-around")
    },
    risky(flag("exit_node_lan", "more-lan", Sends::Prefs), Risk::On, "backup-risk-lan"),
    risky(flag("shields_up", "settings-shields", Sends::Prefs), Risk::Off, "backup-risk-incoming"),
    risky(flag("accept_routes", "settings-routes", Sends::Prefs), Risk::On, "backup-risk-routes"),
    Field {
        opposite: true,
        ..risky(flag("tailnet_dns_off", "more-dns", Sends::Prefs), Risk::On, "backup-risk-dns-off")
    },
    Field {
        kind: Kind::List,
        private: Some(Private::Dns),
        ..risky(flag("dns_servers", "control-dns", Sends::Control), Risk::Any, "backup-risk-dns")
    },
    Field {
        opposite: true,
        ..risky(flag("dns_rescue_off", "control-rescue", Sends::Control), Risk::Off, "backup-risk-rescue")
    },
    risky(flag("dns_without_control_proxy", "control-dns-direct", Sends::Control), Risk::On, "backup-risk-dns-direct"),
    Field {
        kind: Kind::Doh,
        private: Some(Private::Dns),
        ..risky(flag("proxy_doh", "control-doh", Sends::Control), Risk::Any, "backup-risk-doh")
    },
    Field {
        kind: Kind::Proxy,
        private: Some(Private::Proxy),
        ..risky(flag("control_proxy", "control-proxy", Sends::Control), Risk::Any, "backup-risk-proxy")
    },
    risky(flag("no_system_proxy", "control-no-system-proxy", Sends::Control), Risk::On, "backup-risk-no-system-proxy"),
    Field { opposite: true, ..flag("control_port_80", "more-port", Sends::Options) },
    Field { opposite: true, ..risky(flag("http_off", "http-use", Sends::Options), Risk::Off, "backup-risk-http") },
    risky(flag("open_socks", "more-open-socks", Sends::Settings), Risk::On, "backup-risk-open"),
    risky(flag("open_http", "more-open-http", Sends::Settings), Risk::On, "backup-risk-open"),
    Field { opposite: true, ..risky(flag("open_udp", "more-udp", Sends::Settings), Risk::On, "backup-risk-udp") },
    risky(flag("strict", "more-strict", Sends::Settings), Risk::Off, "backup-risk-incoming"),
    Field {
        kind: Kind::List,
        ..risky(flag("open_ports", "more-ports", Sends::Settings), Risk::More, "backup-risk-ports")
    },
    risky(flag("stop_if_open", "more-stop", Sends::Settings), Risk::Off, "backup-risk-stop"),
    Field {
        opposite: true,
        ..risky(
            flag("drive_redirects", "drive-guard-redirects", Sends::DriveProxy),
            Risk::On,
            "backup-risk-drive-redirects",
        )
    },
    Field {
        opposite: true,
        ..risky(flag("drive_any_pages", "drive-guard-pages", Sends::DriveProxy), Risk::On, "backup-risk-drive-pages")
    },
    risky(flag("lan_return", "lan-return", Sends::Lan), Risk::On, "backup-risk-lan-return"),
    risky(flag("lan_this_computer", "lan-computer", Sends::Lan), Risk::On, "backup-risk-lan-computer"),
    flag("taildrop_watch", "more-watch", Sends::Options),
    Field { kind: Kind::Number(99), ..flag("restart_limit", "more-restarts", Sends::Settings) },
];

/// No list and no address is longer, in bytes.
const MAX_TEXT: usize = 4096;

/// Nothing after the port, and nothing before the host. So there is no name
/// and no password.
fn is_proxy(text: &str) -> bool {
    let rest = ["socks5://", "socks5h://", "http://", "https://"].iter().find_map(|kind| text.strip_prefix(kind));
    let plain = |b: u8| b.is_ascii_alphanumeric() || b"-._:%[]".contains(&b);
    matches!(text, "" | "none") || rest.is_some_and(|rest| !rest.is_empty() && rest.bytes().all(plain))
}

/// An http or https address with a host and perhaps a path, without a name, a
/// query or anything that could read differently.
fn is_doh(text: &str) -> bool {
    let rest = ["http://", "https://"].iter().find_map(|kind| text.strip_prefix(kind));
    let plain = |b: u8| b.is_ascii_alphanumeric() || b"-._:%[]/".contains(&b);
    text.is_empty() || rest.is_some_and(|rest| !rest.is_empty() && !rest.starts_with('/') && rest.bytes().all(plain))
}

/// Anything else, such as a character that looks like a comma, could mean
/// something else for the layer than for the person who reads it.
fn is_list(text: &str) -> bool {
    text.bytes().all(|b| b.is_ascii_alphanumeric() || b".:/,; ".contains(&b))
}

/// The address without its user name, which may be as secret as a password.
fn without_name(proxy: &str) -> String {
    match proxy.split_once("://") {
        Some((kind, rest)) => format!("{kind}://{}", rest.rsplit_once('@').map_or(rest, |(_, host)| host)),
        None => proxy.to_owned(),
    }
}

fn entries(list: &str) -> impl Iterator<Item = &str> {
    list.split([',', ';', ' ']).filter(|entry| !entry.is_empty())
}

impl Field {
    /// Whether it can have this value at all.
    pub fn accepts(&self, value: &Value) -> bool {
        let text = |fits: fn(&str) -> bool| value.as_str().is_some_and(|text| text.len() <= MAX_TEXT && fits(text));
        match self.kind {
            Kind::Flag => value.is_boolean(),
            Kind::Number(most) => value.as_u64().is_some_and(|n| n <= most),
            Kind::Scale => value.as_u64().is_some_and(|n| SCALES.iter().any(|scale| u64::from(*scale) == n)),
            Kind::Word(words) => words.iter().any(|(word, _)| value.as_str() == Some(*word)),
            Kind::List => text(is_list),
            Kind::Proxy => text(is_proxy),
            Kind::Doh => text(is_doh),
            Kind::Layout(view) => value.as_str().is_some_and(|text| portable::is_text(view, text)),
        }
    }

    /// Whether this change makes something less safe. The values differ.
    pub fn is_risky(&self, old: &Value, new: &Value) -> bool {
        match self.risk {
            Risk::Never => false,
            Risk::On => new.as_bool() != Some(false),
            Risk::Off => new.as_bool() != Some(true),
            Risk::More => {
                let [old, new] = [old, new].map(|value| value.as_str().unwrap_or_default());
                entries(new).any(|entry| !entries(old).any(|known| known == entry))
            }
            Risk::Any => true,
        }
    }

    /// The value as the settings page shows it.
    pub fn show(&self, i18n: &I18n, value: &Value) -> String {
        let text = value.as_str().unwrap_or_default();
        match self.kind {
            Kind::Flag if (value.as_bool() == Some(true)) != self.opposite => i18n.t("backup-on"),
            Kind::Flag => i18n.t("backup-off"),
            Kind::Number(_) => value.to_string(),
            Kind::Scale => format!("{value}%"),
            Kind::Word(words) => {
                let message = words.iter().find(|(word, _)| *word == text);
                message.map_or_else(String::new, |(_, message)| i18n.t(message))
            }
            Kind::List if text.is_empty() => i18n.t("backup-empty"),
            Kind::List => entries(text).collect::<Vec<_>>().join(", "),
            Kind::Proxy if text.is_empty() => i18n.t("control-kind-system"),
            Kind::Proxy if text == "none" => i18n.t("control-kind-none"),
            Kind::Proxy => text.to_owned(),
            Kind::Doh if text.is_empty() => i18n.t("control-doh-tailscale"),
            Kind::Doh => text.to_owned(),
            Kind::Layout(view) => {
                let (tiles, columns) = portable::shown(view, text);
                let tiles = tiles.map_or_else(
                    || i18n.t("backup-layout-default"),
                    |(kinds, unknown)| {
                        i18n.tf("backup-layout-tiles", &[("count", ((kinds.len() + unknown) as i64).into())])
                    },
                );
                match columns as i64 {
                    0 => tiles,
                    count => format!("{tiles}, {}", i18n.tf("backup-layout-columns", &[("count", count.into())])),
                }
            }
        }
    }

    /// What [`Field::show`] only counts, in its order.
    pub fn details(&self, i18n: &I18n, value: &Value) -> Option<String> {
        let Kind::Layout(view) = self.kind else { return None };
        let (kinds, unknown) = portable::shown(view, value.as_str()?).0?;
        let mut names: Vec<String> = kinds.into_iter().map(|kind| tiles::title(i18n, kind)).collect();
        if unknown > 0 {
            names.push(i18n.tf("backup-layout-unknown", &[("count", (unknown as i64).into())]));
        }
        Some(names.join(", "))
    }

    /// Some only exist on some systems.
    pub fn is_for(&self, os: Os) -> bool {
        match self.key {
            "mac_style" => os == Os::Mac,
            "transparency" => os.has_transparency(),
            "window_back" => os == Os::Windows,
            _ => true,
        }
    }

    /// What the account has now. `Err` is the message that says why that is
    /// not known.
    pub fn now(&self, account: &Account) -> Result<Value, &'static str> {
        let o = &account.options;
        let prefs = || {
            let usable = account.process == Process::Running && account.state != "NeedsLogin";
            account.prefs.as_ref().filter(|_| usable).ok_or("more-unknown")
        };
        let settings = || account.settings.as_ref().ok_or("more-old-layer");
        let drive = || account.drive_proxy.as_ref().ok_or("more-old-layer");
        Ok(match self.key {
            "kill_switch" => json!(o.kill_switch),
            "kill_switch_dns" => json!(o.kill_switch_dns),
            "kill_switch_cgnat" => json!(o.kill_switch_cgnat),
            "kill_switch_search" => json!(o.kill_switch_search),
            "kill_switch_allow" => json!(o.kill_switch_allow),
            "control_port_80" => json!(o.control_port_80),
            "http_off" => json!(o.http_off),
            "taildrop_watch" => json!(o.taildrop_watch),
            // Without an address they are off, and mean nothing.
            "lan_return" => json!(account.lan.as_ref().is_some_and(|lan| lan.reopens)),
            "lan_this_computer" => json!(account.lan.as_ref().is_some_and(|lan| lan.this_computer)),
            "dns_servers" => json!(o.dns_servers),
            "dns_rescue_off" => json!(o.dns_rescue_off),
            "dns_without_control_proxy" => json!(o.dns_without_control_proxy),
            "proxy_doh" => json!(o.proxy_doh),
            "control_proxy" => json!(without_name(&o.control_proxy)),
            "no_system_proxy" => json!(o.no_system_proxy),
            "exit_node_lan" => json!(prefs()?.exit_node_lan),
            "shields_up" => json!(prefs()?.shields_up),
            "accept_routes" => json!(prefs()?.accept_routes),
            "tailnet_dns_off" => json!(prefs()?.tailnet_dns_off),
            "restart_limit" => json!(settings()?.restart_limit),
            "open_socks" => json!(settings()?.open_socks),
            "open_http" => json!(settings()?.open_http),
            "strict" => json!(settings()?.strict),
            "open_ports" => json!(settings()?.open_ports),
            "open_udp" => json!(settings()?.open_udp.ok_or("more-old-layer")?),
            "stop_if_open" => json!(settings()?.stop_if_open.ok_or("more-old-layer")?),
            "drive_redirects" => json!(drive()?.allow_redirects),
            "drive_any_pages" => json!(drive()?.allow_any_pages),
            _ => return Err("settings-unknown"), // a test looks at all of them
        })
    }
}

/// The app's own settings as they are now.
pub fn of_app(general: &General) -> Values {
    let all = serde_json::to_value(general.settings()).unwrap_or_default();
    let now = |field: &Field| match field.sends {
        Sends::HomeView => Some(json!(general.home_view().id())),
        Sends::Layout(view) => portable::text(&all["home"], view).map(Value::from),
        Sends::App(path) => all.pointer(path).cloned(),
        _ => None,
    };
    let known = APP.iter().filter_map(|field| Some((field, now(field)?)));
    known.filter(|(field, value)| field.accepts(value)).collect()
}

/// The same for a file. The default channel of a version is no choice: after
/// an import it would stay, also in versions with another default. As on
/// Android, a home page that the user has not arranged is none either.
pub fn to_export(general: &General) -> Values {
    let chosen = general.store().has_chosen_channel();
    let all = of_app(general).into_iter();
    let is_choice = |field: &Field, value: &Value| match field.kind {
        Kind::Layout(_) => value != "",
        _ => chosen || field.key != "update_betas",
    };
    all.filter(|(field, value)| is_choice(field, value)).collect()
}

/// What of the app cannot be in a file, because it is broken here.
pub fn broken(general: &General) -> Vec<&'static Field> {
    let known = of_app(general);
    let is_known = |field: &Field| known.iter().any(|(there, _)| there.key == field.key);
    APP.iter().filter(|field| matches!(field.kind, Kind::Layout(_)) && !is_known(field)).collect()
}

#[cfg(test)]
mod tests {
    use std::collections::BTreeSet;

    use tailsocks_backend::protocol::Options;

    use super::super::testing::{account, field, general};
    use super::*;
    use crate::general::store::Settings;

    #[test]
    fn every_setting_has_its_texts_and_a_value() {
        let home = account("a1", "Home");
        let all = || APP.iter().chain(ACCOUNT);
        let keys: BTreeSet<&str> = all().map(|field| field.key).collect();
        assert_eq!(keys.len(), all().count(), "a key is there twice");
        assert_eq!(of_app(&general()).len(), APP.len());
        for field in ACCOUNT {
            assert!(field.accepts(&field.now(&home).unwrap()), "{}", field.key);
        }
        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            for field in all() {
                assert!(i18n.has(field.title), "{}", field.title);
                assert_eq!(field.risk == Risk::Never, field.why.is_empty(), "{}", field.key);
                assert!(field.why.is_empty() || i18n.has(field.why), "{}", field.why);
                if let Kind::Word(words) = field.kind {
                    assert!(words.iter().all(|(_, message)| i18n.has(message)), "{}", field.key);
                }
            }
        }
    }

    /// The app takes a word that it does not know for the default one.
    #[test]
    fn the_app_knows_every_word() {
        for field in APP {
            let (Kind::Word(words), Sends::App(path)) = (field.kind, field.sends) else { continue };
            for (word, _) in words {
                let mut all = serde_json::to_value(Settings::default()).unwrap();
                *all.pointer_mut(path).unwrap() = json!(word);
                let read: Settings = serde_json::from_value(all).unwrap();
                let again = serde_json::to_value(read).unwrap();
                assert_eq!(again.pointer(path), Some(&json!(word)), "{}", field.key);
            }
        }
        let shown: Vec<_> = crate::icon::ALL.iter().map(|(_, message, _)| *message).collect();
        assert_eq!(ICONS.iter().map(|(_, message)| *message).collect::<Vec<_>>(), shown);
    }

    /// The hotkeys and the quick toggles have IDs of accounts, which another
    /// computer does not have.
    #[test]
    fn what_has_ids_of_accounts_is_left_out() {
        for left_out in ["/hotkeys", "/quick_toggles"] {
            let all = serde_json::to_value(Settings::default()).unwrap();
            assert!(all.pointer(left_out).is_some(), "{left_out} is a setting");
            for field in APP {
                let Sends::App(path) = field.sends else { continue };
                assert!(!path.starts_with(left_out), "{} is in a file", field.key);
            }
        }
    }

    #[test]
    fn only_what_fits_is_accepted() {
        let accepts = |key: &str, value: Value| field(key).accepts(&value);
        assert!(accepts("strict", json!(true)) && !accepts("strict", json!("true")) && !accepts("strict", json!(1)));
        assert!(accepts("restart_limit", json!(99)) && !accepts("restart_limit", json!(100)));
        assert!(!accepts("restart_limit", json!(-1)) && !accepts("restart_limit", json!(1.5)));
        assert!(accepts("scale", json!(120)) && !accepts("scale", json!(95)) && !accepts("scale", json!("100")));
        assert!(accepts("theme", json!("dark")) && !accepts("theme", json!("Dark")) && !accepts("theme", Value::Null));
        for list in ["", "10.0.0.0/8, fd7a::/48", "22,udp:1234"] {
            assert!(accepts("open_ports", json!(list)), "{list}");
        }
        for list in ["10.0.0.0/8\n", "10.0.0.0\u{2044}8", "\u{202e}1", "1\u{a0}2"] {
            assert!(!accepts("kill_switch_allow", json!(list)), "{list:?}");
        }
        assert!(!accepts("dns_servers", json!("1,".repeat(MAX_TEXT))));
        for proxy in ["", "none", "socks5://127.0.0.1:1080", "https://proxy.example:443", "http://[::1]:3128"] {
            assert!(accepts("control_proxy", json!(proxy)), "{proxy}");
        }
        for proxy in ["socks5://name@host:1", "http://n:word@host:1", "ftp://host:1", "host:1", "http://", "http://h/"]
        {
            assert!(!accepts("control_proxy", json!(proxy)), "{proxy}");
        }
    }

    #[test]
    fn says_what_is_less_safe() {
        let risky = |key: &str, old: Value, new: Value| field(key).is_risky(&old, &new);
        for key in ["kill_switch", "shields_up", "strict", "stop_if_open", "dns_rescue_off", "notify_kill_switch"] {
            assert!(risky(key, json!(true), json!(false)) && !risky(key, json!(false), json!(true)), "{key}");
        }
        for key in ["lan_return", "lan_this_computer"] {
            assert!(risky(key, json!(false), json!(true)) && !risky(key, json!(true), json!(false)), "{key}");
        }
        assert!(ACCOUNT.iter().all(|field| !field.key.contains("address")), "they are opened only by the user");
        let around = ["kill_switch_dns", "kill_switch_cgnat", "kill_switch_search", "exit_node_lan", "accept_routes"];
        let others =
            ["tailnet_dns_off", "dns_without_control_proxy", "no_system_proxy", "open_socks", "open_http", "open_udp"];
        let drive = ["drive_redirects", "drive_any_pages"];
        for key in around.into_iter().chain(others).chain(drive) {
            assert!(risky(key, json!(false), json!(true)) && !risky(key, json!(true), json!(false)), "{key}");
        }
        for key in ["kill_switch_allow", "open_ports"] {
            assert!(risky(key, json!("1,2"), json!("2, 3")) && !risky(key, json!("1,2"), json!("2")), "{key}");
            assert!(risky(key, json!("10"), json!("1")), "a part of an entry is another one");
        }
        for doh in
            ["", "https://dns.adguard-dns.com/dns-query", "http://100.64.0.5:8053/dns-query", "https://[fd7a::1]/q"]
        {
            assert!(field("proxy_doh").accepts(&json!(doh)), "{doh}");
        }
        for doh in [
            "dns.example/q",
            "https://",
            "https:///q",
            "https://u:p@dns.example/",
            "https://dns.example/?a=1",
            "ftp://x",
        ] {
            assert!(!field("proxy_doh").accepts(&json!(doh)), "{doh}");
        }
        for key in ["dns_servers", "control_proxy", "proxy_doh", "update_on_launch"] {
            assert!(risky(key, json!("a"), json!("")) && risky(key, json!(""), json!("a")), "{key}");
        }
        assert!(!risky("restart_limit", json!(5), json!(0)) && !risky("taildrop_watch", json!(false), json!(true)));
    }

    #[test]
    fn shows_values_as_the_settings_do() {
        let i18n = I18n::new(Some("en"));
        let show = |key: &str, value: Value| field(key).show(&i18n, &value);
        assert_eq!([show("strict", json!(true)), show("strict", json!(false))], ["On", "Off"]);
        for key in ["open_udp", "drive_redirects", "drive_any_pages"] {
            assert_eq!(show(key, json!(true)), "Off", "{key}: the page shows the protection");
            assert_eq!(show(key, json!(false)), "On", "{key}: the page shows the protection");
        }
        assert_eq!([show("scale", json!(90)), show("theme", json!("dark"))], ["90%", "Dark"]);
        assert_eq!([show("open_ports", json!("22,23")), show("open_ports", json!(""))], ["22, 23", "Empty"]);
        assert_eq!(show("control_proxy", json!("none")), "No proxy");
    }

    #[test]
    fn what_is_not_known_is_not_off() {
        let running = account("a1", "Home");
        for unknown in [
            Account { process: Process::Stopped, ..running.clone() },
            Account { state: "NeedsLogin".into(), ..running.clone() },
            Account { prefs: None, ..running.clone() },
        ] {
            assert_eq!(field("shields_up").now(&unknown), Err("more-unknown"));
            assert_eq!(field("strict").now(&unknown), Ok(json!(false)));
        }
        let mut old = running.clone();
        old.settings.as_mut().unwrap().open_udp = None;
        assert_eq!(field("open_udp").now(&old), Err("more-old-layer"));
        old.drive_proxy = None;
        for key in ["drive_redirects", "drive_any_pages"] {
            assert_eq!(field(key).now(&running), Ok(json!(false)), "{key}");
            assert_eq!(field(key).now(&old), Err("more-old-layer"), "{key}");
        }
        assert_eq!(field("strict").now(&Account { settings: None, ..old }), Err("more-old-layer"));
        let options = Options { control_proxy: "socks5://user%40x@host:1080".into(), ..Options::default() };
        let proxy = field("control_proxy").now(&Account { options, ..running });
        assert_eq!(proxy, Ok(json!("socks5://host:1080")));
    }
}
