//! Hotkeys on X11. Its server only tells about the keys that were grabbed.
//! They have their own connection and a thread that sleeps until something
//! comes. Both only exist with hotkeys, and the server removes them with the
//! connection. A letter needs a layout that has it, also as its second one.
//! No test connects to a server.

use std::collections::BTreeSet;
use std::fmt::Display;
use std::sync::Arc;
use std::thread::JoinHandle;

use x11rb::connection::Connection;
use x11rb::errors::ReplyError;
use x11rb::protocol::xkb::{self, ConnectionExt as _, PerClientFlag};
use x11rb::protocol::xproto::{
    ClientMessageEvent, ConnectionExt, CreateWindowAux, EventMask, GrabMode, KeyButMask, Mapping, ModMask, WindowClass,
};
use x11rb::protocol::{ErrorKind, Event};
use x11rb::rust_connection::RustConnection;
use x11rb::{COPY_DEPTH_FROM_PARENT, COPY_FROM_PARENT};

use super::{Key, Keys, Sink, State, System, Wanted};
use crate::design::look::Os;
use crate::quick::Quick;

#[derive(Default)]
pub struct X11(Option<Running>);

struct Running {
    connection: Arc<RustConnection>,
    window: u32,
    thread: JoinHandle<()>,
}

/// A grab is for an exact state, and these keys are part of it: Num Lock,
/// Caps Lock, and both.
fn locks() -> [ModMask; 4] {
    [ModMask::default(), ModMask::M2, ModMask::LOCK, ModMask::M2 | ModMask::LOCK]
}

fn mods(keys: &Keys) -> ModMask {
    let mods = keys.mods;
    let all =
        [(mods.ctrl, ModMask::CONTROL), (mods.alt, ModMask::M1), (mods.shift, ModMask::SHIFT), (mods.cmd, ModMask::M4)];
    all.iter().filter(|(on, _)| *on).fold(ModMask::default(), |bits, (_, bit)| bits | *bit)
}

/// Of `keysymdef.h`. Letters are the small ones.
fn symbol(key: Key) -> u32 {
    match key {
        Key::Char(c) => c.to_ascii_lowercase().into(),
        Key::F(n) => 0xffbd + u32::from(n),
    }
}

/// One hotkey that the server has.
struct Grabbed {
    code: u8,
    mods: u16,
    action: Quick,
}

struct Session {
    connection: Arc<RustConnection>,
    root: u32,
    window: u32,
    wanted: Wanted,
    sink: Sink,
    grabbed: Vec<Grabbed>,
}

fn failed(e: impl Display) -> String {
    format!("X11: {e}")
}

impl Session {
    fn new(wanted: Wanted, sink: Sink) -> Result<Session, String> {
        let (connection, screen) = x11rb::connect(None).map_err(failed)?;
        let root = connection.setup().roots.get(screen).ok_or("X11: there is no screen")?.root;
        // Otherwise a key that is held looks as if it was pressed many times.
        connection.xkb_use_extension(1, 0).map_err(failed)?.reply().map_err(failed)?;
        let (flag, none) = (PerClientFlag::DETECTABLE_AUTO_REPEAT, xkb::BoolCtrl::default());
        let flags = connection.xkb_per_client_flags(xkb::ID::USE_CORE_KBD.into(), flag, flag, none, none, none);
        flags.map_err(failed)?.reply().map_err(failed)?;
        // It only gets the message that ends the thread.
        let window = connection.generate_id().map_err(failed)?;
        let (depth, class, aux) = (COPY_DEPTH_FROM_PARENT, WindowClass::INPUT_ONLY, CreateWindowAux::new());
        let made = connection.create_window(depth, window, root, 0, 0, 1, 1, 0, class, COPY_FROM_PARENT, &aux);
        made.map_err(failed)?.check().map_err(failed)?;
        let connection = Arc::new(connection);
        Ok(Session { connection, root, window, wanted, sink, grabbed: Vec::new() })
    }

    /// The codes of all keys with their symbols.
    fn layout(&self) -> Result<Vec<(u8, Vec<u32>)>, String> {
        let setup = self.connection.setup();
        let (min, count) = (setup.min_keycode, setup.max_keycode - setup.min_keycode + 1);
        let all = self.connection.get_keyboard_mapping(min, count).map_err(failed)?.reply().map_err(failed)?;
        let each = usize::from(all.keysyms_per_keycode).max(1);
        Ok((min..=setup.max_keycode).zip(all.keysyms.chunks(each).map(<[u32]>::to_vec)).collect())
    }

    /// Either in all states, or in none.
    fn grab(&self, code: u8, mods: ModMask) -> Result<(), State> {
        let problem = |e: &dyn Display| State::Failed(failed(e));
        for lock in locks() {
            let mode = GrabMode::ASYNC;
            let asked = self.connection.grab_key(false, self.root, mods | lock, code, mode, mode);
            let Err(e) = asked.map_err(|e| problem(&e))?.check() else { continue };
            self.ungrab(code, mods);
            return Err(match e {
                ReplyError::X11Error(e) if e.error_kind == ErrorKind::Access => State::Taken,
                ReplyError::X11Error(e) => State::Failed(format!("X11: {:?}", e.error_kind)),
                ReplyError::ConnectionError(e) => problem(&e),
            });
        }
        Ok(())
    }

