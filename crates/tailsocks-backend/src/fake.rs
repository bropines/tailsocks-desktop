use std::sync::Mutex;

use serde_json::Value;

use crate::{Backend, Build, Call, Error, Reply, View};

/// Answers a call, or leaves it to [`Fake::answers`] with `None`.
pub type Answer = Box<dyn Fn(&Call) -> Option<Result<Value, Error>> + Send + Sync>;

/// A backend without a layer. Every call gets its answer from `answer`, the
/// next one from `answers`, or an empty success, at once.
#[derive(Default)]
pub struct Fake {
    pub view: Mutex<View>,
    pub answers: Mutex<Vec<Result<Value, Error>>>,
    pub calls: Mutex<Vec<Call>>,
    pub reconnects: Mutex<usize>,
    pub answer: Option<Answer>,
    /// `None` has this version, and no time.
    pub layer: Mutex<Option<Build>>,
    pub replaced: Mutex<Vec<Build>>,
    pub capabilities: Mutex<Vec<String>>,
}

impl Fake {
    fn next(&self) -> Result<Value, Error> {
        let mut answers = self.answers.lock().unwrap();
        if answers.is_empty() { Ok(Value::Object(Default::default())) } else { answers.remove(0) }
    }
}

impl Backend for Fake {
    fn view(&self) -> View {
        self.view.lock().unwrap().clone()
    }

    fn call(&self, call: Call, reply: Reply) {
        let answer = self.answer.as_ref().and_then(|answer| answer(&call));
        self.calls.lock().unwrap().push(call);
        reply(answer.unwrap_or_else(|| self.next())); // without a lock: it may use the backend
    }

    fn reconnect(&self) {
        *self.reconnects.lock().unwrap() += 1;
    }

    fn layer(&self) -> Option<Build> {
        let same = || Build { version: env!("CARGO_PKG_VERSION").into(), ..Build::default() };
        Some(self.layer.lock().unwrap().clone().unwrap_or_else(same))
    }

    fn can(&self, capability: &str) -> bool {
        self.capabilities.lock().unwrap().iter().any(|c| c == capability)
    }

    fn replace(&self, old: Build, reply: Reply) {
        self.replaced.lock().unwrap().push(old);
        reply(self.next());
    }
}
