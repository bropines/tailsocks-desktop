//! What this computer offers to the other devices of a tailnet, and what its
//! server learns about it. tailscaled is asked for it while it is drawn, and
//! whatever opens something has its question first.

mod change;
#[cfg(test)]
mod tests;

use std::collections::HashMap;

use eframe::egui::Ui;
use tailsocks_backend::protocol::NodeOptions;
use tailsocks_backend::{Account, Call, Process};

use self::change::{Change, Question};
use super::page;
use super::settings::edit::Action;
use super::settings::rows::{self, Words};
use super::tun::poll::{PAUSE, Poll};
use crate::design::Tone;
use crate::design::look::Os;
use crate::design::parts::{self, Group};
use crate::ui::Cx;

pub fn has_ssh(os: Os) -> bool {
    os != Os::Windows
}

pub fn has_posture(os: Os) -> bool {
    os == Os::Windows
}

#[derive(Default)]
pub struct Section(HashMap<String, Form>);

impl Section {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        self.0.entry(account.id.clone()).or_default().ui(ui, cx, account);
    }

    /// Something of it is open for this account: a question, a call, its
    /// error, or what the person has typed.
    pub fn holds(&self, id: &str) -> bool {
        let holds = |form: &Form| {
            let drafts = [&form.routes, &form.tags, &form.port].iter().any(|draft| draft.is_some());
            drafts || form.asking.is_some() || form.change.job.is_some() || !form.change.error.is_empty()
        };
        self.0.get(id).is_some_and(holds)
    }
}

#[derive(Default)]
struct Form {
    /// Of the tailscaled that was asked.
    pid: u32,
    poll: Poll<NodeOptions>,
    asking: Option<Change>,
    /// The last change. Its result is shown below the group `place`.
    sent: Option<Change>,
    change: Action,
    place: &'static str,
    /// What the person types, until it is saved.
    routes: Option<String>,
    tags: Option<String>,
    port: Option<String>,
}

/// What is known, or why nothing is.
type Now<'a> = Result<&'a NodeOptions, String>;

fn now<'a>(cx: &Cx, account: &Account, poll: &'a Poll<NodeOptions>) -> Now<'a> {
    if let Some(why) = rows::offline(cx) {
        return Err(why);
    }
    match &poll.value {
        _ if account.process != Process::Running => Err(cx.t("settings-not-running")),
        Some(options) if !options.profile => Err(cx.t("settings-needs-login")),
        Some(options) => Ok(options),
        None if !poll.problem.is_empty() => Err(poll.problem.reason(cx.i18n)),
        None => Err(cx.t("app-working")),
    }
}

/// `value` is also there if it cannot be changed, but only if it is known.
fn switch(group: &mut Group, words: Words, now: &Now, value: fn(&NodeOptions) -> bool) -> Option<bool> {
    match now {
        Ok(options) => rows::switch(group, &words, Some(value(options))),
        Err(why) => rows::switch(group, &words.blocked(Some(why.clone())), None),
    }
}

/// A field with `current`. Returns what the person wants to save.
fn field(
    group: &mut Group,
    cx: &Cx,
    (title, words): (&str, Words),
    current: Result<String, &String>,
    draft: &mut Option<String>,
) -> Option<String> {
    match current {
        Ok(current) => rows::draft_row(group, cx, (title, &words), (draft, current.as_str())),
        Err(why) => {
            group.fact(words.state(Tone::Unknown, why.clone()).row());
            None
        }
    }
}

/// Offering something is only half of it: the administrator has to agree.
fn approval(cx: &Cx, words: Words, known: bool, waiting: bool) -> Words {
    match (known, waiting) {
        (false, _) => words.state(Tone::Unknown, cx.t("offers-approval-unknown")),
        (true, true) => words.state(Tone::Warn, cx.t("offers-waiting")),
        (true, false) => words.state(Tone::Good, cx.t("offers-approved")),
    }
}

fn exit_words(cx: &Cx, account: &Account, now: &Now) -> Words {
    let words = Words::new(cx, "offers-exit", &["offers-exit-hint", "offers-approval-hint", "offers-tun-hint"]);
    match now {
        Ok(options) if options.exit_node => approval(cx, words, options.known, options.exit_node_waiting),
        // tailscaled refuses both at once.
        Ok(_) if !account.exit_node.is_empty() => words.blocked(Some(cx.t("offers-exit-used"))),
        _ => words,
    }
}

fn routes_words(cx: &Cx, now: &Now) -> Words {
    let hints = ["offers-routes-hint", "offers-routes-self-hint", "offers-approval-hint", "offers-tun-hint"];
    let words = Words::new(cx, "offers-routes", &hints);
    let Ok(options) = now else { return words };
    let waiting = options.routes_waiting.join(", ");
    let words = match options.routes.is_empty() {
        true => words,
        false => approval(cx, words, options.known, !waiting.is_empty()),
    };
    match waiting.is_empty() {
        true => words,
        false => words.more(&cx.i18n.tf("offers-routes-waiting", &[("networks", waiting.into())])),
    }
}

