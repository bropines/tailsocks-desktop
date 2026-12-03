//! The files that are or were sent.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Send, SendState};
use tailsocks_backend::{Account, Call, Link};

use super::{
    SHOWN_FILES, Transfers, ago, fraction, more, name, now, progress_text, send_error, send_state, short, size,
};
use crate::design::{Tokens, Tone, parts};
use crate::screens::{page, ping};
use crate::ui::Cx;

impl Transfers {
    /// A call was sent, and its answer will come.
    pub fn waits(&self) -> bool {
        self.calls.wait()
    }

    /// Nothing is drawn if there are none, and nothing went wrong.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, sends: &[&Send]) {
        self.calls.update(cx);
        self.calls.of(&account.id).error.show(ui, cx);
        if !sends.is_empty() {
            let t = Tokens::new(cx.theme);
            page::group(ui, &t, &cx.t("files-sends-title"), |ui| self.sends(ui, cx, &t, account, sends));
        }
    }

    fn sends(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account, sends: &[&Send]) {
        let connected = cx.view.link == Link::Connected;
        let over = |s: &&Send| !matches!(s.state, SendState::Queued | SendState::Sending);
        // What goes on is first, in its order. Then the newest.
        let sends = || sends.iter().copied();
        let order = sends().filter(|s| !over(s)).chain(sends().rev().filter(over));
        for (n, send) in order.take(SHOWN_FILES).enumerate() {
            if n > 0 {
                ui.separator();
            }
            let (id, send_id) = (account.id.clone(), send.id.clone());
            let action = match send.state {
                SendState::Queued | SendState::Sending => {
                    Some(("files-cancel", Call::TaildropCancel { id, send: send_id }))
                }
                SendState::Failed | SendState::Canceled => {
                    Some(("files-retry", Call::TaildropRetry { id, send: send_id }))
                }
                SendState::Done | SendState::Unknown => None,
            };
            let mut call = None;
            let calls = self.calls.of(&account.id);
            let can = connected && !calls.busy();
            let button = |ui: &mut Ui| {
                if let Some((text, action)) = action
                    && ui.add_enabled(can, parts::button(t, &cx.t(text), false)).clicked()
                {
                    call = Some(action);
                }
            };
            ui.push_id(&send.id, |ui| page::row(ui, button, |ui| sent_file(ui, cx, t, send)));
            if let Some(call) = call {
                calls.send(ui, cx, call);
            }
        }
        more(ui, cx, t, sends().len());
    }
}

fn sent_file(ui: &mut Ui, cx: &Cx, t: &Tokens, send: &Send) {
    name(ui, t, &send.name);
    let tone = match send.state {
        _ if cx.view.link != Link::Connected => Tone::Unknown,
        SendState::Queued => Tone::Idle,
        SendState::Sending => Tone::Busy,
        SendState::Done => Tone::Good,
        SendState::Failed | SendState::Canceled if send.unsure => Tone::Unknown,
        SendState::Failed => Tone::Bad,
        SendState::Canceled => Tone::Plain,
        SendState::Unknown => Tone::Unknown,
    };
    let node = ping::short(&send.node_name);
    let to = cx.i18n.tf("files-to", &[("name", node.into())]);
    let mut text = format!("{} · {to} · {}", cx.t(send_state(send)), size(cx.i18n, send.size));
    // Sends from before the layer noted the time have none.
    if send.at > 0 {
        text = format!("{text} · {}", ago(cx.i18n, now() - send.at));
    }
    if cx.view.link != Link::Connected {
        text = format!("{} {text}", cx.t("files-last-known"));
    }
    parts::status(ui, t, tone, &text);
    if send.state == SendState::Sending && !send.busy {
        page::progress(ui, t, fraction(send.sent, send.size), &send.name);
        parts::hint(ui, t, &progress_text(cx.i18n, send.sent, send.size, send.speed));
    }
    if send.state == SendState::Sending && send.busy {
        short(ui, t, cx.i18n, (&send.name, Tone::Plain), &cx.t("files-busy-info"), "");
    }
    if !send.error.is_empty() {
        let (line, info) = send_error(cx.i18n, send);
        short(ui, t, cx.i18n, (&send.name, Tone::Bad), &line, &info);
    }
}
