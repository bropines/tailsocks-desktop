//! "Connect as disk": the WebDAV proxy as a disk of this computer, see
//! [`crate::disk`]. The password is asked of the layer only for this, given
//! to the system and not kept. What is shown comes from the system's list of
//! mounts, never from the click.

use std::net::SocketAddr;
use std::path::Path;
use std::sync::Arc;
use std::time::{Duration, Instant};

use eframe::egui::{OpenUrl, Ui};
use tailsocks_backend::protocol::DriveProxy;
use tailsocks_backend::{Account, Call};

use super::super::super::settings::rows::{self, Words};
use crate::design::Tone;
use crate::disk::{Disks, Mounted, Request, Secret};
use crate::errors::Failure;
use crate::system::{Show, System, Task};
use crate::ui::{Cx, Job};

/// How long a click waits for the proxy to open before it is forgotten.
const WAITS: Duration = Duration::from_secs(60);

/// What the user clicked.
#[derive(Debug, PartialEq)]
enum Click {
    Connect,
    Open(Mounted),
    Disconnect(Mounted),
    Force(Mounted),
}

#[derive(Default)]
pub(super) struct Disk {
    /// The password was asked for, to connect.
    login: Option<Job>,
    work: Option<Task<Result<(), String>>>,
    /// The proxy is being opened, and the disk is connected after that.
    pub(super) pending: Option<Instant>,
    error: Failure,
    /// The disk that is being disconnected, by the user.
    disconnecting: Option<Mounted>,
    /// A disk whose disconnect was refused, which may be forced.
    refused: Option<Mounted>,
}

/// The proxy's address, if it is the layer's own one on this computer.
fn own(proxy: &DriveProxy) -> Option<SocketAddr> {
    proxy.addr.parse().ok().filter(|addr: &SocketAddr| addr.ip().is_loopback() && addr.port() != 0)
}

/// The disk of this proxy, as the system's list says.
pub(super) fn mounted(list: &Option<Result<Vec<Mounted>, String>>, proxy: &DriveProxy) -> Option<Mounted> {
    let port = own(proxy).map(|addr| addr.port());
    match (list, port) {
        (Some(Ok(all)), Some(port)) => all.iter().find(|disk| disk.port == port).cloned(),
        _ => None,
    }
}

/// The message that says why it cannot be connected now, if anything. A
/// closed proxy is no reason: it is opened first.
pub(super) fn why_not(account: &Account, proxy: &DriveProxy) -> Option<&'static str> {
    match proxy.state.as_str() {
        "off" => None,
        "open" if account.state != "Running" => Some("drive-proxy-waits"),
        "open" if own(proxy).is_none() => Some("xfer-dav-address"),
        "open" => None,
        _ => Some("xfer-dav-closed"),
    }
}

impl Disk {
    pub(super) fn holds(&self) -> bool {
        self.login.is_some() || self.work.is_some() || self.pending.is_some() || !self.error.is_empty()
    }

    /// Returns whether the proxy has to be opened first, after its question.
    pub(super) fn ui(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        (system, disks): (&System, &Arc<Disks>),
        (account, proxy): (&Account, &DriveProxy),
        opened: bool,
    ) -> bool {
        self.tick(ui, cx, disks, (account, proxy), opened);
        let missing = disks.missing(false);
        let list = disks.list(ui.ctx());
        let port = own(proxy).map(|addr| addr.port());
        let mounted = mounted(&list, proxy);
        let busy = self.busy();
        let info = ["disk-info", info_of_system()];
        let mut click = None;
        let mut auto = None;
        let mut download = None;
        rows::group(ui, cx, "", false, |group| {
            let words = Words::new(cx, "disk", &info);
            if let Some(disk) = &mounted {
                let words = words.state(Tone::Good, disk.path.display().to_string());
                // Neither needs the layer.
                let words = words.blocked(busy.then(|| cx.t("disk-working")));
                let (open, disconnect) = (cx.t("disk-open"), cx.t("disk-disconnect"));
                match rows::two_buttons(group, cx, words.row(), (&open, !busy), (&disconnect, !busy)) {
                    Some(true) => click = Some(Click::Open(disk.clone())),
                    Some(false) => click = Some(Click::Disconnect(disk.clone())),
                    None => {}
                }
                if self.refused.as_ref() == Some(disk) && disks.forces() {
                    let words =
                        Words::new(cx, "disk-force", &["disk-force-info"]).blocked(busy.then(|| cx.t("disk-working")));
                    if group.button(words.row(), &cx.t("disk-disconnect")).clicked() {
                        click = Some(Click::Force(disk.clone()));
                    }
                }
            } else {
                let (tone, line) = match &list {
                    None => (Tone::Unknown, cx.t("disk-checking")),
                    Some(Err(why)) => (Tone::Unknown, why.clone()),
                    Some(Ok(_)) => (Tone::Idle, cx.t("disk-not-connected")),
                };
                let known = list.as_ref().is_some_and(Result::is_ok);
                let why = rows::offline(cx)
                    .or(missing.map(|missing| cx.t(missing.message())))
                    .or(busy.then(|| cx.t("disk-working")))
                    .or(why_not(account, proxy).map(|why| cx.t(why)))
                    .or((!known).then(|| line.clone()));
                let words = words.state(tone, line).blocked(why);
                if group.button(words.row(), &cx.t("disk-connect")).clicked() {
                    click = Some(Click::Connect);
                }
            }
            if let Some(page) = missing.and_then(|missing| missing.page()) {
                let words = Words::new(cx, "disk-winfsp", &["disk-winfsp-info"]);
                if group.button(words.row(), &cx.t("disk-winfsp-get")).clicked() {
                    download = Some(page);
                }
            }
            let words = Words::new(cx, "disk-auto", &["disk-auto-info"]);
            auto = rows::switch(group, &words, Some(disks.disconnects()));
        });
        if let Some(page) = download {
            ui.ctx().open_url(OpenUrl::new_tab(page)); // only the official page, nothing is installed
        }
        if let Some(on) = auto {
            disks.set_disconnects(on);
        }
        if let Some(why) = port.and_then(|port| disks.problem(port)) {
            Failure::from(cx.i18n.tf("disk-auto-failed", &[("reason", why.into())])).show(ui, cx);
        }
        if let Some(why) = mounted.as_ref().and_then(|disk| disks.report(disk.port)) {
            Failure::from(cx.i18n.tf("disk-write-failed", &[("reason", why.into())])).show(ui, cx);
        }
        if mounted.is_none() {
            self.refused = None;
        }
        self.error.show(ui, cx);
        match click {
            Some(Click::Connect) => return self.connect(ui, cx, account, proxy),
            Some(Click::Disconnect(disk)) => self.disconnect(ui, disks, disk, false),
            Some(Click::Force(disk)) => self.disconnect(ui, disks, disk, true),
            Some(Click::Open(disk)) => self.open(ui, system, proxy, &disk),
            None => {}
        }
        false
    }

