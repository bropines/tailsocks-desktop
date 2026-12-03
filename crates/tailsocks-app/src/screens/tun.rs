//! The page for TUN, an experimental feature. It is only there if the layer
//! allows it, and if its switch is on or a service is installed.
//!
//! The system service and its tailscaled say what is true, and the page asks
//! them only while somebody sees it. Nothing here is remembered as certain: an
//! old answer, an error or a lost layer makes the state unknown, and unknown is
//! never "off". What needs an administrator is only shown as a command and
//! never run.

mod account;
mod ask;
mod exit;
mod hev;
mod more;
#[cfg(test)]
mod node_tests;
pub mod poll;
mod protection;
pub(crate) mod state;
#[cfg(test)]
mod tests;

use std::collections::HashSet;
use std::sync::{Arc, Mutex};

use eframe::egui::{Id, Label, OpenUrl, RichText, Ui};
use tailsocks_backend::protocol::{LoggedOut, TUN_PREVIEW, Tun, TunNode};
use tailsocks_backend::{Backend, Call, Error, Link};

use self::ask::Ask;
use self::poll::{PAUSE, Poll, SOON};
use self::state::{Main, blocking, leak_warning, main_action, may_ask, may_change, no_block, status, text};
use super::alerts;
use crate::confirm::{Action, Guard};
use crate::design::layout;
use crate::design::parts::{self, Dialog, Look};
use crate::design::{Tokens, Tone};
use crate::errors::Failure;
use crate::ui::{Cx, Job, error};

/// Only the layer decides this.
pub fn available(backend: &Arc<dyn Backend>) -> bool {
    backend.can(TUN_PREVIEW)
}

pub struct Screen {
    /// As in [`std::env::consts::OS`].
    os: &'static str,
    poll: Poll<Tun>,
    node: Poll<TunNode>,
    /// All changes but "off", which never waits for them.
    change: Option<Job>,
    off: Option<Job>,
    error: Option<Error>,
    /// Why the control server did not confirm the logout.
    unconfirmed: String,
    asking: Option<Ask>,
    /// The messages that are shown with their details.
    open: HashSet<&'static str>,
    login: account::Login,
    choice: exit::Choice,
    /// The system's confirmation, set by the app. Without it, as in tests,
    /// nothing is asked.
    pub guard: Option<Arc<Guard>>,
    /// The commands that need a confirmation before they are shown, and were
    /// confirmed.
    revealed: HashSet<String>,
    /// The command whose confirmation is under way, and its answer.
    revealing: Option<(String, Answer)>,
    /// The account and the choice of the local network for TUN via hev.
    hev_account: String,
    hev_lan: bool,
}

/// What [`Guard::ask`] answers, on its own thread. Where the system cannot
/// ask, the shell shows its note once.
type Answer = Arc<Mutex<Option<Result<(), Error>>>>;

/// The commands that are shown only after the system has confirmed the user.
pub fn confirmed_first(command: &str) -> Option<Action> {
    match command {
        "install" => Some(Action::TunInstall),
        "take" => Some(Action::TunTake),
        _ => None,
    }
}

impl Default for Screen {
    fn default() -> Screen {
        Screen {
            os: std::env::consts::OS,
            poll: Poll::default(),
            node: Poll::default(),
            change: None,
            off: None,
            error: None,
            unconfirmed: String::new(),
            asking: None,
            open: HashSet::new(),
            login: account::Login::default(),
            choice: exit::Choice::default(),
            guard: None,
            revealed: HashSet::new(),
            revealing: None,
            hev_account: String::new(),
            hev_lan: false,
        }
    }
}

impl Screen {
    fn t(&self, cx: &Cx, id: &str) -> String {
        text(cx.i18n, self.os, id, &[])
    }

    /// Whether a change other than "off" can be sent now.
    fn can(&self, cx: &Cx, tun: Option<&Tun>) -> bool {
        cx.view.link == Link::Connected && self.change.is_none() && self.off.is_none() && may_change(tun)
    }

    fn send(&mut self, ui: &Ui, cx: &Cx, call: Call) {
        self.error = None;
        self.unconfirmed.clear();
        let off = matches!(call, Call::TunOff {});
        let job = cx.call(ui, call);
        *(if off { &mut self.off } else { &mut self.change }) = Some(job);
    }

    /// Asks the system to confirm the user before a command is shown. A
    /// cancelled or failed confirmation shows nothing and says why.
    fn reveal(&mut self, ui: &Ui, name: &str, action: Action) {
        let Some(guard) = self.guard.clone() else {
            self.revealed.insert(name.to_owned());
            return;
        };
        self.error = None;
        let (slot, ctx) = (Answer::default(), ui.ctx().clone());
        self.revealing = Some((name.to_owned(), slot.clone()));
        guard.ask(action, move |result| {
            *slot.lock().unwrap() = Some(result);
            ctx.request_repaint();
        });
    }

    /// The answers of the system's confirmation.
    fn confirmed(&mut self) {
        let Some((name, slot)) = &self.revealing else { return };
        let Some(result) = slot.lock().unwrap().take() else { return };
        match result {
            Ok(()) => _ = self.revealed.insert(name.clone()),
            Err(e) => self.error = Some(e),
        }
        self.revealing = None;
    }

