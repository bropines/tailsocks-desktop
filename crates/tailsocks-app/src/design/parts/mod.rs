//! The parts that the pages are made of. `docs/design/PARTS.md` says which one
//! is for what. Here are the simple ones, and each other kind has its own file.
//!
//! Texts from the tailnet are only drawn as texts. Each part without a visible
//! text has a name for a screen reader and for its tooltip.

use std::sync::Arc;

use eframe::egui::class::{ClassName, HasClasses};
use eframe::egui::text::LayoutJob;
use eframe::egui::{
    Align, Button, Color32, CornerRadius, Frame, Galley, Label, Layout, Margin, Painter, Rect, Response, RichText,
    Role, Sense, Spinner, Stroke, StrokeKind, TextStyle, Ui, UiBuilder, Vec2, Widget, WidgetInfo, pos2, vec2,
};

use super::{Icon, Tokens, Tone, fonts, motion, navigation, widgets};
use crate::i18n::I18n;

mod alert;
mod category;
mod choice;
mod dialog;
mod empty;
mod expander;
mod info;
mod infobar;
mod mark;
mod power;
mod rows;
mod search;
mod tabs;
#[cfg(test)]
pub mod testing;
mod tile;

pub use alert::{Alert, alert};
pub use category::{Category, categories, sub_header};
pub use choice::{checkbox, combo, radio, radios, segments};
#[cfg(test)]
pub(in crate::design) use choice::{mark_color as mark_color_for_test, sign_colors as sign_colors_for_test};
pub use dialog::{Dialog, Look, answers, choices};
pub use empty::empty_state;
pub use expander::expander;
pub use info::info;
#[allow(unused_imports)] // for the pages, which come next
pub use infobar::{Clicked as InfoBarClicked, InfoBar, infobar};
pub use mark::marked;
pub use power::{Power, power_button};
pub use rows::{Group, Row, setting_group};
#[allow(unused_imports)] // for the bars of the pages, which come next
pub use search::search_field;
pub use tabs::{Tab, tabs};
pub use tile::{Density, LaidTile, Tile};

/// Where they were before [`super::layout`].
#[allow(unused_imports)]
pub use super::layout::{NARROW, is_narrow};

/// Between two cards, or a card and the title of the next one.
const GAP: f32 = 12.0;

/// The size of the mark of a state.
const MARK: f32 = 16.0;
/// Between a mark and its text, and between an icon and its text.
const MARK_GAP: f32 = 6.0;
const ICON_GAP: f32 = 10.0;

/// The space between two parts of a page, whatever the layout itself adds.
pub fn gap(ui: &mut Ui) {
    ui.add_space((GAP - ui.spacing().item_spacing.y).max(0.0));
}

/// The title of a page, in its own bar. `right` draws from right to left. In a
/// narrow window it begins with the button for the navigation.
pub fn page_header(ui: &mut Ui, t: &Tokens, i18n: &I18n, title: &str, right: impl FnOnce(&mut Ui)) {
    bar(ui, t, title, |ui| navigation::menu_button(ui, t, i18n), right);
}

fn bar(ui: &mut Ui, t: &Tokens, title: &str, left: impl FnOnce(&mut Ui), right: impl FnOnce(&mut Ui)) {
    let narrow = is_narrow(ui.ctx());
    let size = vec2(ui.available_width(), t.bar(narrow));
    ui.allocate_ui_with_layout(size, Layout::left_to_right(Align::Center), |ui| {
        left(ui);
        // On Windows the actions are a CommandBar: buttons without a frame.
        let builder = UiBuilder::new().layout(Layout::right_to_left(Align::Center));
        ui.scope_builder(builder.with_class_if(COMMAND_BAR, t.is_fluent()), |ui| {
            right(ui);
            ui.with_layout(Layout::left_to_right(Align::Center), |ui| {
                let font = fonts::semibold(ui.style(), t.title(narrow));
                ui.add(Label::new(RichText::new(title).font(font).color(t.text)).truncate());
            });
        });
    });
}

