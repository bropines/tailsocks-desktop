//! Hotkeys that work in all programs. None exists until the user chooses its
//! keys in the settings, each for one fixed action, see [`Quick`].
//!
//! The app never sees any other key. It asks the system for exactly these
//! combinations, and the system only tells it that one of them was pressed:
//!
//! - macOS: `RegisterEventHotKey`, which needs no permission, see `mac`.
//! - Windows: `RegisterHotKey`, see `win`.
//! - X11: `XGrabKey`, see `x11`.
//! - Wayland: the portal "GlobalShortcuts", where the desktop asks the user
//!   and may choose other keys, see `portal`. XWayland is no replacement: its
//!   programs only get what is pressed in other programs of XWayland.
//!
//! What was pressed is only passed on as the action. It is never kept or
//! logged. Every combination has at least two modifiers, so none takes the
//! place of typing or of commands such as Ctrl+C.
//!
//! The state is what the system has answered. A hotkey that it refuses, or
//! that it no longer has, is never shown as on. When the app ends in any way,
//! the system removes all of them.

use std::collections::{BTreeMap, BTreeSet};
use std::fmt;
use std::str::FromStr;
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};

use serde::{Deserialize, Deserializer, Serialize};
use serde_json::Value;
use tailsocks_backend::{Account, Link, View};

use crate::design::look::Os;
use crate::quick::Quick;
use crate::tray::Command;

#[cfg(target_os = "macos")]
mod mac;
#[cfg(target_os = "linux")]
mod portal;
#[cfg(windows)]
mod win;
#[cfg(target_os = "linux")]
mod x11;

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, PartialOrd, Ord)]
pub struct Mods {
    pub ctrl: bool,
    pub alt: bool,
    pub shift: bool,
    /// The command key of macOS.
    pub cmd: bool,
}

impl Mods {
    const fn new(ctrl: bool, alt: bool, shift: bool, cmd: bool) -> Mods {
        Mods { ctrl, alt, shift, cmd }
    }

    /// Those that can be chosen. Windows and Linux use their other key for
    /// themselves, and Alt and Shift often change the layout there.
    pub fn choices(os: Os) -> &'static [Mods] {
        const CTRL_ALT: Mods = Mods::new(true, true, false, false);
        const ALL: &[Mods] = &[
            CTRL_ALT,
            Mods::new(true, true, true, false),
            Mods::new(true, false, true, false),
            Mods::new(false, true, false, true),
            Mods::new(true, false, false, true),
            Mods::new(true, true, false, true),
        ];
        if os == Os::Mac { ALL } else { ALL.split_at(3).0 }
    }

    fn all(self) -> [(bool, &'static str); 4] {
        [(self.ctrl, "Ctrl"), (self.alt, "Alt"), (self.shift, "Shift"), (self.cmd, "Cmd")]
    }

    pub fn name(self, os: Os) -> String {
        if os == Os::Mac {
            let symbols = [(self.ctrl, "⌃"), (self.alt, "⌥"), (self.shift, "⇧"), (self.cmd, "⌘")];
            return symbols.iter().filter(|(on, _)| *on).map(|(_, name)| *name).collect();
        }
        let names: Vec<&str> = self.all().iter().filter(|(on, _)| *on).map(|(_, name)| *name).collect();
        names.join("+")
    }
}

/// A letter of the English alphabet, a digit, or F1 to F12.
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
pub enum Key {
    Char(u8),
    F(u8),
}

impl Key {
    pub fn choices() -> impl Iterator<Item = Key> {
        (b'A'..=b'Z').chain(b'0'..=b'9').map(Key::Char).chain((1..=12).map(Key::F))
    }
}

impl fmt::Display for Key {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        match self {
            Key::Char(c) => write!(f, "{}", char::from(*c)),
            Key::F(n) => write!(f, "F{n}"),
        }
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord)]
pub struct Keys {
    pub mods: Mods,
    pub key: Key,
}

impl Keys {
    pub fn name(&self, os: Os) -> String {
        let between = if os == Os::Mac { "" } else { "+" };
        format!("{}{between}{}", self.mods.name(os), self.key)
    }
}

/// As in the file of the settings: "Ctrl+Alt+T".
impl fmt::Display for Keys {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        for (_, name) in self.mods.all().iter().filter(|(on, _)| *on) {
            write!(f, "{name}+")?;
        }
        write!(f, "{}", self.key)
    }
}

