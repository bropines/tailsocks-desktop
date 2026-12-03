//! The quick toggles in the shell: what they ask the layer while the popover
//! is open, and what a click does. A click is done only if the toggle offers
//! the same now, because the popover may show what is no longer so. Nothing
//! is asked while the popover is closed.

use std::collections::{BTreeMap, BTreeSet};
use std::sync::{Arc, Mutex};

use serde::de::DeserializeOwned;
use tailsocks_backend::{Call, Error, Link};

use super::chosen::{Chosen, Kind};
use super::model::{self, Act, Data, Grid, Inputs, Place, Tile};
use crate::errors::Failure;
use crate::experimental::Feature;
use crate::home::tiles::SystemProxy;
use crate::links::Target;
use crate::screens::tun;
use crate::shell::{Event, Shell, Wish};

/// What the user did in the popover's toggles.
#[derive(Clone, Debug, PartialEq)]
pub enum Click {
    /// After the popover's question, where the toggle has one.
    Do(Kind, Act),
    /// The full page: right click, long press, or a toggle that needs it.
    Open(Kind),
    /// The new list of toggles.
    Edit(Vec<Kind>),
    /// The account of the toggles; empty for all of them.
    Scope(String),
}

#[derive(Default)]
struct Shared {
    data: Data,
    /// The questions that have no answer yet, by [`key`].
    asking: BTreeSet<String>,
}

#[derive(Default)]
pub struct Toggles {
    shared: Arc<Mutex<Shared>>,
    /// How many calls of each toggle still run.
    running: BTreeMap<Kind, usize>,
    errors: BTreeMap<Kind, Failure>,
    /// The snapshot that was asked about last.
    asked: Option<u64>,
    /// The popover is open: only then is anything asked.
    open: bool,
}

/// Where an answer goes.
#[derive(Clone)]
enum Key {
    Tun,
    Pac(String),
    Trusted(String),
}

fn key(key: &Key) -> String {
    match key {
        Key::Tun => "tun".into(),
        Key::Pac(id) => format!("pac {id}"),
        Key::Trusted(id) => format!("trusted {id}"),
    }
}

fn parse<T: DeserializeOwned>(result: Result<serde_json::Value, Error>) -> Result<T, Failure> {
    let value = result.map_err(Failure::from)?;
    serde_json::from_value(value).map_err(|e| Failure::from(e.to_string()))
}

impl Toggles {
    /// Forgets what was asked: the popover closed, and the next one asks anew.
    pub fn closed(&mut self) {
        (self.asked, self.open) = (None, false);
        self.shared.lock().unwrap().data = Data::default();
    }

    pub fn is_open(&self) -> bool {
        self.open
    }

    pub fn data(&self) -> Data {
        self.shared.lock().unwrap().data.clone()
    }
}

/// The settings of the toggles.
pub fn chosen(shell: &Shell) -> Chosen {
    shell.general.settings().quick_toggles
}

/// The tiles as they are now.
pub fn grid(shell: &Shell) -> Grid {
    let (view, chosen, data) = (shell.backend.view(), chosen(shell), shell.toggles.data());
    let running: BTreeSet<Kind> = shell.toggles.running.keys().copied().collect();
    let mut switches = shell.general.settings().experimental;
    if shell.general.is_demo() {
        // A demo shows everything, as its pages do.
        for feature in [Feature::Tun, Feature::Lan, Feature::ByeDpi, Feature::Agents] {
            switches.set(feature, true);
        }
    }
    let inputs = Inputs {
        view: &view,
        chosen: &chosen,
        switches,
        tun_here: tun::available(&shell.backend),
        data: &data,
        system_proxy: SystemProxy::of(&shell.apps),
        running: &running,
        errors: &shell.toggles.errors,
        menu_busy: shell.busy(),
    };
    model::grid(&inputs, &shell.i18n)
}

fn tile(shell: &Shell, kind: Kind) -> Option<Tile> {
    grid(shell).tiles.into_iter().find(|tile| tile.kind == kind)
}

/// The popover has opened.
pub fn opened(shell: &mut Shell) {
    shell.toggles.open = true;
    refresh(shell, true);
}

