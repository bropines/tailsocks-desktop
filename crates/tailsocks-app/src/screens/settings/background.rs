//! What the app does while its window is closed.

use eframe::egui::Ui;

use super::Screen;
use crate::design::parts;
use crate::ui::Cx;

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx) {
    screen.general.login_ui(ui, cx);
    parts::gap(ui);
    screen.general.notifications_ui(ui, cx);
}
