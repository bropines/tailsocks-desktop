//! The navigation between the pages. It is at the side if there is room, and
//! otherwise a button opens it over the page. Its pages are in sections: with
//! small titles on macOS, KDE and GNOME, and with a line between them on
//! Windows. The last section is at the bottom on macOS and Windows.

use eframe::egui::text::LayoutJob;
use eframe::egui::{
    Align2, Color32, Context, CornerRadius, Frame, Id, Layout, Margin, Modal, Panel, Rect, Response, Role, ScrollArea,
    Sense, Stroke, StrokeKind, TextStyle, Ui, Vec2, WidgetInfo, pos2, vec2,
};
use pinus_egui_kit::theme::ControlStyle;

use super::layout::NARROW;
use super::parts::{focus_ring, icon_button, lines};
use super::{Icon, Tokens, fonts, motion};
use crate::i18n::I18n;

/// Where the navigation is, with its width.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Place {
    Side(f32),
    /// Only the icons at the side. The button opens the rest.
    Icons(f32),
    /// Only behind the button.
    Hidden,
}

const OPEN: f32 = 240.0;
/// Around the panel of the new macOS, and how round its corners are.
const GAP: i8 = 8;
const ROUND: u8 = 16;

pub fn place(style: ControlStyle, new_mac: bool, width: f32) -> Place {
    match style {
        _ if width < NARROW => Place::Hidden,
        ControlStyle::Fluent | ControlStyle::Classic if width >= 1008.0 => Place::Side(OPEN),
        ControlStyle::Fluent | ControlStyle::Classic => Place::Icons(48.0),
        ControlStyle::Mac if new_mac => Place::Side(212.0),
        ControlStyle::Mac => Place::Side(196.0),
        ControlStyle::Breeze | ControlStyle::Adwaita => Place::Side(200.0),
    }
}

pub struct Item<P> {
    pub page: P,
    pub icon: Icon,
    pub text: String,
}

/// Pages that belong together, with the title of the section. The first one
/// usually has none.
pub struct Section<P> {
    pub title: Option<String>,
    pub items: Vec<Item<P>>,
}

/// What comes before a section.
#[derive(Clone, Copy, Debug, PartialEq)]
enum Head<'a> {
    None,
    Title(&'a str),
    Line,
    Space,
}

impl Head<'_> {
    fn of<'a>(t: &Tokens, n: usize, title: Option<&'a str>, labels: bool) -> Head<'a> {
        match title {
            _ if n == 0 => Head::None,
            _ if t.is_fluent() || !labels => Head::Line,
            Some(title) => Head::Title(title),
            None => Head::Space,
        }
    }

    fn height(self, t: &Tokens) -> f32 {
        match self {
            Head::None => 0.0,
            Head::Title(_) if t.is_mac() => 26.0,
            Head::Title(_) => 30.0,
            Head::Line => 9.0,
            Head::Space => 10.0,
        }
    }
}

/// The last section is at the bottom.
fn last_at_bottom(t: &Tokens) -> bool {
    t.is_mac() || t.is_fluent()
}

/// Of one window. Each one has its own.
#[derive(Clone, Copy, Default)]
struct State {
    /// The pages need the button.
    hidden: bool,
    open: bool,
    /// The button is in the window's title bar, see [`button_in_title_bar`].
    in_bar: bool,
    /// See [`keep_free`].
    free: Free,
}

/// What the window's own title row needs of the navigation, in points from
/// the top of the window.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Free {
    /// The first row starts at least this far down: below the traffic lights
    /// of a unified macOS window. The space above it moves the window.
    pub rows_top: f32,
    /// The open navigation over the page starts here: below a title bar that
    /// the app draws.
    pub over_top: f32,
}

fn state_id(ctx: &Context) -> Id {
    Id::unique(("navigation", ctx.viewport_id()))
}

fn state(ctx: &Context) -> State {
    ctx.data(|data| data.get_temp(state_id(ctx))).unwrap_or_default()
}

fn change(ctx: &Context, f: impl FnOnce(&mut State)) {
    let id = state_id(ctx);
    ctx.data_mut(|data| f(data.get_temp_mut_or_default::<State>(id)));
}

