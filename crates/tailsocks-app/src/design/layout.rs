//! How a page uses its width. All breakpoints are here, so that every page
//! changes its layout at the same widths.
//!
//! A [`Class`] is the width of the content: the window without the
//! navigation. Pages use [`page`] for their body, [`grid`] for cards,
//! [`split`] for a list with its details at the right, and [`two`] for groups
//! of settings next to each other. Only a page that is one form of text keeps
//! a readable [`measure`], at the left.

use std::fmt::Debug;
use std::hash::Hash;
use std::ops::Range;

use eframe::egui::{
    Align, Context, CornerRadius, CursorIcon, Id, Layout, Rect, ScrollArea, Sense, Shape, Stroke, StrokeKind, Ui,
    UiBuilder, epaint::RectShape, pos2, vec2,
};

use super::Tokens;

/// Narrower windows have no navigation at the side. This is of the whole
/// window, unlike a [`Class`].
pub const NARROW: f32 = 641.0;

/// Between two cards, both across and down.
pub const GAP: f32 = 12.0;
/// Inside a card of [`grid`].
const PAD: f32 = 12.0;

/// The list of [`split`]: what it is at first, and how far it can be dragged.
pub const LIST: f32 = 320.0;
pub const LIST_LEAST: f32 = 280.0;
pub const LIST_MOST: f32 = 480.0;
/// Between the separator of [`split`] and each pane.
const PANE_GAP: f32 = 12.0;
/// The panes of [`split`] are never lower than this.
const PANE_LEAST: f32 = 240.0;
/// A scroll bar lies over the right edge of what scrolls.
const SCROLL_BAR: f32 = 12.0;
/// The height of a row of [`grid`] before one has been measured.
const GUESS: f32 = 96.0;

/// The window is narrower than [`NARROW`].
pub fn is_narrow(ctx: &Context) -> bool {
    ctx.content_rect().width() < NARROW
}

/// How wide the content is. Each one is at least as wide as the one before.
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
pub enum Class {
    /// Below 520 points: one column, as on a phone.
    Compact,
    /// 520 to 899: one wide column, or two columns of cards.
    Regular,
    /// 900 to 1399: a list with its details next to it, two or three columns
    /// of cards.
    Wide,
    /// 1400 and more: the same with three or four columns of cards.
    Huge,
}

impl Class {
    /// Where each class begins, after the first one.
    const STARTS: [(f32, Class); 3] = [(1400.0, Class::Huge), (900.0, Class::Wide), (520.0, Class::Regular)];

    pub fn of(width: f32) -> Class {
        Class::STARTS.iter().find(|(start, _)| width >= *start).map_or(Class::Compact, |(_, class)| *class)
    }

    /// Of the width that is left in `ui`. On a page, that is the content
    /// without its margins.
    pub fn of_ui(ui: &Ui) -> Class {
        Class::of(ui.available_width())
    }
}

/// How many columns of at least `min_column` fit in `width`, with `gap`
/// between them. Always at least one, and at most `max`.
pub fn columns(width: f32, min_column: f32, gap: f32, max: usize) -> usize {
    let fit = ((width + gap) / (min_column + gap).max(1.0)).floor();
    let fit = if fit.is_finite() && fit > 1.0 { fit as usize } else { 1 };
    fit.min(max.max(1))
}

/// The width of each of `n` equal columns. Together with the gaps between
/// them they take exactly `width`.
pub fn column_width(width: f32, n: usize, gap: f32) -> f32 {
    let n = n.max(1) as f32;
    ((width - gap * (n - 1.0)) / n).max(0.0)
}

/// The body of a page. It takes the whole width: the window already has the
/// margins at its sides. This replaces a column in the middle.
pub fn page<R>(ui: &mut Ui, content: impl FnOnce(&mut Ui) -> R) -> R {
    let builder = UiBuilder::new().layout(Layout::top_down(Align::Min));
    ui.scope_builder(builder, |ui| {
        ui.set_min_width(ui.available_width());
        content(ui)
    })
    .inner
}

