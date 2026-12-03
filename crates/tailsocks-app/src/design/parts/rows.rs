//! Groups of settings: rows in one card, with thin lines between them. A row has a title, at most one short line, and what can
//! be changed. Everything else is behind its "i".

use std::sync::Arc;

use eframe::egui::text::LayoutJob;
use eframe::egui::{
    Align, Button, Color32, CornerRadius, Galley, Layout, Painter, Rect, Response, Role, Sense, Stroke, StrokeKind,
    TextStyle, Ui, UiBuilder, Vec2, WidgetInfo, pos2, vec2,
};

use super::mark::mark;
use super::{
    ICON_GAP, MARK, MARK_GAP, clean, combo, focus_ring, framed, info, lines, paint_mark, segments, selectable, title,
};
use crate::design::{Icon, OsIcon, Tokens, Tone, motion};
use crate::i18n::I18n;

/// The size of a switch on Windows and Linux. See [`switch_size`].
pub const SWITCH: Vec2 = vec2(38.0, 20.0);
/// The ToggleSwitch of WinUI.
pub const FLUENT_SWITCH: Vec2 = vec2(40.0, 20.0);

const PAD: Vec2 = vec2(12.0, 8.0);
const ICON: f32 = 20.0;
/// Between the text, the "i" and the control.
const GAP: f32 = 8.0;
/// A control that would leave less for the text is below it.
const LEAST_TEXT: f32 = 170.0;
/// Such a small control is always next to the text.
const SMALL: f32 = 48.0;
/// A drop-down list is so wide, and segments are not wider than `SEGMENTS`.
const LIST: f32 = 180.0;
const SEGMENTS: f32 = 260.0;

/// What a row says. The variants of [`Group`] add what can be changed.
#[derive(Clone, Copy)]
pub struct Row<'a> {
    icon: Option<Icon>,
    /// Instead of `icon`: the system of a device.
    os: Option<OsIcon>,
    title: &'a str,
    tone: Tone,
    line: &'a str,
    info: &'a str,
    blocked: Option<&'a str>,
    inline: bool,
}

impl<'a> Row<'a> {
    /// In its group no other row has this title: its ID comes from it.
    pub fn new(title: &'a str) -> Row<'a> {
        Row { icon: None, os: None, title, tone: Tone::Plain, line: "", info: "", blocked: None, inline: false }
    }

    pub fn icon(self, icon: Icon) -> Row<'a> {
        Row { icon: Some(icon), ..self }
    }

    /// The icon of the system that a device runs.
    pub fn os_icon(self, os: OsIcon) -> Row<'a> {
        Row { os: Some(os), ..self }
    }

    /// One short line: the value or the state now, and no explanation.
    pub fn line(self, line: &'a str) -> Row<'a> {
        Row { line, ..self }
    }

    /// The same with the mark of a state. Its words must say the same.
    pub fn state(self, tone: Tone, line: &'a str) -> Row<'a> {
        Row { tone, line, ..self }
    }

    /// The whole description, see [`super::info`]. Empty is none.
    pub fn info(self, info: &'a str) -> Row<'a> {
        Row { info, ..self }
    }

    /// A list to choose from stays next to the title, takes the rest of the
    /// row and ends at its right edge, whatever the width. For a narrow
    /// popover, where it would otherwise be below.
    pub fn inline(self) -> Row<'a> {
        Row { inline: true, ..self }
    }

    /// Why it cannot be changed now, or `None` if it can. It replaces the line,
    /// and the description can still be opened.
    pub fn blocked(self, why: Option<&'a str>) -> Row<'a> {
        debug_assert!(why != Some(""), "{:?} does not say why it is blocked", self.title);
        Row { blocked: why, ..self }
    }

    /// What is in the line, and what is behind the "i". A line that is cut off
    /// is there as a whole too, so nothing is lost. Empty has no "i".
    fn texts(&self, cut: bool) -> (Tone, &'a str, String) {
        let (tone, line) = self.blocked.map_or((self.tone, self.line), |why| (Tone::Info, why));
        let parts = [if cut { line } else { "" }, self.info];
        let parts: Vec<&str> = parts.into_iter().filter(|part| !part.is_empty()).collect();
        (tone, line, parts.join("\n"))
    }
}

/// How wide the text is, and whether the control is below it.
#[derive(Clone, Copy, Debug, PartialEq)]
struct Place {
    text: f32,
    below: bool,
}

/// `control` is its width, or 0 without one.
fn place(width: f32, icon: bool, info: bool, control: f32) -> Place {
    place_in(width, icon, info, control, false)
}

/// As [`place`], and with `inline` the control is never below.
fn place_in(width: f32, icon: bool, info: bool, control: f32, inline: bool) -> Place {
    place_with(PAD.x, width, icon, info, control, inline)
}

/// With the space at the sides of the row, which a card of Fluent has more of.
fn place_with(pad: f32, width: f32, icon: bool, info: bool, control: f32, inline: bool) -> Place {
    let icon = if icon { ICON + ICON_GAP } else { 0.0 };
    let info = if info { info::SIZE + GAP } else { 0.0 };
    let whole = width - 2.0 * pad - icon - info;
    let beside = whole - if control > 0.0 { control + GAP } else { 0.0 };
    let below = !inline && control > SMALL && beside < LEAST_TEXT;
    Place { text: (if below { whole } else { beside }).max(1.0), below }
}

/// Of the line. What is wrong or not known needs its reason too.
fn most_rows(tone: Tone) -> usize {
    if matches!(tone, Tone::Warn | Tone::Bad | Tone::Unknown) { 2 } else { 1 }
}

/// What a row of a SettingsCard of WinUI measures: the space around its
/// texts, between the two lines, and the least height. Other looks keep the
/// rows of one card with lines between them.
#[derive(Clone, Copy, Debug, PartialEq)]
struct Metrics {
    pad: Vec2,
    line_gap: f32,
    min: f32,
    /// Between two cards. 0 where all rows are in one.
    between: f32,
}

/// `has_line`: the row has a second line, which makes its card higher.
fn metrics(t: &Tokens, has_line: bool) -> Metrics {
    if t.is_fluent() {
        // 20 for the title and 16 for the line, so 48 and 68 with the space.
        Metrics { pad: vec2(16.0, if has_line { 16.0 } else { 14.0 }), line_gap: 0.0, min: 48.0, between: 3.0 }
    } else {
        Metrics { pad: PAD, line_gap: 2.0, min: t.control + PAD.y, between: 0.0 }
    }
}

/// The rows of a [`setting_group`], in their order.
pub struct Group<'a> {
    ui: &'a mut Ui,
    t: &'a Tokens,
    i18n: &'a I18n,
    rows: usize,
}

/// A row that has its place and its text.
struct Drawn<'a> {
    response: Response,
    /// Where the control is. It has at most the size that was asked for.
    control: Rect,
    can: bool,
    line: &'a str,
}

