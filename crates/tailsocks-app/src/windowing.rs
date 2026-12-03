//! What the app has to do in another way on Wayland and on X11.

use std::time::Duration;

/// How long a hidden window may take to lose the focus.
const FOCUS_TIME: Duration = Duration::from_millis(500);

/// What the window belongs to. With XWayland that is X11.
#[cfg_attr(not(target_os = "linux"), allow(dead_code))]
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub enum Windowing {
    Wayland,
    X11,
    /// Windows, macOS, or not known.
    #[default]
    Other,
}

impl Windowing {
    /// The window itself knows it. Environment variables only say what there
    /// could be.
    #[cfg(target_os = "linux")]
    pub fn of(frame: &eframe::Frame) -> Windowing {
        use winit::raw_window_handle::{HasWindowHandle, RawWindowHandle};

        match frame.window_handle().map(|handle| handle.as_raw()) {
            Ok(RawWindowHandle::Wayland(_)) => Windowing::Wayland,
            Ok(RawWindowHandle::Xlib(_) | RawWindowHandle::Xcb(_)) => Windowing::X11,
            _ => Windowing::Other,
        }
    }

    #[cfg(not(target_os = "linux"))]
    pub fn of(_: &eframe::Frame) -> Windowing {
        Windowing::Other
    }

    /// Whether the desktop has to point to a window that should come to the
    /// front. With winit 0.30 nothing else is possible on Wayland: there a
    /// window cannot take the focus or stop being minimized by itself.
    pub fn needs_attention(self, focused: Option<bool>) -> bool {
        self == Windowing::Wayland && focused != Some(true)
    }

    /// How long a window that was hidden so long ago still has to wait before
    /// it closes, if it does not lose the focus earlier. `None` is not at all.
    /// `wanted` means that something else has to happen now.
    ///
    /// On X11, while a window has the focus, winit 0.30 asks for all input of
    /// the screen. It only stops when that window loses the focus and still
    /// exists. Closing it earlier would leave the app without a window but
    /// with that input. Nobody reads it, so the X server would keep all of it.
    pub fn close_after(self, focused: Option<bool>, hidden: Duration, wanted: bool) -> Option<Duration> {
        let waits = self == Windowing::X11 && focused == Some(true) && !wanted;
        Some(FOCUS_TIME.saturating_sub(hidden)).filter(|rest| waits && !rest.is_zero())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    /// It must not wait forever, or longer than needed.
    #[test]
    fn only_a_window_with_the_focus_on_x11_waits_before_it_closes() {
        let (now, some) = (Duration::ZERO, Duration::from_millis(200));
        assert_eq!(Windowing::X11.close_after(Some(true), now, false), Some(FOCUS_TIME));
        assert_eq!(Windowing::X11.close_after(Some(true), some, false), Some(FOCUS_TIME - some));
        for late in [FOCUS_TIME, FOCUS_TIME * 2] {
            assert_eq!(Windowing::X11.close_after(Some(true), late, false), None);
        }
        for hidden in [now, some] {
            assert_eq!(Windowing::X11.close_after(Some(true), hidden, true), None, "to quit, for example");
            assert_eq!(Windowing::X11.close_after(Some(false), hidden, false), None);
            assert_eq!(Windowing::X11.close_after(None, hidden, false), None);
            for other in [Windowing::Wayland, Windowing::Other] {
                assert_eq!(other.close_after(Some(true), hidden, false), None, "{other:?}");
            }
        }
    }

    #[test]
    fn only_wayland_has_to_point_to_the_window() {
        for (focused, want) in [(None, true), (Some(false), true), (Some(true), false)] {
            assert_eq!(Windowing::Wayland.needs_attention(focused), want, "{focused:?}");
            assert!(!Windowing::X11.needs_attention(focused) && !Windowing::Other.needs_attention(focused));
        }
    }
}
