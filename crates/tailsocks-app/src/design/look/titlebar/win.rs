//! The thin Win32 part of the app's own title bar.
//!
//! winit makes a window without decorations one big client area, so Windows
//! would think there is no caption, no edges and no maximize button. One
//! subclass of the window answers `WM_NCHITTEST` with [`super::hit`]: the
//! caption (`HTCAPTION`, so moving, Aero Snap, a double click and the system
//! menu are the system's own), the edges (`HTLEFT`...) and the maximize button
//! (`HTMAXBUTTON`, which Windows 11 needs for its Snap layouts). The pointer
//! is then outside the client area there, so egui sees nothing of that
//! button: its hover and press are kept here, egui is asked to draw again,
//! and a click is sent to the window as `SC_MAXIMIZE` or `SC_RESTORE`.
//! What egui can be clicked on in the bar (the button of a hidden navigation,
//! menus and dialogs over the bar) comes with each frame as holes in the
//! caption, which are then the client area.
//!
//! The kit's `window::snap_layouts` does the button alone and finds the
//! window by its title, which changes here; the edges and the caption need a
//! subclass anyway, so all of it is one.

use std::collections::HashMap;
use std::sync::Mutex;

use eframe::egui::{Context, Rect, pos2, vec2};
use windows_sys::Win32::Foundation::{HWND, LPARAM, LRESULT, POINT, RECT, WPARAM};
use windows_sys::Win32::Graphics::Gdi::ScreenToClient;
use windows_sys::Win32::UI::Input::KeyboardAndMouse::{TME_LEAVE, TME_NONCLIENT, TRACKMOUSEEVENT, TrackMouseEvent};
use windows_sys::Win32::UI::Shell::{DefSubclassProc, RemoveWindowSubclass, SetWindowSubclass};
use windows_sys::Win32::UI::WindowsAndMessaging::{
    GetClientRect, HTCLIENT, HTMAXBUTTON, IsZoomed, PostMessageW, SC_MAXIMIZE, SC_RESTORE, WM_NCDESTROY, WM_NCHITTEST,
    WM_NCLBUTTONDBLCLK, WM_NCLBUTTONDOWN, WM_NCLBUTTONUP, WM_NCMOUSELEAVE, WM_NCMOUSEMOVE, WM_SYSCOMMAND,
};

use super::{Hit, Nc, State};

/// This subclass among the window's ones.
const ID: usize = 0x7473_7462; // "tstb"

struct Hooked {
    ctx: Context,
    /// Physical pixels per point; 0 until the bar was drawn.
    scale: f32,
    max: State,
    /// A leave of the non-client area is asked for.
    tracking: bool,
    /// In points, see [`super::hit`].
    holes: Vec<Rect>,
}

static HOOKED: Mutex<Option<HashMap<isize, Hooked>>> = Mutex::new(None);

/// Never held while Windows is called: a call may send the window another
/// message, which would lock it again.
fn with<R>(f: impl FnOnce(&mut HashMap<isize, Hooked>) -> R) -> R {
    let mut guard = HOOKED.lock().unwrap_or_else(|e| e.into_inner());
    f(guard.get_or_insert_with(HashMap::new))
}

/// Once for each window, on the thread of its messages.
pub fn install(hwnd: isize, ctx: &Context) -> Result<(), String> {
    let new = with(|all| {
        let new = !all.contains_key(&hwnd);
        all.entry(hwnd).or_insert_with(|| Hooked {
            ctx: ctx.clone(),
            scale: 0.0,
            max: State::Rest,
            tracking: false,
            holes: Vec::new(),
        });
        new
    });
    if !new {
        return Ok(());
    }
    // SAFETY: a live window of this thread, which eframe has just handed out;
    // the subclass is removed again on WM_NCDESTROY.
    if unsafe { SetWindowSubclass(hwnd as HWND, Some(subclass), ID, 0) } == 0 {
        with(|all| all.remove(&hwnd));
        return Err(format!("the title bar cannot be told to Windows: {}", std::io::Error::last_os_error()));
    }
    Ok(())
}

/// What the system says of the maximize button.
pub fn state(hwnd: isize) -> Option<State> {
    with(|all| all.get(&hwnd).map(|hooked| hooked.max))
}

/// Every frame, after the bar is drawn: the scale of the drawing, and what
/// can be clicked in the bar.
pub fn update(hwnd: isize, scale: f32, holes: &[Rect]) {
    with(|all| {
        if let Some(hooked) = all.get_mut(&hwnd) {
            hooked.scale = scale;
            if hooked.holes != holes {
                hooked.holes = holes.to_vec();
            }
        }
    });
}