/// At most `width` wide, at the left. Only for a page that is one form of
/// text, such as the first start. Never in the middle.
pub fn measure<R>(ui: &mut Ui, width: f32, content: impl FnOnce(&mut Ui) -> R) -> R {
    let mut rect = ui.available_rect_before_wrap();
    rect.max.x = rect.max.x.min(rect.min.x + width);
    let builder = UiBuilder::new().max_rect(rect).layout(Layout::top_down(Align::Min));
    ui.scope_builder(builder, content).inner
}

/// Which of `count` rows are between `min` and `max`, and one more at each
/// end, because the Tab key only finds what is drawn. `top` is where the
/// first one begins, and `pitch` how far apart they begin.
fn visible(min: f32, max: f32, top: f32, pitch: f32, count: usize) -> Range<usize> {
    let row = |y: f32| ((y - top) / pitch.max(1.0)).floor().max(0.0) as usize; // above the first, 0
    let first = row(min).saturating_sub(1).min(count);
    first..row(max).saturating_add(2).clamp(first, count)
}

/// The height of a row that was measured, for cards of this width.
#[derive(Clone, Copy)]
struct Measured {
    width: f32,
    height: f32,
}

/// Cards in as many equal columns of at least `min_column` as fit, and rows of
/// equal height. Each card has the fill and the line of [`super::parts::card`],
/// and `draw` draws what is inside card number `index`.
///
/// Only the rows that can be seen are drawn, so a list may be long. The page
/// around it scrolls, and this takes the height of all rows. A row is as high
/// as the highest card that was drawn in the last frame, so all cards should
/// be about as high. The IDs inside come from `index`: if the order can
/// change, give what is inside its own IDs.
pub fn grid(ui: &mut Ui, t: &Tokens, count: usize, min_column: f32, mut draw: impl FnMut(&mut Ui, usize)) {
    let width = ui.available_width();
    let n = columns(width, min_column, GAP, usize::MAX);
    let cell = column_width(width, n, GAP);
    let id = ui.next_auto_id().with("grid");
    let known = ui.data(|data| data.get_temp::<Measured>(id)).filter(|known| (known.width - cell).abs() < 0.5);
    let height = known.map_or(GUESS, |known| known.height);
    let (pitch, rows) = (height + GAP, count.div_ceil(n));
    let (top, left, clip) = (ui.cursor().top(), ui.cursor().left(), ui.clip_rect());
    let shown = visible(clip.top(), clip.bottom(), top, pitch, rows);
    let mut tallest: f32 = 0.0;
    for index in shown.start * n..(shown.end * n).min(count) {
        let (row, column) = (index / n, index % n);
        let rect = Rect::from_min_size(
            pos2(left + column as f32 * (cell + GAP), top + row as f32 * pitch),
            vec2(cell, height),
        );
        let back = ui.painter().add(Shape::Noop);
        let builder = UiBuilder::new().id_salt(("card", index)).max_rect(rect.shrink(PAD));
        let mut inside = ui.new_child(builder.layout(Layout::top_down(Align::Min)));
        draw(&mut inside, index);
        tallest = tallest.max(inside.min_rect().height() + 2.0 * PAD);
        let round = CornerRadius::same(t.card_radius);
        let card = RectShape::new(rect, round, t.card, Stroke::new(1.0, t.stroke), StrokeKind::Inside);
        ui.painter().set(back, card);
    }
    let all = if rows == 0 { 0.0 } else { rows as f32 * pitch - GAP };
    ui.advance_cursor_after_rect(Rect::from_min_size(pos2(left, top), vec2(width, all)));
    let measured = tallest.ceil();
    if !shown.is_empty() && known.is_none_or(|known| known.height != measured) {
        ui.data_mut(|data| data.insert_temp(id, Measured { width: cell, height: measured }));
        ui.ctx().request_discard("the rows of a grid have another height");
    }
}

/// The width of the list of [`split`], when it should be `wanted` and the
/// whole is `width`. The details are never narrower than the list.
pub fn list_width(width: f32, wanted: f32) -> f32 {
    let half = (width - 2.0 * PANE_GAP - 1.0) / 2.0;
    wanted.clamp(LIST_LEAST, LIST_MOST).min(half).max(0.0)
}

/// What is left of the visible height below the cursor, as for two panes that
/// each scroll inside a page that scrolls.
fn rest(ui: &Ui) -> f32 {
    (ui.clip_rect().bottom() - ui.cursor().top() - GAP).max(PANE_LEAST)
}

