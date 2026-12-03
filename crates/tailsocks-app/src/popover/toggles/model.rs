//! What each quick toggle shows and what a click on it does. Everything comes
//! from the snapshot, the answers of the layer that the popover asked while it
//! was open, and the app's own record; nothing from what was clicked. A click
//! sends exactly what the page of the setting sends, and where that page asks
//! something first, the popover asks the same, or the page opens.

use std::collections::{BTreeMap, BTreeSet};
use std::fmt;

use tailsocks_backend::protocol::{Options, Pac, TrustedNetwork, Tun};
use tailsocks_backend::{Account, Call, View};

use super::chosen::{Chosen, Kind};
use crate::design::{Icon, Tone};
use crate::errors::Failure;
use crate::experimental::{Feature, Switches};
use crate::home::info::Mode;
use crate::home::mode::{ModeCall, change, mode_switch};
use crate::home::tiles::SystemProxy;
use crate::i18n::I18n;
use crate::screens::settings::{byedpi, dns_bridge};
use crate::screens::{lan, protection, tun};
use crate::tray::{self, Busy, Command};
use crate::ui::Page;

/// What the layer answered while the popover was open. `None` before the
/// first answer, which is not "off".
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Data {
    pub tun: Option<Result<Tun, Failure>>,
    /// By the ID of the account.
    pub pac: BTreeMap<String, Result<Pac, Failure>>,
    pub trusted: BTreeMap<String, Result<TrustedNetwork, Failure>>,
}

/// Everything the tiles are made from.
pub struct Inputs<'a> {
    pub view: &'a View,
    pub chosen: &'a Chosen,
    pub switches: Switches,
    /// [`tun::available`]: this system and layer have TUN at all.
    pub tun_here: bool,
    pub data: &'a Data,
    pub system_proxy: SystemProxy,
    /// The toggles whose call still runs.
    pub running: &'a BTreeSet<Kind>,
    /// Of the last change of each toggle, until the next one.
    pub errors: &'a BTreeMap<Kind, Failure>,
    /// The calls of the tray menu that still run.
    pub menu_busy: &'a Busy,
}

/// What a toggle does after the click, and the popover's own question.
#[derive(Clone)]
pub enum Act {
    /// The same calls as the page, one per account. The system's own
    /// confirmation is asked where the page has it, see [`crate::confirm`].
    Calls(Vec<Call>),
    /// A command of the tray menu, which the shell checks against the menu.
    Menu(Command),
    /// The window for sending files.
    Send,
    /// Puts back the system's own proxy settings, as the button on the page.
    RestoreSystemProxy,
}

fn json(calls: &[Call]) -> Vec<serde_json::Value> {
    calls.iter().map(|call| serde_json::to_value(call).unwrap_or_default()).collect()
}

impl PartialEq for Act {
    fn eq(&self, other: &Act) -> bool {
        match (self, other) {
            (Act::Calls(a), Act::Calls(b)) => json(a) == json(b),
            (Act::Menu(a), Act::Menu(b)) => a == b,
            (Act::Send, Act::Send) | (Act::RestoreSystemProxy, Act::RestoreSystemProxy) => true,
            _ => false,
        }
    }
}

impl fmt::Debug for Act {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Act::Calls(calls) => write!(f, "Calls({:?})", json(calls)),
            Act::Menu(command) => write!(f, "Menu({command:?})"),
            Act::Send => f.write_str("Send"),
            Act::RestoreSystemProxy => f.write_str("RestoreSystemProxy"),
        }
    }
}

/// The question of the page, with its texts.
#[derive(Clone, Debug, PartialEq)]
pub struct Question {
    pub title: String,
    pub texts: Vec<String>,
    pub yes: String,
    /// It turns a protection off or ends something.
    pub danger: bool,
}

/// What a click on a tile does.
#[derive(Clone, Debug, PartialEq)]
pub enum Press {
    /// Nothing, for this reason.
    None(String),
    Act(Act),
    /// Only after the user's yes in the popover.
    Ask(Question, Act),
    /// A list to choose from.
    Choose(Vec<Choice>),
    /// The page of the setting, because it asks or chooses something that
    /// the popover does not, or an experiment has to be turned on first.
    Open,
}

#[derive(Clone, Debug, PartialEq)]
pub struct Choice {
    pub text: String,
    pub chosen: bool,
    /// Never [`Press::Choose`].
    pub press: Press,
}

