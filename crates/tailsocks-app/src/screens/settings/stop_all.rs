//! Stops everything and quits, as the menu of the tray icon does, which not
//! every desktop shows. The shell does it, and says above every page what went
//! wrong.

use eframe::egui::Ui;
use tailsocks_backend::Link;

use super::rows::{self, Words};
use crate::ui::Cx;

/// The title of its row, which the menu has too.
pub const TITLE: &str = "tray-stop-all";

#[derive(Default)]
pub struct StopAll {
    /// Everything is being stopped, which only the shell knows.
    pub running: bool,
    /// After a click, until the shell has been told.
    pub wanted: bool,
}

/// Why it is not possible now, as a message. Without a connection nothing can
/// be stopped, and it is not known what runs.
fn blocked(link: &Link, running: bool) -> Option<&'static str> {
    match link {
        _ if running => Some("tray-stopping"),
        Link::Connected => None,
        Link::Connecting => Some("app-link-connecting"),
        Link::Stopped => Some("app-link-stopped"),
        Link::WrongVersion(_) => Some("tray-link-version"),
        Link::Failed(_) => Some("tray-link-failed"),
    }
}

impl StopAll {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        let words = Words::new(cx, TITLE, &["updates-stop-hint", "updates-stop-offline"]);
        let words = words.line(cx.t("updates-stop-line"));
        let words = words.blocked(blocked(&cx.view.link, self.running).map(|text| cx.t(text)));
        let clicked = rows::group(ui, cx, "", false, |group| group.button(words.row(), &cx.t("updates-stop")));
        self.wanted |= clicked.clicked();
    }
}

#[cfg(test)]
mod tests {
    use super::super::super::nodes::testing::{Window, account};
    use super::*;

    /// The shell asks about the system's proxy and sends the call, so here is
    /// only a wish. Nothing is stopped without a connection, or twice.
    #[test]
    fn a_click_is_only_a_wish_and_only_if_it_is_possible() {
        let failed = || Link::Failed("the reason".into());
        for (link, running, shown) in [
            (Link::Connected, false, "Do this before"),
            (Link::Connected, true, "Stopping all accounts"),
            (Link::Connecting, false, "Starting"),
            (Link::Stopped, false, "TailSocks is turned off"),
            (Link::WrongVersion("the reason".into()), false, "another version"),
            (failed(), false, "does not work"),
            (failed(), true, "Stopping all accounts"),
        ] {
            let can = link == Link::Connected && !running;
            let mut window = Window::new(vec![account(0)]);
            window.fake.view.lock().unwrap().link = link;
            let mut stop = StopAll { running, wanted: false };
            let mut draw = |ui: &mut Ui, cx: &mut Cx| stop.ui(ui, cx);
            window.click("Stop and quit", &mut draw);
            assert!(window.shows("Stop all accounts and quit") && window.shows(shown), "{:?}", window.texts());
            assert!(window.fake.calls.lock().unwrap().is_empty());
            assert_eq!(stop.wanted, can, "{shown}");
        }
    }
}
