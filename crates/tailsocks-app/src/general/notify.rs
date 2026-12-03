//! Which notifications there are. [`Watch`] looks at one view after another
//! and says what has changed for the worse, or is good again. It sends
//! nothing itself, see `sender.rs`.
//!
//! There is nothing about the first state, at the start and after every new
//! connection to the layer, nor about what the user has just done in this
//! app. A state has to last, and there is one notification for each time.
//!
//! The lock screen shows them, so they have only the name that the user gave
//! the account, see [`public_name`].

use std::collections::{BTreeMap, BTreeSet, HashMap};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use tailsocks_backend::protocol::ProxyAuthAction;
use tailsocks_backend::{Account, Backend, Build, Call, Link, Process, Reply, View};

use super::store::Notifications;
use super::transfers::{Ended, Transfers};
use crate::i18n::I18n;
use crate::screens::protection;
use crate::ui::Page;

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub enum Kind {
    Login,
    KeyExpiry,
    Stopped,
    ExitNode,
    KillSwitch,
    Files,
    Admin,
    /// A paired device has changed something, or its change was undone.
    ManagedChange,
    /// Anything else about managing this computer. It only follows the switch
    /// for all.
    Managed,
    /// An AI agent waits for an answer. The same.
    Agent,
}

impl Kind {
    /// Those with a switch of their own. All of them really come, so that no
    /// switch does nothing.
    pub const USED: &[Kind] = &[
        Kind::Login,
        Kind::KeyExpiry,
        Kind::Stopped,
        Kind::ExitNode,
        Kind::KillSwitch,
        Kind::Files,
        Kind::Admin,
        Kind::ManagedChange,
    ];

    pub fn setting(self, all: &mut Notifications) -> &mut bool {
        match self {
            Kind::Login => &mut all.login,
            Kind::KeyExpiry => &mut all.key_expiry,
            Kind::Stopped => &mut all.stopped,
            Kind::ExitNode => &mut all.exit_node,
            Kind::KillSwitch => &mut all.kill_switch,
            Kind::Files => &mut all.files,
            Kind::Admin => &mut all.admin,
            Kind::ManagedChange => &mut all.managed_changes,
            Kind::Managed | Kind::Agent => &mut all.on,
        }
    }