/// Only what can be chosen here. The file may come from somewhere else, and
/// one key alone would take it from all other programs.
impl FromStr for Keys {
    type Err = ();

    fn from_str(text: &str) -> Result<Keys, ()> {
        let (_, name) = text.rsplit_once('+').ok_or(())?;
        let key = Key::choices().find(|key| key.to_string() == name).ok_or(())?;
        let mut all = Mods::choices(Os::THIS).iter().map(|mods| Keys { mods: *mods, key });
        all.find(|keys| keys.to_string() == text).ok_or(())
    }
}

/// The keys of each action by its code. "" is none: a missing entry would
/// leave the old one in the file. What is not known here stays there too.
#[derive(Clone, Debug, Default, PartialEq, Serialize)]
pub struct Chosen(BTreeMap<String, String>);

impl<'de> Deserialize<'de> for Chosen {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<Chosen, D::Error> {
        let Value::Object(all) = Value::deserialize(d)? else { return Ok(Chosen::default()) };
        let text = |(code, keys): (String, Value)| Some((code, keys.as_str()?.to_owned()));
        Ok(Chosen(all.into_iter().filter_map(text).collect()))
    }
}

impl Chosen {
    pub fn get(&self, action: &Quick) -> Option<Keys> {
        self.0.get(&action.code())?.parse().ok()
    }

    pub fn set(&mut self, action: &Quick, keys: Option<Keys>) {
        self.0.insert(action.code(), keys.map(|keys| keys.to_string()).unwrap_or_default());
    }
}

/// The actions that can have a hotkey, with the messages of their names. Each
/// is in the tray menu whenever it fits the state of the account.
pub fn actions(account: &Account) -> Vec<(Quick, &'static str)> {
    let id = || account.id.clone();
    let all = [
        (Command::Start(id()), "tray-turn-on"),
        (Command::Connect(id(), true), "tray-connect"),
        (Command::Connect(id(), false), "tray-disconnect"),
    ];
    all.into_iter().filter_map(|(command, name)| Some((Quick::of(&command)?, name))).collect()
}

pub fn show() -> Quick {
    Quick::of(&Command::Show).expect("it has no account")
}

#[derive(Clone, Debug, PartialEq)]
pub enum State {
    /// The system has not answered, or it asks the user.
    Asking,
    /// With what to press, if the system says that.
    On(String),
    /// Another action here has the same keys.
    Same,
    /// Another program or the system has them.
    Taken,
    /// The user has not allowed it in the dialog of the desktop.
    #[cfg_attr(not(target_os = "linux"), allow(dead_code))]
    Refused,
    Failed(String),
}

/// For the settings: what the system has answered. Empty without hotkeys.
#[derive(Default)]
pub struct States(Mutex<Inner>);

#[derive(Default)]
struct Inner {
    /// This app may have hotkeys.
    here: bool,
    /// Of the last request. Answers to earlier ones do not count.
    number: u64,
    states: BTreeMap<String, State>,
    /// The user wants to try it again.
    again: bool,
}

impl States {
    fn lock(&self) -> MutexGuard<'_, Inner> {
        self.0.lock().unwrap_or_else(PoisonError::into_inner)
    }

    pub fn here(&self) -> bool {
        self.lock().here
    }

    pub fn of(&self, action: &Quick) -> Option<State> {
        self.lock().states.get(&action.code()).cloned()
    }

    pub fn try_again(&self) {
        self.lock().again = true;
    }
}

/// Where the system's answers and presses go.
#[derive(Clone)]
pub struct Sink {
    number: u64,
    states: Arc<States>,
    /// Must also wake the window.
    pressed: Arc<dyn Fn(Option<Quick>) + Send + Sync>,
}

impl Sink {
    pub fn set(&self, action: &Quick, state: State) {
        let mut inner = self.states.lock();
        if inner.number == self.number {
            inner.states.insert(action.code(), state);
            drop(inner);
            (self.pressed)(None); // only to show it
        }
    }

    /// Only for one that is on. A press of an older request may still come.
    pub fn press(&self, action: &Quick) {
        let is_on = {
            let inner = self.states.lock();
            inner.number == self.number && matches!(inner.states.get(&action.code()), Some(State::On(_)))
        };
        if is_on {
            (self.pressed)(Some(action.clone()));
        }
    }
}

pub type Wanted = Vec<(Quick, Keys)>;

