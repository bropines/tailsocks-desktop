//! Sending files, and the files that were received.
//!
//! Everything that wants to send files only gives their paths to
//! [`Sending::choose`]. Nothing is sent before the user has chosen a device
//! and clicked on "Send". This page and the window for sending, see
//! [`crate::send_window`], draw the same [`Form`] for the same [`Sending`].

use std::collections::HashSet;
use std::fs;
use std::io;
use std::path::{Path, PathBuf};
use std::sync::{Arc, Mutex};
use std::time::{SystemTime, UNIX_EPOCH};

use eframe::egui::{self, Id, Label, RichText, Ui};
use tailsocks_backend::protocol::{ReceivedFile, Send, SendState, Taildrop};
use tailsocks_backend::{Account, Call, Link, Node};

use super::nodes::{Cache, Filter};
use super::settings::edit::Actions;
use super::share::Sharing;
use super::{alerts, page};
use crate::design::{Icon, Tokens, Tone, layout, parts};
use crate::errors::Failure;
use crate::export::Exports;
use crate::i18n::I18n;
use crate::reasons;
use crate::system::{Pick, Picked, Show, System, Task};
use crate::ui::{Cx, Job, Page};

mod csv;
mod drive;
mod form;
mod history;
mod own;
mod received;
mod transfers;

/// More than these are only counted.
const SHOWN_FILES: usize = 50;

/// What the user may send. It is the same for all windows.
#[derive(Default)]
pub struct Sending {
    chosen: Vec<Chosen>,
    /// The IDs of an account and of its device.
    device: Option<(String, String)>,
    /// What the layer was asked to send, until it has answered. Files that
    /// are chosen in the meantime are not in it.
    asked: Option<(Vec<String>, Job)>,
    error: Failure,
    picking: Option<Task<Picked>>,
    problems: Vec<Problem>,
    /// Grows with every change, so the other window knows that it is old.
    version: u64,
}

pub type Shared = Arc<Mutex<Sending>>;

/// Why files could not be chosen, or not where the user wanted it.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Problem {
    NoDialog,
    /// Another start of the app has so many that it could not hand them over.
    TooMany(usize),
    /// There is no window of its own for sending.
    NoWindow,
}

/// Where the user chooses the files and the device. Each window has its own.
#[derive(Default)]
pub struct Form {
    system: System,
    filter: Filter,
    cache: Cache,
}

/// The files that are or were sent. Each window has its own.
#[derive(Default)]
pub struct Transfers {
    calls: Actions,
}

#[derive(Default)]
pub struct Screen {
    system: System,
    /// One that cannot share until the app sets it.
    pub sharing: Sharing,
    /// Its own one until the app sets it.
    pub sending: Shared,
    /// The same.
    pub exports: Exports,
    /// The user wants the window for sending.
    pub open_window: bool,
    form: Form,
    transfers: Transfers,
    /// The search and the export of the tab "History".
    history: history::History,

    /// For the folder of this account.
    picking: Option<(String, Task<Picked>)>,
    showing: Option<Task<Result<(), String>>>,
    /// The calls about an account, but not those for sending.
    calls: Actions,
    /// Of what is about no account, such as to show a file.
    error: Failure,
    tab: Tab,
    /// All of the problem with received files is shown.
    open: bool,
    drive: drive::Screen,
    /// The folders of this computer.
    own: own::Screen,
}

#[derive(Clone, Copy, Debug, Default, PartialEq)]
enum Tab {
    #[default]
    Send,
    Received,
    History,
}

#[derive(Debug, PartialEq)]
struct Chosen {
    path: String,
    /// Its size, or the message that says why it cannot be sent.
    size: Result<u64, &'static str>,
}

/// The layer checks it again. Here it is only to say it at once.
fn check(path: &str) -> Result<u64, &'static str> {
    match fs::metadata(path) {
        Ok(m) if m.is_dir() => Err("files-is-folder"),
        Ok(m) if !m.is_file() => Err("files-not-regular"),
        Ok(m) => Ok(m.len()),
        Err(e) if e.kind() == io::ErrorKind::NotFound => Err("files-missing"),
        Err(_) => Err("files-unreadable"),
    }
}

/// Why files cannot be sent to a device.
pub fn refusal(node: &Node) -> Option<&'static str> {
    Some(match node.taildrop.as_str() {
        "available" => return None,
        "offline" => "files-offline",
        "other_user" => "files-other-user",
        "not_allowed" => "files-not-allowed",
        "missing" => "files-no-taildrop-there",
        "not_ready" => "files-not-ready",
        // It is not known, so the layer may try.
        _ if node.online => return None,
        _ => "files-offline",
    })
}

/// The chosen device if it can receive files, or the message that says why
/// there is none. There may be no files yet.
fn receiver<'a>(account: &'a Account, device: &Option<(String, String)>) -> Result<&'a Node, &'static str> {
    let Some((_, device)) = device.as_ref().filter(|(id, _)| *id == account.id) else {
        return Err("files-no-device");
    };
    let node = account.peers.iter().find(|n| n.id == *device).ok_or("files-device-gone")?;
    refusal(node).map_or(Ok(node), Err)
}

/// The device to send to, or the message that says what is missing.
fn target<'a>(
    current: bool,
    account: &'a Account,
    chosen: &[Chosen],
    device: &Option<(String, String)>,
) -> Result<&'a Node, &'static str> {
    if !current {
        return Err("files-outdated");
    }
    if chosen.iter().any(|f| f.size.is_err()) {
        return Err("files-bad-files");
    }
    match receiver(account, device) {
        // What is wrong with the chosen device is said first.
        Ok(_) | Err("files-no-device") if chosen.is_empty() => Err("files-no-files"),
        receiver => receiver,
    }
}

pub(super) fn size(i18n: &I18n, bytes: i64) -> String {
    let mut value = bytes.max(0) as f64;
    let mut unit = "files-size-b";
    for next in ["files-size-kb", "files-size-mb", "files-size-gb"] {
        if value < 1000.0 {
            break;
        }
        (value, unit) = (value / 1000.0, next);
    }
    let digits = usize::from(unit != "files-size-b" && value < 100.0);
    i18n.tf(unit, &[("n", format!("{value:.digits$}").into())])
}

fn ago(i18n: &I18n, seconds: i64) -> String {
    let (id, n) = match seconds {
        ..60 => return i18n.t("files-ago-now"),
        60..3600 => ("files-ago-minutes", seconds / 60),
        3600..86400 => ("files-ago-hours", seconds / 3600),
        _ => ("files-ago-days", seconds / 86400),
    };
    i18n.tf(id, &[("n", n.into())])
}

