//! Hotkeys on Wayland, where only the desktop knows all keys. The portal
//! "GlobalShortcuts" asks the user in its own dialog. The user may choose other
//! keys there or refuse, and the desktop may ask again after a change or a new
//! start. Not every desktop has it, and some only know programs from their
//! menu, see `menu.sh`. Everything is on a thread that sleeps until something
//! comes. It only exists with hotkeys. Closing its connection ends the session
//! and removes the hotkeys. No test connects to a bus.

use std::collections::HashMap;
use std::sync::{Arc, Mutex};

use zbus::blocking::fdo::DBusProxy;
use zbus::blocking::{Connection, MessageIterator, Proxy};
use zbus::zvariant::{ObjectPath, OwnedObjectPath, OwnedValue, Value};
use zbus::{MatchRule, Message, message};

use super::{Key, Keys, Sink, State, System, Wanted};

const PORTAL: &str = "org.freedesktop.portal.Desktop";
const PATH: &str = "/org/freedesktop/portal/desktop";
const SHORTCUTS: &str = "org.freedesktop.portal.GlobalShortcuts";
const REQUEST: &str = "org.freedesktop.portal.Request";
const SESSION: &str = "org.freedesktop.portal.Session";
const REGISTRY: &str = "org.freedesktop.host.portal.Registry";
const BUS: &str = "org.freedesktop.DBus";

type Options<'a> = HashMap<&'a str, Value<'a>>;
/// The ID of each hotkey, with what the desktop says about it.
type Bound = Vec<(String, HashMap<String, OwnedValue>)>;

/// The connection, until the thread or a new request closes it. `None` is
/// also that the thread must not begin.
#[derive(Default)]
pub struct Portal(Arc<Mutex<Slot>>);

#[derive(Default)]
struct Slot {
    number: u64,
    connection: Option<Connection>,
}

/// As in the specification of shortcuts by freedesktop.org.
fn trigger(keys: &Keys) -> String {
    let mods = keys.mods;
    let all = [(mods.ctrl, "CTRL+"), (mods.alt, "ALT+"), (mods.shift, "SHIFT+"), (mods.cmd, "LOGO+")];
    let mods: String = all.iter().filter(|(on, _)| *on).map(|(_, name)| *name).collect();
    match keys.key {
        Key::Char(c) => format!("{mods}{}", char::from(c.to_ascii_lowercase())),
        key => format!("{mods}{key}"),
    }
}

/// What the desktop answers to. It is known before the question, so that an
/// early answer is not lost.
fn request_path(unique: &str, token: &str) -> String {
    format!("{PATH}/request/{}/{token}", unique.trim_start_matches(':').replace('.', "_"))
}

enum End {
    /// On purpose, or another request has come.
    Closed,
    Refused,
    Failed(String),
}

impl<E: Into<zbus::Error>> From<E> for End {
    fn from(e: E) -> End {
        End::Failed(e.into().to_string())
    }
}

struct Session {
    portal: Proxy<'static>,
    messages: MessageIterator,
    unique: String,
    requests: u32,
}

/// A signal of the portal, or that the portal itself has gone.
fn is(message: &Message, interface: &str, member: &str) -> bool {
    let header = message.header();
    message.message_type() == message::Type::Signal
        && header.interface().is_some_and(|i| i.as_str() == interface)
        && header.member().is_some_and(|m| m.as_str() == member)
}