impl Drawn<'_> {
    /// For a screen reader, the line belongs to the control.
    fn describe(&self, control: &Response) {
        if !self.line.is_empty() {
            control.ctx.accesskit_node_builder(control.id, |node| node.set_description(self.line));
        }
    }
}

/// A short heading, or none if it is empty, and a card with rows. Two groups
/// with the same heading need their own `push_id`.
pub fn setting_group<R>(ui: &mut Ui, t: &Tokens, i18n: &I18n, heading: &str, rows: impl FnOnce(&mut Group) -> R) -> R {
    if !heading.is_empty() {
        title(ui, t, heading);
    }
    let card = |ui: &mut Ui| {
        if t.is_fluent() {
            // Each row is a card of its own.
            ui.set_width(ui.available_width());
            ui.spacing_mut().item_spacing.y = 0.0;
            return rows(&mut Group { ui, t, i18n, rows: 0 });
        }
        framed(ui, t, (t.card, 0), |ui| {
            ui.spacing_mut().item_spacing.y = 0.0;
            rows(&mut Group { ui, t, i18n, rows: 0 })
        })
    };
    ui.push_id(heading, card).inner
}

impl Group<'_> {
    /// Draws everything but the control, whose size is `control`.
    fn start<'r>(&mut self, row: &Row<'r>, control: Vec2, clickable: bool) -> Drawn<'r> {
        let (t, width) = (self.t, self.ui.available_width());
        let can = row.blocked.is_none() && self.ui.is_enabled();
        let font = |style: TextStyle| style.resolve(self.ui.style());
        let (body, small) = (font(TextStyle::Body), font(TextStyle::Small));
        let m = metrics(t, !row.line.is_empty() || row.blocked.is_some());
        let lay = |info: bool| -> (Place, Option<Arc<Galley>>) {
            let place = place_with(m.pad.x, width, row.icon.is_some() || row.os.is_some(), info, control.x, row.inline);
            let (tone, line, _) = row.texts(false);
            let mark = if tone == Tone::Plain { 0.0 } else { MARK + MARK_GAP };
            let job = LayoutJob::simple_singleline(clean(line), small.clone(), t.weak);
            let (painter, rows) = (self.ui.painter(), most_rows(tone));
            (place, (!line.is_empty()).then(|| lines(painter, job, (place.text - mark).max(1.0), rows)))
        };
        let is_cut = |line: &Option<Arc<Galley>>| line.as_ref().is_some_and(|line| line.elided);
        let (mut place, mut line) = lay(!row.info.is_empty());
        let (tone, words, more) = row.texts(is_cut(&line));
        if row.info.is_empty() && !more.is_empty() {
            (place, line) = lay(true); // now there is an "i" too
        }
        let color = if can { t.text } else { t.weak };
        let heading = self.ui.painter().layout(clean(row.title), body, color, place.text);

        let words_height = heading.size().y + line.as_ref().map_or(0.0, |line| line.size().y.max(MARK) + m.line_gap);
        let button = if more.is_empty() { 0.0 } else { info::SIZE };
        let beside = if place.below { 0.0 } else { control.y };
        let first = words_height.max(ICON).max(button).max(beside);
        let below = if place.below { control.y + GAP } else { 0.0 };
        let height = (first + below + 2.0 * m.pad.y).max(m.min).ceil();
        if self.rows > 0 {
            self.ui.add_space(m.between);
        }
        let (_, rect) = self.ui.allocate_space(vec2(width, height));
        let id = self.ui.make_persistent_id(("setting", row.title));
        let response = self.ui.interact(rect, id, if can && clickable { Sense::click() } else { Sense::hover() });
        if response.gained_focus() {
            response.scroll_to_me(None);
        }

        let feel = motion::feel(t);
        let hover = motion::hover_with(self.ui.ctx(), id, response.hovered() && clickable && can, &feel);
        let painter = self.ui.painter();
        if t.is_fluent() {
            // A card of its own: its fill, a line round it, a little lighter under the pointer.
            let f = &t.fluent;
            let round = CornerRadius::same(t.card_radius);
            painter.rect(
                rect,
                round,
                motion::mix(f.card, f.control_hover, hover),
                Stroke::new(1.0, f.card_stroke),
                StrokeKind::Inside,
            );
        } else {
            if hover > 0.0 {
                let round = CornerRadius::same(t.card_radius.saturating_sub(3));
                painter.rect_filled(rect.shrink(3.0), round, motion::mix(t.card, t.hover, hover));
            }
            if self.rows > 0 {
                painter.hline(rect.x_range().shrink(PAD.x), rect.top(), Stroke::new(1.0, t.stroke));
            }
        }
        self.rows += 1;
        mark(self.ui, t, rect.shrink(2.0), row.title);
        let middle = rect.center().y - below / 2.0;
        let mut left = rect.left() + m.pad.x;
        if row.icon.is_some() || row.os.is_some() {
            let at = Rect::from_center_size(pos2(left + ICON / 2.0, middle), Vec2::splat(ICON));
            let color = if can { t.icon } else { t.weak };
            match (row.icon, row.os) {
                (Some(icon), _) => icon.paint(painter, at, color),
                (None, Some(os)) => os.paint(painter, at.shrink(2.0), color),
                (None, None) => {}
            }
            left += ICON + ICON_GAP;
        }
        let top = middle - words_height / 2.0;
        let under = top + heading.size().y + m.line_gap;
        painter.galley(pos2(left, top), heading, color);
        if let Some(line) = line {
            let (height, mut at) = (line.size().y.max(MARK), left);
            if tone != Tone::Plain {
                let mark = Rect::from_min_size(pos2(left, under + (height - MARK) / 2.0), Vec2::splat(MARK));
                paint_mark(painter, t, mark, tone);
                at = mark.right() + MARK_GAP;
            }
            painter.galley(pos2(at, under + (height - line.size().y) / 2.0), line, t.weak);
        }

        let right = rect.right() - m.pad.x;
        let control = if place.below {
            let size = vec2(control.x.min(right - left), control.y);
            Rect::from_min_size(pos2(left, middle + first / 2.0 + GAP), size)
        } else {
            Rect::from_center_size(pos2(right - control.x / 2.0, middle), control)
        };
        if !more.is_empty() {
            let end = if place.below || control.width() == 0.0 { right } else { control.left() - GAP };
            let at = Rect::from_center_size(pos2(end - info::SIZE / 2.0, middle), Vec2::splat(info::SIZE));
            info::info_at(self.ui, t, self.i18n, (at, id.with("info")), row.title, &more);
        }
        if !clickable {
            let name = [row.title, words].into_iter().filter(|text| !text.is_empty()).collect::<Vec<_>>().join(", ");
            response.widget_info(|| WidgetInfo::labeled(Role::Label, true, &name));
        }
        Drawn { response, control, can, line: words }
    }

    /// Draws a control at its place.
    fn control<R>(&mut self, drawn: &Drawn, content: impl FnOnce(&mut Ui) -> R) -> R {
        let builder = UiBuilder::new().scope_id(drawn.response.id.with("control")).max_rect(drawn.control);
        // It must not move what comes after it, so it is no scope.
        let mut ui = self.ui.new_child(builder.layout(Layout::left_to_right(Align::Center)));
        if !drawn.can {
            ui.disable();
        }
        content(&mut ui)
    }

    /// Something that is on or off. All of the row can be clicked. It shows
    /// `on`, which changes with a click: give it what the layer says.
    pub fn switch(&mut self, row: Row, on: &mut bool) -> Response {
        let drawn = self.start(&row, switch_size(self.t), true);
        let mut response = drawn.response.clone();
        if response.clicked() {
            *on = !*on;
            response.mark_changed();
        }
        let now = *on;
        response.widget_info(|| WidgetInfo::selected(Role::Switch, drawn.can, now, row.title));
        drawn.describe(&response);
        let mut painter = self.ui.painter().clone();
        if !drawn.can {
            painter.multiply_opacity(0.5);
        }
        let feel = motion::feel(self.t);
        let moved = motion::toggle_with(self.ui.ctx(), drawn.response.id, now, &feel);
        let (pressed, hovered) = (drawn.can && response.is_pointer_button_down_on(), drawn.can && response.hovered());
        // The knob grows and stretches over a moment, unless motion is off.
        let id = drawn.response.id;
        let reach = Reach {
            hover: motion::toggle_with(self.ui.ctx(), id.with("knob hover"), hovered || pressed, &feel),
            press: motion::toggle_with(self.ui.ctx(), id.with("knob press"), pressed, &feel),
        };
        paint_switch_moving(&painter, self.t, drawn.control, moved, Press::of(pressed, hovered), reach);
        if response.has_focus() {
            focus_ring(self.ui.painter(), self.t, drawn.control, (drawn.control.height() / 2.0) as u8);
        }
        response
    }

    /// One of several values: segments if there are few short ones, and else a
    /// drop-down list. If `current` is none of them, nothing looks chosen.
    /// Returns another value if it was clicked.
    pub fn choice<T: Clone + PartialEq>(&mut self, row: Row, current: &T, all: &[(T, String)]) -> Option<T> {
        let t = self.t;
        let chosen = all.iter().position(|(value, _)| value == current);
        let widths: f32 = all.iter().map(|(_, text)| button_width(self.ui, text) + 2.0).sum();
        let few = (2..=3).contains(&all.len()) && widths <= SEGMENTS;
        let list = if row.inline { self.inline_width(&row) } else { LIST };
        let drawn = self.start(&row, vec2(if few { widths } else { list }, t.control), false);
        let clicked = self.control(&drawn, |ui| {
            if few {
                let all: Vec<_> = all.iter().enumerate().map(|(n, (_, text))| (n, text.clone())).collect();
                return segments(ui, t, chosen.unwrap_or(all.len()), &all);
            }
            let mut clicked = None;
            let name = chosen.map_or("", |n| all[n].1.as_str());
            let list = combo(t, "choice", drawn.control.width()).selected_text(name).show_ui(ui, |ui| {
                for (n, (_, text)) in all.iter().enumerate() {
                    if selectable(ui, t, chosen == Some(n), text).clicked() {
                        clicked = Some(n);
                    }
                }
            });
            let list = list.response.accessible_name(row.title);
            drawn.describe(&list);
            clicked
        });
        clicked.filter(|n| Some(*n) != chosen).map(|n| all[n].0.clone())
    }

    /// What an inline row leaves for its list: all but the title and the gaps.
    fn inline_width(&self, row: &Row) -> f32 {
        let font = TextStyle::Body.resolve(self.ui.style());
        let title = self.ui.painter().layout_no_wrap(clean(row.title), font, Color32::WHITE).size().x;
        let icon = if row.icon.is_some() || row.os.is_some() { ICON + ICON_GAP } else { 0.0 };
        (self.ui.available_width() - 2.0 * metrics(self.t, false).pad.x - icon - title.ceil() - 2.0 * GAP).max(100.0)
    }

    /// A value, which is the line, with a button that changes it.
    pub fn button(&mut self, row: Row, text: &str) -> Response {
        self.button_if(true, row, text)
    }

    /// The same. If it is not possible now, the line stays, because it says
    /// what is so. Use [`Row::blocked`] if it has to say why.
    pub fn button_if(&mut self, can: bool, row: Row, text: &str) -> Response {
        let size = vec2(button_width(self.ui, text), self.t.control);
        let drawn = self.start(&row, size, false);
        let button = Button::new(text).truncate().min_size(vec2(drawn.control.width(), 0.0));
        let response = self.control(&drawn, |ui| ui.add_enabled(can, button));
        let response = response.accessible_name(format!("{text}: {}", row.title));
        drawn.describe(&response);
        response
    }

    /// Opens a page, so all of the row is a button. What is blocked cannot be
    /// opened.
    pub fn link(&mut self, row: Row) -> Response {
        let drawn = self.start(&row, Vec2::splat(MARK), true);
        drawn.response.widget_info(|| WidgetInfo::labeled(Role::Button, drawn.can, row.title));
        drawn.describe(&drawn.response);
        let color = if drawn.can { self.t.weak } else { self.t.weak.gamma_multiply(0.5) };
        Icon::Next.paint(self.ui.painter(), drawn.control, color);
        if drawn.response.has_focus() {
            let radius = self.t.card_radius.saturating_sub(4);
            focus_ring(self.ui.painter(), self.t, drawn.response.rect.shrink(4.0), radius);
        }
        drawn.response
    }

    /// Only says something.
    pub fn fact(&mut self, row: Row) {
        self.start(&row, Vec2::ZERO, false);
    }

    /// Another control, such as a field, which gets at most this width. Name
    /// it with [`Response::accessible_name`].
    pub fn custom<R>(&mut self, row: Row, width: f32, content: impl FnOnce(&mut Ui) -> R) -> R {
        let drawn = self.start(&row, vec2(width, self.t.control), false);
        self.control(&drawn, content)
    }
}

