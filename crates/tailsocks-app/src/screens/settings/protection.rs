//! The kill switch with everything that it lets through, the password of the
//! proxies, and the protections of the WebDAV proxy.

use eframe::egui::Ui;
use tailsocks_backend::Account;

use super::super::{more, networks, reach};
use super::Screen;
use crate::design::parts;
use crate::experimental::Feature;
use crate::ui::Cx;

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx, account: &Account) {
    let cx: &Cx = cx;
    reach::show(ui, cx, account);
    let (form, others) = (screen.protection.of(ui, cx, account), screen.more.of(cx, account));
    form.kill_switch_ui(ui, cx, account);
    parts::gap(ui);
    let (mut lan, mut to_networks) = (None, false);
    form.around_ui(ui, cx, account, others.is_busy(), |group| {
        lan = more::lan(group, cx, account);
        to_networks = group.link(networks::summary(cx, account).row()).clicked();
    });
    others.change(ui, cx, "lan", lan);
    parts::gap(ui);
    others.exit_auto(ui, cx, account);
    parts::gap(ui);
    form.password_ui(ui, cx, account);
    if screen.shows(ui, cx, Feature::WebDav) {
        parts::gap(ui);
        screen.drive_guards.of(cx, account).ui(ui, cx, account);
    }
    if to_networks {
        screen.show("networks");
    }
}
