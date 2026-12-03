//! The unified window of macOS, as Finder, Music and System Settings have it:
//! no title bar of its own, the sidebar runs up to the top edge under the
//! traffic lights, and the page title with its buttons sits in the same row
//! as those lights.
//!
//! The window is made with a full-size content view and a transparent title
//! bar (see `main.rs`); the lights stay the system's and are only moved to
//! the middle of the toolbar row. Where they are and what the app must leave
//! free for them are plain functions here. The empty part of the row moves
//! the window, and a double click there zooms it, as the system's title bar
//! did.

use eframe::egui::{Context, Id, Rangef, Rect, Sense, Ui, Vec2, ViewportCommand, vec2};

/// The toolbar row: as high as `Tokens::bar` on macOS.
pub const ROW: f32 = 52.0;
/// The close button's distance from the left edge of the window, as in a
/// window with a unified toolbar.
pub const LIGHTS_LEFT: f32 = 20.0;
/// What the three lights take, with room after them: from the left edge and
/// from the top. On macOS 26 they end about 80 points from the left edge.
pub const LIGHTS: Vec2 = vec2(90.0, ROW);

/// What must stay free for the traffic lights, in points from the window's
/// top left corner.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Insets {
    /// The sidebar's first row starts at least this far from the top.
    pub sidebar_top: f32,
    /// The toolbar row's content starts at least this far from the left.
    pub row_left: f32,
}

/// In full screen the lights are hidden (they come with the menu bar), so
/// nothing needs to stay free. Otherwise they are over the sidebar if it is
/// shown, and over the toolbar row if not.
pub fn insets(full_screen: bool, sidebar: bool) -> Insets {
    match (full_screen, sidebar) {
        (true, _) => Insets::default(),
        (false, true) => Insets { sidebar_top: LIGHTS.y, row_left: 0.0 },
        (false, false) => Insets { sidebar_top: 0.0, row_left: LIGHTS.x },
    }
}

/// The insets of this window now.
pub fn now(ctx: &Context, sidebar: bool) -> Insets {
    insets(full_screen(ctx), sidebar)
}

pub fn full_screen(ctx: &Context) -> bool {
    ctx.input(|i| i.viewport().fullscreen.unwrap_or(false))
}

/// Where the lights go: centred in the toolbar row.
pub fn lights_row() -> Rangef {
    Rangef::new(0.0, ROW)
}

/// What a double click on the empty part of the row does.
pub fn double_click(maximized: bool) -> ViewportCommand {
    ViewportCommand::Maximized(!maximized)
}

/// Makes the empty part of `rect` move the window. Call it before the widgets
/// in that rect are added: those come later, so they get the pointer first.
pub fn drag_area(ui: &Ui, rect: Rect, salt: &str) {
    let response = ui.interact(rect, Id::unique(("unified-drag", salt)), Sense::click_and_drag());
    let ctx = ui.ctx();
    if response.double_clicked() {
        let maximized = ctx.input(|i| i.viewport().maximized.unwrap_or(false));
        ctx.send_viewport_cmd(double_click(maximized));
    } else if response.drag_started() {
        ctx.send_viewport_cmd(ViewportCommand::StartDrag);
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{self, Event, Modifiers, PointerButton, Pos2, RawInput, ViewportId, pos2};

    use super::*;

    #[test]
    fn the_lights_need_room_only_outside_of_full_screen() {
        assert_eq!(insets(false, true), Insets { sidebar_top: 52.0, row_left: 0.0 });
        assert_eq!(insets(false, false), Insets { sidebar_top: 0.0, row_left: 90.0 });
        assert_eq!(insets(true, true), Insets::default());
        assert_eq!(insets(true, false), Insets::default());
        // The lights fit in what is left for them.
        const { assert!(LIGHTS_LEFT + 3.0 * 14.0 + 2.0 * 9.0 < LIGHTS.x) };
        assert_eq!(lights_row().center(), ROW / 2.0);
        assert_eq!(double_click(false), ViewportCommand::Maximized(true));
        assert_eq!(double_click(true), ViewportCommand::Maximized(false));
    }

    /// Commands of the window after a press and a release at `pos`, twice
    /// for a double click.
    fn commands(pos: Pos2, double: bool, drag_to: Option<Pos2>) -> Vec<ViewportCommand> {
        let ctx = egui::Context::default();
        let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, vec2(800.0, 600.0)));
        let modifiers = Modifiers::NONE;
        let press = |pos, pressed| Event::PointerButton { pos, button: PointerButton::Primary, pressed, modifiers };
        let mut steps = vec![vec![], vec![Event::PointerMoved(pos)], vec![press(pos, true)]];
        match drag_to {
            Some(to) => steps.extend([vec![Event::PointerMoved(to)], vec![Event::PointerMoved(to + vec2(5.0, 0.0))]]),
            None => steps.push(vec![press(pos, false)]),
        }
        if double {
            steps.extend([vec![press(pos, true)], vec![press(pos, false)]]);
        }
        let mut clicked = false;
        let mut all = Vec::new();
        for events in steps {
            let input = RawInput { screen_rect, events, ..RawInput::default() };
            let mut out = ctx.run_ui(input, |ui| {
                drag_area(ui, Rect::from_min_size(Pos2::ZERO, vec2(800.0, ROW)), "test");
                let button = ui.put(Rect::from_min_size(pos2(700.0, 10.0), vec2(60.0, 30.0)), egui::Button::new("B"));
                clicked |= button.clicked();
            });
            out.textures_delta.clear(); // nothing is painted
            if let Some(viewport) = out.viewport_output.get(&ViewportId::ROOT) {
                all.extend(viewport.commands.iter().cloned());
            }
        }
        if clicked {
            all.push(ViewportCommand::Title("clicked".into()));
        }
        all
    }

    #[test]
    fn the_empty_row_moves_and_zooms_but_buttons_stay_buttons() {
        let empty = pos2(300.0, 20.0);
        assert!(commands(empty, false, Some(pos2(340.0, 20.0))).contains(&ViewportCommand::StartDrag));
        assert!(commands(empty, true, None).contains(&ViewportCommand::Maximized(true)));
        let on_button = commands(pos2(720.0, 25.0), false, None);
        assert!(on_button.contains(&ViewportCommand::Title("clicked".into())), "{on_button:?}");
        assert!(!on_button.iter().any(|c| matches!(c, ViewportCommand::StartDrag | ViewportCommand::Maximized(_))));
        // Below the row it is the page.
        let below = commands(pos2(300.0, 200.0), true, None);
        assert!(!below.iter().any(|c| matches!(c, ViewportCommand::StartDrag | ViewportCommand::Maximized(_))));
    }
}
