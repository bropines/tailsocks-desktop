//! Opens a page that is inside of another one, as the rows there do. It only
//! opens them: nothing is sent, started or filled in.

use eframe::egui::Context;

use super::Screens;
use crate::ui::Page;

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Goto {
    TailnetMap,
    /// The devices that this computer manages.
    Managed,
    /// The folders of other devices.
    Drive,
    /// What is reachable.
    Serve,
    Dns,
    Netcheck,
    Speed,
    History,
    Tailcat,
    Admin,
    /// For QR codes.
    Scan,
}

impl Goto {
    /// Where it is.
    pub fn page(self) -> Page {
        match self {
            Goto::TailnetMap | Goto::Managed => Page::Devices,
            Goto::Drive => Page::Files,
            Goto::Serve => Page::Serve,
            Goto::Dns | Goto::Netcheck | Goto::Speed | Goto::History => Page::Diagnostics,
            Goto::Tailcat => Page::Apps,
            Goto::Admin | Goto::Scan => Page::Accounts,
        }
    }
}

impl Screens {
    /// Shows it on [`Goto::page`], which the caller chooses, with the account
    /// that it is about. What is open there instead is left as with its way
    /// back. Changes that are not saved are asked about first.
    pub fn go(&mut self, ctx: &Context, to: Goto, account: Option<&str>) {
        match to {
            Goto::TailnetMap => self.devices.show_map(),
            Goto::Managed => self.devices.show_managed(account),
            Goto::Drive => self.files.show_drive(),
            Goto::Serve => {} // a page of its own, which keeps what was open there
            Goto::Dns | Goto::Netcheck | Goto::Speed | Goto::History => self.diagnostics.show_test(to),
            Goto::Tailcat => self.apps.tailcat.open = true,
            Goto::Admin => self.accounts.show_admin(),
            Goto::Scan => self.accounts.show_scan(ctx),
        }
        ctx.request_repaint();
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::Ui;

    use super::super::nodes::testing::{Window, account};
    use super::*;
    use crate::ui::Cx;

    /// Each of them shows its own title, whatever was open there before, and
    /// asks no other device and no server.
    #[test]
    fn each_page_opens_over_every_other_one() {
        let all = [
            (Goto::TailnetMap, "Tailnet map"),
            (Goto::Managed, "Managed devices"),
            (Goto::Drive, "The shared folders of this account"),
            (Goto::Serve, "Serve / Funnel"),
            (Goto::Dns, "DNS"),
            (Goto::Netcheck, "Network test"),
            (Goto::Speed, "Received"),
            (Goto::History, "background"),
            (Goto::Tailcat, "TailCat"),
            (Goto::Admin, "Admin console"),
            (Goto::Scan, "QR code"),
        ];
        let mut a = account(1);
        a.remote_paired = 1;
        let mut window = Window::new(vec![a]);
        window.size.y = 900.0;
        let mut screens = Screens::default();
        for first in all {
            for (to, title) in [first].into_iter().chain(all) {
                window.frame(vec![], &mut |ui, _| screens.go(ui.ctx(), to, Some("a1")));
                let mut draw = |ui: &mut Ui, cx: &mut Cx| match to.page() {
                    Page::Devices => {
                        screens.devices.header(ui, cx);
                        screens.devices.ui(ui, cx);
                    }
                    Page::Files => {
                        screens.files.header(ui, cx);
                        screens.files.ui(ui, cx);
                    }
                    Page::Diagnostics => {
                        screens.diagnostics.header(ui, cx);
                        screens.diagnostics.ui(ui, cx);
                    }
                    Page::Apps => {
                        screens.apps.header(ui, cx);
                        screens.apps.ui(ui, cx);
                    }
                    Page::Serve => {
                        screens.diagnostics.serve_header(ui, cx);
                        screens.diagnostics.serve_ui(ui, cx);
                    }
                    _ => {
                        screens.accounts.header(ui, cx);
                        screens.accounts.ui(ui, cx);
                    }
                };
                window.settle(&mut draw);
                assert!(window.shows(title), "{to:?} after {:?}: {:?}", first.0, window.texts());
                // What is in the navigation has no way back.
                let shown = window.hears("Back");
                assert!(shown || to.page() == Page::Serve, "{to:?} after {:?} has its way back", first.0);
            }
        }
        let calls = window.fake.calls.lock().unwrap();
        let methods = calls.iter().map(|call| serde_json::to_value(call).unwrap()["method"].clone());
        let other: Vec<_> = methods
            .filter(|method| {
                let reads = ["account.", "admin.profiles", "remote.list", "diagnostics.", "drive.", "layer."];
                !reads.iter().any(|read| method.as_str().is_some_and(|method| method.starts_with(read)))
            })
            .collect();
        assert!(other.is_empty(), "{other:?}");
    }
}
