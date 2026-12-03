//! The exit node of TUN, and the local network beside it.

use eframe::egui::{ScrollArea, TextEdit, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::{Tun, TunExitNode, TunNode};

use super::Screen;
use super::ask::Ask;
use super::state::exit_line;
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

/// How high the list is at most. Only the rows that can be seen are drawn:
/// there can be hundreds.
const LIST: f32 = 240.0;

#[derive(Default)]
pub struct Choice {
    pub open: bool,
    /// The list was opened from the top of the page, so scroll to it once.
    pub show: bool,
    pub search: String,
}

/// Those whose name has all of the words.
pub fn found<'a>(all: &'a [TunExitNode], search: &str) -> Vec<&'a TunExitNode> {
    let words: Vec<String> = search.split_whitespace().map(str::to_lowercase).collect();
    let fits = |node: &&TunExitNode| {
        let name = node.name.to_lowercase();
        words.iter().all(|word| name.contains(word.as_str()))
    };
    all.iter().filter(fits).collect()
}

/// tailscaled does not save a choice from before the login.
pub fn can_choose(node: &TunNode) -> bool {
    node.profile == "saved" && node.state == "Running" && node.exit_nodes.is_some()
}

impl Screen {
    pub(super) fn exit_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, tun: Option<&Tun>, node: Option<&TunNode>) {
        let title = self.t(cx, "tun-exit-title");
        let Some(node) = node else {
            parts::title(ui, t, &title);
            parts::hint(ui, t, &self.t(cx, "tun-node-later"));
            return;
        };
        let (can, choose) = (self.can(cx, tun), can_choose(node));
        let (tone, line) = exit_line(node);
        let line = line.text(cx.i18n, self.os);
        let [now, change, none, remove, lan, lan_info, login, unknown] = [
            "tun-exit-now",
            "tun-exit-choose",
            "tun-exit-without",
            "tun-exit-remove",
            "tun-exit-lan",
            "tun-lan",
            "tun-exit-login",
            "tun-value-unknown",
        ]
        .map(|id| self.t(cx, id));
        let mut close_lan = false;
        parts::setting_group(ui, t, cx.i18n, &title, |group| {
            let row = Row::new(&now).state(tone, &line).info(if choose { "" } else { &login });
            if group.button_if(can && choose, row, &change).clicked() {
                self.choice.open = !self.choice.open;
            }
            // Also if it is not known whether one is selected.
            if node.exit.status != "none" && group.button_if(can, Row::new(&none), &remove).clicked() {
                self.asking = Some(Ask::NoExitNode);
            }
            match node.exit.allow_lan {
                Some(allowed) => {
                    let why = match () {
                        _ if node.profile != "saved" => Some(login.clone()),
                        _ if !can => Some(self.t(cx, "tun-wait")),
                        _ => None,
                    };
                    let mut allow = allowed;
                    group.switch(Row::new(&lan).info(&lan_info).blocked(why.as_deref()), &mut allow);
                    if allow && !allowed {
                        self.asking = Some(Ask::Lan);
                    } else if allowed && !allow {
                        close_lan = true;
                    }
                }
                None => group.fact(Row::new(&lan).state(Tone::Unknown, &unknown)),
            }
        });
        if close_lan {
            self.send(ui, cx, Call::TunExitNode { id: None, allow_lan: Some(false) });
        }
        if let Some(all) = node.exit_nodes.as_ref().filter(|_| choose && self.choice.open) {
            self.list_ui(ui, t, cx, node, all, can);
        }
    }

    fn list_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, node: &TunNode, all: &[TunExitNode], can: bool) {
        parts::card(ui, t, |ui| {
            let hint = self.t(cx, "tun-exit-search");
            let field = TextEdit::singleline(&mut self.choice.search).hint_text(&hint);
            let field = ui.add(field.desired_width(300.0)).accessible_name(&hint);
            if std::mem::take(&mut self.choice.show) {
                field.scroll_to_me(None);
                field.request_focus();
            }
            let found = found(all, &self.choice.search);
            if found.is_empty() {
                let id = if all.is_empty() { "tun-exit-nothing" } else { "tun-exit-not-found" };
                parts::hint(ui, t, &self.t(cx, id));
            }
            let height = t.choice();
            let area = ScrollArea::vertical().max_height(LIST).auto_shrink([false, true]);
            area.show_rows(ui, height, found.len(), |ui, rows| {
                for one in &found[rows] {
                    let mut text = one.name.clone();
                    for (on, id) in [(!one.online, "devices-offline"), (one.suggested, "tun-exit-suggested")] {
                        if on {
                            text = format!("{text} · {}", cx.t(id));
                        }
                    }
                    let selected = node.exit.status == "selected" && node.exit.id == one.id;
                    ui.style_mut().wrap_mode = Some(eframe::egui::TextWrapMode::Truncate);
                    let radio = parts::radio(t, selected, &text);
                    if ui.add_enabled(can && one.online && !one.id.is_empty(), radio).clicked() && !selected {
                        let call = Call::TunExitNode { id: Some(one.id.clone()), allow_lan: None };
                        self.send(ui, cx, call);
                    }
                }
            });
        });
    }
}
