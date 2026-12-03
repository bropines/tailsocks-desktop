//! Guests that ask for the rights of an owner for a while, and those that have
//! them (F115). Allowing is one click and one confirmation of the system
//! (`confirm::needs`, always asked, also where the setting for the others is
//! off): nothing else is asked, also not to end the rights or to look at
//! them. A refused or unconfirmed request is refused at the layer too.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{ManagedElevateAsk, ManagedPage};
use tailsocks_backend::{Account, Call};

use super::super::settings::edit::Action;
use super::super::settings::rows::{self, Words};
use super::words;
use crate::design::{Tone, parts};
use crate::ui::Cx;

#[derive(Default)]
pub struct Elevate {
    pub action: Action,
}

/// What the user can click on one request, or on the rights of one guest.
#[derive(Clone, Debug, PartialEq)]
pub enum Click {
    Allow(ManagedElevateAsk),
    Refuse(String),
    End(String),
}

impl Click {
    pub fn call(self, account: &Account) -> Call {
        let id = account.id.clone();
        match self {
            Click::Allow(ask) => Call::ManagedElevate { id, node: ask.node, seconds: ask.seconds },
            Click::Refuse(node) => Call::ManagedElevateNo { id, node, why: String::new() },
            Click::End(node) => Call::ManagedElevateEnd { id, node },
        }
    }
}

impl Elevate {
    /// Whether anything is shown or runs, so that the page keeps being asked.
    pub fn active(page: Option<&ManagedPage>) -> bool {
        page.is_some_and(|page| !page.elevate_asks.is_empty() || page.devices.iter().any(|d| d.elevated_left > 0))
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, page: Option<&ManagedPage>) {
        let busy = self.action.busy();
        let can = !busy && rows::offline(cx).is_none();
        let mut click = None;
        if let Some(page) = page.filter(|page| !page.elevate_asks.is_empty()) {
            rows::group(ui, cx, "managed-elevate", false, |group| {
                for ask in &page.elevate_asks {
                    let name = words::short(if ask.name.is_empty() { &ask.node } else { &ask.name });
                    let words = Words::named(name).state(Tone::Warn, words::elevate_length(cx.i18n, ask.seconds));
                    let words = words.more(&cx.t("managed-elevate-hint"));
                    let buttons = [cx.t("managed-elevate-allow"), cx.t("managed-elevate-refuse")];
                    let (allow, refuse) = ((buttons[0].as_str(), can), (buttons[1].as_str(), can));
                    click = rows::two_buttons(group, cx, words.row(), allow, refuse)
                        .map(|allow| if allow { Click::Allow(ask.clone()) } else { Click::Refuse(ask.node.clone()) });
                }
            });
        }
        if let Some(page) = page.filter(|page| page.devices.iter().any(|d| d.elevated_left > 0)) {
            rows::group(ui, cx, "managed-elevated", false, |group| {
                for d in page.devices.iter().filter(|d| d.elevated_left > 0) {
                    let name = words::short(if d.name.is_empty() { &d.node } else { &d.name });
                    let words = Words::named(name).state(Tone::Warn, words::elevated_left(cx.i18n, d.elevated_left));
                    let words = words.blocked(rows::offline(cx));
                    if group.button(words.row(), &cx.t("managed-elevated-end")).clicked() && can {
                        click = Some(Click::End(d.node.clone()));
                    }
                }
            });
        }
        if let Some(click) = click {
            self.action.send(ui, cx, click.call(account));
        }
        // The system's own dialog is open while it waits.
        let running = busy.then_some("confirm-waiting");
        rows::result(ui, cx, "managed elevate", running, &self.action.error);
        if Self::active(page) || busy || !self.action.error.is_empty() {
            parts::gap(ui);
        }
    }
}