fn connector_words(cx: &Cx, now: &Now) -> Words {
    let words = Words::new(cx, "offers-connector", &["offers-connector-hint", "offers-connector-off-hint"]);
    let words = if Os::THIS == Os::Mac { words.more(&cx.t("offers-connector-mac")) } else { words };
    match now {
        Ok(options) if options.app_connector => {
            let count = i64::from(options.learned);
            words.line(cx.i18n.tf("offers-connector-learned", &[("count", count.into())]))
        }
        _ => words,
    }
}

fn user(cx: &Cx, name: &str) -> String {
    if name.is_empty() { cx.t("offers-user-unknown") } else { name.to_owned() }
}

fn ssh_words(cx: &Cx, now: &Now) -> Words {
    let words = Words::new(cx, "offers-ssh", &["offers-ssh-hint", "offers-ssh-port-hint", "offers-ssh-refused-hint"]);
    match now {
        Ok(options) if options.ssh && options.known && options.ssh_refused => {
            words.state(Tone::Bad, cx.t("offers-ssh-refused"))
        }
        Ok(options) if options.ssh => {
            let user = user(cx, &options.ssh_user);
            words.state(Tone::Warn, cx.i18n.tf("offers-ssh-on", &[("user", user.into())]))
        }
        _ => words,
    }
}

fn tags_words(cx: &Cx, now: &Now) -> Words {
    let words = Words::new(cx, "offers-tags", &["offers-tags-hint", "offers-tags-login-hint"]);
    let Ok(options) = now else { return words };
    let same =
        options.tags.len() == options.tags_now.len() && options.tags.iter().all(|t| options.tags_now.contains(t));
    let has = [("tags", options.tags_now.join(", ").into())];
    match () {
        _ if options.tags.is_empty() && options.tags_now.is_empty() => words,
        _ if !options.known => words.state(Tone::Unknown, cx.t("offers-approval-unknown")),
        _ if same => words.state(Tone::Good, cx.t("offers-tags-same")),
        _ if options.tags_now.is_empty() => words.state(Tone::Warn, cx.t("offers-tags-none")),
        // An auth key can have tags too.
        _ => words.state(Tone::Info, cx.i18n.tf("offers-tags-now", &has)),
    }
}

fn relay_words(cx: &Cx, now: &Now) -> Words {
    let words = Words::new(cx, "offers-relay", &["offers-relay-hint", "offers-relay-rules-hint"]);
    let Ok(options) = now else { return words };
    match options.relay_addresses.is_empty() {
        _ if options.relay.is_some() && options.known && options.relay_refused => {
            words.state(Tone::Bad, cx.t("offers-relay-refused"))
        }
        true => words,
        false => {
            let addresses = [("addresses", options.relay_addresses.join(", ").into())];
            words.line(cx.i18n.tf("offers-relay-addresses", &addresses))
        }
    }
}

