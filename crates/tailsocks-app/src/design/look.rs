//! The two looks of macOS, and how see-through the window is on each system.
//!
//! [`choose`] alone decides, from what the system says and what the user
//! wants. The system always wins, and what is not known makes the window
//! opaque. The choice is kept in the [`Theme`], so a window without a material
//! of its own only needs an opaque theme, see [`Look::opaque`].

use std::sync::OnceLock;

use pinus_egui_kit::platform::appearance;
use pinus_egui_kit::platform::backdrop::{self, Applied, Backdrop, WinMethod};
use pinus_egui_kit::theme::{ControlStyle, Preset, Theme};
use serde::{Deserialize, Serialize};

pub mod titlebar;
pub mod unified;
#[cfg(windows)]
mod win;

/// The setting for what is behind the window, only on Windows.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum WindowBack {
    /// What is usual for a window of this system. On Windows that is Mica, if
    /// its documented way is there.
    #[default]
    Auto,
    Mica,
    MicaAlt,
    Acrylic,
    Blur,
    /// Never see-through: the opaque base colour of Fluent.
    Solid,
    /// The app puts nothing behind the window and changes nothing of its
    /// frame, but keeps it see-through, so that a tool of the user (the
    /// Windhawk mod "Translucent Windows") can put its own material there.
    /// Without such a tool the window shows what is behind it, sharply.
    ///
    /// The dark frame (`DWMWA_USE_IMMERSIVE_DARK_MODE`) still follows the
    /// theme here: winit sets it itself, and the mod sets the same attribute
    /// for a dark system and does not hook it, so it fights nothing. What the
    /// mod sets or hooks (the backdrop type, the frame into the client area,
    /// the accent policy) and the caption and border colours stay untouched.
    System,
}

/// Why one is never chosen by itself.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Caution {
    /// Microsoft does not document how to ask for it.
    Undocumented,
    /// That too, and moving the window can become slow.
    Slow,
}

impl WindowBack {
    /// The materials of the app's own.
    const CHOICES: [WindowBack; 4] = [WindowBack::Mica, WindowBack::MicaAlt, WindowBack::Acrylic, WindowBack::Blur];
    /// What needs nothing of the system but Windows 10 or later.
    const ALWAYS: [WindowBack; 2] = [WindowBack::Solid, WindowBack::System];

    /// `None` for what is not a material of the app's own.
    fn material(self) -> Option<Backdrop> {
        match self {
            WindowBack::Auto | WindowBack::Mica => Some(Backdrop::Mica),
            WindowBack::MicaAlt => Some(Backdrop::MicaAlt),
            WindowBack::Acrylic => Some(Backdrop::Acrylic),
            WindowBack::Blur => Some(Backdrop::Blur),
            WindowBack::Solid | WindowBack::System => None,
        }
    }

    /// Whether the window may be see-through with it.
    pub fn is_see_through(self) -> bool {
        self != WindowBack::Solid
    }

    /// How the kit makes it on this build of Windows, unless the kit would
    /// make something else instead.
    fn method(self, build: u32) -> Option<WinMethod> {
        use WinMethod::{AccentAcrylic, AccentBlur, LegacyMica, SystemBackdrop};
        let method = backdrop::plan(self.material()?, build, false);
        let same = matches!(
            (self, method),
            (WindowBack::Mica | WindowBack::MicaAlt | WindowBack::Acrylic, SystemBackdrop(_))
                | (WindowBack::Mica, LegacyMica)
                | (WindowBack::Acrylic, AccentAcrylic)
                | (WindowBack::Blur, AccentBlur)
        );
        same.then_some(method)
    }

    /// What the user can choose on this build of Windows, besides
    /// [`WindowBack::Auto`].
    pub fn offered(build: Option<u32>) -> Vec<WindowBack> {
        let Some(build) = build else { return Vec::new() };
        let mut all: Vec<_> = Self::CHOICES.into_iter().filter(|back| back.method(build).is_some()).collect();
        if build >= backdrop::BUILD_WINDOWS_10 {
            all.extend(Self::ALWAYS);
        }
        all
    }

    /// Whether a see-through window can be chosen on this build at all.
    fn offers_see_through(build: Option<u32>) -> bool {
        WindowBack::offered(build).iter().any(|back| back.is_see_through())
    }

