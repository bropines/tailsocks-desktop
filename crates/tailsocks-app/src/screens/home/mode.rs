//! The switch for the mode in the account's card: asks the TUN service's
//! state while it can be seen, and sends what the TUN page sends. The model
//! is [`crate::home::mode`].

use eframe::egui::{Label, Ui};
use tailsocks_backend::protocol::Tun;
use tailsocks_backend::{Call, Error, Link};

use crate::design::Tokens;
use crate::design::parts::{self, Dialog, Look};
use crate::home::mode::ModeCall;
use crate::screens::tun::poll::{PAUSE, Poll};
use crate::screens::tun::{self, state};
use crate::ui::{Cx, Job};

#[derive(Default)]
pub struct Modes {
    poll: Poll<Tun>,
    job: Option<Job>,
    /// Of the last change, until the next one.
    pub error: Option<Error>,
    /// Native TUN is asked about in the app first, as on the TUN page.
    asking: Option<ModeCall>,
}

impl Modes {
    /// `wanted`: the switch could be seen in this frame.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, wanted: bool) {
        if let Some(result) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            self.error = result.err();
            self.poll.renew(); // the new state at once
        }
        if wanted && tun::available(cx.backend) {
            self.poll.update(ui, cx, || Call::TunStatus {}, PAUSE);
        } else {
            self.poll.renew();
        }
    }

    /// What the switch is made from. A failed question is an unknown state,
    /// not a missing service; before the first answer nothing is shown.
    pub fn tun(&self) -> Option<Tun> {
        match &self.poll.value {
            Some(tun) => Some(tun.clone()),
            None if !self.poll.problem.is_empty() => Some(Tun { service: "unknown".into(), ..Tun::default() }),
            None => None,
        }
    }

    pub fn busy(&self) -> bool {
        self.job.is_some()
    }

    pub fn choose(&mut self, ui: &Ui, cx: &Cx, call: ModeCall) {
        if self.busy() {
            return;
        }
        let ask = match call {
            ModeCall::NativeOn => true,
            ModeCall::NativeOff => !state::no_block(self.poll.value.as_ref()),
            ModeCall::HevOn(_) | ModeCall::HevOff => false,
        };
        if ask {
            self.asking = Some(call);
        } else {
            self.send(ui, cx, &call);
        }
    }

    fn send(&mut self, ui: &Ui, cx: &Cx, call: &ModeCall) {
        self.error = None;
        // TUN on, in both ways, goes through the system's confirmation.
        self.job = Some(cx.call(ui, call.call()));
    }

    /// The question of the TUN page, with its texts.
    pub fn question(&mut self, ui: &Ui, cx: &Cx) {
        let Some(call) = self.asking.clone() else { return };
        let on = call == ModeCall::NativeOn;
        let [title, what, confirm] = if on {
            ["tun-ask-on", "tun-ask-on-text", "tun-on"]
        } else {
            ["tun-ask-off", "tun-ask-off-text", "tun-ask-off-confirm"]
        }
        .map(|id| cx.t(id));
        let t = Tokens::new(cx.theme);
        let can = cx.view.link == Link::Connected && !self.busy();
        let cancel = cx.t("tun-cancel");
        let look = if on { Look::Primary } else { Look::Danger };
        let all = [(&*confirm, look, can), (&*cancel, Look::Plain, true)];
        let content = |ui: &mut Ui| {
            ui.add(Label::new(&what).wrap());
            if on {
                ui.add(Label::new(cx.t("tun-reachable")).wrap());
            }
        };
        let dialog = Dialog::new(ui.ctx(), "home mode question", &title, 420.0);
        let (clicked, left) = dialog.show(ui.ctx(), &t, content, |ui, opened| parts::choices(ui, &t, &all, opened));
        if clicked == Some(0) {
            self.send(ui, cx, &call);
        }
        if left || clicked.is_some() {
            self.asking = None;
        }
    }
}