fn open_button(ui: &mut Ui, t: &Tokens, i18n: &I18n) {
    let icon = if t.is_mac() { Icon::Sidebar } else { Icon::Menu };
    if icon_button(ui, t, icon, &i18n.t("home-navigation"), true).clicked() {
        change(ui.ctx(), |state| state.open = true);
    }
}

/// The button for a hidden navigation. Nothing is drawn if it is not hidden,
/// or if the title bar has it.
pub fn menu_button(ui: &mut Ui, t: &Tokens, i18n: &I18n) {
    let state = state(ui.ctx());
    if state.hidden && !state.in_bar {
        open_button(ui, t, i18n);
    }
}

/// Opens the hidden navigation over the page, as its button does.
pub fn open(ctx: &Context) {
    change(ctx, |state| state.open = true);
}

/// Whether the window's title bar shows the button for a hidden navigation,
/// so that the page's header does not. Call it in each frame before the
/// header.
pub fn button_in_title_bar(ctx: &Context, in_bar: bool) {
    change(ctx, |state| state.in_bar = in_bar);
}

/// What the window's title row needs. Call it in each frame before [`show`].
pub fn keep_free(ctx: &Context, free: Free) {
    change(ctx, |state| state.free = free);
}

/// There is only [`menu_button`]. Known after [`show`] or [`none`].
pub fn is_hidden(ctx: &Context) -> bool {
    state(ctx).hidden
}

/// A window, or a page of it, without any navigation.
pub fn none(ctx: &Context) {
    change(ctx, |state| *state = State { free: state.free, ..State::default() });
}

/// The same as [`show_sections`] with one section of all items but the last,
/// and the last one in its own section.
pub fn show<P: Copy + PartialEq>(ui: &mut Ui, t: &Tokens, i18n: &I18n, items: &[Item<P>], current: P) -> Option<P> {
    let copy = |item: &Item<P>| Item { page: item.page, icon: item.icon, text: item.text.clone() };
    let (first, last) = items.split_at(items.len().saturating_sub(1));
    let sections = [first, last].map(|items| Section { title: None, items: items.iter().map(copy).collect() });
    show_sections(ui, t, i18n, &sections, current)
}

/// Takes its space at the side of `ui`. The last section is the settings,
/// which are at the bottom on macOS and Windows. Returns the page that was
/// clicked.
pub fn show_sections<P: Copy + PartialEq>(
    ui: &mut Ui,
    t: &Tokens,
    i18n: &I18n,
    sections: &[Section<P>],
    current: P,
) -> Option<P> {
    let place = place(t.style, t.new_mac, ui.available_width());
    change(ui.ctx(), |state| {
        state.hidden = place == Place::Hidden;
        state.open &= !matches!(place, Place::Side(_));
    });
    let mut clicked = None;
    if let Place::Side(width) | Place::Icons(width) = place {
        let labels = matches!(place, Place::Side(_));
        let panel = Panel::left("navigation").exact_size(width).resizable(false);
        let inner = Frame::new().fill(t.base).inner_margin(if t.is_mac() { 10 } else { 4 });
        if t.new_mac {
            let outer = Frame::new().inner_margin(GAP);
            let inner = inner.stroke(Stroke::new(1.0, t.stroke)).corner_radius(CornerRadius::same(ROUND));
            panel.show_separator_line(false).frame(outer).show(ui, |ui| {
                around(ui, t, ui.max_rect());
                inner.show(ui, |ui| {
                    ui.take_available_space();
                    leave_free(ui);
                    clicked = rows(ui, t, sections, current, labels);
                });
            });
        } else {
            panel.show_separator_line(!t.is_fluent()).frame(inner).show(ui, |ui| {
                leave_free(ui);
                if !labels {
                    let t = Tokens { text: t.side_text, ..t.clone() }; // it is on the sidebar
                    open_button(ui, &t, i18n);
                }
                clicked = rows(ui, t, sections, current, labels);
            });
        }
    }
    if state(ui.ctx()).open {
        let opened = over(ui.ctx(), t, sections, current);
        clicked = clicked.or(opened);
    }
    clicked
}

/// Leaves the room that the title row needs above the rows. On macOS it is
/// under the traffic lights, and it moves the window like the row next to it.
fn leave_free(ui: &mut Ui) {
    let top = state(ui.ctx()).free.rows_top;
    let space = top - ui.cursor().top();
    if space <= 0.0 {
        return;
    }
    let strip = Rect::from_x_y_ranges(ui.max_rect().x_range(), 0.0..=top);
    super::look::unified::drag_area(ui, strip, "sidebar");
    ui.add_space(space);
}