    /// An error is not important: the end of the connection does the same.
    fn ungrab(&self, code: u8, mods: ModMask) {
        for lock in locks() {
            if let Ok(asked) = self.connection.ungrab_key(code, self.root, mods | lock) {
                asked.ignore_error();
            }
        }
    }

    /// Also after a change of the layout, which may move a letter.
    fn grab_all(&mut self) {
        for old in std::mem::take(&mut self.grabbed) {
            self.ungrab(old.code, old.mods.into());
        }
        let layout = self.layout();
        for (action, keys) in &self.wanted {
            let wanted = symbol(keys.key);
            let state = match &layout {
                Err(why) => State::Failed(why.clone()),
                Ok(layout) => match layout.iter().find(|(_, symbols)| symbols.contains(&wanted)) {
                    None => State::Failed(format!("X11: no keyboard layout has the key {}", keys.key)),
                    Some((code, _)) => match self.grab(*code, mods(keys)) {
                        Ok(()) => {
                            let action = action.clone();
                            self.grabbed.push(Grabbed { code: *code, mods: mods(keys).into(), action });
                            State::On(keys.name(Os::Linux))
                        }
                        Err(state) => state,
                    },
                },
            };
            self.sink.set(action, state);
        }
    }

    /// The server may notice the end of the connection only after the next one
    /// has asked for the same keys. So it has to answer once more here.
    fn release(mut self) {
        for old in std::mem::take(&mut self.grabbed) {
            self.ungrab(old.code, old.mods.into());
        }
        if let Ok(asked) = self.connection.get_input_focus() {
            let _ = asked.reply();
        }
    }

    fn run(mut self) {
        self.grab_all();
        let important = u16::from(KeyButMask::CONTROL | KeyButMask::SHIFT | KeyButMask::MOD1 | KeyButMask::MOD4);
        let mut held = BTreeSet::new();
        let why = loop {
            match self.connection.wait_for_event() {
                Ok(Event::KeyPress(event)) if held.insert(event.detail) => {
                    let mods = u16::from(event.state) & important;
                    let found = self.grabbed.iter().find(|one| one.code == event.detail && one.mods == mods);
                    if let Some(one) = found {
                        self.sink.press(&one.action);
                    }
                }
                Ok(Event::KeyRelease(event)) => _ = held.remove(&event.detail),
                Ok(Event::MappingNotify(event)) if event.request != Mapping::POINTER => {
                    held.clear();
                    self.grab_all();
                }
                Ok(Event::ClientMessage(event)) if event.window == self.window => return self.release(),
                Ok(_) => {}
                Err(e) => break failed(e),
            }
        };
        self.wanted.iter().for_each(|(action, _)| self.sink.set(action, State::Failed(why.clone())));
    }
}

impl Running {
    /// Waits until the thread and its connection are gone, so that the same
    /// can be grabbed again.
    fn end(self) {
        let message = ClientMessageEvent::new(8, self.window, 1u32, [0u8; 20]);
        // Without a connection the thread has ended already.
        let sent = self.connection.send_event(false, self.window, EventMask::NO_EVENT, message).map(|_| ());
        let sent = sent.and_then(|()| self.connection.flush());
        drop(self.connection);
        if sent.is_ok() {
            let _ = self.thread.join();
        }
    }
}

impl X11 {
    fn remove_all(&mut self) {
        if let Some(running) = self.0.take() {
            running.end();
        }
    }
}

impl Drop for X11 {
    fn drop(&mut self) {
        self.remove_all();
    }
}

impl System for X11 {
    fn register(&mut self, wanted: &Wanted, _: Vec<String>, sink: Sink) {
        self.remove_all();
        if wanted.is_empty() {
            return;
        }
        let started = Session::new(wanted.clone(), sink.clone()).and_then(|session| {
            let (connection, window) = (session.connection.clone(), session.window);
            let thread = std::thread::Builder::new().name("hotkeys".into()).spawn(move || session.run());
            Ok(Running { connection, window, thread: thread.map_err(|e| e.to_string())? })
        });
        match started {
            Ok(running) => self.0 = Some(running),
            Err(why) => wanted.iter().for_each(|(action, _)| sink.set(action, State::Failed(why.clone()))),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn keys_have_the_symbols_of_x11() {
        let all = [Key::Char(b'T'), Key::Char(b'0'), Key::F(1), Key::F(12)];
        assert_eq!(all.map(symbol), [0x74, 0x30, 0xffbe, 0xffc9]);
        let bits = |text: &str| u16::from(mods(&text.parse().unwrap()));
        assert_eq!((bits("Ctrl+Alt+T"), bits("Ctrl+Alt+Shift+T"), bits("Ctrl+Shift+T")), (0xc, 0xd, 0x5));
    }
}