    pub fn caution(self, build: Option<u32>) -> Option<Caution> {
        match self.method(build?)? {
            WinMethod::AccentAcrylic => Some(Caution::Slow),
            WinMethod::AccentBlur | WinMethod::LegacyMica => Some(Caution::Undocumented),
            _ => None,
        }
    }

    /// The same, if it can be chosen here. The saved one stays in the file.
    pub fn here(self, build: Option<u32>) -> WindowBack {
        if WindowBack::offered(build).contains(&self) { self } else { WindowBack::Auto }
    }
}

/// The setting "macOS style".
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum MacStyle {
    /// As in the running version of macOS.
    #[default]
    Auto,
    /// As before macOS 26.
    Previous,
    /// As since macOS 26.
    New,
}

/// The setting for how see-through the window is.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Transparency {
    #[default]
    System,
    Less,
    Off,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Os {
    Mac,
    Windows,
    /// Any desktop, with or without a compositor. A compositor can end at any
    /// time, and nothing here could notice. So its window is always opaque.
    Linux,
}

impl Os {
    pub const THIS: Os = if cfg!(target_os = "macos") {
        Os::Mac
    } else if cfg!(windows) {
        Os::Windows
    } else {
        Os::Linux
    };
}

/// What the system says. `None` is not known.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct System {
    pub os: Os,
    /// The first number of the version of macOS.
    pub mac: Option<isize>,
    /// The build of Windows.
    pub build: Option<u32>,
    /// There is a material for behind the window that can be chosen by itself.
    pub material: Option<bool>,
    /// The user of the system allows see-through windows.
    pub effects: Option<bool>,
    /// The user of the system wants more contrast.
    pub contrast: Option<bool>,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Through {
    #[default]
    Opaque,
    Less,
    Full,
}

/// Why the window is opaque although the user wants something else.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Why {
    /// The system wants it so.
    System,
    /// The system has no such material.
    NoMaterial,
    /// What the system wants is not known.
    Unknown,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Look {
    /// As since macOS 26.
    pub new_mac: bool,
    pub through: Through,
    pub why: Option<Why>,
    /// What is behind a window that is see-through.
    pub back: WindowBack,
    /// How much the panels of a see-through Fluent window cover what is
    /// behind it, in percent of Fluent's own layer fills: 100 is as in
    /// Windows 11, 0 covers nothing. See [`TINTS`].
    pub tint: u8,
}

impl Default for Look {
    fn default() -> Look {
        Look { new_mac: false, through: Through::default(), why: None, back: WindowBack::default(), tint: TINT }
    }
}

/// [`Look::tint`] as in Windows 11.
pub const TINT: u8 = 100;

/// The steps of the setting, each with the message of its name.
pub const TINTS: [(u8, &str); 3] = [(0, "home-tint-none"), (50, "home-tint-light"), (TINT, "home-tint-standard")];

/// What a saved value means here: one of a newer version stays in the file,
/// and is used as far as it fits.
pub fn tint(saved: u8) -> u8 {
    saved.min(TINT)
}

/// macOS 26 says that it is 16 to a program that was built for an older one.
/// There are no versions in between.
const FIRST_NEW: isize = 16;

/// With [`WindowBack::Auto`].
pub fn choose(system: System, style: MacStyle, transparency: Transparency) -> Look {
    choose_with(system, style, transparency, WindowBack::Auto)
}

/// `back` only says which material there is. Whether the window may be
/// see-through at all does not depend on it.
pub fn choose_with(system: System, style: MacStyle, transparency: Transparency, back: WindowBack) -> Look {
    let back = if system.os == Os::Windows { back.here(system.build) } else { WindowBack::Auto };
    let material = if back == WindowBack::Auto { system.material } else { Some(true) };
    let new_mac = match style {
        _ if system.os == Os::Linux || system.os == Os::Windows => false,
        MacStyle::Auto => system.mac.is_some_and(|version| version >= FIRST_NEW),
        MacStyle::Previous => false,
        MacStyle::New => true,
    };
    let why = match (material, system.effects, system.contrast) {
        _ if system.os == Os::Linux => Some(Why::NoMaterial),
        (Some(false), _, _) => Some(Why::NoMaterial),
        (_, Some(false), _) | (_, _, Some(true)) => Some(Why::System),
        (Some(true), Some(true), Some(false)) => None,
        _ => Some(Why::Unknown),
    };
    let (through, why) = match transparency {
        // The user's own choice, so nothing has to be explained.
        _ if back == WindowBack::Solid => (Through::Opaque, None),
        Transparency::Off => (Through::Opaque, None),
        _ if why.is_some() => (Through::Opaque, why),
        Transparency::System => (Through::Full, None),
        Transparency::Less => (Through::Less, None),
    };
    let look = Look { new_mac, through, why, back, ..Look::default() };
    if through == Through::Opaque { look.opaque() } else { look }
}

