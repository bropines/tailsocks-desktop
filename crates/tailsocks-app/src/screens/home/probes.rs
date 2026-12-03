//! The questions for the tiles that say more than the snapshot: the traffic
//! of the devices, DNS, what is shared and the log. Each is asked only while
//! its tile can be seen, and not where tiles are arranged, as the speed is.
//! The network test is only ever started by a click; its last result is kept
//! for each tailscaled, together with the one of the network page.

use std::collections::HashMap;

use eframe::egui::{Context, Id, Ui};
use serde_json::Value;
use tailsocks_backend::diagnostics::Logs;
use tailsocks_backend::protocol::{Dns, Exposure, Netcheck, Traffic};
use tailsocks_backend::{Account, Call, Error};

use crate::home::info::Known;
use crate::i18n::I18n;
use crate::screens::tun::poll::{PAUSE, Poll};
use crate::ui::{Cx, Job};

/// Seconds between two questions of the slower kinds. Less than how long an
/// answer stays valid in [`Poll`].
const SLOW: f64 = 8.0;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Ask {
    Traffic,
    Dns,
    Exposure,
    Logs,
}

/// What is asked, and the ID of its account.
pub type Key = (Ask, String);

/// Of all accounts.
#[derive(Default)]
pub struct Probes {
    traffic: HashMap<String, Poll<Traffic>>,
    dns: HashMap<String, Poll<Dns>>,
    exposure: HashMap<String, Poll<Exposure>>,
    logs: HashMap<String, Poll<Logs>>,
    /// The network tests that were started here and have no answer yet.
    measuring: HashMap<String, Job>,
    /// Why the last one failed, for each account.
    failed: HashMap<String, String>,
}

fn poll<T: Default + serde::de::DeserializeOwned>(
    all: &mut HashMap<String, Poll<T>>,
    ui: &Ui,
    cx: &Cx,
    id: &str,
    call: impl FnOnce() -> Call,
    pause: f64,
) {
    all.entry(id.to_owned()).or_default().update(ui, cx, call, pause);
}

impl Probes {
    /// Call it once in each frame, with what the tiles that can be seen need.
    /// The others are forgotten, so an old answer is never shown again.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, seen: &[Key]) {
        let accounts = &cx.view.snapshot.accounts;
        let wanted = |ask: Ask, id: &String| seen.iter().any(|(a, i)| *a == ask && i == id);
        self.traffic.retain(|id, _| wanted(Ask::Traffic, id));
        self.dns.retain(|id, _| wanted(Ask::Dns, id));
        self.exposure.retain(|id, _| wanted(Ask::Exposure, id));
        self.logs.retain(|id, _| wanted(Ask::Logs, id));
        for (ask, id) in seen {
            if !accounts.iter().any(|account| account.id == *id) {
                continue;
            }
            let i = id.clone();
            match ask {
                Ask::Traffic => poll(&mut self.traffic, ui, cx, id, || Call::Traffic { id: i }, PAUSE),
                Ask::Dns => poll(&mut self.dns, ui, cx, id, || Call::Dns { id: i }, SLOW),
                Ask::Exposure => poll(&mut self.exposure, ui, cx, id, || Call::Exposure { id: i }, SLOW),
                Ask::Logs => {
                    let call = || Call::Logs { id: i, before: None, after: None, wait: false };
                    poll(&mut self.logs, ui, cx, id, call, SLOW);
                }
            }
        }
        self.measured(ui.ctx(), cx);
    }

    /// Looks for the answers of the network tests.
    fn measured(&mut self, ctx: &Context, cx: &Cx) {
        let mut done = Vec::new();
        for (id, job) in &self.measuring {
            let Some(result) = job.take() else { continue };
            done.push(id.clone());
            let parsed = result.and_then(|value: Value| {
                serde_json::from_value::<Netcheck>(value).map_err(|e| Error {
                    reason_code: String::new(),
                    code: "client".into(),
                    message: e.to_string(),
                })
            });
            let account = cx.view.snapshot.accounts.iter().find(|account| account.id == *id);
            match (parsed, account) {
                (Ok(check), Some(account)) => remember_netcheck(ctx, account, check),
                (Err(e), _) => _ = self.failed.insert(id.clone(), crate::errors::Failure::from(e).reason(cx.i18n)),
                _ => {}
            }
        }
        for id in done {
            self.measuring.remove(&id);
        }
    }

    /// Starts the network test, unless one runs.
    pub fn measure(&mut self, ui: &Ui, cx: &Cx, id: &str) {
        if self.measuring.contains_key(id) {
            return;
        }
        self.failed.remove(id);
        self.measuring.insert(id.to_owned(), cx.call(ui, Call::Netcheck { id: id.to_owned() }));
    }

    pub fn is_measuring(&self, id: &str) -> bool {
        self.measuring.contains_key(id)
    }

    /// What is known for the tiles of this account.
    pub fn known<'a>(&'a self, ctx: &Context, account: &Account) -> (Known<'a>, Option<Netcheck>) {
        let id = &account.id;
        let known = Known {
            traffic: self.traffic.get(id).and_then(|p| p.value.as_ref()),
            dns: self.dns.get(id).and_then(|p| p.value.as_ref()),
            exposure: self.exposure.get(id).and_then(|p| p.value.as_ref()),
            logs: self.logs.get(id).and_then(|p| p.value.as_ref()),
            netcheck: None,
            problem: self.failed.get(id).map_or("", String::as_str),
        };
        (known, last_netcheck(ctx, account))
    }

    /// Why the last question of this kind failed, or empty.
    pub fn problem(&self, ask: Ask, id: &str, i18n: &I18n) -> String {
        let failure = match ask {
            Ask::Traffic => self.traffic.get(id).map(|p| &p.problem),
            Ask::Dns => self.dns.get(id).map(|p| &p.problem),
            Ask::Exposure => self.exposure.get(id).map(|p| &p.problem),
            Ask::Logs => self.logs.get(id).map(|p| &p.problem),
        };
        failure.filter(|f| !f.is_empty()).map_or_else(String::new, |f| f.reason(i18n))
    }
}

/// Only for the same process of tailscaled: another one has measured nothing.
fn netcheck_id(account: &Account) -> Id {
    Id::unique(("last network test", &account.id, account.pid))
}

/// Keeps the last result of a network test, of this page or of the network
/// page, until the window is closed.
pub fn remember_netcheck(ctx: &Context, account: &Account, check: Netcheck) {
    ctx.data_mut(|data| data.insert_temp(netcheck_id(account), check));
}

pub fn last_netcheck(ctx: &Context, account: &Account) -> Option<Netcheck> {
    ctx.data(|data| data.get_temp(netcheck_id(account)))
}
