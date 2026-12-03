//! Features that are new and hardly tested. Each group has a switch in the
//! settings, which is off at first. A switch only shows or hides the ways to
//! a feature: it never changes the layer, an account or anything that runs,
//! and the command line does not know it.
//!
//! All groups are in [`GROUPS`], and every way to one of them asks [`shown`].
//! A new group needs a [`Feature`], an entry there, its texts in `exp.ftl` and
//! `find.ftl`, its title in the list of the search's test, and a field in
//! `backup/fields.rs`. One that is prepared has `ready: false`: then it is
//! nowhere. To connect it, set that to `true`, tell in `known` how to find out
//! whether it is in use, and ask [`shown`] at each way to it.

use std::collections::HashMap;
use std::sync::{Arc, Mutex};

use eframe::egui::{Context, Id, Ui};
use serde::de::DeserializeOwned;
use serde::{Deserialize, Deserializer, Serialize, Serializer};
use serde_json::Value;
use tailsocks_backend::protocol::admin::Profiles;
use tailsocks_backend::protocol::{DriveShares, Exposure, NodeOptions, RemoteList, Tun};
use tailsocks_backend::{Account, Call, Link, Process};

use crate::screens::settings::table;
use crate::screens::tun::poll::{PAUSE, Poll};
use crate::ui::Cx;

#[derive(Clone, Copy, Debug, PartialEq, Eq, Hash)]
pub enum Feature {
    Share,
    Offer,
    Tailcat,
    Admin,
    Remote,
    ByeDpi,
    LockSign,
    ExtraArgs,
    WebDav,
    Tv,
    Folders,
    Lan,
    Managed,
    Agents,
    Tun,
}

/// Whether something of a group is active or set up.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum There {
    No,
    Yes,
    /// Nothing is hidden because of it.
    Unknown,
}

impl There {
    fn from(there: bool) -> There {
        if there { There::Yes } else { There::No }
    }

    /// Of several, also of none.
    fn any(all: impl Iterator<Item = There>) -> There {
        all.fold(There::No, |one, other| match (one, other) {
            (There::Yes, _) | (_, There::Yes) => There::Yes,
            (There::Unknown, _) | (_, There::Unknown) => There::Unknown,
            _ => There::No,
        })
    }
}

/// How it is known whether a group is in use.
enum Known {
    /// Nothing of it stays, so there is nothing to turn off.
    Never,
    App(fn(&Probe) -> There),
    Account(fn(&Probe, &Account) -> There),
}

pub struct Group {
    pub feature: Feature,
    /// In the files of the settings, so it never changes.
    pub id: &'static str,
    /// The messages of its switch. A third one is the title with "-line".
    pub title: &'static str,
    pub info: &'static str,
    /// It can let others in, or give access to something of this computer.
    pub opens: bool,
    /// What exists is always shown elsewhere, with the way to remove it. So
    /// only what is new needs the switch, whatever is in use.
    pub only_new: bool,
    /// The titles of what is hidden in the settings: categories with all that
    /// is in them, and single settings.
    places: &'static [&'static str],
    known: Known,
    /// The app has this feature.
    pub ready: bool,
}

const COUNT: usize = 15;

/// In the order of the switches, and of [`Feature`].
pub static GROUPS: [Group; COUNT] = ALL;