impl Session {
    fn new(connection: &Connection) -> Result<Session, End> {
        let bus = DBusProxy::new(connection)?;
        // A program outside of a sandbox says here who it is, before anything
        // else. Older portals do not have it, and others may refuse. What the
        // portal then says to the real question is what counts.
        if let Ok(registry) = Proxy::new(connection, PORTAL, PATH, REGISTRY) {
            let _ = registry.call_method("Register", &(crate::APP_ID, Options::new()));
        }
        let messages = MessageIterator::from(connection);
        let signals = || MatchRule::builder().msg_type(message::Type::Signal);
        bus.add_match_rule(signals().sender(PORTAL)?.path_namespace(PATH)?.build())?;
        let gone = signals().sender(BUS)?.interface(BUS)?.member("NameOwnerChanged")?;
        bus.add_match_rule(gone.arg(0, PORTAL)?.build())?;
        let portal = Proxy::new(connection, PORTAL, PATH, SHORTCUTS)?;
        // Otherwise every answer of a missing one looks like another problem.
        portal.get_property::<u32>("version")?;
        let unique = connection.unique_name().ok_or_else(|| End::Failed("D-Bus: there is no name".into()))?;
        Ok(Session { portal, unique: unique.to_string(), messages, requests: 0 })
    }

    fn next(&mut self) -> Result<Message, End> {
        let message = self.messages.next().ok_or(End::Closed)??;
        if is(&message, BUS, "NameOwnerChanged") {
            return Err(End::Failed("the desktop's portal has been restarted".into()));
        }
        Ok(message)
    }

    /// Asks, and waits for the answer, which can need the user.
    fn ask(
        &mut self,
        question: impl FnOnce(&Proxy, Value) -> zbus::Result<OwnedObjectPath>,
    ) -> Result<HashMap<String, OwnedValue>, End> {
        self.requests += 1;
        let token = format!("tailsocks{}", self.requests);
        let expected = request_path(&self.unique, &token);
        let path = question(&self.portal, Value::from(token))?;
        loop {
            let message = self.next()?;
            let at = message.header().path().map(|path| path.as_str().to_owned()).unwrap_or_default();
            if !is(&message, REQUEST, "Response") || (at != expected && at != path.as_str()) {
                continue;
            }
            let (response, results) = message.body().deserialize::<(u32, HashMap<String, OwnedValue>)>()?;
            return match response {
                0 => Ok(results),
                1 => Err(End::Refused),
                other => Err(End::Failed(format!("the desktop has ended the question ({other})"))),
            };
        }
    }

    fn open(&mut self) -> Result<OwnedObjectPath, End> {
        let mut results = self.ask(|portal, token| {
            let options = Options::from([("handle_token", token), ("session_handle_token", Value::from("tailsocks"))]);
            portal.call("CreateSession", &(options,))
        })?;
        let session = results.remove("session_handle");
        let session = session.ok_or_else(|| End::Failed("the desktop has opened no session".into()))?;
        // By mistake it is a text there, says the documentation.
        let path = String::try_from(session.try_clone()?).or_else(|_| {
            let path = OwnedObjectPath::try_from(session)?;
            Ok::<_, zbus::zvariant::Error>(path.as_str().to_owned())
        })?;
        Ok(ObjectPath::try_from(path)?.into())
    }

    /// Only those in the answer are on, with the keys that it says.
    fn bind(&mut self, session: &OwnedObjectPath, wanted: &Wanted, names: &[String]) -> Result<Bound, End> {
        let mut results = self.ask(|portal, token| {
            let all = wanted.iter().zip(names).map(|((action, keys), name)| {
                let about = [("description", name.as_str().into()), ("preferred_trigger", trigger(keys).into())];
                (action.code(), Options::from(about))
            });
            let all: Vec<(String, Options)> = all.collect();
            portal.call("BindShortcuts", &(session, all, "", Options::from([("handle_token", token)])))
        })?;
        let bound = results.remove("shortcuts");
        Ok(bound.ok_or_else(|| End::Failed("the desktop has not said which hotkeys there are".into()))?.try_into()?)
    }

