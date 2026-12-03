//! Hotkeys on macOS, with the part of Carbon that still exists for them. It
//! needs neither Accessibility nor Input Monitoring. The system only tells
//! which hotkey was pressed. The keys are places on the keyboard: they have
//! the letters of the US layout, whatever the layout is. No test registers one.

use std::cell::RefCell;
use std::ffi::c_void;
use std::ptr::null_mut;

use super::{Key, Keys, Sink, State, System, Wanted};
use crate::design::look::Os;
use crate::quick::Quick;

type Ref = *mut c_void;

#[repr(C)]
#[derive(Clone, Copy, Default)]
struct HotKeyId {
    signature: u32,
    id: u32,
}

#[repr(C)]
struct EventType {
    class: u32,
    kind: u32,
}

type Handler = extern "C" fn(next: Ref, event: Ref, data: Ref) -> i32;

#[link(name = "Carbon", kind = "framework")]
unsafe extern "C" {
    fn GetApplicationEventTarget() -> Ref;
    fn InstallEventHandler(
        target: Ref,
        handler: Handler,
        count: usize,
        types: *const EventType,
        data: Ref,
        out: *mut Ref,
    ) -> i32;
    fn GetEventParameter(
        event: Ref,
        name: u32,
        kind: u32,
        actual_kind: *mut u32,
        size: usize,
        actual_size: *mut usize,
        out: *mut c_void,
    ) -> i32;
    fn RegisterEventHotKey(code: u32, mods: u32, id: HotKeyId, target: Ref, options: u32, out: *mut Ref) -> i32;
    fn UnregisterEventHotKey(hotkey: Ref) -> i32;
}

const SIGNATURE: u32 = u32::from_be_bytes(*b"TSok");
const KEYBOARD: u32 = u32::from_be_bytes(*b"keyb"); // kEventClassKeyboard
const PRESSED: u32 = 5; // kEventHotKeyPressed
const DIRECT: u32 = u32::from_be_bytes(*b"----"); // kEventParamDirectObject
const ID: u32 = u32::from_be_bytes(*b"hkid"); // typeEventHotKeyID
const EXCLUSIVE: u32 = 1; // kEventHotKeyExclusive
const EXISTS: i32 = -9878; // eventHotKeyExistsErr
const NOT_HANDLED: i32 = -9874; // eventNotHandledErr

/// By the numbers of their IDs.
type Actions = Vec<(u32, Quick)>;

thread_local! {
    /// For the handler.
    static ACTIONS: RefCell<Option<(Actions, Sink)>> = const { RefCell::new(None) };
}

#[derive(Default)]
pub struct Mac {
    installed: bool,
    registered: Vec<Ref>,
    /// Never used twice, so an old event is never another hotkey.
    last: u32,
}

/// `kVK_ANSI_…` and `kVK_F…`.
fn code(key: Key) -> u32 {
    const LETTERS: [u32; 26] = [
        0x00, 0x0b, 0x08, 0x02, 0x0e, 0x03, 0x05, 0x04, 0x22, 0x26, 0x28, 0x25, 0x2e, 0x2d, 0x1f, 0x23, 0x0c, 0x0f,
        0x01, 0x11, 0x20, 0x09, 0x0d, 0x07, 0x10, 0x06,
    ];
    const DIGITS: [u32; 10] = [0x1d, 0x12, 0x13, 0x14, 0x15, 0x17, 0x16, 0x1a, 0x1c, 0x19];
    const F: [u32; 12] = [0x7a, 0x78, 0x63, 0x76, 0x60, 0x61, 0x62, 0x64, 0x65, 0x6d, 0x67, 0x6f];
    match key {
        Key::Char(c) if c.is_ascii_digit() => DIGITS[usize::from(c - b'0')],
        Key::Char(c) => LETTERS[usize::from(c - b'A')],
        Key::F(n) => F[usize::from(n - 1)],
    }
}

/// `cmdKey`, `shiftKey`, `optionKey` and `controlKey`.
fn mods(keys: &Keys) -> u32 {
    let all = [(keys.mods.cmd, 0x100), (keys.mods.shift, 0x200), (keys.mods.alt, 0x800), (keys.mods.ctrl, 0x1000)];
    all.iter().filter(|(on, _)| *on).map(|(_, bit)| bit).sum()
}

