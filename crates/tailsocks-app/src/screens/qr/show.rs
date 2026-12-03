//! The QR codes of a device: its addresses, its name and its web pages. And
//! those of the web pages that this computer shares.

use std::net::IpAddr;

use eframe::egui::{Context, Label, RichText};
use tailsocks_backend::Node;
use tailsocks_backend::protocol::{ServeEntry, Service};

use super::super::{copy, share};
use super::{Code, draw, encode};
use crate::design::Tokens;
use crate::design::parts::{self, Dialog, Look};
use crate::i18n::I18n;
use crate::ui::Cx;

/// Something that can be shown. Only [`of`] makes it, from a device, and
/// [`shared`], from what Serve shares. So no other text can get here, such as
/// a login link or an auth key.
#[derive(Clone, Debug, PartialEq)]
pub struct Choice {
    title: String,
    text: String,
    /// The message that says who can open it.
    who: &'static str,
}

impl Choice {
    pub fn title(&self) -> &str {
        &self.title
    }
}

/// A web page that somebody can open now. `None` if it is something else, or
/// if its address is not plainly one of those that Serve makes.
pub fn shared(i18n: &I18n, entry: &ServeEntry) -> Option<Choice> {
    let rest = match entry.listen.as_str() {
        "https" => entry.address.strip_prefix("https://")?,
        "http" => entry.address.strip_prefix("http://")?,
        _ => return None,
    };
    let host = rest.split(['/', ':']).next()?;
    let odd = |c: char| c.is_control() || c.is_whitespace() || "@\\…".contains(c);
    if entry.unused || entry.other_name || !copy::is_dns(host) || entry.address.contains(odd) {
        return None;
    }
    let who = match () {
        _ if entry.internet => "device-qr-internet",
        _ if !entry.service.is_empty() => "svc-access",
        _ => "device-qr-tailnet",
    };
    Some(Choice { title: i18n.t("device-qr"), text: entry.address.clone(), who })
}

/// The address of a page. Only well-known ports are opened with TLS.
pub fn web(host: &str, port: u16) -> String {
    let (scheme, usual) = if matches!(port, 443 | 8443) { ("https", 443) } else { ("http", 80) };
    if port == usual { format!("{scheme}://{host}/") } else { format!("{scheme}://{host}:{port}/") }
}

pub fn of(i18n: &I18n, node: &Node, services: &[Service]) -> Vec<Choice> {
    let mut out = Vec::new();
    let mut add = |title: String, text: String| out.push(Choice { title, text, who: "device-qr-where" });
    let ips: Vec<IpAddr> = node.ips.iter().filter_map(|ip| ip.parse().ok()).collect();
    for (title, v6) in [("devices-copy-ipv4", false), ("devices-copy-ipv6", true)] {
        if let Some(ip) = ips.iter().find(|ip| ip.is_ipv6() == v6) {
            add(i18n.t(title), ip.to_string());
        }
    }
    // Only a real DNS name. Its owner may have put anything in another one.
    let name = Some(&node.name).filter(|name| copy::is_dns(name) && name.parse::<IpAddr>().is_err());
    if let Some(name) = name {
        add(i18n.t("devices-copy-full-name"), name.clone());
    }
    let host = match (name, share::address(node)) {
        (Some(name), _) => name.clone(),
        (None, Some(IpAddr::V4(ip))) => ip.to_string(),
        (None, Some(IpAddr::V6(ip))) => format!("[{ip}]"),
        (None, None) => return out,
    };
    add(i18n.t("nodes-copy-http"), web(&host, 80));
    for service in services.iter().filter(|service| service.port != 80) {
        let title = i18n.tf("device-qr-service", &[("port", service.port.to_string().into())]);
        add(title, web(&host, service.port));
    }
    out
}

/// A code over the window.
pub struct Shown {
    choice: Choice,
    /// `None` is for a text that is too long.
    code: Option<Code>,
}

impl Shown {
    pub fn new(choice: Choice) -> Shown {
        let code = encode(&choice.text);
        Shown { choice, code }
    }

    /// Whether it shows exactly this.
    pub fn is(&self, choice: &Choice) -> bool {
        self.choice == *choice
    }

