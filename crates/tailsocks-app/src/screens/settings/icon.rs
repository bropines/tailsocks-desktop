//! The choice of the app's icon, with a picture of each.

use std::sync::Arc;

use eframe::egui::{
    ColorImage, Context, CornerRadius, Image, Role, Sense, Stroke, StrokeKind, TextureHandle, TextureOptions, Ui, Vec2,
    ViewportCommand, ViewportId, WidgetInfo,
};

use crate::design::parts;
use crate::design::{Tokens, Tone};
use crate::general::General;
use crate::icon::{ALL, AppIcon};
use crate::ui::Cx;

const SIDE: f32 = 52.0;
/// Enough for a scale of 120% on a screen with twice the pixels.
const PIXELS: u32 = 128;

/// Empty until its page is drawn. All of them take less than 1 MB.
#[derive(Default)]
pub struct Pictures(Vec<TextureHandle>);

impl Pictures {
    fn load(&mut self, ctx: &Context) {
        if !self.0.is_empty() {
            return;
        }
        self.0.extend(ALL.iter().map(|(icon, text, _)| {
            let picture = icon.picture();
            let image = image::RgbaImage::from_raw(picture.width, picture.height, picture.rgba).expect("its own size");
            let small = image::imageops::thumbnail(&image, PIXELS, PIXELS);
            let size = [PIXELS as usize; 2];
            let image = ColorImage::from_rgba_unmultiplied(size, small.as_raw());
            ctx.load_texture(*text, image, TextureOptions::LINEAR)
        }));
    }

    /// Returns the one that was clicked, if it is another one.
    pub fn show(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, current: AppIcon) -> Option<AppIcon> {
        self.load(ui.ctx());
        let mut clicked = None;
        ui.horizontal_wrapped(|ui| {
            ui.spacing_mut().item_spacing = Vec2::splat(6.0);
            for ((icon, text, _), texture) in ALL.iter().zip(&self.0) {
                let (name, on) = (cx.t(text), *icon == current);
                let (rect, response) = ui.allocate_exact_size(Vec2::splat(SIDE), Sense::click());
                response.widget_info(|| WidgetInfo::selected(Role::RadioButton, ui.is_enabled(), on, &name));
                let round = CornerRadius::same(t.card_radius);
                if response.hovered() && !on {
                    ui.painter().rect_filled(rect, round, t.hover);
                }
                if on {
                    ui.painter().rect_stroke(rect, round, Stroke::new(2.0, t.tone(Tone::Busy)), StrokeKind::Inside);
                }
                Image::new((texture.id(), Vec2::splat(SIDE))).paint_at(ui, rect.shrink(3.0));
                if response.has_focus() {
                    parts::focus_ring(ui.painter(), t, rect, t.card_radius);
                }
                if response.on_hover_text(&name).clicked() && !on {
                    clicked = Some(*icon);
                }
            }
        });
        clicked
    }
}

pub fn ui(pictures: &mut Pictures, ui: &mut Ui, cx: &Cx, general: &General) {
    let t = Tokens::new(cx.theme);
    parts::card(ui, &t, |ui| {
        ui.horizontal(|ui| {
            parts::title(ui, &t, &cx.t("look-icon"));
            parts::info(ui, &t, cx.i18n, &cx.t("look-icon"), &cx.t("look-icon-hint"));
        });
        if let Some(icon) = pictures.show(ui, &t, cx, general.settings().icon) {
            general.change(|s| s.icon = icon);
            // Where the system lets a window change it. All others show it
            // after the next start, as the hint says.
            let picture = Some(Arc::new(icon.picture()));
            ui.ctx().send_viewport_cmd_to(ViewportId::ROOT, ViewportCommand::Icon(picture));
        }
    });
}

#[cfg(test)]
mod tests {
    use std::collections::BTreeSet;
    use std::sync::Arc;

    use pinus_egui_kit::theme::Preset;
    use tailsocks_backend::{Backend, Link, Snapshot, View};

    use super::*;
    use crate::design::parts::testing::{SMALLEST, Window, middle, press};
    use crate::general::Given;
    use crate::ui::Page;

    /// In the smallest window, and all of them have their own name and place.
    #[test]
    fn a_click_chooses_an_icon() {
        for (preset, language) in Preset::ALL.into_iter().flat_map(|preset| [(preset, "en"), (preset, "ru")]) {
            let backend: Arc<dyn Backend> = crate::demo::backend(false);
            let view = View { link: Link::Connected, snapshot: Arc::new(Snapshot::default()) };
            let general = General::pretended(Given::default());
            let mut window = Window::new(preset, language, SMALLEST);
            let theme = crate::design::apply(&window.ctx, preset.theme(true), Default::default());
            let (mut account, mut page, mut pictures) = (None, Page::Settings, Pictures::default());
            let mut draw = |ui: &mut Ui, _: &Tokens, i18n: &crate::i18n::I18n| {
                let (account, page) = (&mut account, &mut page);
                let cx = Cx { backend: &backend, view: &view, i18n, theme: &theme, account, page };
                super::ui(&mut pictures, ui, &cx, &general);
            };
            (0..3).for_each(|_| window.frame(vec![], &mut draw));
            window.assert_fits(&format!("{preset:?} {language}"));
            let mut places = BTreeSet::new();
            for (icon, text, _) in ALL.iter().rev() {
                let name = window.i18n.t(text);
                let pos = middle(window.named(&name));
                assert!(pos.x < SMALLEST.x && places.insert((pos.x as i32, pos.y as i32)), "{name}: {pos:?}");
                press(pos).into_iter().for_each(|event| window.frame(vec![event], &mut draw));
                assert_eq!(general.settings().icon, *icon, "{preset:?}");
            }
            assert_eq!(places.len(), ALL.len());
        }
    }
}