    /// The answers, and a proxy that was opened for it. Call it in each frame
    /// in which the disk is shown.
    pub(super) fn tick(
        &mut self,
        ui: &Ui,
        cx: &Cx,
        disks: &Arc<Disks>,
        (account, proxy): (&Account, &DriveProxy),
        opened: bool,
    ) {
        if opened {
            disks.stale();
            disks.missing(true);
        }
        self.answers(ui, cx, disks, proxy);
        if let Some(since) = self.pending {
            let ready = proxy.state == "open" && account.state == "Running";
            let failed = proxy.state == "failed" || since.elapsed() > WAITS;
            if ready {
                self.pending = None;
                self.ask_password(ui, cx, account);
            } else if failed {
                self.pending = None; // the proxy's row says why
            }
        }
    }

    fn disconnect(&mut self, ui: &Ui, disks: &Arc<Disks>, disk: Mounted, force: bool) {
        self.error.clear();
        self.refused = None;
        self.disconnecting = Some(disk.clone());
        self.work = Some(disks.disconnect(ui.ctx(), disk, force));
    }

    pub(super) fn busy(&self) -> bool {
        self.login.is_some() || self.work.is_some() || self.pending.is_some()
    }

    /// Returns whether the proxy has to be opened first, after its question.
    pub(super) fn connect(&mut self, ui: &Ui, cx: &Cx, account: &Account, proxy: &DriveProxy) -> bool {
        self.error.clear();
        if proxy.state == "off" {
            self.pending = Some(Instant::now());
            return true;
        }
        self.ask_password(ui, cx, account);
        false
    }

    pub(super) fn open(&mut self, ui: &Ui, system: &System, proxy: &DriveProxy, disk: &Mounted) {
        if disk.path.as_os_str().is_empty() {
            // gvfs-fuse does not run: the file manager knows the address.
            if let Some(addr) = own(proxy) {
                self.opened((system.show)(ui.ctx(), Show::WebDav(addr), Path::new("")));
            }
        } else {
            self.opened((system.show)(ui.ctx(), Show::Open, &disk.path));
        }
    }

    pub(super) fn show_error(&self, ui: &mut Ui, cx: &Cx) {
        self.error.show(ui, cx);
    }

    fn opened(&mut self, task: Task<Result<(), String>>) {
        self.error.clear();
        self.work = Some(task);
    }

    fn ask_password(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        self.login = Some(cx.call(ui, Call::DriveProxyLogin { id: account.id.clone() }));
    }

    fn answers(&mut self, ui: &Ui, cx: &Cx, disks: &Arc<Disks>, proxy: &DriveProxy) {
        if let Some(answer) = self.login.as_ref().and_then(Job::take) {
            self.login = None;
            match (super::proxy::password(answer, cx.t("protection-unclear")), own(proxy)) {
                (Ok(password), Some(addr)) => {
                    let request = Request { addr, password: Secret::new(password) };
                    self.work = Some(disks.connect(ui.ctx(), request));
                }
                (Ok(_), None) => self.error = cx.t("xfer-dav-address").into(),
                (Err(why), _) => self.error = why,
            }
        }
        if let Some(result) = self.work.as_ref().and_then(Task::take) {
            self.work = None;
            let disconnecting = self.disconnecting.take();
            if let Err(why) = result {
                self.error = why.into();
                self.refused = disconnecting; // it may be forced, see `ui`
            }
        }
    }
}

/// What is said about this system behind the "i".
fn info_of_system() -> &'static str {
    match std::env::consts::OS {
        "macos" => "disk-info-mac",
        "windows" => "disk-info-windows",
        _ => "disk-info-linux",
    }
}

#[cfg(test)]
mod tests;
