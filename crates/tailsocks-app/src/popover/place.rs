//! Where the popover is, and when it opens and closes.

use std::time::Duration;

use eframe::egui::{Pos2, Rect, Vec2, pos2};

/// Where the icon is, and the part of its screen that windows may use, in
/// points from the top left corner of the first screen. Without the screen
/// the popover is only placed under the icon.
///
/// On Windows `screen` is `None` and `taskbar` says where the icon is: there
/// `icon` is in pixels, see [`Taskbar`].
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Anchor {
    pub icon: Rect,
    pub screen: Option<Rect>,
    pub taskbar: Option<Taskbar>,
}

/// The monitor of the icon on Windows. tray-icon and Win32 give pixels, and
/// only the window of the popover knows how many of them a point has, so
/// `icon`, `monitor` and `work` stay in pixels until [`at`].
#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Taskbar {
    /// All of the monitor, with the taskbar.
    pub monitor: Rect,
    /// Without the taskbar: where windows may be.
    pub work: Rect,
    /// Between the flyout and the taskbar, and the sides of the screen, in
    /// points: see [`gap`].
    pub gap: f32,
}

/// The side of the monitor with the taskbar.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Edge {
    Bottom,
    Top,
    Left,
    Right,
}

/// The first build of Windows 11.
const WINDOWS_11: u32 = 22000;

/// Windows 11 keeps 12 points between a flyout and the taskbar and the side
/// of the screen; Windows 10 puts it right at both. An unknown build is
/// taken as a new one.
#[cfg_attr(not(windows), allow(dead_code))] // only the taskbar of Windows asks, the tests everywhere
pub fn gap(build: Option<u32>) -> f32 {
    if build.is_none_or(|build| build >= WINDOWS_11) { 12.0 } else { 0.0 }
}

/// Where the taskbar is: the side that the work area leaves out most. A
/// taskbar that hides itself leaves out nothing, so then it is the side of
/// the monitor nearest to the icon.
pub fn edge(monitor: Rect, work: Rect, icon: Rect) -> Edge {
    let left_out = [
        (Edge::Bottom, monitor.bottom() - work.bottom()),
        (Edge::Top, work.top() - monitor.top()),
        (Edge::Left, work.left() - monitor.left()),
        (Edge::Right, monitor.right() - work.right()),
    ];
    let most = left_out.into_iter().fold((Edge::Bottom, 0.0), |most, side| if side.1 > most.1 { side } else { most });
    if most.1 > 0.0 {
        return most.0;
    }
    let c = icon.center();
    let away = [
        (Edge::Bottom, monitor.bottom() - c.y),
        (Edge::Top, c.y - monitor.top()),
        (Edge::Left, c.x - monitor.left()),
        (Edge::Right, monitor.right() - c.x),
    ];
    away.into_iter().fold((Edge::Bottom, f32::INFINITY), |near, side| if side.1 < near.1 { side } else { near }).0
}

/// A rectangle in pixels, in points of a screen with `scale` pixels to the
/// point. Anything but a positive scale counts as 1.
pub fn in_points(rect: Rect, scale: f32) -> Rect {
    let scale = if scale.is_finite() && scale > 0.0 { scale } else { 1.0 };
    Rect::from_min_max((rect.min.to_vec2() / scale).to_pos2(), (rect.max.to_vec2() / scale).to_pos2())
}

/// The top left corner of the popover, in points. `scale` is how many
/// pixels a point has where it is, and matters only on Windows.
pub fn at(anchor: &Anchor, size: Vec2, scale: f32) -> Pos2 {
    match anchor.taskbar {
        Some(bar) => {
            let edge = edge(bar.monitor, bar.work, anchor.icon);
            let points = |rect| in_points(rect, scale);
            flyout(edge, points(anchor.icon), points(bar.work), bar.gap, size)
        }
        None => place(anchor, size),
    }
}

/// The most height that the popover may take there, in points.
pub fn most(anchor: &Anchor, scale: f32) -> f32 {
    match anchor.taskbar {
        Some(bar) => (in_points(bar.work, scale).height() - 2.0 * bar.gap).clamp(80.0, MOST),
        None => MOST,
    }
}

