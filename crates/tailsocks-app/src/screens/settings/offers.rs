//! What this computer offers to the other devices of the tailnet.

use eframe::egui::Ui;
use tailsocks_backend::Account;

use super::Screen;
use crate::ui::Cx;

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx, account: &Account) {
    screen.offers.ui(ui, cx, account);
}