/// Where the full page of a toggle is, with the account it is about.
#[derive(Clone, Debug, PartialEq)]
pub enum Place {
    Page(Page, String),
    /// A setting by its title.
    Setting(&'static str, String),
    /// A category of the settings by its title.
    Category(&'static str, String),
}

#[derive(Clone, Debug, PartialEq)]
pub struct Tile {
    pub kind: Kind,
    pub title: String,
    pub icon: Icon,
    pub tone: Tone,
    pub line: String,
    /// `None` is not known, or nothing to switch.
    pub on: Option<bool>,
    /// It cannot be used here or now, for the reason in its line.
    pub greyed: bool,
    pub press: Press,
    /// Right click or a long press.
    pub open: Place,
    /// Of the last change, in the user's language.
    pub error: Option<String>,
}

impl Tile {
    /// Whether a click may do `act` now.
    pub fn offers(&self, act: &Act) -> bool {
        let offers = |press: &Press| match press {
            Press::Act(a) | Press::Ask(_, a) => a == act,
            _ => false,
        };
        match &self.press {
            Press::Choose(choices) => choices.iter().any(|choice| offers(&choice.press)),
            press => offers(press),
        }
    }
}

/// The choice of the account for the toggles that belong to one.
#[derive(Clone, Debug, Default, PartialEq)]
pub struct Scope {
    /// Empty is all of them.
    pub chosen: String,
    /// Only with more than one account: all of them first, with "".
    pub choices: Vec<(String, String)>,
}

#[derive(Clone, Debug, Default, PartialEq)]
pub struct Grid {
    pub tiles: Vec<Tile>,
    pub scope: Scope,
}

/// The accounts that the toggles are about.
pub fn targets<'a>(accounts: &'a [Account], chosen: &Chosen) -> Vec<&'a Account> {
    match accounts.iter().find(|a| a.id == chosen.account) {
        Some(one) => vec![one],
        None => accounts.iter().collect(),
    }
}

pub fn grid(inputs: &Inputs, i18n: &I18n) -> Grid {
    let accounts = &inputs.view.snapshot.accounts;
    let mut chosen = inputs.chosen.account.clone();
    if !accounts.iter().any(|a| a.id == chosen) {
        chosen.clear();
    }
    let mut choices = Vec::new();
    if accounts.len() > 1 {
        choices.push((String::new(), i18n.t("traypop-qt-all")));
        choices.extend(accounts.iter().map(|a| (a.id.clone(), tray::short(&a.name, tray::MAX_NAME))));
    }
    let tiles = inputs.chosen.kinds().into_iter().map(|kind| tile(inputs, i18n, kind)).collect();
    Grid { tiles, scope: Scope { chosen, choices } }
}

pub fn icon(kind: Kind) -> Icon {
    match kind {
        Kind::KillSwitch => Icon::Shield,
        Kind::Mode => Icon::Tunnel,
        Kind::ExitNode => Icon::Exit,
        Kind::SendFile => Icon::Send,
        Kind::Lan => Icon::Widen,
        Kind::DnsBridge => Icon::Search,
        Kind::ByeDpi => Icon::Filter,
        Kind::Pac => Icon::File,
        Kind::Trusted => Icon::Lock,
        Kind::Agents => Icon::Plug,
        Kind::SystemProxy => Icon::Settings,
    }
}

/// The experiment of a toggle, and the title of its switch.
fn experiment(kind: Kind) -> Option<(Feature, &'static str)> {
    match kind {
        Kind::Mode => Some((Feature::Tun, "exp-tun")),
        Kind::Lan => Some((Feature::Lan, "exp-lan")),
        Kind::ByeDpi => Some((Feature::ByeDpi, "exp-byedpi")),
        Kind::Agents => Some((Feature::Agents, "exp-agents")),
        _ => None,
    }
}

/// Something of the experiment is in use, so the toggle stays, as its page does.
fn in_use(inputs: &Inputs, kind: Kind) -> bool {
    let accounts = &inputs.view.snapshot.accounts;
    match kind {
        Kind::Mode => {
            matches!(&inputs.data.tun, Some(Ok(tun)) if tun.status.as_ref().is_some_and(|s| s.enabled || s.hev.as_ref().is_some_and(|h| h.enabled)))
        }
        Kind::Lan => accounts.iter().any(|a| a.lan.is_some()),
        Kind::ByeDpi => accounts.iter().any(|a| a.options.byedpi),
        Kind::Agents => inputs.view.snapshot.agents.as_ref().is_some_and(|agents| agents.tokens > 0),
        _ => false,
    }
}

