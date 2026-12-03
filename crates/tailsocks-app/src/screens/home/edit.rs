//! The page where the user arranges the home page, and its questions.

use eframe::egui::{Button, Context, Label, Modal, Rect, ScrollArea, Ui, UiBuilder, vec2};

use super::{Act, Dialog, Draw, view_text};
use crate::design::{motion, parts};
use crate::home::layout::{Change, List, MAX_COLUMNS, Placed};
use crate::home::tiles;

impl<'a> Draw<'a> {
    /// The buttons for arranging, above the page that is arranged. They slide
    /// in while the room for them grows, and the page stays where it is.
    pub(super) fn bar(&mut self, ui: &mut Ui) {
        let ctx = ui.ctx().clone();
        let id = self.root.with("bar");
        let shown = motion::toggle(&ctx, id, self.editing);
        if shown <= 0.0 {
            return;
        }
        let full = ctx.data(|data| data.get_temp::<f32>(id)).unwrap_or(72.0);
        let width = ui.available_width();
        let (_, room) = ui.allocate_space(vec2(width, full * shown));
        if !self.editing {
            return; // it only makes room that is gone soon
        }
        let mut child = ui.new_child(UiBuilder::new().max_rect(Rect::from_min_size(room.min, vec2(width, full))));
        child.set_clip_rect(room.intersect(ui.clip_rect()));
        child.multiply_opacity(shown);
        self.bar_content(&mut child);
        let height = child.min_rect().height();
        if (height - full).abs() > 0.5 {
            ctx.data_mut(|data| data.insert_temp(id, height));
            ctx.request_repaint();
        }
    }

    fn bar_content(&mut self, ui: &mut Ui) {
        let (t, i18n) = (self.t.clone(), self.i18n());
        ui.spacing_mut().item_spacing.y = 6.0;
        ui.horizontal_wrapped(|ui| {
            self.button(ui, &i18n.t("home-add-tile"), false, Act::Ask(Dialog::Add));
            if ui.add_enabled(self.can_undo, parts::button(&t, &i18n.t("home-undo"), false)).clicked() {
                self.acts.push(Act::Undo);
            }
            self.button(ui, &i18n.t("home-reset"), false, Act::Ask(Dialog::Reset));
            let keys = i18n.tf("home-edit-keys", &[("os", std::env::consts::OS.into())]);
            parts::info(ui, &t, i18n, &i18n.t("home-edit-how"), &keys);
            ui.label(i18n.t("home-columns"));
            let name = |n: usize| if n == 0 { i18n.t("home-columns-auto") } else { n.to_string() };
            let now = self.layout.columns;
            let list = parts::combo(&t, "home-columns", 120.0).selected_text(name(now));
            list.show_ui(ui, |ui| {
                for n in 0..=MAX_COLUMNS {
                    if ui.selectable_label(n == now, name(n)).clicked() {
                        self.acts.push(Act::Change(Change::Columns(n)));
                    }
                }
            });
        });
        parts::hint(ui, &t, &i18n.t("home-edit-hint"));
    }

    pub(super) fn dialog(&mut self, ctx: &Context, dialog: Dialog, opened: bool) {
        let frame = eframe::egui::Frame::popup(&ctx.global_style()).inner_margin(16.0);
        let modal = Modal::new(self.root.with(("dialog", dialog == Dialog::Add))).frame(frame).show(ctx, |ui| {
            ui.set_width((ctx.content_rect().width() - 80.0).min(420.0));
            match dialog {
                Dialog::Reset => self.ask_reset(ui, opened),
                Dialog::Add => self.add(ui, opened),
            }
        });
        if modal.should_close() {
            self.acts.push(Act::Close);
        }
    }

    fn ask_reset(&mut self, ui: &mut Ui, opened: bool) {
        let (t, i18n) = (self.t.clone(), self.i18n());
        let view = i18n.t(view_text(self.view));
        ui.heading(self.named("home-reset-title", &view));
        ui.add(Label::new(i18n.t("home-reset-text")).wrap());
        ui.add_space(8.0);
        if let Some(yes) = parts::answers(ui, &t, &i18n.t("home-reset-yes"), &i18n.t("app-cancel"), opened) {
            self.acts.extend(yes.then_some(Act::Change(Change::Reset)));
            self.acts.push(Act::Close);
        }
    }

