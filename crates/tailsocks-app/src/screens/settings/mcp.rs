//! The page "AI agents (MCP)". The category is always in the list and in the
//! search. While its experiment is off (and no token is in use), the page is
//! one line that says so and the switch of the experiment, the same one as on
//! the page of the experimental features. Nothing of the tokens is asked.

use eframe::egui::Ui;

use super::Screen;
use super::rows::{self, Words};
use crate::experimental::{self, Feature};
use crate::ui::Cx;

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx) {
    if screen.shows(ui, cx, Feature::Agents) {
        return screen.agents.ui(ui, cx);
    }
    off(ui, cx, Feature::Agents, ("exp-agents", "exp-agents-hint", "agents-experimental"));
}

/// What the page of an experimental feature is while that is off: one line
/// that says so, and the switch of the experiment, the same one as on the page
/// of the experimental features. `texts` are the messages of the title of the
/// switch, of its hint and of the line.
pub fn off(ui: &mut Ui, cx: &Cx, feature: Feature, (title, hint, line): (&str, &str, &str)) {
    let mut on = None;
    rows::group(ui, cx, "", false, |group| {
        let words = Words::new(cx, title, &[hint]).line(cx.t(line));
        on = rows::switch(group, &words, Some(false));
    });
    if on == Some(true) {
        experimental::turn_on(ui.ctx(), feature);
        ui.ctx().request_repaint();
    }
}