    pub fn wanted(self, all: &Notifications) -> bool {
        all.on && *self.setting(&mut all.clone())
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum What {
    Login,
    KeyExpiresSoon,
    KeyExpired,
    Stopped,
    ExitNodeGone,
    /// The same, and the kill switch is off: programs may go out directly.
    ExitNodeGoneDirect,
    ExitNodeBack,
    KillSwitchBlocks,
    KillSwitchDone,
    Files(usize),
    Sent(Ended),
    /// Taildrive downloads.
    Loaded(Ended),
    /// So many things wait for a decision in an admin profile.
    Admin(i64),
    /// Something new about managing this computer. The app says what it is:
    /// the names of devices are not for the lock screen.
    Managed,
    /// A question of an AI agent. Only the app says what it is about.
    Agent,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Event {
    /// The account's ID, or that of an admin profile.
    pub account: String,
    /// `None` if it is better not shown.
    pub name: Option<String>,
    pub what: What,
}

impl Event {
    pub fn new(account: &Account, what: What) -> Event {
        Event { account: account.id.clone(), name: public_name(&account.name), what }
    }

    /// Where a click leads.
    pub fn page(&self) -> Page {
        match self.what {
            What::ExitNodeGone
            | What::ExitNodeGoneDirect
            | What::ExitNodeBack
            | What::KillSwitchBlocks
            | What::KillSwitchDone => Page::ExitNodes,
            What::Files(_) | What::Sent(_) | What::Loaded(_) => Page::Files,
            What::Agent => Page::Home,
            _ => Page::Accounts,
        }
    }

    /// The account that a click selects. An admin profile is none, and then
    /// the selected one stays.
    pub fn target(&self) -> &str {
        if matches!(self.what, What::Admin(_)) { "" } else { &self.account }
    }

    /// A new notification replaces the last one with the same key.
    pub fn key(&self) -> String {
        let kind = match self.what {
            What::Login | What::KeyExpiresSoon | What::KeyExpired => "login",
            What::Stopped => "stopped",
            // Both are about the exit node, and only the last one counts.
            What::ExitNodeGone
            | What::ExitNodeGoneDirect
            | What::ExitNodeBack
            | What::KillSwitchBlocks
            | What::KillSwitchDone => "exit-node",
            What::Files(_) => "files",
            What::Sent(_) => "sent",
            What::Loaded(_) => "loaded",
            What::Admin(_) => "admin",
            What::Managed => "managed",
            What::Agent => "agent",
        };
        format!("{}-{kind}", self.account)
    }

    pub fn title(&self) -> String {
        self.name.clone().unwrap_or_else(|| "TailSocks".into())
    }

    pub fn body(&self, i18n: &I18n) -> String {
        match self.what {
            What::Login => i18n.t("general-notify-login"),
            What::KeyExpiresSoon => i18n.t("general-notify-key-soon"),
            What::KeyExpired => i18n.t("general-notify-key-expired"),
            What::Stopped => i18n.t("general-notify-stopped"),
            What::ExitNodeGone => i18n.t("general-notify-exit-gone"),
            What::ExitNodeGoneDirect => i18n.t("general-notify-exit-gone-direct"),
            What::ExitNodeBack => i18n.t("general-notify-exit-back"),
            What::KillSwitchBlocks => i18n.t("general-notify-kill-switch-blocks"),
            What::KillSwitchDone => i18n.t("general-notify-kill-switch-done"),
            What::Files(count) => i18n.tf("general-notify-files", &[("count", count.into())]),
            What::Sent(ended) => ended.body(i18n, "sent"),
            What::Loaded(ended) => ended.body(i18n, "loaded"),
            What::Admin(count) => i18n.tf("general-notify-admin", &[("count", count.into())]),
            What::Managed => i18n.t("general-notify-managed"),
            What::Agent => i18n.t("agents-notify"),
        }
    }
}

/// The account's local name, in one short line. Not if it looks like an email
/// address or the name of a server or tailnet: the user may have used one.
fn public_name(name: &str) -> Option<String> {
    let domain = |word: &str| {
        let word = word.trim_matches(|c: char| !c.is_alphanumeric());
        word.rsplit_once('.').is_some_and(|(rest, last)| {
            !rest.is_empty() && last.chars().count() >= 2 && last.chars().all(char::is_alphabetic)
        })
    };
    let name: String = name.chars().map(|c| if c.is_control() { ' ' } else { c }).take(48).collect();
    let name = name.trim();
    (!name.is_empty() && !name.contains('@') && !name.split_whitespace().any(domain)).then(|| name.to_owned())
}

/// When the key of the account's own device expires, in seconds since 1970.
/// `None` is "never" or "not known".
fn key_expires(account: &Account) -> Option<u64> {
    u64::try_from(account.node.as_ref()?.key_expiry).ok().filter(|at| *at > 0)
}

#[derive(Clone, Copy, Debug, PartialEq)]
enum Level {
    Good,
    Bad,
    /// Says nothing, for example while it connects.
    Unknown,
    /// Not wanted any more, for example a stopped account. What comes next is
    /// a first state again.
    Off,
}

/// How long a state has to last.
#[derive(Clone, Copy)]
struct Delays {
    bad: Duration,
    good: Duration,
}

const fn delays(bad: u64, good: u64) -> Delays {
    Delays { bad: Duration::from_secs(bad), good: Duration::from_secs(good) }
}

const LOGIN: Delays = delays(10, 10);
/// A restart after a crash takes seconds. The layer also waits before it.
const STOPPED: Delays = delays(60, 30);
const EXIT_NODE: Delays = delays(60, 30);
/// A start without a route takes some seconds.
const KILL_SWITCH: Delays = delays(15, 30);

const DAY: u64 = 24 * 60 * 60;
const SOON: u64 = 7 * DAY;

/// One thing that is good or bad, without its short changes.
#[derive(Debug, Default)]
struct Condition {
    /// `None` before the first state.
    good: Option<bool>,
    /// Since when it is bad, apart from short good times.
    bad_since: Option<Instant>,
    /// Since when it is good without a break.
    good_since: Option<Instant>,
    /// The user was told that it is bad.
    told: bool,
}

#[derive(Debug, PartialEq)]
enum Change {
    Bad,
    Good,
}

impl Condition {
    /// `accepted` means that the user has just done something about it, so
    /// this state is no news.
    fn step(&mut self, level: Level, now: Instant, accepted: bool, delays: Delays) -> Option<Change> {
        let is_good = match level {
            Level::Off => {
                *self = Condition::default();
                return None;
            }
            Level::Unknown => {
                // It has not lasted. Also, due would be in the past, and the
                // app would look again and again without a pause.
                (self.bad_since, self.good_since) = (None, None);
                return None;
            }
            Level::Good => true,
            Level::Bad => false,
        };
        if self.good.is_none() || accepted {
            *self = Condition { good: Some(is_good), ..Condition::default() };
            return None;
        }
        if is_good {
            self.good_since.get_or_insert(now);
        }
        // Also when it is bad again and nobody has looked in between.
        let mut change = None;
        if self.good_since.is_some_and(|since| now.duration_since(since) >= delays.good) {
            self.bad_since = None;
            if self.good == Some(false) {
                self.good = Some(true);
                change = (is_good && self.told).then_some(Change::Good);
                self.told = false;
            }
        }
        if !is_good {
            self.good_since = None;
            let since = *self.bad_since.get_or_insert(now);
            if self.good == Some(true) && now.duration_since(since) >= delays.bad {
                self.good = Some(false);
                change = Some(Change::Bad);
            }
        }
        change
    }

    /// When the next step may have a change, if nothing else happens.
    fn due(&self, delays: Delays) -> Option<Instant> {
        match (self.good?, self.bad_since, self.good_since) {
            (true, Some(since), None) => Some(since + delays.bad),
            (false, _, Some(since)) => Some(since + delays.good),
            _ => None,
        }
    }
}

/// What the watch remembers about an account.
#[derive(Default)]
struct Watched {
    login: Condition,
    stopped: Condition,
    exit_node: Condition,
    kill_switch: Condition,
    /// The process and the selected exit node that `kill_switch` was last
    /// about.
    kill_switch_pid: u32,
    kill_switch_node: String,
    /// The selected one that `exit_node` is about.
    exit_node_id: String,
    /// When the key expires, and what is known about it: 0 to 2 for not soon,
    /// soon and expired.
    key: Option<(u64, u8)>,
    /// The user was told that the key has expired.
    told_expired: bool,
    /// The IDs of the saved files. `None` is not known yet.
    files: Option<BTreeSet<String>>,
    transfers: Transfers,
    /// The last event about managing this computer. `None` is not known yet.
    managed: Option<i64>,
}

/// The IDs of the files that are saved. Those that wait, or that were not
/// received, are not.
fn saved(account: &Account) -> Option<BTreeSet<String>> {
    let received = &account.taildrop.as_ref()?.received;
    Some(received.iter().filter(|f| f.error.is_empty() && !f.path.is_empty()).map(|f| f.id.clone()).collect())
}

pub struct Watch {
    accounts: BTreeMap<String, Watched>,
    /// The news of each admin profile that were already there.
    admin: BTreeMap<String, i64>,
    /// The IDs of the questions of agents that were already there.
    agents: BTreeSet<String>,
    key_expires: fn(&Account) -> Option<u64>,
}

impl Default for Watch {
    fn default() -> Watch {
        Watch { accounts: BTreeMap::new(), admin: BTreeMap::new(), agents: BTreeSet::new(), key_expires }
    }
}

impl Watch {
    /// Takes the new view. `unix` is the time in seconds since 1970.
    /// `accepted` says whether the user has just done something in this app
    /// that can cause changes of this kind.
    ///
    /// Everything is followed while its notifications are off too. So turning
    /// them on tells nothing about what happened before.
    pub fn step(
        &mut self,
        view: &View,
        now: Instant,
        unix: u64,
        wanted: &Notifications,
        accepted: impl Fn(&str, Kind) -> bool,
    ) -> Vec<Event> {
        if view.link != Link::Connected {
            self.accounts.clear();
            self.admin.clear();
            return Vec::new();
        }
        let accounts = &view.snapshot.accounts;
        self.accounts.retain(|id, _| accounts.iter().any(|a| a.id == *id));
        let mut events = Vec::new();
        for a in accounts {
            let w = self.accounts.entry(a.id.clone()).or_default();
            let accepted = |kind| accepted(&a.id, kind);
            let mut tell = |kind: Kind, what| {
                let tell = kind.wanted(wanted);
                if tell {
                    events.push(Event::new(a, what));
                }
                tell
            };

            let expires = (self.key_expires)(a);
            let stage = expires.map(|at| match at.saturating_sub(unix) {
                0 => 2,
                left if left <= SOON => 1,
                _ => 0,
            });
            // A new date, such as after a login, is a first state.
            let before = w.key.filter(|(at, _)| Some(*at) == expires).map(|(_, stage)| stage);
            w.told_expired &= before.is_some();
            w.key = expires.zip(stage);
            match (before, stage) {
                (Some(0), Some(1)) => _ = tell(Kind::KeyExpiry, What::KeyExpiresSoon),
                // Otherwise the user already knows that a login is needed.
                (Some(0 | 1), Some(2)) if w.login.good != Some(false) => {
                    w.told_expired = tell(Kind::KeyExpiry, What::KeyExpired);
                }
                _ => {}
            }

            let change = w.login.step(login(a), now, accepted(Kind::Login), LOGIN);
            if change == Some(Change::Bad) && !w.told_expired {
                w.login.told = tell(Kind::Login, What::Login);
            }

            let change = w.stopped.step(process(a), now, accepted(Kind::Stopped), STOPPED);
            if change == Some(Change::Bad) {
                w.stopped.told = tell(Kind::Stopped, What::Stopped);
            }

            if w.exit_node_id != a.exit_node {
                w.exit_node_id.clone_from(&a.exit_node);
                w.exit_node = Condition::default();
            }
            // Until the settings come, a new process has no exit node. That
            // must not make the same block a new one.
            if a.prefs.is_some() && w.kill_switch_node != a.exit_node {
                w.kill_switch_node.clone_from(&a.exit_node);
                w.kill_switch = Condition::default();
            }
            if a.pid != 0 && w.kill_switch_pid != a.pid {
                w.kill_switch_pid = a.pid;
                // A new process does not know that the last one refused
                // something, so nobody knows whether there is a route again.
                w.kill_switch.told = false;
            }
            let level = kill_switch(a, w.kill_switch.good == Some(false));
            match w.kill_switch.step(level, now, accepted(Kind::KillSwitch), KILL_SWITCH) {
                // If a login is needed, the user already knows the cause.
                Some(Change::Bad) if !w.login.told && !w.told_expired => {
                    w.kill_switch.told = tell(Kind::KillSwitch, What::KillSwitchBlocks);
                    // Its end says enough, also about the exit node.
                    w.exit_node.told &= !w.kill_switch.told;
                }
                Some(Change::Good) => _ = tell(Kind::KillSwitch, What::KillSwitchDone),
                _ => {}
            }
            match w.exit_node.step(exit_node(a), now, accepted(Kind::ExitNode), EXIT_NODE) {
                Some(Change::Bad) if w.kill_switch.told => {} // the same cause
                Some(Change::Bad) => {
                    // Without the kill switch nothing stops programs from going out directly.
                    let what = if a.options.kill_switch { What::ExitNodeGone } else { What::ExitNodeGoneDirect };
                    w.exit_node.told = tell(Kind::ExitNode, what);
                }
                Some(Change::Good) => _ = tell(Kind::ExitNode, What::ExitNodeBack),
                None => {}
            }

            // The list is short: an ID that leaves it does not come again.
            if let Some(now) = saved(a) {
                let new = w.files.as_ref().map_or(0, |before| now.difference(before).count());
                w.files = Some(now);
                if new > 0 {
                    tell(Kind::Files, What::Files(new));
                }
            }
            let (sent, loaded) = w.transfers.step(a, Kind::Files.wanted(wanted));
            for what in sent.map(What::Sent).into_iter().chain(loaded.map(What::Loaded)) {
                tell(Kind::Files, what);
            }

            // Their numbers grow, and those that were seen leave the list.
            if let Some(managed) = &a.managed {
                let last = managed.notices.iter().map(|notice| notice.id).max().unwrap_or(0);
                if let Some(before) = w.managed.filter(|before| last > *before) {
                    // What is not known here is not only a change.
                    let change = ["exit_node", "setting", "action", "confirmed", "reverted"];
                    let mut new = managed.notices.iter().filter(|notice| notice.id > before);
                    let only = new.all(|notice| change.contains(&notice.op.as_str()));
                    tell(if only { Kind::ManagedChange } else { Kind::Managed }, What::Managed);
                }
                w.managed = Some(last.max(w.managed.unwrap_or(0)));
            }
        }
        let mut admin = BTreeMap::new();
        for found in &view.snapshot.admin {
            let before = self.admin.get(&found.profile);
            let is_new = before.is_some_and(|before| found.news > *before) && found.waiting > 0;
            if is_new && Kind::Admin.wanted(wanted) {
                let (account, name) = (found.profile.clone(), public_name(&found.name));
                events.push(Event { account, name, what: What::Admin(found.waiting) });
            }
            admin.insert(found.profile.clone(), found.news);
        }
        self.admin = admin;
        // A question that is there at the start of the app is new too: it only
        // waits for a short time, and needs an answer.
        let questions = view.snapshot.agents.iter().flat_map(|agents| &agents.questions);
        let questions: BTreeSet<_> = questions.map(|question| question.id.clone()).collect();
        if !questions.is_subset(&self.agents) && Kind::Agent.wanted(wanted) {
            events.push(Event { account: String::new(), name: None, what: What::Agent });
        }
        self.agents = questions;
        events
    }

    /// How soon [`Watch::step`] has to come again without a new view.
    pub fn due(&self, now: Instant) -> Option<Duration> {
        let due = |w: &Watched| {
            let conditions = [
                w.login.due(LOGIN),
                w.stopped.due(STOPPED),
                w.exit_node.due(EXIT_NODE),
                w.kill_switch.due(KILL_SWITCH),
            ];
            // The clock may be changed, so a key is looked at more often.
            conditions.into_iter().flatten().chain(w.key.map(|_| now + Duration::from_secs(60 * 60))).min()
        };
        self.accounts.values().filter_map(due).min().map(|at| at.saturating_duration_since(now))
    }
}

fn login(a: &Account) -> Level {
    match (a.process, a.state.as_str()) {
        (Process::Stopped, _) => Level::Off,
        (Process::Running, "Running" | "Stopped") => Level::Good,
        (Process::Running, "NeedsLogin") => Level::Bad,
        _ => Level::Unknown,
    }
}

fn process(a: &Account) -> Level {
    match a.process {
        // Only because somebody wanted it.
        Process::Stopped => Level::Off,
        Process::Running => Level::Good,
        Process::Starting | Process::Waiting | Process::Failed => Level::Bad,
    }
}

fn exit_node(a: &Account) -> Level {
    match (a.process, a.state.as_str()) {
        _ if a.exit_node.is_empty() => Level::Off,
        (Process::Running, "Stopped") => Level::Off,
        // The devices are not known yet.
        (Process::Running, "Running") if a.peers.is_empty() => Level::Unknown,
        (Process::Running, "Running") => {
            let online = a.peers.iter().any(|p| p.id == a.exit_node && p.online);
            if online { Level::Good } else { Level::Bad }
        }
        (Process::Running, _) => Level::Unknown,
        _ => Level::Off,
    }
}

/// tailscaled only says that it refuses once it has refused something. That
/// the warning is gone does not prove that there is a route: perhaps no exit
/// node is selected any more. So after a `block` the exit node must be there.
fn kill_switch(a: &Account, block: bool) -> Level {
    if !a.options.kill_switch || a.process == Process::Stopped {
        return Level::Off;
    }
    match a.kill_switch {
        _ if a.process != Process::Running || a.prefs.is_none() => Level::Unknown,
        _ if a.exit_node.is_empty() => Level::Off,
        // Disconnected, because somebody wanted it.
        _ if a.state == "Stopped" => Level::Unknown,
        Some(_) if protection::is_blocking(a) => Level::Bad,
        Some(_) if !block || exit_node(a) == Level::Good => Level::Good,
        _ => Level::Unknown,
    }
}

/// How long after the answer to a call its changes may still come.
const AFTER_CALL: Duration = Duration::from_secs(15);

/// What the user has just done in this app: the calls that run or have just
/// ended, by account and kind.
#[derive(Default)]
pub struct Recent(Mutex<HashMap<(String, Kind), Calls>>);

#[derive(Default)]
struct Calls {
    running: usize,
    ended: Option<Instant>,
}

impl Recent {
    pub fn accepted(&self, account: &str, kind: Kind, now: Instant) -> bool {
        let calls = self.0.lock().unwrap();
        let just_now = |at: Instant| now.saturating_duration_since(at) < AFTER_CALL;
        calls.get(&(account.to_owned(), kind)).is_some_and(|c| c.running > 0 || c.ended.is_some_and(just_now))
    }

    fn change(&self, account: &str, kinds: &[Kind], f: impl Fn(&mut Calls)) {
        let mut calls = self.0.lock().unwrap();
        for kind in kinds {
            f(calls.entry((account.to_owned(), *kind)).or_default());
        }
    }
}

/// What a call can change. Add new calls that restart tailscaled, log out or
/// select an exit node.
fn changes(call: &Call) -> Option<(&str, &'static [Kind])> {
    match call {
        // Only shows the password.
        Call::ProxyAuth { action: ProxyAuthAction::Get, .. } => None,
        Call::Start { id }
        | Call::Stop { id }
        | Call::Options { id, .. }
        | Call::ProxyAuth { id, .. }
        | Call::AllowNetworks { id, .. }
        | Call::UseProxyPreset { id, .. }
        | Call::Ports { id, .. }
        | Call::ByeDpi { id, .. }
        | Call::SetNetmapCache { id, .. }
        | Call::SetLan { id, .. }
        | Call::Control { id, .. } => Some((id, &[Kind::Login, Kind::Stopped, Kind::ExitNode, Kind::KillSwitch])),
        // Other tags can end the login.
        Call::Login { id, .. } | Call::Logout { id } | Call::SetNodeOptions { id, tags: Some(_), .. } => {
            Some((id, &[Kind::Login, Kind::ExitNode, Kind::KillSwitch]))
        }
        Call::Set { id, .. } | Call::UseExitNode { id, .. } => Some((id, &[Kind::ExitNode, Kind::KillSwitch])),
        _ => None,
    }
}

/// A backend that notes the calls in a [`Recent`].
pub struct Noted {
    pub backend: Arc<dyn Backend>,
    pub recent: Arc<Recent>,
}

impl Backend for Noted {
    fn view(&self) -> View {
        self.backend.view()
    }

    fn call(&self, call: Call, reply: Reply) {
        let Some((account, kinds)) = changes(&call) else { return self.backend.call(call, reply) };
        let (account, recent) = (account.to_owned(), self.recent.clone());
        recent.change(&account, kinds, |c| c.running += 1);
        let done: Reply = Box::new(move |result| {
            recent.change(&account, kinds, |c| {
                c.running -= 1;
                c.ended = Some(Instant::now());
            });
            reply(result);
        });
        self.backend.call(call, done);
    }

    fn reconnect(&self) {
        self.backend.reconnect();
    }

    fn layer(&self) -> Option<Build> {
        self.backend.layer()
    }

    fn can(&self, capability: &str) -> bool {
        self.backend.can(capability)
    }

    fn replace(&self, old: Build, reply: Reply) {
        self.backend.replace(old, reply);
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::Options;
    use tailsocks_backend::{Fake, Node, Snapshot};

    use super::*;

    /// A watch with its own clock. Everything is on, and nothing accepted.
    struct Test {
        watch: Watch,
        start: Instant,
        now: u64,
        wanted: Notifications,
        accepted: Vec<Kind>,
    }

    /// In these tests the date is in another field.
    fn expires(a: &Account) -> Option<u64> {
        a.user.parse().ok()
    }

    fn test() -> Test {
        Test {
            watch: Watch { key_expires: expires, ..Watch::default() },
            start: Instant::now(),
            now: 0,
            wanted: Notifications { on: true, ..Notifications::default() },
            accepted: Vec::new(),
        }
    }

    fn account() -> Account {
        Account {
            id: "a1".into(),
            name: "Home".into(),
            process: Process::Running,
            state: "Running".into(),
            ..Account::default()
        }
    }

    fn with_process(process: Process) -> Account {
        let state = if process == Process::Running { "Running" } else { "" };
        Account { process, state: state.into(), ..account() }
    }

    fn with_state(state: &str) -> Account {
        Account { state: state.into(), ..account() }
    }

    /// Two nodes, of which `id` is selected and `online` says which are.
    fn with_exit_node(id: &str, online: &[&str]) -> Account {
        let node = |id: &str| Node {
            id: id.into(),
            name: format!("{id}.example.ts.net"),
            online: online.contains(&id),
            exit_node_option: true,
            ..Node::default()
        };
        Account { exit_node: id.into(), peers: vec![node("n1"), node("n2")], ..account() }
    }

    impl Test {
        fn link(&mut self, link: Link, accounts: Vec<Account>) -> Vec<What> {
            let view = View { link, snapshot: Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() }) };
            let (now, accepted) = (self.start + Duration::from_secs(self.now), &self.accepted);
            let events = self.watch.step(&view, now, self.now, &self.wanted, |_, kind| accepted.contains(&kind));
            events.into_iter().map(|e| e.what).collect()
        }

        fn at(&mut self, now: u64, account: Account) -> Vec<What> {
            self.now = now;
            self.link(Link::Connected, vec![account])
        }

        fn due(&self) -> Option<u64> {
            let now = self.start + Duration::from_secs(self.now);
            self.watch.due(now).map(|left| self.now + left.as_secs())
        }
    }

    #[test]
    fn tells_once_about_news_of_managing_and_never_names_a_device() {
        use tailsocks_backend::protocol::{Managed, ManagedEvent};

        let with = |ids: &[i64]| {
            let notice = |id: &i64| ManagedEvent { id: *id, name: "evil phone".into(), ..ManagedEvent::default() };
            let notices = ids.iter().map(notice).collect();
            Account { managed: Some(Managed { notices, ..Managed::default() }), ..account() }
        };
        let mut t = test();
        assert_eq!(t.at(0, account()), [], "an older layer");
        assert_eq!(t.at(1, with(&[3])), [], "what is there at the start is in the app");
        assert_eq!(t.at(2, with(&[4, 3])), [What::Managed]);
        assert_eq!(t.at(3, with(&[4, 3])), []);
        assert_eq!(t.at(4, with(&[])), [], "they were seen");
        assert_eq!(t.at(5, with(&[4])), [], "it is not new");
        assert_eq!(t.at(6, with(&[5])), [What::Managed]);
        t.wanted.on = false;
        assert_eq!(t.at(7, with(&[6])), []);
        t.wanted.on = true;
        assert_eq!(t.at(8, with(&[6])), [], "it was followed meanwhile");
        // Changes have their own switch, but not what else comes with them.
        let ops = |notices: &[(i64, &str)]| {
            let mut a = with(&[]);
            let notice = |(id, op): &(i64, &str)| ManagedEvent { id: *id, op: (*op).into(), ..Default::default() };
            a.managed.as_mut().unwrap().notices = notices.iter().map(notice).collect();
            a
        };
        assert!(t.wanted.managed_changes, "it is on at first");
        assert_eq!(t.at(9, ops(&[(7, "exit_node")])), [What::Managed]);
        t.wanted.managed_changes = false;
        for (id, op) in [(8, "exit_node"), (9, "setting"), (10, "action"), (11, "reverted"), (12, "confirmed")] {
            assert_eq!(t.at(id as u64 + 2, ops(&[(id, op), (7, "paired")])), [], "{op}");
        }
        for (id, op) in [(13, "not_reverted"), (14, "paired"), (15, "new")] {
            assert_eq!(t.at(id as u64 + 2, ops(&[(id, op), (id - 1, "exit_node")])), [What::Managed], "{op}");
        }
        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            let event = Event::new(&with(&[7]), What::Managed);
            assert!(!format!("{} {}", event.title(), event.body(&i18n)).contains("evil"));
            assert_eq!((event.target(), event.page()), ("a1", Page::Accounts));
        }
    }

    #[test]
    fn tells_once_about_each_question_of_an_agent_and_nothing_of_it() {
        use tailsocks_backend::protocol::{AgentQuestion, Agents};

        let all_on = Notifications { on: true, ..Notifications::default() };
        let (mut watch, start) = (Watch::default(), Instant::now());
        let mut step = |ids: &[&str], wanted: &Notifications| {
            let question = |id: &&str| AgentQuestion {
                id: (*id).into(),
                agent: "evil agent".into(),
                account_name: "evil account".into(),
                ..AgentQuestion::default()
            };
            let questions = ids.iter().map(question).collect();
            let agents = Some(Agents { questions, ..Agents::default() });
            let snapshot = Arc::new(Snapshot { agents, ..Snapshot::default() });
            watch.step(&View { link: Link::Connected, snapshot }, start, 0, wanted, |_, _| false)
        };
        assert_eq!(step(&[], &all_on), []);
        let told = step(&["q1"], &all_on);
        assert_eq!(told.iter().map(|event| event.what).collect::<Vec<_>>(), [What::Agent]);
        assert_eq!(step(&["q1"], &all_on), [], "the same one");
        assert_eq!(step(&["q1", "q2"], &all_on).len(), 1);
        assert_eq!(step(&["q2"], &all_on), [], "one has ended");
        assert_eq!(step(&["q3"], &Notifications { on: false, ..all_on.clone() }), []);
        assert_eq!(step(&["q3"], &all_on), [], "it was followed meanwhile");
        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            assert!(!format!("{} {}", told[0].title(), told[0].body(&i18n)).contains("evil"));
        }
        assert_eq!((told[0].target(), told[0].page()), ("", Page::Home));
    }

