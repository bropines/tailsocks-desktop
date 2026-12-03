//! The check for new versions, stopping everything before the program's files
//! are replaced, and what this version is.

use eframe::egui::Ui;

use super::super::updates;
use super::Screen;
use crate::design::parts;
use crate::ui::Cx;

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx) {
    updates::ui(ui, cx, &screen.general.general);
    parts::gap(ui);
    screen.stop_all.ui(ui, cx);
    parts::gap(ui);
    screen.general.about_ui(ui, cx);
}