fn place(inputs: &Inputs, kind: Kind) -> Place {
    let accounts = &inputs.view.snapshot.accounts;
    let one = match targets(accounts, inputs.chosen).as_slice() {
        [one] => one.id.clone(),
        _ => String::new(),
    };
    match kind {
        Kind::KillSwitch => Place::Setting("protection-kill-switch", one),
        Kind::Mode if inputs.tun_here => Place::Page(Page::Tun, one),
        Kind::Mode => Place::Category("settings-tun", one),
        Kind::ExitNode => Place::Page(Page::ExitNodes, one),
        Kind::SendFile => Place::Page(Page::Files, one),
        Kind::Lan => Place::Setting("lan-title", one),
        Kind::DnsBridge => Place::Setting("dnsb-on", one),
        Kind::ByeDpi => Place::Setting("byedpi", one),
        Kind::Pac | Kind::Trusted => Place::Category("settings-connection", one),
        Kind::Agents => Place::Category("agents-title", one),
        Kind::SystemProxy => Place::Page(Page::Apps, one),
    }
}

/// A tile without its title, icon, place and error.
struct Shown {
    tone: Tone,
    line: String,
    on: Option<bool>,
    greyed: bool,
    press: Press,
}

impl Shown {
    fn new(tone: Tone, line: String, on: Option<bool>, press: Press) -> Shown {
        Shown { tone, line, on, greyed: false, press }
    }

    /// Cannot be used: the line says why.
    fn greyed(line: String) -> Shown {
        Shown { tone: Tone::Plain, press: Press::None(line.clone()), line, on: None, greyed: true }
    }

    fn unknown(line: String) -> Shown {
        Shown::new(Tone::Unknown, line.clone(), None, Press::None(line))
    }
}

pub fn tile(inputs: &Inputs, i18n: &I18n, kind: Kind) -> Tile {
    let mut shown = shown(inputs, i18n, kind);
    let mut open = place(inputs, kind);
    if let Some((feature, title)) = experiment(kind)
        && !inputs.switches.is_on(feature)
        && !in_use(inputs, kind)
        && !(kind == Kind::Mode && !inputs.tun_here)
    {
        shown = Shown { press: Press::Open, ..Shown::greyed(i18n.t("traypop-qt-experimental")) };
        open = Place::Setting(title, String::new());
    }
    if inputs.running.contains(&kind) && !shown.greyed {
        shown.press = Press::None(i18n.t("traypop-busy"));
        shown.tone = Tone::Busy;
    }
    Tile {
        kind,
        title: i18n.t(&kind.title()),
        icon: icon(kind),
        tone: shown.tone,
        line: shown.line,
        on: shown.on,
        greyed: shown.greyed,
        press: shown.press,
        open,
        error: inputs.errors.get(&kind).map(|e| e.reason(i18n)),
    }
}

fn shown(inputs: &Inputs, i18n: &I18n, kind: Kind) -> Shown {
    if kind == Kind::SystemProxy {
        return system_proxy(inputs, i18n); // the app's own, without the layer
    }
    if kind == Kind::Mode && !inputs.tun_here {
        return Shown::greyed(i18n.t("traypop-qt-tun-none"));
    }
    if let Some((_, text, _)) = tray::broken(&inputs.view.link) {
        return Shown::unknown(i18n.t(text)); // nothing is current
    }
    let accounts = &inputs.view.snapshot.accounts;
    let targets = targets(accounts, inputs.chosen);
    match kind {
        Kind::KillSwitch => each(i18n, &targets, |a| kill_switch(i18n, a)),
        Kind::ByeDpi => each(i18n, &targets, |a| bye_dpi(i18n, a)),
        Kind::Lan => each(i18n, &targets, |a| lan_one(i18n, a)),
        Kind::Pac => each(i18n, &targets, |a| pac(i18n, inputs.data.pac.get(&a.id), a)),
        Kind::Trusted => each(i18n, &targets, |a| trusted(i18n, inputs.data.trusted.get(&a.id), a)),
        Kind::Mode => match targets.as_slice() {
            [one] => mode(inputs, i18n, one),
            [] => Shown::greyed(i18n.t("traypop-qt-no-accounts")),
            _ => Shown::greyed(i18n.t("traypop-qt-one-account")),
        },
        Kind::ExitNode => match targets.as_slice() {
            [one] => exit_node(inputs, i18n, one),
            [] => Shown::greyed(i18n.t("traypop-qt-no-accounts")),
            _ => Shown::greyed(i18n.t("traypop-qt-one-account")),
        },
        Kind::SendFile => send_file(i18n, accounts),
        Kind::DnsBridge => dns_bridge_tile(inputs, i18n),
        Kind::Agents => agents(inputs, i18n),
        Kind::SystemProxy => unreachable!(),
    }
}