/// A list at the left and the details of what is chosen at the right, with a
/// line between them. Each pane scrolls. The list is `left_width` wide at
/// first, and the user can drag the line between [`LIST_LEAST`] and
/// [`LIST_MOST`]; that is remembered under `id`. For a [`Class::Wide`] page
/// or wider. Narrower pages show either the list or the details, with "Back".
pub fn split<L, R>(
    ui: &mut Ui,
    id: impl Hash + Debug,
    left_width: f32,
    list: impl FnOnce(&mut Ui) -> L,
    detail: impl FnOnce(&mut Ui) -> R,
) -> (L, R) {
    let id = Id::unique(("split", id));
    let wanted = ui.data_mut(|data| *data.get_persisted_mut_or(id, left_width));
    let height = rest(ui);
    let whole = Rect::from_min_size(ui.cursor().min, vec2(ui.available_width(), height));
    let line = (whole.left() + list_width(whole.width(), wanted)).round() + 0.5;

    let handle = Rect::from_x_y_ranges(line - 4.0..=line + 4.0, whole.y_range());
    let dragged = ui.interact(handle, id.with("line"), Sense::drag());
    if dragged.hovered() || dragged.dragged() {
        ui.ctx().set_cursor_icon(CursorIcon::ResizeHorizontal);
    }
    if dragged.dragged() {
        let moved = (wanted + dragged.drag_delta().x).clamp(LIST_LEAST, LIST_MOST);
        ui.data_mut(|data| data.insert_persisted(id, moved));
    }
    let color = ui.visuals().widgets.noninteractive.bg_stroke.color; // that of the tokens
    ui.painter().vline(line, whole.y_range(), Stroke::new(1.0, color));

    let left = whole.with_max_x(line - PANE_GAP);
    let right = whole.with_min_x(line + PANE_GAP);
    let left = pane(ui, id.with("list"), left, list);
    let right = pane(ui, id.with("detail"), right, detail);
    ui.advance_cursor_after_rect(whole);
    (left, right)
}

fn pane<R>(ui: &mut Ui, id: Id, rect: Rect, content: impl FnOnce(&mut Ui) -> R) -> R {
    let builder = UiBuilder::new().id_salt(id).max_rect(rect).layout(Layout::top_down(Align::Min));
    let mut inside = ui.new_child(builder);
    let area = ScrollArea::vertical().id_salt(id).auto_shrink(false);
    let area = area.max_height(rect.height()).min_scrolled_height(rect.height());
    area.show(&mut inside, |ui| {
        ui.set_max_width(ui.available_width() - SCROLL_BAR);
        content(ui)
    })
    .inner
}

/// Two equal columns with `gap` between them on a [`Class::Wide`] page or
/// wider, and otherwise one below the other. For groups of settings that do
/// not depend on each other.
pub fn two<A, B>(ui: &mut Ui, gap: f32, a: impl FnOnce(&mut Ui) -> A, b: impl FnOnce(&mut Ui) -> B) -> (A, B) {
    two_from(ui, WIDE, gap, a, b)
}

/// Where [`Class::Wide`] begins.
const WIDE: f32 = 900.0;

/// Like [`two`], but side by side already from `least` points on, as inside
/// a card that is narrower than a page.
pub fn two_from<A, B>(
    ui: &mut Ui,
    least: f32,
    gap: f32,
    a: impl FnOnce(&mut Ui) -> A,
    b: impl FnOnce(&mut Ui) -> B,
) -> (A, B) {
    if ui.available_width() < least {
        let a = a(ui);
        ui.add_space(gap);
        return (a, b(ui));
    }
    let whole = ui.available_rect_before_wrap();
    let width = column_width(whole.width(), 2, gap);
    let (mut first, mut second) =
        (column(ui, whole, 0.0, width, "first"), column(ui, whole, width + gap, width, "second"));
    let (a, b) = (a(&mut first), b(&mut second));
    let used = first.min_rect().union(second.min_rect());
    ui.advance_cursor_after_rect(used.with_min_x(whole.left()).with_max_x(whole.right()));
    (a, b)
}

