//! The part of the settings that is about the home page and the look.

use eframe::egui::Ui;
use pinus_egui_kit::theme::Theme;

use super::view_text;
use crate::design::look::titlebar::TitleBar;
use crate::design::look::{self, Caution, MacStyle, Os, Through, Transparency, Why, WindowBack};
use crate::design::{Tokens, parts};
use crate::general::General;
use crate::home::layout::HomeView;
use crate::i18n::I18n;
use crate::ui::{Cx, Page};

/// The part of the settings page that is about the home page and the look.
pub fn settings(ui: &mut Ui, cx: &mut Cx, general: &General) {
    let t = Tokens::new(cx.theme);
    parts::card(ui, &t, |ui| {
        parts::title(ui, &t, &cx.t("home-view"));
        let current = general.home_view();
        for view in HomeView::ALL {
            if ui.add(parts::radio(&t, view == current, &cx.t(view_text(view)))).clicked() {
                general.choose_home_view(view);
            }
        }
        parts::hint(ui, &t, &cx.t("home-view-hint"));
        ui.add_space(4.0);
        parts::title(ui, &t, &cx.t("home-edit-title"));
        parts::hint(ui, &t, &cx.t("home-edit-title-hint"));
        let can_edit = !cx.view.snapshot.accounts.is_empty();
        if ui.add_enabled(can_edit, parts::button(&t, &cx.t("home-edit"), false)).clicked() {
            *cx.page = Page::HomeEdit;
        }
    });
    ui.add_space(8.0);
    if general.has_mac_style() || Os::THIS.has_transparency() {
        parts::card(ui, &t, |ui| look_settings(ui, &t, cx, general));
        ui.add_space(8.0);
    }
}

fn look_settings(ui: &mut Ui, t: &Tokens, cx: &Cx, general: &General) {
    let settings = general.settings();
    if general.has_mac_style() {
        parts::title(ui, t, &cx.t("home-mac-style"));
        for (style, text) in [
            (MacStyle::Auto, "home-mac-style-auto"),
            (MacStyle::Previous, "home-mac-style-previous"),
            (MacStyle::New, "home-mac-style-new"),
        ] {
            if ui.add(parts::radio(t, style == settings.mac_style, &cx.t(text))).clicked() {
                general.change(|s| s.mac_style = style);
            }
        }
        parts::hint(ui, t, &cx.t("home-mac-style-hint"));
    }
    if !Os::THIS.has_transparency() {
        return;
    }
    ui.add_space(4.0);
    parts::title(ui, t, &cx.t("home-transparency"));
    for (transparency, text) in [
        (Transparency::System, "home-transparency-system"),
        (Transparency::Less, "home-transparency-less"),
        (Transparency::Off, "home-transparency-off"),
    ] {
        if ui.add(parts::radio(t, transparency == settings.transparency, &cx.t(text))).clicked() {
            general.change(|s| s.transparency = transparency);
        }
    }
    parts::hint(ui, t, &cx.t("home-transparency-hint"));
    let problem = general.no_material.lock().unwrap().clone();
    let system = look::system();
    let can_choose = !WindowBack::offered(system.build).is_empty();
    match general.look(system).why {
        Some(Why::System) => _ = ui.label(cx.t("home-opaque-system")),
        Some(Why::NoMaterial) if can_choose => _ = ui.label(cx.t("home-opaque-choose")),
        Some(Why::NoMaterial) => _ = ui.label(cx.t("home-opaque-no-material")),
        Some(Why::Unknown) => _ = ui.label(cx.t("home-opaque-unknown")),
        None => {
            if let Some(problem) = problem {
                ui.label(cx.t("home-opaque-failed"));
                crate::ui::error(ui, cx.theme, &problem);
            }
        }
    }
    back_settings(ui, t, cx.i18n, general, system.build);
    if Os::THIS == Os::Windows {
        tint_settings(ui, t, cx.i18n, general);
        title_bar_settings(ui, t, cx.i18n, cx.theme, general);
    }
}

