//! The DNS of the tailnet, and the servers for when it cannot help.

use eframe::egui::Ui;
use tailsocks_backend::Account;

use super::{Screen, dns_bridge, dns_filter};
use crate::design::parts;
use crate::ui::Cx;

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx, account: &Account) {
    screen.more.of(cx, account).dns(ui, cx, account);
    parts::gap(ui);
    screen.control.entry(account.id.clone()).or_default().dns_ui(ui, cx, account);
    parts::gap(ui);
    dns_filter::ui(ui, cx, account);
    parts::gap(ui);
    dns_bridge::ui(&mut screen.dns_bridge, ui, cx, account);
}
