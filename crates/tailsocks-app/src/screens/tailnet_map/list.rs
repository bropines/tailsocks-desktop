//! The map as a tree of lines: the same devices as the map has, with their way,
//! their roles and the routes of subnet routers. It is what a screen reader and
//! the keyboard use, and it holds every device, however many there are: only
//! the lines that can be seen are drawn. The state is in words, and the colour
//! only adds to them.

use eframe::egui::{Color32, Id, RichText, TextStyle, Ui, Vec2};
use tailsocks_backend::Account;

use super::link;
use super::model::{Dev, Line, Plan, Ring, Title, routes_line};
use crate::design::{Icon, Tokens};
use crate::screens::nodes;
use crate::screens::places;
use crate::ui::Cx;

/// What the user did.
#[derive(Clone, Debug, PartialEq)]
pub enum Act {
    /// A number in [`Plan::devs`].
    Open(usize),
    /// A group was opened or closed: its key, and whether it is open now.
    Toggle(String, bool),
}

pub struct List<'a> {
    pub account: &'a Account,
    pub plan: &'a Plan,
    pub lines: &'a [Line],
    pub places: Option<&'a places::Data>,
}

/// The text of a title.
pub fn title(cx: &Cx, title: &Title) -> String {
    match title {
        Title::Message(id) => cx.t(id),
        Title::Text(text) => text.clone(),
    }
}

/// What a device is, besides its way.
pub fn roles(cx: &Cx, dev: &Dev) -> String {
    let mut roles = Vec::new();
    if dev.router == Some(true) {
        roles.push(cx.t("tmap-role-router"));
    }
    if dev.exit {
        roles.push(cx.t("tmap-role-exit"));
    }
    nodes::join(&roles)
}

/// How wide the way of a device has to be, so that the ways make a column.
fn ring_width(ui: &Ui, cx: &Cx) -> f32 {
    let font = TextStyle::Body.resolve(ui.style());
    let width = |ring: &Ring| ui.painter().layout_no_wrap(cx.t(ring.title()), font.clone(), Color32::WHITE).size().x;
    (Ring::ALL.iter().map(width).fold(0.0, f32::max) + ui.text_style_height(&TextStyle::Body)).ceil() + 8.0
}

/// One device. It is a button with all that a row says.
fn device_row(ui: &mut Ui, t: &Tokens, cx: &Cx, list: &List, n: usize, place: nodes::Place, width: f32) -> bool {
    let (account, dev) = (list.account, &list.plan.devs[n]);
    let node = &account.peers[dev.index];
    let name = nodes::short_name(node, nodes::domain(account));
    let speed = link::speed(cx, dev.flow).unwrap_or_default();
    let (ring, roles) = (cx.t(list.plan.ring_title(dev.ring)), nodes::join(&[roles(cx, dev), speed]));
    let heard = nodes::join(&[name.to_owned(), ring.clone(), roles.clone()]);
    let id = Id::unique(("tailnet map device", &account.id, &node.id));
    let right = |ui: &mut Ui| {
        nodes::state_at_end(ui, t, width, (dev.ring.tone(), &ring));
        if !roles.is_empty() && ui.available_width() > 160.0 {
            nodes::line(ui, RichText::new(&roles).small().color(t.weak));
        }
    };
    let row = nodes::row(ui, t, (id, place), Some(&heard), right, |ui| {
        nodes::device_icon(ui, t, node);
        nodes::line(ui, name);
    });
    let clicked = row.clicked();
    row.on_hover_text(nodes::tooltip(node));
    clicked
}

fn routes_row(ui: &mut Ui, t: &Tokens, cx: &Cx, list: &List, n: usize, place: nodes::Place) {
    let node = &list.account.peers[list.plan.devs[n].index];
    let Some(found) = list.places.and_then(|p| p.get(&node.id)) else { return };
    let text = routes_line(&found.routes, found.routes_more);
    let text = cx.i18n.tf("tmap-routes-line", &[("routes", text.into())]);
    let id = Id::unique(("tailnet map routes", &list.account.id, &node.id));
    let _ = nodes::row(
        ui,
        t,
        (id, place),
        None,
        |_| {},
        |ui| {
            ui.add_space(28.0);
            nodes::line(ui, RichText::new(text).small().color(t.weak));
        },
    );
}

/// One group. It is a button that opens or closes it.
fn group_row(ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account, place: nodes::Place, line: &Line) -> Option<Act> {
    let Line::Group { key, title: words, count, open } = line else { return None };
    let text = title(cx, words);
    let state = cx.t(if *open { "tmap-expanded" } else { "tmap-collapsed" });
    let heard = cx.i18n.tf(
        "tmap-group-heard",
        &[("title", text.as_str().into()), ("count", (*count).into()), ("state", state.into())],
    );
    let id = Id::unique(("tailnet map group", &account.id, key));
    let right = |ui: &mut Ui| nodes::line(ui, RichText::new(count.to_string()).color(t.weak));
    let row = nodes::row(ui, t, (id, place), Some(&heard), right, |ui| {
        let (_, icon) = ui.allocate_space(Vec2::splat(20.0));
        (if *open { Icon::Down } else { Icon::Next }).paint(ui.painter(), icon, t.icon);
        nodes::line(ui, RichText::new(&text).strong());
    });
    row.clicked().then(|| Act::Toggle(key.clone(), !open))
}

/// The row of this device, above the lines. Says if it was clicked.
pub fn this_row(ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) -> bool {
    let Some(node) = account.node.as_ref() else { return false };
    let (this, name) = (cx.t("tmap-this"), nodes::short_name(node, nodes::domain(account)));
    let id = Id::unique(("tailnet map this", &account.id));
    let mut clicked = false;
    nodes::rows(ui, t, 1, |ui, _, place| {
        let row = nodes::row(
            ui,
            t,
            (id, place),
            Some(&nodes::join(&[this.clone(), name.to_owned()])),
            |_| {},
            |ui| {
                nodes::device_icon(ui, t, node);
                nodes::line(ui, RichText::new(&this).strong());
                nodes::line(ui, RichText::new(name).small().color(t.weak));
            },
        );
        clicked = row.clicked();
    });
    clicked
}

/// This device first, and then the lines. Says what was clicked.
pub fn show(ui: &mut Ui, t: &Tokens, cx: &Cx, list: &List) -> Option<Act> {
    let mut act = None;
    let width = ring_width(ui, cx);
    nodes::rows(ui, t, list.lines.len(), |ui, n, place| match &list.lines[n] {
        line @ Line::Group { .. } => act = group_row(ui, t, cx, list.account, place, line).or(act.take()),
        Line::Device(d) => {
            if device_row(ui, t, cx, list, *d, place, width) {
                act = Some(Act::Open(*d));
            }
        }
        Line::Routes(d) => routes_row(ui, t, cx, list, *d, place),
    });
    act
}
