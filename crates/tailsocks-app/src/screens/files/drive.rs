//! The folders that other devices share (Taildrive), and what was downloaded
//! from them.
//!
//! A folder is asked for when it is shown, one page at a time, and never again
//! by itself. Each page takes the place of the last one, so a huge folder
//! needs no more memory than a small one.

use std::path::Path;

use eframe::egui::{Align, Label, RichText, Ui};
use serde_json::Value;
use tailsocks_backend::protocol::{DriveAfter, DriveDownload, DriveDownloadItem, DriveEntry, DriveList, DriveProxy};
use tailsocks_backend::{Account, Call, Error, Link};

use super::super::admin::goal;
use super::super::nodes;
use super::super::settings::edit::Actions;
use super::{ago, failures, size};
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::errors::Failure;
use crate::experimental::{self, Feature};
use crate::i18n::I18n;
use crate::system::{Show, System, Task};
use crate::ui::{Cx, Job};

mod browser;
mod disk;
mod downloads;
mod loads;
mod manager;
mod proxy;
mod typed;
mod whole;

/// The page of a folder that is shown.
#[derive(Clone, Debug, Default, PartialEq)]
struct Place {
    account: String,
    /// This device. With another login it is another one, and so is the network.
    node: String,
    path: Vec<String>,
    /// The last entry of the page before.
    after: Option<DriveAfter>,
}

enum Answer {
    Asked(Job),
    Came(DriveList),
    Failed(Failure),
}

#[derive(Clone, Copy, Debug, Default, PartialEq)]
enum Tab {
    #[default]
    Folders,
    Downloads,
    Uploads,
    Proxy,
}

/// What was clicked.
#[derive(Debug, PartialEq)]
enum Click {
    Again,
    Open(Vec<String>),
    /// The template of the policy in the admin console.
    Policy,
    Page(Option<DriveAfter>),
    Download(Vec<String>),
    /// All with their paths.
    DownloadChosen {
        files: Vec<Vec<String>>,
        folders: Vec<Vec<String>>,
    },
}

#[derive(Default)]
pub struct Screen {
    system: System,
    open: bool,
    tab: Tab,
    place: Place,
    /// About `place`. `None` was not asked for yet.
    answer: Option<Answer>,
    /// The user went to another page, which begins at its top.
    moved: bool,
    loads: loads::Loads,
    browser: browser::Browser,
    showing: Option<Task<Result<(), String>>>,
    /// Everything that is asked of the layer but the list.
    calls: Actions,
    /// Of what is about no account, such as to show a file.
    error: Failure,
    whole: Option<whole::Whole>,
    proxy: proxy::Forms,
    pub disks: std::sync::Arc<crate::disk::Disks>,
    /// The account whose proxy is open, until the user leaves its page.
    proxy_of: Option<String>,
    typed: typed::Typed,
    /// The name of an account whose network needs the template for Taildrive.
    pub policy: Option<String>,
}

fn read(result: Result<Value, Error>) -> Answer {
    let list = result.map_err(Failure::from);
    match list.and_then(|value| serde_json::from_value(value).map_err(|e| e.to_string().into())) {
        Ok(list) => Answer::Came(list),
        Err(why) => Answer::Failed(why),
    }
}

/// The last download of a file that is still in the list.
fn last<'a>(downloads: &'a [DriveDownload], path: &[String]) -> Option<&'a DriveDownload> {
    downloads.iter().rev().find(|download| download.path == path)
}

fn inside(path: &[String], name: &str) -> Vec<String> {
    path.iter().map(String::as_str).chain([name]).map(str::to_owned).collect()
}

/// What is known about an entry, in one line. Devices and shares always say
/// that they have just changed, which says nothing.
fn details(i18n: &I18n, entry: &DriveEntry, path: &[String], downloads: &[DriveDownload], now: i64) -> String {
    let mut all = Vec::new();
    if !entry.folder {
        let download = last(downloads, &inside(path, &entry.name));
        all.extend(download.map(|download| i18n.t(downloads::state(download.state))));
        all.extend((entry.size >= 0).then(|| size(i18n, entry.size)));
    }
    if entry.modified > 0 && path.len() >= 2 {
        all.push(ago(i18n, now - entry.modified));
    }
    all.join(" · ")
}

/// Why it is not known what is in a folder, and what to do: a title, and a
/// line that may be empty.
fn problem(i18n: &I18n, code: &str) -> (String, String) {
    let (title, help) = (format!("drive-problem-{code}"), format!("drive-help-{code}"));
    let title = if i18n.has(&title) { i18n.t(&title) } else { i18n.t("drive-problem-other") };
    (title, if i18n.has(&help) { i18n.t(&help) } else { String::new() })
}

impl Screen {
    pub fn is_open(&self) -> bool {
        self.open
    }