/// The change of one account to the opposite of its state.
enum Change {
    Call(Box<Call>),
    /// Only the page can do it.
    Page,
}

/// The state of one account for a switch.
struct One {
    on: Option<bool>,
    tone: Tone,
    line: String,
    change: Change,
}

/// One account as it is, several in one line: all on, all off, or how many.
/// A click turns all off if all are on, else turns on those that are off.
fn each(i18n: &I18n, targets: &[&Account], one: impl Fn(&Account) -> One) -> Shown {
    let all: Vec<One> = targets.iter().map(|a| one(a)).collect();
    if all.is_empty() {
        return Shown::greyed(i18n.t("traypop-qt-no-accounts"));
    }
    if let Some(unknown) = all.iter().find(|one| one.on.is_none()) {
        let line = if all.len() == 1 { unknown.line.clone() } else { i18n.t("traypop-qt-unknown") };
        return Shown::new(Tone::Unknown, line.clone(), None, Press::None(line));
    }
    let on = all.iter().filter(|one| one.on == Some(true)).count();
    let every = on == all.len();
    let changes = all.iter().filter(|one| every || one.on == Some(false)).map(|one| &one.change);
    let mut calls = Vec::new();
    let mut page = false;
    for change in changes {
        match change {
            Change::Call(call) => calls.push((**call).clone()),
            Change::Page => page = true,
        }
    }
    let press = if page { Press::Open } else { Press::Act(Act::Calls(calls)) };
    if let [single] = all.as_slice() {
        return Shown::new(single.tone, single.line.clone(), single.on, press);
    }
    let (tone, line) = match on {
        0 => (Tone::Idle, i18n.t("traypop-qt-off")),
        _ if every => (Tone::Good, i18n.t("traypop-qt-on")),
        _ => (Tone::Warn, i18n.tf("traypop-qt-some", &[("on", on.into()), ("total", all.len().into())])),
    };
    Shown::new(tone, line, Some(every), press)
}

fn kill_switch(i18n: &I18n, a: &Account) -> One {
    let on = a.options.kill_switch;
    let (tone, text) = protection::short(a, true);
    let new = Options { kill_switch: !on, ..a.options.clone() };
    let change = protection::options_call(a, &new).map_or(Change::Page, |call| Change::Call(Box::new(call)));
    One { on: Some(on), tone, line: i18n.t(text), change }
}

fn bye_dpi(i18n: &I18n, a: &Account) -> One {
    let (tone, line, _) = byedpi::state(i18n, a);
    let on = a.byedpi.as_ref().map(|_| a.options.byedpi);
    let change =
        on.and_then(|on| byedpi::switch_call(a, !on)).map_or(Change::Page, |call| Change::Call(Box::new(call)));
    One { on, tone, line, change }
}

fn lan_one(i18n: &I18n, a: &Account) -> One {
    let (tone, line) = lan::summary(i18n, a, true);
    // Only a layer that says so is off.
    let on = if a.lan.is_some() { Some(true) } else { a.lan_known.then_some(false) };
    // Opening needs the page: it shows the addresses and asks.
    let change = match on {
        Some(true) => lan::close_open(a).map_or(Change::Page, |call| Change::Call(Box::new(call))),
        _ => Change::Page,
    };
    One { on, tone, line, change }
}

fn pac(i18n: &I18n, answer: Option<&Result<Pac, Failure>>, a: &Account) -> One {
    let unknown = |line| One { on: None, tone: Tone::Unknown, line, change: Change::Page };
    let p = match answer {
        None => return unknown(i18n.t("traypop-qt-asking")),
        Some(Err(why)) => return unknown(why.reason(i18n)),
        Some(Ok(p)) => p,
    };
    let call = Call::SetPac { id: a.id.clone(), on: Some(!p.on), domains: None, cgnat: None };
    let (tone, line) = match (p.on, p.problem.is_empty()) {
        (_, false) => (Tone::Bad, p.problem.clone()),
        (true, true) => (Tone::Good, i18n.t("traypop-qt-on")),
        (false, true) => (Tone::Idle, i18n.t("traypop-qt-off")),
    };
    One { on: Some(p.on), tone, line, change: Change::Call(Box::new(call)) }
}