/// Fills only what is around the panel of the new macOS. A fill behind it
/// would cover what shows through the panel.
fn around(ui: &Ui, t: &Tokens, panel: Rect) {
    let mut painter = ui.painter().clone();
    painter.set_clip_rect(panel.expand(f32::from(GAP)));
    // It is wide enough for the corners, and begins under the panel's own line.
    let line = Stroke::new(4.0 * f32::from(GAP), t.window);
    painter.rect_stroke(panel.shrink(0.5), CornerRadius::same(ROUND), line, StrokeKind::Outside);
}

/// The open navigation over the page. It is always opaque.
fn over<P: Copy + PartialEq>(ctx: &Context, t: &Tokens, sections: &[Section<P>], current: P) -> Option<P> {
    let id = state_id(ctx).with("open");
    let margin = Margin::same(8);
    let free = state(ctx).free;
    let height = ctx.content_rect().height() - free.over_top - margin.sum().y;
    let frame = Frame::new().fill(t.layer).stroke(Stroke::new(1.0, t.stroke)).inner_margin(margin);
    let area = Modal::default_area(id).anchor(Align2::LEFT_TOP, vec2(0.0, free.over_top));
    let modal = Modal::new(id).area(area).frame(frame).show(ctx, |ui| {
        ui.set_width(OPEN - margin.sum().x);
        ui.set_height(height);
        // Under the traffic lights of macOS.
        let below = (free.rows_top - ui.cursor().top()).max(0.0);
        ui.add_space(below);
        let opaque = Tokens { side_text: t.text, side_icon: t.icon, ..t.clone() };
        rows(ui, &opaque, sections, current, true)
    });
    if modal.inner.is_some() || modal.should_close() {
        change(ctx, |state| state.open = false);
    }
    modal.inner
}

fn row_height(t: &Tokens) -> f32 {
    match t.style {
        ControlStyle::Mac if t.new_mac => 32.0,
        ControlStyle::Mac => 28.0,
        _ => 36.0,
    }
}

fn gap(t: &Tokens) -> f32 {
    match t.style {
        ControlStyle::Mac => 1.0,
        ControlStyle::Fluent | ControlStyle::Classic => 2.0,
        _ => 4.0,
    }
}

/// The selection line of Fluent, which is 3 points wide and 16 high, and where
/// it is on a row: vertical, as `(top, bottom)`.
pub type Span = (f32, f32);
const PILL: Span = (-8.0, 8.0);
const PILL_WIDTH: f32 = 3.0;
const PILL_LEFT: f32 = 0.5;

/// Where the line of the row with this middle is.
pub fn pill_at(middle: f32) -> Span {
    (middle + PILL.0, middle + PILL.1)
}

/// The line on its way from `from` to `to`. `t` is 0 to 1 over both of its
/// halves: first the edge that goes ahead moves to its place, which stretches
/// the line, and then the edge behind follows, which shrinks it. `ease` is
/// used for each half.
pub fn pill_span(from: Span, to: Span, t: f32, ease: fn(f32) -> f32) -> Span {
    let t = t.clamp(0.0, 1.0);
    let lerp = |a: f32, b: f32, u: f32| a + (b - a) * u;
    let (first, second) = (ease((t * 2.0).min(1.0)), ease(((t - 0.5) * 2.0).max(0.0)));
    if to.0 >= from.0 {
        // Downwards: the bottom goes ahead.
        (lerp(from.0, to.0, second), lerp(from.1, to.1, first))
    } else {
        // Upwards: the top goes ahead.
        (lerp(from.0, to.0, first), lerp(from.1, to.1, second))
    }
}

/// Where the line is, and where it is going. Relative to the top of the rows,
/// so scrolling moves it with them.
#[derive(Clone, Copy)]
struct Pill {
    from: Span,
    to: Span,
    since: f64,
}

