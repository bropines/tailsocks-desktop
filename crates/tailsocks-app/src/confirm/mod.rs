//! Asks the system to confirm the user (Touch ID, Windows Hello, the login
//! password) before the calls that matter most: signing a device with
//! Tailnet Lock, applying a change in an admin console, and turning a kill
//! switch off, keeping an admin token, making an MCP token, exporting or
//! importing a copy with passwords. It is no setting: it always asks.
//!
//! The ask is a wrapper of the [`Backend`], so every way to such a call is
//! covered, also a restore of a backup. The system's own dialog is blocking, so
//! it runs on a thread of its own and the call goes on after the answer. A
//! cancelled or failed confirmation sends nothing and answers with an error
//! that says so. Where the system cannot ask, the call goes on, and a note
//! (once per run) says that this computer cannot confirm. Nothing here keeps
//! a secret: the system does the asking.

mod ask;
#[cfg(target_os = "linux")]
mod linux;
#[cfg(target_os = "macos")]
mod mac;
#[cfg(not(any(target_os = "linux", target_os = "macos", windows)))]
mod other;
#[cfg(windows)]
mod win;

pub use ask::{Action, needs};

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};

use tailsocks_backend::{Backend, Build, Call, Error, Reply, View};

use crate::i18n::I18n;

/// What the system answered.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Outcome {
    Confirmed,
    /// The user closed the dialog or said no. Nothing is wrong.
    Cancelled,
    /// The system could not ask, or refused. The words are its own.
    Failed(String),
}

/// The system's way to confirm the user. Both methods may block.
pub trait Confirmer: Send + Sync {
    /// `Err` is why this system cannot ask now.
    fn available(&self) -> Result<(), String>;
    /// `reason` is shown in the system's dialog where it has a place for it.
    fn confirm(&self, reason: &str) -> Outcome;
}

/// The confirmer of this system.
pub fn system() -> Arc<dyn Confirmer> {
    #[cfg(target_os = "macos")]
    return Arc::new(mac::LocalAuthentication);
    #[cfg(windows)]
    return Arc::new(win::Hello);
    #[cfg(target_os = "linux")]
    return Arc::new(linux::Polkit);
    #[cfg(not(any(target_os = "linux", target_os = "macos", windows)))]
    return Arc::new(other::None);
}

/// The codes of [`Error`] that this makes. Both have a text, see `errors-*`.
pub const CANCELLED: &str = "confirm_cancelled";
pub const FAILED: &str = "confirm_failed";

/// What the wrapper and the shell share.
pub struct Guard {
    confirmer: Arc<dyn Confirmer>,
    /// The reason of each [`Action`] in the user's language.
    reasons: Mutex<[String; Action::ALL.len()]>,
    /// Set once per run when the system could not ask; the shell shows it.
    unable: AtomicBool,
    unable_why: Mutex<Option<String>>,
}

impl Guard {
    /// Without words until [`Guard::speak`].
    pub fn new(confirmer: Arc<dyn Confirmer>) -> Arc<Guard> {
        Arc::new(Guard {
            confirmer,
            reasons: Default::default(),
            unable: AtomicBool::new(false),
            unable_why: Mutex::new(None),
        })
    }

    /// Uses the language of the user for the system's dialog.
    pub fn speak(&self, i18n: &I18n) {
        *self.reasons.lock().unwrap() = Action::ALL.map(|action| i18n.t(action.reason()));
    }

    fn reason(&self, action: Action) -> String {
        self.reasons.lock().unwrap()[action as usize].clone()
    }

    /// The first time per run that the system cannot ask: why. The shell shows
    /// it as a note.
    pub fn take_unable(&self) -> Option<String> {
        self.unable_why.lock().unwrap().take()
    }

    fn note_unable(&self, why: String) {
        if !self.unable.swap(true, Ordering::Relaxed) {
            *self.unable_why.lock().unwrap() = Some(why);
        }
    }