/// As wide as egui makes a button with this text.
fn button_width(ui: &Ui, text: &str) -> f32 {
    let font = TextStyle::Button.resolve(ui.style());
    let words = ui.painter().layout_no_wrap(text.to_owned(), font, eframe::egui::Color32::WHITE).size().x;
    (words + 2.0 * ui.spacing().button_padding.x + 2.0).ceil()
}

/// How big a switch is: the proportions of the system's own.
pub fn switch_size(t: &Tokens) -> Vec2 {
    match (t.is_mac(), t.new_mac) {
        (true, true) => vec2(32.0, 18.0),
        (true, false) => vec2(26.0, 15.0),
        _ if t.is_fluent() => FLUENT_SWITCH,
        _ => SWITCH,
    }
}

/// What the pointer does to a switch.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Press {
    #[default]
    Rest,
    Hover,
    Pressed,
}

impl Press {
    pub fn of(pressed: bool, hovered: bool) -> Press {
        match (pressed, hovered) {
            (true, _) => Press::Pressed,
            (false, true) => Press::Hover,
            _ => Press::Rest,
        }
    }

    /// The knob of a ToggleSwitch: 12 points round, 14 under the pointer, and
    /// 17 wide and 14 high while it is pressed.
    pub fn knob(self) -> Vec2 {
        match self {
            Press::Rest => vec2(12.0, 12.0),
            Press::Hover => vec2(14.0, 14.0),
            Press::Pressed => vec2(17.0, 14.0),
        }
    }
}