fn now() -> i64 {
    SystemTime::now().duration_since(UNIX_EPOCH).map_or(0, |d| d.as_secs() as i64)
}

/// How much is done, from 0 to 1. `None` is not known.
pub fn fraction(done: i64, size: i64) -> Option<f32> {
    (size > 0).then(|| (done as f64 / size as f64).clamp(0.0, 1.0) as f32)
}

fn progress_text(i18n: &I18n, done: i64, total: i64, speed: i64) -> String {
    let mut text = size(i18n, done);
    if total >= 0 {
        text = i18n.tf("files-progress", &[("done", text.into()), ("size", size(i18n, total).into())]);
    }
    if speed > 0 {
        text = format!("{text} · {}", i18n.tf("files-speed", &[("speed", size(i18n, speed).into())]));
    }
    text
}

/// The state of a file that is sent, in words.
fn send_state(send: &Send) -> &'static str {
    match send.state {
        SendState::Queued => "files-queued",
        SendState::Sending if send.busy => "files-busy",
        SendState::Sending if send.size > 0 && send.sent >= send.size => "files-finishing",
        SendState::Sending => "files-sending",
        SendState::Failed | SendState::Canceled if send.unsure => "fhist-unsure",
        SendState::Done => "files-done",
        SendState::Failed => "files-failed",
        SendState::Canceled => "files-canceled",
        SendState::Unknown => "files-unknown",
    }
}

/// Why a file was not sent, in the user's language if its text is known: in
/// short, and then what else there is to say.
fn send_error(i18n: &I18n, send: &Send) -> (String, String) {
    reason_of(i18n, &send.reason, &send.error)
}

fn reason_of(i18n: &I18n, reason: &str, error: &str) -> (String, String) {
    match reason {
        "busy" => (i18n.t("files-error-busy"), i18n.t("files-error-busy-info")),
        "maybe_there" => (i18n.t("files-error-maybe-there"), i18n.t("files-error-maybe-there-info")),
        code => reasons::texts(i18n, code, error),
    }
}

/// Where a received file is if it has another name there.
fn other_name(file: &ReceivedFile) -> Option<String> {
    let name = Path::new(&file.path).file_name()?.to_string_lossy();
    (name != file.name).then(|| name.into_owned())
}

/// Names come from other devices, and may be long.
fn name(ui: &mut Ui, t: &Tokens, text: &str) {
    ui.add(Label::new(RichText::new(text).strong().color(t.text)).truncate());
}

fn texts(paths: Vec<PathBuf>) -> impl Iterator<Item = String> {
    paths.into_iter().map(|path| path.to_string_lossy().into_owned())
}

impl Sending {
    /// Adds files to those that the user may send.
    pub fn choose(&mut self, paths: impl IntoIterator<Item = String>) {
        for path in paths {
            if !self.chosen.iter().any(|f| f.path == path) {
                self.chosen.push(Chosen { size: check(&path), path });
            }
        }
        self.error.clear();
        self.version += 1;
    }

    /// Chooses where to send files, as a click on the device does. It takes
    /// the IDs of an account and of its device, and sends nothing.
    pub fn send_to(&mut self, account: String, device: String) {
        self.device = Some((account, device));
        self.version += 1;
    }

    pub fn problem(&mut self, problem: Problem) {
        self.problems.retain(|p| *p != problem);
        self.problems.push(problem);
        self.version += 1;
    }

    /// Adds the files that were dropped on this window, and says whether there
    /// were any. Call it in each frame.
    pub fn take_dropped(&mut self, ctx: &egui::Context) -> bool {
        let dropped = ctx.input(|i| i.raw.dropped_files.iter().map(|f| f.path().to_owned()).collect::<Vec<_>>());
        if dropped.is_empty() {
            return false;
        }
        self.choose(texts(dropped));
        true
    }

    /// Takes the answers that have come.
    pub fn poll(&mut self) {
        if let Some(result) = self.asked.as_ref().and_then(|(_, job)| job.take()) {
            let (files, _) = self.asked.take().expect("it has just answered");
            let files: HashSet<String> = files.into_iter().collect();
            match result {
                // Now they are in the list of sent files.
                Ok(_) => self.chosen.retain(|f| !files.contains(&f.path)),
                Err(e) => self.error = e.into(),
            }
            self.version += 1;
        }
        if let Some(picked) = self.picking.as_ref().and_then(Task::take) {
            self.picking = None;
            self.version += 1;
            match picked {
                Picked::Canceled => {}
                Picked::NoDialog => self.problem(Problem::NoDialog),
                Picked::Paths(files) => self.choose(texts(files)),
            }
        }
    }

    /// Something will come for [`Sending::poll`].
    pub fn waits(&self) -> bool {
        self.asked.is_some() || self.picking.is_some()
    }

    /// The layer has not said yet whether it sends the files.
    pub fn is_asking(&self) -> bool {
        self.asked.is_some()
    }

    /// The layer does not send the files. The user must see why.
    pub fn failed(&self) -> bool {
        !self.error.is_empty()
    }

    pub fn version(&self) -> u64 {
        self.version
    }

    /// Nobody sees what is chosen any more, so nobody may send it later
    /// together with other files. What the layer already has goes on.
    pub fn forget(&mut self) {
        *self = Sending { version: self.version + 1, ..Sending::default() };
    }

    #[cfg(test)]
    pub fn paths(&self) -> Vec<&str> {
        self.chosen.iter().map(|f| f.path.as_str()).collect()
    }

    #[cfg(test)]
    pub fn problems(&self) -> &[Problem] {
        &self.problems
    }
}

/// Over the whole window while files are dragged over it.
pub fn drop_hint(ui: &Ui, cx: &Cx) {
    drop_hint_saying(ui, cx, "files-drop");
}

/// The same with another text.
fn drop_hint_saying(ui: &Ui, cx: &Cx, text: &str) {
    if ui.input(|i| i.raw.hovered_files.is_empty()) {
        return;
    }
    let id = Id::unique(("drop", ui.ctx().viewport_id()));
    let rect = ui.ctx().content_rect();
    let painter = ui.ctx().layer_painter(egui::LayerId::new(egui::Order::Foreground, id));
    painter.rect_filled(rect, 0.0, egui::Color32::from_black_alpha(200));
    let text = painter.layout(
        cx.t(text),
        egui::TextStyle::Heading.resolve(ui.style()),
        egui::Color32::WHITE,
        (rect.width() - 32.0).max(1.0),
    );
    painter.galley(rect.center() - text.size() / 2.0, text, egui::Color32::WHITE);
}