fn trusted(i18n: &I18n, answer: Option<&Result<TrustedNetwork, Failure>>, a: &Account) -> One {
    let unknown = |line| One { on: None, tone: Tone::Unknown, line, change: Change::Page };
    let n = match answer {
        None => return unknown(i18n.t("traypop-qt-asking")),
        Some(Err(why)) => return unknown(why.reason(i18n)),
        Some(Ok(n)) => n,
    };
    let call = Call::SetTrustedNetwork { id: a.id.clone(), on: Some(!n.on), networks: None };
    // The same words as the page.
    let (tone, line) = match () {
        _ if !n.problem.is_empty() => (Tone::Bad, n.problem.clone()),
        _ if !n.action_problem.is_empty() => (Tone::Bad, n.action_problem.clone()),
        _ if !n.on => (Tone::Idle, i18n.t("traypop-qt-off")),
        _ if n.key.is_empty() => (Tone::Unknown, i18n.t("trusted-unknown")),
        _ if n.trusted => (Tone::Good, i18n.t("trusted-current-yes")),
        _ => (Tone::Good, i18n.t("trusted-current-no")),
    };
    One { on: Some(n.on), tone, line, change: Change::Call(Box::new(call)) }
}

/// The question of the TUN page before native TUN goes on or off.
fn tun_question(i18n: &I18n, on: bool) -> Question {
    let [title, what, yes] = if on {
        ["tun-ask-on", "tun-ask-on-text", "tun-on"]
    } else {
        ["tun-ask-off", "tun-ask-off-text", "tun-ask-off-confirm"]
    }
    .map(|id| i18n.t(id));
    let mut texts = vec![what];
    if on {
        texts.push(i18n.t("tun-reachable"));
    }
    Question { title, texts, yes, danger: !on }
}

/// The same choices as the mode switch of the home page.
fn mode(inputs: &Inputs, i18n: &I18n, a: &Account) -> Shown {
    let tun = match &inputs.data.tun {
        None => return Shown::new(Tone::Busy, i18n.t("traypop-qt-asking"), None, Press::None(String::new())),
        Some(Err(why)) => return Shown::unknown(why.reason(i18n)),
        Some(Ok(tun)) => tun,
    };
    let accounts = &inputs.view.snapshot.accounts;
    let name = |id: &str| accounts.iter().find(|a| a.id == id).map(|a| a.name.clone());
    let Some(switch) = mode_switch(Some(tun), &a.id, name) else {
        return Shown::greyed(i18n.t("traypop-qt-tun-absent"));
    };
    let why = switch.why.map(|why| i18n.tf(why.text(), &[("name", switch.holder.clone().into())]));
    let choices = switch
        .offered
        .iter()
        .map(|&to| {
            let press = match change(&switch, &a.id, to) {
                None => Press::None(why.clone().unwrap_or_default()),
                Some(call @ ModeCall::NativeOn) => Press::Ask(tun_question(i18n, true), Act::Calls(vec![call.call()])),
                Some(call @ ModeCall::NativeOff) if !tun::state::no_block(Some(tun)) => {
                    Press::Ask(tun_question(i18n, false), Act::Calls(vec![call.call()]))
                }
                Some(call) => Press::Act(Act::Calls(vec![call.call()])),
            };
            Choice { text: i18n.t(to.text()), chosen: switch.current == Some(to), press }
        })
        .collect();
    let (tone, line) = match switch.current {
        None => (Tone::Unknown, why.unwrap_or_else(|| i18n.t("traypop-qt-unknown"))),
        Some(Mode::Proxy) => (Tone::Idle, i18n.t(Mode::Proxy.text())),
        Some(mode) => (Tone::Good, i18n.t(mode.text())),
    };
    let on = switch.current.map(|mode| mode != Mode::Proxy);
    Shown::new(tone, line, on, Press::Choose(choices))
}

