//! What the layer has seen of a tunnel. It is asked for after a click, and
//! again only if something else is seen now.

use eframe::egui::{Label, RichText, Ui};
use tailsocks_backend::protocol::{TailcatEvent, TailcatLog, TailcatTunnel};
use tailsocks_backend::{Call, Link};

use super::{question, read};
use crate::design::Tokens;
use crate::design::parts::{self, Row};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::screens::ping;
use crate::ui::{Cx, Job};

/// Open ones of the tunnel with this ID.
#[cfg(test)]
pub fn testing(tunnel: &str) -> Events {
    let event = |state: &str, path: &str, problem: &str| TailcatEvent {
        at: 1,
        state: state.into(),
        problem: problem.into(),
        path: path.into(),
    };
    let events = vec![
        event("serving", "", ""),
        event("connected", "relay", "a long reason ".repeat(20).trim()),
        event("a newer state", "a newer path", ""),
    ];
    let seen = Some(("stopped".into(), String::new(), String::new()));
    Events { tunnel: tunnel.into(), open: true, seen, log: Some(TailcatLog { events }), ..Events::default() }
}

/// What makes a new event, see `tailcatEvents` in the layer.
type Seen = (String, String, String);

#[derive(Default)]
pub struct Events {
    /// Its ID.
    tunnel: String,
    open: bool,
    job: Option<Job>,
    /// What was there when the events were asked for.
    seen: Option<Seen>,
    log: Option<TailcatLog>,
    error: Failure,
}

fn line(i18n: &I18n, event: &TailcatEvent) -> String {
    let tunnel = TailcatTunnel { state: event.state.clone(), ..TailcatTunnel::default() };
    let state = match event.state.as_str() {
        // How many clients there were then is not known.
        "serving" => i18n.t("cat-events-serving"),
        _ => question::state(i18n, &tunnel, true).1,
    };
    let path = match event.path.as_str() {
        "direct" => i18n.t("cat-events-direct"),
        "relay" => i18n.t("cat-events-relay"),
        _ => String::new(),
    };
    let state = [state, path].into_iter().filter(|part| !part.is_empty()).collect::<Vec<_>>().join(", ");
    let text = format!("{}: {state}", ping::ago(i18n, event.at));
    if event.problem.is_empty() { text } else { format!("{text}. {}", event.problem) }
}

impl Events {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, tunnel: &TailcatTunnel) {
        if self.tunnel != tunnel.id {
            *self = Events { tunnel: tunnel.id.clone(), ..Events::default() };
        }
        if let Some(answer) = self.job.as_ref().and_then(Job::take) {
            self.job = None;
            match answer.map_err(Failure::from).and_then(read::<TailcatLog>) {
                Ok(log) => (self.log, self.error) = (Some(log), Failure::default()),
                Err(e) => self.error = e,
            }
        }
        let connected = cx.view.link == Link::Connected;
        if !connected {
            self.seen = None; // another layer has other events
        }
        let now = Some((tunnel.state.clone(), tunnel.problem.clone(), tunnel.path.clone()));
        if self.open && self.job.is_none() && connected && self.seen != now {
            self.seen = now;
            self.job = Some(cx.call(ui, Call::TailcatLog { id: tunnel.id.clone() }));
        }
        let clicked = parts::setting_group(ui, t, cx.i18n, "", |group| {
            let (title, line, info) = (cx.t("cat-events"), cx.t("cat-events-line"), cx.t("cat-events-info"));
            let button = cx.t(if self.open { "cat-events-hide" } else { "cat-events-show" });
            group.button(Row::new(&title).line(&line).info(&info), &button).clicked()
        });
        if clicked {
            *self = Events { open: !self.open, tunnel: tunnel.id.clone(), ..Events::default() };
            ui.ctx().request_repaint();
        }
        if !self.open {
            return;
        }
        self.error.show(ui, cx);
        let Some(log) = &self.log else {
            if self.job.is_some() {
                parts::waiting(ui, &cx.t("app-working"));
            }
            return;
        };
        if log.events.is_empty() {
            parts::hint(ui, t, &cx.t("cat-events-none"));
            return;
        }
        parts::card(ui, t, |ui| {
            for event in log.events.iter().rev() {
                ui.add(Label::new(RichText::new(line(cx.i18n, event)).monospace()).wrap());
            }
        });
    }
}
