//! The look of the window in the style of each system: colours and sizes, line
//! icons, and the parts that the pages are made of. See `docs/design`.
//!
//! A page makes its [`Tokens`] from [`crate::ui::Cx::theme`] when it is drawn,
//! and draws its [`parts`] with them. Nothing is kept between frames but
//! whether the navigation of a window is open. Each page draws
//! [`parts::page_header`] with its title, and the window scrolls its content.
//! The body of a page uses [`layout`] for its width and [`motion`] for what
//! moves.
//!
//! Another window (an egui viewport) can use all of this with its own `Ui`.
//! Until it has its own material, it needs an opaque theme, see [`look`].

pub mod fonts;
mod icons;
pub mod layout;
pub mod look;
pub mod motion;
pub mod navigation;
pub mod os_icons;
pub mod parts;
#[cfg(test)]
mod selection_tests;
mod tokens;
pub mod widgets;

pub use icons::Icon;
pub use os_icons::OsIcon;
pub use tokens::{Tokens, apply};

/// What a state means. The marks have different shapes too, and a text always
/// says the same.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub enum Tone {
    /// Nothing special, without a mark.
    #[default]
    Plain,
    Good,
    /// Off, because somebody wants it so.
    Idle,
    Busy,
    Info,
    Warn,
    Bad,
    /// Not known now. This is never "off".
    Unknown,
}
