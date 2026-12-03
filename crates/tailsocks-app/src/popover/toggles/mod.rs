//! The quick toggles of the popover at the tray icon: tiles like the quick
//! settings of Android, under the accounts. The user chooses which ones and
//! their order. Each shows what the layer says, and a click sends what the
//! page of its setting sends, with the same questions and confirmations.

mod chosen;
mod draw;
mod model;
mod run;

pub use chosen::{Chosen, Kind};
pub use draw::{State, editor, ui};
pub use model::{Act, Grid};
pub use run::{Click, Toggles, click, done, grid, opened, refresh};
