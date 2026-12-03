//! How an account reaches its control server in a network that gets in the
//! way: a proxy, saved proxies, and the port.

use eframe::egui::Ui;
use tailsocks_backend::Account;

use super::Screen;
use crate::design::look::Os;
use crate::design::parts;
use crate::experimental::Feature;
use crate::ui::Cx;

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx, account: &Account) {
    screen.control.entry(account.id.clone()).or_default().proxy_ui(ui, cx, account);
    parts::gap(ui);
    if Os::THIS == Os::Windows {
        screen.control.entry(account.id.clone()).or_default().system_ui(ui, cx, account);
        parts::gap(ui);
    }
    if screen.shows(ui, cx, Feature::ByeDpi) {
        screen.byedpi.entry(account.id.clone()).or_default().ui(ui, cx, account);
        parts::gap(ui);
    }
    screen.more.of(cx, account).port(ui, cx, account);
    parts::gap(ui);
    screen.netmap_cache.ui(ui, cx, account);
}
