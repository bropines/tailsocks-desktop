pub mod account_form;
pub mod accounts;
pub mod admin;
pub mod agents;
pub mod alerts;
pub mod apps;
pub mod control;
pub mod copy;
pub mod device;
pub mod devices;
pub mod diagnostics;
pub mod dns;
pub mod drive_guard;
pub mod exit_guard;
pub mod exit_nodes;
pub mod exit_places;
pub mod exposure;
pub mod extra_args;
pub mod files;
pub mod files_settings;
pub mod general;
pub mod goto;
pub mod health;
pub mod home;
pub mod http_proxy;
pub mod lan;
pub mod layer;
pub mod live;
pub mod logs;
pub mod managed;
pub mod map_input;
pub mod more;
pub mod netcheck;
pub mod netmap_cache;
pub mod nettests;
pub mod networks;
pub mod nodes;
pub mod offers;
pub mod onboarding;
pub mod other_program;
pub mod page;
pub mod parts_demo;
pub mod ping;
pub mod ping_all;
pub mod places;
pub mod ports;
pub mod presets;
pub mod protection;
pub mod qr;
pub mod reach;
pub mod remote;
pub mod route_check;
pub mod scan;
pub mod search;
pub mod settings;
pub mod share;
pub mod snippets;
pub mod speed;
pub mod suggest;
pub mod system_network;
pub mod tailcat;
pub mod tailnet_map;
pub mod traffic;
pub mod tun;
pub mod tv;
pub mod update_route;
pub mod updates;
pub mod wake;
pub mod whois;
pub mod world_map;

/// All screens with what they remember between frames.
#[derive(Default)]
pub struct Screens {
    pub accounts: accounts::Screen,
    pub devices: devices::Screen,
    pub exit_nodes: exit_nodes::Screen,
    pub onboarding: onboarding::Screen,
    pub settings: settings::Screen,
    pub files: files::Screen,
    pub diagnostics: diagnostics::Screen,
    pub apps: apps::Screen,
    pub tun: tun::Screen,
    pub home: home::Screen,
    pub parts_demo: parts_demo::Screen,
}

impl Screens {
    /// Does what the home page wants from the page that it has opened.
    pub fn after_home(&mut self, ctx: &eframe::egui::Context) {
        match self.home.wish.take() {
            Some(home::Wish::Go(to, account)) => self.go(ctx, to, account.as_deref()),
            Some(home::Wish::AddAccount) => self.accounts.add(),
            Some(home::Wish::FindSetting(title)) => self.settings.show(title),
            Some(home::Wish::ShowLog) => self.diagnostics.show_log_of_account(),
            None => {}
        }
    }

    /// Follows a link of ours that was in a QR code, after the click on it.
    pub fn after_accounts(&mut self, page: &mut crate::ui::Page) {
        if let Some(target) = self.accounts.leads.take() {
            let _ = crate::links::lead(target, page, self); // that page was just closed
        }
    }

    /// Opens what is filled in with a QR code, after the click on it. Nothing
    /// is saved, started or sent.
    pub fn after_scan(&mut self, ctx: &egui::Context, page: &mut crate::ui::Page, account: &mut Option<String>) {
        match self.accounts.scanned.take() {
            Some(scan::Wish::Tailcat(found)) => {
                self.apps.tailcat.fill(found);
                *page = crate::ui::Page::Apps;
            }
            Some(scan::Wish::Pair { account: of, code }) => {
                self.devices.pair(&of, code);
                (*page, *account) = (crate::ui::Page::Devices, Some(of));
            }
            _ => return,
        }
        ctx.request_repaint();
    }

    /// Does what the page about DNS wants from the settings that it has opened.
    pub fn after_diagnostics(&mut self) {
        if self.diagnostics.take_settings() {
            self.settings.show("more-dns");
        }
        if let Some(title) = self.diagnostics.setting() {
            self.settings.show(title);
        }
    }

    /// A link wants something of the page for programs that is hidden.
    pub fn after_apps(&mut self, page: &mut crate::ui::Page) {
        if std::mem::take(&mut self.apps.hidden_tailcat) {
            self.settings.show("exp-tailcat");
            *page = crate::ui::Page::Settings;
        }
    }

    /// Does what the page of a device wants from the page that it has opened.
    pub fn after_devices(&mut self) {
        if let Some((account, device)) = self.devices.send_to.take() {
            self.files.send_to(account, device);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::scan::{pairing, tailcat};
    use crate::ui::Page;

    #[test]
    fn a_code_opens_the_page_that_it_is_for_and_only_once() {
        let ctx = egui::Context::default();
        let (mut screens, mut page, mut account) = (Screens::default(), Page::Accounts, Some("a1".to_owned()));
        screens.after_scan(&ctx, &mut page, &mut account);
        assert!(page == Page::Accounts && !screens.apps.tailcat.open, "CONTROL: there was no click");

        let address = tailcat::tests::address();
        let found = tailcat::Found { address, forwards: String::new(), socks: None };
        screens.accounts.scanned = Some(scan::Wish::Tailcat(found));
        screens.after_scan(&ctx, &mut page, &mut account);
        assert_eq!((page, screens.apps.tailcat.open_part()), (Page::Apps, "tailcat form"));
        assert_eq!(account.as_deref(), Some("a1"));

        let code = pairing::Code { node: "nTV".into(), code: "004200".into() };
        screens.accounts.scanned = Some(scan::Wish::Pair { account: "a2".into(), code });
        screens.after_scan(&ctx, &mut page, &mut account);
        assert!(page == Page::Devices && screens.devices.shows_one());
        assert_eq!(account.as_deref(), Some("a2"));
        page = Page::Home;
        screens.after_scan(&ctx, &mut page, &mut account);
        assert!(page == Page::Home && screens.accounts.scanned.is_none(), "nothing is kept");
    }
}
