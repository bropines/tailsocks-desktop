//! What belongs to the whole tailnet: its DNS, its settings, its webhooks, its
//! services, and who else tells Tailscale about its devices.

use eframe::egui::Ui;
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::{Change, HEADSCALE, Listed, Profile};
use tailsocks_backend::protocol::admin_access::Posture;
use tailsocks_backend::protocol::admin_pages::Services;
use tailsocks_backend::protocol::admin_server::ServerKeys;
use tailsocks_backend::protocol::admin_tailnet::{Dns, Settings, Webhooks};

use super::loaded::List;
use super::web;
use crate::design::{Tokens, parts};
use crate::ui::Cx;

mod dns;
mod posture;
pub mod register;
mod server_keys;
mod services;
mod settings;
mod webhooks;

macro_rules! list {
    ($type:ty, $call:ident) => {
        impl List for $type {
            fn call(profile: String, refresh: bool) -> Call {
                Call::$call { profile, refresh }
            }

            fn about(&self) -> &Listed {
                &self.list
            }
        }
    };
}

list!(Dns, AdminDns);
list!(Settings, AdminSettings);
list!(Webhooks, AdminWebhooks);
list!(Services, AdminServices);
list!(Posture, AdminPosture);
list!(ServerKeys, AdminServerKeys);

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
enum Page {
    #[default]
    Dns,
    Settings,
    Webhooks,
    Services,
    Posture,
    /// Only with Tailscale's own server.
    Web,
    /// Only with a Headscale.
    Server,
}

const PAGES: [(Page, &str); 7] = [
    (Page::Dns, "tnet-dns"),
    (Page::Settings, "tnet-settings"),
    (Page::Webhooks, "tnet-webhooks"),
    (Page::Services, "apages-services"),
    (Page::Posture, "access-posture"),
    (Page::Web, "aweb-title"),
    (Page::Server, "aserver-title"),
];

fn is_shown(page: Page, profile: &Profile) -> bool {
    match page {
        Page::Web => web::has(profile),
        Page::Server => profile.kind == HEADSCALE,
        _ => true,
    }
}

#[derive(Default)]
pub struct Screen {
    page: Page,
    dns: dns::Screen,
    settings: settings::Screen,
    pub webhooks: webhooks::Screen,
    services: services::Screen,
    pub posture: posture::Screen,
    register: register::Screen,
    server_keys: server_keys::Screen,
}

impl Screen {
    /// Shows the keys of a Headscale itself.
    pub fn show_server(&mut self) {
        self.forget();
        self.page = Page::Server;
    }

    pub fn refresh(&mut self) {
        self.server_keys.list.refresh();
        self.dns.list.refresh();
        self.settings.list.refresh();
        self.webhooks.list.refresh();
        self.services.refresh();
        self.posture.refresh();
        self.register.refresh();
    }

    /// Forgets a secret that is typed, the link of a device that waits, and
    /// the address of a new webhook, which can be like a password.
    pub fn forget(&mut self) {
        self.register.forget();
        self.webhooks.forget();
        self.posture.forget();
    }

    /// See [`super::devices::Screen::ui`]. Only the page that is shown asks.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        let titles = PAGES.map(|(page, id)| (page, cx.t(id)));
        let shown = titles.iter().filter(|(page, _)| is_shown(*page, profile));
        let tabs: Vec<_> =
            shown.map(|(page, title)| parts::Tab { page: *page, title: title.as_str(), count: None }).collect();
        if let Some(page) = parts::tabs(ui, &Tokens::new(cx.theme), "admin tailnet", self.page, &tabs) {
            self.forget();
            self.page = page;
            ui.ctx().request_repaint();
        }
        match self.page {
            Page::Dns => self.dns.ui(ui, cx, profile, again),
            Page::Settings => self.settings.ui(ui, cx, profile, again),
            Page::Webhooks => self.webhooks.ui(ui, cx, profile, again),
            Page::Services => self.services.ui(ui, cx, profile, again),
            Page::Posture => self.posture.ui(ui, cx, profile, again),
            page if !is_shown(page, profile) => None,
            Page::Web => {
                web::ui(ui, cx);
                None
            }
            Page::Server => {
                let change = self.register.ui(ui, cx, profile, again);
                self.server_keys.ui(ui, cx, profile, again).or(change)
            }
        }
    }
}

#[cfg(test)]
mod testing {
    use eframe::egui::{Ui, vec2};
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::protocol::admin::{Change, Profile};

