//! All categories of the settings, and what is in them. A new setting needs an
//! entry here, for the search, and a row on the page of its category. A new
//! category needs an entry here and its own file. A test draws every page and
//! compares it with this table.

use eframe::egui::Ui;
use tailsocks_backend::{Account, Link};

use super::super::offers::{has_posture, has_ssh};
use super::super::{agents, managed, more, ports, protection, reach, tun};
use super::{
    Screen, account, background, backup, bypass, connection, console, diagnostics, dns, entries, experimental, hotkeys,
    lock, look, mcp, offers, proxies, stop_all, updates,
};
use crate::design::look::Os;
use crate::design::{Icon, Tone};
use crate::general::{General, about};
use crate::ui::{Cx, Page};

#[derive(Clone, Copy)]
pub struct Setting {
    /// The message of its title, which no other one has. It is the title of
    /// its row, or of its part of the page.
    pub title: &'static str,
    /// The message that explains it. The search looks at both.
    pub info: &'static str,
    /// Some are only shown on some systems.
    pub here: fn(Os) -> bool,
}

pub const fn setting(title: &'static str, info: &'static str) -> Setting {
    Setting { title, info, here: everywhere }
}

fn everywhere(_: Os) -> bool {
    true
}

/// Of something that is only prepared.
pub fn nowhere(_: Os) -> bool {
    false
}

/// What draws the page, or where it is.
pub enum Opens {
    /// Settings of the app.
    App(fn(&mut Screen, &mut Ui, &mut Cx)),
    /// Settings of the account that is chosen. Without one, the page says so.
    Account(fn(&mut Screen, &mut Ui, &mut Cx, &Account)),
    /// Another page, which has its own place in the navigation.
    Page(Page),
}

pub struct Category {
    /// The message of its title, which is also its ID.
    pub title: &'static str,
    pub icon: Icon,
    /// The state now, or what is in it.
    pub line: fn(&Cx, &General) -> (Tone, String),
    pub available: fn(&Cx) -> bool,
    pub opens: Opens,
    pub settings: &'static [Setting],
}

fn always(_: &Cx) -> bool {
    true
}

