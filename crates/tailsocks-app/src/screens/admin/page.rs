//! The admin console as a page of the navigation. The same console as the one
//! that the accounts page opens, with the same state, but without a way back,
//! and with the profile in the header. While its experiment is off, the page
//! is one line that says so and the switch of the experiment. Nothing is
//! read from a network then.

use eframe::egui::Ui;

use super::Console;
use crate::design::{Tokens, layout, parts};
use crate::experimental::{self, Feature};
use crate::screens::settings::mcp;
use crate::ui::Cx;

/// The width of the line and its switch.
const OFF: f32 = 720.0;

impl Console {
    /// Whether the console is there: it is open, or on, or in use. Opens it if
    /// it is not open yet.
    fn on_page(&mut self, ui: &Ui, cx: &Cx) -> bool {
        let on = self.is_open() || experimental::shown(ui, cx, Feature::Admin, false);
        if on && !self.is_open() {
            self.open();
        }
        on
    }

    /// The header of [`crate::ui::Page::Admin`].
    pub fn page_header(&mut self, ui: &mut Ui, cx: &Cx) {
        self.on_page(ui, cx);
        let t = Tokens::new(cx.theme);
        let open = self.0.as_mut();
        parts::page_header(ui, &t, cx.i18n, &cx.t("admin-title"), |ui| {
            if let Some(open) = open {
                open.picker(ui, &t);
            }
        });
    }

    /// What is under it.
    pub fn page_ui(&mut self, ui: &mut Ui, cx: &Cx) {
        if self.on_page(ui, cx) {
            return self.ui(ui, cx);
        }
        let texts = ("exp-admin", "exp-admin-hint", "admin-experimental");
        layout::page(ui, |ui| layout::measure(ui, OFF, |ui| mcp::off(ui, cx, Feature::Admin, texts)));
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;
    use tailsocks_backend::Call;

    use super::*;
    use crate::experimental::Switches;
    use crate::screens::nodes::testing::{Window, account};

    fn window() -> Window {
        let mut window = Window::new(vec![account(0)]);
        window.size = eframe::egui::vec2(670.0, 800.0);
        *window.fake.answers.lock().unwrap() = (0..8).map(|_| Ok(json!({"profiles": []}))).collect();
        window
    }

    /// The page as the window draws it, with the switch that the user has.
    fn draw(window: &mut Window, console: &mut Console, on: bool) {
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let mut switches = Switches::default();
            switches.set(Feature::Admin, on);
            experimental::publish(ui.ctx(), switches, false);
            console.page_header(ui, cx);
            console.page_ui(ui, cx);
        };
        window.settle(&mut draw);
    }

    /// With the experiment off the page is one line and the switch, which turns
    /// it on like the one of the experimental features. Nothing of a network
    /// is read, and nothing is open.
    #[test]
    fn while_it_is_off_the_page_has_a_line_and_the_switch() {
        let (mut window, mut console) = (window(), Console::default());
        draw(&mut window, &mut console, false);
        let (line, switch) = ("Experimental: off for now", "Administering a whole network");
        assert!(window.shows(line) && window.shows(switch), "{:?}", window.texts());
        assert!(!console.is_open() && !window.shows("Profiles"), "{:?}", window.texts());
        assert!(window.hears(switch), "a switch that a screen reader finds");
        let calls = window.fake.calls.lock().unwrap();
        assert!(calls.iter().all(|call| matches!(call, Call::AdminProfiles {})), "it only looks");
        drop(calls);

        let mut asked = None;
        let mut draw_click = |ui: &mut Ui, cx: &mut Cx| {
            experimental::publish(ui.ctx(), Switches::default(), false);
            console.page_header(ui, cx);
            console.page_ui(ui, cx);
            asked = asked.or(experimental::take_wanted(ui.ctx()));
        };
        window.click(switch, &mut draw_click);
        assert_eq!(asked, Some(Feature::Admin));

        // With the experiment on, the page is the console itself.
        draw(&mut window, &mut console, true);
        assert!(console.is_open() && !window.shows(line), "{:?}", window.texts());
        assert!(window.shows("No profiles yet"), "{:?}", window.texts());
    }
}
