//! The entries of one page, as a list or as a grid. A click chooses (with Ctrl,
//! Cmd or Shift as in a file manager), a double click opens a folder or shows
//! a file, and entries of a share can be dragged onto its folders.

use eframe::egui::text::{LayoutJob, TextFormat};
use eframe::egui::{
    Area, CornerRadius, DragAndDrop, FontId, Id, Order, Rect, Response, Role, Sense, Shape, Stroke, StrokeKind,
    TextStyle, Ui, WidgetInfo, pos2, vec2,
};
use tailsocks_backend::protocol::{DriveAfter, DriveDownload, DriveEntry, DriveList};

use super::super::super::super::page;
use super::super::super::{name, now};
use super::super::{Place, details, inside, skipped, small};
use super::Moving;
use super::select::{How, Selection};
use crate::design::{Icon, Tokens, parts};
use crate::ui::Cx;

/// Of a tile of the grid.
const TILE: eframe::egui::Vec2 = vec2(120.0, 100.0);

pub(super) struct Drawn<'a> {
    pub place: &'a Place,
    pub list: &'a DriveList,
    pub downloads: &'a [DriveDownload],
    /// In their order.
    pub entries: &'a [&'a DriveEntry],
    /// Calls can be sent.
    pub can: bool,
    pub in_share: bool,
}

/// What the user did.
#[derive(Debug, PartialEq)]
pub(super) enum Did {
    /// The entry with this number in the order.
    Click(usize, How),
    Toggle(usize),
    Open(Vec<String>),
    Download(Vec<String>),
    Preview(Vec<String>),
    /// Into this folder.
    Drop(Vec<String>, Moving),
    Page(Option<DriveAfter>),
}

pub(super) fn list(ui: &mut Ui, cx: &Cx, t: &Tokens, d: &Drawn, select: &Selection) -> Option<Did> {
    let mut did = None;
    if d.entries.is_empty() {
        parts::empty_state(ui, t, Icon::Info, &cx.t("drive-no-more"), "", None);
        return pages(ui, cx, t, d);
    }
    let (open, load, now) = (cx.t("drive-open"), cx.t("drive-download"), now());
    parts::gap(ui);
    parts::card(ui, t, |ui| {
        for (n, entry) in d.entries.iter().enumerate() {
            if n > 0 {
                ui.separator();
            }
            let selected = d.in_share && select.has(&entry.name);
            let background = ui.painter().add(Shape::Noop);
            let mut pressed = None;
            let mut area = Rect::NOTHING;
            ui.push_id(n, |ui| {
                let right = |ui: &mut Ui| {
                    let text = if entry.folder { &open } else { &load };
                    // A file is only in a share.
                    let can = d.can && (entry.folder || d.in_share);
                    let response = ui.add_enabled(can, parts::button(t, text, false));
                    if response.accessible_name(format!("{text}: {}", entry.name)).clicked() {
                        let path = inside(&d.place.path, &entry.name);
                        pressed = Some(if entry.folder { Did::Open(path) } else { Did::Download(path) });
                    }
                    if d.in_share {
                        let mut on = selected;
                        let name = cx.i18n.tf("xfer-choose-one", &[("name", entry.name.as_str().into())]);
                        if ui.add(parts::checkbox(t, &mut on, "")).accessible_name(name).changed() {
                            pressed = Some(Did::Toggle(n));
                        }
                    }
                };
                let left = |ui: &mut Ui| {
                    name(ui, t, &entry.name);
                    small(ui, t, &details(cx.i18n, entry, &d.place.path, d.downloads, now));
                    area = ui.min_rect();
                };
                page::row(ui, right, left);
                let response = ui.interact(area, ui.make_persistent_id("entry"), Sense::click_and_drag());
                let found = react(ui, d, select, (n, entry), &response);
                let look = paint(t, area.expand(2.0), selected, found.hovered);
                ui.painter().set(background, look);
                did = did.take().or(pressed.take()).or(found.did);
            });
        }
    });
    dragged(ui, cx, t);
    did.or(pages(ui, cx, t, d))
}

pub(super) fn grid(ui: &mut Ui, cx: &Cx, t: &Tokens, d: &Drawn, select: &Selection) -> Option<Did> {
    let mut did = None;
    if d.entries.is_empty() {
        parts::empty_state(ui, t, Icon::Info, &cx.t("drive-no-more"), "", None);
        return pages(ui, cx, t, d);
    }
    let now = now();
    parts::gap(ui);
    ui.horizontal_wrapped(|ui| {
        ui.spacing_mut().item_spacing = vec2(8.0, 8.0);
        for (n, entry) in d.entries.iter().enumerate() {
            let selected = d.in_share && select.has(&entry.name);
            let (rect, response) = ui.allocate_exact_size(TILE, Sense::click_and_drag());
            let response = response.on_hover_text(&entry.name);
            let found = react(ui, d, select, (n, entry), &response);
            ui.painter().add(paint(t, rect, selected, found.hovered));
            let painter = ui.painter();
            let icon = Rect::from_center_size(pos2(rect.center().x, rect.top() + 26.0), vec2(36.0, 36.0));
            if entry.folder {
                folder(painter, icon, t.icon);
            } else {
                Icon::File.paint(painter, icon, t.icon);
            }
            let width = rect.width() - 10.0;
            let font = TextStyle::Body.resolve(ui.style());
            let named = text(painter, &entry.name, font.clone(), t.text, width, 2);
            let top = rect.top() + 48.0;
            painter.galley(pos2(rect.center().x - named.size().x / 2.0, top), named.clone(), t.text);
            let line = details(cx.i18n, entry, &d.place.path, d.downloads, now);
            let small = FontId::new(font.size * 0.8, font.family);
            let line = text(painter, &line, small, t.weak, width, 1);
            let below = top + named.size().y + 2.0;
            if below + line.size().y <= rect.bottom() {
                painter.galley(pos2(rect.center().x - line.size().x / 2.0, below), line, t.weak);
            }
            did = did.take().or(found.did);
        }
    });
    dragged(ui, cx, t);
    did.or(pages(ui, cx, t, d))
}