impl System {
    /// Whether the window may have to become see-through later. It can only be
    /// made so when it is created. Otherwise it is an ordinary opaque one.
    pub fn may_be_see_through(self) -> bool {
        let can_choose = self.os == Os::Windows && WindowBack::offers_see_through(self.build);
        let material = self.material == Some(true) || can_choose;
        self.os != Os::Linux && material && self.effects.is_some() && self.contrast.is_some()
    }
}

impl Os {
    /// Whether the setting is shown. If it has no effect now, it says why. On
    /// Linux it would never have one.
    pub fn has_transparency(self) -> bool {
        self != Os::Linux
    }
}

const NEW_NAME: &str = "macOS 26";

/// KDE's and GNOME's themes, which other desktops get too, never change.
fn can_be_see_through(theme: &Theme) -> bool {
    matches!(theme.metrics.controls, ControlStyle::Mac | ControlStyle::Fluent)
}

impl Look {
    /// The same for a window without a material behind it.
    pub fn opaque(self) -> Look {
        Look { through: Through::Opaque, back: WindowBack::Auto, ..self }
    }

    /// Changes nothing in the theme of another system.
    pub(super) fn dress(self, theme: &mut Theme) {
        if theme.metrics.controls != ControlStyle::Mac || !self.new_mac {
            return;
        }
        theme.name = format!("{NEW_NAME} {}", if theme.dark { "Dark" } else { "Light" });
        let metrics = &mut theme.metrics;
        (metrics.button_radius, metrics.overlay_radius, metrics.window_radius) = (14.0, 12.0, 20.0);
        (metrics.control_height, metrics.padding) = (28.0, 8.0);
    }

    /// Only for the fills behind everything. egui's own style stays opaque.
    pub(super) fn thin(self, theme: &mut Theme) {
        if can_be_see_through(theme) {
            let alpha = match self.through {
                Through::Opaque => 255,
                Through::Less => 236,
                Through::Full => 208,
            };
            theme.window.back = theme.window.back.with_alpha(alpha);
        }
    }
}

pub(super) fn is_new_mac(theme: &Theme) -> bool {
    theme.metrics.controls == ControlStyle::Mac && theme.name.starts_with(NEW_NAME)
}

/// How much of the fills behind everything covers what is behind the window.
pub(super) fn alpha(theme: &Theme) -> u8 {
    if can_be_see_through(theme) { theme.window.back.a } else { 255 }
}

/// What is behind a window now. Each window needs its own.
#[derive(Debug, Default, PartialEq)]
pub struct Behind {
    /// Which material there should be, if any, and whether a dark one. `None`
    /// until something was asked for.
    asked: Option<(Option<WindowBack>, bool)>,
    /// Why there is none.
    pub problem: Option<String>,
}

impl Behind {
    /// Asks `put` only for changes, also of [`Look::back`]. Returns what may be
    /// drawn: without a material, a see-through window would show what is
    /// behind it sharply.
    ///
    /// [`WindowBack::System`] asks for no material of the app's own: the
    /// window stays see-through, and nothing is put or cleared unless the app
    /// had put one there before, which is then taken away once.
    pub fn update(&mut self, look: Look, dark: bool, put: impl FnOnce(bool, bool) -> Result<(), String>) -> Look {
        let own = look.through != Through::Opaque && look.back != WindowBack::System;
        let wanted = own.then_some(look.back);
        if wanted.is_none() && self.asked.is_none() {
            return look; // there never was one
        }
        // Without a material its darkness means nothing: once taken away,
        // a change of the theme touches the window no more. The real one is
        // still given, for what the system draws itself.
        let key = (wanted, dark && wanted.is_some());
        if self.asked != Some(key) {
            self.asked = Some(key);
            self.problem = put(wanted.is_some(), dark).err();
        }
        if self.problem.is_some() { look.opaque() } else { look }
    }
}