/// A flyout of Windows, all in points: against the taskbar, centred on the
/// icon, `gap` from the taskbar and the sides of the work area, and never
/// over the taskbar. An icon in the overflow window, which is inside the
/// work area, has the flyout beyond it.
pub fn flyout(edge: Edge, icon: Rect, work: Rect, gap: f32, size: Vec2) -> Pos2 {
    let c = icon.center();
    let (x, y) = match edge {
        Edge::Bottom => (c.x - size.x / 2.0, work.bottom().min(icon.top()) - gap - size.y),
        Edge::Top => (c.x - size.x / 2.0, work.top().max(icon.bottom()) + gap),
        Edge::Left => (work.left().max(icon.right()) + gap, c.y - size.y / 2.0),
        Edge::Right => (work.right().min(icon.left()) - gap - size.x, c.y - size.y / 2.0),
    };
    // If it does not fit, its top left corner is still in the work area.
    let x = x.min(work.right() - gap - size.x).max(work.left() + gap);
    let y = y.min(work.bottom() - gap - size.y).max(work.top() + gap);
    pos2(x.round(), y.round())
}

/// The width of the popover, and the most height that it takes.
pub const WIDTH: f32 = 340.0;
pub const MOST: f32 = 520.0;
/// Between the icon and the popover.
const GAP: f32 = 4.0;
/// Between the popover and the side of the screen.
const EDGE: f32 = 8.0;

/// The top left corner of a popover of this size: centred under the icon, or
/// above it if there is no room below, as with a taskbar at the bottom, and
/// always on the screen.
pub fn place(anchor: &Anchor, size: Vec2) -> Pos2 {
    let icon = anchor.icon;
    let (mut x, mut y) = (icon.center().x - size.x / 2.0, icon.bottom() + GAP);
    if let Some(screen) = anchor.screen {
        let above = icon.top() - GAP - size.y;
        if y + size.y > screen.bottom() - EDGE && above >= screen.top() + EDGE {
            y = above;
        }
        x = x.min(screen.right() - EDGE - size.x).max(screen.left() + EDGE);
        y = y.min(screen.bottom() - EDGE - size.y).max(screen.top());
    }
    pos2(x.round(), y.round())
}

/// How soon after the popover closed a click on the icon is the one that
/// closed it, by taking its focus away.
const SAME_CLICK: Duration = Duration::from_millis(400);

/// Whether a click on the icon opens the popover. A second click closes it.
/// `closed` is how long ago it closed.
pub fn opens(open: bool, closed: Option<Duration>) -> bool {
    !open && closed.is_none_or(|ago| ago >= SAME_CLICK)
}

/// When the popover closes by itself.
#[derive(Clone, Copy, Debug, Default)]
pub struct Life {
    /// It has had the focus. Before that, not having it means nothing.
    focused: bool,
}

