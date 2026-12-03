//! What the home page says and what its buttons do, the same in all views. It
//! comes only from the snapshot and the app's own record, and is made anew
//! whenever it is drawn.
//!
//! Without the layer nothing is current: every state is unknown, next to what
//! it was, and nothing that needs the layer can be done.

use std::net::SocketAddr;

use tailsocks_backend::protocol::{SendState, Taildrop};
use tailsocks_backend::{Account, Link, Process, View};

use super::info::{self, Extra, Line};
use super::layout::Kind;
use crate::apps::Apps;
use crate::apps::browser::is_connected;
use crate::design::parts::Power;
use crate::design::{Icon, Tone};
use crate::i18n::I18n;
use crate::screens::accounts::{self, Action};
use crate::screens::exit_nodes::{self, Selected};
use crate::screens::goto::Goto;
use crate::screens::{control, files, nodes, protection};
use crate::ui::Page;

mod extras;
mod pages;
#[cfg(test)]
pub(super) mod testing;
mod warnings;

pub use pages::{feature, has_something};
pub use warnings::{Alert, Warning, rank, summary};

/// What a click does. Nothing here needs a question first.
#[derive(Clone, Debug, PartialEq)]
pub enum Command {
    /// First chooses the account, if it is about one.
    Open {
        page: Page,
        account: Option<String>,
    },
    /// The same for a page that is inside of another one.
    Go {
        to: Goto,
        account: Option<String>,
    },
    /// Opens the settings of the account and searches for this title.
    FindSetting {
        title: &'static str,
        account: String,
    },
    /// Of the account with this ID.
    ShowLog(String),
    AddAccount,
    Copy(String),
    /// Asks the layer, for the account with this ID.
    Do(Action, String),
    /// Starts the network test of the account with this ID. It only measures.
    Measure(String),
    /// Opens the quick menu of exit nodes of the account with this ID.
    ExitMenu(String),
    /// Selects this exit node, or none with "", as the page of exit nodes does.
    SelectExit {
        account: String,
        node: String,
    },
}

#[derive(Clone, Debug, PartialEq)]
pub struct Button {
    pub icon: Icon,
    pub text: String,
    /// With the account's name, for a button without a visible text.
    pub name: String,
    pub primary: bool,
    pub command: Command,
}

/// The texts of a tile. Its title is not part of them, see [`Home::title`].
#[derive(Clone, Debug, PartialEq)]
pub struct Content {
    pub tone: Tone,
    pub value: String,
    pub detail: String,
    /// In the words of the layer, which are not translated, so they are only
    /// in the tooltip. The page that opens has them too.
    pub reason: String,
    /// Next to the texts.
    pub side: Option<Button>,
    /// Under the texts.
    pub extra: Extra,
    pub open: Command,
}

/// For something that goes on after it, such as a comma.
pub fn without_stop(text: &str) -> &str {
    text.strip_suffix('.').unwrap_or(text)
}

/// What the app has recorded about the system's proxy. It does not say what
/// the system has now.
#[derive(Clone, Debug, PartialEq)]
pub enum SystemProxy {
    /// Not with this data folder.
    NotHere,
    /// The record cannot be read.
    Unknown,
    Off,
    /// For the account with this ID, with the address that it had then.
    On(String, SocketAddr),
}

impl SystemProxy {
    /// Only looks at the record.
    pub fn of(apps: &Apps) -> SystemProxy {
        match apps.system_proxy.as_ref().map(|proxy| proxy.account()) {
            None => SystemProxy::NotHere,
            Some(Err(_)) => SystemProxy::Unknown,
            Some(Ok(None)) => SystemProxy::Off,
            Some(Ok(Some((id, proxy)))) => SystemProxy::On(id, proxy.addr()),
        }
    }
}

fn tone(tone: accounts::Tone) -> Tone {
    match tone {
        accounts::Tone::Off => Tone::Idle,
        accounts::Tone::Busy => Tone::Busy,
        accounts::Tone::Good => Tone::Good,
        accounts::Tone::NeedsUser => Tone::Warn,
        accounts::Tone::Bad => Tone::Bad,
    }
}

/// What the kill switch does, as `protection` sees it with a connected layer.
#[derive(Clone, Copy, Debug, PartialEq)]
enum Kill {
    Off,
    NotRunning,
    Blocking,
    DirectDns,
    NoExit,
    Ready,
    /// Also everything that is new in `protection`.
    Unknown,
}

fn kill(account: &Account) -> Kill {
    match protection::kill_switch(account, true).first().map(|(id, _)| *id) {
        None => Kill::Off,
        Some("protection-kill-not-running") => Kill::NotRunning,
        Some("protection-kill-blocking") => Kill::Blocking,
        Some("protection-kill-direct-dns") => Kill::DirectDns,
        Some("protection-kill-no-exit") => Kill::NoExit,
        Some("protection-kill-ready") => Kill::Ready,
        Some(_) => Kill::Unknown,
    }
}

fn exit_name(account: &Account) -> &str {
    match exit_nodes::selected(account) {
        Selected::None => "",
        Selected::Missing(id) => id,
        Selected::Available(n) | Selected::Offline(n) | Selected::NotOffered(n) => {
            nodes::short_name(n, nodes::domain(account))
        }
    }
}

/// Whether the account has tiles in its block. Otherwise its state is enough.
pub fn has_tiles(account: &Account) -> bool {
    account.process == Process::Running && matches!(account.state.as_str(), "Running" | "Stopped" | "Starting")
}