/// The same choices as the tray menu, with the same commands.
fn exit_node(inputs: &Inputs, i18n: &I18n, a: &Account) -> Shown {
    let menu = tray::account_menu(a, i18n, inputs.menu_busy);
    let Some(exit) = menu.exit else { return Shown::greyed(i18n.t("traypop-qt-exit-none")) };
    let blocked = Press::None(i18n.t("traypop-busy"));
    let press = |command: &Command| if exit.enabled { Press::Act(Act::Menu(command.clone())) } else { blocked.clone() };
    let mut choices: Vec<Choice> = exit
        .choices
        .iter()
        .map(|(text, command, chosen)| Choice { text: text.clone(), chosen: *chosen, press: press(command) })
        .collect();
    if let Some(all) = &exit.all {
        let press = if all.enabled { Press::Act(Act::Menu(all.command.clone())) } else { blocked.clone() };
        choices.push(Choice { text: all.text.clone(), chosen: false, press });
    }
    let current = exit.choices.iter().find(|(_, _, chosen)| *chosen);
    let on = current.map(|(_, command, _)| !matches!(command, Command::ExitNode(_, node) if node.is_empty()));
    let line = current.map_or_else(|| i18n.t("traypop-qt-unknown"), |(text, _, _)| text.clone());
    let tone = match on {
        Some(true) => Tone::Good,
        Some(false) => Tone::Idle,
        None => Tone::Unknown,
    };
    Shown::new(tone, line, on, Press::Choose(choices))
}

fn send_file(i18n: &I18n, accounts: &[Account]) -> Shown {
    if !accounts.iter().any(super::super::model::connected) {
        return Shown::greyed(i18n.t("traypop-qt-send-none"));
    }
    Shown::new(Tone::Plain, i18n.t("traypop-qt-send"), None, Press::Act(Act::Send))
}

fn dns_bridge_tile(inputs: &Inputs, i18n: &I18n) -> Shown {
    let Some(bridge) = &inputs.view.snapshot.dns_bridge else {
        return Shown::unknown(i18n.t("dnsb-unknown")); // an older layer
    };
    let (tone, line) = dns_bridge::state(i18n, bridge);
    // Without an account the page has to choose one first.
    let press = dns_bridge::switch_call(bridge, &inputs.view.snapshot.accounts, !bridge.on)
        .map_or(Press::Open, |call| Press::Act(Act::Calls(vec![call])));
    Shown::new(tone, line, Some(bridge.on), press)
}

fn agents(inputs: &Inputs, i18n: &I18n) -> Shown {
    let Some(agents) = &inputs.view.snapshot.agents else {
        return Shown::unknown(i18n.t("traypop-qt-unknown")); // an older layer
    };
    if !agents.problem.is_empty() {
        return Shown::new(Tone::Bad, agents.problem.clone(), None, Press::Open);
    }
    if agents.tokens == 0 {
        // A token is made on the page, with its form and its confirmation.
        return Shown::new(Tone::Idle, i18n.t("traypop-qt-off"), Some(false), Press::Open);
    }
    let question = Question {
        title: i18n.t("agents-end-question"),
        texts: vec![i18n.t("agents-end-what")],
        yes: i18n.t("agents-end-yes"),
        danger: true,
    };
    let line = i18n.tf("traypop-qt-agents-on", &[("tokens", agents.tokens.into())]);
    Shown::new(Tone::Good, line, Some(true), Press::Ask(question, Act::Calls(vec![Call::AgentsEnd {}])))
}

fn system_proxy(inputs: &Inputs, i18n: &I18n) -> Shown {
    match &inputs.system_proxy {
        SystemProxy::NotHere => Shown::greyed(i18n.t("apps-system-only-default")),
        SystemProxy::Unknown => Shown::new(Tone::Unknown, i18n.t("traypop-qt-unknown"), None, Press::Open),
        // Turning it on is asked on the page, with its warnings.
        SystemProxy::Off => Shown::new(Tone::Idle, i18n.t("traypop-qt-off"), Some(false), Press::Open),
        SystemProxy::On(id, _) => {
            let accounts = &inputs.view.snapshot.accounts;
            let name = accounts.iter().find(|a| a.id == *id).map_or(id.as_str(), |a| a.name.as_str());
            let line = i18n.tf("traypop-qt-system-on", &[("name", tray::short(name, tray::MAX_NAME).into())]);
            Shown::new(Tone::Good, line, Some(true), Press::Act(Act::RestoreSystemProxy))
        }
    }
}

#[cfg(test)]
#[path = "model_tests.rs"]
mod tests;