/// On the main thread, like everything here.
extern "C" fn pressed(_next: Ref, event: Ref, _data: Ref) -> i32 {
    let mut id = HotKeyId::default();
    // SAFETY: the size is that of `id`, and this is the parameter of the only
    // event that the handler gets.
    let result = unsafe {
        GetEventParameter(event, DIRECT, ID, null_mut(), size_of::<HotKeyId>(), null_mut(), (&raw mut id).cast())
    };
    if result != 0 || id.signature != SIGNATURE {
        return NOT_HANDLED;
    }
    ACTIONS.with_borrow(|actions| {
        let Some((all, sink)) = actions else { return NOT_HANDLED };
        let Some((_, action)) = all.iter().find(|(n, _)| *n == id.id) else { return NOT_HANDLED };
        sink.press(action);
        0
    })
}

impl Mac {
    fn install(&mut self) -> Result<(), String> {
        if self.installed {
            return Ok(());
        }
        let kind = EventType { class: KEYBOARD, kind: PRESSED };
        // SAFETY: there is one type, which is copied, and the handler stays as
        // long as the app.
        let result =
            unsafe { InstallEventHandler(GetApplicationEventTarget(), pressed, 1, &kind, null_mut(), null_mut()) };
        self.installed = result == 0;
        if self.installed { Ok(()) } else { Err(format!("macOS: InstallEventHandler: {result}")) }
    }

    fn add(&mut self, keys: &Keys) -> Result<u32, State> {
        self.install().map_err(State::Failed)?;
        self.last += 1;
        let (id, mut hotkey) = (HotKeyId { signature: SIGNATURE, id: self.last }, null_mut());
        // SAFETY: `hotkey` can be written, and is only used if this has worked.
        let result = unsafe {
            RegisterEventHotKey(code(keys.key), mods(keys), id, GetApplicationEventTarget(), EXCLUSIVE, &mut hotkey)
        };
        match result {
            0 => {
                self.registered.push(hotkey);
                Ok(id.id)
            }
            EXISTS => Err(State::Taken),
            _ => Err(State::Failed(format!("macOS: RegisterEventHotKey: {result}"))),
        }
    }

    fn remove_all(&mut self) {
        ACTIONS.set(None);
        for hotkey in self.registered.drain(..) {
            // SAFETY: it was registered, and is only removed here.
            unsafe { UnregisterEventHotKey(hotkey) };
        }
    }
}

impl Drop for Mac {
    fn drop(&mut self) {
        self.remove_all();
    }
}

impl System for Mac {
    fn register(&mut self, wanted: &Wanted, _: Vec<String>, sink: Sink) {
        self.remove_all();
        let (mut all, mut answers) = (Vec::new(), Vec::new());
        for (action, keys) in wanted {
            answers.push(match self.add(keys) {
                Ok(id) => {
                    all.push((id, action.clone()));
                    State::On(keys.name(Os::Mac))
                }
                Err(state) => state,
            });
        }
        ACTIONS.set(Some((all, sink.clone())));
        wanted.iter().zip(answers).for_each(|((action, _), state)| sink.set(action, state));
    }
}

#[cfg(test)]
mod tests {
    use std::collections::BTreeSet;

    use super::*;

    /// See `HIToolbox/Events.h`.
    #[test]
    fn keys_have_the_codes_of_macos() {
        let all: BTreeSet<u32> = Key::choices().map(code).collect();
        assert_eq!(all.len(), Key::choices().count());
        for (key, wanted) in [(Key::Char(b'T'), 0x11), (Key::Char(b'0'), 0x1d), (Key::Char(b'6'), 0x16)] {
            assert_eq!(code(key), wanted, "{key}");
        }
        for (key, wanted) in [(Key::Char(b'A'), 0x00), (Key::Char(b'Z'), 0x06), (Key::F(1), 0x7a), (Key::F(12), 0x6f)] {
            assert_eq!(code(key), wanted, "{key}");
        }
        let bits = |text: &str| mods(&text.parse().unwrap());
        assert_eq!((bits("Ctrl+Alt+T"), bits("Ctrl+Alt+Shift+T"), bits("Alt+Cmd+T")), (0x1800, 0x1a00, 0x900));
    }
}