/// Draws the line at the open page, and moves it when the page changes.
fn pill(ui: &Ui, t: &Tokens, origin: f32, left: f32, target: Option<Span>) {
    let id = ui.scope_id().with("pill");
    let (ctx, now) = (ui.ctx(), ui.input(|i| i.time));
    let Some(target) = target else { return };
    let feel = motion::feel(t);
    let mut state = ctx.data(|data| data.get_temp::<Pill>(id)).unwrap_or(Pill { from: target, to: target, since: now });
    let seconds = f64::from(feel.fast * 2.0);
    let progress = |state: &Pill| {
        if motion::reduced() { 1.0 } else { ((now - state.since) / seconds).clamp(0.0, 1.0) as f32 }
    };
    let moved = |a: Span, b: Span| (a.0 - b.0).abs() > 0.5 || (a.1 - b.1).abs() > 0.5;
    if moved(state.to, target) {
        // From where it is now, so a click in the middle of a move does not jump.
        let here = pill_span(state.from, state.to, progress(&state), feel.enter);
        state = Pill { from: here, to: target, since: now };
    }
    let u = progress(&state);
    if u < 1.0 {
        ctx.request_repaint();
    }
    ctx.data_mut(|data| data.insert_temp(id, state));
    let (top, bottom) = pill_span(state.from, state.to, u, feel.enter);
    let rect =
        Rect::from_min_max(pos2(left + PILL_LEFT, origin + top), pos2(left + PILL_LEFT + PILL_WIDTH, origin + bottom));
    let color = t.selected_line.unwrap_or(t.accent);
    ui.painter().rect_filled(rect, CornerRadius::same(2), color);
}

fn rows<P: Copy + PartialEq>(ui: &mut Ui, t: &Tokens, sections: &[Section<P>], current: P, labels: bool) -> Option<P> {
    let mut clicked = None;
    let heads = sections.iter().enumerate().map(|(n, section)| Head::of(t, n, section.title.as_deref(), labels));
    let heads: Vec<Head> = heads.collect();
    let items: usize = sections.iter().map(|section| section.items.len()).sum();
    let drawn = heads.iter().filter(|head| **head != Head::None);
    let used = drawn.map(|head| head.height(t) + gap(t)).sum::<f32>() + items as f32 * (row_height(t) + gap(t));
    let space = ui.available_height() - used;
    // Too short for all of it: the last section (Settings) stays in view and
    // the others scroll above it.
    let pinned = last_at_bottom(t) && sections.len() > 1 && space < 0.0;
    let split = if pinned { sections.len() - 1 } else { sections.len() };
    let mut selected_below = None;
    let mut scroll = ScrollArea::vertical().auto_shrink(false);
    if pinned {
        let last = &sections[split..];
        let below = heads[split].height(t) + gap(t) + last[0].items.len() as f32 * (row_height(t) + gap(t));
        scroll = scroll.max_height((ui.available_height() - below).max(row_height(t)));
    }
    scroll.show(ui, |ui| {
        let (origin, left) = (ui.cursor().top(), ui.cursor().left());
        let mut selected = None;
        ui.with_layout(Layout::top_down_justified(eframe::egui::Align::LEFT), |ui| {
            ui.spacing_mut().item_spacing.y = gap(t);
            for (n, (section, head)) in sections.iter().zip(&heads).enumerate().take(split) {
                if last_at_bottom(t) && n > 0 && n + 1 == sections.len() {
                    ui.add_space(space.max(0.0));
                }
                draw_head(ui, t, *head);
                for item in &section.items {
                    let response = row(ui, t, item.icon, &item.text, item.page == current, labels);
                    if item.page == current {
                        selected = Some(pill_at(response.rect.center().y - origin));
                    }
                    if response.clicked() {
                        clicked = Some(item.page);
                    }
                }
            }
        });
        if t.is_fluent() {
            pill(ui, t, origin, left, selected);
        }
    });
    if pinned {
        let left = ui.cursor().left();
        ui.with_layout(Layout::top_down_justified(eframe::egui::Align::LEFT), |ui| {
            ui.spacing_mut().item_spacing.y = gap(t);
            draw_head(ui, t, heads[split]);
            for item in &sections[split].items {
                let response = row(ui, t, item.icon, &item.text, item.page == current, labels);
                if item.page == current {
                    selected_below = Some(pill_at(response.rect.center().y));
                }
                if response.clicked() {
                    clicked = Some(item.page);
                }
            }
        });
        // It does not slide from the rows above, which scroll.
        if let (true, Some((top, bottom))) = (t.is_fluent(), selected_below) {
            let rect = Rect::from_min_max(pos2(left + PILL_LEFT, top), pos2(left + PILL_LEFT + PILL_WIDTH, bottom));
            ui.painter().rect_filled(rect, CornerRadius::same(2), t.selected_line.unwrap_or(t.accent));
        }
    }
    clicked
}