    use super::super::super::device::now;
    use super::super::super::nodes::testing::{Window, account};
    use crate::ui::Cx;

    pub type Draw<'a> = &'a mut dyn FnMut(&mut Ui, &Cx, &Profile) -> Option<Change>;

    pub fn about(actions: &[&str]) -> Value {
        json!({"at": now(), "actions": actions})
    }

    /// Shows a page with an answer, and returns the changes after the clicks.
    pub fn run(answer: Value, writable: bool, clicks: &[&str], draw: Draw) -> (Vec<Value>, Window) {
        let profile = Profile { id: "p1".into(), writable, ..Profile::default() };
        let mut window = Window::new(vec![account(0)]);
        window.size = vec2(700.0, 1800.0);
        *window.fake.answers.lock().unwrap() = vec![Ok(answer)];
        let mut changes = Vec::new();
        let mut frame =
            |ui: &mut Ui, cx: &mut Cx| changes.extend(draw(ui, cx, &profile).map(|change| to_value(change).unwrap()));
        window.settle(&mut frame);
        for click in clicks {
            window.click_named(click, &mut frame);
        }
        (changes, window)
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::super::nodes::testing::{Window, account};
    use super::testing::about;
    use super::*;

    fn answers() -> [(Page, Value); 5] {
        let long = "long-name.".repeat(8) + "example.com";
        let actions = about(&[
            "dns.servers",
            "dns.split",
            "dns.search",
            "dns.magic",
            "dns.override",
            "setting.set",
            "webhook.create",
            "webhook.events",
            "webhook.test",
            "webhook.rotate",
            "webhook.delete",
            "service.create",
            "posture.create",
        ]);
        let server = json!({"address": "2606:4700:4700::1111", "exit_node": true});
        [
            (
                Page::Dns,
                json!({"list": actions, "dns": {"servers": [server], "split": [{"domain": long, "servers": [server]}],
                    "search": ["corp.example"], "magic": true}}),
            ),
            (Page::Settings, json!({"list": actions, "settings": [{"name": "devicesKeyDurationDays", "value": "33"}]})),
            (
                Page::Webhooks,
                json!({"list": actions, "webhooks": [{"id": "1", "host": long, "provider": "slack", "events": []}]}),
            ),
            (
                Page::Posture,
                json!({"list": actions, "integrations": [{"id": "1", "provider": long, "cloud": long, "error": long}]}),
            ),
            (
                Page::Services,
                json!({"list": actions, "services": [{"name": long, "display": long, "ports": vec!["tcp:8000-8010"; 9],
                    "tags": [long], "ips": ["fd7a:115c:a1e0::1"]}]}),
            ),
        ]
    }

    #[test]
    fn the_website_is_only_there_for_tailscale() {
        use tailsocks_backend::protocol::admin::{HEADSCALE, OAUTH, TOKEN};
        for (kind, there) in [(TOKEN, true), (OAUTH, true), (HEADSCALE, false), ("new kind", false)] {
            let profile = Profile { id: "p1".into(), kind: kind.into(), ..Profile::default() };
            let mut window = Window::new(vec![account(0)]);
            window.size = eframe::egui::vec2(670.0, 900.0);
            // Also if the page was open before the profile changed.
            for page in [Page::Dns, Page::Web] {
                let mut screen = Screen { page, ..Screen::default() };
                window.settle(&mut |ui, cx| _ = screen.ui(ui, cx, &profile, &mut false));
                assert_eq!(window.shows("Tailscale's website"), there, "{kind}, {page:?}");
            }
            assert_eq!(window.shows("Billing"), there, "{kind}");
        }
    }

    #[test]
    fn everything_fits_and_only_the_page_that_is_shown_asks() {
        let profile = Profile { id: "p1".into(), writable: true, ..Profile::default() };
        for (page, answer) in answers() {
            for (at, mut window) in Window::all(&[account(0)]) {
                *window.fake.answers.lock().unwrap() = vec![Ok(answer.clone())];
                let mut screen = Screen { page, ..Screen::default() };
                let at = format!("{at}, {page:?}");
                let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                    screen.ui(ui, cx, &profile, &mut false);
                };
                window.settle(&mut draw);
                assert_eq!(window.fake.calls.lock().unwrap().len(), 1, "{at}");
                window.assert_readable(&at);
                window.walk(&at, &mut draw);
            }
        }
    }
}