    /// Asks the system, and blocks. Where it cannot ask, the action goes on
    /// with the note, see [`Guard::take_unable`].
    pub fn check(&self, action: Action) -> Result<(), Error> {
        if let Err(why) = self.confirmer.available() {
            self.note_unable(why);
            return Ok(());
        }
        match self.confirmer.confirm(&self.reason(action)) {
            Outcome::Confirmed => Ok(()),
            other => Err(error(&other)),
        }
    }

    /// [`Guard::check`] on a thread of its own, for what is not a call to the
    /// layer, such as showing a command. `done` gets its answer there.
    pub fn ask(self: &Arc<Self>, action: Action, done: impl FnOnce(Result<(), Error>) + Send + 'static) {
        let guard = self.clone();
        let held = Arc::new(Mutex::new(Some(done)));
        let there = held.clone();
        let work = move || {
            let done = there.lock().unwrap().take();
            if let Some(done) = done {
                done(guard.check(action));
            }
        };
        if let Err(e) = std::thread::Builder::new().name("confirm".into()).spawn(work) {
            let done = held.lock().unwrap().take();
            if let Some(done) = done {
                done(Err(error(&Outcome::Failed(e.to_string()))));
            }
        }
    }
}

/// Asks first for the calls that [`needs`] it.
pub struct Guarded {
    pub backend: Arc<dyn Backend>,
    pub guard: Arc<Guard>,
}

impl Backend for Guarded {
    fn view(&self) -> View {
        self.backend.view()
    }

    fn call(&self, call: Call, reply: Reply) {
        let action = needs(&call);
        let Some(action) = action else { return self.backend.call(call, reply) };
        let (backend, guard) = (self.backend.clone(), self.guard.clone());
        let held = Arc::new(Mutex::new(Some((call, reply))));
        let there = held.clone();
        let work = move || {
            let Some((call, reply)) = there.lock().unwrap().take() else { return };
            // Where this computer cannot ask, the action goes on with a note.
            // Owner rights for another device are refused instead.
            if let Err(why) = guard.confirmer.available() {
                if action.refused_without_os() {
                    let outcome = Outcome::Failed(why);
                    refused(&backend, &call, &outcome);
                    return reply(Err(error(&outcome)));
                }
                guard.note_unable(why);
                return backend.call(call, reply);
            }
            match guard.confirmer.confirm(&guard.reason(action)) {
                Outcome::Confirmed => backend.call(call, reply),
                other => {
                    refused(&backend, &call, &other);
                    reply(Err(error(&other)))
                }
            }
        };
        if let Err(e) = std::thread::Builder::new().name("confirm".into()).spawn(work) {
            // Nothing is sent, and the caller still gets its answer.
            if let Some((_, reply)) = held.lock().unwrap().take() {
                reply(Err(error(&Outcome::Failed(e.to_string()))));
            }
        }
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

/// A request that was not confirmed is refused at the layer too, so that the
/// device is told and the journal says why. It waits for no answer.
fn refused(backend: &Arc<dyn Backend>, call: &Call, outcome: &Outcome) {
    let Call::ManagedElevate { id, node, .. } = call else { return };
    let why = if matches!(outcome, Outcome::Cancelled) { "cancelled" } else { "failed" };
    let no = Call::ManagedElevateNo { id: id.clone(), node: node.clone(), why: why.into() };
    backend.call(no, Box::new(|_| {}));
}

/// The error for something that is not [`Outcome::Confirmed`].
pub fn error(outcome: &Outcome) -> Error {
    match outcome {
        Outcome::Confirmed => Error { reason_code: String::new(), code: FAILED.into(), message: String::new() },
        Outcome::Cancelled => Error { reason_code: String::new(), code: CANCELLED.into(), message: String::new() },
        Outcome::Failed(why) => Error { reason_code: String::new(), code: FAILED.into(), message: why.clone() },
    }
}

#[cfg(test)]
mod tests;
