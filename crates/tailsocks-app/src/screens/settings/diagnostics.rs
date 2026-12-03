//! The way to the diagnostics page, and what only helps to look for errors.

use eframe::egui::Ui;
use tailsocks_backend::Account;

use super::Screen;
use super::rows::{self, Words};
use crate::design::{Icon, parts};
use crate::experimental::Feature;
use crate::ui::{Cx, Page};

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx, account: &Account) {
    let words = Words::new(cx, "settings-diagnostics-open", &[]);
    let open = rows::group(ui, cx, "", false, |group| group.link(words.row().icon(Icon::Diagnostics)).clicked());
    parts::gap(ui);
    screen.more.of(cx, account).restarts(ui, cx, account);
    if screen.shows(ui, cx, Feature::ExtraArgs) {
        parts::gap(ui);
        screen.extra_args.ui(ui, cx, account);
    }
    if open {
        *cx.page = Page::Diagnostics;
    }
}
