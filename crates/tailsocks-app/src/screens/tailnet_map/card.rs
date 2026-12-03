//! The card of the device that is chosen on the map: its name, addresses,
//! system, way and last time seen, with what can be done. The words are made
//! by plain functions, [`lines`], so a test can read them; [`show`] only draws.

use eframe::egui::{Label, RichText, Ui};
use tailsocks_backend::{Account, Node};

use super::super::{nodes, ping};
use super::marks::{self, Badges};
use super::model::{Dev, Plan};
use crate::design::{Tokens, Tone, parts};
use crate::ui::Cx;

/// What the card asks for.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Act {
    Open,
    Ping,
    Close,
}

/// Who the card is about.
#[derive(Clone, Copy)]
pub enum Who<'a> {
    This,
    Device(&'a Dev),
}

pub struct Card<'a> {
    pub account: &'a Account,
    pub plan: &'a Plan,
    pub node: &'a Node,
    pub who: Who<'a>,
    /// What a ping said, if one was sent: a few words, and all of it.
    pub ping: (String, String),
    pub can_ping: bool,
    /// A ping is on its way for any device.
    pub busy: bool,
}

/// The facts as (message, value) pairs, in the order they are shown. Only what
/// is known is in it.
pub fn lines(cx: &Cx, card: &Card) -> Vec<(&'static str, String)> {
    let node = card.node;
    let mut out = Vec::new();
    if !node.ips.is_empty() {
        out.push(("tmap-card-ips", node.ips.join(", ")));
    }
    if !node.os.is_empty() {
        out.push(("tmap-card-os", nodes::os_name(&node.os).to_owned()));
    }
    if let Who::Device(dev) = card.who {
        let ring = cx.t(card.plan.ring_title(dev.ring));
        let way = match &dev.hub {
            Some(hub) => cx.i18n.tf(hub.title(), &[("name", hub.name().into())]),
            None => ring,
        };
        out.push(("tmap-card-path", way));
        if !node.online && node.last_seen > 0 {
            out.push(("tmap-card-seen", ping::ago(cx.i18n, node.last_seen)));
        }
        let Badges { exit, router } = marks::badges_of(dev);
        let roles: Vec<String> = [
            exit.then(|| cx.t("tmap-badge-exit-used")),
            (dev.exit && !exit).then(|| cx.t("tmap-role-exit")),
            router.then(|| cx.t("tmap-role-router")),
        ]
        .into_iter()
        .flatten()
        .collect();
        if !roles.is_empty() {
            out.push(("tmap-card-role", roles.join(", ")));
        }
    }
    out
}

/// The IP to copy: the first one, which is the IPv4 address of the device.
pub fn address(node: &Node) -> Option<&str> {
    node.ips.first().map(String::as_str)
}

pub fn show(ui: &mut Ui, t: &Tokens, cx: &Cx, card: &Card) -> Option<Act> {
    let mut act = None;
    let name = match card.who {
        Who::This => cx.t("tmap-this"),
        Who::Device(_) => nodes::short_name(card.node, nodes::domain(card.account)).to_owned(),
    };
    parts::card(ui, t, |ui| {
        ui.horizontal(|ui| {
            ui.add(Label::new(RichText::new(&name).strong().color(t.text)).truncate());
            ui.with_layout(eframe::egui::Layout::right_to_left(eframe::egui::Align::Center), |ui| {
                if ui.small_button(cx.t("tmap-card-close")).clicked() {
                    act = Some(Act::Close);
                }
            });
        });
        let (tone, state) = match card.who {
            Who::This => (Tone::Good, cx.t("devices-online")),
            Who::Device(_) => nodes::row_state(cx, card.node),
        };
        parts::status(ui, t, tone, &state);
        ui.add_space(4.0);
        for (key, value) in lines(cx, card) {
            let text = cx.i18n.tf(key, &[("value", value.as_str().into())]);
            ui.add(Label::new(RichText::new(text).color(t.text)).wrap());
        }
        if !card.ping.0.is_empty() {
            let text = cx.i18n.tf("tmap-card-ping-result", &[("value", card.ping.0.as_str().into())]);
            let label = ui.add(Label::new(RichText::new(text).color(t.text)).wrap());
            if !card.ping.1.is_empty() {
                label.on_hover_text(&card.ping.1);
            }
        }
        ui.add_space(6.0);
        ui.horizontal_wrapped(|ui| {
            if let Some(ip) = address(card.node)
                && ui.add(parts::button(t, &cx.t("tmap-card-copy"), false)).on_hover_text(ip).clicked()
            {
                ui.copy_text(ip.to_owned());
            }
            if matches!(card.who, Who::Device(_)) {
                let ping =
                    ui.add_enabled(card.can_ping && !card.busy, parts::button(t, &cx.t("tmap-card-ping"), false));
                if ping.clicked() {
                    act = Some(Act::Ping);
                }
            }
            if ui.add(parts::button(t, &cx.t("tmap-card-open"), true)).clicked() {
                act = Some(Act::Open);
            }
        });
    });
    act
}

/// Said instead of a card, where there is room for one and nothing is chosen.
pub fn empty(ui: &mut Ui, t: &Tokens, cx: &Cx) {
    parts::hint(ui, t, &cx.t("tmap-card-empty"));
}