/// [`put`] with [`WindowBack::Auto`], or without any material.
pub fn put_behind(frame: &eframe::Frame, on: bool, dark: bool) -> Result<(), String> {
    put(frame, on.then_some(WindowBack::Auto), dark)
}

/// Puts this material behind the window, or takes it away. On macOS it is
/// always the older `NSVisualEffectView` with both looks, not the new glass.
pub fn put(frame: &eframe::Frame, back: Option<WindowBack>, dark: bool) -> Result<(), String> {
    let kind = match (Os::THIS, back) {
        (_, None) => Backdrop::None,
        (Os::Mac, _) => Backdrop::MicaAlt,
        (Os::Windows, Some(back)) => back.material().unwrap_or(Backdrop::None),
        (Os::Linux, _) => return Err("it is never used on Linux".into()),
    };
    let applied = backdrop::apply(frame, kind, dark)?;
    if fits(applied, back) {
        return Ok(());
    }
    // For example the slow acrylic of Windows 10 instead of Mica.
    backdrop::apply(frame, Backdrop::None, dark)?;
    Err(format!("the system has another material: {applied:?}"))
}

/// It is what was asked for, and what is undocumented or slow was chosen.
fn fits(applied: Applied, back: Option<WindowBack>) -> bool {
    use WindowBack::{Acrylic, Auto, Blur, Mica, MicaAlt};
    match applied {
        Applied::Cleared => back.is_none(),
        Applied::Vibrancy => back.is_some(),
        Applied::SystemBackdrop => matches!(back, Some(Auto | Mica | MicaAlt | Acrylic)),
        Applied::LegacyMica => back == Some(Mica),
        Applied::AccentAcrylic => back == Some(Acrylic),
        Applied::AccentBlur => back == Some(Blur),
        Applied::KdeBlur => false,
    }
}

/// The kit's look forced with `--look` in a demo, see [`force_preset`].
static FORCED: OnceLock<Preset> = OnceLock::new();

/// Only for demos and pictures: draws the window in the look of another
/// system. Only the first call counts.
pub fn force_preset(preset: Preset) {
    let _ = FORCED.set(preset);
}

/// The kit's look of the main window: the system's own, unless a demo forced
/// another one.
pub fn preset() -> Preset {
    FORCED.get().copied().unwrap_or_else(appearance::native_preset)
}

/// For `--look`.
pub fn preset_named(name: &str) -> Option<Preset> {
    let all =
        [("fluent", Preset::Fluent), ("mac", Preset::Mac), ("breeze", Preset::Breeze), ("adwaita", Preset::Adwaita)];
    all.into_iter().find(|(known, _)| *known == name).map(|(_, preset)| preset)
}

/// How the window that is open now was made. Some choices only change a new
/// one, and the settings say so.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Made {
    /// It can be see-through.
    pub see_through: bool,
    /// Its title bar, on Windows.
    pub title_bar: Option<titlebar::TitleBar>,
}

/// Whether this build of Windows has one for [`WindowBack::Auto`]. `None` is
/// not known.
fn windows_material(build: Option<u32>) -> Option<bool> {
    Some(matches!(WindowBack::Mica.method(build?), Some(WinMethod::SystemBackdrop(_))))
}

/// Cheap enough for every frame: it reads one value of the registry and one
/// setting.
#[cfg(windows)]
pub fn system() -> System {
    let build = backdrop::windows_build();
    let (effects, contrast) = (win::effects(), win::high_contrast());
    System { os: Os::THIS, mac: None, build, material: windows_material(build), effects, contrast }
}

#[cfg(not(any(windows, target_os = "macos")))]
pub fn system() -> System {
    System { os: Os::THIS, mac: None, build: None, material: None, effects: None, contrast: None }
}

/// Calls `f` when the colours, "Transparency effects" or high contrast may
/// have changed, also while the window has nothing else to draw. Without this
/// the next frame sees it.
#[cfg(windows)]
pub fn watch(f: impl Fn() + 'static) {
    if let Err(e) = win::watch(f) {
        eprintln!("changes of the system's look are seen late: {e}");
    }
}