/// Titles are weak and small, as the sidebars of the system have them.
fn title_color(t: &Tokens) -> Color32 {
    t.side_text.gamma_multiply(0.62)
}

fn draw_head(ui: &mut Ui, t: &Tokens, head: Head) {
    if head == Head::None {
        return;
    }
    let (rect, response) = ui.allocate_exact_size(vec2(ui.available_width(), head.height(t)), Sense::hover());
    let painter = ui.painter();
    match head {
        Head::None | Head::Space => {}
        Head::Line => {
            let y = rect.center().y.round() + 0.5;
            painter.hline(rect.x_range().shrink(6.0), y, Stroke::new(1.0, t.stroke));
        }
        Head::Title(text) => {
            response.widget_info(|| WidgetInfo::labeled(Role::Label, true, text));
            let size = if t.is_mac() { 11.0 } else { TextStyle::Small.resolve(ui.style()).size.max(12.0) };
            let job = LayoutJob::simple_singleline(text.to_owned(), fonts::semibold(ui.style(), size), title_color(t));
            let galley = lines(painter, job, (rect.width() - 20.0).max(1.0), 1);
            let top = rect.bottom() - galley.size().y - 3.0;
            painter.galley(pos2(rect.left() + 10.0, top), galley, title_color(t));
        }
    }
}

/// The fill of the row of the open page.
fn selected_fill(t: &Tokens, hovered: bool) -> Color32 {
    if hovered { t.fluent.pane_pressed } else { t.fluent.pane_hover }
}

