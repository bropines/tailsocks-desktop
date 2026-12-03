//! What an agent wants to do, for the user's yes. All of it comes from the
//! layer: the checked parameters and its own data, and no words of the agent.
//! The risks are the same texts as in the app's own questions. What this app
//! does not know can only be refused.

use eframe::egui::{Label, Ui};
use tailsocks_backend::protocol::{AgentDetail, AgentQuestion};
use tailsocks_backend::{Account, Call, Link};

use super::super::page;
use super::super::settings::edit::Action;
use super::super::settings::rows::{self, Words};
use super::words::short;
use crate::design::{Tone, parts};
use crate::i18n::I18n;
use crate::ui::Cx;

/// What each tool may break, as messages. Its title is "agents-do-" and its
/// name. A tool that is not here cannot be allowed.
pub(super) fn risks(tool: &str) -> Option<&'static [&'static str]> {
    Some(match tool {
        "start_account" => &["agents-risk-stopped"],
        "stop_account" => &["accounts-stop-hint", "protection-kill-limits"],
        "connect_account" => &["agents-risk-stopped"],
        "disconnect_account" => &["accounts-disconnect-hint", "agents-risk-direct"],
        "select_exit_node" => &["agents-risk-exit"],
        "clear_exit_node" => &["agents-risk-direct"],
        "turn_on_kill_switch" => &["guard-blocks", "protection-restarts", "protection-kill-limits"],
        "turn_off_kill_switch" => &["agents-risk-direct", "protection-restarts"],
        "set_kill_switch_exceptions" => &["protection-restarts", "protection-kill-limits"],
        "set_network_options" => &[],
        "block_incoming" => &["settings-shields-hint"],
        "allow_incoming" => &["agents-risk-incoming"],
        "close_proxies_to_tailnet" => &[],
        "open_proxies_to_tailnet" => &["more-open-hint"],
        "close_other_ports" => &["more-strict-hint"],
        "open_other_ports" => &["agents-risk-incoming", "more-strict-hint"],
        "set_proxy_ports" => &["agents-risk-ports", "protection-restarts", "protection-kill-limits"],
        "set_dns_servers" => &["control-dns-hint", "protection-restarts", "protection-kill-limits"],
        "save_received_files" => &[],
        "send_file" => &["agents-risk-send-file"],
        "ping_device" => &["agents-risk-ping"],
        "check_network" => &["net-check-hint"],
        "look_up_name" => &["agents-risk-name"],
        "set_serve" => &["agents-risk-serve"],
        // Its risk comes with "funnel" = on, so turning it off does not warn about the internet.
        "set_funnel" => &[],
        "share_folder" => &["agents-risk-share"],
        "unshare_folder" => &[],
        "start_tailcat" => &["agents-risk-tailcat"],
        "stop_tailcat" => &[],
        "set_node_options" => &["agents-risk-node"],
        "set_allowed_networks" => &["agents-risk-networks"],
        _ => return None,
    })
}