/// A column of `whole` that begins `from` points from its left.
fn column(ui: &mut Ui, whole: Rect, from: f32, width: f32, salt: impl Hash + Debug) -> Ui {
    let rect = whole.with_min_x(whole.left() + from).with_max_x(whole.left() + from + width);
    ui.new_child(
        UiBuilder::new().id_salt(eframe::egui::IdSalt::new(salt)).max_rect(rect).layout(Layout::top_down(Align::Min)),
    )
}

/// The widths of the main part and of the part beside it on a page that is
/// `width` wide: the part beside it is `side` wide, and the main part takes
/// the rest, but at most `main_most`. Both are at the left, next to each
/// other, so a short main part has nothing empty between it and the other.
pub fn beside_widths(width: f32, main_most: f32, side: f32) -> (f32, f32) {
    let side = side.min(column_width(width, 2, GAP)).max(0.0);
    ((width - side - GAP).min(main_most).max(0.0), side)
}

/// The main part at the left and a narrow column of `side` points beside it
/// on a [`Class::Wide`] page or wider, such as cards and the tools for them;
/// otherwise the side part comes below the main one. See [`beside_widths`].
pub fn beside<A, B>(
    ui: &mut Ui,
    main_most: f32,
    side: f32,
    main: impl FnOnce(&mut Ui) -> A,
    aside: impl FnOnce(&mut Ui) -> B,
) -> (A, B) {
    if Class::of_ui(ui) < Class::Wide {
        let a = main(ui);
        ui.add_space(GAP);
        return (a, aside(ui));
    }
    let whole = ui.available_rect_before_wrap();
    let (width, side) = beside_widths(whole.width(), main_most, side);
    let (mut first, mut second) = (column(ui, whole, 0.0, width, "main"), column(ui, whole, width + GAP, side, "side"));
    let (a, b) = (main(&mut first), aside(&mut second));
    let used = first.min_rect().union(second.min_rect());
    ui.advance_cursor_after_rect(used.with_min_x(whole.left()).with_max_x(whole.right()));
    (a, b)
}

/// Where the second of two columns begins when `heights` are those of
/// groups in their order, with `gap` between two groups: the higher column is
/// as low as it can be. The first column is never empty, and the second only
/// when there is just one group. The order stays: down the first column, then
/// down the second.
pub fn balance_cut(heights: &[f32], gap: f32) -> usize {
    if heights.len() < 2 {
        return heights.len();
    }
    let height = |part: &[f32]| part.iter().sum::<f32>() + gap * part.len().saturating_sub(1) as f32;
    (1..heights.len())
        .min_by(|a, b| {
            let worst = |cut: usize| height(&heights[..cut]).max(height(&heights[cut..]));
            worst(*a).total_cmp(&worst(*b))
        })
        .unwrap_or(1)
}

/// What [`balanced`] has measured.
#[derive(Clone, Default)]
struct Heights {
    width: f32,
    heights: Vec<f32>,
}

/// `count` groups that do not depend on each other, in two columns of about
/// the same height on a [`Class::Wide`] page or wider (see [`balance_cut`]),
/// and otherwise one below the other, with [`GAP`] between them. `draw` draws
/// group number `index`, so leave out a group that has nothing to show. The heights
/// are those of the last frame, so a group that opens may move groups to the
/// other column.
pub fn balanced(ui: &mut Ui, count: usize, mut draw: impl FnMut(&mut Ui, usize)) {
    let id = ui.next_auto_id().with("balanced");
    let mut one = |ui: &mut Ui, index: usize, first: bool| {
        if !first {
            ui.add_space(GAP);
        }
        let start = ui.cursor().top();
        ui.push_id(("group", index), |ui| draw(ui, index));
        (ui.min_rect().bottom() - start).max(0.0)
    };
    if Class::of_ui(ui) < Class::Wide || count < 2 {
        (0..count).for_each(|index| {
            one(ui, index, index == 0);
        });
        return;
    }
    let whole = ui.available_rect_before_wrap();
    let width = column_width(whole.width(), 2, GAP);
    let known = ui
        .data(|data| data.get_temp::<Heights>(id))
        .filter(|known| (known.width - width).abs() < 0.5 && known.heights.len() == count);
    let guess = known.clone().map_or_else(|| vec![GUESS; count], |known| known.heights);
    let cut = balance_cut(&guess, GAP);
    let mut heights = Vec::with_capacity(count);
    let mut used = Rect::NOTHING;
    for (n, range) in [(0.0, 0..cut), (width + GAP, cut..count)] {
        let mut inside = column(ui, whole, n, width, ("balanced", n as i32));
        for index in range.clone() {
            heights.push(one(&mut inside, index, index == range.start));
        }
        used = used.union(inside.min_rect());
    }
    ui.advance_cursor_after_rect(used.with_min_x(whole.left()).with_max_x(whole.right()));
    let moved = balance_cut(&heights, GAP) != cut;
    ui.data_mut(|data| data.insert_temp(id, Heights { width, heights }));
    if moved {
        ui.ctx().request_discard("the groups of two columns have other heights");
    }
}