pub trait System {
    /// Registers exactly these and nothing else: all earlier ones are removed
    /// first. It answers for each of them, now or later. `names` are only for
    /// a dialog of the desktop.
    fn register(&mut self, wanted: &Wanted, names: Vec<String>, sink: Sink);
}

/// `None` is an unknown system.
pub fn system() -> Option<Box<dyn System>> {
    #[cfg(target_os = "macos")]
    return Some(Box::new(mac::Mac::default()));
    #[cfg(windows)]
    return Some(Box::new(win::Windows::default()));
    #[cfg(target_os = "linux")]
    return Some(match std::env::var_os("WAYLAND_DISPLAY").is_some_and(|display| !display.is_empty()) {
        true => Box::new(portal::Portal::default()),
        false => Box::new(x11::X11::default()),
    });
    #[cfg(not(any(target_os = "macos", windows, target_os = "linux")))]
    return None;
}

/// Keeps the system as the settings want it.
#[derive(Default)]
pub struct Hotkeys {
    system: Option<Box<dyn System>>,
    /// All that the settings wanted last, also what has the same keys.
    last: Wanted,
    /// The accounts as far as they are known.
    accounts: BTreeSet<String>,
}

impl Hotkeys {
    pub fn new(system: Option<Box<dyn System>>) -> Hotkeys {
        Hotkeys { system, ..Hotkeys::default() }
    }

    /// An account that is gone has no row in the settings any more, so it has
    /// no hotkeys either. Without the layer the last ones stay: their actions
    /// are refused then, and the user sees why.
    fn wanted(&mut self, chosen: &Chosen, view: &View) -> Wanted {
        if view.link == Link::Connected {
            self.accounts = view.snapshot.accounts.iter().map(|account| account.id.clone()).collect();
        }
        let accounts = self.accounts.iter().map(|id| Account { id: id.clone(), ..Account::default() });
        let all = std::iter::once(show()).chain(accounts.flat_map(|a| actions(&a).into_iter().map(|(quick, _)| quick)));
        all.filter_map(|action| Some((action.clone(), chosen.get(&action)?))).collect()
    }

    /// Call it after each change. It only asks the system if it has to, and
    /// not because of another name. See [`Sink::pressed`].
    pub fn update(
        &mut self,
        (chosen, view): (&Chosen, &View),
        states: &Arc<States>,
        name: impl Fn(&Quick) -> String,
        pressed: impl Fn(Option<Quick>) + Send + Sync + 'static,
    ) {
        if self.system.is_none() {
            return;
        }
        let wanted = self.wanted(chosen, view);
        let Some(system) = &mut self.system else { return };
        let number = {
            let mut inner = states.lock();
            inner.here = true;
            let again = std::mem::take(&mut inner.again);
            if self.last == wanted && !again {
                return;
            }
            inner.number += 1;
            inner.states.clear();
            inner.number
        };
        let sink = Sink { number, states: states.clone(), pressed: Arc::new(pressed) };
        let (mut first, mut used) = (Wanted::new(), BTreeSet::new());
        for (action, keys) in &wanted {
            let is_first = used.insert(*keys);
            sink.set(action, if is_first { State::Asking } else { State::Same });
            if is_first {
                first.push((action.clone(), *keys));
            }
        }
        self.last = wanted;
        let names = first.iter().map(|(action, _)| name(action)).collect();
        system.register(&first, names, sink);
    }
}

/// Registers nothing. The last one is always taken, so that a demo shows it.
#[derive(Default)]
pub struct Pretended;

impl System for Pretended {
    fn register(&mut self, wanted: &Wanted, _: Vec<String>, sink: Sink) {
        for (n, (action, keys)) in wanted.iter().enumerate() {
            let last = n > 0 && n + 1 == wanted.len();
            sink.set(action, if last { State::Taken } else { State::On(keys.name(Os::THIS)) });
        }
    }
}

#[cfg(test)]
mod tests {
    use std::sync::mpsc;

    use serde_json::json;
    use tailsocks_backend::Snapshot;

    use super::*;

    const A: &str = "0123456789ab";
    const B: &str = "ba9876543210";

    /// Only keeps what it was asked for.
    #[derive(Clone, Default)]
    struct Fake(Arc<Mutex<Vec<(Wanted, Sink)>>>);