/// In the order of the list. Each inner list is a card of its own.
pub static CARDS: &[&[Category]] = &[
    &[Category {
        title: "settings-look",
        icon: Icon::Edit,
        line: look_line,
        available: always,
        opens: Opens::App(look::ui),
        settings: &[
            setting("home-view", "home-view-hint"),
            setting("home-edit-title", "home-edit-title-hint"),
            Setting { here: |os| os == Os::Mac, ..setting("home-mac-style", "home-mac-style-hint") },
            Setting { here: Os::has_transparency, ..setting("home-transparency", "home-transparency-hint") },
            Setting { here: |os| os == Os::Windows, ..setting("home-back", "home-back-hint") },
            Setting { here: |os| os == Os::Windows, ..setting("home-tint", "home-tint-hint") },
            Setting { here: |os| os == Os::Windows, ..setting("home-titlebar", "home-titlebar-hint") },
            setting("general-language", "general-title-hint"),
            setting("general-theme", "general-title-hint"),
            setting("general-scale", "general-scale-hint"),
            setting("look-icon", "look-icon-hint"),
        ],
    }],
    &[
        Category {
            title: "settings-account",
            icon: Icon::User,
            line: account_line,
            available: always,
            opens: Opens::Account(account::ui),
            settings: &[
                setting("settings-name", "settings-name-hint"),
                setting("settings-hostname", "settings-hostname-hint"),
                setting("settings-logout-title", "settings-logout-hint"),
                Setting { here: console::here, ..setting("console-title", "console-hint") },
            ],
        },
        Category {
            title: "settings-connection",
            icon: Icon::Widen,
            line: |cx, _| plain(cx, "settings-connection-line"),
            available: always,
            opens: Opens::Account(connection::ui),
            settings: &[
                setting("settings-routes", "settings-routes-hint"),
                setting("settings-shields", "settings-shields-hint"),
                setting("more-watch", "more-watch-hint"),
                setting("networks", "networks-hint"),
            ],
        },
        Category {
            title: "offers-title",
            icon: Icon::Exit,
            line: |cx, _| plain(cx, "offers-title-line"),
            available: always,
            opens: Opens::Account(offers::ui),
            settings: &[
                setting("offers-exit", "offers-exit-hint"),
                setting("offers-routes", "offers-routes-hint"),
                setting("offers-connector", "offers-connector-hint"),
                Setting { here: has_ssh, ..setting("offers-ssh", "offers-ssh-hint") },
                setting("offers-tags", "offers-tags-hint"),
                Setting { here: has_posture, ..setting("offers-posture", "offers-posture-hint") },
                setting("offers-relay", "offers-relay-hint"),
            ],
        },
        Category {
            title: "settings-protection",
            icon: Icon::Shield,
            line: protection_line,
            available: always,
            opens: Opens::Account(super::protection::ui),
            settings: &[
                setting("protection-kill-switch", "protection-kill-hint"),
                setting("protection-kill-dns", "protection-kill-dns-hint"),
                setting("protection-kill-cgnat", "protection-kill-cgnat-hint"),
                setting("protection-kill-search", "protection-kill-search-hint"),
                setting("more-lan", "more-lan-hint"),
                setting("more-exit-auto", "more-exit-auto-hint"),
                setting("protection-password", "protection-password-limits"),
                setting("drive-guard-redirects", "drive-guard-redirects-hint"),
                setting("drive-guard-pages", "drive-guard-pages-hint"),
            ],
        },
        Category {
            title: "settings-proxies",
            icon: Icon::Plug,
            line: proxies_line,
            available: always,
            opens: Opens::Account(proxies::ui),
            settings: &[
                setting("ports-title", "ports-hint"),
                setting("lan-title", "lan-hint"),
                setting("lan-auth-delay", "lan-auth-delay-hint"),
                setting("more-open-socks", "more-open-hint"),
                setting("more-open-http", "more-open-hint"),
                setting("more-udp", "more-udp-hint"),
                setting("more-strict", "more-strict-hint"),
                setting("more-ports", "more-ports-hint"),
                setting("more-stop", "more-stop-hint"),
            ],
        },
        Category {
            title: "settings-dns",
            icon: Icon::Devices,
            line: |cx, _| plain(cx, "settings-dns-line"),
            available: always,
            opens: Opens::Account(dns::ui),
            settings: &[
                setting("more-dns", "more-dns-hint"),
                setting("control-dns", "control-dns-hint"),
                setting("control-rescue", "control-rescue-hint"),
                setting("control-dns-direct", "control-dns-direct-hint"),
                setting("control-doh", "control-doh-hint"),
                setting("filter-title", "filter-names"),
                setting("dnsb-on", "dnsb-hint"),
                setting("dnsb-account", "dnsb-account-hint"),
                setting("dnsb-address", "dnsb-address-hint"),
                setting("dnsb-port", "dnsb-port-hint"),
            ],
        },
        Category {
            title: "settings-bypass",
            icon: Icon::Send,
            line: |cx, _| plain(cx, "settings-bypass-line"),
            available: always,
            opens: Opens::Account(bypass::ui),
            settings: &[
                setting("control-proxy", "control-proxy-hint"),
                Setting {
                    here: |os| os == Os::Windows,
                    ..setting("control-no-system-proxy", "control-no-system-proxy-hint")
                },
                setting("setup-presets", "setup-presets-hint"),
                setting("more-port", "more-port-hint"),
                setting("byedpi", "byedpi-hint"),
                setting("byedpi-program", "byedpi-program-hint"),
                setting("cache-use", "cache-use-hint"),
                setting("cache-clear", "cache-clear-hint"),
            ],
        },
        Category {
            title: "lock-title",
            icon: Icon::Lock,
            // Only its page asks tailscaled for the state.
            line: |cx, _| plain(cx, "lock-line"),
            available: always,
            opens: Opens::Account(lock::ui),
            settings: &[setting("lock-state", "lock-state-hint")],
        },
        Category {
            title: "managed-title",
            icon: Icon::Devices,
            line: managed_line,
            available: always,
            opens: Opens::Account(|screen, ui, cx, account| screen.managed.ui(ui, cx, account)),
            settings: &[
                setting(managed::words::TITLE, "managed-on-hint"),
                setting("managed-port", "managed-port-hint"),
                setting("managed-guests", "managed-guests-hint"),
                setting("managed-full", "managed-full-hint"),
                setting("managed-end", "managed-end-hint"),
            ],
        },
    ],
    &[
        Category {
            title: "settings-background",
            icon: Icon::Power,
            line: |cx, _| plain(cx, "settings-background-line"),
            available: always,
            opens: Opens::App(background::ui),
            settings: &[
                setting("general-login", "general-login-hint"),
                setting("general-login-hidden", "general-login-hidden-hint"),
                setting("general-notifications", "general-notifications-hint"),
            ],
        },
        Category {
            title: "sysi-title",
            icon: Icon::Menu,
            line: |cx, _| plain(cx, "sysi-line"),
            available: always,
            opens: Opens::App(entries::ui),
            settings: &[
                Setting { here: |os| os == Os::Windows, ..setting("sysi-links", "sysi-links-hint") },
                Setting { here: |os| os == Os::Windows, ..setting("sysi-menu", "sysi-menu-hint") },
                Setting { here: |os| os == Os::Windows, ..setting("sysi-send-to", "sysi-send-to-hint") },
                Setting { here: |os| os == Os::Mac, ..setting("sysi-finder", "sysi-finder-hint") },
                Setting { here: |os| os == Os::Linux, ..setting("sysi-linux", "sysi-linux-hint") },
                setting(entries::QUICK, "traypop-quick-hint"),
                setting(hotkeys::TITLE, "hot-hint"),
            ],
        },
        Category {
            title: "settings-updates",
            icon: Icon::Info,
            line: |cx, _| (Tone::Plain, cx.i18n.tf("settings-updates-line", &[("version", about::VERSION.into())])),
            available: always,
            opens: Opens::App(updates::ui),
            settings: &[
                setting("updates-on-launch", "updates-privacy"),
                setting("updates-betas", "updates-betas-hint"),
                setting("updates-route", "updates-route-hint"),
                setting(stop_all::TITLE, "updates-stop-hint"),
                setting("general-show-news", "general-show-news-hint"),
                setting("general-about", "general-licenses"),
            ],
        },
        Category {
            title: "backup-title",
            icon: Icon::File,
            line: |cx, _| plain(cx, "backup-line"),
            available: always,
            opens: Opens::App(backup::ui),
            settings: &[
                setting("backup-export", "backup-export-hint"),
                setting("backup-import", "backup-import-hint"),
                setting("enc-create", "enc-create-hint"),
                setting("enc-open", "enc-open-hint"),
            ],
        },
        Category {
            title: "settings-diagnostics",
            icon: Icon::Diagnostics,
            line: |cx, _| plain(cx, "settings-diagnostics-line"),
            available: always,
            opens: Opens::Account(diagnostics::ui),
            settings: &[setting("more-restarts", "more-restarts-hint"), setting("extra-title", "extra-hint")],
        },
        Category {
            title: "exp-title",
            icon: Icon::Sun,
            line: |cx, _| plain(cx, "exp-line"),
            available: always,
            opens: Opens::App(experimental::ui),
            settings: &crate::experimental::SETTINGS,
        },
        Category {
            title: "admin-title",
            icon: Icon::Shield,
            line: |cx, _| plain(cx, "admin-line"),
            available: always,
            opens: Opens::Page(Page::Admin),
            settings: &[],
        },
        Category {
            title: "agents-title",
            icon: Icon::Plug,
            line: agents_line,
            available: always,
            opens: Opens::App(mcp::ui),
            settings: &[
                setting("agents-state", "agents-state-hint"),
                setting("agents-new", "agents-new-hint"),
                setting("agents-end", "agents-end-hint"),
                setting("agents-snippet", "agents-snippet-hint"),
            ],
        },
        Category {
            title: "settings-tun",
            icon: Icon::Tunnel,
            line: |cx, _| plain(cx, "settings-tun-line"),
            available: |cx| tun::available(cx.backend),
            opens: Opens::Page(Page::Tun),
            settings: &[],
        },
    ],
];