pub fn title(i18n: &I18n, kind: Kind) -> String {
    i18n.t(&format!("home-tile-{}", kind.id()))
}

/// For the list of what can be added.
pub fn about(i18n: &I18n, kind: Kind) -> String {
    i18n.t(&format!("home-about-{}", kind.id()))
}

pub fn icon(kind: Kind) -> Icon {
    match kind {
        Kind::Status => Icon::User,
        Kind::Exit => Icon::Exit,
        Kind::Devices => Icon::Devices,
        Kind::Files => Icon::File,
        Kind::Proxy => Icon::Plug,
        Kind::Kill => Icon::Shield,
        Kind::Send => Icon::Send,
        Kind::Check => Icon::Check,
        Kind::SystemProxy | Kind::Settings => Icon::Settings,
        Kind::Accounts => Icon::User,
        Kind::Diagnostics => Icon::Diagnostics,
        Kind::Apps => Icon::Apps,
        Kind::Add => Icon::Plus,
        _ => pages::icon(kind).unwrap_or(Icon::Next),
    }
}

/// Everything that the home page is made from.
#[derive(Clone, Copy)]
pub struct Home<'a> {
    pub view: &'a View,
    pub i18n: &'a I18n,
    pub system_proxy: &'a SystemProxy,
}

impl<'a> Home<'a> {
    pub fn accounts(&self) -> &'a [Account] {
        &self.view.snapshot.accounts
    }

    pub fn account(&self, id: &str) -> Option<&'a Account> {
        self.accounts().iter().find(|account| account.id == id)
    }

    pub fn is_current(&self) -> bool {
        self.view.link == Link::Connected
    }

    fn t(&self, id: &str) -> String {
        self.i18n.t(id)
    }

    /// With one value, whose name is "name".
    fn named(&self, id: &str, name: &str) -> String {
        self.i18n.tf(id, &[("name", name.into())])
    }

    fn count(&self, id: &str, count: usize) -> String {
        self.i18n.tf(id, &[("count", count.into())])
    }

    /// The state in the words of the other pages. `short` is for one line: a
    /// long text has a shorter one here.
    fn state_text(&self, account: &Account, short: bool) -> (Tone, String) {
        let status = accounts::status(account.process, &account.state);
        let (id, tone) = match control::state_text(account) {
            Some(id) => (id, Tone::Bad),
            None => (status.text, tone(status.tone)),
        };
        let ours = id.replacen("accounts-", "home-", 1);
        let id = if short && self.i18n.has(&ours) { ours.as_str() } else { id };
        (tone, self.i18n.tf(id, &[("state", account.state.as_str().into())]))
    }

    fn last_state(&self, account: &Account) -> (Tone, String) {
        self.state_text(account, true)
    }

    /// The state of an account, with its mark.
    pub fn state(&self, account: &Account) -> (Tone, String) {
        if !self.is_current() {
            (Tone::Unknown, self.t("home-unknown"))
        } else if is_connected(account) && kill(account) == Kill::Blocking {
            (Tone::Warn, self.t("home-connected-blocked"))
        } else {
            self.last_state(account)
        }
    }

    /// The same for the power button, which [`Home::state`] has the words for.
    pub fn power(&self, account: &Account) -> Power {
        if !self.is_current() {
            return Power::Unknown;
        }
        if control::state_text(account).is_some() {
            return Power::Error; // it waits for a control server that cannot be reached
        }
        match (account.process, account.state.as_str()) {
            (Process::Stopped, _) | (Process::Running, "Stopped") => Power::Off,
            (Process::Starting, _) | (Process::Running, "" | "NoState" | "Starting") => Power::Connecting,
            (Process::Waiting | Process::Failed, _) | (Process::Running, "InUseOtherUser") => Power::Error,
            (Process::Running, "NeedsLogin" | "NeedsMachineAuth") => Power::NeedsLogin,
            (Process::Running, "Running") if kill(account) == Kill::Blocking => Power::Blocked,
            (Process::Running, "Running") => Power::Connected,
            (Process::Running, _) => Power::Unknown,
        }
    }

    /// Under the state: who it is, or what it was without the layer.
    pub fn who(&self, account: &Account) -> String {
        if !self.is_current() {
            let (_, state) = self.last_state(account);
            return self.i18n.tf("accounts-last-known", &[("state", state.into())]);
        }
        let ip = account.node.as_ref().filter(|_| is_connected(account)).and_then(|node| node.ips.first());
        let parts = [Some(&account.user).filter(|user| !user.is_empty()), ip];
        parts.into_iter().flatten().map(String::as_str).collect::<Vec<_>>().join(" · ")
    }

    /// Only for an account whose devices are known, and otherwise empty.
    pub fn exit_line(&self, account: &Account) -> String {
        if nodes::not_ready(account).is_some() {
            return String::new();
        }
        let id = match exit_nodes::selected(account) {
            Selected::None => "home-exit-line-none",
            Selected::Available(_) => "home-exit-line",
            _ => "home-exit-line-gone",
        };
        self.named(id, exit_name(account))
    }

    /// What the user most likely wants now. Stopping is in the menu instead.
    pub fn main_button(&self, account: &Account) -> Option<Button> {
        let actions = accounts::status(account.process, &account.state).actions;
        let action = *actions.iter().find(|action| **action != Action::Stop).filter(|_| self.is_current())?;
        let (text, icon, command) = match action {
            // The page has everything for it, such as the link.
            Action::Login => {
                let command = Command::Open { page: Page::Accounts, account: Some(account.id.clone()) };
                (self.t("home-login"), Icon::User, command)
            }
            action => {
                let text = self.t(accounts::button(action, &account.id).1);
                (text, Icon::Power, Command::Do(action, account.id.clone()))
            }
        };
        let name = self.i18n.tf("home-for", &[("what", text.clone().into()), ("name", account.name.as_str().into())]);
        Some(Button { icon, text, name, primary: action != Action::Disconnect, command })
    }

    pub fn can_stop(&self, account: &Account) -> bool {
        self.is_current() && accounts::status(account.process, &account.state).actions.contains(&Action::Stop)
    }

    /// `account` is the one of a tile that is about one. A tile never takes
    /// another one instead.
    pub fn content(&self, kind: Kind, account: Option<&Account>) -> Option<Content> {
        if !kind.of_account() {
            return Some(self.page_tile(kind, None).unwrap_or_else(|| self.shared(kind)));
        }
        let account = account?;
        let page = self.page_tile(kind, Some(account));
        let mut content = page.unwrap_or_else(|| self.now(kind, account));
        if !self.is_current() && !pages::has_no_state(kind) {
            content.reason.clear(); // it may be old
            content.extra = Extra::None;
            match kind {
                Kind::Status => (content.tone, content.value) = self.state(account),
                // The address is a setting. Only whether it works is not known.
                Kind::Proxy => content.tone = Tone::Unknown,
                _ => {
                    let was = if content.tone == Tone::Unknown || kind == Kind::Send {
                        String::new() // that was not known before either, or is no state
                    } else {
                        self.named("home-was", &content.value)
                    };
                    (content.tone, content.value, content.detail) = (Tone::Unknown, self.t("home-unknown"), was);
                }
            }
            match kind {
                Kind::Status => content.detail = self.who(account),
                Kind::Proxy => content.detail = self.t("home-proxy-unknown"),
                _ => {}
            }
        }
        Some(content)
    }

    /// As if the snapshot were current.
    fn now(&self, kind: Kind, a: &Account) -> Content {
        let open = |page| Command::Open { page, account: Some(a.id.clone()) };
        let content = |(tone, value, detail), page| {
            let (reason, side, extra) = (String::new(), None, Extra::None);
            Content { tone, value, detail, reason, side, extra, open: open(page) }
        };
        match kind {
            Kind::Status => {
                let (tone, value) = self.state(a);
                let detail = if is_connected(a) { self.exit_line(a) } else { self.see_why(&a.problem) };
                let reason = crate::reasons::all(self.i18n, &a.problem_code, &a.problem);
                let side = self.main_button(a);
                Content { reason, side, ..content((tone, value, detail), Page::Accounts) }
            }
            Kind::Exit => {
                let side = self.exit_menu(a);
                Content { side, extra: self.exit_place(a), ..content(self.exit(a), Page::ExitNodes) }
            }
            Kind::Devices => Content { extra: self.peers(a, None), ..content(self.devices(a), Page::Devices) },
            Kind::Files => {
                let reason = a.taildrop.as_ref().map_or(String::new(), |taildrop| {
                    crate::reasons::all(self.i18n, &taildrop.problem_code, &taildrop.problem)
                });
                Content { reason, extra: self.files_extra(a), ..content(self.files(a), Page::Files) }
            }
            Kind::Proxy => {
                let copy = Button {
                    icon: Icon::Copy,
                    text: self.t("accounts-copy"),
                    name: self.named("home-copy-proxy", &a.name),
                    primary: false,
                    command: Command::Copy(a.socks_addr.clone()),
                };
                let side = (!a.socks_addr.is_empty()).then_some(copy);
                let http = Line {
                    text: self.named("home-info-http", &a.http_addr),
                    copy: a.http_addr.clone(),
                    key: "http".into(),
                    ..Line::default()
                };
                let extra = if a.http_addr.is_empty() { Extra::None } else { Extra::Lines(vec![http]) };
                Content { side, extra, ..content(self.proxy(a), Page::Apps) }
            }
            Kind::Kill => {
                let find = Command::FindSetting { title: "protection-kill-switch", account: a.id.clone() };
                Content { open: find, ..content(self.kill_switch(a), Page::Settings) }
            }
            Kind::Send if is_connected(a) => {
                let texts = (Tone::Plain, self.t("home-send-choose"), self.t("home-send-drop"));
                content(texts, Page::Files)
            }
            Kind::Send => content((Tone::Plain, self.t("home-send-not-now"), self.last_state(a).1), Page::Files),
            _ => content((Tone::Plain, self.t("home-open"), self.t("home-check-hint")), Page::Apps),
        }
    }

    /// Instead of a reason that has no translation, see [`Content::reason`].
    fn see_why(&self, reason: &str) -> String {
        if reason.is_empty() { String::new() } else { self.t("home-see-why") }
    }

    /// The account's devices are not known. This says nothing about what it
    /// has, for example that it has no exit node.
    fn no_data(&self, a: &Account) -> (Tone, String, String) {
        (Tone::Unknown, self.t("home-no-data"), self.last_state(a).1)
    }

    fn exit(&self, a: &Account) -> (Tone, String, String) {
        if nodes::not_ready(a).is_some() {
            return self.no_data(a);
        }
        let kill = kill(a);
        let (tone, safety) = match kill {
            Kill::Off => (Tone::Plain, "home-exit-no-kill"),
            Kill::Ready => (Tone::Plain, "home-exit-kill"),
            Kill::Blocking => (Tone::Warn, "home-exit-blocked"),
            Kill::DirectDns => (Tone::Warn, "home-kill-dns"),
            Kill::NoExit | Kill::NotRunning | Kill::Unknown => (Tone::Unknown, "home-exit-kill-unknown"),
        };
        match (exit_nodes::selected(a), kill) {
            (Selected::None, Kill::Off) => (Tone::Plain, self.t("home-exit-none"), self.t("home-exit-direct")),
            (Selected::None, _) => (Tone::Warn, self.t("home-exit-none"), self.t("home-kill-direct")),
            (Selected::Available(_), _) => (tone, exit_name(a).to_owned(), self.t(safety)),
            (_, kill) => {
                let safety = if kill == Kill::Off { "home-exit-may-be-direct" } else { safety };
                (Tone::Warn, self.named("home-exit-gone", exit_name(a)), self.t(safety))
            }
        }
    }

    fn devices(&self, a: &Account) -> (Tone, String, String) {
        if nodes::not_ready(a).is_some() {
            return self.no_data(a);
        }
        let online = a.peers.iter().filter(|peer| peer.online).count();
        let counts = [("online", online.into()), ("all", a.peers.len().into())];
        (Tone::Plain, self.i18n.tf("home-devices-online", &counts), self.t("home-devices-others"))
    }

    fn files(&self, a: &Account) -> (Tone, String, String) {
        let Some(taildrop) = &a.taildrop else {
            return (Tone::Unknown, self.t("home-unknown"), self.t("home-files-old"));
        };
        let Taildrop { problem, waiting, incoming, received, sends, .. } = taildrop;
        let with = |state: SendState| sends.iter().filter(move |send| send.state == state);
        if *waiting > 0 || !problem.is_empty() {
            return (Tone::Warn, self.t("home-files-waiting"), self.see_why(problem));
        }
        if let Some(send) = with(SendState::Sending).next() {
            let value = match files::fraction(send.sent, send.size) {
                Some(part) => self.count("home-files-sending", (part * 100.0).round() as usize),
                None => self.t("home-files-sending-some"),
            };
            let to = [("file", send.name.as_str().into()), ("name", send.node_name.as_str().into())];
            return (Tone::Busy, value, self.i18n.tf("home-files-to", &to));
        }
        if let Some(file) = incoming.first() {
            return (Tone::Busy, self.t("home-files-receiving"), file.name.clone());
        }
        let (queued, failed) = (with(SendState::Queued).count(), with(SendState::Failed).count());
        if queued > 0 {
            (Tone::Busy, self.count("home-files-queued", queued), String::new())
        } else if failed > 0 {
            (Tone::Warn, self.count("home-files-failed", failed), String::new())
        } else if with(SendState::Unknown).next().is_some() {
            (Tone::Unknown, self.t("home-unknown"), String::new())
        } else {
            let last = received.iter().find(|file| file.error.is_empty());
            let detail = last.map(|file| self.named("home-files-last", &file.name));
            (Tone::Plain, self.t("home-files-none"), detail.unwrap_or_default())
        }
    }

    fn proxy(&self, a: &Account) -> (Tone, String, String) {
        let port = a.http_addr.rsplit(':').next().unwrap_or_default();
        let socks_port = a.socks_addr.rsplit(':').next().unwrap_or_default();
        let ports = if a.http_addr.is_empty() {
            self.named("home-proxy-socks", socks_port) // the HTTP proxy is off
        } else {
            self.named("home-proxy-ports", port)
        };
        let (tone, detail) = match (a.process, a.state.as_str()) {
            (Process::Running, "Running") => (Tone::Plain, ports),
            (Process::Running, "") => (Tone::Unknown, self.t("home-proxy-unknown")),
            (Process::Running, _) => (Tone::Plain, self.t("home-proxy-no-tailnet")),
            (Process::Stopped | Process::Waiting, _) => (Tone::Idle, self.t("home-proxy-off")),
            // It may still run after a failed stop.
            (Process::Starting | Process::Failed, _) => (Tone::Unknown, self.t("home-proxy-unknown")),
        };
        let value = if a.socks_addr.is_empty() { self.t("home-unknown") } else { a.socks_addr.clone() };
        (tone, value, detail)
    }

    fn kill_switch(&self, a: &Account) -> (Tone, String, String) {
        let (tone, value, detail) = match kill(a) {
            Kill::Off => (Tone::Plain, "home-kill-off", "home-kill-off-hint"),
            Kill::NotRunning => (Tone::Warn, "home-kill-on", "home-kill-not-running"),
            Kill::Blocking => (Tone::Warn, "home-kill-blocking", "home-kill-why"),
            Kill::DirectDns => (Tone::Warn, "home-kill-on", "home-kill-dns"),
            Kill::NoExit => (Tone::Warn, "home-kill-no-exit", "home-kill-direct"),
            Kill::Ready => (Tone::Plain, "home-kill-on", "home-kill-ready"),
            Kill::Unknown => (Tone::Unknown, "home-kill-on", "home-kill-unknown"),
        };
        (tone, self.t(value), self.t(detail))
    }

    /// A tile that is about no account, or about all of them.
    fn shared(&self, kind: Kind) -> Content {
        let simple = |value: &str, hint: &str| (Tone::Plain, self.t(value), self.t(hint));
        let mut account = None;
        let ((tone, value, detail), page) = match kind {
            Kind::SystemProxy => {
                if let SystemProxy::On(id, _) = self.system_proxy {
                    account = self.account(id).map(|a| a.id.clone());
                }
                (self.system_proxy(), Page::Apps)
            }
            Kind::Accounts => (self.all_accounts(), Page::Accounts),
            Kind::Diagnostics => (self.diagnostics(), Page::Diagnostics),
            Kind::Apps => (simple("home-apps", "home-apps-hint"), Page::Apps),
            Kind::Add => (simple("home-add", "home-add-hint"), Page::Accounts),
            _ => (simple("home-open", "home-settings-hint"), Page::Settings),
        };
        let open = if kind == Kind::Add { Command::AddAccount } else { Command::Open { page, account } };
        let (reason, side, extra) = (String::new(), None, Extra::None);
        Content { tone, value, detail, reason, side, extra, open }
    }

    fn system_proxy(&self) -> (Tone, String, String) {
        let (id, address) = match self.system_proxy {
            SystemProxy::NotHere => {
                return (Tone::Plain, self.t("home-system-not-here"), self.t("home-system-folder"));
            }
            SystemProxy::Unknown => return (Tone::Unknown, self.t("home-unknown"), self.t("home-system-unreadable")),
            SystemProxy::Off => return (Tone::Plain, self.t("home-system-off"), String::new()),
            SystemProxy::On(id, address) => (id, address),
        };
        let account = self.account(id);
        let moved = |a: &Account| a.http_addr.parse::<SocketAddr>().ok() != Some(*address);
        let (tone, detail) = match account {
            _ if !self.is_current() => (Tone::Unknown, "home-system-account-unknown"),
            Some(a) if !is_connected(a) => (Tone::Warn, "home-system-not-connected"),
            Some(a) if moved(a) => (Tone::Warn, "home-system-moved"),
            Some(_) => (Tone::Plain, "home-system-look"),
            None => (Tone::Warn, "home-system-no-account"),
        };
        (tone, self.named("home-system-on", account.map_or(id, |a| &a.name)), self.t(detail))
    }

    fn all_accounts(&self) -> (Tone, String, String) {
        let accounts = self.accounts();
        let connected = accounts.iter().filter(|a| is_connected(a)).count();
        let counts = [("connected", connected.into()), ("all", accounts.len().into())];
        let text = self.i18n.tf("home-accounts", &counts);
        match self.is_current() {
            true if accounts.is_empty() => (Tone::Plain, self.t("home-accounts-none"), String::new()),
            true => (Tone::Plain, text, String::new()),
            false if accounts.is_empty() => (Tone::Unknown, self.t("home-unknown"), String::new()),
            false => (Tone::Unknown, self.t("home-unknown"), self.named("home-was", &text)),
        }
    }

    fn diagnostics(&self) -> (Tone, String, String) {
        if !self.is_current() {
            return (Tone::Unknown, self.t("home-unknown"), String::new());
        }
        let affected: Vec<&str> =
            self.accounts().iter().filter(|a| self.needs_attention(a)).map(|a| a.name.as_str()).collect();
        if let Some(first) = self.accounts().iter().filter(|a| self.needs_attention(a)).find_map(|a| self.alert(a)) {
            let worst = first.worst();
            let line = format!("{} · {}", first.account.name, without_stop(&worst.title));
            let more = affected.len().saturating_sub(1);
            let detail = if more > 0 {
                self.i18n.tf("home-info-and-more", &[("name", line.into()), ("count", more.into())])
            } else {
                line
            };
            (Tone::Warn, self.t("home-diagnostics-look"), detail)
        } else if self.accounts().iter().any(|a| a.process == Process::Running) {
            (Tone::Plain, self.t("home-diagnostics-none"), self.t("home-diagnostics-running"))
        } else {
            (Tone::Plain, self.t("home-open"), self.t("home-diagnostics-no-account"))
        }
    }
}

