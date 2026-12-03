//! The login of TUN's own tailscaled.

use eframe::egui::text_edit::TextEditState;
use eframe::egui::{Context, Id, Key, Label, RichText, TextEdit, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::{TUN_TAILSCALE, Tun, TunNode};

use super::Screen;
use super::ask::Ask;
use super::state::{known_server, needs_login};
use crate::design::Tokens;
use crate::design::parts::{self, Dialog, Look, Row};
use crate::screens::{device, qr};
use crate::ui::Cx;

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Server {
    Tailscale,
    Own,
}

#[derive(Default)]
pub struct Login {
    /// Nothing is chosen at first, so nobody logs in to Tailscale by mistake.
    pub server: Option<Server>,
    pub address: String,
    pub key: String,
    /// A login was sent, and its link is not there yet.
    pub sent: bool,
    /// The link that may be replaced, while the user is asked about it.
    pub new_link: Option<String>,
    pub qr: qr::Qr,
}

fn key_field() -> Id {
    Id::unique("tun auth key")
}

impl Login {
    /// The server for a login, if that is certain. A saved login has its own,
    /// and then the form does not count. Only a full address is one: the word
    /// for Tailscale's server must not come out of the field.
    pub fn server(&self, node: &TunNode) -> Option<String> {
        let own = self.address.trim();
        match (node.profile.as_str(), self.server) {
            ("saved", _) | ("none", None) => known_server(node),
            ("none", Some(Server::Tailscale)) => Some(TUN_TAILSCALE.to_owned()),
            ("none", Some(Server::Own)) => {
                let full =
                    ["http://", "https://"].iter().any(|s| own.strip_prefix(s).is_some_and(|rest| !rest.is_empty()));
                full.then(|| own.to_owned())
            }
            _ => None,
        }
    }

    /// Takes the key out of its field, also out of what Undo would bring back.
    pub fn take_key(&mut self, ctx: &Context) -> String {
        if let Some(mut state) = TextEditState::load(ctx, key_field()) {
            state.clear_undoer();
            state.store(ctx, key_field());
        }
        std::mem::take(&mut self.key).trim().to_owned()
    }

    /// Nothing typed stays after the login or when the state is not known.
    pub fn update(&mut self, ctx: &Context, node: Option<&TunNode>) {
        let waits = node.is_some_and(needs_login);
        if !waits || node.is_some_and(|node| !node.login_url.is_empty()) {
            self.sent = false;
        }
        if !waits && !self.key.is_empty() {
            self.take_key(ctx);
        }
        // The question is only about the link that it was asked for.
        if self.new_link.is_some() && self.new_link.as_ref() != node.filter(|_| waits).map(|node| &node.login_url) {
            self.new_link = None;
        }
    }
}

/// Whether there is a connection to end.
fn can_disconnect(node: &TunNode) -> bool {
    matches!(node.state.as_str(), "Running" | "Starting" | "NeedsMachineAuth")
}

/// If it is not known whether there is a login, the layer decides.
fn can_log_out(node: &TunNode) -> bool {
    node.profile != "none" || node.node.is_some()
}

impl Screen {
    /// Sends a login. Without a certain server it sends nothing.
    pub(super) fn log_in(&mut self, ui: &Ui, cx: &Cx, node: &TunNode, with_key: bool) {
        let Some(control_url) = self.login.server(node) else { return };
        let auth_key = if with_key { self.login.take_key(ui.ctx()) } else { String::new() };
        self.send(ui, cx, Call::TunLogin { control_url, auth_key });
        self.login.sent = true;
    }

    pub(super) fn account_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, tun: Option<&Tun>, node: Option<&TunNode>) {
        parts::title(ui, t, &self.t(cx, "tun-account-title"));
        let Some(node) = node else {
            parts::hint(ui, t, &self.t(cx, "tun-node-later"));
            return;
        };
        let can = self.can(cx, tun);
        if needs_login(node) {
            parts::card(ui, t, |ui| {
                ui.spacing_mut().item_spacing.y = 6.0;
                ui.add_enabled_ui(can, |ui| self.login_ui(ui, t, cx, node));
            });
        }
        self.known_ui(ui, t, cx, node, can);
    }

    fn server_name(&self, cx: &Cx, server: &str) -> String {
        if server == TUN_TAILSCALE { cx.t("setup-server-tailscale") } else { server.to_owned() }
    }

    fn login_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, node: &TunNode) {
        if node.profile == "none" {
            ui.label(cx.t("setup-server"));
            let all = [(Server::Tailscale, "setup-server-tailscale"), (Server::Own, "accounts-own-server")];
            let all = all.map(|(server, text)| (Some(server), cx.t(text)));
            self.login.server = parts::radios(ui, t, &self.login.server, &all).unwrap_or(self.login.server);
            if self.login.server == Some(Server::Own) {
                let field = TextEdit::singleline(&mut self.login.address).hint_text("http://headscale.lan:8080");
                let name = cx.t("accounts-server-address");
                ui.add(field.desired_width(300.0)).accessible_name(name);
            }
        }
        let server = self.login.server(node);
        if server.is_none() {
            parts::hint(ui, t, &self.t(cx, "tun-choose-server"));
        }
        let link = &node.login_url;
        if !link.is_empty() {
            ui.add(Label::new(RichText::new(link).monospace()).truncate());
            ui.horizontal_wrapped(|ui| {
                if ui.add(parts::button(t, &cx.t("accounts-copy"), false)).clicked() {
                    ui.ctx().copy_text(link.clone());
                }
                let new = cx.t("accounts-new-link");
                if ui.add_enabled(server.is_some(), parts::button(t, &new, false)).clicked() {
                    self.login.new_link = Some(link.clone());
                }
            });
            parts::expander(ui, t, &cx.t("setup-qr"), None, |ui| self.login.qr.ui(ui, cx, link));
        } else if self.login.sent {
            parts::waiting(ui, &cx.t("accounts-login-sent"));
        }
        parts::expander(ui, t, &cx.t("accounts-with-key"), None, |ui| {
            parts::hint(ui, t, &cx.t("accounts-key-hint"));
            ui.horizontal_wrapped(|ui| {
                let field = TextEdit::singleline(&mut self.login.key).id(key_field()).password(true);
                let field = ui.add(field.desired_width(240.0)).accessible_name(cx.t("accounts-with-key"));
                let entered = field.lost_focus() && ui.input(|i| i.key_pressed(Key::Enter));
                let complete = server.is_some() && !self.login.key.trim().is_empty();
                let text = self.t(cx, "tun-login-key");
                let clicked = ui.add_enabled(complete, parts::button(t, &text, false)).clicked();
                if complete && (clicked || entered) {
                    self.log_in(ui, cx, node, true);
                }
            });
        });
    }

    fn known_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, node: &TunNode, can: bool) {
        let mut facts = Vec::new();
        let mut fact = |id: &str, line: String| facts.push((cx.t(id), line));
        if !node.user.is_empty() {
            fact("tun-user", node.user.clone());
        }
        if let Some(server) = known_server(node) {
            fact("setup-server", self.server_name(cx, &server));
        } else if node.profile != "none" {
            fact("setup-server", self.t(cx, "tun-value-unknown"));
        }
        if !node.tailnet.is_empty() {
            fact("tun-tailnet", node.tailnet.clone());
        }
        if let Some(own) = &node.node {
            let all: Vec<_> = std::iter::once(own.name.clone()).chain(own.ips.iter().cloned()).collect();
            fact("tun-device", all.join(" · "));
            let expiry = match own.key_expiry {
                0 => self.t(cx, "tun-key-never"),
                at if at <= device::now() => self.t(cx, "tun-key-expired"),
                at => cx.i18n.tf("tun-key-days", &[("days", ((at - device::now()) / 86400).into())]),
            };
            fact("tun-key", expiry);
        }
        let (disconnect, logout) = (can_disconnect(node), can_log_out(node));
        if facts.is_empty() && !disconnect && !logout {
            return;
        }
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            for (title, line) in &facts {
                group.fact(Row::new(title).line(line));
            }
            let [connection, login] = ["tun-connection", "tun-login-row"].map(|id| self.t(cx, id));
            if disconnect && group.button_if(can, Row::new(&connection), &self.t(cx, "tun-disconnect")).clicked() {
                self.asking = Some(Ask::Disconnect);
            }
            if logout && group.button_if(can, Row::new(&login), &self.t(cx, "tun-logout")).clicked() {
                self.asking = Some(Ask::Logout);
            }
        });
    }

    /// A new link breaks the login under way.
    pub(super) fn ask_new_link(&mut self, ui: &Ui, t: &Tokens, cx: &Cx, tun: Option<&Tun>, node: Option<&TunNode>) {
        let (Some(_), Some(node)) = (&self.login.new_link, node) else { return };
        let Some(server) = self.login.server(node) else {
            self.login.new_link = None;
            return;
        };
        let title = self.t(cx, "tun-new-link");
        let (get, cancel) = (cx.t("accounts-new-link"), self.t(cx, "tun-cancel"));
        let all = [(&*get, Look::Danger, self.can(cx, tun)), (&*cancel, Look::Plain, true)];
        let content = |ui: &mut Ui| {
            ui.label(cx.t("accounts-new-link-text"));
            let name = self.server_name(cx, &server);
            ui.label(cx.i18n.tf("tun-new-link-server", &[("server", name.into())]));
        };
        let dialog = Dialog::new(ui.ctx(), "tun new login link", &title, 420.0);
        let (clicked, left) = dialog.show(ui.ctx(), t, content, |ui, opened| parts::choices(ui, t, &all, opened));
        if clicked == Some(0) {
            self.log_in(ui, cx, node, false);
        }
        if left || clicked.is_some() {
            self.login.new_link = None;
        }
    }
}