struct Found {
    did: Option<Did>,
    /// Something is held over this folder.
    hovered: bool,
}

/// What a click, a double click, a drag or a drop on an entry does.
fn react(ui: &Ui, d: &Drawn, select: &Selection, (n, entry): (usize, &DriveEntry), response: &Response) -> Found {
    let path = inside(&d.place.path, &entry.name);
    let selected = d.in_share && select.has(&entry.name);
    response.widget_info(|| WidgetInfo::selected(Role::ListBoxOption, true, selected, &entry.name));
    let target = entry.folder && d.in_share;
    let hovered = target && response.dnd_hover_payload::<Moving>().is_some();
    if d.in_share && d.can && response.drag_started() {
        let all = if selected { select.every() } else { vec![path.clone()] };
        DragAndDrop::set_payload(ui.ctx(), Moving(all));
    }
    let did = if let Some(moving) = response.dnd_release_payload::<Moving>().filter(|_| target) {
        Some(Did::Drop(path, (*moving).clone()))
    } else if response.double_clicked() {
        match entry.folder {
            true => Some(Did::Open(path)),
            false => d.in_share.then_some(Did::Preview(path)),
        }
    } else if response.clicked() && d.in_share {
        Some(Did::Click(n, How::of(ui.input(|i| i.modifiers))))
    } else if response.clicked() && entry.folder && d.can {
        Some(Did::Open(path)) // devices and shares cannot be chosen
    } else {
        None
    };
    Found { did, hovered }
}

fn paint(t: &Tokens, rect: Rect, selected: bool, hovered: bool) -> Shape {
    let round = CornerRadius::same(t.radius);
    let fill = if selected { t.selected.gamma_multiply(0.35) } else { eframe::egui::Color32::TRANSPARENT };
    let stroke = if hovered { Stroke::new(2.0, t.accent) } else { Stroke::NONE };
    Shape::Rect(eframe::egui::epaint::RectShape::new(rect, round, fill, stroke, StrokeKind::Inside))
}

/// A simple folder: a tab and its body.
fn folder(painter: &eframe::egui::Painter, rect: Rect, color: eframe::egui::Color32) {
    let stroke = Stroke::new(1.5, color);
    let body =
        Rect::from_min_max(pos2(rect.left(), rect.top() + rect.height() * 0.25), rect.max).shrink2(vec2(2.0, 4.0));
    let tab = Rect::from_min_size(pos2(body.left(), body.top() - 5.0), vec2(body.width() * 0.4, 6.0));
    painter.rect_stroke(tab, 2.0, stroke, StrokeKind::Inside);
    painter.rect_stroke(body, 3.0, stroke, StrokeKind::Inside);
}

/// At most `rows` rows, cut anywhere: names from other devices may be long.
fn text(
    painter: &eframe::egui::Painter,
    text: &str,
    font: FontId,
    color: eframe::egui::Color32,
    width: f32,
    rows: usize,
) -> std::sync::Arc<eframe::egui::Galley> {
    let clean = text.replace(|c: char| c.is_control(), " ");
    let mut job = LayoutJob::single_section(clean, TextFormat::simple(font, color));
    (job.wrap.max_width, job.wrap.max_rows, job.wrap.break_anywhere) = (width, rows, true);
    painter.layout_job(job)
}

/// What is dragged, next to the pointer.
fn dragged(ui: &Ui, cx: &Cx, t: &Tokens) {
    let Some(moving) = DragAndDrop::payload::<Moving>(ui.ctx()) else { return };
    let Some(at) = ui.ctx().pointer_latest_pos() else { return };
    let text = cx.i18n.tf("dbrowse-moving", &[("count", moving.0.len().into())]);
    Area::new(Id::unique("drive moving")).order(Order::Tooltip).fixed_pos(at + vec2(14.0, 10.0)).show(ui.ctx(), |ui| {
        parts::card(ui, t, |ui| ui.label(text));
    });
}

/// The pages before and after this one.
fn pages(ui: &mut Ui, cx: &Cx, t: &Tokens, d: &Drawn) -> Option<Did> {
    skipped(ui, cx, t, d.list);
    let last = d.list.entries.last().filter(|_| d.list.more);
    let mut did = None;
    if d.place.after.is_some() || last.is_some() {
        parts::gap(ui);
        ui.horizontal_wrapped(|ui| {
            if d.place.after.is_some() && ui.add(parts::button(t, &cx.t("drive-first"), false)).clicked() {
                did = Some(Did::Page(None));
            }
            if let Some(last) = last
                && ui.add(parts::button(t, &cx.t("drive-next"), false)).clicked()
            {
                did = Some(Did::Page(Some(DriveAfter { name: last.name.clone(), folder: last.folder })));
            }
        });
    }
    did
}