    /// Until the session ends. A press only counts for this one.
    fn follow(&mut self, session: &OwnedObjectPath, wanted: &Wanted, sink: &Sink) -> Result<(), End> {
        loop {
            let message = self.next()?;
            let path = message.header().path().map(|path| path.as_str().to_owned()).unwrap_or_default();
            if is(&message, SESSION, "Closed") && path == session.as_str() {
                return Err(End::Failed("the desktop has removed the hotkeys".into()));
            }
            if is(&message, SHORTCUTS, "Activated") {
                type Activated = (OwnedObjectPath, String, u64, HashMap<String, OwnedValue>);
                let (from, code, _, _) = message.body().deserialize::<Activated>()?;
                let action = wanted.iter().find(|(action, _)| action.code() == code);
                if let Some((action, _)) = action.filter(|_| from == *session) {
                    sink.press(action);
                }
            } else if is(&message, SHORTCUTS, "ShortcutsChanged") {
                let (from, bound) = message.body().deserialize::<(OwnedObjectPath, Bound)>()?;
                if from == *session {
                    answer(wanted, &bound, sink);
                }
            }
        }
    }
}

fn answer(wanted: &Wanted, bound: &Bound, sink: &Sink) {
    for (action, _) in wanted {
        let found = bound.iter().find(|(code, _)| *code == action.code());
        // Without keys it can never be pressed.
        let keys =
            found.and_then(|(_, about)| String::try_from(about.get("trigger_description")?.try_clone().ok()?).ok());
        let state = match keys.filter(|keys| !keys.is_empty()) {
            Some(keys) => State::On(crate::program::short(&keys, 60)),
            None => State::Refused,
        };
        sink.set(action, state);
    }
}

fn run(connection: &Connection, wanted: &Wanted, names: &[String], sink: &Sink) -> Result<(), End> {
    let mut portal = Session::new(connection)?;
    let session = portal.open()?;
    let bound = portal.bind(&session, wanted, names)?;
    answer(wanted, &bound, sink);
    portal.follow(&session, wanted, sink)
}

impl Portal {
    fn slot(slot: &Mutex<Slot>) -> std::sync::MutexGuard<'_, Slot> {
        slot.lock().unwrap_or_else(std::sync::PoisonError::into_inner)
    }

    /// Returns the number of the next request.
    fn remove_all(&mut self) -> u64 {
        let (old, number) = {
            let mut slot = Portal::slot(&self.0);
            slot.number += 1;
            (slot.connection.take(), slot.number)
        };
        if let Some(connection) = old {
            let _ = connection.close(); // the thread gets no more messages
        }
        number
    }
}

impl Drop for Portal {
    fn drop(&mut self) {
        self.remove_all();
    }
}

impl System for Portal {
    fn register(&mut self, wanted: &Wanted, names: Vec<String>, sink: Sink) {
        let number = self.remove_all();
        if wanted.is_empty() {
            return;
        }
        let (slot, all) = (self.0.clone(), wanted.clone());
        std::thread::spawn(move || {
            let connected = Connection::session().map_err(End::from).and_then(|connection| {
                let mut slot = Portal::slot(&slot);
                if slot.number != number {
                    return Err(End::Closed);
                }
                slot.connection = Some(connection.clone());
                Ok(connection)
            });
            let state = match connected.and_then(|connection| run(&connection, &all, &names, &sink)) {
                Ok(()) | Err(End::Closed) => State::Failed("the connection to the desktop was lost".into()),
                Err(End::Refused) => State::Refused,
                Err(End::Failed(why)) => State::Failed(why),
            };
            // A newer request has its own answers, see `Sink::set`.
            all.iter().for_each(|(action, _)| sink.set(action, state.clone()));
            let mut slot = Portal::slot(&slot);
            if slot.number == number {
                slot.connection = None;
            }
        });
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn texts_are_as_the_portal_wants_them() {
        let trigger = |text: &str| trigger(&text.parse().unwrap());
        assert_eq!(trigger("Ctrl+Alt+T"), "CTRL+ALT+t");
        assert_eq!(trigger("Ctrl+Alt+Shift+F12"), "CTRL+ALT+SHIFT+F12");
        let path = request_path(":1.42", "tailsocks1");
        assert_eq!(path, "/org/freedesktop/portal/desktop/request/1_42/tailsocks1");
        assert!(ObjectPath::try_from(path).is_ok());
    }
}