    /// Looks for the answers to the changes. What is true then, only a new
    /// question says.
    fn finished(&mut self) {
        for job in [&mut self.change, &mut self.off] {
            let Some(result) = job.as_ref().and_then(Job::take) else { continue };
            *job = None;
            match result {
                // Only a logout has something in its answer.
                Ok(value) => {
                    let out: LoggedOut = serde_json::from_value(value).unwrap_or_default();
                    if !out.unconfirmed.is_empty() {
                        self.unconfirmed = out.unconfirmed;
                    }
                }
                Err(e) => {
                    self.error = Some(e); // the other one's success does not hide it
                    self.login.sent = false;
                }
            }
            self.poll.renew();
            self.node.renew();
        }
    }

    /// The title, which does not scroll away.
    pub fn header(&mut self, ui: &mut Ui, cx: &Cx) {
        let t = Tokens::new(cx.theme);
        let title = self.t(cx, "tun-title");
        parts::page_header(ui, &t, cx.i18n, &title, |ui| {
            let about = ["tun-preview", "tun-reachable", "tun-off-hint"].map(|id| self.t(cx, id)).join("\n");
            parts::info(ui, &t, cx.i18n, &title, &about);
        });
    }

    /// Asks for both states. tailscaled is only asked if it runs and belongs
    /// to this user.
    fn update(&mut self, ui: &Ui, cx: &Cx) {
        self.finished();
        self.confirmed();
        self.poll.update(ui, cx, || Call::TunStatus {}, PAUSE);
        if may_ask(self.poll.value.as_ref()) {
            let pause = if self.login.sent { SOON } else { PAUSE };
            self.node.update(ui, cx, || Call::TunNode {}, pause);
        } else {
            self.node.renew();
        }
        self.login.update(ui.ctx(), self.node.value.as_ref());
    }

