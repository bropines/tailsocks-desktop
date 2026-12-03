//! Tabs: the categories of one page.

use eframe::egui::text::LayoutJob;
use eframe::egui::{
    CornerRadius, EventFilter, Key, Rect, Role, Sense, Stroke, TextStyle, Ui, Vec2, WidgetInfo, pos2, vec2,
};

use super::{MARK_GAP, clean, focus_ring, lines};
use crate::design::{Tokens, motion};

const PAD: f32 = 10.0;

pub struct Tab<'a, T> {
    pub page: T,
    pub title: &'a str,
    /// How many there are in it, if that is known.
    pub count: Option<usize>,
}

/// The tab that a key goes to from another one. It stops at the ends.
fn go(from: usize, count: usize, key: Key) -> Option<usize> {
    let last = count.checked_sub(1)?;
    let to = match key {
        Key::ArrowLeft => from.saturating_sub(1),
        Key::ArrowRight => (from + 1).min(last),
        Key::Home => 0,
        Key::End => last,
        _ => return None,
    };
    (to != from).then_some(to)
}

/// Tabs with the chosen one underlined. If they have no room next to each
/// other, they have several rows. Returns another page if it was chosen, with
/// a click, or with the arrows, Home and End on a tab. `id` is for one set of
/// tabs in this `Ui`.
pub fn tabs<T: Copy + PartialEq>(ui: &mut Ui, t: &Tokens, id: &str, current: T, all: &[Tab<T>]) -> Option<T> {
    let base = ui.make_persistent_id(("tabs", id));
    let (body, small) = (TextStyle::Body.resolve(ui.style()), TextStyle::Small.resolve(ui.style()));
    let (mut chosen, mut focused) = (None, None);
    ui.horizontal_wrapped(|ui| {
        ui.spacing_mut().item_spacing = Vec2::splat(2.0);
        for (n, tab) in all.iter().enumerate() {
            let (on, whole) = (tab.page == current, ui.max_rect().width() - 2.0 * PAD);
            let color = if on { t.text } else { t.weak };
            let count = tab.count.map(|count| {
                let painter = ui.painter();
                painter.layout_no_wrap(count.to_string(), small.clone(), t.weak)
            });
            let after = count.as_ref().map_or(0.0, |count| MARK_GAP + count.size().x);
            let job = LayoutJob::simple_singleline(clean(tab.title), body.clone(), color);
            let title = lines(ui.painter(), job, (whole - after).max(24.0), 1);
            let size = vec2(title.size().x + after + 2.0 * PAD, t.control.max(28.0) + 4.0);
            let (_, rect) = ui.allocate_space(size);
            let response = ui.interact(rect, base.with(n), Sense::click());
            let name = tab.count.map_or(tab.title.to_owned(), |count| format!("{}, {count}", tab.title));
            response.widget_info(|| WidgetInfo::labeled(Role::Tab, ui.is_enabled(), &name));
            ui.ctx().accesskit_node_builder(response.id, |node| node.set_selected(on));
            if response.gained_focus() {
                response.scroll_to_me(None);
            }

            let hover = motion::hover(ui.ctx(), response.id, response.hovered());
            let painter = ui.painter();
            if hover > 0.0 {
                painter.rect_filled(rect, CornerRadius::same(t.radius), t.text.gamma_multiply(0.08 * hover));
            }
            let place = pos2(rect.left() + PAD, rect.center().y - title.size().y / 2.0);
            let end = place.x + title.size().x;
            painter.galley(place, title, color);
            if let Some(count) = count {
                let place = pos2(end + MARK_GAP, rect.center().y - count.size().y / 2.0);
                painter.galley(place, count, t.weak);
            }
            if on {
                let line = Rect::from_x_y_ranges(rect.x_range().shrink(PAD), rect.bottom() - 3.0..=rect.bottom());
                painter.rect_filled(line, CornerRadius::same(1), t.busy);
            }
            if response.has_focus() {
                focus_ring(painter, t, rect.shrink(2.0), t.radius);
                let filter = EventFilter { horizontal_arrows: true, ..EventFilter::default() };
                ui.memory_mut(|memory| memory.set_focus_lock_filter(response.id, filter));
                focused = Some(n);
            }
            if response.clicked() {
                chosen = Some(tab.page);
            }
        }
    });
    // Only now, so that one key goes one step.
    let keys = [Key::ArrowLeft, Key::ArrowRight, Key::Home, Key::End];
    let key = ui.input(|i| keys.into_iter().find(|key| i.key_pressed(*key)));
    if let Some(to) = focused.zip(key).and_then(|(from, key)| go(from, all.len(), key)) {
        ui.memory_mut(|memory| memory.request_focus(base.with(to)));
        chosen = Some(all[to].page);
    }
    // A line under all of them, as wide as the page.
    let (_, line) = ui.allocate_space(vec2(ui.available_width(), 1.0));
    ui.painter().hline(line.x_range(), line.center().y, Stroke::new(1.0, t.stroke));
    chosen.filter(|page| *page != current)
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, USUAL, Window, key, middle, press};
    use super::*;
    use crate::i18n::I18n;

    #[test]
    fn the_keys_go_from_tab_to_tab_and_stop_at_the_ends() {
        use Key::{ArrowDown, ArrowLeft, ArrowRight, End, Home};
        for (from, key, to) in [
            (0, ArrowRight, Some(1)),
            (2, ArrowRight, None),
            (1, ArrowLeft, Some(0)),
            (0, ArrowLeft, None),
            (2, Home, Some(0)),
            (0, End, Some(2)),
            (2, End, None),
            (0, ArrowDown, None),
        ] {
            assert_eq!(go(from, 3, key), to, "{from} {key:?}");
        }
        assert_eq!(go(0, 0, ArrowRight), None);
    }

    #[test]
    fn the_mouse_and_the_keyboard_choose_a_tab() {
        let mut window = Window::new(Preset::Fluent, "en", SMALLEST);
        let mut page = 0;
        let mut draw = |ui: &mut Ui, t: &Tokens, _: &I18n| {
            let tab = |page, title, count| Tab { page, title, count };
            let all = [tab(0, "All", Some(12)), tab(1, "Online", Some(0)), tab(2, "Shared", None)];
            let new = tabs(ui, t, "devices", page, &all);
            assert_ne!(new, Some(page), "only another one");
            page = new.unwrap_or(page);
            page
        };
        (0..3).for_each(|_| _ = window.frame(vec![], &mut draw));
        assert!(window.named("All, 12").is_selected() == Some(true) && window.named("Shared").role() == Role::Tab);
        assert_eq!(window.named("Online, 0").is_selected(), Some(false), "0 is shown: it is known");
        let pos = middle(window.named("Online, 0"));
        press(pos).into_iter().for_each(|event| _ = window.frame(vec![event], &mut draw));
        assert_eq!(window.frame(vec![], &mut draw), 1);

        window.frame(vec![key(Key::Tab)], &mut draw);
        window.frame(vec![key(Key::End)], &mut draw);
        assert_eq!(window.frame(vec![], &mut draw), 2);
        assert_eq!(window.frame(vec![key(Key::ArrowLeft)], &mut draw), 1, "the focus went along, one step");
        window.frame(vec![], &mut draw);
        assert_eq!(window.frame(vec![], &mut draw), 1);
    }

    #[test]
    fn many_tabs_have_several_rows() {
        for (preset, size) in Preset::ALL.into_iter().flat_map(|preset| [(preset, SMALLEST), (preset, USUAL)]) {
            for (language, titles) in [
                ("en", ["All devices", "Online", "Offline", "Exit nodes", "Shared with you", "With an expired key"]),
                ("ru", ["Все устройства", "В сети", "Не в сети", "Exit nodes", "С вами поделились", "Ключ истёк"]),
            ] {
                let mut window = Window::new(preset, language, size);
                let long = "a very long name ".repeat(20);
                let draw = |ui: &mut Ui, t: &Tokens, _: &I18n| {
                    let titles = titles.iter().copied().chain([long.as_str()]).enumerate();
                    let all: Vec<_> = titles.map(|(page, title)| Tab { page, title, count: Some(1234) }).collect();
                    tabs(ui, t, "many", 0, &all);
                    ui.label("below");
                };
                window.frame(vec![], draw);
                window.frame(vec![], draw);
                let at = format!("{preset:?} {language} {size:?}");
                window.assert_fits(&at);
                let places = titles.map(|title| window.place(title));
                for (n, place) in places.iter().enumerate() {
                    assert!(places[..n].iter().all(|other| !place.intersects(*other)), "{at}: {places:?}");
                    assert!(place.bottom() < window.place("below").top(), "{at}");
                }
                if size == SMALLEST {
                    assert!(places[5].top() > places[0].bottom(), "{at}: CONTROL, they need a second row");
                }
            }
        }
    }
}