fn row(ui: &mut Ui, t: &Tokens, icon: Icon, text: &str, selected: bool, label: bool) -> Response {
    let (rect, response) = ui.allocate_exact_size(vec2(ui.available_width(), row_height(t)), Sense::click());
    response.widget_info(|| WidgetInfo::selected(Role::Button, ui.is_enabled(), selected, text));
    let painter = ui.painter();
    let feel = motion::feel(t);
    let hover = motion::hover_with(ui.ctx(), response.id, response.hovered() && !selected, &feel);
    let chosen = motion::toggle_with(ui.ctx(), response.id, selected, &feel);
    // On macOS the fill under the pointer lets the sidebar show through, so
    // its text stays. On Windows the fills of WinUI are see-through too.
    // Elsewhere it is an opaque row.
    let (words, sign, fill) = match t.style {
        ControlStyle::Mac => (t.side_text, t.side_icon, t.side_text.gamma_multiply(0.06)),
        ControlStyle::Fluent | ControlStyle::Classic => (t.side_text, t.side_icon, t.fluent.pane_hover),
        _ => (motion::mix(t.side_text, t.text, hover), motion::mix(t.side_icon, t.icon, hover), t.hover),
    };
    let round = CornerRadius::same(t.radius);
    if hover > 0.0 {
        painter.rect_filled(rect, round, fill.gamma_multiply(hover));
    }
    if chosen > 0.0 {
        // WinUI: the open page under the pointer is a little lighter again.
        let back = if t.is_fluent() { selected_fill(t, response.hovered()) } else { t.selected };
        painter.rect_filled(rect, round, back.gamma_multiply(chosen));
    }
    let (words, sign) = if t.is_fluent() {
        (words, sign) // the colours of the pane stay, the line shows the page
    } else {
        (motion::mix(words, t.on_selected, chosen), motion::mix(sign, t.on_selected, chosen))
    };
    let size = match t.style {
        ControlStyle::Mac => 17.0,
        ControlStyle::Fluent | ControlStyle::Classic => 16.0,
        _ => 20.0,
    };
    let left_pad = if t.is_fluent() { 12.0 } else { 10.0 };
    let place = Rect::from_center_size(pos2(rect.left() + left_pad + size / 2.0, rect.center().y), Vec2::splat(size));
    icon.paint(painter, place, sign);
    if label {
        let left = place.right()
            + if t.is_mac() {
                7.0
            } else if t.is_fluent() {
                12.0
            } else {
                14.0
            };
        let font = TextStyle::Body.resolve(ui.style());
        let job = LayoutJob::simple_singleline(text.to_owned(), font, words);
        let galley = lines(painter, job, (rect.right() - 6.0 - left).max(1.0), 1);
        painter.galley(pos2(left, rect.center().y - galley.size().y / 2.0), galley, words);
    }
    if response.has_focus() {
        focus_ring(painter, t, rect.shrink(2.0), t.radius);
    }
    if label { response } else { response.on_hover_text(text) }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{self, Event, Modifiers, PointerButton, Pos2, RawInput, Shape};
    use pinus_egui_kit::theme::Preset;

    use super::*;

    #[test]
    fn the_place_follows_the_system_and_the_width() {
        use ControlStyle::{Adwaita, Breeze, Fluent, Mac};
        for style in [Fluent, Mac, Breeze, Adwaita] {
            assert_eq!(place(style, false, 560.0), Place::Hidden);
            assert_eq!(place(style, false, 640.9), Place::Hidden);
        }
        assert_eq!(place(Fluent, false, 641.0), Place::Icons(48.0));
        assert_eq!(place(Fluent, false, 1007.0), Place::Icons(48.0));
        assert_eq!(place(Fluent, false, 1008.0), Place::Side(240.0));
        assert_eq!(place(Mac, false, 641.0), Place::Side(196.0));
        assert_eq!(place(Mac, true, 641.0), Place::Side(212.0));
        assert!(matches!(place(Breeze, false, 900.0), Place::Side(_)));
        assert!(matches!(place(Adwaita, false, 900.0), Place::Side(_)));
    }

    /// Pages numbered from 0 in their sections.
    fn sections(all: &[(Option<&str>, &[&str])]) -> Vec<Section<usize>> {
        let mut page = 0;
        let mut item = |text: &&str| {
            page += 1;
            Item { page: page - 1, icon: Icon::Home, text: text.to_string() }
        };
        let mut section = |(title, texts): &(Option<&str>, &[&str])| Section {
            title: title.map(str::to_owned),
            items: texts.iter().map(&mut item).collect(),
        };
        all.iter().map(&mut section).collect()
    }

    struct Window {
        ctx: egui::Context,
        width: f32,
        page: usize,
        time: f64,
    }

    impl Window {
        /// Returns where the texts and the first icon button are.
        fn frame(&mut self, preset: Preset, events: Vec<Event>) -> Vec<(String, Pos2)> {
            let t = Tokens::new(&preset.theme(true));
            let i18n = I18n::new(Some("en"));
            let sections = sections(&[(None, &["One"]), (Some("Group"), &["Two"]), (None, &["Three"])]);
            let screen = Rect::from_min_size(Pos2::ZERO, vec2(self.width, 420.0));
            let input = RawInput { screen_rect: Some(screen), events, ..RawInput::default() };
            let mut button = None;
            let mut out = self.ctx.run_ui(input, |ui| {
                if let Some(page) = show_sections(ui, &t, &i18n, &sections, self.page) {
                    self.page = page;
                }
                button = Some(ui.available_rect_before_wrap().min + Vec2::splat(t.control / 2.0));
                menu_button(ui, &t, &i18n);
            });
            out.textures_delta.clear(); // nothing is painted
            let mut found: Vec<_> = button.map(|pos| ("the button".to_owned(), pos)).into_iter().collect();
            fn collect(shape: &Shape, found: &mut Vec<(String, Pos2)>) {
                match shape {
                    Shape::Vec(all) => all.iter().for_each(|shape| collect(shape, found)),
                    Shape::Text(text) => {
                        found.push((text.galley.text().to_owned(), text.visual_bounding_rect().center()));
                    }
                    _ => {}
                }
            }
            out.shapes.iter().for_each(|shape| collect(&shape.shape, &mut found));
            found
        }

        fn click(&mut self, preset: Preset, text: &str) {
            (0..3).for_each(|_| drop(self.frame(preset, vec![])));
            let found = self.frame(preset, vec![]);
            let pos = found.iter().find(|(t, _)| t == text).unwrap_or_else(|| panic!("no {text} in {found:?}")).1;
            let modifiers = Modifiers::NONE;
            let press = |pressed| Event::PointerButton { pos, button: PointerButton::Primary, pressed, modifiers };
            for event in [Event::PointerMoved(pos), press(true), press(false)] {
                self.frame(preset, vec![event]);
            }
        }
    }

    /// Behind the panel itself there must be nothing, so that it can be
    /// see-through, and what is around it looks like the page.
    #[test]
    fn only_the_panel_of_the_new_macos_can_be_see_through() {
        let t = Tokens { new_mac: true, ..Tokens::new(&Preset::Mac.theme(false)) };
        let i18n = I18n::new(Some("en"));
        let items = sections(&[(None, &["One"]), (Some("Group"), &["Two"]), (None, &["Three"])]);
        let screen = Rect::from_min_size(Pos2::ZERO, vec2(900.0, 420.0));
        let input = || RawInput { screen_rect: Some(screen), ..RawInput::default() };
        let ctx = egui::Context::default();
        let mut shapes = Vec::new();
        for _ in 0..2 {
            let mut out = ctx.run_ui(input(), |ui| {
                show_sections(ui, &t, &i18n, &items, 0);
            });
            out.textures_delta.clear(); // nothing is painted
            shapes = out.shapes;
        }
        let side = Rect::from_min_size(Pos2::ZERO, vec2(212.0, 420.0));
        let panel = side.shrink(f32::from(GAP));
        fn rects(shape: &Shape, clip: Rect, found: &mut Vec<(egui::epaint::RectShape, Rect)>) {
            match shape {
                Shape::Vec(all) => all.iter().for_each(|shape| rects(shape, clip, found)),
                Shape::Rect(rect) => found.push((rect.clone(), clip)),
                _ => {}
            }
        }
        let mut found = Vec::new();
        shapes.iter().for_each(|shape| rects(&shape.shape, shape.clip_rect, &mut found));
        let behind = |pos: Pos2| found.iter().filter(move |(r, _)| r.fill.a() > 0 && r.rect.contains(pos)).count();
        assert_eq!(behind(panel.left_top() + vec2(4.0, 60.0)), 1, "only the panel");
        assert_eq!(behind(side.center_top() + vec2(0.0, 3.0)), 0);
        let around = found.iter().find(|(r, _)| r.stroke.color == t.window && r.stroke.width > 8.0);
        let (around, clip) = around.expect("the rest is filled");
        assert!(clip.contains_rect(side.shrink(1.0)) && side.expand(1.0).contains_rect(*clip), "{clip:?}");
        // It also reaches the corners of the window.
        let round = f32::from(ROUND);
        let corner = (around.rect.left_top() + vec2(round, round)).distance(side.left_top());
        assert!(around.stroke.width + round > corner && around.rect.min.distance(panel.min) < 1.0);
        assert_eq!(around.stroke_kind, StrokeKind::Outside);
    }

    /// Titles where the system has them, and the last section at the bottom
    /// on macOS and Windows.
    #[test]
    fn sections_look_as_in_each_system() {
        for preset in Preset::ALL {
            let mut window = Window { ctx: egui::Context::default(), width: 1100.0, page: 0, time: 0.0 };
            window.frame(preset, vec![]);
            let found = window.frame(preset, vec![]);
            let at = |text: &str| found.iter().find(|(shown, _)| shown == text).map(|(_, pos)| *pos);
            let style = preset.theme(true).metrics.controls;
            let fluent = matches!(style, ControlStyle::Fluent | ControlStyle::Classic);
            assert_eq!(at("Group").is_some(), !fluent, "{preset:?}");
            let (two, three) = (at("Two").unwrap(), at("Three").unwrap());
            let bottom = three.y > 420.0 - 2.0 * row_height(&Tokens::new(&preset.theme(true)));
            assert_eq!(bottom, fluent || style == ControlStyle::Mac, "{preset:?}: {three:?}");
            assert!(three.y > two.y);
        }
    }

    #[test]
    fn every_page_can_be_reached_at_every_width() {
        for preset in Preset::ALL {
            for width in [560.0, 700.0, 1100.0] {
                let mut window = Window { ctx: egui::Context::default(), width, page: 0, time: 0.0 };
                window.frame(preset, vec![]);
                let shown = window.frame(preset, vec![]).iter().any(|(text, _)| text == "Two");
                let place = place(preset.theme(true).metrics.controls, false, width);
                assert_eq!(shown, matches!(place, Place::Side(_)), "{preset:?} {width}");
                match place {
                    Place::Side(_) => window.click(preset, "Two"),
                    Place::Hidden => {
                        window.click(preset, "the button");
                        window.click(preset, "Two");
                        assert!(!state(&window.ctx).open, "a click closes it");
                    }
                    // It has the same list behind the button above the icons.
                    Place::Icons(_) => {
                        change(&window.ctx, |state| state.open = true);
                        window.click(preset, "Two");
                    }
                }
                assert_eq!(window.page, 1, "{preset:?} {width}");
            }
        }
    }

    #[test]
    fn the_line_stretches_towards_the_new_row_and_then_shrinks_to_it() {
        let ease = motion::decelerate;
        let (from, to) = (pill_at(18.0), pill_at(62.0));
        assert_eq!((from, to), ((10.0, 26.0), (54.0, 70.0)));
        assert_eq!(pill_span(from, to, 0.0, ease), from);
        assert_eq!(pill_span(from, to, 1.0, ease), to);
        // In the middle the bottom is already there and the top is still behind: it is long.
        let (top, bottom) = pill_span(from, to, 0.5, ease);
        assert_eq!((top, bottom), (from.0, to.1));
        assert!(bottom - top > 16.0 + 40.0, "it stretches over both rows: {}", bottom - top);
        // It is never shorter than itself, and the top never passes the bottom.
        for n in 0..=40 {
            let (top, bottom) = pill_span(from, to, n as f32 / 40.0, ease);
            assert!(bottom - top >= 16.0 - 0.01 && top <= bottom, "{n}: {top} {bottom}");
        }
        // Upwards it is the other way round: the top goes ahead.
        let (top, bottom) = pill_span(to, from, 0.5, ease);
        assert_eq!((top, bottom), (from.0, to.1));
        let early = pill_span(to, from, 0.25, ease);
        assert!(early.0 < to.0 && early.1 == to.1, "{early:?}");
    }

    /// The line moves to the open page, in time, and stays when motion is off.
    #[test]
    fn the_line_follows_the_open_page() {
        use eframe::egui::{Event, Rect as R};
        let drawn = |window: &mut Window, moving: bool| {
            motion::force_reduced(Some(!moving));
            let t = Tokens::new(&Preset::Fluent.theme(true));
            let i18n = I18n::new(Some("en"));
            let sections = sections(&[(None, &["One", "Two"]), (None, &["Three"])]);
            let screen = R::from_min_size(Pos2::ZERO, vec2(window.width, 420.0));
            let input = RawInput {
                screen_rect: Some(screen),
                time: Some(window.time),
                events: Vec::<Event>::new(),
                ..RawInput::default()
            };
            let mut out = window.ctx.run_ui(input, |ui| _ = show_sections(ui, &t, &i18n, &sections, window.page));
            out.textures_delta.clear(); // nothing is painted
            let mut lines = Vec::new();
            fn collect(shape: &Shape, lines: &mut Vec<R>) {
                match shape {
                    Shape::Vec(all) => all.iter().for_each(|shape| collect(shape, lines)),
                    Shape::Rect(rect) if (rect.rect.width() - PILL_WIDTH).abs() < 0.01 => lines.push(rect.rect),
                    _ => {}
                }
            }
            out.shapes.iter().for_each(|shape| collect(&shape.shape, &mut lines));
            lines
        };
        let mut window = Window { ctx: egui::Context::default(), width: 1100.0, page: 0, time: 0.0 };
        for _ in 0..3 {
            window.time += 1.0;
            drawn(&mut window, true);
        }
        let first = drawn(&mut window, true);
        assert_eq!(first.len(), 1, "one line only");
        assert_eq!(first[0].height(), 16.0);
        window.page = 1;
        window.time += 1.0;
        let start = drawn(&mut window, true)[0];
        window.time += 0.1;
        let during = drawn(&mut window, true)[0];
        window.time += 1.0;
        let end = drawn(&mut window, true)[0];
        assert!(end.top() > first[0].top() + 20.0, "it went down: {first:?} {end:?}");
        assert_eq!(start.top(), first[0].top(), "it begins where it was");
        assert!(during.bottom() > start.bottom() && during.height() > 16.0, "it is stretched on the way: {during:?}");
        assert_eq!(end.height(), 16.0);
        // Without motion it is at its place at once.
        window.page = 0;
        window.time += 1.0;
        let at_once = drawn(&mut window, false)[0];
        assert_eq!(at_once.top(), first[0].top());
        motion::force_reduced(Some(true));
    }
}
