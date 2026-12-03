//! Help for DNS filters of other makers, such as AdGuard, next to the proxies.
//! Android's docs/ADGUARD.md is about its own DNS server, which is not here.
//! Who looks up names is as in `lookupOwn` of tailscaled (core patch 42) and in
//! `dnsInfo` of the layer: never this computer's DNS.

use eframe::egui::Ui;
use tailsocks_backend::{Account, Link};

use super::rows::{self, Words};
use crate::design::Tone;
use crate::ui::Cx;

/// What the details are, each a paragraph.
const DETAILS: &[&str] = &["filter-names", "filter-programs", "filter-server", "filter-loop", "filter-tailnet"];

/// Who looks up the names that the proxies get, except for names of the
/// tailnet: tailscaled's own resolver, or the account's DoH server. It needs
/// a running tailscaled to be in force.
fn who(account: &Account, connected: bool) -> (Tone, &'static str) {
    match &account.prefs {
        _ if !connected => (Tone::Unknown, "filter-unknown"),
        None => (Tone::Unknown, "filter-unknown"),
        Some(_) if !account.options.proxy_doh.is_empty() => (Tone::Plain, "filter-doh"),
        Some(_) => (Tone::Plain, "filter-tailscale"),
    }
}

pub fn ui(ui: &mut Ui, cx: &Cx, account: &Account) {
    let (tone, line) = who(account, cx.view.link == Link::Connected);
    let words = Words::new(cx, "filter-title", DETAILS).state(tone, cx.t(line));
    ui.push_id("filter", |ui| rows::group(ui, cx, "", false, |group| group.fact(words.row())));
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::Prefs;

    use super::super::super::nodes::testing::{Window, account};
    use super::*;
    use crate::i18n::I18n;

    #[test]
    fn it_says_who_looks_up_names() {
        let mut a = account(0);
        assert_eq!(who(&a, true), (Tone::Unknown, "filter-unknown"), "no exit node is not known yet");
        a.prefs = Some(Prefs::default());
        assert_eq!(who(&a, true).1, "filter-tailscale");
        a.exit_node = "n1".into();
        a.options.kill_switch = true;
        assert_eq!(who(&a, true).1, "filter-tailscale", "an exit node changes only what tailscaled asks");
        a.options.proxy_doh = "https://dns.example/dns-query".into();
        assert_eq!(who(&a, true).1, "filter-doh");
        assert_eq!(who(&a, false).0, Tone::Unknown);
    }

    #[test]
    fn the_details_are_behind_the_i() {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 900.0;
        let mut info = String::new();
        let mut draw = |draw: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            ui(draw, cx, &account);
            info = Words::new(cx, "filter-title", DETAILS).texts().1.to_owned();
        };
        window.settle(&mut draw);
        let first = "look up the names that programs give them";
        assert!(window.shows("DNS filters such as AdGuard") && !window.shows(first), "{:?}", window.texts());
        window.click_named("More about “DNS filters such as AdGuard”", &mut draw);
        assert!(window.shows(first), "{:?}", window.texts());
        // The others may have to be scrolled to.
        for text in [first, "socks5h", "has no DNS server", "exclude tailscaled", "Pi-hole"] {
            assert!(info.contains(text), "{text}: {info}");
        }
        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            for text in DETAILS {
                assert!(i18n.has(text), "{text}");
            }
        }
    }
}
