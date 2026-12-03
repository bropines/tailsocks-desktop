//! What the answers of the service and of its tailscaled mean. Nothing here
//! draws. Unknown is never "off" or "none".

use fluent_bundle::FluentValue;
use tailsocks_backend::protocol::{TUN_TAILSCALE, Tun, TunCommand, TunNode, TunStatus};

use crate::design::Tone;
use crate::i18n::I18n;

/// A text of this page. Each one gets the system, for its own words there.
pub fn text(i18n: &I18n, os: &str, id: &str, args: &[(&str, &str)]) -> String {
    let mut all: Vec<(&str, FluentValue)> = vec![("os", os.into())];
    all.extend(args.iter().map(|(name, value)| (*name, (*value).into())));
    i18n.tf(id, &all)
}

/// Something that is true now, as a message with its values.
#[derive(Debug, PartialEq)]
pub struct Line {
    pub id: &'static str,
    pub warn: bool,
    value: Option<(&'static str, String)>,
}

pub fn note(id: &'static str) -> Line {
    Line { id, warn: false, value: None }
}

pub fn warn(id: &'static str) -> Line {
    Line { warn: true, ..note(id) }
}

impl Line {
    pub fn with(self, name: &'static str, value: &str) -> Line {
        Line { value: Some((name, value.to_owned())), ..self }
    }

    pub fn text(&self, i18n: &I18n, os: &str) -> String {
        let args: Vec<_> = self.value.iter().map(|(name, value)| (*name, value.as_str())).collect();
        text(i18n, os, self.id, &args)
    }
}

/// The service's status, if it has answered.
pub fn status(tun: Option<&Tun>) -> Option<&TunStatus> {
    tun.filter(|t| t.service == "answers")?.status.as_ref()
}

/// The title, the short list and the details of what always stays visible on
/// this system: on macOS the block of pf has known leaks, and it is never
/// called a kill switch there.
pub fn leak_warning(os: &str) -> Option<[&'static str; 3]> {
    (os == "macos").then_some(["tun-mac-leaks-title", "tun-mac-leaks", "tun-mac-leaks-more"])
}

/// The process of TUN, its owner and the block, or why they are not known.
pub fn lines(tun: &Tun) -> Vec<Line> {
    let Some(s) = status(Some(tun)) else {
        return vec![warn(if tun.service == "absent" { "tun-absent" } else { "tun-unknown" })];
    };
    let mut out = vec![match s.state.as_str() {
        "stopped" => note("tun-state-stopped"),
        "starting" => note("tun-state-starting"),
        "running" => note("tun-state-running"),
        "waiting" => warn("tun-state-waiting"),
        "failed" => warn("tun-state-failed"),
        "conflict" => warn("tun-state-conflict"),
        other => warn("tun-state-other").with("state", other),
    }];
    if s.enabled != (s.state != "stopped") {
        out.push(note(if s.enabled { "tun-wanted-on" } else { "tun-wanted-off" }));
    }
    out.extend(block(s));
    out.push(match tun.owner.as_str() {
        "you" => note("tun-owner-you").with("owner", &s.owner),
        "other" => note("tun-owner-other").with("owner", &s.owner),
        "none" => note("tun-owner-none"),
        _ => note("tun-owner-unknown").with("owner", &s.owner),
    });
    out
}

/// Nothing gets out, as far as the service knows.
pub fn blocking(s: &TunStatus) -> bool {
    s.block == "on" && s.state != "running"
}

/// What is true about the block now. It never says that direct access works:
/// traces of tailscaled may still be in the way.
pub fn block(s: &TunStatus) -> Vec<Line> {
    let mut out = vec![match s.block.as_str() {
        "on" if blocking(s) => warn("tun-block-blocking"),
        "on" => note("tun-block-on"),
        "off" if !s.enabled || !s.kill_switch => note("tun-block-off"),
        "off" if s.on_failure == "direct" => warn("tun-block-direct"),
        "off" => note("tun-block-no-exit"),
        _ if s.block_code == "other_program" => warn("tun-block-other-program"),
        other => warn("tun-block-unknown").with("block", other),
    }];
    if s.block == "on" && s.block_lan {
        out.push(note("tun-block-lan"));
    }
    out
}

/// What the service says in its own words.
pub fn words(s: &TunStatus) -> impl Iterator<Item = &str> {
    [&s.problem, &s.warning, &s.block_note, &s.owner_note].into_iter().map(String::as_str).filter(|w| !w.is_empty())
}

/// Every limit, also those that this version does not know.
pub fn limits(i18n: &I18n, os: &str, s: &TunStatus) -> Vec<String> {
    let limit = |code: &String| {
        let id = format!("tun-limit-{code}");
        let known = i18n.has(&id);
        if known { text(i18n, os, &id, &[]) } else { text(i18n, os, "tun-other-limit", &[("code", code.as_str())]) }
    };
    s.limits.iter().map(limit).collect()
}

/// It is certain that "off" ends no block, so it needs no question.
pub fn no_block(tun: Option<&Tun>) -> bool {
    status(tun).is_some_and(|s| s.block == "off" && (!s.enabled || !s.kill_switch))
}

/// Whether the service would allow this user more than "off", as far as that
/// is known here. "off" does not use this, so that it is always possible.
pub fn may_change(tun: Option<&Tun>) -> bool {
    status(tun).is_some() && tun.is_some_and(|t| !matches!(t.owner.as_str(), "none" | "other"))
}

/// tailscaled is only asked if it runs and this user is certainly the owner.
pub fn may_ask(tun: Option<&Tun>) -> bool {
    status(tun).is_some_and(|s| s.state == "running") && tun.is_some_and(|t| t.owner == "you")
}

/// The service says that its tailscaled has lost the exit node. Its words may
/// change, so only the code counts.
pub fn exit_lost(tun: Option<&Tun>) -> bool {
    status(tun).is_some_and(|s| s.warning_code == "exit_node_lost")
}

/// The button that turns TUN on, if it would do something.
pub fn start_button(s: &TunStatus) -> Option<&'static str> {
    match (s.enabled, s.state.as_str()) {
        (true, "running" | "starting") => None,
        (true, _) => Some("tun-on-again"),
        (false, _) => Some("tun-on"),
    }
}