#[cfg(target_os = "macos")]
pub fn system() -> System {
    use objc2::rc::Retained;
    use objc2::runtime::AnyObject;
    use objc2::{class, msg_send, sel};
    use objc2_foundation::NSProcessInfo;

    // SAFETY: the methods have these types, and the two flags are only asked
    // if this macOS has them. The window system has loaded AppKit.
    let (reduced, contrast): (Option<bool>, Option<bool>) = unsafe {
        let workspace: Retained<AnyObject> = msg_send![class!(NSWorkspace), sharedWorkspace];
        let has_reduced: bool =
            msg_send![&workspace, respondsToSelector: sel!(accessibilityDisplayShouldReduceTransparency)];
        let has_contrast: bool =
            msg_send![&workspace, respondsToSelector: sel!(accessibilityDisplayShouldIncreaseContrast)];
        (
            has_reduced.then(|| msg_send![&workspace, accessibilityDisplayShouldReduceTransparency]),
            has_contrast.then(|| msg_send![&workspace, accessibilityDisplayShouldIncreaseContrast]),
        )
    };
    let version = NSProcessInfo::processInfo().operatingSystemVersion().majorVersion;
    System {
        os: Os::Mac,
        mac: Some(version).filter(|version| *version > 0),
        build: None,
        material: Some(true), // whether it worked is seen later, see `Behind`
        effects: reduced.map(|reduced| !reduced),
        contrast,
    }
}