/// At most this wide, and in the middle. Only the first start uses it, on
/// purpose; the pages use [`super::layout::page`] or [`super::layout::measure`].
pub fn column<R>(ui: &mut Ui, width: f32, content: impl FnOnce(&mut Ui) -> R) -> R {
    let mut rect = ui.available_rect_before_wrap();
    let spare = ((rect.width() - width) / 2.0).max(0.0);
    rect.min.x += spare;
    rect.max.x -= spare;
    ui.scope_builder(UiBuilder::new().max_rect(rect), content).inner
}

fn framed<R>(ui: &mut Ui, t: &Tokens, (fill, margin): (Color32, i8), content: impl FnOnce(&mut Ui) -> R) -> R {
    let frame = Frame::new().fill(fill).stroke(Stroke::new(1.0, t.stroke)).inner_margin(Margin::same(margin));
    let full_width = |ui: &mut Ui| {
        ui.set_width(ui.available_width());
        content(ui)
    };
    frame.corner_radius(CornerRadius::same(t.card_radius)).show(ui, full_width).inner
}

pub fn card<R>(ui: &mut Ui, t: &Tokens, content: impl FnOnce(&mut Ui) -> R) -> R {
    framed(ui, t, (t.card, 12), content)
}

/// The title of a part of a page, or of something on it. All of them look like
/// this, and all explanations like [`hint`].
pub fn title(ui: &mut Ui, t: &Tokens, text: &str) {
    sized_title(ui, t, text, TextStyle::Body.resolve(ui.style()).size);
}

/// The same in another size.
pub fn sized_title(ui: &mut Ui, t: &Tokens, text: &str, size: f32) {
    let font = fonts::semibold(ui.style(), size);
    let response = ui.add(Label::new(RichText::new(text).font(font).color(t.text)).wrap());
    mark::mark(ui, t, response.rect.expand(2.0), text);
}

fn message_fill(t: &Tokens, tone: Tone) -> Color32 {
    if t.is_fluent() && !matches!(tone, Tone::Plain | Tone::Unknown) {
        return t.fluent.bar(infobar::severity(tone)).fill;
    }
    match tone {
        Tone::Warn => t.warn_back,
        Tone::Bad => t.bad_back,
        _ => t.card,
    }
}

/// A message on the page: an InfoBar on Windows, a quiet box elsewhere. If
/// there can be several, use [`alert()`].
pub fn notice<R>(ui: &mut Ui, t: &Tokens, tone: Tone, title: &str, content: impl FnOnce(&mut Ui) -> R) -> R {
    if t.is_fluent() {
        let severity = infobar::severity(tone);
        return infobar::frame(ui, t, severity, |ui| {
            ui.horizontal_top(|ui| {
                infobar::badge(ui, t, severity);
                ui.add_space(14.0 - ui.spacing().item_spacing.x);
                ui.vertical(|ui| {
                    self::title(ui, t, title);
                    content(ui)
                })
                .inner
            })
            .inner
        });
    }
    framed(ui, t, (message_fill(t, tone), 12), |ui| {
        let inside = |ui: &mut Ui| {
            mark(ui, t, tone, 20.0);
            let words = |ui: &mut Ui| {
                self::title(ui, t, title);
                content(ui)
            };
            ui.vertical(words).inner
        };
        ui.horizontal_top(inside).inner
    })
}

