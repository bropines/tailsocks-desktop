//! What can be done with a TailCat address, with the code of a device that can
//! be managed, and with a web link. The first two only fill something in. A
//! link is only opened after a question that shows all of it.

use eframe::egui::{Label, OpenUrl, RichText, Ui};
use tailsocks_backend::{Account, Link};

use super::Wish;
use crate::design::parts::{Group, Row};
use crate::design::{Tokens, Tone};
use crate::experimental::{self, Feature};
use crate::scan::content::Content;
use crate::scan::{pairing, tailcat, web};
use crate::screens::{nodes, page, remote};
use crate::ui::Cx;

/// Whether the feature is shown that the code is for.
#[derive(Clone, Copy)]
pub struct Offered(bool);

impl Offered {
    /// It may ask the layer, so it only looks at the one that matters.
    pub fn new(ui: &Ui, cx: &Cx, content: &Content) -> Offered {
        let shown = |feature| experimental::shown(ui, cx, feature, false);
        Offered(match content {
            Content::Tailcat(..) => shown(Feature::Tailcat),
            Content::Pairing(Some(_)) => shown(Feature::Remote),
            _ => false,
        })
    }

    /// The form needs a layer that can save it.
    pub fn tailcat(self, group: &mut Group, cx: &Cx, row: Row, found: &tailcat::Found) -> Option<Wish> {
        let why = match &cx.view.snapshot.tailcat {
            _ if !self.0 => "code-tailcat-off",
            _ if cx.view.link != Link::Connected => "settings-offline",
            None => "code-tailcat-old",
            Some(_) => {
                let clicked = group.button(row, &cx.t("code-tailcat-fill")).clicked();
                return clicked.then(|| Wish::Tailcat(found.clone()));
            }
        };
        group.fact(row.line(&cx.t(why)));
        None
    }

    /// A row for each account whose tailnet has the device, as its page
    /// offers it. The layer checks all of it again before it sends something.
    pub fn pairing(self, group: &mut Group, cx: &Cx, row: Row, code: &pairing::Code) -> Option<Wish> {
        if !self.0 {
            group.fact(row.line(&cx.t("code-pairing-off")));
            return None;
        }
        group.fact(row);
        let name = |account: &Account| {
            let own = account.node.as_ref().is_some_and(|node| node.id == code.node);
            let peer = account.peers.iter().find(|node| node.id == code.node)?;
            let can = remote::offered(own, peer) && nodes::is_current(cx, account);
            can.then(|| nodes::short_name(peer, nodes::domain(account)).to_owned())
        };
        let accounts = cx.view.snapshot.accounts.iter();
        let all: Vec<(&Account, String)> = accounts.filter_map(|account| Some((account, name(account)?))).collect();
        if all.is_empty() || cx.view.link != Link::Connected {
            let (title, line) = (cx.t("code-pairing-none"), cx.t("code-pairing-none-line"));
            group.fact(Row::new(&title).state(Tone::Info, &line));
            return None;
        }
        let account = super::choose(group, &all, &cx.t("code-pairing-open"))?;
        Some(Wish::Pair { account, code: code.clone() })
    }
}

/// The question about a link. Says if it stays open.
pub fn ask(ui: &Ui, t: &Tokens, cx: &Cx, link: &web::Page) -> bool {
    let (title, yes, cancel) = (cx.t("code-web-ask"), cx.t("code-web-yes"), cx.t("app-cancel"));
    let dialog = page::Question { id: "scanned link", title: &title, yes: &yes, cancel: &cancel, can: true };
    let answer = dialog.ask(ui.ctx(), t, |ui| {
        let host = cx.i18n.tf("code-web-host", &[("host", link.host.as_str().into())]);
        ui.add(Label::new(RichText::new(host).strong()).wrap());
        if link.plain {
            page::words(ui, t, Tone::Warn, &cx.t("code-web-plain"));
        }
        ui.add(Label::new(RichText::new(&link.url).monospace()).wrap());
        for id in ["code-web-trust", "code-web-way"] {
            ui.add(Label::new(cx.t(id)).wrap());
        }
    });
    if answer == Some(true) {
        ui.ctx().open_url(OpenUrl::new_tab(&link.url));
    }
    answer.is_none()
}
