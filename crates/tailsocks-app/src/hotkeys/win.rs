//! Hotkeys on Windows. Its messages go to the thread that has registered
//! them, and winit's loop drops those without a window, so they have their own
//! thread, which sleeps until one comes. It only exists with hotkeys, and
//! Windows removes them when it ends. Letters and digits are those of the
//! layout. No test registers one.

use std::ptr::null_mut;
use std::sync::mpsc;
use std::thread::JoinHandle;

use windows_sys::Win32::Foundation::{ERROR_HOTKEY_ALREADY_REGISTERED, GetLastError};
use windows_sys::Win32::System::Threading::GetCurrentThreadId;
use windows_sys::Win32::UI::Input::KeyboardAndMouse::{
    MOD_ALT, MOD_CONTROL, MOD_NOREPEAT, MOD_SHIFT, MOD_WIN, RegisterHotKey, UnregisterHotKey, VK_F1,
};
use windows_sys::Win32::UI::WindowsAndMessaging::{
    GetMessageW, MSG, PM_NOREMOVE, PeekMessageW, PostThreadMessageW, WM_HOTKEY, WM_QUIT,
};

use super::{Key, Keys, Sink, State, System, Wanted};
use crate::design::look::Os;

#[derive(Default)]
pub struct Windows(Option<(u32, JoinHandle<()>)>);

fn code(key: Key) -> u32 {
    match key {
        Key::Char(c) => c.into(), // the same as in ASCII
        Key::F(n) => u32::from(VK_F1) + u32::from(n) - 1,
    }
}

fn add(id: i32, keys: &Keys) -> State {
    let mods = keys.mods;
    let all = [(mods.alt, MOD_ALT), (mods.ctrl, MOD_CONTROL), (mods.shift, MOD_SHIFT), (mods.cmd, MOD_WIN)];
    let bits = all.iter().filter(|(on, _)| *on).fold(MOD_NOREPEAT, |bits, (_, bit)| bits | bit);
    // SAFETY: without a window it belongs to this thread.
    if unsafe { RegisterHotKey(null_mut(), id, bits, code(keys.key)) } != 0 {
        return State::On(keys.name(Os::Windows));
    }
    // SAFETY: no arguments.
    match unsafe { GetLastError() } {
        ERROR_HOTKEY_ALREADY_REGISTERED => State::Taken,
        e => State::Failed(std::io::Error::from_raw_os_error(e as i32).to_string()),
    }
}

fn run(wanted: &Wanted, sink: &Sink, ready: &mpsc::Sender<u32>) {
    let mut message = MSG::default();
    // SAFETY: the message can be written. This makes the queue of the thread,
    // without which nothing could be posted to it.
    unsafe {
        PeekMessageW(&mut message, null_mut(), 0, 0, PM_NOREMOVE);
        let _ = ready.send(GetCurrentThreadId());
    }
    for (id, (action, keys)) in (1..).zip(wanted) {
        sink.set(action, add(id, keys));
    }
    loop {
        // SAFETY: the same.
        let result = unsafe { GetMessageW(&mut message, null_mut(), 0, 0) };
        if result == 0 {
            for id in (1..).take(wanted.len()) {
                // SAFETY: they belong to this thread. One that could not be
                // registered is not there, which does no harm.
                unsafe { UnregisterHotKey(null_mut(), id) };
            }
            return;
        } else if result == -1 {
            break;
        }
        if message.message == WM_HOTKEY
            && let Some((action, _)) = message.wParam.checked_sub(1).and_then(|n| wanted.get(n))
        {
            sink.press(action);
        }
    }
    let why = std::io::Error::last_os_error().to_string();
    wanted.iter().for_each(|(action, _)| sink.set(action, State::Failed(why.clone())));
}

impl Windows {
    /// Waits until Windows has removed them, so that the same can be added.
    fn remove_all(&mut self) {
        let Some((id, thread)) = self.0.take() else { return };
        // SAFETY: the thread has a queue. If it has already ended, its ID may
        // be that of another one only after `thread` is dropped.
        unsafe { PostThreadMessageW(id, WM_QUIT, 0, 0) };
        let _ = thread.join();
    }
}

impl Drop for Windows {
    fn drop(&mut self) {
        self.remove_all();
    }
}

impl System for Windows {
    fn register(&mut self, wanted: &Wanted, _: Vec<String>, sink: Sink) {
        self.remove_all();
        if wanted.is_empty() {
            return;
        }
        let (tx, ready) = mpsc::channel();
        let (all, answers) = (wanted.clone(), sink.clone());
        let thread = std::thread::Builder::new().name("hotkeys".into()).spawn(move || run(&all, &answers, &tx));
        match thread.map_err(|e| e.to_string()).and_then(|thread| {
            let id = ready.recv().map_err(|e| e.to_string())?;
            Ok((id, thread))
        }) {
            Ok(running) => self.0 = Some(running),
            Err(why) => wanted.iter().for_each(|(action, _)| sink.set(action, State::Failed(why.clone()))),
        }
    }
}