/// The messages of the names of the choices.
const BACKS: [(WindowBack, &str); 7] = [
    (WindowBack::Auto, "home-back-auto"),
    (WindowBack::Mica, "home-back-mica"),
    (WindowBack::MicaAlt, "home-back-mica-alt"),
    (WindowBack::Acrylic, "home-back-acrylic"),
    (WindowBack::Blur, "home-back-blur"),
    (WindowBack::Solid, "home-back-solid"),
    (WindowBack::System, "home-back-system"),
];

fn back_name(back: WindowBack) -> &'static str {
    BACKS.iter().find(|(b, _)| *b == back).map_or("home-back-auto", |(_, name)| name)
}

/// Whether the window that is open now can show the choice, or only a new
/// one can.
fn needs_restart(general: &General, back: WindowBack) -> bool {
    let made = *general.made.lock().unwrap();
    let wanted = back.is_see_through() && general.settings().transparency != Transparency::Off;
    made.is_some_and(|made| wanted && !made.see_through && general.look(look::system()).why.is_none())
}

/// Only where there is something to choose, which is never outside of Windows.
/// What has a catch says which one.
fn back_settings(ui: &mut Ui, t: &Tokens, i18n: &I18n, general: &General, build: Option<u32>) {
    let offered = WindowBack::offered(build);
    if offered.is_empty() {
        return;
    }
    ui.add_space(4.0);
    ui.horizontal(|ui| {
        let title = i18n.t("home-back");
        parts::title(ui, t, &title);
        parts::info(ui, t, i18n, &title, &i18n.t("home-back-hint"));
    });
    let current = general.settings().window_back.here(build);
    for back in [WindowBack::Auto].into_iter().chain(offered) {
        let name = i18n.t(back_name(back));
        let text = match back.caution(build) {
            None => name,
            Some(Caution::Undocumented) => i18n.tf("home-back-undocumented", &[("name", name.into())]),
            Some(Caution::Slow) => i18n.tf("home-back-slow", &[("name", name.into())]),
        };
        if ui.add(parts::radio(t, back == current, &text)).clicked() {
            general.change(|s| s.window_back = back);
        }
    }
    if needs_restart(general, current) {
        parts::hint(ui, t, &i18n.t("home-back-restart"));
    }
}

/// How much the panels cover what is behind the window. It only means
/// something while the window is see-through, and otherwise says so.
fn tint_settings(ui: &mut Ui, t: &Tokens, i18n: &I18n, general: &General) {
    ui.add_space(4.0);
    ui.horizontal(|ui| {
        let title = i18n.t("home-tint");
        parts::title(ui, t, &title);
        parts::info(ui, t, i18n, &title, &i18n.t("home-tint-hint"));
    });
    let see_through = general.look(look::system()).through != Through::Opaque;
    let steps = look::TINTS.map(|(tint, name)| (tint, i18n.t(name)));
    let current = general.settings().panel_tint();
    let chosen = ui.add_enabled_ui(see_through, |ui| parts::segments(ui, t, current, &steps)).inner;
    if let Some(tint) = chosen {
        general.change(|s| s.panel_tint = tint);
    }
    if !see_through {
        parts::hint(ui, t, &i18n.t("home-tint-opaque"));
    }
}

