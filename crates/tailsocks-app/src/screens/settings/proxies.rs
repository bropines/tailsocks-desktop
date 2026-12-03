//! The proxies of an account on this computer: their ports, and what the
//! local network and the tailnet reach.

use eframe::egui::Ui;
use tailsocks_backend::Account;

use super::super::reach;
use super::Screen;
use crate::design::parts;
use crate::ui::Cx;

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx, account: &Account) {
    reach::show(ui, cx, account);
    screen.http_proxy.ui(ui, cx, account);
    parts::gap(ui);
    screen.ports.entry(account.id.clone()).or_default().ui(ui, cx, account);
    parts::gap(ui);
    screen.lan.ui(ui, cx, account);
    let more = screen.more.of(cx, account);
    more.open_ui(ui, cx, account);
    parts::gap(ui);
    more.others_ui(ui, cx, account);
}