    /// It stays open, so that several can be added.
    fn add(&mut self, ui: &mut Ui, opened: bool) {
        let (t, i18n) = (self.t.clone(), self.i18n());
        ui.heading(i18n.t("home-add-title"));
        let lists = self.view.lists().iter();
        let of = |list: &List| self.layout.hidden(*list, &self.ids);
        let all: Vec<(List, Placed)> =
            lists.flat_map(|list| of(list).into_iter().map(move |tile| (*list, tile))).collect();
        let all: Vec<(List, Placed)> = all.into_iter().filter(|(_, tile)| !self.off.contains(&tile.kind)).collect();
        if all.is_empty() {
            ui.label(i18n.t("home-add-none"));
        }
        let height = (ui.ctx().content_rect().height() - 180.0).clamp(100.0, 420.0);
        ScrollArea::vertical().max_height(height).show(ui, |ui| {
            for (list, tile) in &all {
                let mut title = tiles::title(i18n, tile.kind);
                if let Some(account) = tile.account.as_ref().and_then(|id| self.home.account(id)) {
                    title = format!("{title} · {}", account.name);
                }
                // Not where something else may appear after the click.
                let row = |ui: &mut Ui| {
                    parts::info(ui, &t, i18n, &title, &tiles::about(i18n, tile.kind));
                    if ui.add(Button::new(&title).truncate()).clicked() {
                        self.acts.push(Act::Change(Change::Add(*list, tile.id.clone())));
                    }
                };
                ui.push_id((list, &tile.id), |ui| ui.horizontal(row));
            }
        });
        ui.add_space(8.0);
        let close = ui.add(parts::button(&t, &i18n.t("home-done"), true));
        if opened {
            close.request_focus();
        }
        if close.clicked() {
            self.acts.push(Act::Close);
        }
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Key, Modifiers};

    use super::super::testing::{Window, two};
    use super::*;
    use crate::home::layout::{HomeView, Layout};
    use crate::ui::Page;

    #[test]
    fn reset_asks_first_and_can_be_undone() {
        let mut window = Window::editing(HomeView::All);
        window.click("Automatic"); // the list
        window.click("2");
        let columns = |window: &Window| Layout::read(&window.saved(), HomeView::All).columns;
        assert_eq!(columns(&window), 2);
        window.click("Reset…");
        assert_eq!(columns(&window), 2);
        window.click("Cancel");
        assert!(columns(&window) == 2 && !window.shows("Cancel"));
        window.click("Reset…");
        window.key(Key::Escape, Modifiers::NONE);
        assert_eq!((columns(&window), window.page), (2, Page::HomeEdit), "it only closed the question");
        window.click("Reset…");
        window.click("Reset");
        assert_eq!(columns(&window), 0);
        window.click("Undo");
        assert_eq!(columns(&window), 2);
    }

    #[test]
    fn adds_tiles_and_changes_the_order_and_the_view() {
        let mut window = Window::editing(HomeView::Accounts);
        window.click("Add a tile…");
        window.click("Kill switch");
        assert_eq!(window.tiles(List::Account).last().map(String::as_str), Some("kill"));
        window.click("Accounts"); // the dialog is still open
        assert_eq!(window.tiles(List::Shared).last().map(String::as_str), Some("accounts"));
        window.click("Done");
        assert!(!window.shows("What to add"));

        window.screen.general.change_home(
            HomeView::Accounts,
            &["a1", "a2"],
            &Change::Account("a2".into(), "a1".into()),
        );
        window.page = Page::Home;
        assert!(window.shows("Alpha"));
        let top = |window: &Window, name: &str| window.texts.iter().find(|(text, _)| text == name).unwrap().1.top();
        assert!(top(&window, "Beta") < top(&window, "Alpha"));

        // Arranging one view changes only that view.
        window.page = Page::HomeEdit;
        let before = window.tiles(List::Account);
        window.screen.general.choose_home_view(HomeView::All);
        window.click("Add a tile…");
        window.click("Kill switch · Alpha");
        window.click("Done");
        assert!(window.tiles(List::All).iter().any(|tile| tile.starts_with("kill")));
        window.screen.general.choose_home_view(HomeView::Accounts);
        assert_eq!(window.tiles(List::Account), before);
    }