    impl System for Fake {
        fn register(&mut self, wanted: &Wanted, names: Vec<String>, sink: Sink) {
            assert_eq!(names, wanted.iter().map(|(action, _)| action.code()).collect::<Vec<_>>());
            self.0.lock().unwrap().push((wanted.clone(), sink));
        }
    }

    impl Fake {
        fn take(&self) -> Vec<(Wanted, Sink)> {
            std::mem::take(&mut *self.0.lock().unwrap())
        }
    }

    fn view(link: Link, ids: &[&str]) -> View {
        let accounts = ids.iter().map(|id| Account { id: (*id).into(), ..Account::default() }).collect();
        View { link, snapshot: Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() }) }
    }

    fn keys(text: &str) -> Keys {
        text.parse().unwrap_or_else(|()| panic!("{text}"))
    }

    fn off(id: &str) -> Quick {
        Quick::of(&Command::Connect(id.into(), false)).unwrap()
    }

    struct All {
        fake: Fake,
        hotkeys: Hotkeys,
        states: Arc<States>,
        pressed: mpsc::Receiver<Quick>,
        send: mpsc::Sender<Quick>,
    }

    impl All {
        fn new() -> All {
            let (fake, (send, pressed)) = (Fake::default(), mpsc::channel());
            let hotkeys = Hotkeys::new(Some(Box::new(fake.clone())));
            All { fake, hotkeys, states: Arc::default(), pressed, send }
        }

        fn update(&mut self, chosen: &Chosen, view: &View) -> Vec<(Wanted, Sink)> {
            let send = self.send.clone();
            let pressed = move |action: Option<Quick>| action.into_iter().for_each(|action| send.send(action).unwrap());
            self.hotkeys.update((chosen, view), &self.states, Quick::code, pressed);
            self.fake.take()
        }
    }

    /// Typing and the usual commands of other programs stay as they are.
    #[test]
    fn every_choice_has_two_modifiers_and_can_be_read_again() {
        for os in [Os::Mac, Os::Windows, Os::Linux] {
            let mut names = BTreeSet::new();
            for mods in Mods::choices(os) {
                assert!(mods.all().iter().filter(|(on, _)| *on).count() >= 2, "{mods:?}");
                assert!((mods.ctrl || mods.alt) && (os == Os::Mac || !mods.cmd));
                for key in Key::choices() {
                    let keys = Keys { mods: *mods, key };
                    assert!(names.insert(keys.name(os)), "{keys}");
                    let read = keys.to_string().parse();
                    let here = Mods::choices(Os::THIS).contains(mods);
                    assert_eq!(read, if here { Ok(keys) } else { Err(()) });
                }
            }
        }
        let wrong = ["", "T", "F5", "Ctrl+C", "Shift+A", "Alt+F4", "Cmd+Q", "ctrl+alt+t", "Alt+Ctrl+T", "Ctrl+Alt+F13"];
        for wrong in wrong.into_iter().chain(["Ctrl+Alt+Space", "Ctrl+Alt+", "Ctrl+Alt+TT", "Ctrl+Alt+Ё"]) {
            assert_eq!(wrong.parse::<Keys>(), Err(()), "{wrong:?}");
        }
        assert_eq!(keys("Ctrl+Alt+Shift+F12").name(Os::Windows), "Ctrl+Alt+Shift+F12");
        assert_eq!(keys("Ctrl+Alt+T").name(Os::Mac), "⌃⌥T");
    }

    #[test]
    fn the_file_never_breaks_and_off_is_kept() {
        for other in [json!(null), json!([]), json!("x"), json!(1)] {
            assert_eq!(serde_json::from_value::<Chosen>(other).unwrap(), Chosen::default());
        }
        let file = json!({"show": "Ctrl+Alt+T", "future": "x", "start:0123456789ab": 5, "stop": "A"});
        let mut chosen: Chosen = serde_json::from_value(file).unwrap();
        assert_eq!(chosen.get(&show()), Some(keys("Ctrl+Alt+T")));
        chosen.set(&show(), None);
        assert_eq!(chosen.get(&show()), None);
        assert_eq!(serde_json::to_value(&chosen).unwrap(), json!({"show": "", "future": "x", "stop": "A"}));
    }

    #[test]
    fn nothing_is_registered_until_it_is_chosen() {
        let mut all = All::new();
        let (mut chosen, view) = (Chosen::default(), view(Link::Connected, &[A]));
        assert!(all.update(&chosen, &view).is_empty());
        assert!(all.states.here() && all.states.of(&show()).is_none());
        chosen.set(&off(A), Some(keys("Ctrl+Alt+D")));
        let asked = all.update(&chosen, &view);
        assert_eq!(asked[0].0, [(off(A), keys("Ctrl+Alt+D"))]);
        assert_eq!(all.states.of(&off(A)), Some(State::Asking));
        assert!(all.update(&chosen, &view).is_empty(), "nothing has changed");
        all.states.try_again();
        assert_eq!((all.update(&chosen, &view).len(), all.update(&chosen, &view).len()), (1, 0));
        chosen.set(&off(A), None);
        let asked = all.update(&chosen, &view);
        assert!(asked.len() == 1 && asked[0].0.is_empty(), "so the system removes it");
        assert_eq!(all.states.of(&off(A)), None);
    }

    /// Only a hotkey that the system has does something, and only the newest.
    #[test]
    fn only_the_systems_last_answer_counts() {
        let mut all = All::new();
        let (mut chosen, view) = (Chosen::default(), view(Link::Connected, &[A]));
        chosen.set(&show(), Some(keys("Ctrl+Alt+T")));
        let (_, first) = all.update(&chosen, &view).remove(0);
        first.press(&show()); // it is not on yet
        first.press(&off(A)); // it was never asked for
        assert!(all.pressed.try_recv().is_err());
        for state in [State::Taken, State::Refused, State::Failed("x".into()), State::Asking] {
            first.set(&show(), state.clone());
            first.press(&show());
            assert_eq!((all.states.of(&show()), all.pressed.try_recv().is_err()), (Some(state), true));
        }
        first.set(&show(), State::On("Ctrl+Alt+T".into()));
        first.press(&show());
        assert_eq!(all.pressed.try_recv(), Ok(show()));
        chosen.set(&show(), Some(keys("Ctrl+Alt+U")));
        let (_, second) = all.update(&chosen, &view).remove(0);
        first.set(&show(), State::On("Ctrl+Alt+T".into()));
        first.press(&show());
        assert_eq!((all.states.of(&show()), all.pressed.try_recv().is_err()), (Some(State::Asking), true));
        second.set(&show(), State::Taken);
        assert_eq!(all.states.of(&show()), Some(State::Taken));
    }

    #[test]
    fn the_same_keys_count_once() {
        let mut all = All::new();
        let mut chosen = Chosen::default();
        for action in [show(), off(A)] {
            chosen.set(&action, Some(keys("Ctrl+Alt+T")));
        }
        let asked = all.update(&chosen, &view(Link::Connected, &[A]));
        assert_eq!(asked[0].0, [(show(), keys("Ctrl+Alt+T"))]);
        assert_eq!(all.states.of(&off(A)), Some(State::Same));
        chosen.set(&show(), None);
        let asked = all.update(&chosen, &view(Link::Connected, &[A]));
        assert_eq!(asked[0].0, [(off(A), keys("Ctrl+Alt+T"))]);
    }

    #[test]
    fn an_account_that_is_gone_has_no_hotkey() {
        let mut all = All::new();
        let mut chosen = Chosen::default();
        for (id, text) in [(A, "Ctrl+Alt+A"), (B, "Ctrl+Alt+B")] {
            chosen.set(&off(id), Some(keys(text)));
        }
        let mut asked = |link, ids: &[&str]| {
            let asked = all.update(&chosen, &view(link, ids));
            asked.into_iter().map(|(wanted, _)| wanted.len()).collect::<Vec<_>>()
        };
        assert!(asked(Link::Connecting, &[]).is_empty(), "they are not known yet");
        assert_eq!(asked(Link::Connected, &[A, B]), [2]);
        assert!(asked(Link::Stopped, &[]).is_empty(), "they stay");
        assert_eq!(asked(Link::Connected, &[B]), [1]);
        assert_eq!(asked(Link::Connected, &[]), [0]);
    }

    #[test]
    fn without_a_system_there_are_none() {
        let (mut hotkeys, states, mut chosen) = (Hotkeys::default(), Arc::<States>::default(), Chosen::default());
        chosen.set(&show(), Some(keys("Ctrl+Alt+T")));
        hotkeys.update((&chosen, &view(Link::Connected, &[])), &states, Quick::code, |_| ());
        assert!(!states.here() && states.of(&show()).is_none());
    }
}