/// Calls `f` when the user changes one of the two flags, also while the window
/// has nothing else to draw.
#[cfg(target_os = "macos")]
pub fn watch(f: impl Fn() + 'static) {
    use objc2::rc::Retained;
    use objc2::runtime::AnyObject;
    use objc2::{AllocAnyThread, DefinedClass, class, define_class, msg_send, sel};
    use objc2_foundation::{NSObject, NSString};

    define_class!(
        // SAFETY: NSObject asks nothing of its subclasses, and there is no Drop.
        #[unsafe(super(NSObject))]
        #[name = "TailSocksDisplayOptions"]
        #[ivars = Box<dyn Fn()>]
        struct DisplayOptions;

        impl DisplayOptions {
            // SAFETY: the notification centre calls it with a notification.
            #[unsafe(method(changed:))]
            fn changed(&self, _notification: &AnyObject) {
                (self.ivars())();
            }
        }
    );

    let object = DisplayOptions::alloc().set_ivars(Box::new(f));
    let name = NSString::from_str("NSWorkspaceAccessibilityDisplayOptionsDidChangeNotification");
    // SAFETY: the arguments have the types of the methods. The centre does not
    // keep the object alive; it is never freed.
    unsafe {
        let object: Retained<DisplayOptions> = msg_send![super(object), init];
        let workspace: Retained<AnyObject> = msg_send![class!(NSWorkspace), sharedWorkspace];
        let center: Retained<AnyObject> = msg_send![&workspace, notificationCenter];
        let _: () = msg_send![
            &center,
            addObserver: &*object,
            selector: sel!(changed:),
            name: &*name,
            object: Option::<&AnyObject>::None,
        ];
        std::mem::forget(object);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    const STYLES: [MacStyle; 3] = [MacStyle::Auto, MacStyle::Previous, MacStyle::New];
    const CHOICES: [Transparency; 3] = [Transparency::System, Transparency::Less, Transparency::Off];
    const FLAGS: [Option<bool>; 3] = [None, Some(false), Some(true)];

    fn allowing(os: Os, mac: Option<isize>) -> System {
        System { os, mac, build: None, material: Some(true), effects: Some(true), contrast: Some(false) }
    }

    const W11: Option<u32> = Some(26100);
    const W11_21H2: Option<u32> = Some(22000);
    const W10: Option<u32> = Some(19045);

    fn windows(build: Option<u32>) -> System {
        System { build, material: windows_material(build), ..allowing(Os::Windows, None) }
    }

    /// Everything that a system can say about see-through windows.
    fn systems(os: Os) -> Vec<System> {
        let mut all = Vec::new();
        for material in FLAGS {
            for effects in FLAGS {
                all.extend(FLAGS.map(|contrast| System { os, mac: None, build: None, material, effects, contrast }));
            }
        }
        all
    }

    #[test]
    fn the_version_chooses_the_look_of_macos_unless_the_user_does() {
        let new = |os, version, style| choose(allowing(os, version), style, Transparency::System).new_mac;
        for (version, is_new) in [(None, false), (Some(15), false), (Some(16), true), (Some(26), true)] {
            assert_eq!(new(Os::Mac, version, MacStyle::Auto), is_new, "{version:?}");
            assert!(!new(Os::Mac, version, MacStyle::Previous) && new(Os::Mac, version, MacStyle::New));
            for style in STYLES {
                assert!(!new(Os::Windows, version, style) && !new(Os::Linux, version, style));
            }
        }
    }

    #[test]
    fn only_a_system_that_surely_allows_it_is_see_through() {
        for system in [Os::Mac, Os::Windows].into_iter().flat_map(systems) {
            let allowed = system == allowing(system.os, None);
            for (style, transparency) in STYLES.iter().flat_map(|s| CHOICES.map(|c| (*s, c))) {
                let look = choose(system, style, transparency);
                let wanted = match transparency {
                    Transparency::System => Through::Full,
                    Transparency::Less => Through::Less,
                    Transparency::Off => Through::Opaque,
                };
                assert_eq!(look.through, if allowed { wanted } else { Through::Opaque }, "{system:?} {transparency:?}");
                // The user is told why, unless it is what they want.
                assert_eq!(look.why.is_some(), !allowed && transparency != Transparency::Off, "{system:?}");
                let window = system.may_be_see_through();
                assert!(look.through == Through::Opaque || window, "{system:?}");
            }
        }
    }

    #[test]
    fn says_why_it_is_opaque() {
        let why = |system| choose(system, MacStyle::Auto, Transparency::System).why;
        let windows = allowing(Os::Windows, None);
        assert_eq!(why(windows), None);
        for system in [System { effects: Some(false), ..windows }, System { contrast: Some(true), ..windows }] {
            assert_eq!(why(system), Some(Why::System));
            assert_eq!(why(System { os: Os::Mac, material: None, ..system }), Some(Why::System));
        }
        assert_eq!(why(System { material: Some(false), effects: None, ..windows }), Some(Why::NoMaterial));
        for system in [
            System { material: None, ..windows },
            System { effects: None, ..windows },
            System { contrast: None, ..windows },
        ] {
            assert_eq!(why(system), Some(Why::Unknown));
        }
    }

    /// Also if something says that it would work there.
    #[test]
    fn linux_is_always_opaque_and_offers_nothing() {
        for system in systems(Os::Linux) {
            assert!(!system.may_be_see_through() && !system.os.has_transparency(), "{system:?}");
            for (style, transparency) in STYLES.iter().flat_map(|s| CHOICES.map(|c| (*s, c))) {
                assert_eq!(choose(system, style, transparency).through, Through::Opaque, "{system:?}");
            }
        }
        if Os::THIS == Os::Linux {
            assert!(!system().may_be_see_through());
        }
    }

    #[test]
    fn nothing_undocumented_or_slow_is_chosen_by_itself() {
        use WindowBack::{Acrylic, Auto, Blur, Mica, MicaAlt};
        for (build, has) in [
            (None, None),
            (Some(9600), Some(false)),
            (Some(17134), Some(false)), // its acrylic makes moving the window slow
            (W10, Some(false)),
            (W11_21H2, Some(false)), // its Mica is undocumented
            (W11, Some(true)),
        ] {
            assert_eq!(windows_material(build), has, "{build:?}");
            let look = choose(windows(build), MacStyle::Auto, Transparency::System);
            let through = if has == Some(true) { Through::Full } else { Through::Opaque };
            assert_eq!((look.through, look.back), (through, Auto), "{build:?}");
        }
        for (applied, chosen) in [
            (Applied::Cleared, &[][..]),
            (Applied::SystemBackdrop, &[Auto, Mica, MicaAlt, Acrylic][..]),
            (Applied::Vibrancy, &[Auto, Mica, MicaAlt, Acrylic, Blur][..]), // on macOS it is the only one
            (Applied::LegacyMica, &[Mica][..]),
            (Applied::AccentAcrylic, &[Acrylic][..]),
            (Applied::AccentBlur, &[Blur][..]),
            (Applied::KdeBlur, &[][..]),
        ] {
            assert_eq!(fits(applied, None), applied == Applied::Cleared, "{applied:?}");
            for back in [Auto, Mica, MicaAlt, Acrylic, Blur] {
                assert_eq!(fits(applied, Some(back)), chosen.contains(&back), "{applied:?} {back:?}");
            }
        }
    }

    #[test]
    fn offers_only_what_this_windows_has_under_its_own_name() {
        use WindowBack::{Acrylic, Auto, Blur, Mica, MicaAlt, Solid, System as Left};
        let (slow, undocumented) = (Some(Caution::Slow), Some(Caution::Undocumented));
        let (solid, left) = ((Solid, None), (Left, None));
        for (build, all) in [
            (None, &[][..]),
            (Some(9600), &[][..]),
            (Some(10240), &[(Blur, undocumented), solid, left][..]),
            (Some(16299), &[(Blur, undocumented), solid, left][..]),
            (W10, &[(Acrylic, slow), (Blur, undocumented), solid, left][..]),
            (W11_21H2, &[(Mica, undocumented), (Acrylic, slow), (Blur, undocumented), solid, left][..]),
            (W11, &[(Mica, None), (MicaAlt, None), (Acrylic, None), (Blur, undocumented), solid, left][..]),
        ] {
            let offered: Vec<_> = WindowBack::offered(build).iter().map(|b| (*b, b.caution(build))).collect();
            assert_eq!(offered, all, "{build:?}");
            let system = windows(build);
            assert_eq!(system.may_be_see_through(), !all.is_empty(), "{build:?}");
            for back in [Auto, Mica, MicaAlt, Acrylic, Blur, Left] {
                let is_offered = offered.iter().any(|(offered, _)| *offered == back);
                assert_eq!(back.here(build), if is_offered { back } else { Auto }, "{build:?}");
                let choose = |system, transparency| choose_with(system, MacStyle::Auto, transparency, back);
                if is_offered {
                    let look = choose(system, Transparency::Less);
                    assert_eq!((look.through, look.back, look.why), (Through::Less, back, None), "{build:?}");
                }
                // The system and "Off" always win over the choice.
                for system in [
                    System { effects: Some(false), ..system },
                    System { effects: None, ..system },
                    System { contrast: Some(true), ..system },
                    System { contrast: None, ..system },
                ] {
                    assert_eq!(choose(system, Transparency::System).through, Through::Opaque, "{system:?} {back:?}");
                }
                let off = choose(system, Transparency::Off);
                assert_eq!((off.through, off.back), (Through::Opaque, Auto));
                // Elsewhere it changes nothing.
                for os in [Os::Mac, Os::Linux] {
                    let system = System { os, ..system };
                    let auto = super::choose(system, MacStyle::Auto, Transparency::System);
                    assert_eq!(choose(system, Transparency::System), auto);
                }
            }
        }
    }

    /// Each of them only once, and a new one also after a failure.
    #[test]
    fn another_choice_is_put_behind_the_window() {
        let look = |back| Look { through: Through::Full, back, ..Look::default() };
        let mut behind = Behind::default();
        for back in [WindowBack::Mica, WindowBack::Acrylic, WindowBack::Blur] {
            let mut put = 0;
            for _ in 0..2 {
                let got = behind.update(look(back), true, |on, _| {
                    put += usize::from(on);
                    if back == WindowBack::Acrylic { Err("no".into()) } else { Ok(()) }
                });
                let failed = back == WindowBack::Acrylic;
                assert_eq!(got, if failed { look(back).opaque() } else { look(back) });
                assert_eq!(behind.problem.is_some(), failed);
            }
            assert_eq!(put, 1, "{back:?}");
        }
    }

    /// "Solid" is the user's own choice, so nothing is explained, and
    /// "leave to the system" follows the system like any material.
    #[test]
    fn solid_is_opaque_and_leaving_it_to_the_system_obeys_the_system() {
        let system = windows(W11);
        let choose = |system, transparency, back| choose_with(system, MacStyle::Auto, transparency, back);
        for transparency in CHOICES {
            let solid = choose(system, transparency, WindowBack::Solid);
            assert_eq!((solid.through, solid.why, solid.back), (Through::Opaque, None, WindowBack::Auto));
        }
        let left = choose(system, Transparency::System, WindowBack::System);
        assert_eq!((left.through, left.back, left.why), (Through::Full, WindowBack::System, None));
        for opaque in [System { effects: Some(false), ..system }, System { contrast: Some(true), ..system }] {
            let look = choose(opaque, Transparency::System, WindowBack::System);
            assert_eq!((look.through, look.why), (Through::Opaque, Some(Why::System)), "{opaque:?}");
        }
        // Windows 10 has nothing of its own to choose by itself, but a window
        // that may be left to the system is made see-through.
        let ten = windows(W10);
        assert_eq!(choose(ten, Transparency::System, WindowBack::Auto).through, Through::Opaque);
        assert_eq!(choose(ten, Transparency::System, WindowBack::System).through, Through::Full);
        assert!(ten.may_be_see_through());
        // A saved choice of a newer version reads as "Automatic".
        let saved: WindowBack = serde_json::from_value(serde_json::json!("system")).unwrap();
        assert_eq!(saved, WindowBack::System);
        assert!(serde_json::from_value::<WindowBack>(serde_json::json!("glass")).is_err());
    }

    /// Nothing is put behind the window, and nothing of a tool of the user is
    /// cleared, unless the app had its own material there.
    #[test]
    fn leaving_it_to_the_system_touches_nothing() {
        let look = |back| Look { through: Through::Full, back, ..Look::default() };
        let never = |_: bool, _: bool| -> Result<(), String> { panic!("nothing may be touched") };
        let mut behind = Behind::default();
        assert_eq!(behind.update(look(WindowBack::System), true, never), look(WindowBack::System));
        assert_eq!(behind.update(look(WindowBack::System), false, never), look(WindowBack::System));
        let mut puts = Vec::new();
        behind.update(look(WindowBack::Mica), true, |on, _| {
            puts.push(on);
            Ok(())
        });
        // The app's own one is taken away once, and the window stays see-through.
        let got = behind.update(look(WindowBack::System), true, |on, _| {
            puts.push(on);
            Ok(())
        });
        assert_eq!(got, look(WindowBack::System));
        assert_eq!(behind.update(look(WindowBack::System), true, never), look(WindowBack::System));
        // Nor when the theme changes after that.
        assert_eq!(behind.update(look(WindowBack::System), false, never), look(WindowBack::System));
        assert_eq!(behind.update(look(WindowBack::System), true, never), look(WindowBack::System));
        assert_eq!(puts, [true, false]);
    }

    #[test]
    fn the_tint_is_as_in_windows_unless_chosen() {
        assert_eq!(Look::default().tint, 100);
        assert_eq!(Look::default().opaque().tint, 100);
        assert_eq!(TINTS.map(|(tint, _)| tint), [0, 50, 100]);
        assert_eq!([0, 70, 100, 255].map(tint), [0, 70, 100, 100]);
    }

    #[test]
    fn a_demo_can_take_the_look_of_each_system() {
        for (name, preset) in
            [("fluent", Preset::Fluent), ("mac", Preset::Mac), ("breeze", Preset::Breeze), ("adwaita", Preset::Adwaita)]
        {
            assert_eq!(preset_named(name), Some(preset));
        }
        assert_eq!(preset_named("Fluent"), None);
        assert_eq!(preset_named("windows"), None);
    }

    #[cfg(windows)]
    #[test]
    fn windows_says_what_it_has() {
        let system = system();
        assert!(system.build.is_some() && system.contrast.is_some(), "{system:?}");
    }

    #[test]
    fn without_a_material_the_window_is_opaque() {
        let look = |through| Look { new_mac: true, through, ..Look::default() };
        let (full, opaque) = (look(Through::Full), look(Through::Opaque));
        let never = |_: bool, _: bool| -> Result<(), String> { panic!("nothing has changed") };
        let expect = |on: bool, dark: bool| {
            move |got_on: bool, got_dark: bool| -> Result<(), String> {
                assert_eq!((got_on, got_dark), (on, dark));
                Ok(())
            }
        };
        let mut behind = Behind::default();
        assert_eq!(behind.update(opaque, true, never), opaque);
        assert_eq!(behind.update(full, true, expect(true, true)), full);
        assert_eq!(behind.update(look(Through::Less), true, never), look(Through::Less));
        assert_eq!(behind.update(full, false, expect(true, false)), full);
        assert_eq!(behind.update(opaque, false, expect(false, false)), opaque);

        // A failure stays visible, and is not tried again in every frame.
        assert_eq!(behind.update(full, true, |_, _| Err("no view".into())), opaque);
        assert_eq!(behind.update(full, true, never), opaque);
        assert_eq!(behind.problem.as_deref(), Some("no view"));
        assert_eq!(behind.update(opaque, true, expect(false, true)), opaque);
        assert_eq!(behind.problem, None);
    }
}
