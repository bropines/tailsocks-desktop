//! The bars of the browser: the way here, the tools, and what can be done
//! with the chosen entries.

use eframe::egui::{Key, KeyboardShortcut, Label, Modifiers, RichText, Stroke, StrokeKind, Ui};

use super::super::super::super::page;
use super::super::Click;
use super::select::Selection;
use super::sort::{ALL, Sort};
use super::{Look, Moving, nav};
use crate::design::{Tokens, parts};
use crate::system::Pick;
use crate::ui::Cx;

/// A name on a button is not longer.
const SHORT: usize = 24;

/// The way here: each folder above is a button and a place to drop on, and
/// the buttons to ask again and to go up. Returns a click, or where something
/// was dropped.
pub(super) fn way(
    ui: &mut Ui,
    cx: &Cx,
    t: &Tokens,
    path: &[String],
    connected: bool,
) -> (Option<Click>, Option<(Vec<String>, Moving)>) {
    let (again, up) = (cx.t("drive-refresh"), cx.t("drive-up"));
    let (mut click, mut dropped) = (None, None);
    let buttons = |ui: &mut Ui| {
        if ui.add_enabled(connected, parts::button(t, &again, false)).clicked() {
            click = Some(Click::Again);
        }
        if let Some((_, above)) = path.split_last()
            && ui.add_enabled(connected, parts::button(t, &up, false)).clicked()
        {
            click = Some(Click::Open(above.to_vec()));
        }
    };
    let mut went = None;
    page::row(ui, buttons, |ui| {
        ui.horizontal_wrapped(|ui| {
            for (n, crumb) in nav::crumbs(path).into_iter().enumerate() {
                if n > 0 {
                    ui.add(Label::new(RichText::new("›").color(t.weak)).selectable(false));
                }
                let full = crumb.last().cloned().unwrap_or_else(|| cx.t("drive-devices"));
                let text = nav::short(&full, SHORT);
                let response = if n == path.len() {
                    ui.add(Label::new(RichText::new(text).strong().color(t.text)).selectable(false))
                } else {
                    ui.add_enabled(connected, parts::button(t, &text, false))
                };
                let response = response.accessible_name(full);
                if crumb.len() >= 2 {
                    if response.dnd_hover_payload::<Moving>().is_some() {
                        let stroke = Stroke::new(2.0, t.accent);
                        ui.painter().rect_stroke(response.rect, t.radius, stroke, StrokeKind::Outside);
                    }
                    if let Some(moving) = response.dnd_release_payload::<Moving>() {
                        dropped = Some((crumb.clone(), (*moving).clone()));
                    }
                }
                if n < path.len() && response.clicked() {
                    went = Some(crumb);
                }
            }
        });
    });
    (click.or(went.map(Click::Open)), dropped)
}

pub(super) enum Tool {
    Look(Look),
    Sort(Sort),
    Upload(Pick),
    NewFolder,
}

pub(super) fn tools(
    ui: &mut Ui,
    cx: &Cx,
    t: &Tokens,
    (look, sort): (Look, Sort),
    in_share: bool,
    can: bool,
) -> Option<Tool> {
    let mut tool = None;
    ui.horizontal_wrapped(|ui| {
        if in_share {
            for (id, what) in [
                ("dbrowse-upload-files", Tool::Upload(Pick::Files)),
                ("dbrowse-upload-folder", Tool::Upload(Pick::Folder)),
                ("dbrowse-new-folder-button", Tool::NewFolder),
            ] {
                if ui.add_enabled(can, parts::button(t, &cx.t(id), false)).clicked() {
                    tool = Some(what);
                }
            }
        }
        let looks = [(Look::List, cx.t("dbrowse-list")), (Look::Grid, cx.t("dbrowse-grid"))];
        if let Some(chosen) = parts::segments(ui, t, look, &looks) {
            tool = Some(Tool::Look(chosen));
        }
        let text = |sort: Sort| ALL.iter().find(|(s, _)| *s == sort).map_or(String::new(), |(_, id)| cx.t(id));
        let current = text(sort);
        let combo = parts::combo(t, "drive sort", 150.0).selected_text(current.as_str());
        let shown = combo.show_ui(ui, |ui| {
            for (one, id) in ALL {
                if ui.selectable_label(one == sort, cx.t(id)).clicked() {
                    tool = Some(Tool::Sort(one));
                }
            }
        });
        shown.response.accessible_name(format!("{}: {current}", cx.t("dbrowse-sort")));
        parts::info(ui, t, cx.i18n, &cx.t("dbrowse-sort"), &cx.t("dbrowse-sort-info"));
    });
    tool
}

pub(super) enum Chosen {
    All,
    Clear,
    Preview(String),
    Rename(String),
    Delete,
    Download,
}

/// Above the entries of a share.
pub(super) fn chosen(ui: &mut Ui, cx: &Cx, t: &Tokens, select: &Selection, many: bool, can: bool) -> Option<Chosen> {
    let mut chosen = None;
    parts::gap(ui);
    ui.horizontal_wrapped(|ui| {
        let mut button = |ui: &mut Ui, text: &str, enabled: bool, primary: bool, what: Chosen| {
            if ui.add_enabled(enabled, parts::button(t, text, primary)).clicked() {
                chosen = Some(what);
            }
        };
        button(ui, &cx.t("dbrowse-select-all"), true, false, Chosen::All);
        if select.is_empty() {
            parts::info(ui, t, cx.i18n, &cx.t("xfer-choose"), &cx.t("dbrowse-select-info"));
            return;
        }
        let count = select.len();
        ui.add(Label::new(cx.i18n.tf("dbrowse-selected", &[("count", count.into())])).selectable(false));
        if let Some((name, folder)) = select.single() {
            if !folder {
                button(ui, &cx.t("dbrowse-preview"), true, false, Chosen::Preview(name.to_owned()));
            }
            button(ui, &cx.t("dbrowse-rename-button"), can, false, Chosen::Rename(name.to_owned()));
        }
        if many {
            let text = cx.i18n.tf("xfer-download-chosen", &[("count", count.into())]);
            button(ui, &text, can, true, Chosen::Download);
        }
        button(ui, &cx.t("dbrowse-delete-button"), can, false, Chosen::Delete);
        button(ui, &cx.t("dbrowse-clear"), true, false, Chosen::Clear);
    });
    chosen
}

/// Ctrl+A or Cmd+A, while no text field has the keys.
pub(super) fn select_all_pressed(ui: &Ui) -> bool {
    let all = KeyboardShortcut::new(Modifiers::COMMAND, Key::A);
    !ui.ctx().egui_wants_keyboard_input() && ui.input_mut(|i| i.consume_shortcut(&all))
}
