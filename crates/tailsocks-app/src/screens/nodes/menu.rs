//! The buttons of the bar above the lists of devices and exit nodes that open
//! a menu: the filter, with the kinds of devices, their counts and the order,
//! and the rows that such menus are made of.

use eframe::egui::{CornerRadius, Popup, Rect, Role, Sense, TextStyle, Ui, Vec2, WidgetInfo, pos2, vec2};

use super::{Filter, Found, Kind, Sort};
use crate::design::{Icon, Tokens, motion, parts};
use crate::ui::Cx;

/// How wide the menus are.
pub const MENU: f32 = 220.0;
const ICON: f32 = 16.0;
/// The space of a check mark, also in the rows that have none next to them.
const CHECK: f32 = 24.0;
const PAD: f32 = 8.0;

/// What a screen reader hears for a kind: the same as the tabs said.
pub fn heard(title: &str, count: usize) -> String {
    format!("{title}, {count}")
}

/// One row of a menu.
pub struct MenuRow<'a> {
    pub title: &'a str,
    /// Weak, at the right.
    pub right: Option<String>,
    /// What a screen reader hears.
    pub name: String,
    /// `None`: there is no check mark in this menu.
    pub check: Option<bool>,
    pub enabled: bool,
}

impl<'a> MenuRow<'a> {
    pub fn new(title: &'a str) -> MenuRow<'a> {
        MenuRow { title, right: None, name: title.to_owned(), check: None, enabled: true }
    }
}

/// A row of a menu. Says if it was clicked; the menu stays open then, so the
/// caller closes it.
pub fn menu_row(ui: &mut Ui, t: &Tokens, row: &MenuRow) -> bool {
    let height = t.control.max(26.0);
    let sense = if row.enabled { Sense::click() } else { Sense::hover() };
    let (rect, response) = ui.allocate_exact_size(vec2(ui.available_width(), height), sense);
    let enabled = row.enabled && ui.is_enabled();
    response.widget_info(|| WidgetInfo::labeled(Role::MenuItem, enabled, &row.name));
    if let Some(on) = row.check {
        ui.ctx().accesskit_node_builder(response.id, |node| node.set_selected(on));
    }
    let painter = ui.painter();
    let hover = motion::hover(ui.ctx(), response.id, enabled && (response.hovered() || response.has_focus()));
    if hover > 0.0 {
        painter.rect_filled(rect, CornerRadius::same(t.radius), t.text.gamma_multiply(0.08 * hover));
    }
    let color = if enabled { t.text } else { t.weak.gamma_multiply(0.6) };
    let mut left = rect.left() + PAD;
    if let Some(on) = row.check {
        if on {
            let place = Rect::from_center_size(pos2(left + ICON / 2.0, rect.center().y), Vec2::splat(ICON));
            Icon::Check.paint(painter, place, t.text);
        }
        left += CHECK;
    }
    let font = TextStyle::Body.resolve(ui.style());
    let mut right = rect.right() - PAD;
    if let Some(text) = &row.right {
        let small = TextStyle::Small.resolve(ui.style());
        let at = pos2(right, rect.center().y);
        let galley = painter.layout_no_wrap(text.clone(), small, t.weak);
        right -= galley.size().x + PAD;
        painter.galley(pos2(at.x - galley.size().x, at.y - galley.size().y / 2.0), galley, t.weak);
    }
    let galley = painter.layout(row.title.to_owned(), font, color, (right - left).max(24.0));
    painter.galley(pos2(left, rect.center().y - galley.size().y / 2.0), galley, color);
    if response.has_focus() {
        parts::focus_ring(painter, t, rect, t.radius);
    }
    enabled && response.clicked()
}

/// The name of the chosen kind, if the button should say it: not for the one
/// that shows everything.
fn chosen_title(cx: &Cx, found: &Found) -> Option<String> {
    let listed = found.kinds.iter().any(|(kind, _)| *kind == found.kind);
    (listed && found.kind != Kind::All).then(|| cx.t(found.kind.title()))
}

/// The button of the filter: an icon, and the name of the chosen kind unless
/// it is "All". It opens the menu of the kinds, with their counts, and, if
/// `with_sort`, the order below them. Kinds without devices are not in it.
pub fn filter_button(ui: &mut Ui, t: &Tokens, cx: &Cx, found: &Found, filter: &mut Filter, with_sort: bool) {
    let title = chosen_title(cx, found);
    let name = cx.t("devices-filter");
    let side = t.control.max(24.0);
    let font = TextStyle::Body.resolve(ui.style());
    let galley = title.as_ref().map(|title| ui.painter().layout_no_wrap(title.clone(), font, t.text));
    let wide = galley.as_ref().map_or(0.0, |galley| galley.size().x + PAD);
    let (id, rect) = ui.allocate_space(vec2(side + wide, side));
    let response = ui.interact(rect, id, Sense::click());
    response.widget_info(|| WidgetInfo::labeled(Role::Button, ui.is_enabled(), &name));
    if let Some(title) = &title {
        ui.ctx().accesskit_node_builder(id, |node| node.set_value(title.clone()));
    }
    let painter = ui.painter();
    let open = Popup::is_id_open(ui.ctx(), Popup::default_response_id(&response));
    let hover = motion::hover(ui.ctx(), id, response.hovered() || open);
    if hover > 0.0 {
        painter.rect_filled(rect, CornerRadius::same(t.radius), t.text.gamma_multiply(0.08 * hover));
    }
    let icon = Rect::from_center_size(pos2(rect.left() + side / 2.0, rect.center().y), Vec2::splat(ICON));
    Icon::Filter.paint(painter, icon, t.text);
    if let Some(galley) = galley {
        let at = pos2(rect.left() + side - 2.0, rect.center().y - galley.size().y / 2.0);
        painter.galley(at, galley, t.text);
    }
    if response.has_focus() {
        parts::focus_ring(painter, t, rect, t.radius);
    }
    let response = response.on_hover_text(&name);
    Popup::menu(&response).show(|ui| menu(ui, t, cx, found, filter, with_sort));
}

fn menu(ui: &mut Ui, t: &Tokens, cx: &Cx, found: &Found, filter: &mut Filter, with_sort: bool) {
    ui.set_width(MENU);
    for (kind, count) in &found.kinds {
        let title = cx.t(kind.title());
        let row = MenuRow {
            right: Some(count.to_string()),
            name: heard(&title, *count),
            check: Some(*kind == found.kind),
            ..MenuRow::new(&title)
        };
        if menu_row(ui, t, &row) {
            filter.kind = *kind;
            ui.close();
        }
    }
    if !with_sort {
        return;
    }
    if !found.kinds.is_empty() {
        ui.separator();
    }
    for sort in [Sort::State, Sort::Name] {
        let title = cx.t(match sort {
            Sort::State => "devices-sort-state",
            Sort::Name => "devices-sort-name",
        });
        let row = MenuRow { check: Some(filter.sort == sort), ..MenuRow::new(&title) };
        if menu_row(ui, t, &row) {
            filter.sort = sort;
            ui.close();
        }
    }
}

/// The menu behind the button with the dots: `rows` are drawn in it, and the
/// number of the one that was clicked comes back.
pub fn more_button(ui: &mut Ui, t: &Tokens, name: &str, rows: &[MenuRow]) -> Option<usize> {
    let button = parts::icon_button(ui, t, Icon::More, name, true);
    let mut clicked = None;
    Popup::menu(&button).show(|ui| {
        ui.set_width(MENU);
        for (n, row) in rows.iter().enumerate() {
            if menu_row(ui, t, row) {
                clicked = Some(n);
                ui.close();
            }
        }
    });
    clicked
}
