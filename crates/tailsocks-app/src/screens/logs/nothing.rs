//! Why no line of a log is shown. The page always says it.

use eframe::egui::Ui;

use crate::design::{Icon, Tokens, parts};
use crate::ui::Cx;

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Nothing {
    /// There is no connection to the layer, which reads the files.
    NoLayer,
    /// The last question failed. Its reason is shown too.
    Failed,
    Loading,
    /// There are no lines in the file.
    Empty,
    /// The filter hides all of the loaded lines, which are so many.
    Filtered(usize),
}

/// `loaded` is how many lines are loaded, or `None` before the first answer,
/// and `shown` how many of them pass the filter. The last line may not be
/// finished yet, and then it is shown whatever the filter is.
pub fn nothing(
    connected: bool,
    failed: bool,
    loaded: Option<usize>,
    shown: usize,
    unfinished: bool,
) -> Option<Nothing> {
    match loaded {
        Some(_) if shown > 0 => None,
        Some(count) if count > 0 => Some(Nothing::Filtered(count)),
        Some(_) if unfinished => None,
        // An empty log may have lines by now.
        _ if !connected => Some(Nothing::NoLayer),
        _ if failed => Some(Nothing::Failed),
        None => Some(Nothing::Loading),
        Some(_) => Some(Nothing::Empty),
    }
}

impl Nothing {
    /// Says whether the filter should be reset.
    pub fn ui(self, ui: &mut Ui, t: &Tokens, cx: &Cx) -> bool {
        let (icon, title, line) = match self {
            Nothing::NoLayer => (Icon::Unknown, "diag-log-no-layer", cx.t("diag-log-no-layer-line")),
            Nothing::Failed => (Icon::Bad, "diag-log-failed", cx.t("diag-log-again")),
            Nothing::Loading => {
                parts::waiting(ui, &cx.t("diag-log-loading"));
                return false;
            }
            Nothing::Empty => (Icon::File, "diag-log-empty", cx.t("diag-log-empty-line")),
            Nothing::Filtered(count) => {
                let line = cx.i18n.tf("diag-log-loaded", &[("count", count.into())]);
                (Icon::Info, "diag-log-filtered", line)
            }
        };
        let reset = matches!(self, Nothing::Filtered(_)).then(|| cx.t("diag-log-reset"));
        parts::empty_state(ui, t, icon, &cx.t(title), &line, reset.as_deref())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn says_exactly_why_nothing_is_shown() {
        for (connected, failed, loaded, shown, unfinished, expected) in [
            (true, false, None, 0, false, Some(Nothing::Loading)),
            (true, true, None, 0, false, Some(Nothing::Failed)),
            (false, false, None, 0, false, Some(Nothing::NoLayer)),
            (false, true, None, 0, false, Some(Nothing::NoLayer)),
            (true, false, Some(0), 0, false, Some(Nothing::Empty)),
            (true, true, Some(0), 0, false, Some(Nothing::Failed)),
            (false, false, Some(0), 0, false, Some(Nothing::NoLayer)),
            (true, false, Some(0), 0, true, None),
            (true, false, Some(7), 0, false, Some(Nothing::Filtered(7))),
            (true, false, Some(7), 0, true, Some(Nothing::Filtered(7))),
            (false, true, Some(7), 0, false, Some(Nothing::Filtered(7))),
            (true, false, Some(7), 1, false, None),
            (false, true, Some(7), 7, false, None),
        ] {
            let found = nothing(connected, failed, loaded, shown, unfinished);
            assert_eq!(found, expected, "{connected} {failed} {loaded:?} {shown} {unfinished}");
        }
    }
}