const ALL: [Group; COUNT] = [
    Group {
        opens: true,
        only_new: true,
        known: Known::Account(shares),
        ..group(Feature::Share, "share", "exp-share", "exp-share-hint")
    },
    Group {
        opens: true,
        places: &["offers-title"],
        known: Known::Account(offers),
        ..group(Feature::Offer, "offer", "exp-offer", "exp-offer-hint")
    },
    Group {
        opens: true,
        known: Known::App(tunnels),
        ..group(Feature::Tailcat, "tailcat", "exp-tailcat", "exp-tailcat-hint")
    },
    Group { known: Known::App(profiles), ..group(Feature::Admin, "admin", "exp-admin", "exp-admin-hint") },
    Group { known: Known::Account(paired), ..group(Feature::Remote, "remote", "exp-remote", "exp-remote-hint") },
    Group {
        places: &["byedpi", "byedpi-program"],
        known: Known::Account(byedpi),
        ..group(Feature::ByeDpi, "byedpi", "exp-byedpi", "exp-byedpi-hint")
    },
    // A signature cannot be turned off again, so nothing is in use.
    Group { only_new: true, ..group(Feature::LockSign, "lock_sign", "exp-lock", "exp-lock-hint") },
    Group { places: &["extra-title"], ..group(Feature::ExtraArgs, "extra_args", "exp-extra", "exp-extra-hint") },
    Group {
        opens: true,
        places: &["drive-guard-redirects", "drive-guard-pages"],
        known: Known::Account(webdav),
        ..group(Feature::WebDav, "webdav", "exp-webdav", "exp-webdav-hint")
    },
    // What is sent stays on its page until the user has seen how it ended.
    group(Feature::Tv, "tv", "exp-tv", "exp-tv-hint"),
    Group {
        opens: true,
        known: Known::Account(folders),
        ..group(Feature::Folders, "folders", "exp-folders", "exp-folders-hint")
    },
    Group {
        opens: true,
        places: &["lan-title", "lan-auth-delay"],
        known: Known::Account(lan),
        ..group(Feature::Lan, "lan", "exp-lan", "exp-lan-hint")
    },
    Group {
        opens: true,
        places: &["managed-title"],
        known: Known::Account(managed),
        ..group(Feature::Managed, "managed", "exp-managed", "exp-managed-hint")
    },
    // Not hidden: the category is always in the list and in the search, and
    // while this is off its page only says so and has the switch.
    Group {
        opens: true,
        known: Known::App(agents),
        ..group(Feature::Agents, "agents", "exp-agents", "exp-agents-hint")
    },
    // A service that is installed or answers keeps it shown, so that it can
    // always be turned off. Until then the app asks only tun.status.
    Group {
        places: &["settings-tun"],
        known: Known::App(tun),
        ..group(Feature::Tun, "tun", "exp-tun", "exp-tun-hint")
    },
];

const fn group(feature: Feature, id: &'static str, title: &'static str, info: &'static str) -> Group {
    let (places, known): (&[&str], _) = (&[], Known::Never);
    Group { feature, id, title, info, opens: false, only_new: false, places, known, ready: true }
}

/// The switches for the table of the settings, and so for the search.
pub static SETTINGS: [table::Setting; COUNT] = {
    let (groups, mut all, mut n) = (&ALL, [table::setting("", ""); COUNT], 0);
    while n < COUNT {
        all[n] = table::setting(groups[n].title, groups[n].info);
        if !groups[n].ready {
            all[n].here = table::nowhere;
        }
        n += 1;
    }
    all
};

/// What the user has turned on. Only a true value is on: one that is missing,
/// old or something else is off, and never breaks the other settings.
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct Switches([bool; COUNT]);

impl Switches {
    pub fn is_on(&self, feature: Feature) -> bool {
        self.0[feature as usize]
    }

    pub fn set(&mut self, feature: Feature, on: bool) {
        self.0[feature as usize] = on;
    }
}

impl Serialize for Switches {
    fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        s.collect_map(GROUPS.iter().map(|group| (group.id, self.is_on(group.feature))))
    }
}

impl<'de> Deserialize<'de> for Switches {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<Switches, D::Error> {
        let all = Value::deserialize(d)?;
        let mut switches = Switches::default();
        for group in &GROUPS {
            switches.set(group.feature, all.get(group.id).and_then(Value::as_bool) == Some(true));
        }
        Ok(switches)
    }
}

/// The switches for all pages. Until they are published, all are off.
#[derive(Clone, Copy, Default)]
struct Published {
    switches: Switches,
    all: bool,
}

fn published_id() -> Id {
    Id::unique("experimental features")
}

