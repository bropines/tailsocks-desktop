//! The popover as a flyout of Windows: its window gets round corners and a
//! border from DWM, and acrylic behind it when windows may be see-through.
//! The rules are plain functions; the Win32 part is the kit's, behind
//! [`Window`], so that tests can stand in for it.

use eframe::egui::{Color32, Vec2, vec2};

use super::place::Edge;
use crate::design::motion;

/// What is behind the flyout's own fill.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Material {
    Opaque,
    Acrylic,
}

/// Acrylic only in the look of Windows and while the main window may be
/// see-through: never when the user, the system or high contrast wants
/// opaque windows.
pub fn material(fluent: bool, see_through: bool) -> Material {
    if fluent && see_through { Material::Acrylic } else { Material::Opaque }
}

/// How much of the material the fill covers, where there is acrylic. The
/// system tints acrylic itself, so the text stays readable.
const OVER_ACRYLIC: f32 = 0.55;

/// The fill of the flyout: `layer` as it is, or thinner over acrylic that
/// the system really draws.
pub fn fill(layer: Color32, blurs: bool) -> Color32 {
    if blurs { layer.gamma_multiply(OVER_ACRYLIC) } else { layer }
}

/// How far it comes from on Windows, in points.
const SLIDE: f32 = 16.0;

/// Where the content is while it appears: from the taskbar's side on
/// Windows, `mac` points from below elsewhere. `shown` goes from 0 to 1.
pub fn entrance(edge: Option<Edge>, shown: f32, mac: f32) -> Vec2 {
    let far = |distance| motion::slide(shown, distance);
    match edge {
        None => vec2(0.0, far(mac)),
        Some(Edge::Bottom) => vec2(0.0, far(SLIDE)),
        Some(Edge::Top) => vec2(0.0, -far(SLIDE)),
        Some(Edge::Left) => vec2(-far(SLIDE), 0.0),
        Some(Edge::Right) => vec2(far(SLIDE), 0.0),
    }
}

/// The system's side of the flyout's window.
pub trait Window {
    /// The window, once it is shown.
    fn find(&self) -> Option<isize>;
    /// Asks for round corners and the system's border. Whether the system
    /// draws them.
    fn frame(&self, hwnd: isize) -> Result<bool, String>;
    /// Puts the material behind it. Whether something blurs now.
    fn put(&self, hwnd: isize, material: Material, dark: bool) -> Result<bool, String>;
}

/// So many frames it looks for its window, which shows after the first.
const TRIES: u32 = 30;

/// What a frame of the flyout draws.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Skin {
    /// The system draws acrylic behind it.
    pub blurs: bool,
    /// The system draws the border and the round corners.
    pub system_frame: bool,
}

/// The state of the flyout's window, for one opening.
#[derive(Debug, Default)]
pub struct Dress {
    hwnd: Option<isize>,
    tries: u32,
    skin: Skin,
    /// What was asked for last.
    asked: Option<(Material, bool)>,
    /// The last problem, already written to the log.
    pub problem: Option<String>,
}

impl Dress {
    /// Call it in each frame of the flyout. Until its window is found, or if
    /// the system refuses, it is drawn opaque with its own border.
    pub fn update(&mut self, window: &impl Window, material: Material, dark: bool) -> Skin {
        if self.hwnd.is_none() && self.tries < TRIES {
            self.tries += 1;
            self.hwnd = window.find();
            if let Some(hwnd) = self.hwnd {
                match window.frame(hwnd) {
                    Ok(system) => self.skin.system_frame = system,
                    Err(e) => self.report(format!("the frame of the tray flyout: {e}")),
                }
            }
        }
        let Some(hwnd) = self.hwnd else { return self.skin };
        if self.asked != Some((material, dark)) {
            self.asked = Some((material, dark));
            match window.put(hwnd, material, dark) {
                Ok(blurs) => self.skin.blurs = blurs && material == Material::Acrylic,
                Err(e) => {
                    self.skin.blurs = false;
                    self.report(format!("acrylic behind the tray flyout: {e}"));
                }
            }
        }
        self.skin
    }

    /// Nothing that fails here is silent: it goes to the log once.
    fn report(&mut self, problem: String) {
        if self.problem.as_ref() != Some(&problem) {
            eprintln!("{problem}");
            self.problem = Some(problem);
        }
    }
}

/// The kit's Win32 calls, only on Windows: elsewhere nothing is found and so
/// nothing changes.
pub struct System {
    pub title: &'static str,
}

impl Window for System {
    fn find(&self) -> Option<isize> {
        #[cfg(windows)]
        return pinus_egui_kit::platform::backdrop::find_own_window(self.title);
        #[cfg(not(windows))]
        {
            let _ = self.title;
            None
        }
    }

    fn frame(&self, hwnd: isize) -> Result<bool, String> {
        use pinus_egui_kit::platform::backdrop;
        // DWMWA_WINDOW_CORNER_PREFERENCE round and the system's border, on 11.
        backdrop::style_frame(hwnd, None).map(|()| backdrop::frame_drawn_by_system())
    }

