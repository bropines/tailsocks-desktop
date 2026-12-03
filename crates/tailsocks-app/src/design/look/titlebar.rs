//! The title bar of a Fluent window, drawn by the app as WinUI 3 apps draw
//! theirs: 32 points high, the icon and the name on the left, and the three
//! caption buttons of 46 x 32 on the right.
//!
//! What is where, what a button looks like in each state and what a click
//! does are plain functions here, tested on every system. On Windows the
//! window has no decorations, and [`win`] answers the system's hit tests with
//! [`hit`]: the empty part of the bar is the caption (so moving, Aero Snap, a
//! double click and the system menu are the system's own), the edges resize,
//! and the maximize button is the system's too, so that Windows 11 shows its
//! Snap layouts over it. Elsewhere it is only drawn for pictures of the
//! Windows look (`--demo --look fluent`), under the system's own title bar.
//!
//! The bar is one with the window, as in Windows 11 Settings: the same
//! material as the navigation pane under it, the pane's column starting with
//! the icon and the name (and the button of a hidden navigation), and the
//! page's layer, with its round corner, below the bar. Whatever egui puts
//! into the bar that can be clicked (that button, a menu or a dialog over
//! it) is a hole in the caption: [`hit`] answers client there.

use eframe::egui::{
    self, Align2, Color32, ColorImage, Context, FontFamily, FontId, Id, Painter, Pos2, Rect, Sense, Stroke,
    TextureHandle, TextureOptions, Ui, Vec2, ViewportCommand, pos2, vec2,
};
use serde::{Deserialize, Serialize};

use super::{Os, WindowBack};
use crate::design::{Tokens, fonts};
use crate::icon::AppIcon;

#[cfg(windows)]
mod win;

/// The setting "Title bar", only on Windows.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum TitleBar {
    /// Drawn by the app, as in Windows 11.
    #[default]
    Fluent,
    /// The system's usual one.
    System,
}

/// How the main window gets its title bar.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Frame {
    /// The system's, and the app draws none.
    #[default]
    System,
    /// The window has no decorations, and the app draws all of the bar, with
    /// the system's help for moving, resizing and Snap layouts.
    Own,
    /// The system's stays, and the app's is drawn under it to be seen. Only
    /// for pictures of the Windows look on other systems.
    Under,
}

/// Whether the app may touch the window frame (corners, border). `saved` is
/// the material the user chose, never the effective one: with "Leave to the
/// system" the app changes nothing, even when the effective look fell back to
/// Auto (transparency effects off, window for sending first).
#[cfg(any(windows, test))]
fn styles_frame(saved: WindowBack) -> bool {
    saved != WindowBack::System
}

impl Frame {
    /// `system_frame` is `--system-frame`, which always wins, so that a
    /// broken frame cannot lock anybody out. `fluent` is whether the window
    /// has the Windows look.
    pub fn of(os: Os, setting: TitleBar, system_frame: bool, fluent: bool) -> Frame {
        match os {
            Os::Windows if setting == TitleBar::Fluent && !system_frame && fluent => Frame::Own,
            Os::Windows => Frame::System,
            _ if fluent => Frame::Under,
            _ => Frame::System,
        }
    }

    /// What the window was made with, for the settings.
    pub fn setting(self) -> TitleBar {
        if self == Frame::Own { TitleBar::Fluent } else { TitleBar::System }
    }
}

pub const HEIGHT: f32 = 32.0;
pub const BUTTON: Vec2 = vec2(46.0, HEIGHT);
const ICON: f32 = 16.0;
const ICON_LEFT: f32 = 16.0;
/// The button for a hidden navigation, before the icon.
const MENU_LEFT: f32 = 4.0;
const MENU_GAP: f32 = 8.0;
/// Between the icon and the name.
const ICON_GAP: f32 = 16.0;
const CAPTION_SIZE: f32 = 12.0;
const GLYPH_SIZE: f32 = 10.0;
/// Of the zones that resize the window, inside it.
pub const EDGE: f32 = 5.0;
/// Less at the top, where the caption buttons are.
pub const TOP_EDGE: f32 = 4.0;
/// How far along an edge its corner reaches.
pub const CORNER: f32 = 16.0;
/// The close button under the pointer, as in Windows 11.
pub const CLOSE_RED: Color32 = Color32::from_rgb(0xC4, 0x2B, 0x1C);

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Button {
    Minimize,
    Maximize,
    Close,
}

pub const BUTTONS: [Button; 3] = [Button::Minimize, Button::Maximize, Button::Close];