    #[test]
    fn tells_only_about_newly_saved_files() {
        use tailsocks_backend::protocol::{ReceivedFile, Taildrop};

        let file = |id: &str| ReceivedFile { id: id.into(), path: format!("/d/{id}"), ..ReceivedFile::default() };
        let waits = |id: &str| ReceivedFile { path: String::new(), error: "no folder".into(), ..file(id) };
        let with = |received| Account { taildrop: Some(Taildrop { received, ..Taildrop::default() }), ..account() };
        let mut t = test();
        assert_eq!(t.at(0, account()), [], "nothing is known yet");
        assert_eq!(t.at(1, with(vec![file("1")])), [], "what is there at the start is no news");
        assert_eq!(t.at(2, with(vec![file("3"), file("2"), file("1")])), [What::Files(2)]);
        assert_eq!(t.at(3, with(vec![file("3"), file("2"), file("1")])), []);
        assert_eq!(t.at(4, with(vec![waits("4"), file("3")])), [], "it is not saved yet, and old ones may go");
        assert_eq!(t.at(5, with(vec![file("4"), file("3")])), [What::Files(1)]);
        // An account that stops, or a daemon that starts, does not repeat them.
        assert_eq!(t.at(6, account()), []);
        assert_eq!(t.at(7, with(vec![file("4"), file("3")])), []);
        // Another layer begins anew.
        assert_eq!(t.link(Link::Connecting, vec![]), []);
        assert_eq!(t.at(8, with(vec![file("5"), file("4")])), []);
        t.wanted.files = false;
        assert_eq!(t.at(9, with(vec![file("6"), file("5")])), []);
        t.wanted.files = true;
        assert_eq!(t.at(10, with(vec![file("6"), file("5")])), [], "that was while they were off");
    }