pub fn all() -> impl Iterator<Item = &'static Category> {
    CARDS.iter().copied().flatten()
}

/// The category of a setting.
pub fn category_of(title: &str) -> Option<&'static Category> {
    all().find(|category| category.settings.iter().any(|setting| setting.title == title))
}

/// Whether this setting or category is on a system. Its way may still be
/// hidden, see [`crate::experimental`].
pub fn is_here(title: &str, os: Os) -> bool {
    let setting = all().flat_map(|category| category.settings).find(|setting| setting.title == title);
    setting.map_or_else(|| all().any(|category| category.title == title), |setting| (setting.here)(os))
}

fn plain(cx: &Cx, text: &str) -> (Tone, String) {
    (Tone::Plain, cx.t(text))
}

/// Why there is no account. Only a connected layer knows that there is none.
pub fn no_account(cx: &Cx) -> (Tone, &'static str) {
    match cx.view.link {
        Link::Connected => (Tone::Idle, "settings-no-account"),
        _ => (Tone::Unknown, "settings-unknown"),
    }
}

fn look_line(cx: &Cx, general: &General) -> (Tone, String) {
    let theme = cx.t(look::theme(general.settings().theme));
    (Tone::Plain, cx.i18n.tf("settings-look-line", &[("theme", theme.into())]))
}