    fn put(&self, hwnd: isize, material: Material, dark: bool) -> Result<bool, String> {
        use pinus_egui_kit::platform::backdrop::{self, Backdrop};
        let kind = match material {
            Material::Opaque => Backdrop::None,
            Material::Acrylic => Backdrop::Acrylic,
        };
        // DWMSBT_TRANSIENTWINDOW on 11 22H2+, the accent policy's acrylic before.
        backdrop::apply_hwnd(hwnd, kind, dark).map(|applied| applied.blurs())
    }
}

#[cfg(test)]
mod tests {
    use std::cell::RefCell;

    use super::*;

    #[test]
    fn acrylic_only_in_the_look_of_windows_and_when_see_through_is_allowed() {
        assert_eq!(material(true, true), Material::Acrylic);
        assert_eq!(material(true, false), Material::Opaque);
        assert_eq!(material(false, true), Material::Opaque);
        let layer = Color32::from_gray(40);
        assert_eq!(fill(layer, false), layer);
        assert!(fill(layer, true).a() < 255);
    }

    #[test]
    fn it_comes_from_the_taskbar() {
        assert_eq!(entrance(None, 0.0, 6.0), vec2(0.0, 6.0), "as on macOS");
        assert_eq!(entrance(Some(Edge::Bottom), 0.0, 6.0), vec2(0.0, SLIDE));
        assert_eq!(entrance(Some(Edge::Top), 0.0, 6.0), vec2(0.0, -SLIDE));
        assert_eq!(entrance(Some(Edge::Left), 0.0, 6.0), vec2(-SLIDE, 0.0));
        assert_eq!(entrance(Some(Edge::Right), 0.0, 6.0), vec2(SLIDE, 0.0));
        for edge in [None, Some(Edge::Bottom), Some(Edge::Left)] {
            assert_eq!(entrance(edge, 1.0, 6.0), Vec2::ZERO);
        }
    }

    #[derive(Default)]
    struct Fake {
        shown_after: u32,
        looked: RefCell<u32>,
        frame: Option<Result<bool, String>>,
        put: Option<Result<bool, String>>,
        puts: RefCell<Vec<(Material, bool)>>,
    }

    impl Window for Fake {
        fn find(&self) -> Option<isize> {
            *self.looked.borrow_mut() += 1;
            (*self.looked.borrow() > self.shown_after).then_some(7)
        }
        fn frame(&self, hwnd: isize) -> Result<bool, String> {
            assert_eq!(hwnd, 7);
            self.frame.clone().unwrap_or(Ok(true))
        }
        fn put(&self, hwnd: isize, material: Material, dark: bool) -> Result<bool, String> {
            assert_eq!(hwnd, 7);
            self.puts.borrow_mut().push((material, dark));
            self.put.clone().unwrap_or(Ok(material == Material::Acrylic))
        }
    }

    #[test]
    fn acrylic_once_the_window_is_there() {
        let fake = Fake { shown_after: 1, ..Fake::default() };
        let mut dress = Dress::default();
        assert_eq!(dress.update(&fake, Material::Acrylic, true), Skin::default(), "not shown yet: opaque");
        let skin = Skin { blurs: true, system_frame: true };
        assert_eq!(dress.update(&fake, Material::Acrylic, true), skin);
        assert_eq!(dress.update(&fake, Material::Acrylic, true), skin);
        assert_eq!(*fake.puts.borrow(), [(Material::Acrylic, true)], "asked once");
        // Transparency was turned off while it is open.
        let skin = dress.update(&fake, Material::Opaque, true);
        assert!(!skin.blurs && skin.system_frame);
        assert_eq!(fake.puts.borrow().len(), 2);
        assert_eq!(*fake.looked.borrow(), 2);
    }

    #[test]
    fn a_refusal_draws_it_opaque_and_is_reported() {
        let fake = Fake { put: Some(Err("no".into())), frame: Some(Err("old".into())), ..Fake::default() };
        let mut dress = Dress::default();
        assert_eq!(dress.update(&fake, Material::Acrylic, false), Skin::default());
        assert_eq!(dress.problem.as_deref(), Some("acrylic behind the tray flyout: no"));
        // A material that the system answers with nothing is no blur either.
        let fake = Fake { put: Some(Ok(false)), ..Fake::default() };
        assert!(!Dress::default().update(&fake, Material::Acrylic, false).blurs);
    }

    #[test]
    fn it_stops_looking_for_a_window_that_never_shows() {
        let fake = Fake { shown_after: u32::MAX, ..Fake::default() };
        let mut dress = Dress::default();
        for _ in 0..TRIES + 10 {
            assert_eq!(dress.update(&fake, Material::Acrylic, false), Skin::default());
        }
        assert_eq!(*fake.looked.borrow(), TRIES);
    }
}
