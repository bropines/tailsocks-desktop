//! What a paired device says about itself, its log and its report. It is only
//! asked after a click, and what it said is forgotten with the page.

use eframe::egui::{Label, RichText, Ui};
use tailsocks_backend::protocol::{RemoteRefusal, RemoteState, RemoteStatus, RemoteText};
use tailsocks_backend::{Account, Call};

use super::changes::Changes;
use super::files::Files;
use super::pairing::blocked;
use super::question::{Change, permission_title};
use super::{class, parse, problem, why};
use crate::design::parts::{self, Dialog, Look, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::screens::device;
use crate::ui::{Cx, Job};

#[derive(Clone, Copy)]
enum Asked {
    Status,
    /// The log, or else the report.
    Text(bool),
}

#[derive(Default)]
pub struct State {
    job: Option<(Asked, Job)>,
    /// What the device said last, if its last answer was one.
    status: Option<RemoteStatus>,
    /// The title and the lines of what is open.
    text: Option<(&'static str, RemoteText)>,
    /// What went wrong last, or why the pairing has ended.
    pub error: String,
    /// The pairing has ended, so the list is old.
    pub ended: bool,
    changes: Changes,
    pub files: Files,
}

/// The message of a known value, or of "not known".
fn known(i18n: &I18n, group: &str, value: &str) -> String {
    let id = format!("remote-{group}-{value}");
    if value.is_empty() || !i18n.has(&id) { i18n.t("remote-unknown") } else { i18n.t(&id) }
}

/// Rounded down, so that nothing seems to last longer.
fn time_left(i18n: &I18n, seconds: i64) -> String {
    match seconds {
        ..60 => i18n.t("remote-left-soon"),
        60..3600 => i18n.tf("remote-left-minutes", &[("count", (seconds / 60).into())]),
        3600.. => i18n.tf("remote-left-hours", &[("count", (seconds / 3600).into())]),
    }
}

type Fact = (&'static str, Tone, String);

/// Everything that is shown as a fact, as the messages of the titles and the
/// texts. Only what the device has told is there, or it says "not known".
fn facts(i18n: &I18n, s: &RemoteStatus, now: i64) -> Vec<Fact> {
    let mut out: Vec<Fact> = Vec::new();
    let running = s.state == "Running";
    let state = if running { i18n.t("remote-running") } else { s.state.clone() };
    let state = if state.is_empty() { i18n.t("remote-unknown") } else { state };
    out.push(("remote-state", if running { Tone::Good } else { Tone::Warn }, state));
    let exit = match &s.exit_node {
        None => (Tone::Plain, i18n.t("remote-exit-none")),
        Some(node) => {
            let name = if node.name.is_empty() { &node.id } else { &node.name };
            let offline = if node.online { String::new() } else { i18n.t("remote-exit-offline") };
            let parts = [name.clone(), node.place.clone(), offline];
            let text = parts.into_iter().filter(|part| !part.is_empty()).collect::<Vec<_>>().join(" · ");
            (if node.online { Tone::Plain } else { Tone::Warn }, text)
        }
    };
    out.push(("remote-exit", exit.0, exit.1));
    out.extend(s.health.iter().map(|text| ("remote-health", Tone::Warn, text.clone())));
    let rights = match s.rights_left {
        0 => class(i18n, &s.class),
        left => {
            let mut parts = vec![class(i18n, &s.class), time_left(i18n, left)];
            if s.rights_full {
                parts.push(i18n.t("remote-level-full"));
            }
            if s.rights_no_files {
                parts.push(i18n.t("remote-rights-no-files"));
            }
            parts.join(" · ")
        }
    };
    out.push(("remote-rights", Tone::Plain, rights));
    if s.left >= 0 {
        out.push(("remote-until", Tone::Plain, time_left(i18n, s.left)));
    }
    out.push(("remote-level", Tone::Plain, known(i18n, "level", &s.level)));
    out.push(("remote-files", Tone::Plain, known(i18n, "files", &s.files)));
    if let Some(offers) = &s.advertise {
        let approved = |yes| i18n.t(if yes { "remote-approved" } else { "remote-not-approved" });
        if offers.exit_node {
            out.push(("remote-offers-exit", Tone::Plain, approved(offers.approved)));
        }
        let networks = offers.routes.iter().map(|r| format!("{} ({})", r.network, approved(r.approved)));
        let networks: Vec<String> = networks.collect();
        if !networks.is_empty() {
            out.push(("remote-offers-networks", Tone::Plain, networks.join(", ")));
        }
    }
    out.push(("remote-mode", Tone::Plain, known(i18n, "mode", &s.mode)));
    let android = if s.android.is_empty() { String::new() } else { format!("Android {}", s.android) };
    for (title, parts) in [("remote-model", [&s.model, &android]), ("remote-version", [&s.app_version, &s.version])] {
        let parts: Vec<&str> = parts.into_iter().map(String::as_str).filter(|part| !part.is_empty()).collect();
        if !parts.is_empty() {
            out.push((title, Tone::Plain, parts.join(" · ")));
        }
    }
    if s.key_expiry > 0 {
        let left = s.key_expiry - now;
        let (tone, text) = match left {
            ..=0 => (Tone::Bad, i18n.t("remote-key-over")),
            1..86400 => (Tone::Warn, i18n.t("remote-key-soon")),
            _ => (Tone::Plain, i18n.tf("remote-key-days", &[("count", (left / 86400).into())])),
        };
        out.push(("remote-key", tone, text));
    }
    out
}

impl State {
    fn refused(&mut self, i18n: &I18n, refused: &RemoteRefusal) {
        self.ended |= matches!(refused.code.as_str(), "unauthorized" | "expired" | "not_paired");
        self.error = why(i18n, refused);
    }

    fn answered(&mut self, cx: &Cx, asked: Asked, result: Result<serde_json::Value, tailsocks_backend::Error>) {
        let failed = |e: Failure| RemoteRefusal { message: e.reason(cx.i18n), ..RemoteRefusal::default() };
        let refused = match asked {
            Asked::Status => match parse::<RemoteState>(result) {
                Ok(state) => {
                    // What it said before is not current any more.
                    self.status = state.status;
                    state.refused
                }
                Err(e) => {
                    self.status = None;
                    Some(failed(e))
                }
            },
            Asked::Text(log) => match parse::<RemoteText>(result) {
                Ok(text) if text.refused.is_none() => {
                    self.text = Some((if log { "remote-log" } else { "remote-report" }, text));
                    None
                }
                Ok(text) => text.refused,
                Err(e) => Some(failed(e)),
            },
        };
        match refused {
            // The layer itself did not answer.
            Some(refused) if refused.code.is_empty() => self.error = refused.message,
            Some(refused) => self.refused(cx.i18n, &refused),
            None => {}
        }
    }

    /// `name` is the tailnet's.
    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account, (node, name): (&str, &str)) {
        if let Some((asked, result)) = self.job.as_ref().and_then(|(asked, job)| Some((*asked, job.take()?))) {
            self.job = None;
            self.answered(cx, asked, result);
            if let (Asked::Status, Some(status)) = (asked, &self.status) {
                self.changes.read(cx, status, ui.input(|input| input.time));
                self.files.clear();
            }
        }
        if !self.error.is_empty() {
            problem(ui, t, cx.i18n, "remote-status-failed", &self.error);
        }
        let blocked = blocked(cx, account);
        let can = (self.job.is_none() && self.changes.is_free() && self.files.is_free(), blocked.as_deref());
        self.changes.result_ui(ui, t, cx, (account, node), can);
        if std::mem::take(&mut self.changes.stale) {
            self.status = None; // the user reads it again
            self.files.clear();
        }
        if let Some(reason) = self.changes.ended.take() {
            (self.ended, self.error) = (true, reason);
        }
        // The answer or the click may have changed it.
        let free = self.job.is_none() && self.changes.is_free() && self.files.is_free();
        let mut ask = None;
        parts::setting_group(ui, t, cx.i18n, &cx.t("remote-status"), |group| {
            let (title, info) = (cx.t("remote-status-ask"), cx.t("remote-status-info"));
            let line = cx.t(if self.status.is_some() { "remote-status-then" } else { "remote-status-never" });
            let row = Row::new(&title).icon(Icon::Devices).line(&line).info(&info).blocked(blocked.as_deref());
            if group.button_if(free, row, &cx.t("remote-status-now")).clicked() {
                ask = Some(Asked::Status);
            }
            let Some(status) = &self.status else { return };
            for (n, (title, tone, text)) in facts(cx.i18n, status, device::now()).into_iter().enumerate() {
                // Several warnings have the same title, but a row needs its own.
                let title =
                    if title == "remote-health" && n > 2 { format!("{} {}", cx.t(title), n - 1) } else { cx.t(title) };
                group.fact(Row::new(&title).state(tone, &text));
            }
        });
        if let Some(status) = &self.status {
            self.changes.ui(ui, t, cx, (account, node, name), status, (free, blocked.as_deref()));
            let perms: Vec<_> =
                status.permissions.iter().filter(|p| p.state != "na" && permission_title(&p.id).is_some()).collect();
            if !perms.is_empty() {
                let perm_op = status.ops.iter().find(|o| o.op == "permission.request");
                let perm_denied = perm_op
                    .filter(|o| !o.denied.is_empty())
                    .map(|o| why(cx.i18n, &RemoteRefusal { code: o.denied.clone(), ..RemoteRefusal::default() }));
                let can_ask_op = perm_op.is_some() && perm_denied.is_none();
                parts::setting_group(ui, t, cx.i18n, &cx.t("remote-permissions"), |group| {
                    for p in &perms {
                        let Some(title_key) = permission_title(&p.id) else { continue };
                        let title = cx.t(title_key);
                        let (tone, state) = match p.state.as_str() {
                            "granted" => (Tone::Good, cx.t("remote-perm-granted")),
                            "missing" => (Tone::Warn, cx.t("remote-perm-missing")),
                            _ => (Tone::Unknown, cx.t("remote-unknown")),
                        };
                        let asked_line = (p.state != "granted")
                            .then(|| status.asked.as_ref().filter(|a| a.id == p.id))
                            .flatten()
                            .and_then(|asked| {
                                let key = format!("remote-perm-asked-{}", asked.result);
                                cx.i18n.has(&key).then(|| cx.t(&key))
                            });
                        let text = match asked_line {
                            Some(asked) => format!("{state} · {asked}"),
                            None => state,
                        };
                        let info = if p.id == "vpn" && p.state == "missing" {
                            cx.t("remote-perm-vpn-note")
                        } else if p.ask && can_ask_op {
                            cx.t("remote-permissions-info")
                        } else {
                            String::new()
                        };
                        let mut row = Row::new(&title).state(tone, &text);
                        if !info.is_empty() {
                            row = row.info(&info);
                        }
                        if p.ask && can_ask_op {
                            let row = row.blocked(blocked.as_deref());
                            if group.button_if(free, row, &cx.t("remote-perm-ask")).clicked() {
                                self.changes.ask_change(Change {
                                    what: "permission",
                                    key: p.id.clone(),
                                    ..Change::default()
                                });
                            }
                        } else {
                            group.fact(row);
                        }
                    }
                    if let Some(reason) = perm_denied.as_deref()
                        && perms.iter().any(|p| p.state == "missing")
                    {
                        group.fact(Row::new(&cx.t("remote-perm-ask-row")).state(Tone::Plain, reason));
                    }
                });
            }
            let wanted = [("diag.report", "remote-report", false), ("diag.log", "remote-log", true)];
            let rows = wanted.map(|(op, title, log)| (status.ops.iter().find(|o| o.op == op), title, log));
            if rows.iter().any(|(op, ..)| op.is_some()) {
                parts::setting_group(ui, t, cx.i18n, &cx.t("remote-diagnostics"), |group| {
                    for (op, title, log) in rows {
                        let Some(op) = op else { continue };
                        let denied = RemoteRefusal { code: op.denied.clone(), ..RemoteRefusal::default() };
                        let denied = (!op.denied.is_empty()).then(|| why(cx.i18n, &denied));
                        let (title, info) = (cx.t(title), cx.t("remote-text-info"));
                        let why_not = denied.as_deref().or(blocked.as_deref());
                        let row = Row::new(&title).info(&info).blocked(why_not);
                        if group.button_if(free, row, &cx.t("remote-text-show")).clicked() {
                            ask = Some(Asked::Text(log));
                        }
                    }
                });
            }
            self.files.ui(ui, t, cx, (account, node), status, &mut self.changes, (free, blocked.as_deref()));
        }
        if let Some(asked) = ask {
            let (id, node) = (account.id.clone(), node.to_owned());
            let call = match asked {
                Asked::Status => Call::RemoteStatus { id, node },
                Asked::Text(log) => Call::RemoteText { id, node, log },
            };
            self.error.clear();
            self.job = Some((asked, cx.call(ui, call)));
        }
        if self.job.is_some() {
            parts::waiting(ui, &cx.t("remote-probing"));
        }
        self.text_ui(ui, t, cx);
    }

    fn text_ui(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let Some((title, text)) = &self.text else { return };
        let (title, close) = (cx.t(title), cx.t("remote-close"));
        let dialog = Dialog::new(ui.ctx(), "remote text", &title, 700.0);
        let content = |ui: &mut Ui| {
            parts::hint(ui, t, &cx.t("remote-text-warning"));
            if text.hidden > 0 {
                parts::hint(ui, t, &cx.i18n.tf("remote-text-hidden", &[("count", text.hidden.into())]));
            }
            ui.add(Label::new(RichText::new(text.lines.join("\n")).monospace()).wrap());
        };
        let (clicked, left) = dialog.show(ui.ctx(), t, content, |ui, opened| {
            parts::choices(ui, t, &[(close.as_str(), Look::Plain, true)], opened)
        });
        if clicked.is_some() || left {
            self.text = None;
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;

    use super::*;

    fn status(value: serde_json::Value) -> RemoteStatus {
        serde_json::from_value(value).unwrap()
    }

    #[test]
    fn what_is_not_known_is_neither_on_nor_off() {
        let i18n = I18n::new(Some("en"));
        let bare =
            status(json!({"state": "", "class": "new", "left": -1, "ops": [], "level": "ultra", "mode": "warp"}));
        let all = facts(&i18n, &bare, 0);
        let get = |title| all.iter().find(|fact| fact.0 == title).map(|fact| fact.2.as_str());
        for title in ["remote-state", "remote-level", "remote-files", "remote-mode"] {
            assert_eq!(get(title), Some("Not known"), "{title}");
        }
        assert_eq!(get("remote-rights"), Some("Unknown rights"));
        assert_eq!(get("remote-exit"), Some("None"));
        for title in ["remote-until", "remote-offers-exit", "remote-offers-networks", "remote-key", "remote-model"] {
            assert_eq!(get(title), None, "{title}");
        }
        assert_eq!(all[0].1, Tone::Warn);
    }

    #[test]
    fn says_what_the_device_has_told() {
        let i18n = I18n::new(Some("en"));
        let full = status(json!({
            "state": "Running", "class": "owner", "rights_left": 119, "left": 7199, "ops": [], "level": "full",
            "files": "closed", "mode": "tun", "model": "Example TV", "android": "14", "app_version": "6.6.4",
            "version": "1.104.1", "key_expiry": 3 * 86400, "health": ["a warning"],
            "exit_node": {"id": "n1", "name": "exit", "place": "Berlin, Germany"},
            "advertise": {"exit_node": true, "routes": [{"network": "10.0.0.0/8", "approved": true}]},
        }));
        let all = facts(&i18n, &full, 0);
        for (title, expected) in [
            ("remote-state", "Running"),
            ("remote-exit", "exit · Berlin, Germany · offline"),
            ("remote-health", "a warning"),
            ("remote-rights", "Owner · 1 min left"),
            ("remote-until", "1 h left"),
            ("remote-level", "Full control"),
            ("remote-files", "Off"),
            ("remote-offers-exit", "not approved"),
            ("remote-offers-networks", "10.0.0.0/8 (approved)"),
            ("remote-mode", "TUN"),
            ("remote-model", "Example TV · Android 14"),
            ("remote-version", "6.6.4 · 1.104.1"),
            ("remote-key", "in 3 d"),
        ] {
            let text = all.iter().find(|fact| fact.0 == title).map(|fact| fact.2.as_str());
            assert_eq!(text, Some(expected), "{title}");
        }
        assert_eq!(facts(&i18n, &full, 3 * 86400).last().unwrap().1, Tone::Bad);
    }
}