impl Life {
    /// Call it in each frame of the popover. `focused` is what the system
    /// says of its window; `escape` is an Escape that nothing else took.
    pub fn closes(&mut self, focused: Option<bool>, escape: bool) -> bool {
        self.focused |= focused == Some(true);
        escape || (self.focused && focused == Some(false))
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::vec2;

    use super::*;

    const SIZE: Vec2 = vec2(WIDTH, 400.0);

    fn screen() -> Rect {
        // Below a menu bar of 25 points.
        Rect::from_min_size(pos2(0.0, 25.0), vec2(1440.0, 875.0))
    }

    fn icon(x: f32, y: f32) -> Rect {
        Rect::from_min_size(pos2(x, y), vec2(24.0, 24.0))
    }

    fn at(icon: Rect, screen: Option<Rect>) -> Rect {
        let anchor = Anchor { icon, screen, taskbar: None };
        Rect::from_min_size(place(&anchor, SIZE), SIZE)
    }

    #[test]
    fn under_the_icon_and_on_the_screen() {
        let middle = at(icon(700.0, 0.0), Some(screen()));
        assert_eq!((middle.center().x, middle.top()), (712.0, 28.0), "centred under it");
        for x in [1416.0, 1400.0, 1300.0] {
            let right = at(icon(x, 0.0), Some(screen()));
            assert_eq!(right.right(), 1432.0, "at the right edge, {x}");
        }
        for x in [0.0, 30.0] {
            assert_eq!(at(icon(x, 0.0), Some(screen())).left(), 8.0, "at the left edge, {x}");
        }
        assert!(screen().contains_rect(at(icon(1416.0, 0.0), Some(screen()))));
    }

    #[test]
    fn above_an_icon_at_the_bottom() {
        let taskbar = Rect::from_min_size(pos2(0.0, 0.0), vec2(1920.0, 1040.0));
        let shown = at(icon(1800.0, 1050.0), Some(taskbar));
        assert_eq!((shown.bottom(), shown.right()), (1032.0, 1912.0), "above it, inside the screen");
        // No room above either: as far down as it fits.
        let small = Rect::from_min_size(pos2(0.0, 0.0), vec2(800.0, 420.0));
        let shown = at(icon(400.0, 200.0), Some(small));
        assert!(small.contains_rect(shown), "{shown:?}");
        assert_eq!(shown.bottom(), 412.0);
    }

    #[test]
    fn on_another_screen() {
        let left = Rect::from_min_size(pos2(-1920.0, 25.0), vec2(1920.0, 1055.0));
        let shown = at(icon(-30.0, 0.0), Some(left));
        assert_eq!(shown.right(), -8.0);
        assert!(left.contains_rect(shown));
    }

    #[test]
    fn without_a_screen_it_is_only_under_the_icon() {
        let shown = at(icon(1416.0, 0.0), None);
        assert_eq!((shown.center().x, shown.top()), (1428.0, 28.0));
    }

    /// A monitor of 1920 x 1080 pixels with a taskbar of 48 on `edge`.
    fn monitor(edge: Edge) -> (Rect, Rect) {
        let monitor = Rect::from_min_size(pos2(0.0, 0.0), vec2(1920.0, 1080.0));
        let work = match edge {
            Edge::Bottom => Rect::from_min_max(pos2(0.0, 0.0), pos2(1920.0, 1032.0)),
            Edge::Top => Rect::from_min_max(pos2(0.0, 48.0), pos2(1920.0, 1080.0)),
            Edge::Left => Rect::from_min_max(pos2(48.0, 0.0), pos2(1920.0, 1080.0)),
            Edge::Right => Rect::from_min_max(pos2(0.0, 0.0), pos2(1872.0, 1080.0)),
        };
        (monitor, work)
    }

    fn windows(edge: Edge, icon: Rect, gap: f32) -> (Anchor, Rect) {
        let (monitor, work) = monitor(edge);
        (Anchor { icon, screen: None, taskbar: Some(Taskbar { monitor, work, gap }) }, work)
    }

    #[test]
    fn the_taskbar_is_where_the_work_area_ends() {
        for edge in [Edge::Bottom, Edge::Top, Edge::Left, Edge::Right] {
            let (monitor, work) = monitor(edge);
            assert_eq!(super::edge(monitor, work, icon(900.0, 500.0)), edge);
        }
        // A taskbar that hides itself: the side nearest to the icon.
        let all = Rect::from_min_size(pos2(0.0, 0.0), vec2(1920.0, 1080.0));
        assert_eq!(edge(all, all, icon(1800.0, 1060.0)), Edge::Bottom);
        assert_eq!(edge(all, all, icon(1800.0, 4.0)), Edge::Top);
        assert_eq!(edge(all, all, icon(2.0, 900.0)), Edge::Left);
        assert_eq!(edge(all, all, icon(1900.0, 500.0)), Edge::Right);
    }

    #[test]
    fn windows_11_keeps_a_gap_and_10_none() {
        assert_eq!(gap(Some(22000)), 12.0);
        assert_eq!(gap(Some(26100)), 12.0);
        assert_eq!(gap(Some(19045)), 0.0);
        assert_eq!(gap(None), 12.0);
    }

    #[test]
    fn a_flyout_is_against_the_taskbar_on_each_side() {
        let size = SIZE;
        // In the taskbar at the bottom: above it, centred on the icon.
        let (anchor, work) = windows(Edge::Bottom, icon(900.0, 1044.0), 12.0);
        let shown = Rect::from_min_size(super::at(&anchor, size, 1.0), size);
        assert_eq!((shown.bottom(), shown.center().x), (1020.0, 912.0));
        // Near the right corner: 12 from the side.
        let (anchor, _) = windows(Edge::Bottom, icon(1880.0, 1044.0), 12.0);
        assert_eq!(Rect::from_min_size(super::at(&anchor, size, 1.0), size).right(), 1908.0);
        assert!(work.contains_rect(shown));

        let (anchor, work) = windows(Edge::Top, icon(1880.0, 12.0), 12.0);
        let shown = Rect::from_min_size(super::at(&anchor, size, 1.0), size);
        assert_eq!((shown.top(), shown.right()), (60.0, 1908.0));
        assert!(work.contains_rect(shown));

        let (anchor, work) = windows(Edge::Left, icon(12.0, 1000.0), 12.0);
        let shown = Rect::from_min_size(super::at(&anchor, size, 1.0), size);
        assert_eq!((shown.left(), shown.bottom()), (60.0, 1068.0));
        assert!(work.contains_rect(shown));

        let (anchor, work) = windows(Edge::Right, icon(1884.0, 500.0), 12.0);
        let shown = Rect::from_min_size(super::at(&anchor, size, 1.0), size);
        assert_eq!((shown.right(), shown.center().y), (1860.0, 512.0));
        assert!(work.contains_rect(shown));
    }

    #[test]
    fn on_windows_10_it_touches_the_taskbar_and_the_side() {
        let (anchor, _) = windows(Edge::Bottom, icon(1880.0, 1044.0), 0.0);
        let shown = Rect::from_min_size(super::at(&anchor, SIZE, 1.0), SIZE);
        assert_eq!((shown.bottom(), shown.right()), (1032.0, 1920.0));
    }

    #[test]
    fn pixels_become_points_of_the_monitor() {
        // 150 %: 1920 x 1080 pixels are 1280 x 720 points.
        let (anchor, work) = windows(Edge::Bottom, icon(1800.0, 1044.0), 12.0);
        let shown = Rect::from_min_size(super::at(&anchor, SIZE, 1.5), SIZE);
        assert_eq!((shown.bottom(), shown.right()), (688.0 - 12.0, 1280.0 - 12.0));
        assert!(in_points(work, 1.5).contains_rect(shown));
        assert_eq!(in_points(work, 0.0), work, "no scale is 1");
        assert_eq!(most(&anchor, 1.5), MOST.min(688.0 - 24.0));
        let work = Rect::from_min_size(pos2(0.0, 0.0), vec2(800.0, 400.0));
        let small = Anchor { taskbar: Some(Taskbar { work, ..anchor.taskbar.unwrap() }), ..anchor };
        assert_eq!(most(&small, 1.0), 376.0, "never over the taskbar");
        assert_eq!(most(&Anchor { taskbar: None, ..anchor }, 1.5), MOST);
    }

    #[test]
    fn an_icon_in_the_overflow_has_the_flyout_beyond_it() {
        // The overflow window is above the taskbar, inside the work area.
        let (anchor, work) = windows(Edge::Bottom, icon(1700.0, 960.0), 12.0);
        let shown = Rect::from_min_size(super::at(&anchor, SIZE, 1.0), SIZE);
        assert_eq!((shown.bottom(), shown.center().x), (948.0, 1712.0));
        assert!(work.contains_rect(shown));
        // Too tall for the room above it: still all in the work area.
        let tall = vec2(WIDTH, 1000.0);
        let shown = Rect::from_min_size(super::at(&anchor, tall, 1.0), tall);
        assert_eq!(shown.top(), 12.0);
    }

    #[test]
    fn without_a_taskbar_it_is_placed_as_on_macos() {
        let anchor = Anchor { icon: icon(700.0, 0.0), screen: Some(screen()), taskbar: None };
        for scale in [1.0, 2.0] {
            assert_eq!(super::at(&anchor, SIZE, scale), place(&anchor, SIZE));
        }
    }

    #[test]
    fn a_second_click_closes() {
        assert!(opens(false, None));
        assert!(!opens(true, None));
        assert!(!opens(false, Some(Duration::from_millis(50))), "the click that took its focus");
        assert!(opens(false, Some(SAME_CLICK)));
    }

    #[test]
    fn it_closes_when_it_loses_the_focus_or_on_escape() {
        let mut life = Life::default();
        assert!(!life.closes(None, false));
        assert!(!life.closes(Some(false), false), "it has not had the focus yet");
        assert!(!life.closes(Some(true), false));
        assert!(life.closes(Some(false), false));
        assert!(Life::default().closes(None, true));
        assert!(Life::default().closes(Some(true), true));
    }
}