/// Call it in each frame, before any page. `all` is for the demo, which shows
/// everything.
pub fn publish(ctx: &Context, switches: Switches, all: bool) {
    ctx.data_mut(|data| data.insert_temp(published_id(), Published { switches, all }));
}

fn wanted_id() -> Id {
    Id::unique("experimental feature to turn on")
}

/// Turns on the switch of a group, like the one in the settings. Only call it
/// for a click on a button that says so.
pub fn turn_on(ctx: &Context, feature: Feature) {
    ctx.data_mut(|data| data.insert_temp(wanted_id(), Some(feature)));
}

/// The switch to turn on now, once.
pub fn take_wanted(ctx: &Context) -> Option<Feature> {
    ctx.data_mut(|data| data.remove_temp::<Option<Feature>>(wanted_id())).flatten()
}

/// For tests of the pages, which are not about the switches.
#[cfg(test)]
pub fn show_all(ctx: &Context) {
    publish(ctx, Switches::default(), true);
}

fn group_of(feature: Feature) -> &'static Group {
    &GROUPS[feature as usize]
}

/// Whether a way to the feature is shown, for the chosen account if it belongs
/// to one. `open` says that something of it is open right there, such as a
/// call that runs, an error, or what the user has typed: that stays.
///
/// Only ways to a page ask this. A page that is open stays until the user
/// leaves it.
pub fn shown(ui: &Ui, cx: &Cx, feature: Feature, open: bool) -> bool {
    let group = group_of(feature);
    let Published { switches, all } = ui.data(|data| data.get_temp(published_id())).unwrap_or_default();
    if !group.ready {
        return false;
    }
    if all || open || switches.is_on(feature) {
        return true;
    }
    !group.only_new && there(ui, cx, group, cx.account()) != There::No
}

/// The title of the switch to show instead of what has this title in the
/// settings, if that is hidden.
pub fn switch_instead(ui: &Ui, cx: &Cx, title: &str, open: impl FnOnce(Feature) -> bool) -> Option<&'static str> {
    let group = group_at(title)?;
    (!shown(ui, cx, group.feature, open(group.feature))).then_some(group.title)
}

/// Whether the first answer about what has this title is still on its way, or
/// the app still connects. Until then [`switch_instead`] cannot say for sure.
pub fn is_awaited(ui: &Ui, cx: &Cx, title: &str) -> bool {
    let Some(group) = group_at(title).filter(|group| !matches!(group.known, Known::Never)) else { return false };
    if cx.view.link != Link::Connected {
        return cx.view.link == Link::Connecting;
    }
    let Some(account) = cx.account() else { return false };
    let polls = ui.data_mut(|data| data.get_temp_mut_or_default::<Polls>(polls_id()).clone());
    let polls = polls.0.lock().unwrap();
    let poll = polls.get(&(group.feature, account.id.clone(), account.pid));
    poll.is_some_and(|poll| poll.value.is_none() && poll.problem.is_empty())
}

/// The group of a category or a setting.
fn group_at(title: &str) -> Option<&'static Group> {
    let category = table::category_of(title).map(|category| category.title);
    GROUPS.iter().find(|group| group.places.iter().any(|place| *place == title || category == Some(*place)))
}

/// The same for all accounts, for the page with the switches.
pub fn in_use(ui: &Ui, cx: &Cx, feature: Feature) -> There {
    let group = group_of(feature);
    match group.known {
        Known::Account(_) if cx.view.link == Link::Connected => {
            There::any(cx.view.snapshot.accounts.iter().map(|account| there(ui, cx, group, Some(account))))
        }
        _ => there(ui, cx, group, None),
    }
}

fn there(ui: &Ui, cx: &Cx, group: &Group, account: Option<&Account>) -> There {
    let probe = Probe { ui, cx, feature: group.feature };
    match (&group.known, account) {
        (Known::Never, _) => There::No,
        // What is known is only the last state.
        _ if cx.view.link != Link::Connected => There::Unknown,
        (Known::App(known), _) => known(&probe),
        (Known::Account(known), Some(account)) => known(&probe, account),
        (Known::Account(_), None) => There::No,
    }
}