/// What is under the point of a hit test (screen pixels in `l`).
fn hit_at(hwnd: HWND, l: LPARAM) -> Option<Hit> {
    let (scale, holes) = with(|all| all.get(&(hwnd as isize)).map(|hooked| (hooked.scale, hooked.holes.clone())))?;
    if scale <= 0.0 {
        return None;
    }
    let (x, y) = super::lparam_point(l);
    let mut point = POINT { x, y };
    let mut client = RECT { left: 0, top: 0, right: 0, bottom: 0 };
    // SAFETY: a live window (it is handling a message) and our own structs.
    let (mapped, sized, zoomed) =
        unsafe { (ScreenToClient(hwnd, &mut point), GetClientRect(hwnd, &mut client), IsZoomed(hwnd)) };
    if mapped == 0 || sized == 0 {
        return None;
    }
    let size = vec2((client.right - client.left) as f32, (client.bottom - client.top) as f32) / scale;
    let p = pos2(point.x as f32, point.y as f32) / scale;
    Some(super::hit(size, p, zoomed != 0, &holes))
}

/// Moves the button to its next state, has it drawn again if that changed,
/// and says whether the click maximizes or restores the window now.
fn step(hwnd: HWND, event: Nc) -> bool {
    let (repaint, click, track) = with(|all| {
        let Some(hooked) = all.get_mut(&(hwnd as isize)) else { return (None, false, false) };
        let before = hooked.max;
        let click;
        (hooked.max, click) = super::track(before, event);
        // A leave of the non-client area is asked for once, over the button.
        let track = event == (Nc::Move { on_max: true }) && !hooked.tracking;
        hooked.tracking = (hooked.tracking || track) && event != Nc::Leave;
        ((hooked.max != before).then(|| hooked.ctx.clone()), click, track)
    });
    if track {
        let mut leave = TRACKMOUSEEVENT {
            cbSize: size_of::<TRACKMOUSEEVENT>() as u32,
            dwFlags: TME_LEAVE | TME_NONCLIENT,
            hwndTrack: hwnd,
            dwHoverTime: 0,
        };
        // SAFETY: a filled-in request for a live window of this thread.
        unsafe { TrackMouseEvent(&mut leave) };
    }
    if let Some(ctx) = repaint {
        ctx.request_repaint();
    }
    click
}

unsafe extern "system" fn subclass(hwnd: HWND, msg: u32, w: WPARAM, l: LPARAM, _: usize, _: usize) -> LRESULT {
    let on_max = w == HTMAXBUTTON as WPARAM;
    match msg {
        WM_NCHITTEST => {
            // SAFETY: the next procedure of the chain, with what Windows gave.
            let hit = unsafe { DefSubclassProc(hwnd, msg, w, l) };
            if hit != HTCLIENT as LRESULT {
                return hit; // the frame that winit leaves, such as its top pixel
            }
            return hit_at(hwnd, l).map_or(hit, |hit| super::hit_code(hit) as LRESULT);
        }
        WM_NCMOUSEMOVE => {
            step(hwnd, Nc::Move { on_max });
            if on_max {
                return 0;
            }
        }
        WM_NCMOUSELEAVE => _ = step(hwnd, Nc::Leave),
        // A second click is a click too, as on the system's own button.
        WM_NCLBUTTONDOWN | WM_NCLBUTTONDBLCLK if on_max => {
            step(hwnd, Nc::Down);
            return 0; // otherwise Windows tracks and draws its old button itself
        }
        WM_NCLBUTTONUP if on_max => {
            if step(hwnd, Nc::Up) {
                // SAFETY: a live window; the command goes through its queue
                // like a click on a system button.
                unsafe {
                    let command = if IsZoomed(hwnd) != 0 { SC_RESTORE } else { SC_MAXIMIZE };
                    PostMessageW(hwnd, WM_SYSCOMMAND, command as WPARAM, 0);
                }
            }
            return 0;
        }
        WM_NCDESTROY => {
            with(|all| all.remove(&(hwnd as isize)));
            // SAFETY: the subclass this procedure belongs to.
            unsafe { RemoveWindowSubclass(hwnd, Some(subclass), ID) };
        }
        _ => {}
    }
    // SAFETY: as above.
    unsafe { DefSubclassProc(hwnd, msg, w, l) }
}