#[cfg(test)]
mod tests {
    use std::slice::from_ref;

    use tailsocks_backend::protocol::{ControlProblem, IncomingFile, KillSwitch, ReceivedFile, Send};

    use super::testing::{LOST, account, in_state, protected, states, texts, tile, with};
    use super::*;

    #[test]
    fn both_languages_have_every_text() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for kind in Kind::ALL {
                assert!(i18n.has(&format!("home-tile-{}", kind.id())), "{language} {kind:?}");
                assert!(i18n.has(&format!("home-about-{}", kind.id())), "{language} {kind:?}");
                assert!(!title(&i18n, kind).is_empty() && !about(&i18n, kind).is_empty());
                icon(kind);
            }
        }
    }

    /// Every tile has a text in every state, and drawing shows no ID. A missing
    /// text panics in the tests.
    #[test]
    fn every_tile_says_something_in_every_state() {
        let proxy = SystemProxy::On("a1".into(), "127.0.0.1:1056".parse().unwrap());
        let links = LOST.into_iter().chain([Link::Connected]);
        for (link, account) in links.flat_map(|link| states().into_iter().map(move |a| (link.clone(), a))) {
            with(link, from_ref(&account), &proxy, |home| {
                for kind in Kind::ALL {
                    let content = home.content(kind, Some(&account)).unwrap();
                    assert!(!content.value.is_empty() && !content.value.starts_with("home-"), "{kind:?}");
                    assert_eq!(home.content(kind, None).is_none(), kind.of_account(), "it never takes another one");
                }
                home.warnings(&account);
                home.exit_line(&account);
                assert!(!home.state(&account).1.is_empty());
            });
        }
    }

    #[test]
    fn without_the_layer_everything_is_unknown_and_nothing_is_off() {
        for (link, account) in LOST.into_iter().flat_map(|link| states().into_iter().map(move |a| (link.clone(), a))) {
            with(link, from_ref(&account), &SystemProxy::Off, |home| {
                let says = |kind: &Kind| kind.of_account() && !pages::has_no_state(*kind);
                for kind in Kind::ALL.into_iter().filter(says) {
                    let content = home.content(kind, Some(&account)).unwrap();
                    assert_eq!(content.tone, Tone::Unknown, "{kind:?} {:?}", account.state);
                    if kind != Kind::Proxy {
                        assert_eq!(content.value, "Unknown", "{kind:?}");
                    }
                    let copies = matches!(&content.side, Some(Button { command: Command::Copy(_), .. }));
                    assert!(content.side.is_none() || copies, "{kind:?} needs the layer");
                }
                for kind in [Kind::Accounts, Kind::Diagnostics] {
                    assert_eq!(home.content(kind, None).unwrap().tone, Tone::Unknown);
                }
                assert_eq!(home.state(&account), (Tone::Unknown, "Unknown".into()));
                assert!(home.who(&account).starts_with("Last known state: "));
                assert!(home.main_button(&account).is_none() && !home.can_stop(&account));
                assert!(home.warnings(&account).is_empty());
            });
        }
        let was = |kind, account: &Account| tile(Link::Connecting, kind, account).detail;
        assert_eq!(was(Kind::Exit, &account()), "It was: berlin");
        assert_eq!(was(Kind::Devices, &account()), "It was: 1 of 2 online");
        assert_eq!(was(Kind::Exit, &in_state(Process::Stopped, "")), "", "it was not known");
        assert_eq!(tile(Link::Connecting, Kind::Proxy, &account()).value, "127.0.0.1:1055");
    }

    /// Devices and exit nodes of a stopped account are not known, so it is not
    /// said that there are none.
    #[test]
    fn an_account_without_data_has_no_data_and_not_nothing() {
        for account in states().iter().filter(|a| nodes::not_ready(a).is_some()) {
            for kind in [Kind::Exit, Kind::Devices] {
                let (tone, value, detail) = texts(kind, account);
                assert_eq!((tone, value.as_str()), (Tone::Unknown, "No data"), "{kind:?} {:?}", account.state);
                assert!(!detail.is_empty());
            }
        }
    }

    #[test]
    fn the_exit_node_says_what_protects_it() {
        let exit = |account: &Account| texts(Kind::Exit, account);
        let same = |got: (Tone, String, String), tone, value: &str, detail: &str| {
            assert_eq!(got, (tone, value.to_owned(), detail.to_owned()));
        };
        let none = |a: Account| Account { exit_node: String::new(), ..a };
        let off = |mut a: Account| {
            a.peers[0].online = false;
            a
        };
        let (ready, blocking) = (KillSwitch::default(), KillSwitch { blocking: true, direct_dns: false });
        let warn = Tone::Warn;
        same(exit(&account()), Tone::Plain, "berlin", "Without the kill switch");
        same(exit(&protected(ready)), Tone::Plain, "berlin", "The kill switch is on");
        same(exit(&protected(blocking)), warn, "berlin", "The kill switch is blocking");
        same(exit(&none(account())), Tone::Plain, "Not selected", "Websites are opened directly");
        same(exit(&none(protected(ready))), warn, "Not selected", "Connections may go out directly");
        same(exit(&off(account())), warn, "berlin is not available", "Connections may go out directly");
        same(exit(&off(protected(blocking))), warn, "berlin is not available", "The kill switch is blocking");
        let unknown = Account { kill_switch: None, ..protected(ready) };
        assert_eq!(exit(&unknown).0, Tone::Unknown);
        let missing = Account { exit_node: "n9".into(), ..account() };
        assert_eq!(exit(&missing).1, "n9 is not available");
    }

    #[test]
    fn the_kill_switch_claims_no_more_than_is_known() {
        let shown = |account: &Account| {
            let (tone, value, _) = texts(Kind::Kill, account);
            (tone, value)
        };
        let state = |blocking, direct_dns| protected(KillSwitch { blocking, direct_dns });
        assert_eq!(shown(&account()), (Tone::Plain, "Off".into()));
        assert_eq!(shown(&state(false, false)), (Tone::Plain, "On".into()));
        assert_eq!(shown(&state(true, false)), (Tone::Warn, "Blocking".into()));
        assert_eq!(shown(&state(true, true)), (Tone::Warn, "Blocking".into()));
        assert_eq!(shown(&state(false, true)), (Tone::Warn, "On".into()));
        let no_exit = Account { exit_node: String::new(), ..state(false, false) };
        assert_eq!(shown(&no_exit), (Tone::Warn, "No exit node".into()));
        assert_eq!(shown(&Account { kill_switch: None, ..state(false, false) }), (Tone::Unknown, "On".into()));
        let stopped = Account { process: Process::Stopped, ..state(false, false) };
        assert_eq!(shown(&stopped), (Tone::Warn, "On".into()));
        let open = tile(Link::Connected, Kind::Kill, &account()).open;
        assert_eq!(open, Command::FindSetting { title: "protection-kill-switch", account: "a1".into() });
    }

    fn open_files() -> Command {
        Command::Open { page: Page::Files, account: Some("a1".into()) }
    }

    #[test]
    fn files_show_what_goes_on_first() {
        let files = |taildrop: Taildrop| {
            let (tone, value, detail) = texts(Kind::Files, &Account { taildrop: Some(taildrop), ..account() });
            (tone, format!("{value} | {detail}"))
        };
        let send = |state| Send {
            name: "a.txt".into(),
            node_name: "phone".into(),
            size: 200,
            sent: 68,
            state,
            ..Send::default()
        };
        let received = ReceivedFile { name: "b.txt".into(), ..ReceivedFile::default() };
        let mut all = Taildrop {
            waiting: 2,
            problem: "the disk is full".into(),
            sends: vec![send(SendState::Failed), send(SendState::Sending), send(SendState::Queued)],
            incoming: vec![IncomingFile { name: "c.txt".into(), ..IncomingFile::default() }],
            received: vec![ReceivedFile { error: "it stopped".into(), ..received.clone() }, received],
            ..Taildrop::default()
        };
        assert_eq!(files(all.clone()), (Tone::Warn, "Received files wait | Click to see why".into()));
        let content = tile(Link::Connected, Kind::Files, &Account { taildrop: Some(all.clone()), ..account() });
        assert_eq!((content.reason.as_str(), &content.open), ("the disk is full", &open_files()));
        all.problem.clear();
        assert_eq!(files(all.clone()), (Tone::Warn, "Received files wait | ".into()), "there is nothing to see");
        (all.waiting, all.problem) = (0, String::new());
        assert_eq!(files(all.clone()), (Tone::Busy, "Sending: 34% | a.txt to phone".into()));
        all.sends.remove(1);
        assert_eq!(files(all.clone()), (Tone::Busy, "Receiving | c.txt".into()));
        all.incoming.clear();
        assert_eq!(files(all.clone()).0, Tone::Busy);
        all.sends.remove(1);
        assert_eq!(files(all.clone()).0, Tone::Warn);
        all.sends = vec![send(SendState::Unknown)];
        assert_eq!(files(all.clone()).0, Tone::Unknown);
        all.sends = vec![send(SendState::Done)];
        assert_eq!(files(all), (Tone::Plain, "No transfers | Last received: b.txt".into()));
        assert_eq!(texts(Kind::Files, &Account { taildrop: None, ..account() }).0, Tone::Unknown);
    }

    #[test]
    fn the_proxy_says_whether_it_works() {
        let proxy = |process, state| {
            let (tone, value, detail) = texts(Kind::Proxy, &in_state(process, state));
            assert_eq!(value, "127.0.0.1:1055");
            (tone, detail)
        };
        // The port stays on the row of its name.
        assert_eq!(proxy(Process::Running, "Running"), (Tone::Plain, "SOCKS5, HTTP:\u{a0}1056".into()));
        for language in ["en", "ru"] {
            let text = I18n::new(Some(language)).tf("home-proxy-ports", &[("name", "1056".into())]);
            assert!(text.ends_with("HTTP:\u{a0}1056"), "{text}");
        }
        assert_eq!(proxy(Process::Stopped, "Running").0, Tone::Idle);
        assert_eq!(proxy(Process::Failed, "").0, Tone::Unknown, "it may still run");
        assert_eq!(proxy(Process::Starting, "").0, Tone::Unknown);
        let content = tile(Link::Connected, Kind::Proxy, &account());
        assert_eq!(content.side.map(|side| side.command), Some(Command::Copy("127.0.0.1:1055".into())));
    }

    #[test]
    fn the_system_proxy_is_named_after_its_account() {
        let address: SocketAddr = "127.0.0.1:1056".parse().unwrap();
        let on = |id: &str| SystemProxy::On(id.into(), address);
        let shown = |link, account: Account, proxy| {
            let content = with(link, &[account], &proxy, |home| home.content(Kind::SystemProxy, None).unwrap());
            let Command::Open { account, page: Page::Apps } = content.open else { panic!("another command") };
            (content.tone, content.value, account)
        };
        let home = || "TailSocks turned it on for “Home”".to_owned();
        let id = Some("a1".to_owned());
        assert_eq!(shown(Link::Connected, account(), on("a1")), (Tone::Plain, home(), id.clone()));
        assert_eq!(shown(Link::Connecting, account(), on("a1")), (Tone::Unknown, home(), id.clone()));
        let stopped = in_state(Process::Stopped, "");
        assert_eq!(shown(Link::Connected, stopped, on("a1")), (Tone::Warn, home(), id.clone()));
        let moved = Account { http_addr: "127.0.0.1:9".into(), ..account() };
        assert_eq!(shown(Link::Connected, moved, on("a1")), (Tone::Warn, home(), id));
        let (tone, value, gone) = shown(Link::Connected, account(), on("gone"));
        assert!(tone == Tone::Warn && value.contains("gone") && gone.is_none());
        assert_eq!(shown(Link::Connected, account(), SystemProxy::Unknown).0, Tone::Unknown);
        assert_eq!(shown(Link::Connected, account(), SystemProxy::Off).0, Tone::Plain);
        assert_eq!(SystemProxy::of(&Apps::pretended()), SystemProxy::Off);
        assert_eq!(SystemProxy::of(&Apps { system_proxy: None, ..Apps::pretended() }), SystemProxy::NotHere);
    }

    #[test]
    fn the_main_button_never_stops_an_account() {
        for account in states() {
            with(Link::Connected, &[], &SystemProxy::Off, |home| {
                let button = home.main_button(&account);
                assert!(!matches!(&button, Some(Button { command: Command::Do(Action::Stop, _), .. })));
                let actions = accounts::status(account.process, &account.state).actions;
                assert_eq!(home.can_stop(&account), actions.contains(&Action::Stop));
                assert!(button.is_none_or(|button| button.name.contains("Home")), "it says whose it is");
            });
        }
        let command = |account: &Account| {
            let button = with(Link::Connected, &[], &SystemProxy::Off, |home| home.main_button(account));
            button.map(|button| (button.command, button.primary))
        };
        let id = || "a1".to_owned();
        assert_eq!(command(&account()), Some((Command::Do(Action::Disconnect, id()), false)));
        let connect = Command::Do(Action::Connect, id());
        assert_eq!(command(&in_state(Process::Running, "Stopped")), Some((connect, true)));
        let login = Command::Open { page: Page::Accounts, account: Some(id()) };
        assert_eq!(command(&in_state(Process::Running, "NeedsLogin")), Some((login, true)));
        assert_eq!(command(&in_state(Process::Starting, "")), None);
    }

    /// They are next to other things, in one line.
    #[test]
    fn every_state_is_short_and_goes_on() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for account in states().iter().filter(|account| account.state != "New") {
                let view = View { link: Link::Connected, ..View::default() };
                let home = Home { view: &view, i18n: &i18n, system_proxy: &SystemProxy::Off };
                let state = home.state(account).1;
                assert!(state.chars().count() <= 40 && !state.ends_with('.'), "{state}");
                // The whole text is in the details.
                let full = home.state_text(account, false).1;
                let mut warnings = home.warnings(account).into_iter();
                if matches!(account.process, Process::Waiting | Process::Failed) {
                    assert!(warnings.any(|w| w.title == state && w.text == full), "{language}: {full}");
                }
            }
        }
        assert_eq!((without_stop("It failed."), without_stop("Wait…")), ("It failed", "Wait…"));
    }

    /// Only the app's own texts are on the tile.
    #[test]
    fn the_reason_is_not_on_the_tile_itself() {
        let account = Account { problem: "port 1059 is in use".into(), ..in_state(Process::Waiting, "") };
        let status = tile(Link::Connected, Kind::Status, &account);
        assert_eq!((status.detail.as_str(), status.reason.as_str()), ("Click to see why", "port 1059 is in use"));
        assert_eq!(status.open, Command::Open { page: Page::Accounts, account: Some("a1".into()) });
        let coded = Account { problem_code: "port".into(), ..account.clone() };
        let both = "A port of the account is in use or not allowed\nport 1059 is in use";
        assert_eq!(tile(Link::Connected, Kind::Status, &coded).reason, both);
        assert_eq!(tile(Link::Connecting, Kind::Status, &account).reason, "", "it may be old");
        assert_eq!(tile(Link::Connected, Kind::Status, &in_state(Process::Stopped, "")).detail, "");
    }

    #[test]
    fn the_power_button_says_what_the_layer_says() {
        let power = |link: Link, a: &Account| with(link, from_ref(a), &SystemProxy::Off, |home| home.power(a));
        for (process, state, expected) in [
            (Process::Stopped, "Running", Power::Off),
            (Process::Running, "Stopped", Power::Off),
            (Process::Starting, "Running", Power::Connecting),
            (Process::Running, "", Power::Connecting),
            (Process::Running, "NoState", Power::Connecting),
            (Process::Running, "Starting", Power::Connecting),
            (Process::Running, "Running", Power::Connected),
            (Process::Running, "NeedsLogin", Power::NeedsLogin),
            (Process::Running, "NeedsMachineAuth", Power::NeedsLogin),
            (Process::Running, "InUseOtherUser", Power::Error),
            (Process::Waiting, "Running", Power::Error),
            (Process::Failed, "Running", Power::Error),
            (Process::Running, "Something new", Power::Unknown),
        ] {
            assert_eq!(power(Link::Connected, &in_state(process, state)), expected, "{process:?} {state:?}");
        }
        let blocked = protected(KillSwitch { blocking: true, direct_dns: false });
        assert_eq!(power(Link::Connected, &blocked), Power::Blocked, "it is connected, but nothing gets through");
        assert_eq!(power(Link::Connected, &protected(KillSwitch::default())), Power::Connected);
        let guard = tailsocks_backend::diagnostics::Health { code: protection::GUARD.into(), ..Default::default() };
        let warned = Account { health: vec![guard.clone()], ..protected(KillSwitch::default()) };
        assert_eq!(power(Link::Connected, &warned), Power::Blocked, "one of the two is enough");
        let stopped = Account { process: Process::Stopped, ..warned };
        assert_eq!(power(Link::Connected, &stopped), Power::Off);
        let off = Account { health: vec![guard], ..account() };
        assert_eq!(power(Link::Connected, &off), Power::Connected, "without a kill switch nothing blocks");
        let control_problem = Some(ControlProblem::default());
        let waits = Account { control_problem: control_problem.clone(), ..in_state(Process::Running, "NeedsLogin") };
        assert_eq!(power(Link::Connected, &waits), Power::Error, "a login is not possible");
        let works = Account { control_problem, ..account() };
        assert_eq!(power(Link::Connected, &works), Power::Connected, "what is known goes on working");
        for (link, account) in LOST.into_iter().flat_map(|link| states().into_iter().map(move |a| (link.clone(), a))) {
            assert_eq!(power(link, &account), Power::Unknown, "{:?}, and not off", account.state);
        }
    }

    #[test]
    fn the_demo_has_every_kind_of_account() {
        let view = crate::demo::backend(false).view();
        let home = Home { view: &view, i18n: &I18n::new(Some("ru")), system_proxy: &SystemProxy::Off };
        for account in home.accounts() {
            for kind in Kind::ALL {
                assert!(home.content(kind, Some(account)).is_some());
            }
            assert!(home.warnings(account).iter().all(|warning| !warning.title.is_empty()));
        }
        let with_tiles = home.accounts().iter().filter(|account| has_tiles(account)).count();
        assert_eq!((home.accounts().len(), with_tiles), (4, 1));
    }
}