impl Screen {
    /// The name of the account whose template for Taildrive was clicked, once.
    pub fn take_policy(&mut self) -> Option<String> {
        self.drive.policy.take()
    }

    /// See [`Sending::send_to`]. The window for sending shows it too.
    pub fn send_to(&mut self, account: String, device: String) {
        self.sending.lock().unwrap().send_to(account, device);
        self.tab = Tab::Send;
        self.close_folders();
    }

    /// Adds what was dropped on any page, and then shows this one. Call it in
    /// each frame.
    pub fn take(&mut self, ctx: &egui::Context, page: &mut Page) {
        if *page == Page::Files && self.drive.takes_drops() {
            let dropped = ctx.input(|i| i.raw.dropped_files.iter().map(|f| f.path().to_owned()).collect::<Vec<_>>());
            if !dropped.is_empty() {
                self.drive.drop_files(texts(dropped).collect());
            }
            return;
        }
        if self.sending.lock().unwrap().take_dropped(ctx) {
            (*page, self.tab) = (Page::Files, Tab::Send);
            self.close_folders();
        }
    }

    /// Opens the folders of other devices, as a click on their row does.
    /// The disks of the WebDAV proxy, see [`crate::disk`].
    pub fn set_disks(&mut self, disks: std::sync::Arc<crate::disk::Disks>) {
        self.drive.disks = disks;
    }

    pub fn show_taildrive(&mut self) {
        self.drive.open();
    }

    /// The page itself is open, and not a page of shared folders in it.
    pub fn is_on_main(&self) -> bool {
        !self.drive.is_open() && !self.own.is_open()
    }

    #[cfg(test)]
    pub fn shows_taildrive(&self) -> bool {
        self.drive.is_open()
    }

    /// Opens the folders of other devices, or leaves them as they are. If
    /// files could not be chosen, the form with the reason comes first.
    pub fn show_drive(&mut self) {
        self.own.close();
        self.drive.open();
    }

    /// Closes the pages of shared folders, so that this one can be seen.
    fn close_folders(&mut self) {
        self.drive.close();
        self.own.close();
    }

    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        if !self.sending.lock().unwrap().problems.is_empty() {
            self.close_folders(); // the form says why files could not be chosen
        }
        if self.drive.is_open() {
            return self.drive.header(ui, cx);
        }
        if self.own.is_open() {
            return self.own.header(ui, cx);
        }
        let (t, name) = (Tokens::new(cx.theme), cx.t("files-window"));
        let short = cx.t("files-window-short");
        let narrow = parts::is_narrow(ui.ctx());
        let mut clicked = false;
        page::header(ui, cx, "files-title", true, |ui| {
            let button = if narrow {
                parts::icon_button(ui, &t, Icon::Send, &name, true)
            } else {
                ui.add(parts::button(&t, &short, false)).on_hover_text(&name)
            };
            clicked = button.clicked();
        });
        self.open_window |= clicked;
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        self.poll(ui, cx);
        if self.drive.is_open() {
            layout::page(ui, |ui| self.drive.ui(ui, cx));
        } else if self.own.is_open() {
            layout::page(ui, |ui| layout::measure(ui, page::MEASURE, |ui| self.own.ui(ui, cx)));
        } else {
            layout::page(ui, |ui| self.content(ui, cx));
        }
        drop_hint_saying(ui, cx, if self.drive.takes_drops() { "dbrowse-drop" } else { "files-drop" });
    }

    /// Takes the answers that have come.
    fn poll(&mut self, ui: &Ui, cx: &Cx) {
        self.calls.update(cx);
        if let Some(result) = self.showing.as_ref().and_then(Task::take) {
            self.showing = None;
            self.error = result.err().unwrap_or_default().into();
        }
        let Some(picked) = self.picking.as_ref().and_then(|(_, task)| task.take()) else { return };
        let (id, _) = self.picking.take().expect("it has just answered");
        match picked {
            Picked::Canceled => {}
            Picked::NoDialog => self.error = cx.t("files-no-dialog").into(),
            Picked::Paths(folder) => {
                if let Some(folder) = texts(folder).next() {
                    self.call(ui, cx, &id.clone(), Call::TaildropFolder { id, folder });
                }
            }
        }
    }

    fn call(&mut self, ui: &Ui, cx: &Cx, account: &str, call: Call) {
        self.error.clear();
        self.calls.of(account).send(ui, cx, call);
    }

    fn pick_folder(&mut self, ui: &Ui, account: String) {
        self.error.clear();
        self.picking = Some((account, (self.system.pick)(ui.ctx(), Pick::Folder)));
    }

    fn show(&mut self, ui: &Ui, cx: &Cx, what: Show, path: &str, missing: &str) {
        let found = Path::new(path);
        self.error.clear();
        if found.exists() {
            self.showing = Some((self.system.show)(ui.ctx(), what, found));
        } else {
            self.error = cx.i18n.tf(missing, &[("path", path.into())]).into();
        }
    }

    fn content(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let (t, view) = (Tokens::new(cx.theme), cx.view);
        let account = view.snapshot.accounts.iter().find(|a| Some(&a.id) == cx.account.as_ref());
        let of_account = account.map(|account| &mut self.calls.of(&account.id).error);
        if failures(ui, cx, &t, [Some(&mut self.error), of_account]) {
            ui.add_space(8.0);
        }
        if !self.sending.lock().unwrap().problems.is_empty() {
            self.tab = Tab::Send; // the form says why files could not be chosen
        }
        let taildrop = account.and_then(|account| Some((account, account.taildrop.as_ref()?)));
        if let Some((account, taildrop)) = taildrop {
            self.problem(ui, cx, &t, account, taildrop);
            if account.drive.is_some() && layout::Class::of_ui(ui) >= layout::Class::Wide {
                // What others share and what this one shares, next to each other.
                let (drive, own, cx) = (&mut self.drive, &mut self.own, &*cx);
                layout::two(ui, layout::GAP, |ui| drive.link(ui, cx, &t), |ui| own.link(ui, cx, account));
            } else {
                if account.drive.is_some() {
                    self.drive.link(ui, cx, &t);
                }
                self.own.link(ui, cx, account);
            }
            self.tabs(ui, cx, &t, taildrop.received.len() + taildrop.incoming.len(), side_by_side(ui));
        }
        let Some((account, taildrop)) = taildrop else {
            self.send_form(ui, cx);
            if account.is_some() {
                parts::empty_state(ui, &t, Icon::Info, &cx.t("files-old"), &cx.t("files-no-taildrop"), None);
            }
            return;
        };
        match self.tab {
            // With room, sending and what has come are next to each other.
            Tab::Send | Tab::Received if side_by_side(ui) => {
                let mut both = (&mut *self, &mut *cx);
                let send = |(me, cx): &mut (&mut Screen, &mut Cx), ui: &mut Ui| {
                    me.send_form(ui, cx);
                    parts::gap(ui);
                    let left: Vec<&Send> = taildrop.sends.iter().filter(|send| !is_over(send)).collect();
                    me.transfers.ui(ui, cx, account, &left);
                };
                let came = |(me, cx): &mut (&mut Screen, &mut Cx), ui: &mut Ui| {
                    me.received(ui, cx, &t, account, taildrop);
                };
                page::two(ui, &mut both, send, came);
            }
            Tab::Send => {
                self.send_form(ui, cx);
                parts::gap(ui);
                let left: Vec<&Send> = taildrop.sends.iter().filter(|send| !is_over(send)).collect();
                self.transfers.ui(ui, cx, account, &left);
            }
            Tab::Received => self.received(ui, cx, &t, account, taildrop),
            Tab::History => {
                let can = !self.calls.of(&account.id).busy();
                let of = (account, taildrop);
                if let Some(call) = self.history.ui(ui, cx, (&self.system, &self.exports), of, can) {
                    self.call(ui, cx, &account.id, call);
                }
            }
        }
    }

    fn send_form(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let sending = self.sending.clone();
        self.form.ui(ui, cx, &mut sending.lock().unwrap());
    }

    /// How long the history is, only the layer knows. When sending and what
    /// has come are shown together, they are one tab, with the count of the
    /// second.
    fn tabs(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, received: usize, together: bool) {
        let titles = ["files-tab-send", "files-tab-received", "files-tab-history"].map(|id| cx.t(id));
        let tab = |page, title, count| parts::Tab { page, title, count };
        let files = cx.t("files-title");
        let all = if together {
            vec![tab(Tab::Send, files.as_str(), Some(received)), tab(Tab::History, titles[2].as_str(), None)]
        } else {
            vec![
                tab(Tab::Send, titles[0].as_str(), None),
                tab(Tab::Received, titles[1].as_str(), Some(received)),
                tab(Tab::History, titles[2].as_str(), None),
            ]
        };
        // Which of the two is open does not matter then.
        let current = if together && self.tab == Tab::Received { Tab::Send } else { self.tab };
        self.tab = parts::tabs(ui, t, "files", current, &all).unwrap_or(self.tab);
    }

    /// Received files that are not in their folder. It is on every tab: the
    /// reason in one line, and after a click what it means and a way to try
    /// again.
    fn problem(&mut self, ui: &mut Ui, cx: &Cx, t: &Tokens, account: &Account, taildrop: &Taildrop) {
        if taildrop.problem.is_empty() {
            return;
        }
        let line = (Id::unique(("a problem with files", &account.id)), Tone::Bad, self.open);
        let (why, words) = reasons::texts(cx.i18n, &taildrop.problem_code, &taildrop.problem);
        let title = cx.i18n.tf("files-problem-line", &[("reason", why.as_str().into())]);
        let can = cx.view.link == Link::Connected && !self.calls.of(&account.id).busy();
        let mut again = false;
        let clicked = alerts::line(ui, t, cx.i18n, line, ["", &title, ""], |ui| {
            let what = match taildrop.waiting {
                0 => cx.t("files-problem"),
                count => cx.i18n.tf("files-waiting", &[("count", count.into())]),
            };
            ui.add(Label::new(what).wrap());
            for text in [&why, &words].into_iter().filter(|text| !text.is_empty()) {
                ui.add(Label::new(text).wrap());
            }
            again = ui.add_enabled(can, parts::button(t, &cx.t("files-retry"), false)).clicked();
        });
        self.open ^= clicked;
        if again {
            self.call(ui, cx, &account.id, Call::TaildropSave { id: account.id.clone() });
        }
    }
}