impl Form {
    fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        self.update(ui, cx, account);
        let value = self.poll.value.clone();
        let shown = now(cx, account, &self.poll).map(|_| value.unwrap_or_default());
        let now: Now = shown.as_ref().map_err(String::clone);
        if let Ok(options) = &now
            && account.prefs.as_ref().is_some_and(|prefs| prefs.shields_up)
            && (options.exit_node || options.app_connector || options.ssh || !options.routes.is_empty())
        {
            let words = Words::new(cx, "offers-shields", &["offers-shields-hint"]);
            rows::problem(ui, cx, "shields", &words.state(Tone::Info, cx.t("offers-shields-line")));
            parts::gap(ui);
        }
        let change = self.traffic_ui(ui, cx, account, &now);
        self.after(ui, cx, "traffic", change, &now, account);
        parts::gap(ui);
        let change = self.access_ui(ui, cx, &now);
        self.after(ui, cx, "access", change, &now, account);
        parts::gap(ui);
        let change = self.relay_ui(ui, cx, &now);
        self.after(ui, cx, "relay", change, &now, account);
        self.question(ui, cx, account, &now);
    }

    fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account) {
        if self.pid != account.pid || account.process != Process::Running {
            self.pid = account.pid;
            self.poll.renew();
        }
        let sent = self.change.job.is_some();
        if sent && !self.change.busy() {
            if self.change.error.is_empty() {
                match self.sent.take() {
                    Some(Change::Routes(_)) => self.routes = None,
                    Some(Change::Tags(_)) => self.tags = None,
                    Some(Change::Relay(_)) => self.port = None,
                    _ => {}
                }
            }
            // An answer that is still on its way may be older than the change.
            (self.poll.asked, self.poll.next) = (None, 0.0);
        }
        if account.process == Process::Running {
            self.poll.update(ui, cx, || Call::NodeOptions { id: account.id.clone() }, PAUSE);
        }
    }

    fn busy(&self) -> bool {
        self.change.job.is_some()
    }

    fn send(&mut self, ui: &Ui, cx: &Cx, account: &Account, change: Change) {
        self.change.send(ui, cx, change.call(&account.id));
        self.sent = Some(change);
    }

    /// Below a group: sends its change or asks first, and says what became of
    /// the last one from there.
    fn after(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        place: &'static str,
        change: Option<Change>,
        now: &Now,
        account: &Account,
    ) {
        if let (Some(change), Ok(options)) = (change, now) {
            self.place = place;
            match change.question(options) {
                Some(_) => self.asking = Some(change),
                None => self.send(ui, cx, account, change),
            }
        }
        if self.place == place {
            rows::result(ui, cx, place, self.busy().then_some("settings-saving"), &self.change.error);
        }
    }

    fn traffic_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, now: &Now) -> Option<Change> {
        rows::group(ui, cx, "offers-traffic", self.busy(), |group| {
            let exit = switch(group, exit_words(cx, account, now), now, |options| options.exit_node);
            let current = now.as_ref().map(|options| options.routes.join(", "));
            let words = ("offers-routes", routes_words(cx, now));
            let routes = field(group, cx, words, current, &mut self.routes);
            let connector = switch(group, connector_words(cx, now), now, |options| options.app_connector);
            let change = exit.map(Change::ExitNode).or(routes.map(Change::Routes));
            change.or(connector.map(Change::Connector))
        })
    }

    fn access_ui(&mut self, ui: &mut Ui, cx: &Cx, now: &Now) -> Option<Change> {
        // What does not work on this system can still be turned off.
        let ssh_here = now.as_ref().map_or(has_ssh(Os::THIS), |options| options.can_ssh || options.ssh);
        let posture_here = now.as_ref().map_or(has_posture(Os::THIS), |options| options.can_posture || options.posture);
        rows::group(ui, cx, "offers-access", self.busy(), |group| {
            let mut change = None;
            if ssh_here {
                change = switch(group, ssh_words(cx, now), now, |options| options.ssh).map(Change::Ssh);
            }
            let current = now.as_ref().map(|options| options.tags.join(", "));
            let tags = field(group, cx, ("offers-tags", tags_words(cx, now)), current, &mut self.tags);
            change = change.or(tags.map(Change::Tags));
            if posture_here {
                let words = Words::new(cx, "offers-posture", &["offers-posture-hint"]);
                let posture = switch(group, words, now, |options| options.posture);
                change = change.or(posture.map(Change::Posture));
            }
            change
        })
    }

    fn relay_ui(&mut self, ui: &mut Ui, cx: &Cx, now: &Now) -> Option<Change> {
        rows::group(ui, cx, "offers-relay-title", self.busy(), |group| {
            let on = switch(group, relay_words(cx, now), now, |options| options.relay.is_some());
            // Any free port, as on Android.
            let change = on.map(|on| Change::Relay(if on { "0".into() } else { String::new() }));
            let Some(port) = now.as_ref().ok().and_then(|options| options.relay) else { return change };
            let words = Words::new(cx, "offers-relay-port", &["offers-relay-port-hint"]);
            let port = field(group, cx, ("offers-relay-port", words), Ok(port.to_string()), &mut self.port);
            change.or(port.map(Change::Relay))
        })
    }

    fn question(&mut self, ui: &Ui, cx: &Cx, account: &Account, now: &Now) {
        let Some(change) = self.asking.clone() else { return };
        // What is known may have gone or changed since the click.
        let question = now.as_ref().ok().and_then(|options| change.question(options));
        let Some(Question { texts: [title, text, yes], value }) = question else {
            self.asking = None;
            return;
        };
        let value = if matches!(change, Change::Ssh(_)) { user(cx, &value) } else { value };
        let dialog = page::Question {
            id: &format!("offers {}", account.id),
            title: &cx.t(title),
            yes: &cx.t(yes),
            cancel: &cx.t("settings-cancel"),
            can: !self.busy(),
        };
        let answer = dialog.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            ui.label(cx.i18n.tf("offers-ask-account", &[("name", account.name.as_str().into())]));
            ui.add_space(4.0);
            ui.label(cx.i18n.tf(text, &[("value", value.as_str().into())]));
            if matches!(change, Change::ExitNode(_) | Change::Routes(_) | Change::Connector(_)) {
                ui.add_space(4.0);
                ui.label(cx.t("offers-ask-direct"));
            }
        });
        if answer.is_some() {
            self.asking = None;
        }
        if answer == Some(true) {
            self.send(ui, cx, account, change);
        }
    }
}
