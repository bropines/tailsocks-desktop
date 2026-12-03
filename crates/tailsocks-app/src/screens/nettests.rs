//! The pages of the diagnostics that are about one account: what it does now,
//! the network test and DNS. One more is about the computer. They are rows on
//! the tab with the state.

use eframe::egui::Ui;

use super::goto::Goto;
use super::{dns, live, netcheck, nodes, route_check, speed, system_network};
use crate::design::layout;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens};
use crate::ui::Cx;

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Open {
    Live,
    System,
    Routes,
    Netcheck,
    Dns,
    Speed,
}

impl Open {
    /// Its message.
    fn title(self) -> &'static str {
        match self {
            Open::Live => "live-title",
            Open::System => "sysnet-title",
            Open::Routes => "routes-title",
            Open::Netcheck => "net-check",
            Open::Dns => "net-dns",
            Open::Speed => "speed-title",
        }
    }
}

#[derive(Default)]
pub struct Tests {
    open: Option<Open>,
    live: live::Section,
    system: system_network::Section,
    routes: route_check::Section,
    netcheck: netcheck::Section,
    pub dns: dns::Section,
    speed: speed::Section,
}

impl Tests {
    /// What is open, or an empty text. Each has its own place to which it is
    /// scrolled.
    pub fn part(&self) -> &'static str {
        self.open.map_or("", Open::title)
    }

    /// Opens the page. It stays closed for one that is not here.
    pub fn show(&mut self, to: Goto) {
        self.open = match to {
            Goto::Dns => Some(Open::Dns),
            Goto::Netcheck => Some(Open::Netcheck),
            Goto::Speed | Goto::History => Some(Open::Speed),
            _ => None,
        };
        if self.open == Some(Open::Speed) {
            self.speed.show(to == Goto::History);
        }
    }

    /// The title of the open page, with the way back. Says if there is one.
    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) -> bool {
        let Some(open) = self.open else { return false };
        let (t, i18n) = (Tokens::new(cx.theme), cx.i18n);
        let right = |ui: &mut Ui| {
            if !matches!(open, Open::System | Open::Routes) {
                nodes::picker(ui, cx);
            }
        };
        if parts::sub_header(ui, &t, i18n, &i18n.t(open.title()), right) {
            self.open = None;
            ui.ctx().request_repaint();
        }
        true
    }

    /// The open page. Says if there is one.
    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) -> bool {
        let Some(open) = self.open else { return false };
        layout::page(ui, |ui| {
            ui.spacing_mut().item_spacing.y = 10.0;
            if open == Open::Live {
                return self.live.ui(ui, &Tokens::new(cx.theme), cx);
            }
            if open == Open::System {
                return self.system.ui(ui, &Tokens::new(cx.theme), cx);
            }
            if open == Open::Routes {
                return self.routes.ui(ui, &Tokens::new(cx.theme), cx);
            }
            if open == Open::Speed {
                return self.speed.ui(ui, &Tokens::new(cx.theme), cx);
            }
            let Some(account) = nodes::ready(ui, cx) else { return };
            let t = Tokens::new(cx.theme);
            match open {
                Open::Live | Open::System | Open::Routes | Open::Speed => {} // they need no connected account
                Open::Netcheck => self.netcheck.ui(ui, &t, cx, account),
                Open::Dns => self.dns.ui(ui, &t, cx, account),
            }
        });
        true
    }

    /// The rows that open the pages.
    pub fn links(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let all = [
                (Open::Live, "live-line", Icon::Diagnostics),
                (Open::Speed, "speed-line", Icon::Down),
                (Open::System, "sysnet-line", Icon::Widen),
                (Open::Routes, "routes-line", Icon::Diagnostics),
            ];
            for (open, line, icon) in all {
                let (title, line) = (cx.t(open.title()), cx.t(line));
                if group.link(Row::new(&title).line(&line).icon(icon)).clicked() {
                    self.open = Some(open);
                }
            }
        });
        parts::gap(ui);
        parts::setting_group(ui, t, cx.i18n, &cx.t("net-title"), |group| {
            for (open, icon) in [(Open::Netcheck, Icon::Diagnostics), (Open::Dns, Icon::Devices)] {
                if group.link(Row::new(&cx.t(open.title())).icon(icon)).clicked() {
                    self.open = Some(open);
                }
            }
        });
    }
}

#[cfg(test)]
mod tests {
    use super::super::diagnostics::Screen;
    use super::super::nodes::testing::{Window, account};
    use super::*;

    #[test]
    fn the_rows_open_their_pages_and_back_leaves_them() {
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 900.0;
        let mut screen = Screen::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            screen.header(ui, cx);
            screen.ui(ui, cx);
        };
        for (row, there) in [
            ("Live state", "missing field `at`"),
            ("Speed and history", "Received"),
            ("Network of this computer", "missing field `routes`"),
            ("Check routing", "missing field `os`"),
            ("Network test", "Measure now"),
            ("DNS", "Look up"),
        ] {
            window.click(row, &mut draw);
            assert!(window.shows(there) && !window.shows("Warnings"), "{row}: {:?}", window.texts());
            window.click_named("Back", &mut draw);
            assert!(!window.shows(there) && window.shows("Warnings"), "{row}: {:?}", window.texts());
        }
    }

    #[test]
    fn an_account_that_is_not_connected_says_so() {
        let mut a = account(0);
        a.state = "Stopped".into();
        for open in [Open::Netcheck, Open::Dns] {
            let mut window = Window::new(vec![a.clone()]);
            let mut tests = Tests { open: Some(open), ..Tests::default() };
            window.settle(&mut |ui, cx| assert!(tests.ui(ui, cx)));
            assert!(window.shows("is disconnected"), "{:?}", window.texts());
            assert!(window.fake.calls.lock().unwrap().is_empty());
        }
    }
}