/// Sending and what has come have room next to each other.
fn side_by_side(ui: &Ui) -> bool {
    layout::Class::of_ui(ui) >= layout::Class::Wide
}

/// Errors, until the user closes them. Says if there are any.
fn failures<const N: usize>(ui: &mut Ui, cx: &Cx, t: &Tokens, errors: [Option<&mut Failure>; N]) -> bool {
    let errors: Vec<_> = errors.into_iter().flatten().filter(|error| !error.is_empty()).collect();
    if errors.is_empty() {
        return false;
    }
    parts::card(ui, t, |ui| {
        errors.iter().for_each(|error| error.show(ui, cx));
        if ui.add(parts::button(t, &cx.t("app-dismiss"), false)).clicked() {
            errors.into_iter().for_each(Failure::clear);
        }
    });
    true
}

/// It went to the device, or the user stopped it, so it is only in the history.
/// What failed, or may have failed, also stays next to the form.
fn is_over(send: &Send) -> bool {
    matches!(send.state, SendState::Done | SendState::Canceled)
}

/// What is said about a file in one line. All of it is behind its "i" if there
/// is more to say.
fn short(ui: &mut Ui, t: &Tokens, i18n: &I18n, (file, tone): (&str, Tone), line: &str, info: &str) {
    const SHORT: usize = 55;
    let more = if line.chars().count() > SHORT { [line, info].join("\n") } else { info.to_owned() };
    let button = |ui: &mut Ui| {
        if !more.is_empty() {
            parts::info(ui, t, i18n, file, &more);
        }
    };
    let color = if tone == Tone::Bad { t.tone(tone) } else { t.weak };
    ui.push_id(line, |ui| {
        page::row(ui, button, |ui| _ = ui.add(Label::new(RichText::new(line).color(color)).truncate()));
    });
}