/// What to say about the account, or that there is none.
fn of_account(cx: &Cx, line: impl FnOnce(&Account) -> (Tone, String)) -> (Tone, String) {
    let none = || {
        let (tone, text) = no_account(cx);
        (tone, cx.t(text))
    };
    cx.account().map_or_else(none, line)
}

fn account_line(cx: &Cx, _: &General) -> (Tone, String) {
    of_account(cx, |account| (Tone::Plain, account.name.clone()))
}

fn protection_line(cx: &Cx, _: &General) -> (Tone, String) {
    of_account(cx, |account| {
        let (tone, text) = protection::short(account, cx.view.link == Link::Connected);
        (tone, cx.t(text))
    })
}

/// While nothing of it is there, what it is.
fn managed_line(cx: &Cx, _: &General) -> (Tone, String) {
    of_account(cx, |account| match &account.managed {
        Some(m) if !managed::words::in_use(m) => plain(cx, "managed-line"),
        _ => managed::words::summary(cx.i18n, account, cx.view.link == Link::Connected),
    })
}

/// The same.
fn agents_line(cx: &Cx, _: &General) -> (Tone, String) {
    let connected = cx.view.link == Link::Connected;
    match cx.view.snapshot.agents.as_ref() {
        Some(now) if connected && !agents::in_use(now) => plain(cx, "agents-line"),
        now => agents::summary(cx.i18n, now, connected),
    }
}

fn proxies_line(cx: &Cx, _: &General) -> (Tone, String) {
    of_account(cx, |account| match reach::short(account) {
        Some(text) => (Tone::Bad, cx.t(text)),
        None if more::is_unprotected(account) => (Tone::Bad, cx.t("more-open-no-password")),
        None => ports::now(cx.i18n, account),
    })
}