    /// Where the tiles of a view are, by list, owner and ID.
    fn places(window: &mut Window, view: HomeView) -> Vec<(String, f32, f32)> {
        window.settle();
        let mut found = Vec::new();
        for list in view.lists() {
            for tile in window.tiles(*list) {
                for owner in ["", "a1", "a2"] {
                    let id = super::super::grid::cell_id(window.root(), *list, &tile, owner);
                    if let Some(response) = window.ctx.read_response(id) {
                        found.push((format!("{list:?}/{tile}/{owner}"), response.rect.left(), response.rect.width()));
                    }
                }
            }
        }
        found
    }

    /// Arranging is the page that is seen: the same tiles in the same order,
    /// of the same width, in the same columns, in every view and at every size.
    #[test]
    fn arranging_keeps_the_layout_that_is_seen() {
        for view in HomeView::ALL {
            for width in [560.0, 800.0, 1440.0] {
                let mut window = Window::new(view, two());
                window.size = vec2(width, 2400.0);
                let seen = places(&mut window, view);
                assert!(seen.len() > 3, "{view:?} {width}: {seen:?}");
                window.page = Page::HomeEdit;
                let editing = places(&mut window, view);
                // Every visible tile is there, in the same order and as wide.
                // Tiles with nothing to show come in where they are stored,
                // which can move the visible ones behind them to another place.
                let kept: Vec<_> = editing.iter().filter(|(name, ..)| seen.iter().any(|s| s.0 == *name)).collect();
                let order = |all: &[(String, f32, f32)]| all.iter().map(|s| s.0.clone()).collect::<Vec<_>>();
                assert_eq!(kept.len(), seen.len(), "{view:?} {width}");
                assert_eq!(kept.iter().map(|s| s.0.clone()).collect::<Vec<_>>(), order(&seen), "{view:?} {width}");
                let wide = |all: &[(String, f32, f32)]| all.iter().map(|s| s.2 > 500.0).collect::<Vec<_>>();
                let kept_owned: Vec<_> = kept.iter().map(|s| (*s).clone()).collect();
                assert_eq!(wide(&kept_owned), wide(&seen), "{view:?} {width}");
                let added = editing.len() - seen.len();
                if added == 0 {
                    assert_eq!(editing, seen, "{view:?} {width}: nothing was added, so nothing moves");
                }
                window.page = Page::Home;
                assert_eq!(places(&mut window, view), seen, "{view:?} {width}: and back");
            }
        }
    }

    /// How to arrange the tiles is only shown on demand, and so is what each
    /// tile is about.
    #[test]
    fn explanations_are_only_there_on_demand() {
        for view in HomeView::ALL {
            for (language, name, keys) in [
                ("en", "More about “How to arrange tiles”", "undoes"),
                ("ru", "Подробнее: Как менять плитки", "отменяет"),
            ] {
                let mut window = Window { language, ..Window::editing(view) };
                window.ctx.enable_accesskit();
                assert!(!window.shows(keys), "{view:?}: {:?}", window.texts);
                let long = window.lines.iter().find(|(_, lines)| *lines > 2);
                assert_eq!(long, None, "{view:?} {language}");
                window.click_named(name);
                assert!(window.shows(keys), "{view:?}: {:?}", window.texts);
            }
        }
        let mut window = Window::editing(HomeView::Phone);
        let about = "Whether it is on, and whether it is blocking now";
        window.ctx.enable_accesskit();
        window.click("Add a tile…");
        assert!(window.shows("Kill switch") && !window.shows(about));
        window.click_named("More about “Kill switch”");
        assert!(window.shows(about));
    }
}