    /// What counts as an end is tested in `transfers.rs`.
    #[test]
    fn tells_how_transfers_ended_without_any_name() {
        use tailsocks_backend::protocol::{DownloadState, Drive, DriveDownload, Send, SendState, Taildrop};

        let with = |id: &str, sent: SendState, loaded: DownloadState| {
            let (name, error) = ("evil.txt".to_owned(), "evil reason".to_owned());
            let node_name = "evil-phone".to_owned();
            let send = Send { id: id.into(), state: sent, name, node_name, error, at: 5, ..Send::default() };
            let path = vec!["evil-nas".into(), "docs".into(), "evil.txt".into()];
            let download = DriveDownload { id: id.into(), state: loaded, path, ..DriveDownload::default() };
            Account {
                taildrop: Some(Taildrop { sends: vec![send], ..Taildrop::default() }),
                drive: Some(Drive { downloads: vec![download], ..Drive::default() }),
                ..account()
            }
        };
        let going = |id: &str| with(id, SendState::Sending, DownloadState::Loading);
        let over = |id: &str| with(id, SendState::Done, DownloadState::Failed);
        let sent = What::Sent(Ended { done: 1, ..Ended::default() });
        let loaded = What::Loaded(Ended { failed: 1, ..Ended::default() });
        let mut t = test();
        assert_eq!(t.at(0, over("1")), [], "what is there at the start is no news");
        assert_eq!(t.at(1, going("2")), []);
        assert_eq!(t.at(2, over("2")), [sent, loaded]);
        assert_eq!(t.at(3, over("2")), [], "once");

        // It ends while the app has no connection, or with another layer.
        assert_eq!(t.at(4, going("3")), []);
        assert_eq!(t.link(Link::Connecting, vec![]), []);
        assert_eq!(t.at(5, over("3")), []);

        // Each account is followed on its own, whichever one is shown.
        let other = |a: Account| Account { id: "a2".into(), ..a };
        assert_eq!(t.link(Link::Connected, vec![over("3"), other(going("3"))]), []);
        assert_eq!(t.link(Link::Connected, vec![over("3"), other(over("3"))]), [sent, loaded]);

        t.wanted.files = false;
        assert_eq!(t.at(6, going("4")), []);
        assert_eq!(t.at(7, over("4")), []);
        t.wanted = Notifications { on: false, ..Notifications::default() };
        assert_eq!(t.at(8, going("5")), []);
        assert_eq!(t.at(9, over("5")), []);
        t.wanted.on = true;
        assert_eq!(t.at(10, over("5")), [], "that was while they were off");
        assert!(!Notifications::default().on && Notifications::default().files);

        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            let events = [sent, loaded].map(|what| Event::new(&over("6"), what));
            assert_ne!(events[0].key(), events[1].key(), "one does not replace the other");
            for event in events {
                assert!(!format!("{} {} {}", event.title(), event.body(&i18n), event.key()).contains("evil"));
                assert_eq!((event.target(), event.page()), ("a1", Page::Files));
            }
        }
    }

    #[test]
    fn reads_when_the_key_expires() {
        use tailsocks_backend::Node;

        let account = |node| Account { node, ..Account::default() };
        assert_eq!(key_expires(&account(None)), None);
        for (key_expiry, want) in [(0, None), (-5, None), (1_800_000_000, Some(1_800_000_000))] {
            assert_eq!(key_expires(&account(Some(Node { key_expiry, ..Node::default() }))), want);
        }
    }

    #[test]
    fn a_login_is_needed_again() {
        let mut t = test();
        assert_eq!(t.at(0, account()), []);
        assert_eq!(t.due(), None);
        assert_eq!(t.at(100, with_state("NeedsLogin")), []);
        assert_eq!(t.due(), Some(110));
        assert_eq!(t.at(109, with_state("NeedsLogin")), []);
        assert_eq!(t.at(110, with_state("NeedsLogin")), [What::Login]);
        assert_eq!((t.at(1000, with_state("NeedsLogin")), t.due()), (vec![], None));
        // After a login it can come again, and the login itself is no news.
        assert_eq!(t.at(2000, with_state("Starting")), []);
        assert_eq!(t.at(2001, account()), []);
        assert_eq!(t.at(2011, account()), []);
        assert_eq!(t.at(3000, with_state("NeedsLogin")), []);
        assert_eq!(t.at(3010, with_state("NeedsLogin")), [What::Login]);
    }

    #[test]
    fn the_first_state_is_no_news() {
        for bad in [with_state("NeedsLogin"), with_process(Process::Failed), with_exit_node("n1", &["n2"])] {
            let mut t = test();
            for now in [0, 10, 100, 10_000] {
                assert_eq!((t.at(now, bad.clone()), t.due()), (vec![], None));
            }
            // Also "it is back" makes no sense then.
            assert_eq!(t.at(20_000, with_exit_node("n1", &["n1"])), []);
            assert_eq!(t.at(30_000, with_exit_node("n1", &["n1"])), []);
        }
    }

    /// An account that starts goes through several states.
    #[test]
    fn a_start_is_no_news() {
        let mut t = test();
        let starting = with_process(Process::Starting);
        for (now, account) in [
            (0, starting),
            (70, with_state("")),
            (71, with_state("NoState")),
            (72, with_state("NeedsLogin")),
            (200, with_state("NeedsLogin")),
        ] {
            assert_eq!(t.at(now, account), [], "{now}");
        }
        // Not all devices are known at once.
        let mut t = test();
        let unknown = Account { peers: vec![], ..with_exit_node("n1", &[]) };
        assert_eq!(t.at(0, unknown.clone()), []);
        assert_eq!(t.at(100, unknown), []);
        assert_eq!(t.at(101, with_exit_node("n1", &["n1"])), []);
        assert_eq!(t.at(200, with_exit_node("n1", &["n1"])), []);
    }

    #[test]
    fn a_new_connection_to_the_layer_begins_again() {
        for link in [Link::Connecting, Link::Stopped, Link::Failed("x".into()), Link::WrongVersion("x".into())] {
            let mut t = test();
            assert_eq!(t.at(0, account()), []);
            assert_eq!(t.at(1, with_process(Process::Waiting)), []);
            // What was last known counts for nothing without a connection.
            t.now = 100;
            assert_eq!(t.link(link, vec![with_process(Process::Failed)]), []);
            assert_eq!(t.due(), None);
            assert_eq!(t.at(101, with_process(Process::Failed)), []);
            assert_eq!(t.at(1000, with_process(Process::Failed)), []);
        }
    }

    #[test]
    fn an_account_stopped_working() {
        for bad in [Process::Waiting, Process::Starting, Process::Failed] {
            let mut t = test();
            assert_eq!(t.at(0, account()), []);
            assert_eq!(t.at(100, with_process(bad)), []);
            assert_eq!(t.due(), Some(160));
            assert_eq!(t.at(159, with_process(bad)), []);
            assert_eq!(t.at(160, with_process(bad)), [What::Stopped]);
            assert_eq!(t.at(5000, with_process(bad)), []);
        }
    }

    #[test]
    fn a_short_restart_is_no_news() {
        let mut t = test();
        assert_eq!(t.at(0, account()), []);
        for crash in [100, 1000, 2000] {
            assert_eq!(t.at(crash, with_process(Process::Waiting)), []);
            assert_eq!(t.at(crash + 10, with_process(Process::Starting)), []);
            // After this nobody looks until the next crash.
            assert_eq!(t.at(crash + 12, account()), []);
        }
    }

    /// It runs for some seconds again and again.
    #[test]
    fn many_restarts_are_one_notification() {
        let mut t = test();
        assert_eq!(t.at(0, account()), []);
        let mut events = Vec::new();
        for now in (100..1000).step_by(20) {
            events.extend(t.at(now, with_process(Process::Waiting)));
            events.extend(t.at(now + 15, account()));
        }
        assert_eq!(events, [What::Stopped]);
    }

    #[test]
    fn stopping_an_account_is_no_news() {
        let mut t = test();
        assert_eq!(t.at(0, with_exit_node("n1", &["n1"])), []);
        // Also from the command line, which this app does not know about.
        for (now, process) in [(10, Process::Stopped), (200, Process::Starting), (210, Process::Failed)] {
            assert_eq!(t.at(now, with_process(process)), []);
        }
        assert_eq!(t.at(1000, with_process(Process::Failed)), []);
    }

    #[test]
    fn the_exit_node_is_gone_and_back() {
        let mut t = test();
        let (there, gone) = (with_exit_node("n1", &["n1", "n2"]), with_exit_node("n1", &["n2"]));
        let removed = Account { peers: there.peers[1..].to_vec(), ..there.clone() };
        assert_eq!(t.at(0, there.clone()), []);
        assert_eq!(t.at(100, gone.clone()), []);
        assert_eq!(t.at(159, removed), []);
        assert_eq!(t.at(160, gone.clone()), [What::ExitNodeGoneDirect], "the kill switch is off");
        assert_eq!(t.at(500, gone.clone()), []);
        // It has to stay there for a while.
        assert_eq!(t.at(600, there.clone()), []);
        assert_eq!(t.due(), Some(630));
        assert_eq!(t.at(620, gone), []);
        assert_eq!(t.at(700, there.clone()), []);
        assert_eq!(t.at(729, there.clone()), []);
        assert_eq!(t.at(730, there.clone()), [What::ExitNodeBack]);
        assert_eq!((t.at(9000, there), t.due()), (vec![], None));
    }

    /// What the notification says about programs going out directly is only
    /// true without the kill switch.
    #[test]
    fn the_exit_node_notification_says_whether_the_kill_switch_is_on() {
        let on = |a: Account| Account { options: Options { kill_switch: true, ..a.options }, ..a };
        let (there, gone) = (with_exit_node("n1", &["n1", "n2"]), with_exit_node("n1", &["n2"]));
        let mut t = test();
        assert_eq!(t.at(0, on(there)), []);
        assert_eq!(t.at(100, on(gone.clone())), []);
        assert_eq!(t.at(160, on(gone)), [What::ExitNodeGone]);
        let i18n = I18n::new(Some("en"));
        let text = |what| Event::new(&account(), what).body(&i18n);
        assert!(!text(What::ExitNodeGone).contains("directly"));
        assert!(
            text(What::ExitNodeGoneDirect).contains("kill switch is off")
                && text(What::ExitNodeGoneDirect).contains("directly")
        );
    }

    #[test]
    fn only_the_selected_exit_node_counts() {
        let mut t = test();
        assert_eq!(t.at(0, with_exit_node("n1", &["n1", "n2"])), []);
        for now in [10, 100, 1000] {
            assert_eq!(t.at(now, with_exit_node("n1", &["n1"])), []);
            assert_eq!(t.at(now + 1, with_exit_node("", &[])), []);
        }
        // Another one is a first state, also if it is not there.
        assert_eq!(t.at(2000, with_exit_node("n1", &["n1"])), []);
        assert_eq!(t.at(2001, with_exit_node("n2", &["n1"])), []);
        assert_eq!(t.at(3000, with_exit_node("n2", &["n1"])), []);
    }

    /// The user is told about the account, not also about the exit node.
    #[test]
    fn one_cause_is_one_notification() {
        for bad in [with_process(Process::Failed), with_state("NeedsLogin"), with_state("Stopped")] {
            let mut t = test();
            assert_eq!(t.at(0, with_exit_node("n1", &["n1"])), []);
            let bad = Account { exit_node: "n1".into(), peers: with_exit_node("n1", &[]).peers, ..bad };
            assert_eq!(t.at(10, bad.clone()), []);
            assert!(t.at(1000, bad).len() <= 1);
        }
    }

    /// Connected with the kill switch, and the exit node `n1` in process 1.
    fn with_kill_switch(blocking: bool) -> Account {
        let mut a = with_exit_node("n1", &["n1"]);
        a.options.kill_switch = true;
        a.kill_switch = Some(tailsocks_backend::protocol::KillSwitch { blocking, direct_dns: false });
        Account { pid: 1, prefs: Some(Default::default()), ..a }
    }

    #[test]
    fn the_kill_switch_refuses_and_stops_refusing() {
        let mut t = test();
        let (fine, blocks) = (with_kill_switch(false), with_kill_switch(true));
        assert_eq!(t.at(0, fine.clone()), []);
        // A short one is no news.
        assert_eq!(t.at(10, blocks.clone()), []);
        assert_eq!(t.at(12, fine.clone()), []);
        assert_eq!(t.at(90, fine.clone()), []);
        assert_eq!(t.at(100, blocks.clone()), []);
        assert_eq!(t.due(), Some(115));
        assert_eq!(t.at(115, blocks.clone()), [What::KillSwitchBlocks]);
        assert_eq!(t.at(9000, blocks.clone()), []);
        assert_eq!(t.at(9100, fine.clone()), []);
        assert_eq!(t.at(9110, blocks.clone()), [], "a short end is no news either");
        assert_eq!(t.at(9200, fine.clone()), []);
        assert_eq!(t.due(), Some(9230));
        assert_eq!(t.at(9230, fine.clone()), [What::KillSwitchDone]);
        assert_eq!((t.at(9900, fine), t.due()), (vec![], None));
        // And again.
        assert_eq!(t.at(10_000, blocks.clone()), []);
        assert_eq!(t.at(10_015, blocks), [What::KillSwitchBlocks]);
    }

    #[test]
    fn an_old_block_of_the_kill_switch_is_no_news() {
        let mut t = test();
        for now in [0, 100, 1000] {
            assert_eq!((t.at(now, with_kill_switch(true)), t.due()), (vec![], None));
        }
        assert_eq!(t.at(2000, with_kill_switch(false)), []);
        assert_eq!(t.at(3000, with_kill_switch(false)), []);
        // Nor one while the layer was away.
        assert_eq!(t.link(Link::Connecting, vec![]), []);
        assert_eq!(t.at(4000, with_kill_switch(true)), []);
        assert_eq!(t.at(5000, with_kill_switch(true)), []);
    }

    /// Without its warning the connections may go directly, or nothing may
    /// have been refused yet.
    #[test]
    fn the_end_of_a_block_must_be_certain() {
        let fine = with_kill_switch(false);
        let off = |f: fn(&mut Account)| {
            let mut a = with_kill_switch(false);
            f(&mut a);
            a
        };
        for not_sure in [
            off(|a| a.exit_node.clear()),
            off(|a| a.exit_node = "n2".into()),
            off(|a| a.options.kill_switch = false),
            off(|a| a.kill_switch = None),
            off(|a| a.prefs = None),
            off(|a| a.peers[0].online = false),
            off(|a| a.peers.clear()),
            off(|a| a.state = "Stopped".into()),
            off(|a| a.state = "Starting".into()),
            off(|a| a.pid = 2),
            off(|a| (a.process, a.pid) = (Process::Stopped, 0)),
        ] {
            let mut t = test();
            t.wanted.login = false;
            t.wanted.exit_node = false;
            assert_eq!(t.at(0, fine.clone()), []);
            assert_eq!(t.at(100, with_kill_switch(true)), []);
            assert_eq!(t.at(200, with_kill_switch(true)), [What::KillSwitchBlocks]);
            for now in [300, 400, 500] {
                assert_eq!(t.at(now, not_sure.clone()), [], "{not_sure:?}");
            }
        }
    }

    #[test]
    fn a_new_process_that_still_blocks_is_no_repeat() {
        let mut t = test();
        assert_eq!(t.at(0, with_kill_switch(false)), []);
        assert_eq!(t.at(100, with_kill_switch(true)), []);
        assert_eq!(t.at(115, with_kill_switch(true)), [What::KillSwitchBlocks]);
        let new = |blocking| Account { pid: 2, ..with_kill_switch(blocking) };
        // Then the layer only knows the options, and the rest comes in parts.
        let options = with_kill_switch(false).options;
        assert_eq!(t.at(120, Account { options: options.clone(), ..with_process(Process::Waiting) }), []);
        let starts = Account { pid: 2, options, kill_switch: new(false).kill_switch, ..account() };
        assert_eq!(t.at(122, starts), []);
        assert_eq!(t.at(125, new(false)), []);
        assert_eq!(t.at(130, new(true)), []);
        assert_eq!(t.at(500, new(true)), []);
    }

    #[test]
    fn a_block_and_its_cause_are_one_notification() {
        let gone = |blocking| {
            let mut a = with_kill_switch(blocking);
            a.peers[0].online = false;
            a
        };
        // The exit node is gone, and something is refused at once.
        let mut t = test();
        assert_eq!(t.at(0, with_kill_switch(false)), []);
        assert_eq!(t.at(100, gone(true)), []);
        assert_eq!(t.at(115, gone(true)), [What::KillSwitchBlocks]);
        assert_eq!(t.at(500, gone(true)), []);
        assert_eq!(t.at(600, with_kill_switch(false)), []);
        assert_eq!(t.at(630, with_kill_switch(false)), [What::KillSwitchDone]);
        // It is refused only later, which is worse. There is one end.
        let mut t = test();
        assert_eq!(t.at(0, with_kill_switch(false)), []);
        assert_eq!(t.at(100, gone(false)), []);
        assert_eq!(t.at(160, gone(false)), [What::ExitNodeGone]);
        assert_eq!(t.at(200, gone(true)), []);
        assert_eq!(t.at(215, gone(true)), [What::KillSwitchBlocks]);
        assert_eq!(t.at(300, with_kill_switch(false)), []);
        assert_eq!(t.at(330, with_kill_switch(false)), [What::KillSwitchDone]);
        // A login is needed.
        let mut t = test();
        let login = Account { state: "NeedsLogin".into(), ..with_kill_switch(true) };
        assert_eq!(t.at(0, with_kill_switch(false)), []);
        assert_eq!(t.at(100, login.clone()), []);
        assert_eq!(t.at(110, login.clone()), [What::Login]);
        assert_eq!(t.at(500, login), []);
        // If nobody wants the kill switch's, the exit node's come as before.
        let mut t = test();
        t.wanted.kill_switch = false;
        assert_eq!(t.at(0, with_kill_switch(false)), []);
        assert_eq!(t.at(100, gone(true)), []);
        assert_eq!(t.at(160, gone(true)), [What::ExitNodeGone]);
        assert_eq!(t.at(200, with_kill_switch(false)), []);
        assert_eq!(t.at(230, with_kill_switch(false)), [What::ExitNodeBack]);
    }

    #[test]
    fn an_unknown_state_is_not_waited_for() {
        let mut t = test();
        assert_eq!(t.at(0, account()), []);
        assert_eq!(t.at(100, with_state("NeedsLogin")), []);
        assert_eq!((t.at(105, with_state("Starting")), t.due()), (vec![], None));
        assert_eq!((t.at(500, with_state("Starting")), t.due()), (vec![], None));
        // It begins again.
        assert_eq!(t.at(600, with_state("NeedsLogin")), []);
        assert_eq!(t.due(), Some(610));
    }

    #[test]
    fn what_the_user_has_just_done_is_no_news() {
        for (kind, bad, what) in [
            (Kind::Login, with_state("NeedsLogin"), What::Login),
            (Kind::Stopped, with_process(Process::Waiting), What::Stopped),
            (Kind::ExitNode, with_exit_node("n1", &["n2"]), What::ExitNodeGoneDirect),
            (Kind::KillSwitch, with_kill_switch(true), What::KillSwitchBlocks),
        ] {
            let good = with_kill_switch(false);
            for (accepted, wanted) in [(vec![kind], vec![]), (vec![Kind::Files], vec![what])] {
                let mut t = test();
                assert_eq!(t.at(0, good.clone()), []);
                t.accepted = accepted;
                assert_eq!(t.at(10, bad.clone()), []);
                t.accepted.clear();
                assert_eq!(t.at(1000, bad.clone()), wanted, "{kind:?}");
            }
            // Something that comes later by itself is news.
            let mut t = test();
            t.accepted = vec![kind];
            assert_eq!(t.at(0, good.clone()), []);
            t.accepted.clear();
            assert_eq!(t.at(100, bad.clone()), []);
            assert_eq!(t.at(200, bad), [what]);
        }
    }

    #[test]
    fn every_kind_can_be_off() {
        for (kind, bad) in [
            (Kind::Login, with_state("NeedsLogin")),
            (Kind::Stopped, with_process(Process::Failed)),
            (Kind::ExitNode, with_exit_node("n1", &["n2"])),
            (Kind::KillSwitch, with_kill_switch(true)),
        ] {
            for all in [true, false] {
                let mut t = test();
                let setting = if all { &mut t.wanted.on } else { kind.setting(&mut t.wanted) };
                *setting = false;
                let good = with_kill_switch(false);
                assert_eq!(t.at(0, good.clone()), []);
                assert_eq!(t.at(10, bad.clone()), []);
                assert_eq!(t.at(1000, bad.clone()), [], "{kind:?}");
                // Turned on later, it tells nothing about the past, and not
                // that something is back of which the user was never told.
                t.wanted = test().wanted;
                assert_eq!(t.at(1001, bad.clone()), []);
                assert_eq!(t.at(2000, good.clone()), []);
                assert_eq!(t.at(3000, good), []);
                assert_eq!(t.at(4000, bad.clone()), []);
                assert_eq!(t.at(5000, bad.clone()).len(), 1);
            }
        }
    }

    #[test]
    fn accounts_are_apart() {
        let mut t = test();
        let other = |account: Account| Account { id: "a2".into(), name: "Work".into(), ..account };
        assert_eq!(t.link(Link::Connected, vec![account(), other(account())]), []);
        t.now = 10;
        assert_eq!(t.link(Link::Connected, vec![account(), other(with_state("NeedsLogin"))]), []);
        t.now = 20;
        let view = View {
            link: Link::Connected,
            snapshot: Arc::new(Snapshot {
                seq: 1,
                accounts: vec![account(), other(with_state("NeedsLogin"))],
                ..Snapshot::default()
            }),
        };
        let events = t.watch.step(&view, t.start + Duration::from_secs(20), 20, &t.wanted, |id, _| id == "a1");
        assert_eq!(events, [Event { account: "a2".into(), name: Some("Work".into()), what: What::Login }]);
        // A removed account is forgotten.
        assert_eq!(t.at(30, account()), []);
        assert_eq!(t.watch.accounts.len(), 1);
        assert_eq!(t.link(Link::Connected, vec![]), []);
        assert_eq!(t.due(), None);
    }

    fn with_key(expires: u64, state: &str) -> Account {
        Account { user: expires.to_string(), ..with_state(state) }
    }

    #[test]
    fn the_key_expires() {
        let at = 100 * DAY;
        let mut t = test();
        assert_eq!(t.at(at - SOON - 1, with_key(at, "Running")), []);
        assert_eq!(t.due(), Some(at - SOON - 1 + 60 * 60));
        assert_eq!(t.at(at - SOON, with_key(at, "Running")), [What::KeyExpiresSoon]);
        assert_eq!(t.at(at - DAY, with_key(at, "Running")), []);
        assert_eq!(t.at(at, with_key(at, "Running")), [What::KeyExpired]);
        // That a login is needed is the same news.
        assert_eq!(t.at(at + 10, with_key(at, "NeedsLogin")), []);
        assert_eq!(t.at(at + 100, with_key(at, "NeedsLogin")), []);
        // A login makes a new date, and then everything begins again.
        assert_eq!(t.at(at + 200, with_key(at + 100 * DAY, "Running")), []);
        assert_eq!(t.at(at + 300, with_key(at + 100 * DAY, "Running")), []);
        assert_eq!(t.at(at + 400, with_key(at + 100 * DAY, "NeedsLogin")), []);
        assert_eq!(t.at(at + 500, with_key(at + 100 * DAY, "NeedsLogin")), [What::Login]);
        assert_eq!(t.at(at + 100 * DAY, with_key(at + 100 * DAY, "NeedsLogin")), [], "a login is already needed");
    }

    #[test]
    fn the_first_date_of_a_key_is_no_news() {
        let at = 100 * DAY;
        for start in [at - DAY, at, at + DAY] {
            let mut t = test();
            assert_eq!(t.at(start, with_key(at, "Running")), []);
            assert_eq!(t.at(start + 1, with_key(at, "Running")), []);
            // The admin shortens it.
            assert_eq!(t.at(start + 2, with_key(at + 1, "Running")), []);
        }
        // Without a date there is nothing to wait for.
        let mut t = test();
        assert_eq!((t.at(at, account()), t.due()), (vec![], None));
        // With the key's notifications off, the login is told.
        let mut t = test();
        t.wanted.key_expiry = false;
        assert_eq!(t.at(at - 1, with_key(at, "Running")), []);
        assert_eq!(t.at(at, with_key(at, "NeedsLogin")), []);
        assert_eq!(t.at(at + 10, with_key(at, "NeedsLogin")), [What::Login]);
    }

    #[test]
    fn calls_are_noted_until_after_their_answer() {
        struct Slow(Mutex<Vec<Reply>>);

        impl Backend for Slow {
            fn view(&self) -> View {
                View::default()
            }

            fn call(&self, _: Call, reply: Reply) {
                self.0.lock().unwrap().push(reply);
            }

            fn reconnect(&self) {}
        }

        let (slow, recent) = (Arc::new(Slow(Mutex::default())), Arc::new(Recent::default()));
        let noted = Noted { backend: slow.clone(), recent: recent.clone() };
        let later = |seconds| Instant::now() + Duration::from_secs(seconds);
        noted.call(Call::Logout { id: "a1".into() }, Box::new(drop));
        noted.call(Call::Rename { id: "a1".into(), name: String::new() }, Box::new(drop));
        assert!(recent.accepted("a1", Kind::Login, later(1000)), "it still runs");
        assert!(!recent.accepted("a1", Kind::Stopped, later(0)));
        assert!(!recent.accepted("a2", Kind::Login, later(0)));
        for reply in slow.0.lock().unwrap().drain(..) {
            reply(Ok(Default::default()));
        }
        assert!(recent.accepted("a1", Kind::Login, later(10)));
        assert!(!recent.accepted("a1", Kind::Login, later(20)));

        let fake = Arc::new(Fake::default());
        let noted = Noted { backend: fake.clone(), recent };
        noted.reconnect();
        noted.call(Call::Start { id: "a1".into() }, Box::new(|result| assert!(result.is_ok())));
        assert_eq!((fake.calls.lock().unwrap().len(), *fake.reconnects.lock().unwrap()), (1, 1));
        // Both would do nothing without a word if they were not passed on.
        let layer = Build { version: "0.0.1".into(), ..Build::default() };
        *fake.layer.lock().unwrap() = Some(layer.clone());
        assert_eq!(noted.layer(), Some(layer.clone()));
        noted.replace(layer.clone(), Box::new(|result| assert!(result.is_ok())));
        assert_eq!(*fake.replaced.lock().unwrap(), [layer]);
        assert!(!noted.can("x"));
        fake.capabilities.lock().unwrap().push("x".into());
        assert!(noted.can("x") && !noted.can("y"));
    }

    /// They restart tailscaled, so what follows is no news.
    #[test]
    fn a_proxy_for_the_control_server_is_the_users_change() {
        let (proxy, preset) = (Some("none".to_owned()), "p1".to_owned());
        for call in [
            Call::Ports { id: "a1".into(), socks: Some(1080), http: None },
            Call::Control {
                id: "a1".into(),
                proxy,
                password: None,
                dns_servers: None,
                dns_rescue_off: None,
                proxy_doh: None,
                dns_without_control_proxy: None,
                no_system_proxy: None,
            },
            Call::UseProxyPreset { id: "a1".into(), preset },
            Call::ByeDpi { id: "a1".into(), on: Some(true), flags: None, no_ipv6: None, program: None },
        ] {
            let (account, kinds) = changes(&call).expect("it restarts tailscaled");
            assert_eq!(account, "a1");
            assert_eq!(kinds, [Kind::Login, Kind::Stopped, Kind::ExitNode, Kind::KillSwitch]);
        }
    }

    #[test]
    fn nothing_private_is_shown() {
        for name in ["Home", "Work 2.0", "Дом", "R&D <b>", "v1.2", "Mr. Smith", "a.b"] {
            assert_eq!(public_name(name).as_deref(), Some(name));
        }
        for name in ["", " \n", "alice@example.com", "example.ts.net", "Home (tail1234.ts.net)", "пример.рф"] {
            assert_eq!(public_name(name), None, "{name:?}");
        }
        assert_eq!(public_name("a\nb").as_deref(), Some("a b"));
        assert_eq!(public_name(&"x".repeat(500)).unwrap().len(), 48);

        let mut account = with_exit_node("n1", &["n1"]);
        account.user = "alice@example.com".into();
        account.node = Some(Node { name: "laptop.example.ts.net".into(), ..Node::default() });
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for what in [
                What::Login,
                What::KeyExpiresSoon,
                What::KeyExpired,
                What::Stopped,
                What::ExitNodeGone,
                What::ExitNodeGoneDirect,
                What::ExitNodeBack,
                What::KillSwitchBlocks,
                What::KillSwitchDone,
                What::Files(2),
                What::Admin(2),
            ] {
                let event = Event::new(&account, what);
                assert_eq!(event.title(), "Home");
                let text = event.title() + &event.body(&i18n);
                for private in ["alice", "example", "laptop", "n1"] {
                    assert!(!text.contains(private), "{text}");
                }
            }
        }
        account.name = account.user.clone();
        assert_eq!(Event::new(&account, What::Login).title(), "TailSocks");
    }

    /// A name that may be an address is not shown, nor is anything that waits.
    #[test]
    fn checks_tell_each_news_once() {
        use tailsocks_backend::Snapshot;
        use tailsocks_backend::protocol::admin_checks::Found;
        let mut watch = Watch::default();
        let mut wanted = Notifications { on: true, ..Notifications::default() };
        let mut step = |link: &Link, wanted: &Notifications, all: &[(&str, &str, i64, i64)]| {
            let found = all.iter().map(|(profile, name, news, waiting)| Found {
                profile: (*profile).into(),
                name: (*name).into(),
                news: *news,
                waiting: *waiting,
            });
            let snapshot = Arc::new(Snapshot { admin: found.collect(), ..Snapshot::default() });
            let view = View { link: link.clone(), snapshot };
            let events = watch.step(&view, Instant::now(), 0, wanted, |_, _| false);
            events.iter().map(|e| format!("{} {}", e.title(), e.body(&I18n::new(Some("en"))))).collect::<Vec<_>>()
        };
        let on = &Link::Connected;
        assert!(step(on, &wanted, &[("p1", "Work", 3, 5)]).is_empty(), "the first state");
        let told = step(on, &wanted, &[("p1", "Work", 4, 5), ("p2", "bob@example.com", 7, 1)]);
        assert!(told.len() == 1 && told[0].starts_with("Work ") && told[0].contains('5'), "{told:?}");
        let told = step(on, &wanted, &[("p1", "Work", 4, 6), ("p2", "bob@example.com", 8, 1)]);
        assert!(told.len() == 1 && told[0].starts_with("TailSocks ") && !told[0].contains("bob"), "{told:?}");
        assert!(step(on, &wanted, &[("p1", "Work", 5, 0)]).is_empty(), "nothing waits");
        assert!(step(on, &wanted, &[("p1", "Work", 0, 1)]).is_empty(), "the layer is new");
        wanted.admin = false;
        assert!(step(on, &wanted, &[("p1", "Work", 1, 1)]).is_empty());
        wanted.admin = true;
        assert!(step(on, &wanted, &[("p1", "Work", 1, 1)]).is_empty(), "it was before");
        step(&Link::Connecting, &wanted, &[]);
        assert!(step(on, &wanted, &[("p1", "Work", 9, 1)]).is_empty(), "the first state again");
        assert_eq!(step(on, &wanted, &[("p1", "Work", 10, 1)]).len(), 1, "CONTROL");
    }

    #[test]
    fn a_click_leads_to_the_right_page() {
        let event = |what| Event::new(&account(), what);
        assert_eq!(event(What::Login).page(), Page::Accounts);
        assert_eq!(event(What::Admin(1)).page(), Page::Accounts);
        assert_eq!((event(What::Admin(1)).target(), event(What::Login).target()), ("", "a1"));
        assert_eq!(event(What::ExitNodeGone).page(), Page::ExitNodes);
        assert_eq!(event(What::ExitNodeGoneDirect).page(), Page::ExitNodes);
        assert_eq!(event(What::ExitNodeGone).key(), event(What::ExitNodeBack).key(), "the second replaces the first");
        assert_eq!(event(What::ExitNodeGoneDirect).key(), event(What::ExitNodeBack).key());
        assert_ne!(event(What::Stopped).key(), event(What::Login).key());
    }
}
