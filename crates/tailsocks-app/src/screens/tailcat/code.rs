//! The QR code of an address, which is a secret.
//!
//! The address has the key of the server and the pre-shared key, see
//! `serverConfig` and `Server.AllowedClients` in the library. So it is all
//! that a client needs if the server lets in anyone. With a list, the client
//! also needs the private key of a listed one. A client does not know what its
//! server does, so there it counts like the first.
//!
//! The code is there only while it is seen: not after the user has left the
//! tunnel or the page, while the window is hidden or minimized, with another
//! account, without the layer, or if something that the user was told is not
//! so any more. It is never saved.

use eframe::egui::{Label, Ui};
use tailsocks_backend::Link;
use tailsocks_backend::protocol::TailcatTunnel;

use super::question::is_listed;
use crate::design::parts::{self, Dialog, Look};
use crate::design::{Tokens, Tone};
use crate::screens::{page, qr};
use crate::ui::Cx;

/// For what the user has asked. It has no secret.
#[derive(Clone, PartialEq)]
pub struct Wanted {
    pub tunnel: String,
    /// What the user was told: that of a server, or empty for a client.
    pub access: String,
    account: Option<String>,
    targets: Vec<String>,
}

impl Wanted {
    pub fn new(cx: &Cx, tunnel: &TailcatTunnel) -> Wanted {
        let udp = tunnel.udp_targets.iter().map(|target| format!("{target} UDP"));
        let targets = tunnel.targets.iter().cloned().chain(udp).collect();
        let (tunnel, access) = (tunnel.id.clone(), tunnel.access.clone());
        Wanted { tunnel, access, account: cx.account.clone(), targets }
    }

    /// Only a list of keys makes the address alone useless.
    pub fn needs_question(&self) -> bool {
        !is_listed(&self.access)
    }

    /// Why, for the question before the code.
    pub fn risk(&self, cx: &Cx) -> String {
        if self.access.is_empty() {
            return cx.t("cat-qr-ask-unknown");
        }
        cx.i18n.tf("cat-qr-ask-anyone", &[("ports", self.targets.join(", ").into())])
    }

    /// Whether everything is still as the user was told.
    pub fn is_true(&self, cx: &Cx, tunnel: Option<&TailcatTunnel>) -> bool {
        let has_address = |tunnel: &&TailcatTunnel| tunnel.address || tunnel.kind == "client";
        cx.view.link == Link::Connected
            && tunnel.filter(has_address).is_some_and(|tunnel| Wanted::new(cx, tunnel) == *self)
    }
}

/// A code that can be seen now.
pub struct Shown {
    wanted: Wanted,
    code: qr::Tailcat,
}

impl Shown {
    pub fn new(wanted: Wanted, address: &str) -> Shown {
        Shown { wanted, code: qr::Tailcat::new(address) }
    }

    /// Call it in each frame. Says if it stays open.
    pub fn ui(&self, ui: &Ui, cx: &Cx, t: &Tokens, tunnel: Option<&TailcatTunnel>) -> bool {
        let Some(tunnel) = tunnel.filter(|_| self.wanted.is_true(cx, tunnel)) else { return false };
        let title = cx.i18n.tf("cat-qr-title", &[("name", tunnel.name.as_str().into())]);
        let close = cx.t("devices-exit-close");
        let dialog = Dialog::new(ui.ctx(), "tailcat code", &title, 480.0);
        let (tone, text) = match self.wanted.access.as_str() {
            access if is_listed(access) => (Tone::Plain, "cat-qr-listed"),
            "" => (Tone::Warn, "cat-qr-unknown"),
            _ => (Tone::Warn, "cat-qr-anyone"),
        };
        let content = |ui: &mut Ui| {
            if !self.code.ui(ui) {
                parts::hint(ui, t, &cx.t("cat-qr-long"));
            }
            match tone {
                Tone::Warn => page::words(ui, t, tone, &cx.t(text)),
                _ => _ = ui.add(Label::new(cx.t(text)).wrap()),
            }
        };
        let buttons = [(close.as_str(), Look::Plain, true)];
        let (clicked, left) = dialog.show(ui.ctx(), t, content, |ui, opened| parts::choices(ui, t, &buttons, opened));
        clicked.is_none() && !left
    }
}