/// How far the pointer has got to a switch, each from 0 to 1: the knob is
/// 12 points at 0 and 14 at the end of `hover`, and stretches to 17 wide
/// with `press`.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Reach {
    pub hover: f32,
    pub press: f32,
}

impl Reach {
    /// What a state is at its end.
    pub fn of(press: Press) -> Reach {
        match press {
            Press::Rest => Reach { hover: 0.0, press: 0.0 },
            Press::Hover => Reach { hover: 1.0, press: 0.0 },
            Press::Pressed => Reach { hover: 1.0, press: 1.0 },
        }
    }

    /// The knob between its states.
    pub fn knob(self) -> Vec2 {
        let (rest, hover, pressed) = (Press::Rest.knob(), Press::Hover.knob(), Press::Pressed.knob());
        let grown = rest + (hover - rest) * self.hover.clamp(0.0, 1.0);
        grown + (pressed - hover) * self.press.clamp(0.0, 1.0)
    }
}

/// The inset of the knob from the end of the track.
const KNOB_INSET: f32 = 4.0;

/// Where the knob of a ToggleSwitch is: `moved` is 0 off and 1 on. Its end
/// that goes ahead is the same distance from the end of the track in each
/// state.
pub fn knob_rect(track: Rect, moved: f32, press: Press) -> Rect {
    knob_rect_at(track, moved, Reach::of(press))
}

