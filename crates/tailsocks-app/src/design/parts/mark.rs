//! Shows where something is on a page, for example what a search has found.

use eframe::egui::style::ScrollAnimation;
use eframe::egui::{Align, Context, CornerRadius, Id, Rect, Stroke, StrokeKind, Ui};

use crate::design::Tokens;

/// Of the window that is drawn.
#[derive(Clone)]
struct Marked {
    title: String,
    scroll: bool,
}

fn marked_id(ctx: &Context) -> Id {
    Id::unique(("the marked title", ctx.viewport_id()))
}

/// While `content` is drawn, the row or the title with exactly this text gets
/// a frame, which moves nothing. `scroll` also brings it into sight.
pub fn marked<R>(ui: &mut Ui, title: Option<(String, bool)>, content: impl FnOnce(&mut Ui) -> R) -> R {
    let Some((title, scroll)) = title else { return content(ui) };
    let id = marked_id(ui.ctx());
    ui.ctx().data_mut(|data| data.insert_temp(id, Marked { title, scroll }));
    let result = content(ui);
    ui.ctx().data_mut(|data| data.remove::<Marked>(id));
    result
}

/// Every row and title calls it with its place.
pub(super) fn mark(ui: &Ui, t: &Tokens, rect: Rect, title: &str) {
    let id = marked_id(ui.ctx());
    let found = ui.ctx().data(|data| data.get_temp::<Marked>(id));
    let Some(found) = found.filter(|found| found.title == title) else { return };
    if found.scroll {
        ui.scroll_to_rect_animation(rect, Some(Align::Center), ScrollAnimation::none());
    }
    let (round, line) = (CornerRadius::same(t.radius), Stroke::new(2.0, t.focus));
    ui.painter().rect(rect, round, t.focus.gamma_multiply(0.12), line, StrokeKind::Inside);
}

#[cfg(test)]
mod tests {
    use eframe::egui::{ScrollArea, vec2};
    use pinus_egui_kit::theme::Preset;

    use super::super::testing::{SMALLEST, Window};
    use super::super::{Row, setting_group, title};
    use super::*;
    use crate::i18n::I18n;

    /// Frames that are drawn like the mark.
    fn marks(window: &Window) -> Vec<Rect> {
        let fill = window.t.focus.gamma_multiply(0.12);
        window.fills.iter().filter(|(_, color)| *color == fill).map(|(rect, _)| *rect).collect()
    }

    #[test]
    fn a_marked_row_or_title_comes_into_sight_and_moves_nothing() {
        for (name, is_row) in [("The row", true), ("The title", false)] {
            let mut window = Window::new(Preset::Mac, "en", SMALLEST);
            // Some texts are drawn also outside of the window, where nobody sees them.
            let in_sight = |texts: &[(String, Rect)]| {
                let seen = Rect::from_min_size(Default::default(), SMALLEST);
                texts.iter().find(|(text, place)| text == name && seen.contains_rect(*place)).map(|(_, place)| *place)
            };
            let mut frame = |mark: Option<(String, bool)>| {
                let height = window.frame(vec![], |ui, t: &Tokens, i18n: &I18n| {
                    let draw = |ui: &mut Ui| {
                        ui.add_space(900.0);
                        if is_row {
                            setting_group(ui, t, i18n, "", |group| group.fact(Row::new(name)));
                        } else {
                            title(ui, t, name);
                        }
                        ui.allocate_space(vec2(1.0, 900.0));
                    };
                    let area = ScrollArea::vertical().auto_shrink(false);
                    area.show(ui, |ui| marked(ui, mark.clone(), draw)).content_size.y
                });
                (height, window.texts.clone(), marks(&window))
            };
            frame(None);
            let (height, texts, found) = frame(None);
            assert!(found.is_empty() && in_sight(&texts).is_none(), "it is below the window");
            // egui moves the page in the next frames, so the settings ask three times.
            (0..3).for_each(|_| _ = frame(Some((name.to_owned(), true))));
            let (marked_height, marked_texts, found) = frame(Some((name.to_owned(), false)));
            let place = in_sight(&marked_texts).expect("it is in sight");
            assert!(found.len() == 1 && found[0].expand(0.5).contains_rect(place), "{found:?} around {place:?}");
            let (after, after_texts, none) = frame(None);
            assert_eq!((height, marked_height, marked_texts), (after, after, after_texts), "nothing moves");
            assert!(none.is_empty(), "the mark is gone");
            let (.., other) = frame(Some(("The".to_owned(), false)));
            assert!(other.is_empty(), "only the whole text counts");
        }
    }
}
