//! What egui's own widgets get in every window: their text is in the middle,
//! and the one with the focus has the ring of the system.
//!
//! By itself egui puts the text of a button where the layout around it says,
//! so in a row that aligns to the top it was too high, and the text of a field
//! was always at the top. This replaces both for all of them, also for those
//! that are not from [`super::parts`].

use std::sync::Arc;

use eframe::egui::text_edit::TextEditState;
use eframe::egui::theme::{DefaultStyle, StyleProvider};
use eframe::egui::widget_style::{AtomLayoutStyle, ButtonStyle, StyleArgs, TextEditStyle, WidgetState};
use eframe::egui::{Align2, Button, Color32, Context, CornerRadius, Id, Painter, Stroke, Ui, UiKind};

use super::{Tokens, parts};

/// The rest of the look is still egui's, from the theme.
struct Middle;

impl StyleProvider<ButtonStyle> for Middle {
    fn style(&mut self, args: &StyleArgs<'_>) -> ButtonStyle {
        let mut style: ButtonStyle = DefaultStyle.style(args);
        // In a menu the buttons are as wide as it, with their text at the left.
        let menu = args.stack.contained_in(UiKind::Menu);
        style.atom_layout.align2 = Some(if menu { Align2::LEFT_CENTER } else { Align2::CENTER_CENTER });
        if let Some(t) = tokens(args.ctx).filter(|t| t.is_fluent()) {
            let accent = args.has_class(parts::ACCENT_CLASS.as_str());
            // The actions of a page header are subtle buttons, as menu items are.
            let subtle = menu || (!accent && args.has_class(parts::COMMAND_BAR.as_str()));
            fluent_button(&mut style.atom_layout, &t, args.state, (subtle, accent));
            if !accent && !menu && args.has_class(Button::CLASS_SELECTED.as_str()) {
                // The chosen item of a list: its own fill, and a text for it.
                style.atom_layout.frame.fill = t.selected;
                style.atom_layout.text_style.color = t.on_selected;
            }
        }
        style
    }
}

/// The colours of a standard button of WinUI for each state: its fill, its
/// line, and a text that is dimmer while it is pressed. In a menu an item has
/// no frame until the pointer is on it, which a command bar has too.
fn fluent_button(layout: &mut AtomLayoutStyle, t: &Tokens, state: WidgetState, (menu, accent): (bool, bool)) {
    let f = &t.fluent;
    let (fill, line, text) = match (state, menu) {
        (WidgetState::Noninteractive, false) if accent => (f.accent_disabled, f.accent_disabled, f.text_disabled),
        (state, false) if accent => {
            let fill = match state {
                WidgetState::Hovered => f.accent_hover,
                WidgetState::Active => f.accent_pressed,
                _ => f.accent,
            };
            (fill, f.accent_stroke, f.text_on(fill))
        }
        (WidgetState::Noninteractive, _) => (f.control_disabled, f.control_stroke, f.text_disabled),
        (WidgetState::Inactive, true) => (Color32::TRANSPARENT, Color32::TRANSPARENT, f.text),
        (WidgetState::Hovered, true) => (f.subtle_hover, Color32::TRANSPARENT, f.text),
        (WidgetState::Active, true) => (f.subtle_pressed, Color32::TRANSPARENT, f.text_secondary),
        (WidgetState::Inactive, false) => (f.control, f.control_stroke, f.text),
        (WidgetState::Hovered, false) => (f.control_hover, f.control_stroke, f.text),
        (WidgetState::Active, false) => (f.control_pressed, f.control_stroke, f.text_secondary),
    };
    layout.frame.fill = fill;
    layout.frame.stroke = Stroke::new(1.0, line);
    layout.frame.corner_radius = CornerRadius::same(t.radius);
    layout.text_style.color = text;
}

impl StyleProvider<TextEditStyle> for Middle {
    /// A field with several rows has to ask for [`Align2::LEFT_TOP`] itself.
    fn style(&mut self, args: &StyleArgs<'_>) -> TextEditStyle {
        let mut style: TextEditStyle = DefaultStyle.style(args);
        style.atom_layout.align2 = Some(Align2::LEFT_CENTER);
        if let Some(t) = tokens(args.ctx).filter(|t| t.is_fluent()) {
            let f = &t.fluent;
            let fill = match args.state {
                WidgetState::Hovered => f.control_hover,
                WidgetState::Active => f.control_input,
                WidgetState::Noninteractive => f.control_disabled,
                WidgetState::Inactive => f.control,
            };
            style.atom_layout.frame.fill = fill;
            style.atom_layout.frame.stroke = Stroke::new(1.0, f.control_stroke);
            style.atom_layout.frame.corner_radius = CornerRadius::same(t.radius);
            style.atom_layout.text_style.color = f.text;
            style.hint_text_color = f.text_tertiary;
        }
        style
    }
}

fn tokens_id() -> Id {
    Id::unique("the tokens of egui's own widgets")
}