/// The buttons in a bar `width` wide, from its left edge.
pub fn buttons(width: f32) -> [(Button, Rect); 3] {
    let right = width.max(BUTTON.x * 3.0);
    BUTTONS.map(|button| {
        let from_right = (3 - BUTTONS.iter().position(|b| *b == button).unwrap_or(0)) as f32;
        (button, Rect::from_min_size(pos2(right - from_right * BUTTON.x, 0.0), BUTTON))
    })
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Edge {
    Top,
    Bottom,
    Left,
    Right,
    TopLeft,
    TopRight,
    BottomLeft,
    BottomRight,
}

/// What is at a point of the window.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Hit {
    /// The app's own content.
    Client,
    /// The empty part of the bar, which moves the window.
    Caption,
    Button(Button),
    /// It resizes the window.
    Edge(Edge),
}

/// What is at `p` in a window of `size`, all in points. A maximized window
/// cannot be resized. `holes` are what egui can be clicked on in the bar:
/// they are the app's own, but the edges and the caption buttons stay.
pub fn hit(size: Vec2, p: Pos2, maximized: bool, holes: &[Rect]) -> Hit {
    if p.x < 0.0 || p.y < 0.0 || p.x >= size.x || p.y >= size.y {
        return Hit::Client;
    }
    if !maximized && let Some(edge) = edge(size, p) {
        return Hit::Edge(edge);
    }
    if p.y >= HEIGHT {
        return Hit::Client;
    }
    match buttons(size.x).into_iter().find(|(_, rect)| rect.contains(p)) {
        Some((button, _)) => Hit::Button(button),
        None if holes.iter().any(|hole| hole.contains(p)) => Hit::Client,
        None => Hit::Caption,
    }
}

/// The parts of `rects` that are in the bar of a window `width` wide: only
/// those can be holes in its caption.
pub fn holes(rects: impl IntoIterator<Item = Rect>, width: f32) -> Vec<Rect> {
    let bar = Rect::from_min_size(Pos2::ZERO, vec2(width, HEIGHT));
    rects.into_iter().map(|rect| rect.intersect(bar)).filter(|rect| rect.is_positive()).collect()
}

/// Where egui shows something over the page that can be clicked: menus,
/// pop-ups and dialogs, not the panels and not tooltips. As of the last frame.
fn popups(ctx: &Context) -> Vec<Rect> {
    ctx.memory(|memory| {
        let areas = memory.areas();
        let over = |layer: &egui::LayerId| matches!(layer.order, egui::Order::Middle | egui::Order::Foreground);
        let visible = areas.visible_layer_ids().into_iter().filter(over);
        visible.filter_map(|layer| memory.area_rect(layer.id)).collect()
    })
}

/// The button for a hidden navigation, 40 points wide as in WinUI, and where
/// the icon starts after it.
pub fn caption_layout(menu: bool) -> (Option<Rect>, f32) {
    if !menu {
        return (None, ICON_LEFT);
    }
    let button = Rect::from_min_size(pos2(MENU_LEFT, 2.0), vec2(40.0, HEIGHT - 4.0));
    (Some(button), button.right() + MENU_GAP)
}

fn edge(size: Vec2, p: Pos2) -> Option<Edge> {
    let (left, right) = (p.x < EDGE, p.x >= size.x - EDGE);
    let (top, bottom) = (p.y < TOP_EDGE, p.y >= size.y - EDGE);
    let (near_left, near_right) = (p.x < CORNER, p.x >= size.x - CORNER);
    let (near_top, near_bottom) = (p.y < CORNER, p.y >= size.y - CORNER);
    let table = [
        ((top && near_left) || (left && near_top), Edge::TopLeft),
        ((top && near_right) || (right && near_top), Edge::TopRight),
        ((bottom && near_left) || (left && near_bottom), Edge::BottomLeft),
        ((bottom && near_right) || (right && near_bottom), Edge::BottomRight),
        (top, Edge::Top),
        (bottom, Edge::Bottom),
        (left, Edge::Left),
        (right, Edge::Right),
    ];
    table.into_iter().find(|(is, _)| *is).map(|(_, edge)| edge)
}