    pub fn open(&mut self) {
        self.open = true;
    }

    /// Downloads go on, and an error stays until it was seen.
    pub fn close(&mut self) {
        (self.open, self.place, self.answer) = (false, Place::default(), None);
        (self.whole, self.proxy_of) = (None, None);
    }

    /// Files dropped on the window go into the open share, not to Taildrop.
    pub fn takes_drops(&self) -> bool {
        let listed = matches!(&self.answer, Some(Answer::Came(list)) if list.problem.is_empty());
        self.open && self.tab == Tab::Folders && self.place.path.len() >= 2 && listed
    }

    /// See [`Screen::takes_drops`]. They are uploaded in the next frame.
    pub fn drop_files(&mut self, files: Vec<String>) {
        self.browser.drop(self.place.path.clone(), files);
    }

    /// The row that opens the page.
    pub fn link(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens) {
        let (title, line) = (cx.t("drive-title"), cx.t("drive-line"));
        parts::setting_group(ui, t, cx.i18n, "", |group| {
            self.open |= group.link(Row::new(&title).icon(Icon::Devices).line(&line)).clicked();
        });
        parts::gap(ui);
    }

    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let (t, i18n) = (Tokens::new(cx.theme), cx.i18n);
        if parts::sub_header(ui, &t, i18n, &i18n.t("drive-title"), |ui| nodes::picker(ui, cx)) {
            self.close();
            ui.ctx().request_repaint();
        }
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let (t, view) = (Tokens::new(cx.theme), cx.view);
        self.poll(ui, cx);
        let account = view.snapshot.accounts.iter().find(|a| Some(&a.id) == cx.account.as_ref());
        let of_account = account.map(|account| &mut self.calls.of(&account.id).error);
        let of_settings = account.map(|account| &mut self.loads.settings.of(&account.id).error);
        if failures(ui, cx, &t, [Some(&mut self.error), of_account, of_settings]) {
            parts::gap(ui);
        }
        if let Some(account) = account {
            self.loads.problems(ui, cx, &t, (&self.system, account));
        }
        let Some(drive) = account.and_then(|account| account.drive.as_ref()) else {
            parts::empty_state(ui, &t, Icon::Info, &cx.t("drive-none-here"), "", None);
            return;
        };
        let titles =
            ["drive-tab-folders", "drive-tab-downloads", "dbrowse-tab-uploads", "drive-tab-proxy"].map(|id| cx.t(id));
        let mut all = vec![
            parts::Tab { page: Tab::Folders, title: &titles[0], count: None },
            parts::Tab { page: Tab::Downloads, title: &titles[1], count: Some(drive.downloads.len()) },
            parts::Tab { page: Tab::Uploads, title: &titles[2], count: Some(drive.uploads.len()) },
        ];
        let proxy = account.and_then(|account| Some((account, account.drive_proxy.as_ref()?)));
        // An open page stays, but only that of its account.
        let shows = |id: &String| {
            let open = self.tab == Tab::Proxy && self.proxy_of.as_ref() == Some(id);
            experimental::shown(ui, cx, Feature::WebDav, open || self.proxy.holds(ui.ctx(), id))
        };
        let hidden = proxy.is_some_and(|(account, _)| !shows(&account.id));
        let proxy = proxy.filter(|_| !hidden);
        if hidden && self.tab == Tab::Proxy {
            self.tab = Tab::Folders;
        }
        if proxy.is_some() {
            all.push(parts::Tab { page: Tab::Proxy, title: &titles[3], count: None });
        }
        self.tab = parts::tabs(ui, &t, "drive", self.tab, &all).unwrap_or(self.tab);
        self.proxy_of = proxy.filter(|_| self.tab == Tab::Proxy).map(|(account, _)| account.id.clone());
        if let (Tab::Proxy, Some((account, proxy))) = (self.tab, proxy) {
            return self.proxy.of(cx, account).ui(ui, cx, (&self.system, &self.disks), account, proxy);
        }
        if let Some(account) = account
            && self.browser.uploads.tick(ui, cx, account, &self.place.path)
            && self.place.account == account.id
        {
            self.answer = None; // something has come into the open folder
        }
        match (self.tab, account) {
            (Tab::Downloads, Some(account)) => {
                self.loads.at_once(ui, cx, &t, account);
                self.downloads(ui, cx, &t, account, &drive.downloads);
            }
            (Tab::Uploads, Some(account)) => {
                self.browser.uploads.notices(ui, cx, &t);
                if let Some(folder) = self.browser.uploads.list(ui, cx, &t, account) {
                    self.tab = Tab::Folders;
                    (self.place.path, self.place.after) = (folder, None);
                    (self.answer, self.moved) = (None, true);
                }
            }
            _ => self.folders(ui, cx, &t, &drive.downloads, proxy.map(|(_, proxy)| proxy)),
        }
        if let Some(account) = account {
            self.whole_folder(ui, cx, &t, account);
        }
    }

    /// Takes the answers that have come.
    fn poll(&mut self, ui: &Ui, cx: &Cx) {
        let answer = match &self.answer {
            Some(Answer::Asked(job)) => job.take(),
            _ => None,
        };
        if let Some(result) = answer {
            self.answer = Some(read(result));
        }
        self.calls.update(cx);
        if let Some(result) = self.showing.as_ref().and_then(Task::take) {
            self.showing = None;
            self.error = result.err().unwrap_or_default().into();
        }
        if let Some(error) = self.loads.poll(ui, cx, &mut self.calls) {
            self.error = error;
        }
    }

    fn call(&mut self, ui: &Ui, cx: &Cx, account: &str, call: Call) {
        self.error.clear();
        self.loads.sending(cx, account, &call);
        self.calls.of(account).send(ui, cx, call);
    }

    fn show(&mut self, ui: &Ui, cx: &Cx, path: &str) {
        self.show_with(ui, cx, Show::InFolder, path);
    }

    fn show_with(&mut self, ui: &Ui, cx: &Cx, what: Show, path: &str) {
        let found = Path::new(path);
        self.error.clear();
        if found.exists() {
            self.showing = Some((self.system.show)(ui.ctx(), what, found));
        } else {
            self.error = cx.i18n.tf("files-moved", &[("path", path.into())]).into();
        }
    }

    fn folders(
        &mut self,
        ui: &mut Ui,
        cx: &mut Cx,
        t: &Tokens,
        downloads: &[DriveDownload],
        proxy: Option<&DriveProxy>,
    ) {
        let Some(account) = nodes::ready(ui, cx) else {
            (self.place, self.answer) = (Place::default(), None); // the next network may be another one
            return;
        };
        let node = account.node.as_ref().map_or("", |node| node.id.as_str());
        if self.place.account != account.id || self.place.node != node {
            self.answer = None;
            self.typed.forget();
            self.place = Place { account: account.id.clone(), node: node.to_owned(), ..Place::default() };
        }
        let connected = cx.view.link == Link::Connected;
        if self.answer.is_none() && connected {
            let Place { path, after, .. } = self.place.clone();
            self.answer = Some(Answer::Asked(cx.call(ui, Call::DriveList { id: account.id.clone(), path, after })));
        }
        let mut click = self.browser.tick(ui, cx, t, account, &self.place);
        if let Some(proxy) = proxy
            && self.proxy.of(cx, account).strip(ui, cx, (&self.system, &self.disks), account, proxy)
        {
            self.tab = Tab::Proxy;
        }
        self.destination(ui, cx, t, account);
        parts::gap(ui);
        if std::mem::take(&mut self.moved) {
            ui.scroll_to_cursor(Some(Align::TOP));
        }
        click = click.or(self.browser.way(ui, cx, t, account, &self.place.path));
        click = click.or(self.typed.ui(ui, cx, t, &self.place.path, connected).map(Click::Open));
        let can = connected && !self.calls.of(&account.id).busy();
        if matches!(&self.answer, Some(Answer::Came(list)) if list.problem.is_empty()) {
            self.browser.tools(ui, cx, t, (&self.system, account), &self.place, can);
        }
        self.browser.notices(ui, cx, t);
        let place = &self.place;
        let clicked = match &self.answer {
            None => {
                parts::empty_state(ui, t, Icon::Unknown, &cx.t("drive-unknown"), "", None);
                None
            }
            Some(Answer::Asked(_)) => {
                parts::waiting(ui, &cx.t("drive-asking"));
                None
            }
            Some(Answer::Failed(why)) => parts::card(ui, t, |ui| {
                why.show(ui, cx);
                ui.add_enabled(connected, parts::button(t, &cx.t("files-retry"), false))
                    .clicked()
                    .then_some(Click::Again)
            }),
            Some(Answer::Came(list)) if !list.problem.is_empty() => {
                let (title, help) = problem(cx.i18n, &list.problem);
                let rules = matches!(list.problem.as_str(), "not_allowed" | "denied");
                explain(ui, cx, t, account, &Says { title, help, reason: &list.reason, rules })
            }
            Some(Answer::Came(list)) if list.entries.is_empty() && place.after.is_none() => {
                let (title, help) = match place.path.len() {
                    0 => ("drive-no-devices", "drive-no-devices-help"),
                    1 => ("drive-no-shares", "drive-no-shares-help"),
                    _ => ("drive-empty", ""),
                };
                let help = if help.is_empty() { String::new() } else { cx.t(help) };
                let says = Says { title: cx.t(title), help, reason: "", rules: place.path.len() < 2 };
                let clicked = explain(ui, cx, t, account, &says);
                skipped(ui, cx, t, list);
                clicked
            }
            Some(Answer::Came(list)) => {
                let many = account.drive.as_ref().is_some_and(loads::can_choose);
                let can = browser::Can { now: can, many };
                self.browser.entries(ui, cx, t, account, place, list, downloads, can)
            }
        };
        click = click.or(clicked);
        match click {
            None => {}
            Some(Click::Again) => self.answer = None,
            Some(Click::Policy) => self.policy = Some(account.name.clone()),
            Some(Click::Open(path)) => {
                (self.place.path, self.place.after) = (path, None);
                (self.answer, self.moved) = (None, true);
            }
            Some(Click::Page(after)) => {
                self.place.after = after;
                (self.answer, self.moved) = (None, true);
            }
            Some(Click::Download(path)) => {
                let (id, folder) = (account.id.clone(), self.loads.folder(account));
                self.call(ui, cx, &account.id, Call::DriveDownload { id, path, folder, tree: None });
            }
            Some(Click::DownloadChosen { files, folders }) if folders.is_empty() => {
                let (id, folder) = (account.id.clone(), self.loads.folder(account));
                let items = files.into_iter().map(|path| DriveDownloadItem { path, tree: None }).collect();
                self.browser.select.clear();
                self.call(ui, cx, &account.id, Call::DriveDownloadAll { id, folder, items });
            }
            Some(Click::DownloadChosen { files, folders }) => self.count_chosen(ui, account, files, folders),
        }
        if self.answer.is_none() && connected {
            ui.ctx().request_repaint(); // it is asked for in the next frame
        }
    }

    /// Where the next download is saved.
    fn destination(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account) {
        let can = cx.view.link == Link::Connected && !self.calls.of(&account.id).busy();
        let (in_share, mut whole) = (self.place.path.len() >= 2, false);
        self.loads.destination(ui, cx, t, (&self.system, account), |group| {
            if in_share {
                let (title, info) = (cx.t("drive-whole"), cx.t("drive-whole-info"));
                let row = Row::new(&title).icon(Icon::File).info(&info);
                whole = group.button_if(can, row, &cx.t("drive-whole-count")).clicked();
            }
        });
        if whole {
            self.count(ui, cx, account, self.place.path.clone(), self.loads.folder(account));
        }
    }
}