/// The same while the knob is still changing its size.
pub fn knob_rect_at(track: Rect, moved: f32, reach: Reach) -> Rect {
    let size = reach.knob();
    let (off, on) = (track.left() + KNOB_INSET + size.x / 2.0, track.right() - KNOB_INSET - size.x / 2.0);
    let x = off + (on - off) * moved.clamp(0.0, 1.0);
    Rect::from_center_size(pos2(x, track.center().y), size)
}

/// A switch, without what makes it one for the mouse and a screen reader.
/// `moved` is 0 when it is off and 1 when it is on, and in between while it
/// changes, see [`motion::toggle`].
pub fn paint_switch(painter: &Painter, t: &Tokens, track: Rect, moved: f32) {
    paint_switch_in(painter, t, track, moved, Press::Rest);
}

/// The same with what the pointer does to it, which only Fluent draws.
pub fn paint_switch_in(painter: &Painter, t: &Tokens, track: Rect, moved: f32, press: Press) {
    paint_switch_moving(painter, t, track, moved, press, Reach::of(press));
}

/// The same with a knob that is on its way to the size of `press`.
pub fn paint_switch_moving(painter: &Painter, t: &Tokens, track: Rect, moved: f32, press: Press, reach: Reach) {
    let moved = moved.clamp(0.0, 1.0);
    if t.is_fluent() {
        return paint_fluent_switch(painter, t, track, moved, press, reach);
    }
    let height = track.height();
    let round = CornerRadius::same((height / 2.0).round() as u8);
    let reach = track.width() / 2.0 - height / 2.0;
    let center = track.center() + vec2((moved * 2.0 - 1.0) * reach, 0.0);
    let line = Stroke::new(1.0, t.weak.gamma_multiply(1.0 - moved));
    if t.is_mac() {
        // A grey track and a white knob, as the system draws them.
        let off = motion::mix(t.card, t.text, 0.18);
        painter.rect_filled(track, round, motion::mix(off, t.accent, moved));
        painter.rect_stroke(track, round, line, StrokeKind::Inside);
        painter.circle_filled(center, height / 2.0 - 2.0, Color32::WHITE);
    } else {
        painter.rect_filled(track, round, motion::mix(Color32::TRANSPARENT, t.accent, moved));
        painter.rect_stroke(track, round, line, StrokeKind::Inside);
        let (off, on) = (height * 0.3, height * 0.35);
        painter.circle_filled(center, off + (on - off) * moved, motion::mix(t.weak, t.on_accent, moved));
    }
}

