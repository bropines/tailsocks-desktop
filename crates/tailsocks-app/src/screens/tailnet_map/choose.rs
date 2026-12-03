//! The search and the list of more filters above the tailnet map. Only what
//! some device has can be chosen, and what is chosen can always be taken back.

use eframe::egui::{Popup, PopupCloseBehavior, TextEdit, Ui};

use super::filter::{Filter, Options, Os, PATHS, SYSTEMS, toggle};
use crate::design::{Tokens, parts};
use crate::ui::Cx;

/// What is known now. A filter that would do nothing is not offered.
#[derive(Clone, Copy)]
pub struct Known {
    pub ways: bool,
    pub speeds: bool,
    /// Some device is a subnet router.
    pub routers: bool,
}

pub fn search(ui: &mut Ui, cx: &Cx, filter: &mut Filter) {
    let name = cx.t("tmap-search");
    let field = TextEdit::singleline(&mut filter.query).hint_text(&name);
    ui.add(field.desired_width(160.0)).accessible_name(name);
}

fn choice(ui: &mut Ui, t: &Tokens, on: bool, text: &str) -> bool {
    let mut checked = on;
    ui.add(parts::checkbox(t, &mut checked, text)).clicked()
}

/// The button that opens the list. It says how many are chosen.
pub fn more(ui: &mut Ui, t: &Tokens, cx: &Cx, filter: &mut Filter, options: &Options, known: Known) {
    let text = match filter.more() {
        0 => cx.t("tmap-more"),
        count => cx.i18n.tf("tmap-more-count", &[("count", count.into())]),
    };
    let button = ui.add(parts::button(t, &text, false));
    let popup = Popup::menu(&button).close_behavior(PopupCloseBehavior::CloseOnClickOutside);
    popup.show(|ui| {
        let height = (ui.ctx().content_rect().height() - 120.0).max(120.0);
        let area = eframe::egui::ScrollArea::vertical().max_height(height);
        area.show(ui, |ui| list(ui, t, cx, filter, options, known));
    });
}

fn list(ui: &mut Ui, t: &Tokens, cx: &Cx, filter: &mut Filter, options: &Options, known: Known) {
    if (known.speeds || filter.busy) && choice(ui, t, filter.busy, &cx.t("tmap-busy")) {
        filter.busy = !filter.busy;
    }
    if known.ways || !filter.paths.is_empty() {
        parts::title(ui, t, &cx.t("tmap-more-path"));
        for (path, title) in PATHS {
            if choice(ui, t, filter.paths.contains(&path), &cx.t(title)) {
                toggle(&mut filter.paths, path);
            }
        }
    }
    let systems: Vec<_> =
        SYSTEMS.iter().filter(|(os, _)| options.systems.contains(os) || filter.systems.contains(os)).collect();
    if systems.len() > 1 || !filter.systems.is_empty() {
        parts::title(ui, t, &cx.t("tmap-group-system"));
        for (os, name) in systems {
            let name = if *os == Os::Other { cx.t(name) } else { (*name).to_owned() };
            if choice(ui, t, filter.systems.contains(os), &name) {
                toggle(&mut filter.systems, *os);
            }
        }
    }
    let exits = options.exits || filter.exits;
    let routers = known.routers || filter.routers;
    if exits || routers {
        parts::title(ui, t, &cx.t("tmap-group-role"));
    }
    if exits && choice(ui, t, filter.exits, &cx.t("tmap-role-exits")) {
        filter.exits = !filter.exits;
    }
    if routers && choice(ui, t, filter.routers, &cx.t("tmap-role-routers")) {
        filter.routers = !filter.routers;
    }
}