    /// Everything under the header. It is as high as it needs to be.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        self.update(ui, cx);
        let (tun, node) = (self.poll.value.clone(), self.node.value.clone());
        let (tun, node) = (tun.as_ref(), node.as_ref());
        let t = Tokens::new(cx.theme);
        layout::page(ui, |ui| {
            ui.spacing_mut().item_spacing.y = 10.0;
            self.alerts_ui(ui, &t, cx, tun, node);
            if let Some([title, text, more]) = leak_warning(self.os) {
                parts::card(ui, &t, |ui| {
                    let title = self.t(cx, title);
                    ui.horizontal(|ui| {
                        parts::status(ui, &t, Tone::Warn, &title);
                        parts::info(ui, &t, cx.i18n, &title, &self.t(cx, more));
                    });
                    ui.add(Label::new(self.t(cx, text)).wrap());
                });
            }
            parts::card(ui, &t, |ui| self.top_ui(ui, cx, tun, node));
            // Which account and exit node, how it behaves, and more: none
            // needs the others, so they are in two columns of about the same
            // height.
            let t = &t;
            layout::balanced(ui, 3, |ui, n| match n {
                0 => {
                    self.account_ui(ui, t, cx, tun, node);
                    self.exit_ui(ui, t, cx, tun, node);
                }
                1 => {
                    self.hev_ui(ui, t, cx, tun);
                    self.settings_ui(ui, cx, tun);
                }
                _ => self.more_ui(ui, t, cx, tun),
            });
        });
        self.question(ui, cx, tun, node);
        self.ask_new_link(ui, &t, cx, tun, node);
    }

    /// That nothing was tested is always there, below what is worse.
    fn alerts_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, tun: Option<&Tun>, node: Option<&TunNode>) {
        let problem = [&self.poll.problem, &self.node.problem].into_iter().find(|problem| !problem.is_empty());
        let failed = problem.map(|problem: &Failure| problem.texts(cx.i18n));
        let connected = cx.view.link == Link::Connected;
        let mut all = state::alerts((cx.i18n, self.os), tun, node, connected, failed);
        let [title, details] = ["tun-line-preview", "tun-preview"].map(|id| self.t(cx, id));
        all.push(state::Alert { id: "preview", tone: Tone::Warn, title, details: vec![details] });
        for alert in &all {
            let open = self.open.contains(alert.id);
            let line = (Id::unique(("tun alert", alert.id)), alert.tone, open);
            let mut choose = false;
            let clicked = alerts::line(ui, t, cx.i18n, line, ["", &alert.title, ""], |ui| {
                for text in &alert.details {
                    ui.add(Label::new(text).wrap());
                }
            });
            // Next to the line and not in it: it must not need a click.
            if alert.id == "lost" {
                let can = self.can(cx, tun) && node.is_some_and(exit::can_choose);
                let again = self.t(cx, "tun-lost-choose");
                choose = ui.add_enabled(can, parts::button(t, &again, true)).clicked();
                if !can {
                    parts::hint(ui, t, &self.t(cx, "tun-exit-login"));
                }
            }
            if choose {
                (self.choice.open, self.choice.show) = (true, true);
            }
            if clicked && !self.open.remove(alert.id) {
                self.open.insert(alert.id);
            }
        }
    }

    /// The state and the main button. "off" is always here. It needs only the
    /// layer.
    fn top_ui(&mut self, ui: &mut Ui, cx: &Cx, tun: Option<&Tun>, node: Option<&TunNode>) {
        let t = Tokens::new(cx.theme);
        let connected = cx.view.link == Link::Connected;
        let (tone, now) = state::headline(tun, node, connected, self.poll.problem.is_empty());
        parts::status(ui, &t, tone, &self.t(cx, now));
        if let Some(node) = node.filter(|node| node.state == "Running" && may_ask(tun)) {
            let (tone, line) = state::exit_line(node);
            let line = format!("{}: {}", self.t(cx, "tun-exit-title"), line.text(cx.i18n, self.os));
            parts::status(ui, &t, tone, &line);
        }
        ui.add_space(4.0);
        ui.horizontal_wrapped(|ui| {
            if let Some(main) = main_action(tun, node) {
                self.main_button(ui, &t, cx, tun, node, main);
            }
            let off = if status(tun).is_some_and(blocking) { "tun-allow" } else { "tun-off" };
            let off = self.t(cx, off);
            if ui.add_enabled(connected && self.off.is_none(), parts::button(&t, &off, false)).clicked() {
                self.press_off(ui, cx, tun);
            }
        });
        if self.change.is_some() || self.off.is_some() {
            parts::waiting(ui, &self.t(cx, "tun-changing"));
        }
        if let Some(e) = &self.error {
            self.error_ui(ui, cx, e);
        }
        if !self.unconfirmed.is_empty() {
            error(ui, cx.theme, &self.t(cx, "tun-unconfirmed"));
            ui.add(Label::new(RichText::new(&self.unconfirmed).weak()).wrap());
        }
    }

    fn main_button(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, tun: Option<&Tun>, node: Option<&TunNode>, main: Main) {
        let (text, can) = match main {
            Main::On(text) => (self.t(cx, text), true),
            // Without a server the account below says what is missing.
            Main::Login => (cx.t("accounts-login"), node.is_some_and(|node| self.login.server(node).is_some())),
            Main::Open => (cx.t("accounts-open-browser"), true),
            Main::Connect => (cx.t("accounts-connect"), true),
        };
        if !ui.add_enabled(can && self.can(cx, tun), parts::button(t, &text, true)).clicked() {
            return;
        }
        match (main, node) {
            (Main::On(_), _) => self.asking = Some(Ask::On),
            (Main::Login, Some(node)) => self.log_in(ui, cx, node, false),
            (Main::Open, Some(node)) => ui.ctx().open_url(OpenUrl::new_tab(&node.login_url)),
            (Main::Connect, _) => self.send(ui, cx, Call::TunConnect { connected: true }),
            _ => {}
        }
    }

    fn press_off(&mut self, ui: &Ui, cx: &Cx, tun: Option<&Tun>) {
        if no_block(tun) {
            self.send(ui, cx, Call::TunOff {});
        } else {
            self.asking = Some(Ask::Off);
        }
    }

    fn error_ui(&self, ui: &mut Ui, cx: &Cx, e: &Error) {
        let id = format!("tun-error-{}", e.code);
        if !cx.i18n.has(&id) {
            return Failure::from(e.clone()).show(ui, cx);
        }
        error(ui, cx.theme, &self.t(cx, &id));
        ui.add(Label::new(RichText::new(&e.message).weak()).wrap());
    }

    fn question(&mut self, ui: &Ui, cx: &Cx, tun: Option<&Tun>, node: Option<&TunNode>) {
        let Some(ask) = self.asking else { return };
        let off = cx.view.link == Link::Connected && self.off.is_none();
        let known = !ask.is_for_node() || node.is_some() && may_ask(tun);
        let can = if ask == Ask::Off { off } else { known && self.can(cx, tun) };
        let t = Tokens::new(cx.theme);
        let [title, what, confirm] = ask.texts().map(|id| self.t(cx, id));
        let cancel = self.t(cx, "tun-cancel");
        let look = if ask == Ask::On { Look::Primary } else { Look::Danger };
        let all = [(&*confirm, look, can), (&*cancel, Look::Plain, true)];
        let content = |ui: &mut Ui| {
            ui.label(&what);
            if let Some(id) = ask.consequences() {
                ui.label(self.t(cx, id));
            }
            if ask == Ask::On {
                ui.label(self.t(cx, "tun-reachable"));
                ui.strong(self.t(cx, "tun-limits"));
                self.limit_list(ui, cx, status(tun));
            }
        };
        let dialog = Dialog::new(ui.ctx(), "tun question", &title, 420.0);
        let (clicked, left) = dialog.show(ui.ctx(), &t, content, |ui, opened| parts::choices(ui, &t, &all, opened));
        if clicked == Some(0) {
            self.send(ui, cx, ask.call());
        }
        if left || clicked.is_some() {
            self.asking = None;
        }
    }
}
