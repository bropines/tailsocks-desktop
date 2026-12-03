//! An encrypted backup, without keys of nodes. See `docs/BACKUP.md`.
//!
//! The layer makes what is in the file, and only it decrypts one. The app has
//! the user's permission for the file that they chose, so it reads and writes
//! it, and sends the bytes. [`place`] gives a whole new file its name or makes
//! none, [`create`] makes a backup, and [`restore`] reads one and knows what
//! the user has chosen.

pub mod base64;
pub mod create;
pub mod place;
pub mod presets;
pub mod restore;

use std::sync::{Arc, mpsc};

use serde::de::DeserializeOwned;
use serde_json::Value;
use tailsocks_backend::{Backend, Call, Error};

use crate::errors::Failure;

/// An error of the app's own, with a code that has a text in the errors.
fn failure(code: &str, message: String) -> Failure {
    Error { reason_code: String::new(), code: code.into(), message }.into()
}

/// Waits for the answer, so never call it while drawing. The backend always
/// answers, if only that it got no answer.
fn ask(backend: &Arc<dyn Backend>, call: Call) -> Result<Value, Error> {
    let (answer, answered) = mpsc::channel();
    backend.call(call, Box::new(move |result| _ = answer.send(result)));
    let lost = || Error { reason_code: String::new(), code: "client".into(), message: "there is no answer".into() };
    answered.recv().unwrap_or_else(|_| Err(lost()))
}

fn read<T: DeserializeOwned>(answer: Value) -> Result<T, Error> {
    // Its error could show a part of the answer.
    serde_json::from_value(answer).map_err(|_| Error {
        reason_code: String::new(),
        code: "client".into(),
        message: "the answer cannot be read".into(),
    })
}