fn more(ui: &mut Ui, cx: &Cx, t: &Tokens, all: usize) {
    if all > SHOWN_FILES {
        ui.separator();
        parts::hint(ui, t, &cx.i18n.tf("files-more", &[("count", (all - SHOWN_FILES).into())]));
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Mutex;

    use serde_json::Value;
    use tailsocks_backend::protocol::Taildrop;
    use tailsocks_backend::{Error, Fake, Link};

    use super::super::nodes::testing::{Window, account, node};
    use super::super::share::testing::FakeShare;
    use super::*;
    use crate::share::Item;

    /// What the fake system was asked to show.
    static SHOWN: Mutex<Vec<(Show, PathBuf)>> = Mutex::new(Vec::new());

    fn screen(picked: fn() -> Picked) -> Screen {
        static PICKED: Mutex<Option<fn() -> Picked>> = Mutex::new(None);
        *PICKED.lock().unwrap() = Some(picked);
        let system = System {
            pick: |_, _| Task::done(PICKED.lock().unwrap().expect("set above")()),
            show: |_, what, path| {
                SHOWN.lock().unwrap().push((what, path.to_owned()));
                Task::done(Ok(()))
            },
        };
        Screen { system, form: Form { system, ..Form::default() }, ..Screen::default() }
    }

    /// The window scrolls the page, so here all of it has room.
    fn tall(accounts: Vec<Account>) -> Window {
        let mut window = Window::new(accounts);
        window.size.y = 1200.0;
        window
    }

    /// A call that runs until the test answers it.
    fn job() -> (Job, tailsocks_backend::Reply) {
        let mut job = None;
        let mut out = egui::Context::default().run_ui(egui::RawInput::default(), |ui| {
            job = Some(Job::with_reply(ui));
        });
        out.textures_delta.clear(); // nothing is painted
        job.expect("it was drawn")
    }

    /// Runs one test after another: the fake system is shared.
    fn alone() -> std::sync::MutexGuard<'static, ()> {
        static ALONE: Mutex<()> = Mutex::new(());
        ALONE.lock().unwrap_or_else(|e| e.into_inner())
    }

    fn with_taildrop() -> Account {
        let mut a = account(0);
        a.peers = vec![
            Node { taildrop: "available".into(), ..node("n1", "phone", "android", 1, true) },
            Node { taildrop: "offline".into(), ..node("n2", "server", "linux", 2, false) },
            Node { taildrop: "other_user".into(), ..node("n3", "friend", "linux", 3, true) },
        ];
        a.taildrop = Some(Taildrop { folder: "/files".into(), own_folder: true, ..Taildrop::default() });
        a
    }

    fn own_file() -> String {
        std::env::current_exe().unwrap().to_str().unwrap().to_owned()
    }

    fn calls(fake: &Fake) -> Vec<Value> {
        fake.calls.lock().unwrap().iter().map(|c| serde_json::to_value(c).unwrap()).collect()
    }

    #[test]
    fn says_what_cannot_be_sent() {
        let file = own_file();
        assert!(check(&file).unwrap() > 0);
        assert_eq!(check(Path::new(&file).parent().unwrap().to_str().unwrap()), Err("files-is-folder"));
        assert_eq!(check(&format!("{file}.missing")), Err("files-missing"));

        let a = with_taildrop();
        let good = || vec![Chosen { path: "/a".into(), size: Ok(1) }];
        let device = |id: &str| Some(("a1".to_owned(), id.to_owned()));
        let target = |current, files: &[Chosen], device| target(current, &a, files, &device).map(|n| n.id.as_str());
        assert_eq!(target(true, &good(), device("n1")), Ok("n1"));
        assert_eq!(target(false, &good(), device("n1")), Err("files-outdated"));
        assert_eq!(target(true, &good(), None), Err("files-no-device"));
        assert_eq!(target(true, &good(), Some(("a2".into(), "n1".into()))), Err("files-no-device"));
        assert_eq!(target(true, &good(), device("gone")), Err("files-device-gone"));
        assert_eq!(target(true, &good(), device("n2")), Err("files-offline"));
        assert_eq!(target(true, &good(), device("n3")), Err("files-other-user"));
        let bad = [Chosen { path: "/a".into(), size: Err("files-missing") }];
        assert_eq!(target(true, &bad, device("n1")), Err("files-bad-files"));
        assert_eq!(target(true, &[], device("n1")), Err("files-no-files"), "nothing is no reason to ask the layer");
        assert_eq!(target(true, &[], None), Err("files-no-files"));
        assert_eq!(target(true, &[], device("n2")), Err("files-offline"), "that is worth to know before");

        for (taildrop, online, refused) in [
            ("missing", true, true),
            ("not_allowed", true, true),
            ("not_ready", true, true),
            ("", true, false),
            ("", false, true),
            ("something new", true, false),
        ] {
            let n = Node { taildrop: taildrop.into(), online, ..Node::default() };
            assert_eq!(refusal(&n).is_some(), refused, "{taildrop:?}, {online}");
        }
    }

    #[test]
    fn sizes_and_times() {
        let i18n = I18n::new(Some("en"));
        for (bytes, text) in [
            (-1, "0 B"),
            (999, "999 B"),
            (1000, "1.0 kB"),
            (99_950, "100.0 kB"),
            (123_456_789, "123 MB"),
            (5_000_000_000_000, "5000 GB"),
        ] {
            assert_eq!(size(&i18n, bytes), text);
        }
        for (seconds, text) in
            [(-5, "just now"), (59, "just now"), (60, "1 min ago"), (7200, "2 h ago"), (90000, "1 day ago")]
        {
            assert_eq!(ago(&i18n, seconds), text);
        }
        assert_eq!(progress_text(&i18n, 500, 1000, 2000), "500 B of 1.0 kB · 2.0 kB/s");
        assert_eq!(progress_text(&i18n, 500, -1, 0), "500 B");
        assert_eq!(
            (fraction(1, 2), fraction(3, 2), fraction(0, 0), fraction(1, -1)),
            (Some(0.5), Some(1.0), None, None)
        );
    }

    #[test]
    fn sends_only_after_both_clicks() {
        let _alone = alone();
        let mut screen = screen(|| Picked::Paths(vec![own_file().into(), own_file().into()]));
        let mut window = tall(vec![with_taildrop()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("To which device?") && window.shows("Choose files."));
        window.click("Send", &mut draw);
        assert!(calls(&window.fake).is_empty(), "there are no files");
        window.click("Choose files…", &mut draw);
        assert!(window.shows("Choose a device."), "{:?}", window.texts());
        window.click("Send", &mut draw);
        window.click("server: offline", &mut draw);
        window.click("Send", &mut draw);
        assert!(calls(&window.fake).is_empty(), "nothing is sent without a device that can receive");

        window.click("phone", &mut draw);
        assert!(calls(&window.fake).is_empty(), "a device alone sends nothing");
        window.fake.answers.lock().unwrap().push(Err(Error {
            reason_code: String::new(),
            code: "failed".into(),
            message: "the disk".into(),
        }));
        window.click("Send to phone", &mut draw);
        let expected = serde_json::json!({
            "method": "taildrop.send",
            "params": { "id": "a1", "node": "n1", "files": [own_file()] },
        });
        assert_eq!(calls(&window.fake), [expected]);
        assert!(window.shows("This did not work."), "the text in the user's language comes first");
        assert!(window.shows("the disk") && window.shows("Send to phone"), "it can be tried again");
        window.click("Send to phone", &mut draw);
        assert!(window.shows("Choose files."), "they are sent: {:?}", window.texts());
        let sent = calls(&window.fake).len();
        window.click("Send to phone", &mut draw);
        assert_eq!(calls(&window.fake).len(), sent, "the device stays, but there are no files");
    }

    #[test]
    fn a_device_belongs_to_its_account() {
        let _alone = alone();
        let mut screen = screen(|| Picked::Canceled);
        screen.sending.lock().unwrap().choose([own_file()]);
        let other = Account { id: "a2".into(), name: "Work".into(), ..with_taildrop() };
        let mut window = tall(vec![with_taildrop(), other]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.click("phone", &mut draw);
        assert!(window.shows("Send to phone"));
        window.account = Some("a2".into());
        window.settle(&mut draw);
        assert!(!window.shows("Send to phone") && window.shows("Choose a device."));
    }

    #[test]
    fn files_come_from_outside() {
        let mut screen = Screen::default();
        let ctx = egui::Context::default();
        let mut page = Page::Devices;
        screen.take(&ctx, &mut page);
        let sending = screen.sending.clone();
        assert_eq!((page, sending.lock().unwrap().chosen.len()), (Page::Devices, 0));
        // What another start hands over is in the test of the shell.
        sending.lock().unwrap().choose(["/no/such/file".to_owned()]);
        screen.take(&ctx, &mut page);
        assert_eq!(page, Page::Devices, "it may be in another window");
        let missing = Chosen { path: "/no/such/file".into(), size: Err("files-missing") };
        assert_eq!(sending.lock().unwrap().chosen, [missing]);

        #[derive(Debug)]
        struct Dropped(PathBuf);
        impl egui::DroppedFile for Dropped {
            fn path(&self) -> &Path {
                &self.0
            }

            fn bytes(&self) -> Result<Vec<u8>, String> {
                panic!("the app must never read a whole file")
            }
        }
        let dropped = std::sync::Arc::new(Dropped(own_file().into()));
        let input = egui::RawInput { dropped_files: vec![dropped], ..Default::default() };
        let mut output = ctx.run_ui(input, |ui| screen.take(ui.ctx(), &mut page));
        output.textures_delta.clear();
        assert_eq!((page, sending.lock().unwrap().chosen.len()), (Page::Files, 2));
    }

    /// A second start can hand over files at any time.
    #[test]
    fn files_that_come_while_the_layer_is_asked_stay() {
        let mut sending = Sending::default();
        for answer in [
            Ok(Value::Null),
            Err(Error { reason_code: String::new(), code: "failed".into(), message: "the disk".into() }),
        ] {
            let worked = answer.is_ok();
            let (asked, reply) = job();
            sending.forget();
            sending.choose(["/a".to_owned(), "/b".to_owned()]);
            sending.asked = Some((vec!["/a".into(), "/b".into()], asked));
            sending.choose(["/c".to_owned(), "/a".to_owned()]);
            sending.poll();
            assert!(sending.is_asking() && sending.waits());
            assert_eq!(sending.paths(), ["/a", "/b", "/c"]);
            let before = sending.version();
            reply(answer);
            sending.poll();
            assert!(!sending.waits() && sending.version() > before, "the other window must be drawn");
            assert_eq!(sending.failed(), !worked);
            let left: &[&str] = if worked { &["/c"] } else { &["/a", "/b", "/c"] };
            assert_eq!(sending.paths(), left);
        }
    }

    #[test]
    fn what_is_forgotten_is_never_sent_with_other_files() {
        let mut sending = Sending::default();
        sending.choose(["/secret".to_owned()]);
        sending.send_to("a1".into(), "n1".into());
        sending.picking = Some(Task::done(Picked::Paths(vec!["/late".into()])));
        sending.problem(Problem::NoDialog);
        let before = sending.version();
        sending.forget();
        sending.poll();
        assert!(sending.paths().is_empty() && sending.device.is_none() && sending.problems().is_empty());
        assert!(sending.version() > before);
    }

    /// Two windows draw the same files, each with its own form.
    #[test]
    fn both_windows_show_and_send_the_same_files() {
        let _alone = alone();
        let (mut first, mut second) = (screen(|| Picked::Canceled), screen(|| Picked::Canceled));
        second.sending = first.sending.clone();
        first.sending.lock().unwrap().choose([own_file()]);
        let mut window = tall(vec![with_taildrop()]);
        window.click("phone", &mut |ui, cx| first.ui(ui, cx));
        window.settle(&mut |ui, cx| second.ui(ui, cx));
        assert!(window.shows("Send to phone"), "{:?}", window.texts());

        let (asked, reply) = job();
        second.sending.lock().unwrap().asked = Some((vec![own_file()], asked));
        window.click("Send to phone", &mut |ui, cx| first.ui(ui, cx));
        assert!(calls(&window.fake).is_empty(), "nothing is sent twice");
        reply(Ok(Value::Null));
        window.settle(&mut |ui, cx| second.ui(ui, cx));
        window.settle(&mut |ui, cx| first.ui(ui, cx));
        assert!(window.shows("Choose files.") && first.sending.lock().unwrap().paths().is_empty());
    }

    /// The button on a device's page.
    #[test]
    fn the_device_of_another_page_is_shown_before_there_are_files() {
        let mut screen = Screen::default();
        let mut window = tall(vec![with_taildrop()]);
        screen.send_to("a1".into(), "n1".into());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("Send to phone") && window.shows("Choose files."), "{:?}", window.texts());
        window.click("Send to phone", &mut draw);
        assert!(calls(&window.fake).is_empty());
    }

    #[test]
    fn every_problem_is_shown_until_it_was_seen() {
        let mut screen = Screen::default();
        for problem in [Problem::TooMany(9), Problem::NoWindow, Problem::TooMany(9)] {
            screen.sending.lock().unwrap().problem(problem);
        }
        assert_eq!(screen.sending.lock().unwrap().problems().len(), 2);
        let mut window = tall(vec![with_taildrop()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        assert!(window.shows("hand over at once: 9") && window.shows("window of its own"), "{:?}", window.texts());
        window.click("Got it", &mut draw);
        assert!(!window.shows("window of its own"));
    }

    #[test]
    fn only_the_button_asks_for_the_window() {
        let mut screen = Screen::default();
        let mut window = tall(vec![with_taildrop()]);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        window.settle(&mut |ui, cx| screen.header(ui, cx));
        assert!(!screen.open_window && window.shows("Files"));
    }

    /// The last known state is never shown as the current one.
    #[test]
    fn a_transfer_without_the_layer_is_the_last_known_one() {
        let mut screen = Screen::default();
        let mut window = tall(vec![with_taildrop()]);
        let send = Send { id: "S1".into(), name: "a.iso".into(), state: SendState::Sending, ..Send::default() };
        window.change(|a| a.taildrop.as_mut().unwrap().sends = vec![send]);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(!window.shows("Last known"));
        window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("Last known: sending"), "{:?}", window.texts());
    }

    #[test]
    fn shows_and_controls_what_is_sent() {
        let _alone = alone();
        let mut screen = screen(|| Picked::Canceled);
        let mut window = tall(vec![with_taildrop()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        let set = |window: &Window, send: Send| {
            window.change(|a| a.taildrop.as_mut().unwrap().sends = vec![Send { id: "S1".into(), ..send }]);
        };
        let send = Send { name: "a.iso".into(), node_name: "phone".into(), size: 1000, ..Send::default() };
        set(&window, Send { state: SendState::Sending, sent: 500, speed: 100, ..send.clone() });
        window.settle(&mut draw);
        assert!(window.shows("500 B of 1.0 kB · 100 B/s") && window.shows("to phone"), "{:?}", window.texts());
        window.click("Cancel", &mut draw);
        set(&window, Send { state: SendState::Failed, error: "the device is gone".into(), ..send.clone() });
        window.settle(&mut draw);
        assert!(window.shows("the device is gone"));
        window.click("Try again", &mut draw);
        let methods: Vec<_> = calls(&window.fake).into_iter().map(|c| c["method"].clone()).collect();
        assert_eq!(methods, ["taildrop.cancel", "taildrop.retry"]);
        set(&window, Send { state: SendState::Done, ..send });
        window.settle(&mut draw);
        assert!(!window.shows("Cancel") && !window.shows("Try again"));
    }

    /// The tray and notifications can choose another account at any time.
    #[test]
    fn calls_and_their_errors_stay_with_their_account() {
        let (mut screen, mut window) = (Screen::default(), {
            let mut a = with_taildrop();
            let send = Send { id: "S1".into(), name: "a.iso".into(), state: SendState::Failed, ..Send::default() };
            let taildrop = a.taildrop.as_mut().unwrap();
            (taildrop.sends, taildrop.problem) = (vec![send], "the disk is full".into());
            tall(vec![a.clone(), Account { id: "a2".into(), name: "Work".into(), ..a }])
        });
        let refuse = |window: &Window, why: &str| {
            let e = Error { reason_code: String::new(), code: "failed".into(), message: why.into() };
            window.fake.answers.lock().unwrap().push(Err(e));
        };
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        refuse(&window, "no retry");
        window.click("Try again", &mut draw);
        assert!(window.shows("no retry"));
        window.account = Some("a2".into());
        window.settle(&mut draw);
        assert!(!window.shows("no retry"), "{:?}", window.texts());
        window.account = Some("a1".into());
        window.settle(&mut draw);
        assert!(window.shows("no retry"), "it is still there: {:?}", window.texts());

        // The same for the other calls, also for one that is asked for later.
        let (asked, reply) = job();
        screen.calls.of("a1").job = Some(asked);
        screen.transfers.calls.of("a1").job = Some(Job::default());
        assert!(screen.transfers.waits());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.click("Try again", &mut draw);
        assert_eq!(calls(&window.fake).len(), 1, "CONTROL: one runs already");
        window.account = Some("a2".into());
        reply(Err(Error { reason_code: String::new(), code: "failed".into(), message: "no folder".into() }));
        window.click("Try again", &mut draw);
        let retry = serde_json::json!({"method": "taildrop.retry", "params": {"id": "a2", "send": "S1"}});
        assert_eq!(calls(&window.fake)[1..], [retry]);
        assert!(!window.shows("no folder"), "{:?}", window.texts());
        window.account = Some("a1".into());
        window.settle(&mut draw);
        assert!(window.shows("no folder"));
        window.click("Got it", &mut draw);
        assert!(!window.shows("no folder"));
    }

    #[test]
    fn says_that_the_device_is_busy() {
        let _alone = alone();
        let mut screen = screen(|| Picked::Canceled);
        let mut window = tall(vec![with_taildrop()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        let set = |window: &Window, send: Send| {
            window.change(|a| a.taildrop.as_mut().unwrap().sends = vec![Send { id: "S1".into(), ..send }]);
        };
        let send = Send { name: "a.iso".into(), size: 1000, error: "raw".into(), ..Send::default() };
        let waits = Send { state: SendState::Sending, busy: true, error: String::new(), ..send.clone() };
        set(&window, waits);
        window.settle(&mut draw);
        assert!(window.shows("still busy with an earlier transfer"), "{:?}", window.texts());
        window.click("Cancel", &mut draw);
        // The short line, and what is behind its "i".
        for (reason, line, info) in [
            ("busy", "The device refused it", "another name"),
            ("maybe_there", "It may be there already. Look on the device first.", "not tried again automatically"),
            ("device_silent", "The device does not answer any more", "raw"),
            ("newer", "raw", ""),
        ] {
            let failed = Send { state: SendState::Failed, reason: reason.into(), ..send.clone() };
            assert!(send_error(&I18n::new(Some("en")), &failed).1.contains(info), "{reason}");
            set(&window, failed);
            window.settle(&mut draw);
            assert!(window.shows(line), "{reason}: {:?}", window.texts());
            assert!(window.shows("Try again"));
            if !info.is_empty() {
                window.click_named("More about “a.iso”", &mut draw);
                assert!(window.shows(info), "{reason}: {:?}", window.texts());
                window.click_named("More about “a.iso”", &mut draw);
            }
        }
    }

    /// What failed, or may have arrived, also stays on the first tab. The
    /// fake layer does not know the call for the history.
    #[test]
    fn what_failed_is_on_both_tabs() {
        for state in [SendState::Queued, SendState::Sending, SendState::Failed, SendState::Unknown] {
            assert!(!is_over(&Send { state, ..Send::default() }), "{state:?}");
        }
        for state in [SendState::Done, SendState::Canceled] {
            assert!(is_over(&Send { state, ..Send::default() }), "{state:?}");
        }
        let mut screen = Screen { tab: Tab::History, ..Screen::default() };
        let mut window = tall(vec![with_taildrop()]);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("No files have been sent or received yet") && window.hears("History"));
        let done = Send { id: "S1".into(), name: "a.iso".into(), state: SendState::Done, ..Send::default() };
        let failed = Send { id: "S2".into(), name: "b.iso".into(), state: SendState::Failed, ..Send::default() };
        window.change(|a| a.taildrop.as_mut().unwrap().sends = vec![done, failed]);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("a.iso") && window.shows("b.iso"), "{:?}", window.texts());
        screen.send_to("a1".into(), "n1".into());
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("b.iso") && !window.shows("a.iso") && window.shows("Send to phone"));
    }

    /// With very long names from other devices, long reasons, and nothing.
    #[test]
    fn everything_fits_and_has_no_long_texts() {
        let long = "a-very-long-name-".repeat(9);
        let mut full = with_taildrop();
        full.peers.extend((0..60).map(|n| node(&format!("m{n}"), &format!("{long}{n}"), "linux", n, n % 2 == 0)));
        let send = |id: &str, state, reason: &str| Send {
            id: id.into(),
            name: format!("{long}.iso"),
            node_name: "phone.example.ts.net".into(),
            error: if state == SendState::Failed { "a long reason ".repeat(12) } else { String::new() },
            reason: reason.into(),
            size: 1000,
            state,
            ..Send::default()
        };
        let received = ReceivedFile {
            id: "R1".into(),
            name: format!("{long}.iso"),
            path: format!("/files/{long} (1).iso"),
            from: format!("{long}.example.ts.net"),
            error: "a long reason ".repeat(12),
            note: "a long note ".repeat(12),
            ..Default::default()
        };
        full.taildrop = Some(Taildrop {
            folder: "/a/folder".repeat(20),
            problem: "no space left ".repeat(12),
            sends: vec![
                send("S1", SendState::Sending, ""),
                send("S2", SendState::Failed, "busy"),
                send("S3", SendState::Failed, ""),
                send("S4", SendState::Canceled, ""),
            ],
            received: vec![received],
            ..Taildrop::default()
        });
        for a in [full, with_taildrop()] {
            for (at, mut window) in Window::all(std::slice::from_ref(&a)) {
                for (tab, text) in [
                    (Tab::Send, "files-choose"),
                    (Tab::Received, "files-folder-change"),
                    (Tab::History, "files-tab-history"),
                ] {
                    let mut screen = Screen { tab, ..Screen::default() };
                    let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
                    let text = window.i18n.t(text);
                    assert!(seen.contains(&text), "{at} {tab:?}: no {text:?} in {seen:?}");
                }
            }
        }
    }

    #[test]
    fn received_files_open_only_with_a_click() {
        let _alone = alone();
        SHOWN.lock().unwrap().clear();
        let mut screen = Screen { tab: Tab::Received, ..screen(|| Picked::Canceled) };
        let mut window = tall(vec![with_taildrop()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        let set = |window: &Window, file: ReceivedFile| {
            let file = ReceivedFile { id: "R1".into(), at: now(), ..file };
            window.change(|a| a.taildrop.as_mut().unwrap().received = vec![file]);
        };
        let file = ReceivedFile { name: "a".into(), path: own_file(), from: "phone".into(), ..Default::default() };
        set(&window, file.clone());
        window.settle(&mut draw);
        assert!(window.shows("from phone · just now") && SHOWN.lock().unwrap().is_empty(), "{:?}", window.texts());
        window.click("Show in folder", &mut draw);
        assert_eq!(*SHOWN.lock().unwrap(), [(Show::InFolder, PathBuf::from(own_file()))]);

        set(&window, ReceivedFile { path: "/gone/a.txt".into(), note: "no mark".into(), ..file.clone() });
        window.settle(&mut draw);
        assert!(window.shows("no mark"));
        window.click("Open", &mut draw);
        assert!(window.shows("no longer there: /gone/a.txt"), "{:?}", window.texts());
        window.click("Got it", &mut draw);

        set(&window, ReceivedFile { path: "/gone/a.exe".into(), ..file.clone() });
        window.settle(&mut draw);
        assert!(!window.texts().contains(&"Open") && window.shows("Show in folder"));
        set(&window, ReceivedFile { path: String::new(), error: "it stopped".into(), ..file });
        window.settle(&mut draw);
        assert!(window.shows("it stopped") && !window.shows("Show in folder"));
        assert_eq!(SHOWN.lock().unwrap().len(), 1);
    }

    /// Also a program: to share it does not run it.
    #[test]
    fn a_received_file_is_shared() {
        let fake = FakeShare::default();
        let mut screen = Screen { sharing: fake.sharing(), tab: Tab::Received, ..Screen::default() };
        let mut window = tall(vec![with_taildrop()]);
        let path = own_file();
        let file = ReceivedFile { id: "R1".into(), name: "a".into(), path: path.clone(), ..Default::default() };
        window.change(|a| a.taildrop.as_mut().unwrap().received = vec![file]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.click("Share…", &mut draw);
        assert_eq!(fake.items(), [Item::File(path.into())]);

        // Without a path there is nothing to share, such as after an error.
        window.change(|a| a.taildrop.as_mut().unwrap().received[0].path.clear());
        window.settle(&mut draw);
        assert!(!window.shows("Share…"));
    }

    #[test]
    fn a_problem_with_the_folder() {
        let _alone = alone();
        let mut screen = screen(|| Picked::Paths(vec!["/new".into()]));
        let mut window = tall(vec![with_taildrop()]);
        window.change(|a| {
            let t = a.taildrop.as_mut().unwrap();
            (t.problem, t.waiting, t.own_folder) = ("no space".into(), 2, false);
        });
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        // It is one line on every tab, and a click shows the rest.
        assert!(!window.shows("2 files are received"), "{:?}", window.texts());
        window.click("A problem with received files: no space", &mut draw);
        assert!(window.shows("2 files are received") && window.texts().contains(&"no space"), "{:?}", window.texts());
        window.click("Try again", &mut draw);
        window.click_named("Received, 0", &mut draw);
        window.click("Change…", &mut draw);
        window.click("Use the default", &mut draw);
        let calls = calls(&window.fake);
        assert_eq!(calls[0]["method"], "taildrop.save");
        assert_eq!(calls[1]["params"], serde_json::json!({ "id": "a1", "folder": "/new" }));
        assert_eq!(calls[2]["params"]["folder"], "");
    }

    #[test]
    fn a_dialog_that_does_not_open_is_not_silent() {
        let _alone = alone();
        let mut screen = screen(|| Picked::NoDialog);
        let mut window = tall(vec![with_taildrop()]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.click("Choose files…", &mut draw);
        assert!(window.shows("did not open"), "{:?}", window.texts());
    }

    #[test]
    fn an_older_layer_is_not_silent() {
        let mut screen = Screen::default();
        let mut window = tall(vec![Account { taildrop: None, ..with_taildrop() }]);
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("cannot send or receive files"));
    }
}