/// A button with the mark of a state before its text, which stays on one row.
/// In a wrapping layout it goes to the next row as a whole.
pub fn status_button(ui: &mut Ui, t: &Tokens, tone: Tone, text: &str) -> Response {
    let (font, pad) = (TextStyle::Button.resolve(ui.style()), ui.spacing().button_padding.x);
    let mark = if tone == Tone::Plain { 0.0 } else { MARK + MARK_GAP };
    let most = (ui.max_rect().width() - 2.0 * pad - mark).max(24.0);
    let job = LayoutJob::simple_singleline(clean(text), font, t.text);
    let galley = lines(ui.painter(), job, most, 1);
    let size = vec2(2.0 * pad + mark + galley.size().x, t.control.max(galley.size().y + 4.0));
    let (rect, response) = ui.allocate_exact_size(size, Sense::click());
    response.widget_info(|| WidgetInfo::labeled(Role::Button, ui.is_enabled(), text));

    let painter = ui.painter();
    let (fill, edge) = match (t.is_fluent(), response.hovered()) {
        (true, true) => (t.fluent.control_hover, t.fluent.control_stroke),
        (true, false) => (t.fluent.control, t.fluent.control_stroke),
        (false, true) => (t.hover, t.stroke),
        (false, false) => (t.card, t.stroke),
    };
    let (round, line) = (CornerRadius::same(t.radius), Stroke::new(1.0, edge));
    painter.rect(rect, round, fill, line, StrokeKind::Inside);
    elevation(painter, t, rect, t.radius, false);
    let place = pos2(rect.left() + pad + MARK / 2.0, rect.center().y);
    paint_mark(painter, t, Rect::from_center_size(place, Vec2::splat(MARK)), tone);
    let cut = galley.elided;
    let left = rect.left() + pad + mark;
    painter.galley(pos2(left, rect.center().y - galley.size().y / 2.0), galley, t.text);
    if response.has_focus() {
        focus_ring(painter, t, rect, t.radius);
    }
    if cut { response.on_hover_text(text) } else { response }
}

pub fn hint(ui: &mut Ui, t: &Tokens, text: &str) {
    ui.add(Label::new(RichText::new(text).color(t.weak).small()).wrap());
}

/// The mark of a state, without its text.
fn mark(ui: &mut Ui, t: &Tokens, tone: Tone, size: f32) {
    let (_, rect) = ui.allocate_space(Vec2::splat(size));
    paint_mark(ui.painter(), t, rect, tone);
}

fn paint_mark(painter: &Painter, t: &Tokens, rect: Rect, tone: Tone) {
    let (color, center) = (t.tone(tone), rect.center());
    let icon = match tone {
        Tone::Plain => return,
        Tone::Good => {
            painter.circle_filled(center, 4.0, color);
            return;
        }
        Tone::Idle | Tone::Busy => {
            painter.circle_stroke(center, 3.5, Stroke::new(2.0, color));
            return;
        }
        Tone::Info => Icon::Info,
        Tone::Warn => Icon::Warning,
        Tone::Bad => Icon::Bad,
        Tone::Unknown => Icon::Unknown,
    };
    icon.paint(painter, rect, color);
}

/// A state: its mark and its text.
pub fn status(ui: &mut Ui, t: &Tokens, tone: Tone, text: &str) {
    let height = ui.text_style_height(&TextStyle::Body);
    ui.horizontal_top(|ui| {
        ui.spacing_mut().item_spacing.x = 6.0;
        if tone != Tone::Plain {
            mark(ui, t, tone, height);
        }
        ui.add(Label::new(RichText::new(text).color(t.text)).wrap());
    });
}

/// Something goes on. It always says what.
pub fn waiting(ui: &mut Ui, text: &str) {
    ui.horizontal_wrapped(|ui| {
        ui.add(Spinner::new().size(ui.text_style_height(&TextStyle::Body)));
        ui.add(Label::new(text).wrap());
    });
}

/// What marks an accent button for the style of the buttons, see
/// [`widgets`].
pub const ACCENT_CLASS: ClassName = ClassName::from_static("tailsocks::accent");

/// What marks the actions of a page header on Windows, where they are subtle
/// buttons: no frame until the pointer is on them.
pub const COMMAND_BAR: ClassName = ClassName::from_static("tailsocks::command-bar");

/// A button of the parts: egui's [`Button`], and on Windows the edge of a
/// control as WinUI draws it, see [`elevation`].
pub struct PartButton<'a> {
    button: Button<'a>,
    primary: bool,
}

impl<'a> PartButton<'a> {
    /// Any other button of egui that is a standard one.
    pub fn new(button: Button<'a>) -> Self {
        PartButton { button, primary: false }
    }