/// How the value of a detail is shown.
pub(super) enum Shown {
    /// It is "on" or "off". The message is the risk of "on".
    Switch(Option<&'static str>),
    /// As it is, or the message if there is none.
    Text(Option<&'static str>),
    /// Non-negative size in bytes.
    Size,
}

/// Its title is "agents-detail-" and its key. One that is not here cannot be
/// allowed, and neither can a switch that is neither on nor off.
pub(super) fn detail(key: &str) -> Option<Shown> {
    Some(match key {
        "stopped_by_tailsocks" => Shown::Switch(Some("more-stop-hint")),
        "kill_dns" => Shown::Switch(Some("protection-kill-dns-hint")),
        "kill_cgnat" => Shown::Switch(Some("protection-kill-cgnat-hint")),
        "kill_search" => Shown::Switch(Some("protection-kill-search-hint")),
        "use_subnets" => Shown::Switch(Some("agents-risk-subnets")),
        "exit_node_lan" => Shown::Switch(Some("more-lan-hint")),
        "tailnet_dns" => Shown::Switch(None),
        "open_socks" | "open_http" | "proxy_password" => Shown::Switch(None),
        "exit_node_before" | "exit_node" | "device" | "device_id" => Shown::Text(None),
        "ports_before" | "socks_port" | "http_port" | "dns_name" | "dns_type" => Shown::Text(None),
        "path" => Shown::Text(None),
        "file_size" => Shown::Size,
        "funnel" => Shown::Switch(Some("agents-risk-funnel")),
        "funnel_ports" | "serve_target" | "serve_opens" | "serve_closes" => Shown::Text(None),
        "drive_name" | "drive_folder" => Shown::Text(None),
        "tailcat_name" | "tailcat_forwards" | "tailcat_targets" | "tailcat_access" | "tailcat_protected" => {
            Shown::Text(None)
        }
        "tailcat_insecure" => Shown::Switch(Some("agents-risk-tailcat-insecure")),
        "node_exit_node" | "node_app_connector" | "node_posture" | "node_ssh" => Shown::Switch(None),
        "node_routes" | "node_tags" | "node_relay" => Shown::Text(Some("agents-value-none")),
        "networks_before" | "networks" => Shown::Text(Some("agents-value-none")),
        "dns_before" | "dns_servers" => Shown::Text(Some("agents-value-default")),
        _ => return None,
    })
}

/// All of a text from outside, because the user agrees to exactly that. Only
/// what could change how the rest is seen becomes a "?".
fn whole(text: &str) -> String {
    let hides = |c: char| {
        c.is_control()
            || matches!(c, '\u{ad}' | '\u{61c}' | '\u{200b}'..='\u{200f}' | '\u{2028}'..='\u{202e}')
            || matches!(c, '\u{2060}'..='\u{206f}' | '\u{feff}' | '\u{e0000}'..='\u{e0fff}')
    };
    text.chars().map(|c| if hides(c) { '?' } else { c }).collect()
}

/// A line about a detail, and its risk. `None` if the app does not know it.
pub(super) fn about(i18n: &I18n, one: &AgentDetail) -> Option<(String, Option<&'static str>)> {
    let (value, risk) = match (detail(&one.key)?, one.value.as_str()) {
        (Shown::Switch(risk), "on") => (i18n.t("agents-value-on"), risk),
        (Shown::Switch(_), "off") => (i18n.t("agents-value-off"), None),
        (Shown::Switch(_), _) => return None,
        (Shown::Text(Some(empty)), "") => (i18n.t(empty), None),
        (Shown::Text(_), "none") if one.key == "exit_node_before" => (i18n.t("devices-exit-none"), None),
        (Shown::Text(_), text) => (whole(text), None),
        (Shown::Size, text) => {
            let bytes: i64 = text.parse().ok().filter(|&n| n >= 0)?;
            let formatted = super::super::files::size(i18n, bytes);
            let value = if bytes < 1000 { formatted } else { format!("{formatted} ({bytes})") };
            (value, None)
        }
    };
    let title = i18n.t(&format!("agents-detail-{}", one.key.replace('_', "-")));
    Some((format!("{title}: {value}"), risk))
}

/// The account's name as `name` shows it, and its ID if another one is shown
/// with the same short name.
fn account(q: &AgentQuestion, accounts: &[Account], name: String) -> String {
    let same = |other: &Account| other.id != q.account && short(&other.name) == short(&q.account_name);
    if accounts.iter().any(same) { format!("{name} ({})", whole(&q.account)) } else { name }
}

/// What is asked, in one line.
pub fn title(i18n: &I18n, q: &AgentQuestion, accounts: &[Account]) -> String {
    let name = account(q, accounts, short(&q.account_name));
    match risks(&q.tool) {
        Some(_) => i18n.tf(&format!("agents-do-{}", q.tool.replace('_', "-")), &[("name", name.into())]),
        None => i18n.tf("agents-do-unknown", &[("tool", short(&q.tool).into())]),
    }
}

/// All that the user agrees to, and whether the app knows all of it.
pub fn texts(i18n: &I18n, q: &AgentQuestion, accounts: &[Account]) -> (Vec<String>, bool) {
    let about_account = account(q, accounts, whole(&q.account_name));
    // Both in full: short names of two agents or accounts can be the same.
    let mut out = vec![i18n.tf("agents-question-who", &[("name", whole(&q.agent).into())])];
    // A TailCat tunnel belongs to no account.
    if !q.account.is_empty() {
        out.push(i18n.tf("agents-question-account", &[("name", about_account.into())]));
    }
    let mut more = Vec::new();
    let mut known = matches!(q.class.as_str(), "normal" | "risky");
    for one in &q.details {
        match about(i18n, one) {
            Some((text, risk)) => {
                out.push(text);
                more.extend(risk);
            }
            None => {
                known = false;
                out.push(format!("{}: {}", whole(&one.key), whole(&one.value)));
            }
        }
    }
    if q.details.iter().any(|one| one.key == "proxy_password" && one.value != "on") {
        more.push("agents-risk-no-password");
    }
    match risks(&q.tool) {
        Some(risks) => more.extend(risks),
        None => known = false,
    }
    out.extend(more.into_iter().map(|id| i18n.t(id)));
    out.push(i18n.t(if known { "agents-question-once" } else { "agents-question-unknown" }));
    (out, known)
}

/// Those that wait. Nothing opens by itself: a question that comes suddenly
/// could be answered by mistake.
#[derive(Default)]
pub struct Questions {
    /// The ID of the one that is open.
    open: Option<String>,
    answer: Action,
}

impl Questions {
    /// One is open, or an answer is on its way, or its error.
    pub fn holds(&self) -> bool {
        self.open.is_some() || self.answer.job.is_some() || !self.answer.error.is_empty()
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, all: &[AgentQuestion]) {
        let busy = self.answer.busy();
        let accounts = cx.view.snapshot.accounts.as_slice();
        if cx.view.link != Link::Connected || !all.iter().any(|q| Some(&q.id) == self.open.as_ref()) {
            self.open = None; // it has ended, whatever is on the screen
        }
        let mut answer = None;
        if !all.is_empty() {
            parts::gap(ui);
            rows::group(ui, cx, "agents-questions", busy, |group| {
                let mut titles: Vec<String> = Vec::new();
                for q in all {
                    let title = title(cx.i18n, q, accounts);
                    let twice = titles.contains(&title);
                    let mut own = if twice { format!("{title} ({})", short(&q.agent)) } else { title };
                    if titles.contains(&own) {
                        own = format!("{own} {}", titles.len() + 1); // the line has the whole name
                    }
                    titles.push(own.clone());
                    let line = cx.i18n.tf("agents-question-from", &[("name", whole(&q.agent).into())]);
                    let words = Words::named(own).state(Tone::Warn, line);
                    let can = cx.view.link == Link::Connected;
                    let texts = (&cx.t("agents-question-look"), &cx.t("agents-question-no"));
                    match rows::two_buttons(group, cx, words.row(), (texts.0, can), (texts.1, can)) {
                        Some(true) => {
                            self.open = Some(q.id.clone());
                            self.answer.error.clear();
                        }
                        Some(false) => answer = Some((q.id.clone(), false)),
                        None => {}
                    }
                }
            });
        }
        if let Some(q) = all.iter().find(|q| Some(&q.id) == self.open.as_ref()) {
            let (texts, known) = texts(cx.i18n, q, accounts);
            let question = page::Question {
                id: &format!("agent question {}", q.id),
                title: &title(cx.i18n, q, accounts),
                yes: &cx.t("agents-question-yes"),
                cancel: &cx.t("agents-question-close"),
                can: known && !busy,
            };
            match question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
                for text in &texts {
                    ui.add_space(6.0);
                    ui.add(Label::new(text).wrap());
                }
            }) {
                Some(true) => answer = Some((q.id.clone(), true)),
                Some(false) => self.open = None, // it still waits
                None => {}
            }
        }
        if let Some((id, yes)) = answer {
            self.open = None;
            self.answer.send(ui, cx, Call::AgentsAnswer { id, yes });
        }
        rows::result(ui, cx, "agents answer", busy.then_some("app-working"), &self.answer.error);
    }
}