/// Asks the layer what the chosen toggles need and the snapshot does not
/// have: once when the popover opens (`again`), then after a change of the
/// snapshot. Only while it is open.
pub fn refresh(shell: &mut Shell, again: bool) {
    let view = shell.backend.view();
    if !shell.toggles.open || view.link != Link::Connected {
        return;
    }
    if !again && shell.toggles.asked == Some(view.snapshot.seq) {
        return;
    }
    shell.toggles.asked = Some(view.snapshot.seq);
    let chosen = chosen(shell);
    let kinds = chosen.kinds();
    let mut wanted: Vec<(Key, Call)> = Vec::new();
    if kinds.contains(&Kind::Mode) && tun::available(&shell.backend) {
        wanted.push((Key::Tun, Call::TunStatus {}));
    }
    for account in model::targets(&view.snapshot.accounts, &chosen) {
        let id = account.id.clone();
        if kinds.contains(&Kind::Pac) {
            wanted.push((Key::Pac(id.clone()), Call::Pac { id: id.clone() }));
        }
        if kinds.contains(&Kind::Trusted) {
            wanted.push((Key::Trusted(id.clone()), Call::TrustedNetwork { id }));
        }
    }
    for (place, call) in wanted {
        if !shell.toggles.shared.lock().unwrap().asking.insert(key(&place)) {
            continue; // its answer is still on its way
        }
        let (shared, events) = (shell.toggles.shared.clone(), shell.events.clone());
        shell.backend.call(
            call,
            Box::new(move |result| {
                let mut shared = shared.lock().unwrap();
                shared.asking.remove(&key(&place));
                let data = &mut shared.data;
                match place {
                    Key::Tun => data.tun = Some(parse(result)),
                    Key::Pac(id) => drop(data.pac.insert(id, parse(result))),
                    Key::Trusted(id) => drop(data.trusted.insert(id, parse(result))),
                }
                drop(shared);
                events.wake();
            }),
        );
    }
}

/// A click in the popover. The window may have to do something.
pub fn click(shell: &mut Shell, click: Click) -> Option<Wish> {
    match click {
        Click::Edit(kinds) => {
            shell.general.change(|s| s.quick_toggles = s.quick_toggles.with(&kinds));
            refresh(shell, true);
            None
        }
        Click::Scope(account) => {
            shell.general.change(|s| s.quick_toggles.account = account);
            refresh(shell, true);
            None
        }
        Click::Open(kind) => {
            let open = tile(shell, kind)?.open;
            let (page, account, target) = match open {
                Place::Page(page, account) => (page, account, None),
                Place::Setting(title, account) => (crate::ui::Page::Settings, account, Some(Target::Setting(title))),
                Place::Category(title, account) => (crate::ui::Page::Settings, account, Some(Target::Category(title))),
            };
            shell.link = target.or(shell.link.take());
            Some(Wish::Show(Some((page, account))))
        }
        Click::Do(kind, act) => {
            shell.notices.retain(|notice| !notice.is("quick-not-now"));
            if !tile(shell, kind).is_some_and(|tile| tile.offers(&act)) {
                shell.notice("quick-not-now", "");
                return Some(Wish::Show(None));
            }
            run(shell, kind, act)
        }
    }
}

fn run(shell: &mut Shell, kind: Kind, act: Act) -> Option<Wish> {
    shell.toggles.errors.remove(&kind);
    match act {
        Act::Menu(command) => shell.ask(command),
        Act::Send => Some(Wish::Send),
        Act::Calls(calls) => {
            for call in calls {
                *shell.toggles.running.entry(kind).or_default() += 1;
                let events = shell.events.clone();
                let reply = move |result: Result<serde_json::Value, Error>| {
                    events.send(Event::ToggleDone(kind, result.map(drop).map_err(Failure::from)));
                };
                shell.backend.call(call, Box::new(reply));
            }
            None
        }
        Act::RestoreSystemProxy => {
            let proxy = shell.apps.system_proxy.clone()?;
            *shell.toggles.running.entry(kind).or_default() += 1;
            let (events, failed) = (shell.events.clone(), shell.i18n.t("apps-system-not-done"));
            // It changes the system's settings, which may take a while.
            std::thread::spawn(move || {
                let result = proxy.restore().map_err(|_| Failure::from(failed));
                events.send(Event::ToggleDone(kind, result));
            });
            None
        }
    }
}

/// The answer to a call of a toggle.
pub fn done(shell: &mut Shell, kind: Kind, result: Result<(), Failure>) {
    if let Some(running) = shell.toggles.running.get_mut(&kind) {
        *running -= 1;
        if *running == 0 {
            shell.toggles.running.remove(&kind);
        }
    }
    if let Err(why) = result {
        shell.toggles.errors.insert(kind, why);
    }
    refresh(shell, true); // what it has become
}

#[cfg(test)]
#[path = "run_tests.rs"]
mod tests;
