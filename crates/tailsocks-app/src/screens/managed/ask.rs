//! The questions before something opens or is deleted. Only their "yes" makes
//! the calls of [`Ask::call`], so nothing opens without one. The layer gets
//! back exactly the rights that the question has shown, and refuses others.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{ManagedPage, ManagedRights};
use tailsocks_backend::{Account, Call, Link};

use super::super::page;
use super::words;
use crate::ui::Cx;

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Ask {
    /// Devices of the tailnet can reach this computer's port.
    On,
    /// And can also try a code.
    Code,
    /// Those that are paired may do what this version has new.
    Agree,
    /// Guests may choose the exit node.
    Guests,
    /// Owners can make this computer an exit node, and open its networks.
    Full,
    /// The pairings of all accounts are deleted.
    End,
}

impl Ask {
    /// What would be allowed after a "yes". A layer of the first version has
    /// no offers, and then it takes no rights either.
    fn rights(self, page: &ManagedPage) -> Option<(&ManagedRights, bool)> {
        match (self, &page.offers) {
            (Ask::Guests, offers) => Some((&offers.as_ref()?.guest_exit, true)),
            (Ask::Full, offers) => Some((&offers.as_ref()?.full, true)),
            (_, Some(offers)) => Some((&offers.same, true)),
            (Ask::Agree, None) => None,
            (_, None) => Some((&page.rights, false)),
        }
    }

    fn call(self, account: &Account, page: Option<&ManagedPage>) -> Call {
        let id = account.id.clone();
        let rights = page.and_then(|page| self.rights(page)).filter(|(_, sent)| *sent).map(|(all, _)| all.clone());
        match self {
            Ask::On => Call::ManagedSet { id, on: true, rights },
            Ask::Code => Call::ManagedCode { id, rights },
            Ask::Agree => Call::ManagedAccess { id, guest_exit: None, full: None, rights },
            Ask::Guests => Call::ManagedAccess { id, guest_exit: Some(true), full: None, rights },
            Ask::Full => Call::ManagedAccess { id, guest_exit: None, full: Some(true), rights },
            Ask::End => Call::ManagedEnd {},
        }
    }

    /// Allows no more what the question was about. That needs no question.
    pub fn less(self, account: &Account) -> Call {
        let off = |ask| (self == ask).then_some(false);
        let id = account.id.clone();
        Call::ManagedAccess { id, guest_exit: off(Ask::Guests), full: off(Ask::Full), rights: None }
    }

    /// Message IDs: the title and the "yes".
    fn words(self) -> [&'static str; 2] {
        match self {
            Ask::On => ["managed-on-question", "managed-on-yes"],
            Ask::Code => ["managed-code-question", "managed-code-yes"],
            Ask::Agree => ["managed-agree-question", "managed-agree-yes"],
            Ask::Guests => ["managed-guests-question", "managed-guests-yes"],
            Ask::Full => ["managed-full-question", "managed-full-yes"],
            Ask::End => ["managed-end-question", "managed-end-yes"],
        }
    }

    /// What it opens. `None` while what a paired device may do is not known:
    /// then there is no "yes".
    pub fn texts(self, cx: &Cx, account: &Account, page: Option<&ManagedPage>) -> Option<Vec<String>> {
        let t = |id: &str| cx.t(id);
        if self == Ask::End {
            return Some(vec![t("managed-end-all"), t("managed-end-again")]);
        }
        let page = page?;
        let (all, sent) = self.rights(page)?;
        let [owner, guest] = words::rights(cx.i18n, all);
        let paired = account.managed.as_ref().map(|m| m.paired).filter(|paired| *paired > 0);
        let mut out = match self {
            Ask::On => vec![t("managed-on-who")],
            Ask::Code => vec![t("managed-code-who"), t("managed-code-class")],
            Ask::Guests => vec![t("managed-guests-opens")],
            Ask::Full => vec![t("managed-full-opens")],
            Ask::Agree | Ask::End => vec![],
        };
        if let Some(paired) = paired.filter(|_| self == Ask::On) {
            out.push(cx.i18n.tf("managed-on-again", &[("count", paired.into())]));
        }
        out.extend([owner, guest]);
        if sent && all.owner.iter().chain(&all.guest).any(|right| right == "confirm") {
            out.push(t("managed-changes-undone"));
        }
        let opens = matches!(self, Ask::Guests | Ask::Full);
        if paired.is_some() && page.offers.as_ref().is_some_and(|offers| offers.more || opens) {
            out.push(t("managed-rights-paired"));
        }
        if self == Ask::On {
            out.extend([t("managed-on-port"), t("managed-on-tun")]);
        }
        Some(out)
    }

    /// Call it in each frame while it is open. Says whether it stays open, or
    /// what the user's "yes" sends.
    pub fn ui(
        self,
        ui: &Ui,
        cx: &Cx,
        account: &Account,
        known: Option<&ManagedPage>,
        can: bool,
    ) -> (bool, Option<Call>) {
        let [title, yes] = self.words();
        let texts = self.texts(cx, account, known);
        let question = page::Question {
            id: &format!("managed {} {self:?}", account.id),
            title: &cx.i18n.tf(title, &[("name", account.name.as_str().into())]),
            yes: &cx.t(yes),
            cancel: &cx.t("app-cancel"),
            can: can && texts.is_some() && cx.view.link == Link::Connected,
        };
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            for text in texts.unwrap_or_else(|| vec![cx.t("managed-unknown-rights")]) {
                ui.add_space(6.0);
                ui.label(text);
            }
        });
        (answer.is_none(), (answer == Some(true)).then(|| self.call(account, known)))
    }
}