/// `count` parts in rows of as many equal columns of at least `min_column`
/// as fit, at most `max`, such as small tiles below the main part of a page.
/// Each row is as high as its highest part. Unlike [`grid`] it draws no
/// frame: each part has its own.
pub fn tiles(ui: &mut Ui, count: usize, min_column: f32, max: usize, mut draw: impl FnMut(&mut Ui, usize)) {
    let whole = ui.available_rect_before_wrap();
    let n = columns(whole.width(), min_column, GAP, max).min(count.max(1));
    let width = column_width(whole.width(), n, GAP);
    let mut top = whole.top();
    let mut used = Rect::from_min_size(whole.min, vec2(whole.width(), 0.0));
    for row in 0..count.div_ceil(n) {
        let mut bottom = top;
        for column in 0..n {
            let index = row * n + column;
            if index >= count {
                break;
            }
            let left = whole.left() + column as f32 * (width + GAP);
            let rect = Rect::from_min_max(pos2(left, top), pos2(left + width, whole.bottom().max(top)));
            let builder = UiBuilder::new().id_salt(("tile", index)).max_rect(rect);
            let mut inside = ui.new_child(builder.layout(Layout::top_down(Align::Min)));
            draw(&mut inside, index);
            bottom = bottom.max(inside.min_rect().bottom());
        }
        used = used.union(Rect::from_min_max(pos2(whole.left(), top), pos2(whole.right(), bottom)));
        top = bottom + GAP;
    }
    ui.advance_cursor_after_rect(used);
}

#[cfg(test)]
mod tests {
    use eframe::egui::Vec2;
    use pinus_egui_kit::theme::Preset;

    use super::*;
    use crate::design::parts::testing::Window;

    #[test]
    fn each_class_begins_at_its_width() {
        let edges = [(0.0, Class::Compact), (519.9, Class::Compact), (520.0, Class::Regular)];
        let edges = edges.into_iter().chain([(899.9, Class::Regular), (900.0, Class::Wide), (1399.9, Class::Wide)]);
        for (width, class) in edges.chain([(1400.0, Class::Huge), (5000.0, Class::Huge)]) {
            assert_eq!(Class::of(width), class, "{width}");
        }
        assert!(Class::Compact < Class::Regular && Class::Wide < Class::Huge);
    }

    #[test]
    fn there_is_always_a_column() {
        for width in [-10.0, 0.0, 50.0, 199.0, f32::NAN] {
            assert_eq!(columns(width, 200.0, GAP, 6), 1, "{width}");
        }
        assert_eq!(columns(100.0, 0.0, 0.0, 0), 1, "not even a maximum of 0");
        assert_eq!(columns(412.0, 200.0, 12.0, 6), 2, "exactly two");
        assert_eq!(columns(411.0, 200.0, 12.0, 6), 1);
        assert_eq!(columns(5000.0, 200.0, 12.0, 6), 6, "at most the maximum");
    }

    #[test]
    fn columns_and_gaps_take_the_whole_width() {
        for width in [100.0, 333.3, 640.0, 1228.0, 2000.0] {
            for n in 1..=7 {
                let each = column_width(width, n, GAP);
                let all = each * n as f32 + GAP * (n - 1) as f32;
                assert!((all - width).abs() < 0.01, "{width} {n}: {all}");
            }
        }
        assert_eq!(column_width(10.0, 3, GAP), 0.0, "never below 0");
        assert_eq!(column_width(100.0, 0, GAP), 100.0, "0 columns is one");
    }

