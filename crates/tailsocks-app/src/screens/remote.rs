//! Managing other devices that run TailSocks for Android: the devices that are
//! paired, and the page of each one. A device is only asked after a click.

use eframe::egui::Ui;
use serde::de::DeserializeOwned;
use serde_json::Value;
use tailsocks_backend::protocol::{RemoteDevice, RemoteList, RemoteRefusal};
use tailsocks_backend::{Account, Call, Error, Link, Node};

use self::pairing::Pairing;
use super::nodes;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::experimental::{self, Feature};
use crate::i18n::I18n;
use crate::scan;
use crate::ui::{Cx, Job};

mod changes;
mod files;
mod pairing;
mod question;
mod state;
#[cfg(test)]
mod tests;

fn parse<T: DeserializeOwned>(result: Result<Value, Error>) -> Result<T, Failure> {
    serde_json::from_value(result?).map_err(|e| e.to_string().into())
}

/// Why a device did not do it. Its own words come last, and only as text.
fn why(i18n: &I18n, refused: &RemoteRefusal) -> String {
    let known = format!("remote-why-{}", refused.code);
    let reason = if i18n.has(&known) {
        i18n.t(&known)
    } else {
        i18n.tf("remote-why-other", &[("code", refused.code.as_str().into())])
    };
    let unknown = if refused.unknown { i18n.t("remote-result-unknown") } else { String::new() };
    let parts = [unknown, reason, refused.message.clone()];
    parts.into_iter().filter(|part| !part.is_empty()).collect::<Vec<_>>().join("\n")
}

fn class(i18n: &I18n, class: &str) -> String {
    match class {
        "owner" => i18n.t("remote-owner"),
        "guest" => i18n.t("remote-guest"),
        _ => i18n.t("remote-class-unknown"),
    }
}

/// A row for something that went wrong. Its reason is one line, and all of it
/// is behind the "i".
fn problem(ui: &mut Ui, t: &Tokens, i18n: &I18n, title: &str, text: &str) {
    let title = i18n.t(title);
    let row = Row::new(&title).state(Tone::Bad, text);
    ui.push_id(("remote problem", &title), |ui| parts::setting_group(ui, t, i18n, "", |group| group.fact(row)));
}

/// What opens instead of the list of devices.
pub struct Screen {
    account: String,
    /// Without it, the list of paired devices is shown.
    open: Option<Pairing>,
    /// [`Screen::back`] goes to the list first.
    from_list: bool,
    list: Option<RemoteList>,
    job: Option<Job>,
    error: Failure,
    /// How many there were when the list was asked for. `None` is to ask again.
    count: Option<u32>,
}

impl Screen {
    pub fn list(account: &Account) -> Screen {
        Screen::list_of(&account.id)
    }

    /// The same by the account's ID.
    pub fn list_of(account: &str) -> Screen {
        Screen {
            account: account.to_owned(),
            open: None,
            from_list: true,
            list: None,
            job: None,
            error: Failure::default(),
            count: None,
        }
    }

    pub fn device(account: &Account, node: &str) -> Screen {
        Screen { open: Some(Pairing::new(node)), from_list: false, ..Screen::list(account) }
    }

    /// For a device whose code was read from a picture. Its page is as without
    /// the code: "Check" and "Pair" are still clicked.
    pub fn with_code(account: &str, code: scan::pairing::Code) -> Screen {
        Screen { open: Some(Pairing::with_code(code)), from_list: false, ..Screen::list_of(account) }
    }

    #[cfg(test)]
    pub(super) fn set_system(&mut self, system: crate::system::System) {
        if let Some(open) = &mut self.open {
            open.state.files.system = system;
        }
    }

    pub fn title(&self, cx: &Cx) -> String {
        let Some(open) = &self.open else { return cx.t("remote-list") };
        let account = cx.view.snapshot.accounts.iter().find(|a| a.id == self.account);
        self.name(account, &open.node)
    }

    /// What the tailnet calls it. The device's own name is only used for one
    /// that is not in the tailnet any more.
    fn name(&self, account: Option<&Account>, node: &str) -> String {
        let peer = account.and_then(|a| Some((a, a.peers.iter().find(|n| n.id == node)?)));
        match peer {
            Some((account, peer)) => nodes::short_name(peer, nodes::domain(account)).to_owned(),
            None => match self.paired(node) {
                Some(device) if !device.name.is_empty() => device.name.clone(),
                _ => node.to_owned(),
            },
        }
    }

    fn paired(&self, node: &str) -> Option<&RemoteDevice> {
        self.list.as_ref()?.devices.iter().find(|device| device.node == node)
    }

    /// Returns whether all of it closes.
    pub fn back(&mut self) -> bool {
        self.open.take().is_none() || !self.from_list
    }