/// Off: only its line, with a knob that is grey. On: the accent, and a knob
/// in the colour that is on an accent.
fn paint_fluent_switch(painter: &Painter, t: &Tokens, track: Rect, moved: f32, press: Press, reach: Reach) {
    let f = &t.fluent;
    let round = CornerRadius::same((track.height() / 2.0).round() as u8);
    let accent = match press {
        Press::Rest => f.accent,
        Press::Hover => f.accent_hover,
        Press::Pressed => f.accent_pressed,
    };
    let off = match press {
        Press::Rest => f.control_alt,
        Press::Hover => f.control_hover,
        Press::Pressed => f.control_pressed,
    };
    painter.rect_filled(track, round, motion::mix(off, accent, moved));
    // The line of a switch that is off goes away as it turns on.
    painter.rect_stroke(
        track,
        round,
        Stroke::new(1.0, motion::mix(f.strong_stroke, accent, moved)),
        StrokeKind::Inside,
    );
    let knob = knob_rect_at(track, moved, reach);
    let color = motion::mix(f.text_secondary, f.text_on(accent), moved);
    painter.rect_filled(knob, CornerRadius::same((knob.height() / 2.0).round() as u8), color);
}

#[cfg(test)]
pub(super) mod probe;

#[cfg(test)]
mod tests {
    use eframe::egui::Key;
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, USUAL, Window, key, middle, press};
    use super::*;

    /// The fill of a row under the pointer, and a switch, move to their end:
    /// without motion they are there at once.
    #[test]
    fn a_row_and_a_switch_move_to_their_end_unless_motion_is_off() {
        use super::super::rows::probe::Probe;
        use eframe::egui::Event;
        for moving in [true, false] {
            let probe = Probe::new(Preset::Mac, moving);
            let mut draw = |ui: &mut Ui, t: &Tokens| {
                let i18n = I18n::new(Some("en"));
                setting_group(ui, t, &i18n, "", |group| group.link(Row::new("Open")).rect)
            };
            let row = probe.frame(vec![], &mut draw).0;
            probe.settle(&mut draw);
            let rest = probe.settle(&mut draw);
            let first = probe.frame(vec![Event::PointerMoved(row.center())], &mut draw).1;
            let hovered = probe.settle(&mut draw);
            assert_ne!(rest, hovered, "CONTROL: the hover fill is drawn");
            assert_eq!(first == hovered, !moving, "row, moving: {moving}");

            let probe = Probe::new(Preset::Mac, moving);
            let on = std::cell::Cell::new(false);
            let mut draw = |ui: &mut Ui, t: &Tokens| {
                let i18n = I18n::new(Some("en"));
                setting_group(ui, t, &i18n, "", |group| _ = group.switch(Row::new("Kill switch"), &mut on.get()));
            };
            let off = probe.settle(&mut draw);
            on.set(true);
            let first = probe.frame(vec![], &mut draw).1;
            let second = probe.frame(vec![], &mut draw).1;
            let end = probe.settle(&mut draw);
            assert_ne!(off, end, "CONTROL: it changes");
            assert_eq!(first == end, !moving, "switch, moving: {moving}");
            assert!(moving || second == end);
        }
    }

    #[test]
    fn a_wide_control_goes_below_a_text_that_would_be_too_narrow() {
        let wide = place(500.0, true, true, LIST);
        assert!(!wide.below && wide.text >= LEAST_TEXT, "{wide:?}");
        let narrow = place(300.0, true, true, LIST);
        assert!(narrow.below && narrow.text > 200.0, "{narrow:?}");
        assert!(!place(150.0, true, true, SWITCH.x).below, "a switch is always next to its text");
        assert_eq!(place(300.0, false, false, 0.0), Place { text: 300.0 - 2.0 * PAD.x, below: false });
        assert_eq!(place(1.0, true, true, LIST).text, 1.0);
        assert!(place(300.0, true, false, 0.0).text > place(300.0, true, true, 0.0).text);
    }

    #[test]
    fn the_reason_replaces_the_line_and_nothing_is_lost() {
        let row = Row::new("Title").state(Tone::Good, "Works").info("Why and how");
        assert_eq!(row.texts(false), (Tone::Good, "Works", "Why and how".into()));
        assert_eq!(row.texts(true).2, "Works\nWhy and how");
        let blocked = row.blocked(Some("Stop the account first"));
        assert_eq!(blocked.texts(false), (Tone::Info, "Stop the account first", "Why and how".into()));
        assert_eq!(blocked.texts(true).2, "Stop the account first\nWhy and how");
        assert_eq!(row.blocked(None).texts(false).1, "Works");
        assert_eq!(Row::new("Title").texts(true), (Tone::Plain, "", String::new()), "without an i");
    }

    fn click(window: &mut Window, name: &str, mut draw: impl FnMut(&mut Ui, &Tokens, &I18n)) {
        (0..3).for_each(|_| window.frame(vec![], &mut draw));
        let pos = middle(window.named(name));
        press(pos).into_iter().for_each(|event| window.frame(vec![event], &mut draw));
        (0..3).for_each(|_| window.frame(vec![], &mut draw));
    }

    #[test]
    fn a_switch_changes_with_its_row_but_not_with_its_description() {
        for (why, changed) in [(None, true), (Some("The account is stopped"), false)] {
            let mut window = Window::new(Preset::Mac, "en", SMALLEST);
            let mut on = false;
            let mut draw = |ui: &mut Ui, t: &Tokens, i18n: &I18n| {
                setting_group(ui, t, i18n, "Group", |group| {
                    group.switch(Row::new("Kill switch").info("Why and how").blocked(why), &mut on);
                });
            };
            click(&mut window, "More about “Kill switch”", &mut draw);
            assert!(window.shows("Why and how"), "also if it is blocked");
            assert_eq!(window.shows("The account is stopped"), !changed);
            click(&mut window, "More about “Kill switch”", &mut draw);
            assert!(!window.shows("Why and how"));
            let node = window.named("Kill switch");
            assert_eq!((node.role(), node.is_disabled(), node.description()), (Role::Switch, !changed, why));
            click(&mut window, "Kill switch", &mut draw);
            assert_eq!(on, changed);
        }
    }

    #[test]
    fn the_keyboard_reaches_every_control_and_its_description() {
        let mut window = Window::new(Preset::Fluent, "en", USUAL);
        let (mut on, mut opened) = (false, 0);
        let mut draw = |ui: &mut Ui, t: &Tokens, i18n: &I18n| {
            setting_group(ui, t, i18n, "", |group| {
                group.switch(Row::new("One").info("About one"), &mut on);
                opened += usize::from(group.link(Row::new("Two")).clicked());
                group.link(Row::new("Three").blocked(Some("Not now")));
            });
        };
        (0..2).for_each(|_| window.frame(vec![], &mut draw));
        for _ in 0..3 {
            window.frame(vec![key(Key::Tab)], &mut draw);
            window.frame(vec![key(Key::Enter)], &mut draw);
            window.frame(vec![], &mut draw);
        }
        assert!(window.shows("About one"), "the second one is the i: {:?}", window.texts);
        assert_eq!((on, opened), (true, 1));
    }

    #[test]
    fn a_choice_returns_only_another_value() {
        let short: Vec<_> = ["A", "B"].map(|text| (text, text.to_owned())).into();
        let long: Vec<_> = (0..6).map(|n| (["x0", "x1", "x2", "x3", "x4", "x5"][n], format!("Value {n}"))).collect();
        let run = |all: &[(&'static str, String)], current: &'static str, clicks: &[&str]| {
            let mut window = Window::new(Preset::Adwaita, "en", USUAL);
            let mut chosen = None;
            let mut draw = |ui: &mut Ui, t: &Tokens, i18n: &I18n| {
                let row = Row::new("Theme").line("Dark now");
                let new = setting_group(ui, t, i18n, "", |group| group.choice(row, &current, all));
                chosen = new.or(chosen);
            };
            for text in clicks {
                (0..4).for_each(|_| window.frame(vec![], &mut draw));
                let pos = window.place(text).center();
                press(pos).into_iter().for_each(|event| window.frame(vec![event], &mut draw));
            }
            chosen
        };
        assert_eq!(run(&short, "A", &["B"]), Some("B"));
        assert_eq!(run(&short, "A", &["A"]), None);
        assert_eq!(run(&short, "something new", &["A"]), Some("A"), "at first none is chosen");
        assert_eq!(run(&long, "x1", &["Value 1", "Value 4"]), Some("x4"));
        assert_eq!(run(&long, "x1", &["Value 1", "Value 1"]), None);
    }

    /// In the width that the home page has on Linux beside its navigation.
    #[test]
    fn a_warning_has_room_for_its_reason() {
        for (tone, rows) in [(Tone::Warn, 2), (Tone::Bad, 2), (Tone::Unknown, 2), (Tone::Plain, 1), (Tone::Good, 1)] {
            let mut window = Window::new(Preset::Adwaita, "ru", USUAL);
            let mut draw = |ui: &mut Ui, t: &Tokens, i18n: &I18n| {
                ui.set_max_width(250.0);
                let line = "amsterdam · Kill switch блокирует подключения";
                setting_group(ui, t, i18n, "", |group| group.link(Row::new("Exit node").state(tone, line)));
            };
            (0..3).for_each(|_| window.frame(vec![], &mut draw));
            let line = window.texts.iter().position(|(text, _)| text.starts_with("amsterdam")).expect("the line");
            assert_eq!(window.rows[line], rows, "{tone:?}");
            // Only a line that is cut off needs an "i".
            let named =
                window.heard.iter().filter(|node| node.label().is_some_and(|label| label.contains("Exit node")));
            assert_eq!(named.count(), if rows == 1 { 2 } else { 1 }, "{tone:?}: the link and its i");
        }
    }

    /// Rows with long texts, in both languages and in every style.
    #[test]
    fn everything_fits_next_to_each_other_or_below() {
        for (preset, size) in Preset::ALL.into_iter().flat_map(|preset| [(preset, SMALLEST), (preset, USUAL)]) {
            for (language, title, line, button) in [
                ("en", "Block what would go around the exit node", "On, nothing is blocked now", "Change the folder…"),
                ("ru", "Блокировать то, что идёт мимо exit node", "Включено, ничего не блокирует", "Изменить папку…"),
            ] {
                let long = line.repeat(8);
                let mut window = Window::new(preset, language, size);
                let mut on = true;
                let mut draw = |ui: &mut Ui, t: &Tokens, i18n: &I18n| {
                    let all: Vec<_> = (0..5).map(|n| (n, format!("{n}. {title}"))).collect();
                    let names = ["1", "2", "3", "4", "5"].map(|n| format!("{n}. {title}"));
                    setting_group(ui, t, i18n, title, |group| {
                        let row = |n: usize| Row::new(&names[n]).icon(Icon::Shield).info(&long);
                        group.switch(row(0).state(Tone::Good, line), &mut on);
                        group.choice(row(1).line(line), &0, &all);
                        group.button(row(2).state(Tone::Warn, &long), button);
                        group.link(Row::new(&names[3]).line(&long));
                        group.fact(row(4).blocked(Some(&long)));
                    });
                };
                (0..3).for_each(|_| window.frame(vec![], &mut draw));
                let at = format!("{preset:?} {language} {size:?}");
                window.assert_fits(&at);
                let button = window.place(button);
                let title = window.place(&format!("3. {title}"));
                assert!(!button.intersects(title), "{at}: {button:?} over {title:?}");
                // The line is cut off, so there is an "i" with all of it.
                let more = window.heard.iter().filter_map(|node| node.label()).filter(|label| label.contains("4. "));
                assert_eq!(more.count(), 2, "{at}: the link and its i");
            }
        }
    }

    /// The knob of a switch grows from 12 to 14 and stretches to 17 wide, and
    /// each step in between is a size between those.
    #[test]
    fn the_knob_of_a_switch_changes_its_size_step_by_step() {
        let track = Rect::from_min_size(pos2(0.0, 0.0), vec2(40.0, 20.0));
        for press in [Press::Rest, Press::Hover, Press::Pressed] {
            assert_eq!(Reach::of(press).knob(), press.knob(), "{press:?} at its end");
            assert_eq!(knob_rect(track, 0.0, press), knob_rect_at(track, 0.0, Reach::of(press)));
        }
        let half = Reach { hover: 0.5, press: 0.0 }.knob();
        assert_eq!(half, vec2(13.0, 13.0));
        let stretching = Reach { hover: 1.0, press: 0.5 }.knob();
        assert_eq!(stretching, vec2(15.5, 14.0));
        // Out of range is the end, not a knob that is too big.
        assert_eq!(Reach { hover: 3.0, press: 9.0 }.knob(), vec2(17.0, 14.0));
        assert_eq!(Reach { hover: -1.0, press: -1.0 }.knob(), vec2(12.0, 12.0));
        // Its edge in front is the same distance from the end of the track
        // all along, so it does not slide while it grows, and it is in the
        // middle of the track's height.
        for reach in [Reach::default(), Reach { hover: 0.5, press: 0.0 }, Reach::of(Press::Pressed)] {
            let (off, on) = (knob_rect_at(track, 0.0, reach), knob_rect_at(track, 1.0, reach));
            assert_eq!(off.left(), 4.0, "{reach:?}");
            assert_eq!(on.right(), 36.0, "{reach:?}");
            assert_eq!(off.center().y, 10.0);
        }
    }

    /// Without motion the pointer sets the knob at once; with motion it takes
    /// time. The paint of a switch needs no pointer to know that.
    #[test]
    fn the_knob_moves_to_its_size_unless_motion_is_off() {
        let ctx = eframe::egui::Context::default();
        let feel = motion::FLUENT_FEEL;
        let id = eframe::egui::Id::unique("a switch");
        for moving in [false, true] {
            motion::force_reduced(Some(!moving));
            let mut out = Vec::new();
            for hovered in [false, true] {
                let mut frame = ctx.run_ui(eframe::egui::RawInput::default(), |_| {
                    out.push(motion::toggle_with(&ctx, id.with(moving), hovered, &feel));
                });
                frame.textures_delta.clear();
            }
            let hover = out[1];
            assert_eq!(hover == 1.0, !moving, "moving: {moving}, {out:?}");
            assert!(moving || out[0] == 0.0);
        }
        motion::force_reduced(Some(true));
    }
}