/// A command that the current state needs is open from the start.
pub fn needed(tun: &Tun, command: &TunCommand) -> bool {
    match command.name.as_str() {
        "install" => tun.service == "absent",
        "take" => tun.owner == "none",
        "reset" => tun.service != "answers",
        _ => false,
    }
}

/// tailscaled waits for a login, or goes on refusing its old key.
pub fn needs_login(node: &TunNode) -> bool {
    matches!(node.state.as_str(), "NeedsLogin" | "NoState")
}

/// The state in a few words. Without a status `asking` says that no question
/// has failed yet.
pub fn headline(tun: Option<&Tun>, node: Option<&TunNode>, connected: bool, asking: bool) -> (Tone, &'static str) {
    let Some(s) = status(tun) else {
        return match tun {
            Some(t) if t.service == "absent" => (Tone::Unknown, "tun-now-absent"),
            None if !connected => (Tone::Unknown, "tun-now-no-layer"),
            None if asking => (Tone::Busy, "tun-asking"),
            _ => (Tone::Unknown, "tun-now-unknown"),
        };
    };
    let state = node.filter(|_| may_ask(tun)).map_or("", |node| node.state.as_str());
    match (s.state.as_str(), state) {
        _ if blocking(s) => (Tone::Bad, "tun-now-blocking"),
        // Also if tailscaled is connected: the block still stops everything.
        _ if exit_lost(tun) => (Tone::Bad, "tun-now-lost"),
        ("stopped", _) => (Tone::Idle, "tun-now-stopped"),
        ("starting", _) => (Tone::Busy, "tun-now-starting"),
        ("waiting", _) => (Tone::Warn, "tun-now-waiting"),
        ("failed", _) => (Tone::Bad, "tun-now-failed"),
        ("conflict", _) => (Tone::Warn, "tun-now-conflict"),
        ("running", "Running") => (Tone::Good, "tun-now-connected"),
        ("running", "Stopped") => (Tone::Idle, "tun-now-disconnected"),
        ("running", "Starting" | "NoState") => (Tone::Busy, "tun-now-connecting"),
        ("running", "NeedsLogin") => (Tone::Warn, "tun-now-login"),
        ("running", "NeedsMachineAuth") => (Tone::Warn, "tun-now-approval"),
        ("running", _) => (Tone::Unknown, "tun-now-running"),
        _ => (Tone::Unknown, "tun-now-unknown"),
    }
}

/// The one main button.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Main {
    /// With its text. It asks first.
    On(&'static str),
    Login,
    /// The link that is already there.
    Open,
    Connect,
}

pub fn main_action(tun: Option<&Tun>, node: Option<&TunNode>) -> Option<Main> {
    let s = status(tun).filter(|_| may_change(tun))?;
    if let Some(text) = start_button(s) {
        return Some(Main::On(text));
    }
    let node = node.filter(|_| may_ask(tun))?;
    match node.state.as_str() {
        _ if needs_login(node) && node.login_url.is_empty() => Some(Main::Login),
        _ if needs_login(node) => Some(Main::Open),
        "Stopped" => Some(Main::Connect),
        _ => None,
    }
}