/// The tokens of the last theme. `None` before there is one, as in some tests.
pub fn tokens(ctx: &Context) -> Option<Arc<Tokens>> {
    ctx.data(|data| data.get_temp(tokens_id()))
}

/// Call it with each new theme.
pub(super) fn apply(ctx: &Context, t: Tokens) {
    ctx.add_widget_theme::<ButtonStyle>(Middle);
    ctx.add_widget_theme::<TextEditStyle>(Middle);
    let first = tokens(ctx).is_none();
    ctx.data_mut(|data| data.insert_temp(tokens_id(), Arc::new(t)));
    if first {
        ctx.on_end_pass("focus ring", Arc::new(ring));
    }
}

fn ring_id(ctx: &Context) -> Id {
    Id::unique(("the pass with a focus ring", ctx.viewport_id()))
}

/// A part has drawn its ring itself, around what it knows better.
pub(super) fn has_ring(painter: &Painter) {
    let ctx = painter.ctx();
    let (id, pass) = (ring_id(ctx), ctx.cumulative_pass_nr());
    ctx.data_mut(|data| data.insert_temp(id, pass));
}

/// At the end of each pass of each window, for the widget with the focus if it
/// has no ring yet. A click alone gives the focus only to a field.
fn ring(ui: &mut Ui) {
    let ctx = ui.ctx().clone();
    let Some(id) = ctx.memory(|memory| memory.focused()) else { return };
    let (with_ring, pass) = (ring_id(&ctx), ctx.cumulative_pass_nr());
    if ctx.data(|data| data.get_temp::<u64>(with_ring)) == Some(pass) {
        return;
    }
    let (Some(t), Some(response)) = (tokens(&ctx), ctx.read_response(id)) else { return };
    // It is around the widget, but it does not reach far over what scrolls.
    let painter = ctx.layer_painter(response.layer_id).with_clip_rect(response.interact_rect.expand(4.0));
    let rect = response.rect;
    if t.is_fluent() && TextEditState::load(&ctx, id).is_some() {
        // There a field has a line at its bottom instead.
        let line = Stroke::new(2.0, t.selected_line.unwrap_or(t.focus));
        painter.hline(rect.x_range().shrink(f32::from(t.radius) / 2.0), rect.bottom() - 1.0, line);
    } else {
        parts::focus_ring(&painter, &t, rect, t.radius);
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{
        Align, Button, Checkbox, ComboBox, Event, Key, Layout, Modifiers, Popup, Pos2, RadioButton, RawInput, Rect,
        Response, Sense, Shape, TextEdit, Vec2, Widget, vec2,
    };
    use pinus_egui_kit::theme::Preset;

    use super::super::look::Look;
    use super::super::{Icon, Tone};
    use super::*;

    struct Window {
        ctx: Context,
        t: Tokens,
        /// What the last frame drew: the texts with the whole height of their
        /// rows, and how many lines show the focus.
        texts: Vec<Rect>,
        rings: usize,
    }

    impl Window {
        fn new(preset: Preset, dark: bool, new_mac: bool) -> Window {
            let ctx = Context::default();
            let look = Look { new_mac, ..Look::default() };
            let t = Tokens::new(&crate::design::apply(&ctx, preset.theme(dark), look));
            Window { ctx, t, texts: Vec::new(), rings: 0 }
        }

        fn frame<R>(&mut self, events: Vec<Event>, mut draw: impl FnMut(&mut Ui, &Tokens) -> R) -> R {
            let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, vec2(560.0, 900.0)));
            let (t, mut result) = (self.t.clone(), None);
            let input = RawInput { screen_rect, events, ..RawInput::default() };
            let mut out = self.ctx.run_ui(input, |ui| result = Some(draw(ui, &t)));
            out.textures_delta.clear(); // nothing is painted
            (self.texts, self.rings) = (Vec::new(), 0);
            out.shapes.iter().for_each(|shape| self.collect(&shape.shape));
            result.expect("it was drawn")
        }

        fn collect(&mut self, shape: &Shape) {
            let shows = |stroke: &Stroke| {
                stroke.width >= 2.0 && (stroke.color == self.t.focus || Some(stroke.color) == self.t.selected_line)
            };
            match shape {
                Shape::Vec(all) => all.iter().for_each(|shape| self.collect(shape)),
                Shape::Text(text) => self.texts.push(Rect::from_min_size(text.pos, text.galley.size())),
                Shape::Rect(rect) if shows(&rect.stroke) => self.rings += 1,
                Shape::LineSegment { stroke, .. } if shows(stroke) => self.rings += 1,
                _ => {}
            }
        }
    }

    /// Every kind of button and field: egui's own ones and our parts.
    const KINDS: usize = 11;

    fn control(ui: &mut Ui, t: &Tokens, kind: usize) -> Response {
        let (mut text, mut on) = ("Текст Ag".to_owned(), true);
        match kind {
            0 => ui.button("Отменить"),
            1 => ui.add(parts::button(t, "Отменить", true)),
            2 => ui.add(parts::button(t, "Отменить", false)),
            3 => ui.add(TextEdit::singleline(&mut text).desired_width(120.0)),
            4 => ui.add(TextEdit::singleline(&mut String::new()).hint_text("Поиск").desired_width(120.0)),
            5 => ComboBox::from_id_salt("egui's").selected_text("Выбор").show_ui(ui, |_| ()).response,
            6 => parts::combo(t, "ours", 150.0).selected_text("Выбор").show_ui(ui, |_| ()).response,
            7 => parts::status_button(ui, t, Tone::Good, "Отменить"),
            8 => ui.add(parts::radio(t, true, "Отменить")),
            9 => ui.add(parts::checkbox(t, &mut on, "Отменить")),
            _ => Checkbox::new(&mut on, "Отменить").ui(ui),
        }
    }

    /// Also in a row that aligns to its top or its bottom, where there is more
    /// room than the control needs.
    #[test]
    fn the_text_of_every_button_and_field_is_in_its_middle() {
        let looks = Preset::ALL.into_iter().map(|preset| (preset, false)).chain([(Preset::Mac, true)]);
        for (preset, new_mac) in looks {
            let mut window = Window::new(preset, true, new_mac);
            let aligns = [Align::Min, Align::Center, Align::Max];
            for (kind, align) in (0..KINDS).flat_map(|kind| aligns.map(|align| (kind, align))) {
                for layout in [Layout::left_to_right(align), Layout::right_to_left(align), Layout::top_down(align)] {
                    let draw = |ui: &mut Ui, t: &Tokens| {
                        let row = ui.allocate_ui_with_layout(vec2(300.0, 70.0), layout, |ui| control(ui, t, kind));
                        row.inner.rect
                    };
                    window.frame(vec![], draw);
                    let rect = window.frame(vec![], draw);
                    let at = format!("{preset:?}, new: {new_mac}, {kind} in {layout:?}: {rect:?}");
                    assert!(rect.height() >= 22.0, "{at}");
                    let texts: Vec<_> = window.texts.iter().filter(|text| rect.contains(text.center())).collect();
                    assert!(!texts.is_empty(), "no text. {at}");
                    for text in texts {
                        let off = text.center().y - rect.center().y;
                        assert!(off.abs() <= 1.0, "it is {off} too low, {text:?}. {at}");
                    }
                }
            }
        }
    }

    /// One that is wider than its text has it in the middle, but not in a menu.
    #[test]
    fn a_wide_button_has_its_text_in_the_middle_and_a_menu_at_the_left() {
        for preset in Preset::ALL {
            let mut window = Window::new(preset, false, false);
            let wide = |ui: &mut Ui, _: &Tokens| ui.add(Button::new("OK").min_size(vec2(200.0, 0.0))).rect;
            window.frame(vec![], wide);
            let rect = window.frame(vec![], wide);
            assert!((window.texts[0].center().x - rect.center().x).abs() <= 1.0, "{preset:?}: {:?}", window.texts);

            let menu = |ui: &mut Ui, _: &Tokens| {
                let anchor = ui.allocate_response(Vec2::splat(10.0), Sense::click());
                let popup = Popup::menu(&anchor).open(true).width(200.0);
                let shown = popup.show(|ui| {
                    ui.set_min_width(180.0); // as a longer item would
                    ui.button("OK").rect
                });
                shown.expect("it is open").inner
            };
            (0..3).for_each(|_| _ = window.frame(vec![], menu));
            let rect = window.frame(vec![], menu);
            let left = window.texts.last().expect("its text").left() - rect.left();
            assert!(rect.width() > 100.0 && (0.0..20.0).contains(&left), "{preset:?}: {left} in {rect:?}");
        }
    }

    /// With the keyboard, one after another, and each with exactly one ring.
    #[test]
    fn everything_can_be_reached_with_tab_and_shows_that() {
        for (preset, dark) in Preset::ALL.into_iter().flat_map(|preset| [(preset, true), (preset, false)]) {
            let mut window = Window::new(preset, dark, false);
            let draw = |ui: &mut Ui, t: &Tokens| {
                let mut all: Vec<Id> = (0..KINDS).map(|kind| control(ui, t, kind).id).collect();
                all.push(parts::icon_button(ui, t, Icon::Copy, "Copy", true).id);
                all.push(RadioButton::new(false, "egui's").ui(ui).id);
                all
            };
            window.frame(vec![], draw);
            let ids = window.frame(vec![], draw);
            assert_eq!(window.rings, 0, "{preset:?}: nothing has the focus");
            for (n, id) in ids.iter().enumerate() {
                let (key, modifiers) = (Key::Tab, Modifiers::NONE);
                let tab = Event::Key { key, physical_key: None, pressed: true, repeat: false, modifiers };
                window.frame(vec![tab], draw);
                window.frame(vec![], draw);
                let focused = window.ctx.memory(|memory| memory.focused());
                assert_eq!(focused, Some(*id), "{preset:?}: Tab number {n}");
                assert_eq!(window.rings, 1, "{preset:?}, dark: {dark}: the ring of number {n}");
            }
        }
    }
}