    /// A text that is too long ends with "…" instead of widening the button.
    pub fn truncate(mut self) -> Self {
        self.button = self.button.truncate();
        self
    }
}

impl Widget for PartButton<'_> {
    fn ui(self, ui: &mut Ui) -> Response {
        // A subtle button of a command bar has no frame to put an edge on.
        let enabled = ui.is_enabled() && !ui.stack().has_class(COMMAND_BAR.as_str());
        // The style of the button says the colour of its text in each state, which
        // the kit's one colour for all text would hide.
        let response = if widgets::tokens(ui.ctx()).is_some_and(|t| t.is_fluent()) {
            own_text_color(ui, |ui| self.button.ui(ui))
        } else {
            self.button.ui(ui)
        };
        if enabled && let Some(t) = widgets::tokens(ui.ctx()).filter(|t| t.is_fluent()) {
            elevation(ui.painter(), &t, response.rect, t.radius, self.primary);
        }
        response
    }
}

/// Draws with the text colour that the style of each widget gives. The kit sets
/// one colour for every plain text, which is only right on the page: on a fill
/// that is the accent or marks a choice it can be unreadable.
pub fn own_text_color<R>(ui: &mut Ui, draw: impl FnOnce(&mut Ui) -> R) -> R {
    let saved = ui.visuals_mut().override_text_color.take();
    let result = draw(ui);
    ui.visuals_mut().override_text_color = saved;
    result
}

/// An item of a list, which has the fill of a choice if it is the chosen one,
/// and the text that can be read on it.
pub fn selectable(ui: &mut Ui, _t: &Tokens, on: bool, text: &str) -> Response {
    own_text_color(ui, |ui| ui.selectable_label(on, text))
}

/// The button that is most likely wanted has the accent.
pub fn button<'a>(t: &Tokens, text: &'a str, primary: bool) -> PartButton<'a> {
    let button = match (primary, t.is_fluent()) {
        // The style gives it the fill and the text of each state.
        (true, true) => Button::new(text).with_class(ACCENT_CLASS),
        (true, false) => Button::new(RichText::new(text).color(t.on_accent)).fill(t.accent),
        (false, _) => Button::new(text),
    };
    PartButton { button, primary }
}

/// The two edge lines of a control of WinUI: where each is, and its colour.
/// The line round it is drawn by whoever draws the frame; this is the lighter
/// or darker edge over it, at the bottom, or in the dark theme at the top.
/// Plain data, so a test can check it.
pub fn elevation_edge(t: &Tokens, rect: Rect, radius: u8, accent: bool) -> Option<([eframe::egui::Pos2; 2], Color32)> {
    if !t.is_fluent() {
        return None;
    }
    let f = &t.fluent;
    // The accent button has its dark edge at the bottom in both themes. A
    // standard one has the lighter edge at the top in the dark theme and the
    // darker one at the bottom in the light theme.
    let (y, color) = match (accent, f.edge_on_top) {
        (true, _) => (rect.bottom() - 0.5, f.accent_edge),
        (false, true) => (rect.top() + 0.5, f.control_edge),
        (false, false) => (rect.bottom() - 0.5, f.control_edge),
    };
    let inset = f32::from(radius).min(rect.width() / 2.0);
    Some(([pos2(rect.left() + inset, y), pos2(rect.right() - inset, y)], color))
}

/// The edge of a standard button, a combo box or a status button on Windows,
/// or of an accent button, painted after the widget that has its line.
pub fn elevation(painter: &Painter, t: &Tokens, rect: Rect, radius: u8, accent: bool) {
    if let Some((points, color)) = elevation_edge(t, rect, radius, accent) {
        painter.line_segment(points, Stroke::new(1.0, color));
    }
}

pub fn icon_button(ui: &mut Ui, t: &Tokens, icon: Icon, name: &str, enabled: bool) -> Response {
    let (id, rect) = ui.allocate_space(Vec2::splat(t.control.max(24.0)));
    icon_button_at(ui, t, rect, id, (icon, name), enabled)
}

