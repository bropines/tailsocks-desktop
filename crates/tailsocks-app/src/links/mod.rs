//! `tailsocks://` links. Any program and any website can open one, so a link
//! only chooses a page. It changes nothing, fills in nothing, and chooses no
//! account or device: otherwise it could change what the next click is about.
//!
//! They are those of Android's `ui/DeepLinks.kt` (commit `a9dae8cc`) whose
//! page is here, and three more pages. `settings?q=…`, `logs?category=…` and
//! `tailcat/add` would fill something in, so they are not here.

use std::time::{Duration, Instant};

use crate::design::look::Os;
use crate::screens::Screens;
use crate::screens::goto::Goto;
use crate::screens::settings::table;
use crate::ui::Page;

#[cfg(target_os = "macos")]
pub mod mac;

const SCHEME: &str = "tailsocks:";

/// What is sent instead of something that is no link, or a wrong one. It leads
/// nowhere, so the user hears that.
pub const WRONG: &str = SCHEME;

/// In bytes. All that lead somewhere are much shorter.
pub const MAX: usize = 256;

/// Where a link leads.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Target {
    Page(Page),
    Licenses,
    /// A test of the network, which only a click on it starts.
    Test(Goto),
    Taildrive,
    /// If that is hidden, its switch instead.
    Tailcat,
    /// The page that reads QR codes.
    Scan,
    /// A category of the settings, by its title.
    Category(&'static str),
    /// A setting, by its title. It is only shown and marked.
    Setting(&'static str),
}

const PAGES: &[(&str, Target)] = &[
    ("", Target::Page(Page::Home)), // Android's main screen
    ("exitnode", Target::Page(Page::ExitNodes)),
    ("peers", Target::Page(Page::Devices)),
    ("files", Target::Page(Page::Files)),
    ("logs", Target::Page(Page::Logs)),
    ("licenses", Target::Licenses),
    ("settings", Target::Page(Page::Settings)),
    ("dns", Target::Test(Goto::Dns)),
    ("netcheck", Target::Test(Goto::Netcheck)),
    ("serve", Target::Page(Page::Serve)),
    ("taildrive", Target::Taildrive),
    ("tailcat", Target::Tailcat),
    ("scan", Target::Scan),
    // Only here.
    ("accounts", Target::Page(Page::Accounts)),
    ("apps", Target::Page(Page::Apps)),
    ("diagnostics", Target::Page(Page::Diagnostics)),
    ("admin", Target::Page(Page::Admin)),
    ("agents", Target::Page(Page::Agents)),
];

/// Android's names of its categories, with ours.
const CATEGORIES: &[(&str, &str)] = &[
    ("appearance", "settings-look"),
    ("account", "settings-account"),
    ("proxies", "settings-proxies"),
    ("dns", "settings-dns"),
    ("bypass", "settings-bypass"),
    ("background", "settings-background"),
    ("backup", "backup-title"),
    ("diagnostics", "settings-diagnostics"),
    ("advanced", "exp-title"),
];

/// Android's names of its settings, with ours. As there, one can be in another
/// category than the link says.
const SETTINGS: &[(&str, &str)] = &[
    ("theme_mode", "general-theme"),
    ("language", "general-language"),
    ("ui_scale", "general-scale"),
    ("app_icon", "look-icon"),
    ("show_changelog", "general-show-news"),
    ("update_check", "updates-on-launch"),
    ("update_beta", "updates-betas"),
    ("device_name", "settings-hostname"),
    ("logout", "settings-logout-title"),
    ("kill_switch", "protection-kill-switch"),
    ("kill_switch_dns", "protection-kill-dns"),
    ("kill_switch_cgnat", "protection-kill-cgnat"),
    ("kill_switch_allow", "networks"),
    ("exit_node_lan", "more-lan"),
    ("accept_routes", "settings-routes"),
    ("shields_up", "settings-shields"),
    ("socks5_address", "ports-title"),
    ("http_address", "ports-title"),
    ("socks5_username", "protection-password"),
    ("socks5_password", "protection-password"),
    ("tailnet_socks5", "more-open-socks"),
    ("tailnet_http_proxy", "more-open-http"),
    ("tailnet_udp_guard", "more-udp"),
    ("tailnet_strict", "more-strict"),
    ("tailnet_extra_ports", "more-ports"),
    ("magicdns", "more-dns"),
    ("dns_fallbacks", "control-dns"),
    ("dns_rescue", "control-rescue"),
    ("control_proxy", "control-proxy"),
    ("control_port", "more-port"),
    ("autostart", "general-login"),
    ("auto_reconnect_attempts", "more-restarts"),
    ("profile_export", "backup-export"),
    ("profile_import", "backup-import"),
    ("main_blocks", "home-edit-title"),
    ("advertise_exit_node", "offers-exit"),
    ("advertise_routes", "offers-routes"),
    ("advertise_tags", "offers-tags"),
    ("app_connector", "offers-connector"),
    ("posture", "offers-posture"),
    ("relay", "offers-relay"),
    ("relay_port", "offers-relay"),
    ("ssh", "offers-ssh"),
    ("tailnet_lock", "lock-state"),
    ("lan_access", "lan-title"),
    ("byedpi", "byedpi"),
    ("byedpi_flags", "byedpi"),
    ("byedpi_ipv6", "byedpi"),
    ("netmap_cache", "cache-use"),
    ("netmap_cache_clear", "cache-clear"),
    ("extra_args", "extra-title"),
    ("backup_full", "enc-create"),
    ("restore_full", "enc-open"),
    ("remote_management", "managed-title"),
];

fn find<T: Copy>(all: &[(&str, T)], name: &str) -> Option<T> {
    all.iter().find(|(known, _)| *known == name).map(|(_, found)| *found)
}

/// Whether it is short enough and has our scheme. It may still lead nowhere.
pub fn is_link(text: &str) -> bool {
    text.len() <= MAX && text.get(..SCHEME.len()).is_some_and(|scheme| scheme.eq_ignore_ascii_case(SCHEME))
}

/// Where the link leads, or `None` if it is not exactly one of those above.
/// None of them has a question, a user, a port or anything to decode, so
/// nothing is ever decoded.
pub fn parse(link: &str) -> Option<Target> {
    if !is_link(link) {
        return None;
    }
    let path = link[SCHEME.len()..].strip_prefix("//")?;
    let path: Vec<&str> = path.strip_suffix('/').unwrap_or(path).split('/').collect();
    match path[..] {
        [page] => find(PAGES, page),
        ["settings", category] => find(CATEGORIES, category).map(Target::Category),
        ["settings", category, setting] => {
            find(CATEGORIES, category)?;
            find(SETTINGS, setting).filter(|title| table::is_here(title, Os::THIS)).map(Target::Setting)
        }
        _ => None,
    }
}

/// Shows what the link is about, as a click in the navigation or the search
/// does. Nothing that the user has typed is lost. `false` means that another
/// page is open there and stays.
pub fn lead(target: Target, page: &mut Page, screens: &mut Screens) -> bool {
    let mut there = true;
    *page = match target {
        Target::Page(page) => page,
        Target::Test(test) => {
            screens.diagnostics.show_test(test);
            Page::Diagnostics
        }
        Target::Taildrive => {
            screens.files.show_taildrive();
            Page::Files
        }
        Target::Tailcat => {
            screens.apps.show_tailcat();
            Page::Apps
        }
        Target::Scan => {
            there = screens.accounts.show_free_scan();
            Page::Accounts
        }
        Target::Licenses => {
            screens.settings.general.open_licenses();
            Page::Settings
        }
        Target::Category(title) => {
            screens.settings.show_category(title);
            Page::Settings
        }
        Target::Setting(title) => {
            screens.settings.show(title);
            Page::Settings
        }
    };
    there
}

/// How long no link may have come before one is followed.
const QUIET: Duration = Duration::from_secs(3);
/// At most so many are followed in this time.
const MOST: usize = 5;
const SPAN: Duration = Duration::from_secs(10 * 60);

/// Following a link shows the window in front of all others, so a website or a
/// program that opens links again and again could take it from the user. Of
/// links that come quickly only the first one is followed, however long that
/// goes on, because ignored links count too. Slower ones are followed at most
/// five times in ten minutes. A wrong link also shows the window, so it counts
/// in the same way.
#[derive(Default)]
pub struct Gate {
    last: Option<Instant>,
    /// When those that were followed came: never more than [`MOST`].
    followed: Vec<Instant>,
}

impl Gate {
    pub fn lets_in(&mut self, now: Instant) -> bool {
        let before = self.last.replace(now);
        let quiet = before.is_none_or(|before| now.saturating_duration_since(before) >= QUIET);
        self.followed.retain(|at| now.saturating_duration_since(*at) < SPAN);
        let lets_in = quiet && self.followed.len() < MOST;
        if lets_in {
            self.followed.push(now);
        }
        lets_in
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn known_links_lead_to_their_pages() {
        for (link, target) in [
            ("tailsocks://", Target::Page(Page::Home)),
            ("tailsocks://exitnode", Target::Page(Page::ExitNodes)),
            ("TailSocks://peers", Target::Page(Page::Devices)),
            ("tailsocks://files/", Target::Page(Page::Files)),
            ("tailsocks://logs", Target::Page(Page::Logs)),
            ("tailsocks://licenses", Target::Licenses),
            ("tailsocks://settings", Target::Page(Page::Settings)),
            ("tailsocks://settings/dns", Target::Category("settings-dns")),
            ("tailsocks://settings/account/kill_switch", Target::Setting("protection-kill-switch")),
            ("tailsocks://accounts", Target::Page(Page::Accounts)),
            ("tailsocks://apps", Target::Page(Page::Apps)),
            ("tailsocks://diagnostics", Target::Page(Page::Diagnostics)),
            ("tailsocks://admin", Target::Page(Page::Admin)),
            ("tailsocks://agents/", Target::Page(Page::Agents)),
            ("tailsocks://dns", Target::Test(Goto::Dns)),
            ("tailsocks://netcheck/", Target::Test(Goto::Netcheck)),
            ("tailsocks://serve", Target::Page(Page::Serve)),
            ("tailsocks://taildrive", Target::Taildrive),
            ("tailsocks://tailcat", Target::Tailcat),
            ("tailsocks://scan", Target::Scan),
            ("tailsocks://settings/bypass/byedpi", Target::Setting("byedpi")),
            ("tailsocks://settings/bypass/netmap_cache", Target::Setting("cache-use")),
            ("tailsocks://settings/account/relay", Target::Setting("offers-relay")),
            ("tailsocks://settings/account/tailnet_lock", Target::Setting("lock-state")),
            ("tailsocks://settings/advanced/remote_management", Target::Setting("managed-title")),
        ] {
            assert_eq!(parse(link), Some(target), "{link}");
        }
    }

    /// Everything else leads nowhere, whatever a part of it looks like.
    #[test]
    fn other_links_lead_nowhere() {
        let long = format!("tailsocks://{}", "a".repeat(MAX));
        for link in [
            "",
            WRONG,
            "peers",
            "tailsocks:peers",
            "tailsocks:/peers",
            "tailsocks:///peers",
            " tailsocks://peers",
            "tailsocks://peers ",
            "tailsocks://Peers",
            "tailsocks://peers//",
            "tailsocks://peers/a-device",
            "tailsocks://accounts/a1",
            "tailsocks://peers?device=a",
            "tailsocks://peers#a",
            "tailsocks://user@peers",
            "tailsocks://peers:80",
            "tailsocks://%70eers",
            "tailsocks://settings/..",
            "tailsocks://settings/no-category",
            "tailsocks://settings/no-category/kill_switch",
            "tailsocks://settings/dns/no-setting",
            "tailsocks://settings/dns/magicdns/more",
            "tailsocks://settings?q=kill",
            "tailsocks://logs?category=ALL",
            "tailsocks://login?server=https://example.com",
            "tailsocks://serve/add",
            "tailsocks://serve?port=80",
            "tailsocks://taildrive/a-device/a-folder",
            "tailsocks://netcheck?start=1",
            "tailsocks://dns?name=example.com",
            "tailsocks://scan?text=x",
            "tailsocks://scan/tskey-auth-x",
            "tailsocks://tailcat/add",
            "tailsocks://tailcat/add?cmd=x",
            "tailsocks://console",
            "tailsocks://permissions",
            "tailsocks://peers\0",
            "tailsocks://\u{440}eers",
            "\u{442}ailsocks://peers",
            "https://peers",
            "file:///etc/passwd",
            "--demo",
            &long,
        ] {
            assert_eq!(parse(link), None, "{link:?}");
        }
        assert!(is_link(WRONG) && is_link("TAILSOCKS://a") && !is_link(&long) && !is_link("tail") && !is_link("{}"));
    }

    #[test]
    fn every_target_is_there() {
        let categories: Vec<&str> = table::all().map(|category| category.title).collect();
        assert!(CATEGORIES.iter().all(|(_, title)| categories.contains(title)));
        for (name, title) in SETTINGS {
            assert!(table::category_of(title).is_some() || table::all().any(|c| c.title == *title), "{name}: {title}");
        }
    }

    /// Such as SSH, which is not on Windows.
    #[test]
    fn a_setting_of_another_system_is_not_known() {
        let here = table::is_here("offers-ssh", Os::THIS);
        assert_eq!(parse("tailsocks://settings/account/ssh").is_some(), here);
        assert!(table::is_here("offers-ssh", Os::Linux) && !table::is_here("offers-ssh", Os::Windows));
        assert!(table::is_here("managed-title", Os::Windows) && !table::is_here("no-such-setting", Os::Linux));
    }

    /// A click in the app does the same. Nothing is sent before the page is
    /// drawn, and then only what that click would ask too.
    #[test]
    fn pages_inside_others_open() {
        let (mut page, mut screens) = (Page::Home, Screens::default());
        let mut go = |link: &str| {
            assert!(lead(parse(link).unwrap(), &mut page, &mut screens), "{link}");
            (page, screens.diagnostics.open_part(), screens.files.shows_taildrive(), screens.accounts.shows_scan())
        };
        assert_eq!(go("tailsocks://serve"), (Page::Serve, "", false, false));
        assert_eq!(go("tailsocks://dns"), (Page::Diagnostics, "net-dns", false, false));
        assert_eq!(go("tailsocks://netcheck"), (Page::Diagnostics, "net-check", false, false));
        assert_eq!(go("tailsocks://taildrive"), (Page::Files, "net-check", true, false));
        assert_eq!(go("tailsocks://scan"), (Page::Accounts, "net-check", true, true));
    }

    /// Someone may be writing a policy there, and a website can open a link.
    #[test]
    fn the_scanner_does_not_take_the_place_of_another_page() {
        let (mut page, mut screens) = (Page::Home, Screens::default());
        screens.accounts.admin.open();
        assert!(!lead(Target::Scan, &mut page, &mut screens));
        assert!(page == Page::Accounts && screens.accounts.admin.is_open() && !screens.accounts.shows_scan());
    }

    #[test]
    fn a_link_shows_its_page() {
        let (mut page, mut screens) = (Page::Home, Screens::default());
        for (link, shown, part) in [
            ("tailsocks://settings/dns", Page::Settings, "settings-dns"),
            ("tailsocks://settings/account/kill_switch", Page::Settings, "settings-protection"),
            ("tailsocks://licenses", Page::Settings, "general-licenses"),
            ("tailsocks://settings/backup", Page::Settings, "backup-title"),
            ("tailsocks://peers", Page::Devices, "backup-title"),
        ] {
            lead(parse(link).unwrap(), &mut page, &mut screens);
            assert_eq!((page, screens.settings.open_part()), (shown, part), "{link}");
        }
        lead(parse("tailsocks://logs").unwrap(), &mut page, &mut screens);
        assert_eq!(page, Page::Logs);
        lead(parse("tailsocks://diagnostics").unwrap(), &mut page, &mut screens);
        assert_eq!(page, Page::Diagnostics);
    }

    #[test]
    fn only_the_first_of_many_is_followed() {
        let (mut gate, start) = (Gate::default(), Instant::now());
        let mut at = |seconds: f64| gate.lets_in(start + Duration::from_secs_f64(seconds));
        assert!(at(0.0));
        // However long it goes on.
        assert!((1..1000).all(|n| !at(f64::from(n) * 2.9)));
        let end = 999.0 * 2.9;
        assert!(!at(end + 2.0) && at(end + 6.0));
    }

    #[test]
    fn slow_ones_are_followed_five_times_in_ten_minutes() {
        let (mut gate, start) = (Gate::default(), Instant::now());
        let mut at = |seconds: u64| gate.lets_in(start + Duration::from_secs(seconds));
        let followed = (0..600).step_by(10).filter(|seconds| at(*seconds)).count();
        assert_eq!(followed, MOST);
        assert!(at(600), "the first one was ten minutes ago");
        assert!(at(610) && !at(612) && at(620));
        assert!(gate.followed.len() <= MOST);
    }
}