    #[test]
    fn the_list_stays_between_its_limits_and_never_wider_than_the_details() {
        assert_eq!(list_width(1400.0, 320.0), 320.0);
        assert_eq!(list_width(1400.0, 100.0), LIST_LEAST);
        assert_eq!(list_width(1400.0, 900.0), LIST_MOST);
        let width = 600.0;
        let list = list_width(width, 480.0);
        assert!(list <= width - list - 2.0 * PANE_GAP - 1.0, "{list}");
    }

    #[test]
    fn only_visible_rows_are_counted() {
        assert_eq!(visible(0.0, 100.0, 0.0, 50.0, 1000), 0..4);
        assert_eq!(visible(500.0, 600.0, 0.0, 50.0, 1000), 9..14);
        assert_eq!(visible(0.0, 100.0, 0.0, 50.0, 2), 0..2);
        assert_eq!(visible(0.0, 100.0, 500.0, 50.0, 10), 0..2, "below, only the one more");
    }

    #[test]
    fn a_split_shows_both_panes_whole() {
        let mut window = Window::new(Preset::Mac, "en", Vec2::new(1200.0, 700.0));
        for _ in 0..3 {
            window.frame(vec![], |ui, _, _| {
                assert_eq!(Class::of_ui(ui), Class::Wide);
                split(ui, "test", LIST, |ui| ui.label("The list"), |ui| ui.label("The details of it"));
            });
        }
        window.assert_fits("split");
        let (list, detail) = (window.place("The list"), window.place("The details of it"));
        assert!(list.right() < LIST && detail.left() > LIST, "{list:?} {detail:?}");
        assert!(detail.right() < 1200.0);
    }

    #[test]
    fn a_cut_makes_the_higher_column_as_low_as_it_can_be() {
        assert_eq!(balance_cut(&[], GAP), 0);
        assert_eq!(balance_cut(&[100.0], GAP), 1, "one group stays in the first column");
        assert_eq!(balance_cut(&[100.0, 100.0], GAP), 1);
        // One tall group alone, the small ones together.
        assert_eq!(balance_cut(&[400.0, 100.0, 100.0, 100.0], GAP), 1);
        assert_eq!(balance_cut(&[100.0, 100.0, 100.0, 400.0], GAP), 3);
        assert_eq!(balance_cut(&[100.0, 100.0, 100.0, 100.0], GAP), 2);
        // The gaps count: 3 small ones with their gaps are higher than 300.
        assert_eq!(balance_cut(&[100.0, 100.0, 100.0, 305.0], 20.0), 3);
        assert_eq!(balance_cut(&[100.0, 100.0, 100.0, 305.0], 0.0), 3);
        assert_eq!(balance_cut(&[50.0, 50.0, 50.0, 300.0, 50.0], 0.0), 3);
    }

    #[test]
    fn the_part_beside_stays_next_to_a_short_main_part() {
        assert_eq!(beside_widths(1200.0, 640.0, 300.0), (640.0, 300.0));
        assert_eq!(beside_widths(1200.0, f32::INFINITY, 300.0), (1200.0 - 300.0 - GAP, 300.0));
        let (main, side) = beside_widths(500.0, f32::INFINITY, 300.0);
        assert!(side <= main && (main + side + GAP - 500.0).abs() < 0.01, "{main} {side}");
        assert_eq!(beside_widths(0.0, 100.0, 300.0), (0.0, 0.0));
    }

