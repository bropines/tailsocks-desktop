//! AI agents: the user's side only. What an agent itself calls is not here,
//! so the app can never do it. See `go/internal/protocol/agents.go`.

use serde::{Deserialize, Serialize};

use super::{is_zero, is_zero_i64};

/// It is in the snapshot of every layer that knows tokens, and has no part of
/// one.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct Agents {
    /// Also those that have expired.
    pub tokens: u32,
    /// Why every agent is refused. Then `tokens` is not known.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub problem: String,
    /// What may come back after a restart.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub unsaved: String,
    /// They wait for the user.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub questions: Vec<AgentQuestion>,
}

/// One call of an agent, with exactly these parameters. Nothing in it changes.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct AgentQuestion {
    pub id: String,
    /// The name of the token.
    pub agent: String,
    /// One that the app does not know can only be refused.
    pub tool: String,
    /// "normal" or "risky". Others may come.
    pub class: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account_name: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub details: Vec<AgentDetail>,
    /// Unix time, when it ends without an answer.
    pub until: i64,
}

/// The same for one that the app does not know. Names can come from a tailnet.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct AgentDetail {
    pub key: String,
    pub value: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct AgentsPage {
    pub agents: Agents,
    pub tokens: Vec<AgentToken>,
    /// The last calls, the newest first.
    pub events: Vec<AgentEvent>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub events_problem: String,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct AgentToken {
    pub id: String,
    /// What [`super::Call::AgentsChange`] needs: it grows with every change.
    pub rev: i64,
    pub name: String,
    /// "read", "ask", "normal" or "full". Others may come.
    pub level: String,
    /// Empty is all accounts, also new ones.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub accounts: Vec<String>,
    pub created: i64,
    /// 0 is never.
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub expires: i64,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub expired: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub last_call: Option<AgentEvent>,
}

#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
pub struct AgentEvent {
    pub at: i64,
    /// The ID of the token, or empty if it is not known.
    pub token: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    pub tool: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub account: String,
    /// "done", "failed" or "refused". Others may come.
    pub result: String,
    /// So many calls in a row.
    #[serde(default, skip_serializing_if = "is_zero")]
    pub count: u32,
}

/// It has no `Debug` on purpose: only here is the token itself.
#[derive(Clone, PartialEq, Deserialize, Serialize)]
pub struct AgentCreated {
    pub id: String,
    pub token: String,
}
