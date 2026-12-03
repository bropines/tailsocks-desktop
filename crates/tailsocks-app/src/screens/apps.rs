//! How other programs use an account's proxy: a check, a browser, ready-made
//! settings, and the system's proxy.

use std::net::SocketAddr;
use std::time::{Duration, Instant};

use eframe::egui::{Button, Id, Label, Ui};
use tailsocks_backend::protocol::WebCheck;
use tailsocks_backend::{Account, Call, Link, Node};

use self::system::problem;
use super::http_proxy;
use super::settings::edit::Action;
use super::snippets::{self, Snippet};
use super::{alerts, nodes, page, tailcat};
use crate::apps::Apps;
use crate::apps::browser::{self, Browser, is_connected};
use crate::apps::system_proxy::{Looked, Problem, Proxy};
use crate::design::layout;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::experimental::{self, Feature};
use crate::i18n::I18n;
use crate::proxy_pick::{Client, Pick, pick};
use crate::ssh::Cli;
use crate::system::Task;
use crate::ui::{Cx, Job, Page};

mod system;

/// How often to look at the system's proxy, which others may change. It is
/// only looked at while it is on, and this page is open.
const LOOK_AGAIN: Duration = Duration::from_secs(30);
/// How long a button says that it has copied something.
const COPIED: Duration = Duration::from_secs(2);

pub struct Screen {
    apps: Apps,
    cli: Option<Cli>,
    /// The chosen device. The account may have no such one.
    node: String,
    check: Check,
    /// `None` until they are found.
    browsers: Option<Vec<Browser>>,
    finding: Option<Task<Vec<Browser>>>,
    opening: Option<Task<Result<(), String>>>,
    not_opened: String,
    /// Which snippet or address was copied last.
    copied: Option<(&'static str, Instant)>,
    system: System,
    /// Turning the HTTP proxy on, from a row that needs it.
    http_on: Action,
    /// A page of its own, which is opened from here.
    pub tailcat: tailcat::Screen,
    /// A link wants that page. Only the next frame knows if it is hidden.
    wants_tailcat: bool,
    /// It is. Then the settings should show its switch.
    pub hidden_tailcat: bool,
}

impl Default for Screen {
    fn default() -> Screen {
        Screen::new(Apps::pretended(), None)
    }
}

#[derive(Default)]
struct Check {
    /// Of the account with this ID.
    account: String,
    job: Option<Job>,
    result: Option<Result<WebCheck, Failure>>,
}

/// The system's proxy. It shows what the system has, never what was clicked.
#[derive(Default)]
struct System {
    found: Option<Result<Option<Looked>, Problem>>,
    looked: Option<Instant>,
    looking: Option<Task<Result<Option<Looked>, Problem>>>,
    changing: Option<Task<Result<(), Problem>>>,
    /// Why the last change failed.
    failed: Option<Problem>,
    /// Asks whether to turn it on for the account with this ID.
    asking: Option<String>,
}

fn waiting(ui: &mut Ui, text: &str) {
    ui.horizontal_wrapped(|ui| {
        ui.spinner();
        ui.label(text);
    });
}

/// The other devices, the ones that are online first. Those that can only
/// connect to us cannot be opened.
fn devices(account: &Account) -> Vec<&Node> {
    let mut all: Vec<_> = account.peers.iter().filter(|n| n.shared != "out").collect();
    all.sort_by_cached_key(|n| (!n.online, n.name.to_lowercase()));
    all
}

/// What the result means. Unknown results of a newer layer are possible.
fn meaning(check: &WebCheck) -> &'static str {
    match check.result.as_str() {
        "answered" => "apps-check-answered",
        "refused" => "apps-check-refused",
        "timeout" => "apps-check-timeout",
        "not_http" => "apps-check-not-http",
        "failed" => "apps-check-unreachable",
        "no_proxy" => "apps-check-no-proxy",
        _ => "apps-check-other",
    }
}

impl Screen {
    pub fn new(apps: Apps, cli: Option<Cli>) -> Screen {
        Screen {
            apps,
            cli,
            node: String::new(),
            check: Check::default(),
            browsers: None,
            finding: None,
            opening: None,
            not_opened: String::new(),
            copied: None,
            system: System::default(),
            http_on: Action::default(),
            tailcat: tailcat::Screen::default(),
            wants_tailcat: false,
            hidden_tailcat: false,
        }
    }