    /// Asks only the layer, and only while this is open.
    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        if let Some(result) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            match parse(result) {
                Ok(list) => {
                    self.list = Some(list);
                    self.error.clear();
                }
                Err(e) => self.error = e,
            }
        }
        if self.open.as_mut().is_some_and(|open| std::mem::take(&mut open.changed)) {
            self.count = None;
        }
        let now = Some(account.remote_paired);
        if self.count != now && self.job.is_none() && cx.view.link == Link::Connected {
            self.count = now;
            self.job = Some(cx.call(ui, Call::RemoteList { id: account.id.clone() }));
        }
    }

    /// Says if it stays open.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) -> bool {
        let view = cx.view;
        let account = view.snapshot.accounts.iter().find(|a| a.id == self.account);
        let Some(account) = account.filter(|_| cx.account.as_ref() == Some(&self.account)) else { return false };
        ui.spacing_mut().item_spacing.y = 10.0;
        let t = Tokens::new(cx.theme);
        self.update(ui, cx, account);
        if view.snapshot.accounts.len() > 1 {
            parts::hint(ui, &t, &cx.i18n.tf("devices-of-account", &[("name", account.name.as_str().into())]));
        }
        if view.link != Link::Connected {
            parts::hint(ui, &t, &cx.t("devices-outdated"));
        }
        if !self.error.is_empty() {
            problem(ui, &t, cx.i18n, "remote-list-failed", &self.error.reason(cx.i18n));
            let can = self.job.is_none() && view.link == Link::Connected;
            if ui.add_enabled(can, parts::button(&t, &cx.t("remote-again"), false)).clicked() {
                (self.count, self.error) = (None, Failure::default());
            }
        }
        if self.list.is_none() {
            if self.error.is_empty() {
                parts::waiting(ui, &cx.t("remote-loading"));
            }
            return true;
        }
        let Some(node) = self.open.as_ref().map(|open| open.node.clone()) else {
            self.list_ui(ui, &t, cx, account);
            return true;
        };
        let (name, paired) = (self.name(Some(account), &node), self.paired(&node).cloned());
        if let Some(open) = &mut self.open {
            open.ui(ui, &t, cx, account, (&name, paired.as_ref()));
            if open.changed {
                ui.ctx().request_repaint(); // for the new list
            }
        }
        true
    }

    fn list_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
        let Some(list) = &self.list else { return };
        if !list.problem.is_empty() {
            problem(ui, t, cx.i18n, "remote-list-problem", &list.problem);
        }
        if list.devices.is_empty() {
            parts::empty_state(ui, t, Icon::Devices, &cx.t("remote-list-empty"), &cx.t("remote-list-empty-line"), None);
            return;
        }
        let mut open = None;
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let mut titles: Vec<String> = Vec::new();
            for device in &list.devices {
                // Two can have the same name, but each row needs its own.
                let name = self.name(Some(account), &device.node);
                let title = if titles.contains(&name) { format!("{name} ({})", device.node) } else { name };
                let gone = !account.peers.iter().any(|n| n.id == device.node);
                let line = if gone && nodes::is_current(cx, account) {
                    cx.t("remote-gone")
                } else {
                    class(cx.i18n, &device.class)
                };
                let info = cx.t("remote-list-info");
                if group.link(Row::new(&title).icon(Icon::Devices).line(&line).info(&info)).clicked() {
                    open = Some(device.node.clone());
                }
                titles.push(title);
            }
        });
        if let Some(node) = open {
            self.open = Some(Pairing::new(&node));
        }
    }
}

/// Whether the page of a device has the row. Whether the device lets itself be
/// managed cannot be known without asking it, and that is only done after a
/// click on the page that the row opens. What a device says it runs is not to
/// be trusted, so it is only good for leaving the row out. Those that are
/// paired are in the list too.
pub fn offered(own: bool, node: &Node) -> bool {
    !own && !node.id.is_empty() && nodes::is_tailsocks(node)
}

/// Says whether it was clicked.
pub fn row(ui: &mut Ui, t: &Tokens, cx: &Cx) -> bool {
    let (title, info) = (cx.t("remote-title"), cx.t("remote-info"));
    parts::setting_group(ui, t, cx.i18n, "", |group| {
        group.link(Row::new(&title).icon(Icon::Settings).line(&cx.t("remote-row")).info(&info)).clicked()
    })
}

/// The title and the count of the row that opens the list, if there is
/// anything in it.
pub fn listed(ui: &Ui, cx: &Cx, account: &Account) -> Option<(String, String)> {
    if account.remote_paired == 0 || !experimental::shown(ui, cx, Feature::Remote, false) {
        return None;
    }
    let count = cx.i18n.tf("remote-count", &[("count", account.remote_paired.into())]);
    Some((cx.t("remote-list"), count))
}

/// The row that opens the list, if there is anything in it. Says whether it
/// was clicked.
pub fn list_row(ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) -> bool {
    let Some((title, count)) = listed(ui, cx, account) else { return false };
    parts::setting_group(ui, t, cx.i18n, "", |group| {
        group.link(Row::new(&title).icon(Icon::Devices).line(&count)).clicked()
    })
}