/// The answer to `WM_NCHITTEST` for what is there (the documented `HT*`
/// values, the same on 32 and 64 bits). Minimize and close are the app's
/// own buttons (`HTCLIENT`), so that egui gets their hover and click; only
/// the maximize button is the system's, for the Snap layouts of Windows 11.
pub fn hit_code(hit: Hit) -> u32 {
    match hit {
        Hit::Client | Hit::Button(Button::Minimize | Button::Close) => 1, // HTCLIENT
        Hit::Caption => 2,                                                // HTCAPTION
        Hit::Button(Button::Maximize) => 9,                               // HTMAXBUTTON
        Hit::Edge(Edge::Left) => 10,
        Hit::Edge(Edge::Right) => 11,
        Hit::Edge(Edge::Top) => 12,
        Hit::Edge(Edge::TopLeft) => 13,
        Hit::Edge(Edge::TopRight) => 14,
        Hit::Edge(Edge::Bottom) => 15,
        Hit::Edge(Edge::BottomLeft) => 16,
        Hit::Edge(Edge::BottomRight) => 17,
    }
}

/// The point of a mouse message of the non-client area: screen pixels, each
/// a signed 16-bit half of `lparam` (`GET_X_LPARAM`, `GET_Y_LPARAM`), which
/// are below zero on a monitor left of or above the main one.
pub fn lparam_point(lparam: isize) -> (i32, i32) {
    (i32::from(lparam as u16 as i16), i32::from((lparam >> 16) as u16 as i16))
}

/// What the system says of the maximize button, which it tracks itself.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Nc {
    /// `WM_NCMOUSEMOVE`, over the button or elsewhere in the non-client area.
    Move { on_max: bool },
    /// `WM_NCMOUSELEAVE`: out of the non-client area.
    Leave,
    /// `WM_NCLBUTTONDOWN` or `WM_NCLBUTTONDBLCLK` over the button.
    Down,
    /// `WM_NCLBUTTONUP` over the button.
    Up,
}