    /// Opens the page of TailCat with the next frame, as a click on its row
    /// does. If it is open, it stays as it is.
    pub fn show_tailcat(&mut self) {
        self.wants_tailcat = !self.tailcat.open;
    }

    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        if self.tailcat.open {
            return self.tailcat.header(ui, cx);
        }
        page::header(ui, cx, "apps-title", true, |_| {});
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        if self.tailcat.open {
            return self.tailcat.ui(ui, cx);
        }
        layout::page(ui, |ui| {
            let accounts = &cx.view.snapshot.accounts;
            let selected = accounts.iter().find(|a| Some(&a.id) == cx.account.as_ref());
            let shown = experimental::shown(ui, cx, Feature::Tailcat, false);
            if std::mem::take(&mut self.wants_tailcat) {
                (self.tailcat.open, self.hidden_tailcat) = (shown, !shown);
                ui.ctx().request_repaint();
            }
            // With room, the system proxy and TailCat go into the columns of
            // the account, so that neither is a lone row across the page.
            let inside = layout::Class::of_ui(ui) >= layout::Class::Wide;
            if let Some(account) = selected {
                self.account_ui(ui, cx, account, (inside, shown));
                if inside {
                    return;
                }
                parts::gap(ui);
            }
            // Also without accounts: it may have to be put back.
            self.system_section(ui, cx, selected);
            if shown {
                parts::gap(ui);
                self.tailcat.row(ui, cx);
            }
        });
    }

    /// The system proxy, with its title.
    fn system_section(&mut self, ui: &mut Ui, cx: &Cx, selected: Option<&Account>) {
        let t = Tokens::new(cx.theme);
        ui.horizontal(|ui| {
            let title = cx.t("apps-system-title");
            parts::title(ui, &t, &title);
            let about = ["apps-system-hint", "apps-system-forget-hint"].map(|id| cx.t(id)).join("\n");
            parts::info(ui, &t, cx.i18n, &title, &about);
        });
        parts::card(ui, &t, |ui| self.system_ui(ui, cx, selected));
    }

    /// What the button that copies it says now.
    fn copy_text(&self, cx: &Cx, what: &str) -> String {
        let copied = self.copied.is_some_and(|(id, at)| id == what && at.elapsed() < COPIED);
        cx.t(if copied { "apps-copied" } else { "apps-copy" })
    }

    fn copy(&mut self, ui: &Ui, what: &'static str, text: String) {
        ui.copy_text(text);
        self.copied = Some((what, Instant::now()));
        ui.ctx().request_repaint_after(COPIED);
    }

    /// Where the proxies are, whether or not they work now.
    fn addresses(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account, ready: bool) {
        let title = cx.i18n.tf("apps-proxies", &[("name", account.name.as_str().into())]);
        let mut copy = None;
        parts::setting_group(ui, t, cx.i18n, &title, |group| {
            for (name, address) in [("SOCKS5", &account.socks_addr), ("HTTP", &account.http_addr)] {
                if name == "HTTP" && address.is_empty() {
                    // Off: no address to copy, and the reason is behind the "i".
                    let (line, info) = (cx.t("apps-http-off"), cx.t("apps-http-off-hint"));
                    group.fact(Row::new(name).icon(Icon::Plug).state(Tone::Info, &line).info(&info));
                    continue;
                }
                let row = Row::new(name).icon(Icon::Plug).line(address);
                if group.button(row, &self.copy_text(cx, name)).clicked() {
                    copy = Some((name, address.clone()));
                }
            }
            if !ready {
                let tone = if cx.view.link == Link::Connected { Tone::Warn } else { Tone::Unknown };
                let (title, line) = (cx.t("apps-connection"), cx.t("apps-connect-first"));
                let row = Row::new(&title).icon(Icon::Power).state(tone, &line);
                group.fact(row.info(&cx.t("apps-not-connected")));
            }
        });
        if let Some((name, address)) = copy {
            self.copy(ui, name, address);
        }
    }

    /// What to use at the left (where the proxies are, a browser), and what to
    /// try at the right (programs, a check). They do not depend on each other.
    /// With `inside`, the system proxy comes at the left, and TailCat, if it
    /// is `shown`, at the right.
    fn account_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, (inside, shown): (bool, bool)) {
        let t = &Tokens::new(cx.theme);
        let ready = cx.view.link == Link::Connected && is_connected(account);
        let all = devices(account);
        let node = all.iter().copied().find(|n| n.id == self.node).or(all.first().copied());
        page::two(
            ui,
            self,
            |me, ui| {
                me.addresses(ui, cx, t, account, ready);
                parts::gap(ui);
                me.browser_ui(ui, cx, account, ready);
                if inside {
                    parts::gap(ui);
                    me.system_section(ui, cx, Some(account));
                }
            },
            |me, ui| {
                me.snippets_ui(ui, cx, account, node);
                parts::gap(ui);
                parts::title(ui, t, &cx.t("apps-check-title"));
                match node {
                    Some(node) => me.device(ui, cx, t, account, (node, all.as_slice())),
                    None => parts::hint(ui, t, &cx.t("apps-no-device")),
                }
                me.check_ui(ui, cx, account, node.filter(|_| ready));
                if inside && shown {
                    parts::gap(ui);
                    me.tailcat.row(ui, cx);
                }
            },
        );
    }

    /// The device that is checked, and that the settings of ssh and curl are
    /// for. The names in the list are only drawn while it is open.
    fn device(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account, (node, all): (&Node, &[&Node])) {
        let (domain, title) = (nodes::domain(account), cx.t("apps-device"));
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            let row = Row::new(&title).icon(Icon::Devices);
            group.custom(row, 220.0, |ui| {
                let name = nodes::short_name(node, domain);
                let list = parts::combo(t, "apps-device", ui.available_width()).selected_text(name);
                let list = list.show_ui(ui, |ui| {
                    for n in all {
                        if ui.selectable_label(n.id == node.id, nodes::short_name(n, domain)).clicked() {
                            self.node.clone_from(&n.id);
                        }
                    }
                });
                list.response.accessible_name(format!("{title}: {name}"));
            });
        });
    }

    /// Without a `node` nothing can be checked now.
    fn check_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, node: Option<&Node>) {
        let (t, check) = (&Tokens::new(cx.theme), &mut self.check);
        if let Some(answer) = check.job.as_ref().and_then(Job::take) {
            check.job = None;
            let read = |value| serde_json::from_value(value).map_err(|e| Failure::from(e.to_string()));
            check.result = Some(answer.map_err(Failure::from).and_then(read));
        }
        let own = check.account == account.id;
        let (tone, line, more) = match &check.result {
            _ if !own => (Tone::Plain, String::new(), String::new()),
            _ if check.job.is_some() => (Tone::Busy, cx.t("apps-check-running"), String::new()),
            Some(Ok(result)) => found(cx.i18n, result),
            Some(Err(why)) => (Tone::Bad, why.reason(cx.i18n), cx.t("apps-check-failed")),
            None => (Tone::Plain, String::new(), String::new()),
        };
        let can = node.filter(|_| check.job.is_none());
        let (title, info) = (cx.t("apps-check-website"), [more, cx.t("apps-check-hint")].join("\n"));
        let clicked = parts::setting_group(ui, t, cx.i18n, "", |group| {
            let row = Row::new(&title).icon(Icon::Diagnostics).state(tone, &line).info(&info);
            group.button_if(can.is_some(), row, &cx.t("apps-check")).clicked()
        });
        if let Some(node) = can.filter(|_| clicked) {
            let call = Call::WebCheck { id: account.id.clone(), node: node.id.clone() };
            *check = Check { account: account.id.clone(), job: Some(cx.call(ui, call)), result: None };
        }
    }

    fn browser_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, ready: bool) {
        let t = &Tokens::new(cx.theme);
        if let Some(result) = self.opening.as_ref().and_then(Task::take) {
            self.opening = None;
            self.not_opened = result.err().unwrap_or_default();
        }
        if let Some(found) = self.finding.as_ref().and_then(Task::take) {
            (self.finding, self.browsers) = (None, Some(found));
        }
        if self.browsers.is_none() && self.finding.is_none() {
            let browsers = self.apps.browsers.clone();
            self.finding = Some(Task::run(ui.ctx(), move || browsers.find()));
        }
        let mut about = vec![cx.t("apps-browser-hint"), cx.t("apps-browser-supported")];
        if cfg!(target_os = "linux") {
            about.push(cx.t("apps-browser-snap"));
        }
        let mut line = String::new();
        if account.options.proxy_auth {
            line = cx.t("apps-browser-asks");
            about.insert(0, cx.t("apps-browser-password"));
        }
        let folder = self.apps.profiles.display().to_string();
        about.push(cx.i18n.tf("apps-browser-profiles", &[("folder", folder.into())]));
        let about = about.join("\n");
        let mut clicked = None;
        let mut turn_on = false;
        parts::setting_group(ui, t, cx.i18n, &cx.t("apps-browser-title"), |group| {
            let (opening, failed) = (cx.t("apps-browser-opening"), cx.t("apps-browser-failed"));
            match &self.browsers {
                None => group.fact(Row::new(&cx.t("apps-browser-finding")).info(&about)),
                Some(found) if found.is_empty() => {
                    group.fact(Row::new(&cx.t("apps-browser-none")).icon(Icon::Unknown).info(&about));
                }
                Some(found) if pick(account, Client::Browser) == Pick::NeedsHttp => {
                    // The reason, and the way out. Nothing is opened without it.
                    let (title, why) = (cx.t("apps-needs-http-button"), cx.t("apps-browser-needs-http"));
                    let row = Row::new(&title).icon(Icon::Plug).state(Tone::Warn, &why).info(&about);
                    let go = group.button_if(!self.http_on.busy(), row, &cx.t("apps-needs-http-button"));
                    turn_on = go.clicked();
                }
                Some(found) => {
                    for found in found {
                        let plan = browser::plan(found, &self.apps.profiles, account);
                        let can = ready && plan.is_some() && self.opening.is_none();
                        let row = Row::new(found.name).icon(Icon::Apps).line(&line).info(&about);
                        if group.button_if(can, row, &cx.t("apps-browser-open")).clicked() {
                            clicked = plan;
                        }
                    }
                }
            }
            if self.opening.is_some() {
                group.fact(Row::new(&opening).state(Tone::Busy, &cx.t("app-working")));
            }
            if !self.not_opened.is_empty() {
                group.fact(Row::new(&failed).state(Tone::Bad, &self.not_opened));
            }
        });
        if turn_on {
            self.http_on.send(ui, cx, http_proxy::call(&account.id, true));
        }
        if !self.http_on.error.is_empty() {
            super::settings::rows::result(ui, cx, "http", None, &self.http_on.error);
        }
        if let Some(plan) = clicked {
            self.not_opened.clear();
            let browsers = self.apps.browsers.clone();
            self.opening = Some(Task::run(ui.ctx(), move || browsers.open(&plan)));
        }
    }

    /// One row for each program. What is copied, and how to use it, is behind
    /// its "i".
    fn snippets_ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account, node: Option<&Node>) {
        let t = &Tokens::new(cx.theme);
        let cli = self.cli.as_ref().filter(|cli| cli.program.is_file());
        let all = snippets::snippets(account, node, cli, cfg!(windows));
        let no_ssh = node.is_some() && !all.iter().any(|s| s.what == "apps-ssh");
        let mut copy = None;
        parts::setting_group(ui, t, cx.i18n, &cx.t("apps-snippets-title"), |group| {
            if no_ssh {
                let (title, line) = (cx.t("apps-ssh"), cx.t("apps-ssh-none"));
                group.fact(Row::new(&title).state(Tone::Info, &line).info(&cx.t("apps-ssh-missing")));
            }
            for Snippet { what, text, notes } in all {
                let notes = notes.iter().map(|note| cx.t(note)).chain([cx.t("apps-snippets-hint")]);
                let info: Vec<String> = notes.chain([text.clone()]).collect();
                let first = text.lines().next().unwrap_or_default();
                let (title, info) = (cx.t(what), info.join("\n"));
                let row = Row::new(&title).line(first).info(&info);
                if group.button(row, &self.copy_text(cx, what)).clicked() {
                    copy = Some((what, text));
                }
            }
        });
        if let Some((what, text)) = copy {
            self.copy(ui, what, text);
        }
    }

    fn system_ui(&mut self, ui: &mut Ui, cx: &Cx, selected: Option<&Account>) {
        let t = &Tokens::new(cx.theme);
        let Some(proxy) = self.apps.system_proxy.clone() else {
            ui.label(cx.t("apps-system-only-default"));
            return;
        };
        let system = &mut self.system;
        system.update(ui.ctx(), &proxy);
        let can_change = system.changing.is_none();
        match proxy.account() {
            Err(why) => problem(ui, cx, &why),
            Ok(None) => {
                if let Some(account) = selected.filter(|a| pick(a, Client::System) == Pick::NeedsHttp) {
                    // Passwords: the system has no SOCKS5 login. The way out is HTTP.
                    page::words(ui, t, Tone::Info, &cx.t("apps-system-needs-http"));
                    if ui.add_enabled(!self.http_on.busy(), Button::new(cx.t("apps-needs-http-button"))).clicked() {
                        self.http_on.send(ui, cx, http_proxy::call(&account.id, true));
                    }
                } else if let Some((account, address)) = selected.and_then(|a| Some((a, system_proxy(a)?))) {
                    let text = cx.i18n.tf("apps-system-turn-on", &[("name", account.name.as_str().into())]);
                    let ready = cx.view.link == Link::Connected && is_connected(account);
                    if ui.add_enabled(can_change && ready, Button::new(text).truncate()).clicked() {
                        (system.asking, system.failed) = (Some(account.id.clone()), None);
                    }
                    if system.asking.as_ref() == Some(&account.id) {
                        system.question(ui, cx, &proxy, account, address, can_change && ready);
                    }
                }
            }
            Ok(Some((id, address))) => {
                let name = account_name(cx, &id);
                if let Some(text) = moved(cx, &id, address) {
                    page::words(ui, t, Tone::Bad, &text);
                }
                let forget = system.state(ui, cx, &name, address.addr());
                ui.horizontal_wrapped(|ui| {
                    let button = |text: &str| Button::new(cx.t(text));
                    if ui.add_enabled(can_change, button("apps-system-restore")).clicked() {
                        let proxy = proxy.clone();
                        system.change(ui.ctx(), move || proxy.restore());
                    }
                    if forget && ui.add_enabled(can_change, button("apps-system-forget")).clicked() {
                        let proxy = proxy.clone();
                        system.change(ui.ctx(), move || proxy.forget());
                    }
                });
            }
        }
        if system.changing.is_some() {
            waiting(ui, &cx.t("apps-system-changing"));
        }
        if let Some(why) = &system.failed {
            ui.label(cx.t("apps-system-not-done"));
            problem(ui, cx, why);
        }
    }

    /// For every page: the system's proxy leads to an account that does not
    /// work now, or that has another port.
    pub fn warning(&self, ui: &mut Ui, cx: &mut Cx) {
        if cx.view.link != Link::Connected {
            return; // nothing is known about the accounts
        }
        let Some((id, address)) = self.apps.system_proxy_for() else { return };
        let works = cx.view.snapshot.accounts.iter().any(|a| a.id == id && is_connected(a));
        let moved = moved(cx, &id, address);
        if works && moved.is_none() {
            return;
        }
        let t = &Tokens::new(cx.theme);
        let args = [("name", account_name(cx, &id).into())];
        let off = (!works).then(|| cx.i18n.tf("apps-system-off-warning", &args));
        let title = cx.i18n.tf(if works { "apps-system-moved-line" } else { "apps-system-off-line" }, &args);
        let line = warning_id();
        let open = ui.data(|data| data.get_temp::<bool>(line)).unwrap_or_default();
        let mut show = false;
        let clicked = alerts::line(ui, t, cx.i18n, (line, Tone::Warn, open), ["", &title, ""], |ui| {
            for text in moved.iter().chain(&off) {
                ui.add(Label::new(text).wrap());
            }
            show = ui.add(parts::button(t, &cx.t("apps-system-show"), false)).clicked();
        });
        if clicked {
            ui.data_mut(|data| data.insert_temp(line, !open));
        }
        ui.add_space(8.0);
        if show {
            *cx.page = Page::Apps;
            *cx.account = Some(id);
        }
    }
}