/// The server that tailscaled says it has, as [`tailsocks_backend::Call::TunLogin`]
/// needs it.
pub fn known_server(node: &TunNode) -> Option<String> {
    node.control_url.as_ref().map(|url| if url.is_empty() { TUN_TAILSCALE.to_owned() } else { url.clone() })
}

/// The exit node now. Of an unknown one only its name is shown as known.
pub fn exit_line(node: &TunNode) -> (Tone, Line) {
    let exit = &node.exit;
    let name = if exit.name.is_empty() { &exit.id } else { &exit.name };
    let (tone, id) = match (exit.status.as_str(), exit.peer.as_str()) {
        ("none", _) => return (Tone::Idle, note("tun-exit-none")),
        ("selected", _) if name.is_empty() => return (Tone::Unknown, note("tun-exit-automatic")),
        ("selected", "online") => (Tone::Good, "tun-exit-online"),
        ("selected", "offline") => (Tone::Warn, "tun-exit-offline"),
        ("selected", "gone") => (Tone::Warn, "tun-exit-gone"),
        ("selected", _) => (Tone::Unknown, "tun-exit-unsure"),
        _ => return (Tone::Unknown, note("tun-exit-unknown")),
    };
    (tone, note(id).with("name", name))
}

/// A message above everything else: one line, and the rest after a click.
#[derive(Debug, PartialEq)]
pub struct Alert {
    pub id: &'static str,
    pub tone: Tone,
    pub title: String,
    pub details: Vec<String>,
}

/// What must be seen at once, the worst first. `connected` is about the layer,
/// and `failed` is why the last question failed.
pub fn alerts(
    (i18n, os): (&I18n, &str),
    tun: Option<&Tun>,
    node: Option<&TunNode>,
    connected: bool,
    failed: Option<(String, String)>,
) -> Vec<Alert> {
    let t = |id: &str| text(i18n, os, id, &[]);
    let alert = |id, tone, title, details| Alert { id, tone, title, details };
    let mut out = Vec::new();
    if exit_lost(tun) {
        out.push(alert("lost", Tone::Bad, t("tun-lost"), vec![t("tun-lost-text")]));
    }
    if let Some(s) = status(tun) {
        for line in block(s).iter().filter(|line| line.warn) {
            let title = match line.id {
                "tun-block-blocking" => "tun-line-blocking",
                "tun-block-direct" => "tun-line-direct",
                "tun-block-other-program" => "tun-line-other-program",
                _ => "tun-line-unknown",
            };
            let tone = if line.id == "tun-block-direct" { Tone::Warn } else { Tone::Bad };
            out.push(alert("block", tone, t(title), vec![line.text(i18n, os)]));
        }
        if s.block == "on" && !blocking(s) && node.is_some_and(needs_login) {
            out.push(alert("browser", Tone::Warn, t("tun-line-browser"), vec![t("tun-browser-text")]));
        }
        let owner = tun.map_or("", |tun| tun.owner.as_str());
        if owner != "you" {
            let title = match owner {
                "other" => "tun-line-owner-other",
                "none" => "tun-line-owner-none",
                _ => "tun-line-owner-unknown",
            };
            let all = tun.map(lines).unwrap_or_default();
            let whole = all.iter().filter(|line| line.id.starts_with("tun-owner")).map(|line| line.text(i18n, os));
            out.push(alert("owner", Tone::Info, t(title), whole.chain([t("tun-not-owner")]).collect()));
        }
    } else if let Some(tun) = tun {
        let whole = lines(tun).iter().map(|line| line.text(i18n, os)).collect();
        out.push(alert("service", Tone::Unknown, t("tun-line-service"), whole));
    } else if !connected || failed.is_some() {
        let whole = t(if connected { "tun-unknown" } else { "tun-no-layer" });
        out.push(alert("service", Tone::Unknown, t("tun-line-service"), vec![whole]));
    }
    let problem = tun.map(|t| t.problem.as_str()).filter(|p| !p.is_empty());
    let says: Vec<_> = problem.into_iter().chain(status(tun).into_iter().flat_map(words)).collect();
    if let Some(first) = says.first() {
        let rest = std::iter::once(t("tun-says")).chain(says.iter().map(|text| (*text).to_owned()));
        out.push(alert("words", Tone::Warn, (*first).to_owned(), rest.collect()));
    }
    let mut missing = node.map(|node| node.problem.clone()).filter(|p| !p.is_empty()).into_iter().collect::<Vec<_>>();
    missing.extend(failed.into_iter().flat_map(|(title, words)| [title, words]).filter(|text| !text.is_empty()));
    if !missing.is_empty() {
        out.push(alert("node", Tone::Unknown, t("tun-line-node"), missing));
    }
    if let Some(health) = node.and_then(|node| node.health.as_ref()).filter(|health| !health.is_empty()) {
        out.push(alert("health", Tone::Warn, health[0].clone(), health.clone()));
    }
    out
}