/// The app's own title bar or the system's. A change is used by the next
/// window, and `--system-frame` always gives the system's.
fn title_bar_settings(ui: &mut Ui, t: &Tokens, i18n: &I18n, theme: &Theme, general: &General) {
    ui.add_space(4.0);
    ui.horizontal(|ui| {
        let title = i18n.t("home-titlebar");
        parts::title(ui, t, &title);
        parts::info(ui, t, i18n, &title, &i18n.t("home-titlebar-hint"));
    });
    let current = general.settings().title_bar;
    for (bar, text) in [(TitleBar::Fluent, "home-titlebar-fluent"), (TitleBar::System, "home-titlebar-system")] {
        if ui.add(parts::radio(t, bar == current, &i18n.t(text))).clicked() {
            general.change(|s| s.title_bar = bar);
        }
    }
    let made = general.made.lock().unwrap().and_then(|made| made.title_bar);
    if made.is_some_and(|made| made != current) {
        parts::hint(ui, t, &i18n.t("home-titlebar-restart"));
    }
    if let Some(problem) = general.frame_problem.lock().unwrap().clone() {
        crate::ui::error(ui, theme, &problem);
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use eframe::egui::{Context, Event, Modifiers, PointerButton, Pos2, RawInput, Rect, Shape, vec2};
    use pinus_egui_kit::theme::Preset;
    use tailsocks_backend::Backend;

    use super::super::testing::{Window, two};
    use super::*;
    use crate::general::Given;

    #[test]
    fn the_settings_offer_what_this_windows_can_have_behind_a_window() {
        let (general, ctx) = (General::pretended(Given::default()), Context::default());
        let (i18n, t) = (I18n::new(Some("en")), Tokens::new(&Preset::Fluent.theme(true)));
        let frame = |build: Option<u32>, events: Vec<Event>| {
            let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, vec2(900.0, 600.0)));
            let mut out = ctx.run_ui(RawInput { screen_rect, events, ..RawInput::default() }, |ui| {
                back_settings(ui, &t, &i18n, &general, build);
            });
            out.textures_delta.clear(); // nothing is painted
            let text = |shape: &Shape| match shape {
                Shape::Text(text) => Some((text.galley.text().to_owned(), text.visual_bounding_rect().center())),
                _ => None,
            };
            out.shapes.iter().filter_map(|shape| text(&shape.shape)).collect::<Vec<_>>()
        };
        for build in [None, Some(9600)] {
            assert!(frame(build, vec![]).is_empty(), "{build:?}");
        }
        for (build, names) in [
            (26100, &["Automatic", "Mica", "Mica Alt", "Acrylic", "Blur (not officially supported)"][..]),
            (19045, &["Automatic", "Acrylic (not officially supported, moving the window may be slow)"][..]),
        ] {
            frame(Some(build), vec![]);
            let shown = frame(Some(build), vec![]);
            assert!(names.iter().all(|name| shown.iter().any(|(text, _)| text == name)), "{shown:?}");
        }
        let has_mica = |build| frame(Some(build), vec![]).iter().any(|(text, _)| text == "Mica");
        assert!(has_mica(26100) && !has_mica(19045), "it would be something else there");

        let click = |build: u32, name: &str| {
            (0..3).for_each(|_| drop(frame(Some(build), vec![])));
            let pos = frame(Some(build), vec![]).iter().find(|(text, _)| text == name).unwrap().1;
            let (button, modifiers) = (PointerButton::Primary, Modifiers::NONE);
            let press = |pressed| Event::PointerButton { pos, button, pressed, modifiers };
            for event in [Event::PointerMoved(pos), press(true), press(false)] {
                frame(Some(build), vec![event]);
            }
            general.settings().window_back
        };
        assert_eq!(general.settings().window_back, WindowBack::Auto);
        assert_eq!(click(26100, "Acrylic"), WindowBack::Acrylic);
        assert_eq!(click(26100, "Mica Alt"), WindowBack::MicaAlt);
        frame(Some(19045), vec![]);
        assert_eq!(general.settings().window_back, WindowBack::MicaAlt, "drawing changes nothing");
        assert_eq!(click(26100, "Automatic"), WindowBack::Auto);
    }

    /// A new title bar is used by the next window, and the card says so.
    #[test]
    fn the_title_bar_is_chosen_for_the_next_window() {
        let (general, ctx) = (General::pretended(Given::default()), Context::default());
        let (i18n, theme) = (I18n::new(Some("en")), Preset::Fluent.theme(true));
        let t = Tokens::new(&theme);
        let frame = |events: Vec<Event>| {
            let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, vec2(900.0, 600.0)));
            let mut out = ctx.run_ui(RawInput { screen_rect, events, ..RawInput::default() }, |ui| {
                title_bar_settings(ui, &t, &i18n, &theme, &general);
                tint_settings(ui, &t, &i18n, &general);
            });
            out.textures_delta.clear(); // nothing is painted
            let text = |shape: &Shape| match shape {
                Shape::Text(text) => Some((text.galley.text().to_owned(), text.visual_bounding_rect().center())),
                _ => None,
            };
            out.shapes.iter().filter_map(|shape| text(&shape.shape)).collect::<Vec<_>>()
        };
        let restart = i18n.t("home-titlebar-restart");
        let shows = |text: &str| frame(vec![]).iter().any(|(shown, _)| shown == text);
        assert!(shows("Windows 11") && shows("System") && shows("Standard") && !shows(&restart));
        *general.made.lock().unwrap() = Some(look::Made { see_through: true, title_bar: Some(TitleBar::Fluent) });
        let pos = frame(vec![]).iter().find(|(text, _)| text == "System").unwrap().1;
        let (button, modifiers) = (PointerButton::Primary, Modifiers::NONE);
        let press = |pressed| Event::PointerButton { pos, button, pressed, modifiers };
        for event in [Event::PointerMoved(pos), press(true), press(false)] {
            frame(vec![event]);
        }
        assert_eq!(general.settings().title_bar, TitleBar::System);
        assert!(shows(&restart), "only a new window has it");
        *general.frame_problem.lock().unwrap() = Some("no subclass".into());
        assert!(shows("no subclass"), "a failure is never hidden");
    }

    #[test]
    fn the_settings_choose_the_view_and_open_the_editor() {
        let general = General::pretended(Given::default());
        let mut window = Window::new(HomeView::Accounts, two());
        let i18n = I18n::new(Some("en"));
        let backend: Arc<dyn Backend> = window.fake.clone();
        let (view, theme) = (backend.view(), Preset::Mac.theme(true));
        let mut page = Page::Settings;
        let mut draw = |window: &mut Window, events: Vec<Event>| {
            let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, vec2(900.0, 1200.0)));
            let mut found = Vec::new();
            let mut out = window.ctx.run_ui(RawInput { screen_rect, events, ..RawInput::default() }, |ui| {
                let mut account = None;
                let (backend, view, i18n, theme) = (&backend, &view, &i18n, &theme);
                let mut cx = Cx { backend, view, i18n, theme, account: &mut account, page: &mut page };
                settings(ui, &mut cx, &general);
            });
            out.textures_delta.clear(); // nothing is painted
            for shape in &out.shapes {
                if let Shape::Text(text) = &shape.shape {
                    found.push((text.galley.text().to_owned(), text.visual_bounding_rect().center()));
                }
            }
            (found, page)
        };
        let mut click = |text: &str| {
            (0..3).for_each(|_| drop(draw(&mut window, vec![])));
            let found = draw(&mut window, vec![]).0;
            let pos = found.iter().find(|(shown, _)| shown == text).unwrap_or_else(|| panic!("{found:?}")).1;
            let (button, modifiers) = (PointerButton::Primary, Modifiers::NONE);
            let press = |pressed| Event::PointerButton { pos, button, pressed, modifiers };
            let events = [Event::PointerMoved(pos), press(true), press(false)];
            events.map(|event| draw(&mut window, vec![event]).1)[2]
        };
        assert_eq!(click("One account"), Page::Settings);
        assert_eq!(general.home_view(), HomeView::One);
        assert_eq!(click("Previous, before macOS 26"), Page::Settings);
        assert_eq!(general.settings().mac_style, MacStyle::Previous);
        assert_eq!(click("Arrange the home page"), Page::HomeEdit);
    }
}