/// The group, the account and its tailscaled.
type Key = (Feature, String, u32);

/// What the snapshot does not have. It is only asked for while something that
/// depends on it is drawn, and an old answer or an error is not known.
#[derive(Clone, Default)]
struct Polls(Arc<Mutex<HashMap<Key, Poll<Value>>>>);

fn polls_id() -> Id {
    Id::unique("experimental features in use")
}

struct Probe<'a, 'b> {
    ui: &'a Ui,
    cx: &'a Cx<'b>,
    feature: Feature,
}

impl Probe<'_, '_> {
    /// Asks the layer. The call must change nothing, and must ask no other
    /// device and no server.
    fn ask<T: DeserializeOwned>(
        &self,
        account: Option<&Account>,
        call: impl FnOnce() -> Call,
        there: impl FnOnce(T) -> There,
    ) -> There {
        let polls = self.ui.data_mut(|data| data.get_temp_mut_or_default::<Polls>(polls_id()).clone());
        let mut polls = polls.0.lock().unwrap();
        let accounts = &self.cx.view.snapshot.accounts;
        polls.retain(|(_, id, pid), _| id.is_empty() || accounts.iter().any(|a| a.id == *id && a.pid == *pid));
        let (id, pid) = account.map_or_else(Default::default, |account| (account.id.clone(), account.pid));
        let poll = polls.entry((self.feature, id, pid)).or_default();
        poll.update(self.ui, self.cx, call, PAUSE);
        let answer = poll.value.as_ref().and_then(|value| T::deserialize(value).ok());
        answer.map_or(There::Unknown, there)
    }
}

fn shares(probe: &Probe, account: &Account) -> There {
    if account.process != Process::Running {
        return There::Unknown;
    }
    let call = || Call::Exposure { id: account.id.clone() };
    probe.ask(Some(account), call, |exposure: Exposure| match exposure.serve {
        None => There::Unknown,
        Some(serve) => {
            let services = serve.services.is_some_and(|services| !services.list.is_empty());
            let there = services || !serve.entries.is_empty() || !serve.paused.is_empty() || !serve.fixed.is_empty();
            if !there && !serve.paused_problem.is_empty() { There::Unknown } else { There::from(there) }
        }
    })
}

/// Only a running tailscaled can be asked.
fn offers(probe: &Probe, account: &Account) -> There {
    if account.process != Process::Running {
        return There::Unknown;
    }
    probe.ask(
        Some(account),
        || Call::NodeOptions { id: account.id.clone() },
        |o: NodeOptions| {
            let routes = !o.routes.is_empty() || o.learned > 0 || o.app_connector;
            let relay = o.relay.is_some() || !o.relay_addresses.is_empty();
            There::from(o.exit_node || routes || relay || !o.tags.is_empty() || o.posture || o.ssh)
        },
    )
}

/// `None` is an older layer, or one that cannot read them.
fn tunnels(probe: &Probe) -> There {
    let tailcat = probe.cx.view.snapshot.tailcat.as_ref();
    tailcat.map_or(There::Unknown, |all| There::from(!all.tunnels.is_empty()))
}

fn profiles(probe: &Probe) -> There {
    probe.ask(None, || Call::AdminProfiles {}, |all: Profiles| There::from(!all.profiles.is_empty()))
}

/// The snapshot also says 0 if the list cannot be read.
fn paired(probe: &Probe, account: &Account) -> There {
    if account.remote_paired > 0 {
        return There::Yes;
    }
    let call = || Call::RemoteList { id: account.id.clone() };
    probe.ask(Some(account), call, |list: RemoteList| match list.problem.as_str() {
        "" => There::from(!list.devices.is_empty()),
        _ => There::Unknown,
    })
}