    /// Call it in each frame while it is open. Says if it stays open.
    pub fn ui(&self, ctx: &Context, cx: &Cx) -> bool {
        let t = Tokens::new(cx.theme);
        let (copy, close) = (cx.t("devices-copy"), cx.t("devices-exit-close"));
        let all = [(copy.as_str(), Look::Plain, true), (close.as_str(), Look::Plain, true)];
        let dialog = Dialog::new(ctx, "device-qr", &self.choice.title, 480.0);
        let (clicked, left) = dialog.show(
            ctx,
            &t,
            |ui| {
                match &self.code {
                    Some(code) => draw(ui, code),
                    None => parts::hint(ui, &t, &cx.t("device-qr-too-long")),
                }
                ui.add(Label::new(RichText::new(&self.choice.text).monospace()).wrap());
                parts::hint(ui, &t, &cx.t(self.choice.who));
            },
            |ui, opened| parts::choices(ui, &t, &all, opened),
        );
        if clicked == Some(0) {
            ctx.copy_text(self.choice.text.clone());
        }
        !left && clicked != Some(1)
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::Ui;

    use super::super::super::nodes::testing::{Window, account, node};
    use super::*;

    fn texts(node: &Node, ports: &[u16]) -> Vec<String> {
        let services: Vec<_> = ports.iter().map(|&port| Service { port, name: "any name".into() }).collect();
        of(&I18n::new(Some("en")), node, &services).into_iter().map(|choice| choice.text).collect()
    }

    #[test]
    fn has_the_addresses_the_name_and_the_pages() {
        let n = node("n1", "phone", "android", 4, true);
        let expected = [
            "100.64.0.4",
            "fd7a:115c:a1e0::4",
            "phone.example.ts.net",
            "http://phone.example.ts.net/",
            "https://phone.example.ts.net/",
            "http://phone.example.ts.net:3000/",
            "https://phone.example.ts.net:8443/",
        ];
        assert_eq!(texts(&n, &[80, 443, 3000, 8443]), expected);
        let v6 = Node { name: "phone".into(), ips: vec!["fd7a::1".into()], ..n };
        assert_eq!(texts(&v6, &[3000]), ["fd7a::1", "http://[fd7a::1]/", "http://[fd7a::1]:3000/"]);
    }

    /// A device can have any name, and what is no address is not shown.
    #[test]
    fn nothing_else_becomes_a_code() {
        for name in ["https://login.example/a/1", "tskey-auth-abc", "a.b@c", "a.b/c", "", "100.64.0.9"] {
            let n = Node { name: name.into(), ..node("n1", "", "linux", 4, true) };
            let all = texts(&n, &[]);
            assert_eq!(all, ["100.64.0.4", "fd7a:115c:a1e0::4", "http://100.64.0.4/"], "{name}");
            let secrets = vec!["tskey-auth-abc".into(), "https://login.example/a/1".into()];
            assert!(texts(&Node { ips: secrets, ..n }, &[80]).is_empty(), "{name}");
        }
    }

    #[test]
    fn only_shared_web_pages_become_a_code_and_say_for_whom() {
        let i18n = I18n::new(Some("en"));
        let entry = |address: &str, listen: &str| {
            let (address, listen) = (address.to_owned(), listen.to_owned());
            ServeEntry { address, listen, ..ServeEntry::default() }
        };
        let code = |entry: &ServeEntry| shared(&i18n, entry);
        let page = entry("https://pc.example.ts.net:8443/a?b=1", "https");
        assert_eq!(code(&page).unwrap().text, "https://pc.example.ts.net:8443/a?b=1");
        assert_eq!(code(&page).unwrap().who, "device-qr-tailnet");
        assert_eq!(code(&ServeEntry { internet: true, ..page.clone() }).unwrap().who, "device-qr-internet");
        assert_eq!(code(&ServeEntry { service: "svc:web".into(), ..page.clone() }).unwrap().who, "svc-access");
        assert!(code(&entry("http://pc.example.ts.net/", "http")).is_some());
        // Nobody can open these now, or they are no web pages of Serve.
        assert!(code(&ServeEntry { unused: true, ..page.clone() }).is_none());
        assert!(code(&ServeEntry { other_name: true, ..page }).is_none());
        for (address, listen) in [
            ("pc.example.ts.net:22", "tcp"),
            ("https://pc.example.ts.net/", "tcp"),
            ("http://pc.example.ts.net/", "https"),
            ("https://me@pc.example.ts.net/", "https"),
            ("https://pc.example.ts.net/a b", "https"),
            ("https://pc.example.ts.net/cut…", "https"),
            ("https:///a", "https"),
            ("tskey-auth-abc", "https"),
            ("", ""),
        ] {
            assert!(code(&entry(address, listen)).is_none(), "{address}");
        }
        let ru = I18n::new(Some("ru"));
        for id in ["device-qr-internet", "device-qr-tailnet", "svc-access"] {
            assert!(i18n.has(id) && ru.has(id), "{id}");
        }
    }

    #[test]
    fn shows_the_text_copies_it_and_closes() {
        for long in [false, true] {
            let name = if long { "long-name.".repeat(22) + "ts.net" } else { "phone.ts.net".into() };
            let n = Node { name: name.clone(), ..node("n1", "", "linux", 4, true) };
            let choice = of(&I18n::new(Some("en")), &n, &[]).remove(2);
            let shown = Shown::new(choice);
            let mut window = Window::new(vec![account(0)]);
            let mut open = true;
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                if open {
                    open = shown.ui(ui.ctx(), cx);
                }
            };
            window.settle(&mut draw);
            assert!(window.shows(&name), "{:?}", window.texts());
            assert_eq!(window.shows("too long"), long);
            window.click("Copy", &mut draw);
            assert_eq!(window.copied.as_deref(), Some(name.as_str()));
            assert!(window.shows("Close"), "it stays open");
            window.click("Close", &mut draw);
            assert!(!window.shows("Close"));
        }
    }

    #[test]
    fn the_buttons_stay_in_a_small_window() {
        for (at, mut window) in Window::all(&[account(0)]) {
            let choice = of(&window.i18n, &node("n1", "phone", "android", 4, true), &[]).remove(0);
            let shown = Shown::new(choice);
            let close = window.i18n.t("devices-exit-close");
            window.click(&close, &mut |ui, cx| _ = shown.ui(ui.ctx(), cx));
            window.assert_readable(&at);
        }
    }
}