/// The same at a given place, for example on a tile.
pub fn icon_button_at(
    ui: &Ui,
    t: &Tokens,
    rect: Rect,
    id: eframe::egui::Id,
    (icon, name): (Icon, &str),
    enabled: bool,
) -> Response {
    let response = ui.interact(rect, id, if enabled { Sense::click() } else { Sense::hover() });
    response.widget_info(|| WidgetInfo::labeled(Role::Button, enabled && ui.is_enabled(), name));
    let painter = ui.painter();
    let hover = motion::hover(ui.ctx(), id, enabled && response.hovered());
    if hover > 0.0 {
        painter.rect_filled(rect, CornerRadius::same(t.radius), t.text.gamma_multiply(0.08 * hover));
    }
    let color = if enabled { t.text } else { t.weak.gamma_multiply(0.5) };
    icon.paint(painter, Rect::from_center_size(rect.center(), Vec2::splat(16.0)), color);
    if response.has_focus() {
        focus_ring(painter, t, rect, t.radius);
    }
    response.on_hover_text(name)
}

/// What has the focus. Everything without its own one gets this at the end of
/// the frame, see [`widgets`].
pub fn focus_ring(painter: &Painter, t: &Tokens, rect: Rect, radius: u8) {
    widgets::has_ring(painter);
    let ring = |grow: u8, width: f32, color: Color32| {
        let (rect, radius) = (rect.expand(f32::from(grow)), CornerRadius::same(radius.saturating_add(grow)));
        painter.rect_stroke(rect, radius, Stroke::new(width, color), StrokeKind::Outside);
    };
    match t.focus_inner {
        Some(inner) => {
            ring(0, 1.0, inner);
            ring(1, 2.0, t.focus);
        }
        None => ring(0, 2.5, t.focus),
    }
}

/// Text on at most this many rows. The name of a file or a device could have
/// characters that begin a new one.
pub fn lines(painter: &Painter, mut job: LayoutJob, width: f32, rows: usize) -> Arc<Galley> {
    job.wrap.max_width = width;
    job.wrap.max_rows = rows;
    job.wrap.break_anywhere = rows == 1;
    painter.layout_job(job)
}

fn clean(text: &str) -> String {
    text.replace(|c: char| c.is_control(), " ")
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;

    use super::*;

    fn tokens(preset: Preset, dark: bool) -> Tokens {
        Tokens::new(&preset.theme(dark))
    }

    /// The darker edge of a control is at its bottom in the light theme, the
    /// lighter one at its top in the dark theme, and an accent button has its
    /// dark edge at the bottom in both. Other looks have none.
    #[test]
    fn the_edge_of_a_control_is_where_winui_has_it() {
        let rect = Rect::from_min_size(pos2(10.0, 10.0), vec2(80.0, 32.0));
        for dark in [true, false] {
            let t = tokens(Preset::Fluent, dark);
            let (line, color) = elevation_edge(&t, rect, 4, false).expect("Fluent has it");
            assert_eq!(line[0].y, if dark { 10.5 } else { 41.5 }, "dark: {dark}");
            assert_eq!((line[0].x, line[1].x), (14.0, 86.0), "it stops before the round corners");
            assert_eq!(color, t.fluent.control_edge);
            let (line, color) = elevation_edge(&t, rect, 4, true).expect("so has an accent button");
            assert_eq!(line[0].y, 41.5, "dark: {dark}");
            assert_eq!(color, t.fluent.accent_edge);
            assert_ne!(t.fluent.accent_edge, t.fluent.accent_stroke);
        }
        for preset in [Preset::Mac, Preset::Breeze, Preset::Adwaita] {
            assert!(elevation_edge(&tokens(preset, false), rect, 4, false).is_none(), "{preset:?}");
        }
        // A rect narrower than two radii does not turn the line round.
        let tiny = Rect::from_min_size(pos2(0.0, 0.0), vec2(6.0, 32.0));
        let (line, _) = elevation_edge(&tokens(Preset::Fluent, false), tiny, 4, false).unwrap();
        assert!(line[0].x <= line[1].x);
    }
}