/// Its program and flags are set up too. `None` is an older layer.
fn byedpi(_: &Probe, account: &Account) -> There {
    let o = &account.options;
    let set_up = o.byedpi || o.byedpi_no_ipv6 || !o.byedpi_flags.is_empty() || !o.byedpi_program.is_empty();
    match account.byedpi.as_ref().map(|now| now.state.as_str()) {
        _ if set_up => There::Yes,
        Some("stopped") => There::No,
        Some("running" | "waiting" | "failed") => There::Yes,
        _ => There::Unknown,
    }
}

/// It has an address once it was on, and keeps it. A protection that is off
/// counts too. `None` is an older layer.
fn webdav(_: &Probe, account: &Account) -> There {
    let Some(proxy) = &account.drive_proxy else { return There::Unknown };
    let changed = proxy.read_only || proxy.allow_redirects || proxy.allow_any_pages;
    match proxy.state.as_str() {
        _ if proxy.on || changed || !proxy.addr.is_empty() => There::Yes,
        "off" => There::No,
        "starting" | "open" | "failed" => There::Yes,
        _ => There::Unknown,
    }
}

/// Folders that are only listed count too: another program may have added
/// them. `None` is an older layer. Only a running tailscaled knows the list.
fn folders(probe: &Probe, account: &Account) -> There {
    match &account.sharing {
        None => return There::Unknown,
        Some(now) if now.on || now.served > 0 || !now.problem.is_empty() => return There::Yes,
        Some(_) if account.process != Process::Running => return There::Unknown,
        Some(_) => {}
    }
    let call = || Call::DriveShares { id: account.id.clone() };
    probe.ask(Some(account), call, |all: DriveShares| match (all.problem.as_str(), all.known) {
        // Something may still run, or be shared again after the next start.
        ("share_running" | "share_unsaved", _) => There::Yes,
        _ if all.on || !all.shares.is_empty() => There::Yes,
        // What was agreed to cannot be read, so "off" is not known either.
        ("share_consent", _) => There::Unknown,
        (_, true) => There::No,
        (_, false) => There::Unknown,
    })
}

/// Addresses that were chosen or that may still be open, or only a problem,
/// without any address. An older layer does not say that there are none.
fn lan(_: &Probe, account: &Account) -> There {
    if account.options.lan_auth_delay_off {
        return There::Yes;
    }
    match (&account.lan, account.lan_known) {
        (Some(_), _) => There::Yes,
        (None, true) => There::No,
        (None, false) => There::Unknown,
    }
}

/// Also what has happened, until it was seen. `None` is an older layer.
fn managed(_: &Probe, account: &Account) -> There {
    use crate::screens::managed::words::in_use;
    let Some(now) = &account.managed else { return There::Unknown };
    let known = ["off", "waiting", "starting", "open", "failed"].contains(&now.state.as_str());
    let nothing_else = tailsocks_backend::protocol::Managed { state: "off".into(), ..now.clone() };
    match now.state.as_str() {
        _ if in_use(&nothing_else) => There::Yes,
        _ if !known => There::Unknown,
        _ => There::from(in_use(now)),
    }
}

/// Also tokens that cannot be read. `None` is an older layer.
fn agents(probe: &Probe) -> There {
    let agents = probe.cx.view.snapshot.agents.as_ref();
    agents.map_or(There::Unknown, |now| There::from(crate::screens::agents::in_use(now)))
}

/// Only a layer that may talk to the service is asked. A service that answers,
/// or that is installed and does not answer, is in use. An older layer does
/// not say whether it is installed.
fn tun(probe: &Probe) -> There {
    if !crate::screens::tun::available(probe.cx.backend) {
        return There::No; // nothing of TUN can be shown or done
    }
    probe.ask(None, || Call::TunStatus {}, |tun: Tun| tun_there(&tun))
}

fn tun_there(tun: &Tun) -> There {
    match (tun.service.as_str(), tun.installed) {
        ("answers", _) | (_, Some(true)) => There::Yes,
        ("absent", Some(false)) => There::No,
        _ => There::Unknown,
    }
}

#[cfg(test)]
mod tests;