/// One row, whose text may come from another device.
fn small(ui: &mut Ui, t: &Tokens, text: &str) {
    if !text.is_empty() {
        ui.add(Label::new(RichText::new(text).color(t.weak).small()).truncate());
    }
}

struct Says<'a> {
    title: String,
    help: String,
    /// In the layer's words.
    reason: &'a str,
    /// It may be because of the network's rules.
    rules: bool,
}

/// Why there is nothing to show, and what to do about it.
fn explain(ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account, says: &Says) -> Option<Click> {
    let tone = if says.reason.is_empty() { Tone::Info } else { Tone::Warn };
    let connected = cx.view.link == Link::Connected;
    // Others have no Taildrive, so no template can help there.
    let template = says.rules && goal::is_tailscale(&account.control_url);
    let console = template && experimental::shown(ui, cx, Feature::Admin, false);
    parts::notice(ui, t, tone, &says.title, |ui| {
        if !says.help.is_empty() {
            ui.add(Label::new(&says.help).wrap());
        }
        if says.rules && !account.control_url.is_empty() {
            ui.add(Label::new(cx.t("drive-own-server")).wrap());
        }
        small(ui, t, says.reason);
        let buttons = |ui: &mut Ui| {
            let again = ui.add_enabled(connected, parts::button(t, &cx.t("files-retry"), false)).clicked();
            let policy = console && ui.add(parts::button(t, &cx.t("xfer-policy"), false)).clicked();
            if says.rules {
                let more = ["drive-rules-info", if template { "xfer-policy-info" } else { "xfer-policy-server" }];
                parts::info(ui, t, cx.i18n, &says.title, &more.map(|id| cx.t(id)).join("\n"));
            }
            again.then_some(Click::Again).or(policy.then_some(Click::Policy))
        };
        if template && !console {
            let args = [("switch", cx.t("exp-admin").into()), ("category", cx.t("exp-title").into())];
            ui.add(Label::new(cx.i18n.tf("xfer-policy-hidden", &args)).wrap());
        }
        ui.horizontal_wrapped(buttons).inner
    })
}

fn skipped(ui: &mut Ui, cx: &Cx, t: &Tokens, list: &DriveList) {
    if list.skipped > 0 {
        parts::gap(ui);
        parts::hint(ui, t, &cx.i18n.tf("drive-skipped", &[("count", list.skipped.into())]));
    }
}

#[cfg(test)]
mod several_tests;
#[cfg(test)]
mod tests;
