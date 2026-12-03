//! What the app knows about the world behind it. The user interface only uses
//! [`Backend`], so it runs the same with the real layer ([`Client`]) and with
//! a [`Fake`] in tests and design work.

mod client;
pub mod diagnostics;
mod fake;
mod layer;
pub mod networks;
pub mod protocol;
mod transport;

use std::sync::Arc;

pub use client::{Client, Options};
pub use fake::Fake;
pub use layer::{Age, Build};
pub use protocol::{Account, Call, Error, Node, Process, Snapshot};

/// The connection to the layer.
#[derive(Clone, Debug, Default, PartialEq)]
pub enum Link {
    /// Being started or connected.
    #[default]
    Connecting,
    Connected,
    /// The layer ended on purpose. [`Backend::reconnect`] starts it again.
    Stopped,
    /// The running layer has another version and the message says which.
    /// [`Backend::reconnect`] replaces it; the accounts go on running.
    WrongVersion(String),
    /// It does not work, for this reason. The client goes on trying.
    Failed(String),
}

#[derive(Clone, Debug, Default)]
pub struct View {
    pub link: Link,
    /// The last known state. It is only current while `link` is `Connected`.
    pub snapshot: Arc<Snapshot>,
}

pub type Reply = Box<dyn FnOnce(Result<serde_json::Value, Error>) + Send>;

/// Nothing here blocks, so the user interface may call it while drawing.
pub trait Backend: Send + Sync {
    fn view(&self) -> View;
    /// Sends `call`. `reply` is called exactly once, on another thread. Success
    /// does not change the view by itself: the change comes as a snapshot.
    fn call(&self, call: Call, reply: Reply);
    /// See [`Link::Stopped`] and [`Link::WrongVersion`].
    fn reconnect(&self);
    /// The layer of the last connection, or the one that refused it with
    /// [`Link::WrongVersion`]. `None` if it has not said what it is.
    fn layer(&self) -> Option<Build> {
        None
    }
    /// Whether the layer of the last connection has a capability, such as
    /// [`protocol::TUN_PREVIEW`]. Only the layer decides that. A backend that
    /// wraps another one must ask it.
    fn can(&self, _capability: &str) -> bool {
        false
    }
    /// Only after the user's click: replaces the layer `old`, and no other
    /// one. Its accounts go on running. `reply` comes when the new one is
    /// connected, or with what is true instead.
    fn replace(&self, _old: Build, reply: Reply) {
        reply(Err(Error {
            reason_code: String::new(),
            code: "client".into(),
            message: "there is nothing to replace".into(),
        }));
    }
}
