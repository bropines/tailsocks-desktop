//! The WebDAV proxy in short, above the browser: its address and user, a
//! button that copies the password without showing it, and "Connect as disk".
//! It is the same form as on its own page, so a question or a call stays.

use std::sync::Arc;

use eframe::egui::{Label, RichText, Ui};
use tailsocks_backend::protocol::DriveProxy;
use tailsocks_backend::{Account, Call, Link};

use super::super::disk;
use super::{Form, USER, state};
use crate::design::{Tokens, parts};
use crate::disk::Disks;
use crate::system::System;
use crate::ui::Cx;

/// What was clicked.
enum Click {
    Address,
    Password,
    Connect,
    OpenDisk(crate::disk::Mounted),
    More,
}

impl Form {
    /// Returns whether its own page shall be opened.
    pub(in super::super) fn strip(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        (system, disks): (&System, &Arc<Disks>),
        account: &Account,
        proxy: &DriveProxy,
    ) -> bool {
        let opened = self.begin(ui, cx);
        let t = Tokens::new(cx.theme);
        self.disk.tick(ui, cx, disks, (account, proxy), opened);
        let busy = self.change.busy();
        let connected = cx.view.link == Link::Connected;
        let list = disks.list(ui.ctx());
        let mounted = disk::mounted(&list, proxy);
        let address = (!proxy.addr.is_empty()).then(|| format!("http://{}/", proxy.addr));
        let mut click = None;
        parts::card(ui, &t, |ui| {
            let (tone, line) = state(cx, account, proxy);
            ui.horizontal_wrapped(|ui| {
                ui.add(Label::new(RichText::new(cx.t("drive-proxy")).strong()).truncate());
                parts::info(ui, &t, cx.i18n, &cx.t("drive-proxy"), &cx.t("drive-proxy-hint"));
            });
            parts::status(ui, &t, tone, &line);
            if let Some(address) = &address {
                let line = format!("{address} · {}: {USER}", cx.t("drive-proxy-user"));
                ui.add(Label::new(RichText::new(line).color(t.weak)).truncate());
            }
            ui.horizontal_wrapped(|ui| {
                if address.is_some() {
                    if ui.add(parts::button(&t, &cx.t("dbrowse-copy-address"), false)).clicked() {
                        click = Some(Click::Address);
                    }
                    let can = connected && self.login.is_none();
                    if ui.add_enabled(can, parts::button(&t, &cx.t("dbrowse-copy-password"), false)).clicked() {
                        click = Some(Click::Password);
                    }
                }
                let disk_busy = self.disk.busy() || busy;
                match &mounted {
                    Some(found) => {
                        let open = ui.add_enabled(!disk_busy, parts::button(&t, &cx.t("dbrowse-open-disk"), false));
                        if open.clicked() {
                            click = Some(Click::OpenDisk(found.clone()));
                        }
                    }
                    None => {
                        let why = disk::why_not(account, proxy).map(|why| cx.t(why));
                        let can = connected && !disk_busy && why.is_none();
                        let button = ui.add_enabled(can, parts::button(&t, &cx.t("dbrowse-connect-disk"), false));
                        let button = match why {
                            Some(why) => button.on_disabled_hover_text(why),
                            None => button,
                        };
                        if button.clicked() {
                            click = Some(Click::Connect);
                        }
                    }
                }
                if ui.add(parts::button(&t, &cx.t("dbrowse-dav-more"), false)).clicked() {
                    click = Some(Click::More);
                }
            });
            self.change.error.show(ui, cx);
            self.error.show(ui, cx);
            self.disk.show_error(ui, cx);
        });
        let mut more = false;
        match click {
            Some(Click::Address) => ui.ctx().copy_text(address.unwrap_or_default()),
            Some(Click::Password) => {
                self.error.clear();
                self.login = Some(cx.call(ui, Call::DriveProxyLogin { id: account.id.clone() }));
            }
            Some(Click::Connect) => {
                if self.disk.connect(ui, cx, account, proxy) {
                    self.asking = Some(super::Ask::Open);
                }
            }
            Some(Click::OpenDisk(found)) => self.disk.open(ui, system, proxy, &found),
            Some(Click::More) => more = true,
            None => {}
        }
        self.question(ui, cx, account, proxy, busy);
        parts::gap(ui);
        more
    }
}
