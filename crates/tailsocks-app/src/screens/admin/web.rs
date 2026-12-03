//! Pages of Tailscale's website for what its API does not offer, like
//! Android's `AdminApiWebTab.kt` and `ConsoleLinks.kt` (a9dae8cc). They open
//! in the user's browser, and only after a click. The app sends nothing, and
//! does not know what is done there. As on Android, they say nothing about the
//! account: only the page of a device has its address.

use std::net::IpAddr;

use eframe::egui::{Context, OpenUrl, Ui};
use tailsocks_backend::protocol::admin::{Device, OAUTH, Profile, TOKEN};

use super::super::settings::rows;
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens};
use crate::ui::Cx;

const BASE: &str = "https://login.tailscale.com/admin";

/// The title, which has an explanation with "-info", and the page.
const PAGES: [(&str, &str); 8] = [
    ("aweb-billing", "/settings/billing"),
    ("aweb-identity", "/settings/identity-provider"),
    ("aweb-policy", "/acls"),
    ("aweb-lock", "/settings/tailnet-lock"),
    ("aweb-apps", "/settings/apps"),
    ("aweb-general", "/settings/general"),
    ("aweb-dns", "/dns"),
    ("aweb-owner", "/users"),
];

/// Other servers do not have these pages. The layer uses Tailscale's own
/// server for these kinds of profiles, and no other one.
pub fn has(profile: &Profile) -> bool {
    profile.kind == TOKEN || profile.kind == OAUTH
}

/// The page of a device, where its update can be started. The API cannot do
/// that. The server sends the address, so it must really be one.
fn machine(profile: &Profile, d: &Device) -> Option<String> {
    let address: IpAddr = d.ips.first()?.parse().ok()?;
    (has(profile) && d.update && !d.external).then(|| format!("{BASE}/machines/{address}"))
}

/// A row for [`machine`], if there is one.
pub fn update(group: &mut Group, ctx: &Context, cx: &Cx, profile: &Profile, d: &Device) {
    if let Some(url) = machine(profile, d)
        && group.link(Row::new(&cx.t("aweb-update")).info(&cx.t("aweb-update-info"))).clicked()
    {
        ctx.open_url(OpenUrl::new_tab(url));
    }
}

pub fn ui(ui: &mut Ui, cx: &Cx) {
    let t = Tokens::new(cx.theme);
    parts::hint(ui, &t, &cx.t("aweb-intro"));
    parts::hint(ui, &t, &cx.t("aweb-account"));
    let mut open = None;
    rows::group(ui, cx, "aweb-title", false, |group| {
        for (id, page) in PAGES {
            let (title, info) = (cx.t(id), cx.t(&format!("{id}-info")));
            if group.link(Row::new(&title).icon(Icon::Send).info(&info)).clicked() {
                open = Some(format!("{BASE}{page}"));
            }
        }
    });
    if let Some(url) = open {
        ui.ctx().open_url(OpenUrl::new_tab(url));
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::admin::HEADSCALE;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    fn profile(kind: &str) -> Profile {
        let (id, tailnet) = ("p1".into(), "secret-name.example".into());
        Profile { id, tailnet, kind: kind.into(), ..Profile::default() }
    }

    fn device(address: &str) -> Device {
        Device { id: "nA".into(), ips: vec![address.into()], update: true, ..Device::default() }
    }

    #[test]
    fn each_page_opens_only_after_a_click() {
        for (id, page) in PAGES {
            let mut window = Window::new(vec![account(0)]);
            window.size = eframe::egui::vec2(670.0, 900.0);
            let mut draw = |frame: &mut Ui, cx: &mut Cx| ui(frame, cx);
            window.settle(&mut draw);
            assert!(window.opened.is_empty(), "{id}");
            let title = window.i18n.t(id);
            window.click(&title, &mut draw);
            assert_eq!(window.opened, [format!("https://login.tailscale.com/admin{page}")], "{id}");
            assert!(window.fake.calls.lock().unwrap().is_empty(), "{id}");
        }
    }

    #[test]
    fn only_the_page_of_a_device_has_something_of_it() {
        let url = |kind: &str, d: Device| machine(&profile(kind), &d);
        let base = "https://login.tailscale.com/admin/machines/";
        assert_eq!(url(TOKEN, device("100.64.0.1")), Some(format!("{base}100.64.0.1")));
        assert_eq!(url(OAUTH, device("fd7a:115c:a1e0::1")), Some(format!("{base}fd7a:115c:a1e0::1")));
        for (kind, d, why) in [
            (HEADSCALE, device("100.64.0.1"), "another server"),
            ("new kind", device("100.64.0.1"), "not known"),
            (TOKEN, Device { update: false, ..device("100.64.0.1") }, "no update"),
            (TOKEN, Device { external: true, ..device("100.64.0.1") }, "of another tailnet"),
            (TOKEN, Device { ips: vec![], ..device("") }, "no address"),
            (TOKEN, device("../users"), "no address, but a path"),
            (TOKEN, device("100.64.0.1?a=b"), "more than an address"),
        ] {
            assert_eq!(url(kind, d), None, "{why}");
        }
    }

    #[test]
    fn everything_fits() {
        for (at, mut window) in Window::all(&[account(0)]) {
            window.walk(&at, &mut |frame, cx| ui(frame, cx));
        }
    }
}