/// The button's next state, and whether the window is maximized or restored
/// now: only for a release where the press was, as with any button.
pub fn track(state: State, event: Nc) -> (State, bool) {
    match event {
        Nc::Move { on_max: true } if state == State::Pressed => (State::Pressed, false),
        Nc::Move { on_max: true } => (State::Hover, false),
        Nc::Move { on_max: false } | Nc::Leave => (State::Rest, false),
        Nc::Down => (State::Pressed, false),
        Nc::Up => (State::Hover, state == State::Pressed),
    }
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum State {
    #[default]
    Rest,
    Hover,
    Pressed,
}

impl State {
    fn of(response: &egui::Response) -> State {
        if response.is_pointer_button_down_on() {
            State::Pressed
        } else if response.hovered() {
            State::Hover
        } else {
            State::Rest
        }
    }
}

/// The fill of a button and the colour of its glyph. An inactive window has
/// dimmer glyphs.
pub fn paint(t: &Tokens, button: Button, state: State, active: bool) -> (Color32, Color32) {
    let rest = if active { t.text } else { t.weak };
    match (button, state) {
        (_, State::Rest) => (Color32::TRANSPARENT, rest),
        (Button::Close, State::Hover) => (CLOSE_RED, Color32::WHITE),
        (Button::Close, State::Pressed) => (CLOSE_RED.gamma_multiply(0.9), Color32::from_white_alpha(0xB3)),
        (_, State::Hover) => (t.hover, t.text),
        // SubtleFillColorTertiary is about two thirds of the secondary one.
        (_, State::Pressed) => (t.hover.gamma_multiply(0.65), t.weak),
    }
}

/// Of Segoe Fluent Icons and Segoe MDL2 Assets, which have the same ones.
pub fn glyph(button: Button, maximized: bool) -> char {
    match button {
        Button::Minimize => '\u{E921}',
        Button::Maximize if maximized => '\u{E923}',
        Button::Maximize => '\u{E922}',
        Button::Close => '\u{E8BB}',
    }
}

/// What a click on a button does.
pub fn action(button: Button, maximized: bool) -> ViewportCommand {
    match button {
        Button::Minimize => ViewportCommand::Minimized(true),
        Button::Maximize => ViewportCommand::Maximized(!maximized),
        Button::Close => ViewportCommand::Close,
    }
}

/// The font of the glyphs, if Windows has one. Otherwise they are drawn with
/// lines.
fn glyph_font(ctx: &Context) -> Option<FontFamily> {
    fonts::has_fluent_icons(ctx).then(|| FontFamily::Name(fonts::FLUENT_ICONS.into()))
}

/// The bar of one window.
#[derive(Default)]
pub struct Bar {
    frame: Frame,
    icon: Option<(AppIcon, TextureHandle)>,
    /// Why the system cannot help with the bar, if it cannot.
    pub problem: Option<String>,
    #[cfg(windows)]
    hooked: Option<isize>,
}

impl Bar {
    pub fn new(frame: Frame) -> Bar {
        Bar { frame, ..Bar::default() }
    }

    pub fn frame(&self) -> Frame {
        self.frame
    }

    /// Draws the bar at the top of the window, above everything else, if the
    /// window has the app's own one. Call it before the other panels. `menu`
    /// is the name of the button for a hidden navigation, if the bar has it;
    /// returns whether it was clicked.
    pub fn show(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        window: &eframe::Frame,
        look: (AppIcon, WindowBack),
        menu: Option<&str>,
    ) -> bool {
        if self.frame == Frame::System {
            return false;
        }
        let (icon, saved) = look;
        let native = self.native(ui.ctx(), window, saved);
        let texture = self.texture(ui.ctx(), icon);
        // The same material as the navigation pane, so the two are one.
        let panel = egui::Panel::top("titlebar").exact_size(HEIGHT).resizable(false).show_separator_line(false);
        let drawn =
            panel.frame(egui::Frame::new().fill(t.base)).show(ui, |ui| draw(ui, t, Some(&texture), native, menu));
        let (clicked, own) = drawn.inner;
        let width = ui.ctx().content_rect().width();
        let holes = holes(own.into_iter().chain(popups(ui.ctx())), width);
        self.tell(ui.ctx(), &holes);
        clicked
    }

    /// What can be clicked in the bar, for the system's hit tests.
    #[cfg(windows)]
    fn tell(&self, ctx: &Context, holes: &[Rect]) {
        if let Some(hwnd) = self.hooked {
            win::update(hwnd, ctx.pixels_per_point(), holes);
        }
    }

    #[cfg(not(windows))]
    fn tell(&self, _: &Context, _: &[Rect]) {}

    fn texture(&mut self, ctx: &Context, icon: AppIcon) -> TextureHandle {
        if let Some((shown, texture)) = &self.icon
            && *shown == icon
        {
            return texture.clone();
        }
        let picture = icon.picture();
        let pixels = (ICON * 2.0) as u32; // sharp up to 200 %
        let texture = match image::RgbaImage::from_raw(picture.width, picture.height, picture.rgba) {
            Some(image) => {
                let small = image::imageops::thumbnail(&image, pixels, pixels);
                ColorImage::from_rgba_unmultiplied([pixels as usize; 2], small.as_raw())
            }
            None => ColorImage::filled([1, 1], Color32::TRANSPARENT), // never: the kit's sizes
        };
        let texture = ctx.load_texture("titlebar-icon", texture, TextureOptions::LINEAR);
        self.icon = Some((icon, texture.clone()));
        texture
    }

    /// The state of the maximize button, which the system tracks on Windows.
    #[cfg(windows)]
    fn native(&mut self, ctx: &Context, window: &eframe::Frame, saved: WindowBack) -> Option<State> {
        use raw_window_handle::{HasWindowHandle, RawWindowHandle};

        if self.frame != Frame::Own {
            return None;
        }
        if self.hooked.is_none() {
            let hwnd = match window.window_handle().map(|handle| handle.as_raw()) {
                Ok(RawWindowHandle::Win32(handle)) => handle.hwnd.get(),
                Ok(other) => {
                    self.problem = Some(format!("not a Win32 window: {other:?}"));
                    return None;
                }
                Err(e) => {
                    self.problem = Some(format!("no window handle: {e}"));
                    return None;
                }
            };
            self.hooked = Some(hwnd);
            if let Err(e) = win::install(hwnd, ctx) {
                self.problem = Some(e);
            }
            // Round corners as in Windows 11. A tool of the user may want its
            // own frame, so then nothing is changed.
            if styles_frame(saved)
                && let Err(e) = pinus_egui_kit::platform::backdrop::style_frame(hwnd, None)
            {
                self.problem.get_or_insert(e);
            }
        }
        win::state(self.hooked?)
    }

    #[cfg(not(windows))]
    fn native(&mut self, _: &Context, _: &eframe::Frame, _: WindowBack) -> Option<State> {
        None
    }
}

/// `native` is the state of the maximize button if the system tracks it, and
/// then also clicks it. `menu` is the name of the button for a hidden
/// navigation, if the bar has it. Returns whether that was clicked, and where
/// it is.
fn draw(
    ui: &mut Ui,
    t: &Tokens,
    icon: Option<&TextureHandle>,
    native: Option<State>,
    menu: Option<&str>,
) -> (bool, Option<Rect>) {
    let ctx = ui.ctx().clone();
    let (maximized, active, title) = ctx.input(|i| {
        let viewport = i.viewport();
        (viewport.maximized.unwrap_or(false), viewport.focused != Some(false), viewport.title.clone())
    });
    let title = title.unwrap_or_else(|| "TailSocks".into());
    let bar = ui.max_rect();
    let painter = ui.painter().clone();

    // First, so that the buttons over it get the pointer.
    let caption = ui.interact(bar, Id::unique("titlebar-caption"), Sense::click_and_drag());
    if caption.double_clicked() {
        ctx.send_viewport_cmd(ViewportCommand::Maximized(!maximized));
    } else if caption.drag_started() {
        ctx.send_viewport_cmd(ViewportCommand::StartDrag);
    }

    let (button, icon_left) = caption_layout(menu.is_some());
    let button = button.map(|rect| rect.translate(bar.min.to_vec2()));
    let mut clicked = false;
    if let (Some(rect), Some(name)) = (button, menu) {
        let id = Id::unique("titlebar-menu");
        clicked =
            crate::design::parts::icon_button_at(ui, t, rect, id, (crate::design::Icon::Menu, name), true).clicked();
    }
    if let Some(icon) = icon {
        let at = Rect::from_center_size(pos2(bar.left() + icon_left + ICON / 2.0, bar.center().y), Vec2::splat(ICON));
        painter.image(icon.id(), at, Rect::from_min_max(Pos2::ZERO, pos2(1.0, 1.0)), Color32::WHITE);
    }
    let first_button = bar.right() - BUTTON.x * 3.0;
    let text_left = bar.left() + icon_left + ICON + ICON_GAP;
    let colour = if active { t.text } else { t.weak };
    let clip = Rect::from_x_y_ranges(text_left..=first_button.max(text_left), bar.y_range());
    let font = FontId::proportional(CAPTION_SIZE);
    painter.with_clip_rect(clip).text(pos2(text_left, bar.center().y), Align2::LEFT_CENTER, title, font, colour);

    let glyphs = glyph_font(&ctx);
    for (button, rect) in buttons(bar.width()) {
        let rect = rect.translate(bar.min.to_vec2());
        let response = ui.interact(rect, Id::unique(("titlebar", button as u8)), Sense::click());
        let state = match native {
            Some(state) if button == Button::Maximize => state,
            _ => State::of(&response),
        };
        if response.clicked() && !(native.is_some() && button == Button::Maximize) {
            ctx.send_viewport_cmd(action(button, maximized));
        }
        let (fill, ink) = paint(t, button, state, active);
        painter.rect_filled(rect, 0.0, fill);
        draw_glyph(&painter, glyphs.clone(), rect.center(), button, maximized, ink);
    }
    (clicked, button)
}

fn draw_glyph(painter: &Painter, font: Option<FontFamily>, c: Pos2, button: Button, maximized: bool, ink: Color32) {
    if let Some(family) = font {
        let text = glyph(button, maximized).to_string();
        painter.text(c, Align2::CENTER_CENTER, text, FontId::new(GLYPH_SIZE, family), ink);
        return;
    }
    // The same shapes with lines, 10 points wide, when neither font is there.
    let stroke = Stroke::new(1.0, ink);
    let half = GLYPH_SIZE / 2.0;
    match button {
        Button::Minimize => _ = painter.line_segment([c - vec2(half, 0.0), c + vec2(half, 0.0)], stroke),
        Button::Maximize if maximized => {
            let front = Rect::from_center_size(c + vec2(-1.0, 1.0), Vec2::splat(GLYPH_SIZE - 2.0));
            painter.rect_stroke(front, 1.0, stroke, egui::StrokeKind::Middle);
            let (a, b) = (front.left_top() + vec2(2.0, -2.0), front.right_top() + vec2(2.0, -2.0));
            painter.line_segment([a, b], stroke);
            painter.line_segment([b, front.right_bottom() + vec2(2.0, -2.0)], stroke);
        }
        Button::Maximize => {
            let rect = Rect::from_center_size(c, Vec2::splat(GLYPH_SIZE));
            _ = painter.rect_stroke(rect, 1.0, stroke, egui::StrokeKind::Middle);
        }
        Button::Close => {
            painter.line_segment([c - Vec2::splat(half), c + Vec2::splat(half)], stroke);
            painter.line_segment([c + vec2(-half, half), c + vec2(half, -half)], stroke);
        }
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Event, Modifiers, PointerButton, RawInput, ViewportId};
    use pinus_egui_kit::theme::Preset;

    use super::*;

    #[test]
    fn only_windows_has_no_frame_of_its_own() {
        use TitleBar::{Fluent, System};
        for (os, setting, flag, fluent, frame) in [
            (Os::Windows, Fluent, false, true, Frame::Own),
            (Os::Windows, Fluent, true, true, Frame::System),
            (Os::Windows, System, false, true, Frame::System),
            (Os::Windows, Fluent, false, false, Frame::System),
            (Os::Mac, Fluent, false, true, Frame::Under),
            (Os::Linux, System, true, true, Frame::Under),
            (Os::Mac, Fluent, false, false, Frame::System),
            (Os::Linux, Fluent, false, false, Frame::System),
        ] {
            assert_eq!(Frame::of(os, setting, flag, fluent), frame, "{os:?} {setting:?} {flag} {fluent}");
        }
        assert_eq!(Frame::Own.setting(), Fluent);
        assert_eq!(Frame::System.setting(), System);
        assert_eq!(TitleBar::default(), Fluent);
        assert!(serde_json::from_value::<TitleBar>(serde_json::json!("fancy")).is_err());
    }

    #[test]
    fn the_buttons_are_at_the_right_in_their_order() {
        let [min, max, close] = buttons(800.0);
        assert_eq!((min.0, max.0, close.0), (Button::Minimize, Button::Maximize, Button::Close));
        assert_eq!(close.1, Rect::from_min_size(pos2(754.0, 0.0), vec2(46.0, 32.0)));
        assert_eq!(max.1.max.x, close.1.min.x);
        assert_eq!(min.1.min.x, 800.0 - 138.0);
        // Never outside of a narrow window.
        assert_eq!(buttons(50.0)[0].1.min.x, 0.0);
    }

    #[test]
    fn each_point_of_the_window_is_something() {
        let size = vec2(800.0, 600.0);
        let at = |x, y| hit(size, pos2(x, y), false, &[]);
        assert_eq!(at(400.0, 300.0), Hit::Client);
        assert_eq!(at(400.0, 16.0), Hit::Caption);
        assert_eq!(at(400.0, 32.0), Hit::Client);
        assert_eq!(at(690.0, 16.0), Hit::Button(Button::Minimize));
        assert_eq!(at(730.0, 16.0), Hit::Button(Button::Maximize));
        assert_eq!(at(780.0, 16.0), Hit::Button(Button::Close));
        assert_eq!(at(400.0, 1.0), Hit::Edge(Edge::Top));
        assert_eq!(at(400.0, 599.0), Hit::Edge(Edge::Bottom));
        assert_eq!(at(1.0, 300.0), Hit::Edge(Edge::Left));
        assert_eq!(at(799.0, 300.0), Hit::Edge(Edge::Right));
        assert_eq!(at(1.0, 10.0), Hit::Edge(Edge::TopLeft));
        assert_eq!(at(10.0, 1.0), Hit::Edge(Edge::TopLeft));
        assert_eq!(at(799.0, 10.0), Hit::Edge(Edge::TopRight));
        assert_eq!(at(1.0, 590.0), Hit::Edge(Edge::BottomLeft));
        assert_eq!(at(790.0, 599.0), Hit::Edge(Edge::BottomRight));
        // Below the top edge the close button is a button, also at the side.
        assert_eq!(at(790.0, 20.0), Hit::Button(Button::Close));
        // A maximized window has no edges.
        assert_eq!(hit(size, pos2(400.0, 1.0), true, &[]), Hit::Caption);
        assert_eq!(hit(size, pos2(799.0, 1.0), true, &[]), Hit::Button(Button::Close));
        assert_eq!(hit(size, pos2(1.0, 300.0), true, &[]), Hit::Client);
        assert_eq!(at(-1.0, 300.0), Hit::Client);
    }

    #[test]
    fn what_can_be_clicked_in_the_bar_is_a_hole_in_the_caption() {
        let size = vec2(800.0, 600.0);
        let menu = caption_layout(true).0.unwrap();
        let popup = Rect::from_min_size(pos2(300.0, 10.0), vec2(200.0, 300.0));
        // A hole as wide as the window: the edges and the buttons still win.
        let wide = Rect::from_min_size(Pos2::ZERO, vec2(800.0, 32.0));
        let at = |x, y, holes: &[Rect]| hit(size, pos2(x, y), false, holes);
        assert_eq!(at(20.0, 16.0, &[menu]), Hit::Client);
        assert_eq!(at(60.0, 16.0, &[menu]), Hit::Caption, "next to the button");
        assert_eq!(at(400.0, 20.0, &[popup]), Hit::Client);
        assert_eq!(at(400.0, 5.0, &[popup]), Hit::Caption, "above the pop-up");
        assert_eq!(at(400.0, 1.0, &[wide]), Hit::Edge(Edge::Top));
        assert_eq!(at(1.0, 16.0, &[wide]), Hit::Edge(Edge::Left));
        assert_eq!(at(730.0, 16.0, &[wide]), Hit::Button(Button::Maximize));
        assert_eq!(at(400.0, 16.0, &[wide]), Hit::Client);
        assert_eq!(hit(size, pos2(400.0, 1.0), true, &[wide]), Hit::Client, "maximized: no edge");
        // Only the part in the bar counts.
        assert_eq!(
            holes([popup, Rect::from_min_size(pos2(0.0, 40.0), vec2(9.0, 9.0))], 800.0),
            [Rect::from_min_max(pos2(300.0, 10.0), pos2(500.0, 32.0))]
        );
        assert_eq!(caption_layout(false), (None, 16.0));
        let (button, icon) = caption_layout(true);
        assert!(
            button.is_some_and(|b| b.left() >= 0.0 && b.bottom() <= HEIGHT && b.width() == 40.0 && icon > b.right())
        );
    }

    #[test]
    fn only_the_maximize_button_and_the_frame_are_the_systems() {
        let edges = [
            (Edge::Left, 10),
            (Edge::Right, 11),
            (Edge::Top, 12),
            (Edge::TopLeft, 13),
            (Edge::TopRight, 14),
            (Edge::Bottom, 15),
            (Edge::BottomLeft, 16),
            (Edge::BottomRight, 17),
        ];
        for (edge, code) in edges {
            assert_eq!(hit_code(Hit::Edge(edge)), code, "{edge:?}");
        }
        // egui gets the pointer over minimize and close, and the system none
        // of its old buttons there.
        assert_eq!(hit_code(Hit::Button(Button::Minimize)), 1);
        assert_eq!(hit_code(Hit::Button(Button::Close)), 1);
        assert_eq!(hit_code(Hit::Client), 1);
        assert_eq!(hit_code(Hit::Caption), 2);
        assert_eq!(hit_code(Hit::Button(Button::Maximize)), 9);
    }

    #[cfg(windows)]
    #[test]
    fn the_codes_are_those_of_windows() {
        use windows_sys::Win32::UI::WindowsAndMessaging as w;
        assert_eq!(
            [
                Hit::Client,
                Hit::Caption,
                Hit::Button(Button::Maximize),
                Hit::Edge(Edge::Left),
                Hit::Edge(Edge::Right),
                Hit::Edge(Edge::Top),
                Hit::Edge(Edge::TopLeft),
                Hit::Edge(Edge::TopRight),
                Hit::Edge(Edge::Bottom),
                Hit::Edge(Edge::BottomLeft),
                Hit::Edge(Edge::BottomRight),
            ]
            .map(hit_code),
            [
                w::HTCLIENT,
                w::HTCAPTION,
                w::HTMAXBUTTON,
                w::HTLEFT,
                w::HTRIGHT,
                w::HTTOP,
                w::HTTOPLEFT,
                w::HTTOPRIGHT,
                w::HTBOTTOM,
                w::HTBOTTOMLEFT,
                w::HTBOTTOMRIGHT,
            ]
        );
    }

    /// Screen pixels left of and above the main monitor are below zero.
    #[test]
    fn a_point_of_another_monitor_keeps_its_sign() {
        let pack = |x: i32, y: i32| ((y as u16 as isize) << 16) | x as u16 as isize;
        for (x, y) in [(0, 0), (100, 200), (-5, 7), (3, -1080), (-1920, -1), (32767, -32768)] {
            assert_eq!(lparam_point(pack(x, y)), (x, y));
        }
        // What a 64-bit system may put above the two halves changes nothing.
        #[cfg(target_pointer_width = "64")]
        assert_eq!(lparam_point(pack(-5, -7) | !0xffff_ffff_isize), (-5, -7));
    }

    #[test]
    fn the_maximize_button_clicks_only_where_it_was_pressed() {
        use State::{Hover, Pressed, Rest};
        let over = Nc::Move { on_max: true };
        let away = Nc::Move { on_max: false };
        let run = |events: &[Nc]| {
            events.iter().fold((Rest, Vec::new()), |(state, mut clicks), event| {
                let (next, click) = track(state, *event);
                clicks.push(click);
                (next, clicks)
            })
        };
        let (state, clicks) = run(&[over, Nc::Down, over, Nc::Up]);
        assert_eq!((state, clicks), (Hover, vec![false, false, false, true]));
        // Released without a press there, as after a press elsewhere.
        assert_eq!(run(&[over, Nc::Up]), (Hover, vec![false, false]));
        // Moved away while pressed: no click when it comes back up there.
        assert_eq!(run(&[Nc::Down, away, over, Nc::Up]).1, [false, false, false, false]);
        assert_eq!(run(&[over, Nc::Leave]).0, Rest);
        assert_eq!(run(&[over, away]).0, Rest);
        // Each click of a double click is a click, as on the system's button.
        let (_, clicks) = run(&[over, Nc::Down, Nc::Up, Nc::Down, Nc::Up]);
        assert_eq!(clicks.iter().filter(|c| **c).count(), 2);
        assert_eq!(track(Pressed, over), (Pressed, false));
    }

    #[test]
    fn the_buttons_look_as_in_windows_11() {
        for dark in [true, false] {
            let t = Tokens::new(&Preset::Fluent.theme(dark));
            for button in BUTTONS {
                assert_eq!(paint(&t, button, State::Rest, true), (Color32::TRANSPARENT, t.text));
                assert_eq!(paint(&t, button, State::Rest, false).1, t.weak, "an inactive window is dimmer");
            }
            assert_eq!(paint(&t, Button::Close, State::Hover, true), (CLOSE_RED, Color32::WHITE));
            let (pressed, _) = paint(&t, Button::Close, State::Pressed, true);
            assert!(pressed != CLOSE_RED && pressed.a() < 255);
            assert_eq!(paint(&t, Button::Minimize, State::Hover, true).0, t.hover);
            let (pressed, ink) = paint(&t, Button::Maximize, State::Pressed, true);
            assert!(pressed != t.hover && ink == t.weak);
        }
        assert_eq!(glyph(Button::Minimize, false), '\u{E921}');
        assert_eq!(glyph(Button::Maximize, false), '\u{E922}');
        assert_eq!(glyph(Button::Maximize, true), '\u{E923}');
        assert_eq!(glyph(Button::Close, true), '\u{E8BB}');
        assert_eq!(action(Button::Maximize, true), ViewportCommand::Maximized(false));
        assert_eq!(action(Button::Maximize, false), ViewportCommand::Maximized(true));
        assert_eq!(action(Button::Minimize, false), ViewportCommand::Minimized(true));
        assert_eq!(action(Button::Close, false), ViewportCommand::Close);
    }

    /// Where the system does not track the maximize button, all three are
    /// ordinary buttons. Where it does, a click there is the system's.
    #[test]
    fn saved_system_material_never_styles_the_frame() {
        // The effective material may be Auto while the user saved System.
        assert!(!styles_frame(WindowBack::System));
        for back in [WindowBack::Auto, WindowBack::MicaAlt] {
            assert!(styles_frame(back), "{back:?}");
        }
    }

    #[test]
    fn a_click_on_a_button_does_what_it_says() {
        let t = Tokens::new(&Preset::Fluent.theme(true));
        let click = |pos: Pos2, native: Option<State>| {
            let ctx = Context::default();
            let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, vec2(800.0, 600.0)));
            let (button, modifiers) = (PointerButton::Primary, Modifiers::NONE);
            let press = |pressed| Event::PointerButton { pos, button, pressed, modifiers };
            let mut commands = Vec::new();
            for events in [vec![], vec![Event::PointerMoved(pos)], vec![press(true)], vec![press(false)]] {
                let input = RawInput { screen_rect, events, ..RawInput::default() };
                let mut out = ctx.run_ui(input, |ui| {
                    egui::Panel::top("titlebar").exact_size(HEIGHT).show(ui, |ui| _ = draw(ui, &t, None, native, None));
                });
                out.textures_delta.clear(); // nothing is painted
                if let Some(viewport) = out.viewport_output.get(&ViewportId::ROOT) {
                    commands.extend(viewport.commands.iter().cloned());
                }
            }
            commands
        };
        let center = |button: Button| buttons(800.0)[button as usize].1.center();
        assert!(click(center(Button::Close), None).contains(&ViewportCommand::Close));
        assert!(click(center(Button::Minimize), None).contains(&ViewportCommand::Minimized(true)));
        assert!(click(center(Button::Maximize), None).contains(&ViewportCommand::Maximized(true)));
        let by_system = click(center(Button::Maximize), Some(State::Hover));
        assert!(!by_system.iter().any(|c| matches!(c, ViewportCommand::Maximized(_))), "{by_system:?}");
        let page = click(pos2(400.0, 300.0), None);
        let of_bar = |c: &ViewportCommand| {
            matches!(
                c,
                ViewportCommand::Close
                    | ViewportCommand::Minimized(_)
                    | ViewportCommand::Maximized(_)
                    | ViewportCommand::StartDrag
            )
        };
        assert!(!page.iter().any(of_bar), "the page is not the bar: {page:?}");
    }
}
