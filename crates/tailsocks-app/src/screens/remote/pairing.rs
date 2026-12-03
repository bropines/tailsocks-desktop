//! Asking a device whether it can be managed, pairing with it, and ending the
//! pairing.

use eframe::egui::{Align2, TextEdit, Ui};
use tailsocks_backend::protocol::{RemoteDevice, RemoteForget, RemotePair, RemoteProbe};
use tailsocks_backend::{Account, Call, Error, Link};

use super::state::State;
use super::{class, parse, problem, why};
use crate::design::parts::{self, Dialog, Look, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::screens::{device, nodes};
use crate::ui::{Cx, Job};

#[derive(Clone, Copy, Debug, PartialEq)]
enum Asked {
    Probe,
    Pair,
    Forget,
}

impl Asked {
    /// What is said while the device is asked, and if there is no answer.
    fn texts(self) -> (&'static str, &'static str) {
        match self {
            Asked::Probe => ("remote-probing", "remote-probe-failed"),
            Asked::Pair => ("remote-pairing", "remote-pair-failed"),
            Asked::Forget => ("remote-forgetting", "remote-forget-failed"),
        }
    }
}

pub struct Pairing {
    /// Its stable node ID.
    pub node: String,
    job: Option<(Asked, Job)>,
    /// What the device said. Without it, no code is asked for.
    probe: Option<RemoteProbe>,
    code: String,
    /// What went wrong last.
    error: Option<(Asked, String)>,
    /// How the pairing ended if the device did not confirm it.
    unconfirmed: String,
    /// The user is asked about ending the pairing.
    forgets: bool,
    /// The pairings may be others now.
    pub changed: bool,
    /// Only of this device, and only while it is paired.
    pub state: State,
    /// Why the device has ended the pairing.
    ended: String,
}

/// Only digits, and not more than the code has.
fn digits(text: &str) -> String {
    text.chars().filter(char::is_ascii_digit).take(6).collect()
}

impl Pairing {
    pub fn new(node: &str) -> Pairing {
        Pairing {
            node: node.to_owned(),
            job: None,
            probe: None,
            code: String::new(),
            error: None,
            unconfirmed: String::new(),
            forgets: false,
            changed: false,
            state: State::default(),
            ended: String::new(),
        }
    }

    /// The code is in its field, which only comes after "Check".
    pub fn with_code(code: crate::scan::pairing::Code) -> Pairing {
        Pairing { code: code.code, ..Pairing::new(&code.node) }
    }

    fn ask(&mut self, ui: &Ui, cx: &Cx, asked: Asked, call: Call) {
        (self.error, self.unconfirmed, self.ended) = (None, String::new(), String::new());
        self.job = Some((asked, cx.call(ui, call)));
    }

    /// Nothing is asked again after any answer.
    fn answered(&mut self, cx: &Cx, asked: Asked, result: Result<serde_json::Value, Error>) {
        self.changed |= asked != Asked::Probe; // also after an error
        let refused = match asked {
            Asked::Probe => parse::<RemoteProbe>(result).map(|probe| {
                let refused = probe.refused.clone();
                self.probe = refused.is_none().then_some(probe);
                refused.map(|refused| why(cx.i18n, &refused))
            }),
            Asked::Pair => parse::<RemotePair>(result).map(|pair| {
                if pair.device.is_some() {
                    self.probe = None;
                }
                let left = pair.attempts_left.map(|left| cx.i18n.tf("remote-attempts", &[("count", left.into())]));
                let reason = pair.refused.map(|refused| why(cx.i18n, &refused));
                reason.map(|reason| [Some(reason), left].into_iter().flatten().collect::<Vec<_>>().join("\n"))
            }),
            Asked::Forget => parse::<RemoteForget>(result).map(|forget| {
                self.unconfirmed = forget.unconfirmed.map(|refused| why(cx.i18n, &refused)).unwrap_or_default();
                None
            }),
        };
        let refused = refused.unwrap_or_else(|e: Failure| Some(e.reason(cx.i18n)));
        self.error = refused.map(|reason| (asked, reason));
    }

    /// `paired` is what the layer has stored, and `name` the tailnet's.
    pub fn ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        cx: &Cx,
        account: &Account,
        (name, paired): (&str, Option<&RemoteDevice>),
    ) {
        if let Some((asked, result)) = self.job.as_ref().and_then(|(asked, job)| Some((*asked, job.take()?))) {
            self.job = None;
            self.answered(cx, asked, result);
        }
        if let Some((asked, reason)) = &self.error {
            problem(ui, t, cx.i18n, asked.texts().1, reason);
        }
        if !self.unconfirmed.is_empty() {
            let (title, info) = (cx.t("remote-unconfirmed"), cx.t("remote-unconfirmed-info"));
            let row = Row::new(&title).state(Tone::Warn, &self.unconfirmed).info(&info);
            parts::setting_group(ui, t, cx.i18n, &cx.t("remote-forgotten"), |group| group.fact(row));
        }
        if !self.ended.is_empty() {
            problem(ui, t, cx.i18n, "remote-ended", &self.ended);
        }
        match paired {
            Some(device) => {
                self.code.clear(); // it is not needed, and not kept for later
                let node = self.node.clone();
                self.state.ui(ui, t, cx, account, (&node, name));
                if std::mem::take(&mut self.state.ended) {
                    (self.changed, self.ended) = (true, std::mem::take(&mut self.state.error));
                }
                self.paired(ui, t, cx, account, (name, device));
            }
            None => {
                self.state = State::default();
                self.unpaired(ui, t, cx, account);
            }
        }
        if let Some((asked, _)) = &self.job {
            parts::waiting(ui, &cx.t(asked.texts().0));
        }
    }

    fn unpaired(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
        let blocked = blocked(cx, account);
        let (id, node) = (account.id.clone(), self.node.clone());
        let free = self.job.is_none();
        let mut check = false;
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let (title, info) = (cx.t("remote-check"), cx.t("remote-check-info"));
            let line = cx.t(if self.probe.is_some() { "remote-check-yes" } else { "remote-check-line" });
            let tone = if self.probe.is_some() { Tone::Good } else { Tone::Plain };
            let row = Row::new(&title).icon(Icon::Devices).state(tone, &line).info(&info);
            check = group.button_if(free, row.blocked(blocked.as_deref()), &cx.t("remote-check-now")).clicked();
        });
        if check {
            self.ask(ui, cx, Asked::Probe, Call::RemoteProbe { id, node });
            return;
        }
        let Some(probe) = &self.probe else { return };
        let shown = cx.t(if probe.pairing { "remote-code-shown" } else { "remote-code-not-shown" });
        let can = free && blocked.is_none() && self.code.len() == 6;
        let mut pair = false;
        parts::setting_group(ui, t, cx.i18n, &cx.t("remote-pair"), |group| {
            let (title, info) = (cx.t("remote-code"), cx.t("remote-code-info"));
            group.custom(Row::new(&title).line(&shown).info(&info), 120.0, |ui| {
                let edit = TextEdit::singleline(&mut self.code).hint_text("000000").align(Align2::LEFT_CENTER);
                if ui.add(edit.desired_width(120.0)).accessible_name(&title).changed() {
                    self.code = digits(&self.code);
                }
            });
            let (title, info) = (cx.t("remote-pair-row"), cx.t("remote-pair-info"));
            let line = cx.t("remote-pair-line");
            let row = Row::new(&title).line(&line).info(&info).blocked(blocked.as_deref());
            pair = group.button_if(can, row, &cx.t("remote-pair-now")).clicked();
        });
        if pair {
            // It can be used only once, so it is not kept.
            let code = std::mem::take(&mut self.code);
            self.ask(ui, cx, Asked::Pair, Call::RemotePair { id, node, code });
        }
    }

    fn paired(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account, (name, paired): (&str, &RemoteDevice)) {
        let offline = (cx.view.link != Link::Connected).then(|| cx.t("settings-offline"));
        let free = self.job.is_none();
        parts::setting_group(ui, t, cx.i18n, &cx.t("remote-paired"), |group| {
            let (title, info) = (cx.t("remote-rights"), cx.t("remote-rights-info"));
            let rights = class(cx.i18n, &paired.class);
            group.fact(Row::new(&title).line(&rights).info(&info));
            if paired.until > 0 {
                let hours = (paired.until - device::now()) / 3600;
                let left = match hours {
                    ..0 => cx.t("remote-until-over"),
                    0 => cx.t("remote-until-soon"),
                    _ => cx.i18n.tf("remote-until-hours", &[("count", hours.into())]),
                };
                group.fact(Row::new(&cx.t("remote-until")).line(&left).info(&cx.t("remote-until-info")));
            }
            let (title, info) = (cx.t("remote-forget"), cx.t("remote-forget-info"));
            let line = cx.t("remote-forget-line");
            let row = Row::new(&title).line(&line).info(&info).blocked(offline.as_deref());
            self.forgets |= group.button_if(free, row, &cx.t("remote-forget-now")).clicked();
        });
        if !self.forgets {
            return;
        }
        let title = cx.i18n.tf("remote-forget-ask", &[("name", name.into())]);
        let text = cx.t("remote-forget-ask-text");
        let buttons = [(cx.t("remote-forget-now"), Look::Danger), (cx.t("settings-cancel"), Look::Plain)];
        let can = free && offline.is_none();
        let dialog = Dialog::new(ui.ctx(), "remote forget", &title, 420.0);
        let content = |ui: &mut Ui| {
            ui.add(eframe::egui::Label::new(&text).wrap());
        };
        let (clicked, left) = dialog.show(ui.ctx(), t, content, |ui, opened| {
            let all = [(buttons[0].0.as_str(), buttons[0].1, can), (buttons[1].0.as_str(), buttons[1].1, true)];
            parts::choices(ui, t, &all, opened)
        });
        self.forgets = clicked.is_none() && !left;
        if clicked == Some(0) {
            let call = Call::RemoteForget { id: account.id.clone(), node: self.node.clone() };
            self.ask(ui, cx, Asked::Forget, call);
        }
    }
}

/// Why the device cannot be asked now. The layer checks all of it again.
pub fn blocked(cx: &Cx, account: &Account) -> Option<String> {
    if cx.view.link != Link::Connected {
        return Some(cx.t("settings-offline"));
    }
    (!nodes::is_current(cx, account)).then(|| cx.t("remote-why-not_connected"))
}