/// The line of [`Screen::warning`].
fn warning_id() -> Id {
    Id::unique("the system's proxy leads to nothing")
}

/// The result of a check: its tone, one line, and what else there is to say.
/// Addresses are no links.
fn found(i18n: &I18n, result: &WebCheck) -> (Tone, String, String) {
    let tone = match result.result.as_str() {
        "answered" => Tone::Good,
        "refused" => Tone::Info, // the proxy works
        _ => Tone::Warn,
    };
    let args = [("status", result.status.into()), ("result", result.result.as_str().into())];
    let mut more = vec![i18n.tf("apps-check-url", &[("url", result.url.as_str().into())])];
    if !result.redirect.is_empty() {
        more.extend([i18n.t("apps-check-redirect"), result.redirect.clone()]);
    }
    if !result.error.is_empty() {
        more.push(result.error.clone());
    }
    (tone, i18n.tf(meaning(result), &args), more.join("\n"))
}

/// The warning if the system's proxy was turned on with `old`, and the account
/// has another HTTP proxy now. It comes from what is saved and not from a
/// click, so it is also there after a change with the command line or a crash.
fn moved(cx: &Cx, id: &str, old: Proxy) -> Option<String> {
    let account = cx.view.snapshot.accounts.iter().find(|a| a.id == id)?;
    let now = match old {
        Proxy::Http(_) => &account.http_addr,
        Proxy::Socks(_) => &account.socks_addr,
    };
    if now.parse::<SocketAddr>().ok() == Some(old.addr()) {
        return None;
    }
    let args = [
        ("name", account.name.as_str().into()),
        ("old", old.addr().to_string().into()),
        ("new", now.as_str().into()),
        ("button", cx.t("apps-system-restore").into()),
    ];
    Some(cx.i18n.tf("apps-system-moved", &args))
}