    #[test]
    fn balanced_groups_are_in_two_columns_of_about_the_same_height() {
        let mut window = Window::new(Preset::Mac, "en", Vec2::new(1200.0, 900.0));
        let heights = [300.0, 60.0, 60.0, 60.0, 60.0];
        for _ in 0..4 {
            window.frame(vec![], |ui, _, _| {
                balanced(ui, heights.len(), |ui, n| {
                    ui.label(format!("Group {n}"));
                    ui.add_space(heights[n]);
                });
            });
        }
        let place = |n: usize| window.place(&format!("Group {n}"));
        assert!(place(0).left() < 100.0 && place(1).left() > 500.0, "{:?} {:?}", place(0), place(1));
        assert!((2..5).all(|n| (place(n).left() - place(1).left()).abs() < 0.5));
        assert!((2..5).all(|n| place(n).top() > place(n - 1).top()), "in their order");

        // Narrower, one below the other.
        let mut window = Window::new(Preset::Mac, "en", Vec2::new(700.0, 2000.0));
        for _ in 0..3 {
            window.frame(vec![], |ui, _, _| {
                balanced(ui, heights.len(), |ui, n| {
                    ui.label(format!("Group {n}"));
                    ui.add_space(heights[n]);
                });
            });
        }
        let place = |n: usize| window.place(&format!("Group {n}"));
        assert!((1..5).all(|n| place(n).left() == place(0).left() && place(n).top() > place(n - 1).top() + 50.0));
    }

    #[test]
    fn tiles_fill_rows_and_the_next_row_is_below_the_highest() {
        let mut window = Window::new(Preset::Mac, "en", Vec2::new(800.0, 600.0));
        window.frame(vec![], |ui, _, _| {
            tiles(ui, 4, 240.0, 3, |ui, n| {
                ui.label(format!("Tile {n}"));
                ui.add_space(if n == 1 { 100.0 } else { 10.0 });
            });
            ui.label("Below");
        });
        let place = |text: &str| window.place(text);
        let (a, b, c, d) = (place("Tile 0"), place("Tile 1"), place("Tile 2"), place("Tile 3"));
        assert!(a.top() == b.top() && b.top() == c.top() && a.left() < b.left() && b.left() < c.left());
        assert!(d.left() == a.left() && d.top() > b.bottom() + 100.0, "{d:?} {b:?}");
        assert!(place("Below").top() > d.bottom());
    }

    #[test]
    fn two_from_a_width_is_side_by_side_inside_a_card() {
        let mut window = Window::new(Preset::Mac, "en", Vec2::new(700.0, 400.0));
        window.frame(vec![], |ui, _, _| {
            two_from(ui, 560.0, GAP, |ui| ui.label("Left one"), |ui| ui.label("Right one"));
        });
        let (left, right) = (window.place("Left one"), window.place("Right one"));
        assert!(left.top() == right.top() && right.left() > 300.0, "{left:?} {right:?}");
        let mut window = Window::new(Preset::Mac, "en", Vec2::new(500.0, 400.0));
        window.frame(vec![], |ui, _, _| {
            two_from(ui, 560.0, GAP, |ui| ui.label("Left one"), |ui| ui.label("Right one"));
        });
        assert!(window.place("Right one").top() > window.place("Left one").bottom());
    }

    #[test]
    fn a_grid_draws_only_the_rows_that_can_be_seen() {
        let size = Vec2::new(900.0, 620.0);
        let mut window = Window::new(Preset::Mac, "en", size);
        let mut drawn = Vec::new();
        let mut height = 0.0;
        for _ in 0..3 {
            drawn.clear();
            height = window.frame(vec![], |ui, t, _| {
                let top = ui.cursor().top();
                grid(ui, t, 2000, 200.0, |ui, index| {
                    drawn.push(index);
                    ui.label(format!("Card {index}"));
                    ui.add_space(30.0);
                });
                ui.cursor().top() - top - ui.spacing().item_spacing.y
            });
        }
        let n = columns(900.0, 200.0, GAP, usize::MAX);
        assert_eq!(n, 4);
        assert!(window.shows("Card 0") && !window.shows("Card 1999"));
        assert!(drawn.len() < 40 && drawn.len() % n == 0, "{}", drawn.len());
        // The cards of a row are as high as each other.
        let cards: Vec<Rect> =
            window.fills.iter().filter(|(_, fill)| *fill == window.t.card).map(|(r, _)| *r).collect();
        assert_eq!(cards.len(), drawn.len());
        let row = cards[0].height();
        assert!(cards.iter().all(|card| card.height() == row) && row > 40.0, "{row}");
        let rows = 2000 / n;
        assert!((height - (rows as f32 * (row + GAP) - GAP)).abs() < 1.0, "{height}");
    }
}