/// What the system gets: SOCKS5, or HTTP where the proxies have a password.
/// `None` where there is no address, or HTTP is needed and is off.
fn system_proxy(account: &Account) -> Option<Proxy> {
    match pick(account, Client::System) {
        Pick::Socks(a) => Some(Proxy::Socks(a)),
        Pick::Http(a) => Some(Proxy::Http(a)),
        Pick::NeedsHttp | Pick::NoAddress => None,
    }
}

/// An account that was removed has only its ID.
fn account_name(cx: &Cx, id: &str) -> String {
    cx.view.snapshot.accounts.iter().find(|a| a.id == id).map_or(id, |a| &a.name).to_owned()
}

#[cfg(test)]
mod tests {
    use std::sync::{Arc, Mutex};

    use serde_json::json;
    use tailsocks_backend::{Error, Process};

    use super::super::nodes::testing::{Window, account, node};
    use super::*;
    use crate::apps::browser::{Browsers, Kind, Plan};
    use crate::apps::system_proxy::Now;

    fn test_account() -> Account {
        let peers = vec![node("n1", "phone", "android", 4, false), node("n2", "server", "linux", 5, true)];
        Account { id: "a1".into(), http_addr: "127.0.0.1:1056".into(), peers, ..account(0) }
    }

    /// Clicks in one part, as the whole page is longer than the window.
    fn check(window: &mut Window, screen: &mut Screen) {
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            let node = devices(&account).first().copied().filter(|_| is_connected(&account));
            screen.check_ui(ui, cx, &account, node);
        };
        window.click("Check", &mut draw);
    }

    #[test]
    fn the_check_sends_only_the_chosen_device() {
        let mut window = Window::new(vec![test_account()]);
        let mut screen = Screen::default();
        window.fake.answers.lock().unwrap().push(Ok(json!({
            "url": "http://server.example.ts.net/", "result": "answered", "status": 302, "redirect": "http://other/x",
        })));
        check(&mut window, &mut screen);
        {
            let calls = window.fake.calls.lock().unwrap();
            let [Call::WebCheck { id, node }] = &calls[..] else { panic!("{} calls", calls.len()) };
            assert_eq!((id.as_str(), node.as_str()), ("a1", "n2"), "the one that is online comes first");
        }
        assert!(window.shows("302") && !window.shows("http://other/x"), "{:?}", window.texts());
        let result: WebCheck = serde_json::from_value(json!({
            "url": "http://server.example.ts.net/", "result": "answered", "status": 302, "redirect": "http://other/x",
        }))
        .unwrap();
        let (tone, _, more) = found(&I18n::new(Some("en")), &result);
        assert!(tone == Tone::Good && more.contains("http://server.example.ts.net/"), "{more}");
        assert!(more.contains("has not opened") && more.contains("http://other/x"), "{more}");
        let refused = Error {
            reason_code: String::new(),
            code: "wrong_state".into(),
            message: "the account is not connected".into(),
        };
        window.fake.answers.lock().unwrap().push(Err(refused));
        check(&mut window, &mut screen);
        assert!(window.shows("the account is not connected") && !window.shows("http://other/x"));

        // Without a connection it would go around the tailnet.
        window.change(|a| a.state = "Stopped".into());
        check(&mut window, &mut screen);
        assert_eq!(window.fake.calls.lock().unwrap().len(), 2);
    }

    /// A link must not be a way around the switch.
    #[test]
    fn a_link_opens_tailcat_or_shows_its_switch() {
        use crate::experimental::{Switches, publish};
        for on in [false, true] {
            let mut window = Window::new(vec![test_account()]);
            let tailcat = tailsocks_backend::protocol::Tailcat::default();
            {
                let mut view = window.fake.view.lock().unwrap();
                Arc::make_mut(&mut view.snapshot).tailcat = Some(tailcat);
            }
            let mut screens = crate::screens::Screens::default();
            let mut switches = Switches::default();
            switches.set(Feature::Tailcat, on);
            let mut page = crate::ui::Page::Home;
            assert!(crate::links::lead(crate::links::Target::Tailcat, &mut page, &mut screens));
            assert!(page == crate::ui::Page::Apps && !screens.apps.tailcat.open, "only a frame knows if it is hidden");
            window.frame(vec![], &mut |ui, cx| {
                publish(ui.ctx(), switches, false);
                screens.apps.ui(ui, cx);
            });
            screens.after_apps(&mut page);
            assert_eq!(screens.apps.tailcat.open, on);
            let found = (page, screens.settings.open_part());
            let wanted = if on { (crate::ui::Page::Apps, "") } else { (crate::ui::Page::Settings, "exp-title") };
            assert_eq!(found, wanted);
        }
    }

    #[test]
    fn every_result_has_a_text() {
        let mean = |result: &str| meaning(&WebCheck { result: result.into(), ..WebCheck::default() });
        let known = ["answered", "refused", "timeout", "not_http", "failed", "no_proxy"].map(mean);
        assert!(known.iter().all(|text| *text != "apps-check-other"));
        assert_eq!(mean("something new"), "apps-check-other");
    }

    #[test]
    fn devices_that_cannot_be_opened_are_not_offered() {
        let mut a = test_account();
        a.peers.push(Node { shared: "out".into(), ..node("n3", "a", "linux", 6, true) });
        a.peers.push(Node { shared: "in".into(), ..node("n4", "B", "linux", 7, true) });
        assert_eq!(devices(&a).iter().map(|n| n.id.as_str()).collect::<Vec<_>>(), ["n4", "n2", "n1"]);
    }

    #[derive(Default)]
    struct Fake {
        opened: Mutex<Vec<Plan>>,
        none: bool,
    }

    impl Browsers for Arc<Fake> {
        fn find(&self) -> Vec<Browser> {
            let chrome = Browser { name: "Google Chrome", kind: Kind::Chromium, program: "/chrome".into() };
            if self.none { vec![] } else { vec![chrome] }
        }

        fn open(&self, plan: &Plan) -> Result<(), String> {
            let plan = Plan { profile: plan.profile.clone(), user_js: None, program: "".into(), args: vec![] };
            self.opened.lock().unwrap().push(plan);
            Err("no display".into())
        }
    }

    /// Until `done`, which another thread may take a while for.
    fn until(window: &mut Window, draw: super::super::nodes::testing::Draw, done: impl Fn(&Window) -> bool) {
        let limit = Instant::now() + Duration::from_secs(10);
        loop {
            window.settle(draw);
            if done(window) {
                return;
            }
            assert!(Instant::now() < limit, "it never came: {:?}", window.texts());
            std::thread::sleep(Duration::from_millis(5));
        }
    }

    #[test]
    fn the_browser_opens_only_while_connected_and_after_a_click() {
        let fake = Arc::new(Fake::default());
        let mut window = Window::new(vec![test_account()]);
        let apps = Apps { browsers: Arc::new(fake.clone()), ..Apps::pretended() };
        let mut screen = Screen::new(apps, None);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            screen.browser_ui(ui, cx, &account, is_connected(&account));
        };
        until(&mut window, &mut draw, |w| w.shows("Google Chrome"));
        assert!(!window.shows("asks for the password"));
        window.change(|a| a.state = "NeedsLogin".into());
        window.click("Open", &mut draw);
        assert!(fake.opened.lock().unwrap().is_empty());

        window.change(|a| {
            a.state = "Running".into();
            a.options.proxy_auth = true;
        });
        window.settle(&mut draw);
        assert!(window.shows("asks for the password"));
        window.click_named("More about “Google Chrome”", &mut draw);
        assert!(window.shows("will ask for the user name and the password"));
        window.click_named("More about “Google Chrome”", &mut draw);
        window.click("Open", &mut draw);
        until(&mut window, &mut draw, |w| w.shows("no display"));
        let opened = fake.opened.lock().unwrap();
        assert_eq!(opened.len(), 1);
        assert!(opened[0].profile.ends_with("a1-google-chrome"));
    }

    #[test]
    fn says_if_there_is_no_browser() {
        let apps = Apps { browsers: Arc::new(Arc::new(Fake { none: true, ..Fake::default() })), ..Apps::pretended() };
        let mut screen = Screen::new(apps, None);
        let mut window = Window::new(vec![test_account()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.browser_ui(ui, cx, &test_account(), true);
        until(&mut window, &mut draw, |w| w.shows("No browser that this works with was found"));
    }

    /// With a password the system has no SOCKS5 login: HTTP is used if it is
    /// on, and with it off the reason is shown and nothing is turned on.
    #[test]
    fn a_password_gives_the_system_http_or_a_reason() {
        let mut window = Window::new(vec![test_account()]);
        let mut screen = Screen::default();
        let proxy = screen.apps.system_proxy.clone().unwrap();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().cloned();
            screen.system_ui(ui, cx, account.as_ref());
        };
        window.change(|a| {
            a.options.proxy_auth = true;
            a.options.http_off = true;
            a.http_addr.clear();
        });
        window.settle(&mut draw);
        assert!(window.shows(&window.i18n.t("apps-system-needs-http")), "{:?}", window.texts());
        assert!(!window.shows("Turn on for “Personal”…") && proxy.account() == Ok(None));
        window.change(|a| {
            a.options.http_off = false;
            a.http_addr = "127.0.0.1:1056".into();
        });
        window.click("Turn on for “Personal”…", &mut draw);
        assert!(window.shows("127.0.0.1:1056") && !window.shows(&window.i18n.t("apps-system-socks-note")));
    }

    #[test]
    fn the_system_proxy_needs_two_clicks_and_goes_back_with_one() {
        let mut window = Window::new(vec![test_account()]);
        let mut screen = Screen::default();
        let proxy = screen.apps.system_proxy.clone().unwrap();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().cloned();
            screen.system_ui(ui, cx, account.as_ref());
        };
        let on = "Turn on for “Personal”…";
        window.change(|a| a.process = Process::Stopped);
        window.click(on, &mut draw);
        assert!(!window.shows("Turn on the system proxy for"), "not for an account that does not work");
        window.change(|a| a.process = Process::Running);

        window.click(on, &mut draw);
        assert!(window.shows("Turn on the system proxy for “Personal”?") && window.shows("127.0.0.1:1055"));
        assert!(window.shows(&window.i18n.t("apps-system-socks-note")), "SOCKS5 is what it gets");
        window.click("Cancel", &mut draw);
        assert!(!window.shows("Turn on the system proxy for"));
        assert_eq!(proxy.account(), Ok(None), "nothing has changed");

        window.click(on, &mut draw);
        window.click("Turn on", &mut draw);
        until(&mut window, &mut draw, |w| w.shows("The system proxy is on for “Personal”: 127.0.0.1:1055"));
        assert_eq!(proxy.account(), Ok(Some(("a1".into(), Proxy::Socks("127.0.0.1:1055".parse().unwrap())))));
        assert!(!window.shows("Keep what is there"));
        window.click("Put the old settings back", &mut draw);
        until(&mut window, &mut draw, |w| w.shows(on));
        assert_eq!(proxy.account(), Ok(None));
    }

    #[test]
    fn warns_while_the_system_uses_an_account_that_does_not_work() {
        let mut window = Window::new(vec![test_account()]);
        let screen = Screen::default();
        let proxy = screen.apps.system_proxy.clone().unwrap();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.warning(ui, cx);
        let text = "this account is not connected";
        window.change(|a| a.state = "Stopped".into());
        window.settle(&mut draw);
        assert!(!window.shows(text), "it is off");

        proxy.turn_on("a1", Proxy::Http("127.0.0.1:1056".parse().unwrap())).unwrap();
        window.settle(&mut draw);
        assert!(window.shows("System proxy: “Personal” is not connected") && !window.shows(text));
        window.click_id(warning_id(), &mut draw);
        assert!(window.shows(text) && window.shows("no internet or connect directly"));
        window.click("Open the proxy settings", &mut draw);
        assert_eq!((window.page, window.account.as_deref()), (Page::Apps, Some("a1")));
        window.change(|a| a.state = "Running".into());
        window.settle(&mut draw);
        assert!(!window.shows(text));
        window.change(|a| a.id = "another".into());
        window.settle(&mut draw);
        assert!(window.shows(text) && window.shows("a1"), "the account was removed");
        window.fake.view.lock().unwrap().link = Link::Connecting;
        window.settle(&mut draw);
        assert!(!window.shows(text), "nothing is known");
    }

    /// Until the user puts the old settings back, also while it is connected.
    #[test]
    fn warns_while_the_system_uses_an_old_port() {
        let mut window = Window::new(vec![test_account()]);
        let screen = Screen::default();
        let proxy = screen.apps.system_proxy.clone().unwrap();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.warning(ui, cx);
        proxy.turn_on("a1", Proxy::Http("127.0.0.1:1056".parse().unwrap())).unwrap();
        window.settle(&mut draw);
        assert!(!window.shows("127.0.0.1:1056"), "CONTROL: the same port");

        window.change(|a| a.http_addr = "127.0.0.1:8080".into());
        window.settle(&mut draw);
        assert!(window.shows("System proxy: “Personal” has another port"));
        window.click_id(warning_id(), &mut draw);
        assert!(window.shows("127.0.0.1:1056") && window.shows("127.0.0.1:8080"));
        assert!(!window.shows("this account is not connected"), "it is connected");
        assert_eq!(
            proxy.account(),
            Ok(Some(("a1".into(), Proxy::Http("127.0.0.1:1056".parse().unwrap())))),
            "nothing changes"
        );
        window.change(|a| a.process = Process::Stopped);
        window.settle(&mut draw);
        assert!(window.shows("127.0.0.1:8080") && window.shows("this account is not connected"));
        window.click("Open the proxy settings", &mut draw);
        assert_eq!(window.page, Page::Apps);

        proxy.restore().unwrap();
        window.settle(&mut draw);
        assert!(!window.shows("127.0.0.1:8080"));
    }

    #[test]
    fn shows_every_state_and_problem_of_the_system_proxy() {
        let mut window = Window::new(vec![test_account()]);
        let group = |name: &str, now, text: &str| (name.to_owned(), now, text.to_owned());
        let mut state = |groups| {
            let system = System { found: Some(Ok(Some(Looked { groups }))), ..System::default() };
            let mut forget = false;
            let address = "127.0.0.1:1056".parse().unwrap();
            window.settle(&mut |ui, cx| forget = system.state(ui, cx, "Personal", address));
            (window.texts().join(" | "), forget)
        };
        let (text, forget) = state(vec![group("", Now::Old, "")]);
        assert!(text.contains("already as they were") && !forget, "{text}");
        let (text, forget) = state(vec![group("", Now::Partly, "")]);
        assert!(text.contains("only partly on") && !forget, "{text}");
        let (text, forget) = state(vec![group("Wi-Fi", Now::Ours, ""), group("LAN", Now::Changed, "web: on x 1")]);
        assert!(text.contains("only partly on") && text.contains("LAN") && text.contains("web: on x 1"), "{text}");
        assert!(text.contains("Somebody else has changed") && !text.contains("Wi-Fi") && forget, "{text}");
        let (text, forget) = state(vec![group("LAN", Now::Missing, "")]);
        assert!(text.contains("is not there now") && !text.contains("is on for") && forget, "{text}");

        let half = Problem::LeftHalf(Box::new(Problem::Failed("no permission".into())));
        window.settle(&mut |ui, cx| problem(ui, cx, &half));
        assert!(window.shows("no permission") && window.shows("They are saved"));
        window.settle(&mut |ui, cx| problem(ui, cx, &Problem::Password("LAN".into())));
        assert!(window.shows("(LAN)") && window.shows("changed nothing"));
    }

    #[test]
    fn another_data_folder_has_no_system_proxy() {
        let mut screen = Screen::new(Apps { system_proxy: None, ..Apps::pretended() }, None);
        let mut window = Window::new(vec![test_account()]);
        window.settle(&mut |ui, cx| screen.system_ui(ui, cx, Some(&test_account())));
        assert!(window.shows("only works with the default data folder") && !window.shows("Turn on for"));
    }

    #[test]
    fn the_whole_page_fits() {
        for accounts in [vec![], vec![test_account()], vec![test_account(), Account { id: "a2".into(), ..account(0) }]]
        {
            let mut screen = Screen::default();
            let mut window = Window::new(accounts);
            window.settle(&mut |ui, cx| {
                screen.ui(ui, cx);
                assert!(ui.min_rect().width() <= 370.0, "{}", ui.min_rect().width());
            });
            window.settle(&mut |ui, cx| screen.header(ui, cx));
            assert!(window.shows("Apps"));
        }
    }

    /// With a password, a very long name of a device, and without the account
    /// being connected.
    #[test]
    fn there_are_no_long_texts() {
        let long = Node { name: "very-long-name-".repeat(9), ..node("n9", "x", "linux", 9, true) };
        let mut a = Account { name: "A very long name ".repeat(5), state: "Stopped".into(), ..test_account() };
        a.peers.push(long);
        a.options.proxy_auth = true;
        for a in [a, Account { peers: vec![], ..test_account() }] {
            let off = a.state != "Running";
            for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
                let mut screen = Screen::default();
                let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
                for text in ["apps-copy", "apps-env-sh", "apps-check", "apps-system-title"] {
                    let text = window.i18n.t(text);
                    assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
                }
                assert_eq!(seen.contains(&window.i18n.t("apps-connect-first")), off, "{at}");
            }
        }
    }

    #[test]
    fn a_program_is_copied_with_one_click_and_explained_behind_its_i() {
        let mut window = Window::new(vec![test_account()]);
        let mut screen = Screen::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            screen.snippets_ui(ui, cx, &account, None);
        };
        window.settle(&mut draw);
        assert!(!window.shows("They only work in this terminal window"));
        let title = window.i18n.t("apps-env-sh");
        window.click_named(&format!("More about “{title}”"), &mut draw);
        assert!(window.shows("They only work in this terminal window") && window.shows("do not have the proxy"));
        window.click_named(&format!("More about “{title}”"), &mut draw);
        window.click_named(&format!("Copy: {title}"), &mut draw);
        let copied = window.copied.as_deref().unwrap_or_default();
        assert!(copied.contains("127.0.0.1:1056") && copied.lines().count() >= 3, "{copied}");
    }

    #[test]
    fn the_addresses_can_be_copied_also_while_not_connected() {
        let mut window = Window::new(vec![Account { process: Process::Stopped, ..test_account() }]);
        let mut screen = Screen::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let account = cx.account().unwrap().clone();
            screen.addresses(ui, cx, &Tokens::new(cx.theme), &account, false);
        };
        window.settle(&mut draw);
        assert!(window.shows("127.0.0.1:1055") && window.shows("127.0.0.1:1056"));
        assert_eq!(window.copied, None);
        window.click("Copy", &mut draw);
        assert_eq!(window.copied.as_deref(), Some("127.0.0.1:1055"), "the first one");
        assert!(window.shows("Copied"));
    }
}
