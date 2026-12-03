//! A whole folder: the layer counts what is in it, and only then the user is
//! asked. The layer downloads no more than that.

use eframe::egui::{Label, Ui};
use serde_json::Value;
use tailsocks_backend::protocol::{DriveDownloadItem, DriveLimits, DriveMeasure, DriveSaved, DriveTree};
use tailsocks_backend::{Account, Call, Error, Link};

use super::super::super::page::Question;
use super::super::{short, size};
use super::{Screen, problem, small};
use crate::design::{Tokens, Tone, parts};
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// What is counted or asked about.
pub(super) struct Whole {
    account: String,
    /// As in [`super::Place`].
    node: String,
    /// Where it shall be saved. Empty is the folder of Taildrop.
    folder: String,
    /// These were chosen together with the folders, and need no question of
    /// their own.
    files: Vec<Vec<String>>,
    /// With their paths. They are counted one after another.
    folders: Vec<(Vec<String>, State)>,
    /// They were chosen from a list.
    chosen: bool,
}

enum State {
    Waiting,
    Counting(Job),
    Counted(DriveMeasure),
    Failed(Failure),
}

fn read(result: Result<Value, Error>) -> State {
    let measured = result.map_err(Failure::from);
    match measured.and_then(|value| serde_json::from_value(value).map_err(|e| e.to_string().into())) {
        Ok(measured) => State::Counted(measured),
        Err(why) => State::Failed(why),
    }
}

fn node(account: &Account) -> &str {
    account.node.as_ref().map_or("", |node| node.id.as_str())
}

/// Only then there is something to agree to.
fn complete(state: &State) -> bool {
    matches!(state, State::Counted(m) if m.over.is_empty() && m.problem.is_empty())
}

fn limits(i18n: &I18n, limits: &DriveLimits) -> String {
    let args =
        [("entries", limits.entries.into()), ("depth", limits.depth.into()), ("size", size(i18n, limits.size).into())];
    i18n.tf("drive-whole-limits", &args)
}

impl Screen {
    /// Only counts. The user is asked in [`Screen::whole_folder`].
    pub(super) fn count(&mut self, ui: &Ui, cx: &Cx, account: &Account, path: Vec<String>, folder: String) {
        self.error.clear();
        let (id, node) = (account.id.clone(), node(account).to_owned());
        let state = State::Counting(cx.call(ui, Call::DriveMeasure { id: id.clone(), path: path.clone() }));
        let (files, folders) = (Vec::new(), vec![(path, state)]);
        self.whole = Some(Whole { account: id, node, folder, files, folders, chosen: false });
    }

    /// The same for several folders. The files begin together with them.
    pub(super) fn count_chosen(
        &mut self,
        ui: &Ui,
        account: &Account,
        files: Vec<Vec<String>>,
        folders: Vec<Vec<String>>,
    ) {
        self.error.clear();
        let (id, node, folder) = (account.id.clone(), node(account).to_owned(), self.loads.folder(account));
        let folders = folders.into_iter().map(|path| (path, State::Waiting)).collect();
        self.whole = Some(Whole { account: id, node, folder, files, folders, chosen: true });
        ui.ctx().request_repaint();
    }

    /// Call it in each frame. It draws nothing if there is no question.
    pub(super) fn whole_folder(&mut self, ui: &Ui, cx: &Cx, t: &Tokens, account: &Account) {
        let busy = self.calls.of(&account.id).busy();
        let Some(whole) = &mut self.whole else { return };
        if whole.account != account.id || whole.node != node(account) {
            self.whole = None; // the same path may be another folder there
            return;
        }
        let connected = cx.view.link == Link::Connected;
        whole.count(ui, cx, connected);
        let (title, yes) = match whole.chosen {
            true => ("xfer-chosen", "drive-download"),
            false => ("drive-whole", "drive-whole-yes"),
        };
        let (title, yes, cancel) = (cx.t(title), cx.t(yes), cx.t("files-cancel"));
        let can = whole.can() && connected && !busy;
        let id = format!("drive whole folder {}", account.id);
        let question = Question { id: &id, title: &title, yes: &yes, cancel: &cancel, can };
        let taildrop = account.taildrop.as_ref().map_or("", |taildrop| taildrop.folder.as_str());
        let answer = question.ask(ui.ctx(), t, |ui| match whole.chosen {
            true => chosen(ui, cx, t, whole, taildrop),
            false => content(ui, cx, t, whole, taildrop),
        });
        match answer {
            None => {}
            Some(false) => self.whole = None,
            Some(true) => {
                if let Some(whole) = self.whole.take() {
                    if whole.chosen {
                        self.browser.select.clear();
                    }
                    let id = whole.account.clone();
                    if let Some(call) = whole.call() {
                        self.call(ui, cx, &id, call);
                    }
                }
            }
        }
    }
}

impl Whole {
    /// Takes the answer that has come, and asks about the next folder.
    fn count(&mut self, ui: &Ui, cx: &Cx, connected: bool) {
        for (_, state) in &mut self.folders {
            let State::Counting(job) = state else { continue };
            let Some(result) = job.take() else { return };
            *state = read(result);
        }
        let next = self.folders.iter_mut().find(|(_, state)| matches!(state, State::Waiting));
        if let Some((path, state)) = next.filter(|_| connected) {
            let call = Call::DriveMeasure { id: self.account.clone(), path: path.clone() };
            *state = State::Counting(cx.call(ui, call));
            ui.ctx().request_repaint(); // the answer may be there at once
        }
    }

    /// All is known, and there is something to download. What cannot be
    /// downloaded does not stop the others.
    fn can(&self) -> bool {
        let open = |state: &State| matches!(state, State::Waiting | State::Counting(_));
        let some = !self.files.is_empty() || self.folders.iter().any(|(_, state)| complete(state));
        some && !self.folders.iter().any(|(_, state)| open(state))
    }

    /// For exactly what the question has shown.
    fn call(self) -> Option<Call> {
        let Whole { account: id, folder, files, folders, chosen, .. } = self;
        let folders = folders.into_iter().filter(|(_, state)| complete(state));
        let mut folders = folders.filter_map(|(path, state)| match state {
            State::Counted(measured) => Some(DriveDownloadItem { path, tree: Some(measured.tree) }),
            _ => None,
        });
        if !chosen {
            let DriveDownloadItem { path, tree } = folders.next()?;
            return Some(Call::DriveDownload { id, path, folder, tree });
        }
        let files = files.into_iter().map(|path| DriveDownloadItem { path, tree: None });
        Some(Call::DriveDownloadAll { id, folder, items: files.chain(folders).collect() })
    }
}

/// Where all of it goes.
fn to(ui: &mut Ui, i18n: &I18n, whole: &Whole, taildrop: &str) {
    let folder = if whole.folder.is_empty() { taildrop } else { &whole.folder };
    let folder = if folder.is_empty() { i18n.t("files-folder-unknown") } else { folder.to_owned() };
    ui.add(Label::new(i18n.tf("drive-whole-to", &[("folder", folder.into())])).wrap());
}

/// What is in one folder, in words.
fn found(i18n: &I18n, tree: &DriveTree) -> Vec<String> {
    let args = [("files", tree.files.into()), ("folders", tree.folders.into()), ("size", size(i18n, tree.size).into())];
    let mut all = vec![i18n.tf("drive-whole-found", &args)];
    for (id, count) in [("drive-whole-skipped", tree.skipped), ("drive-whole-unlisted", tree.unlisted)] {
        if count > 0 {
            all.push(i18n.tf(id, &[("count", count.into())]));
        }
    }
    all
}

/// The same for what was chosen. What cannot be downloaded is first.
fn chosen(ui: &mut Ui, cx: &Cx, t: &Tokens, whole: &Whole, taildrop: &str) {
    let i18n = cx.i18n;
    let words = |ui: &mut Ui, text: String| _ = ui.add(Label::new(text).wrap());
    let failed = |state: &State| !complete(state) && !matches!(state, State::Waiting | State::Counting(_));
    let count = whole.folders.iter().filter(|(_, state)| failed(state)).count();
    if count > 0 {
        parts::status(ui, t, Tone::Bad, &i18n.tf("xfer-chosen-without", &[("count", count.into())]));
    }
    if !whole.files.is_empty() {
        words(ui, i18n.tf("xfer-chosen-files", &[("count", whole.files.len().into())]));
    }
    let mut known = None;
    let first = whole.folders.iter().filter(|(_, state)| failed(state));
    let rest = whole.folders.iter().filter(|(_, state)| !failed(state));
    for (n, (path, state)) in first.chain(rest).enumerate() {
        let name = path.last().map_or("", String::as_str);
        ui.push_id(n, |ui| {
            ui.separator();
            super::super::name(ui, t, name);
            let bad = |ui: &mut Ui, line: &str, info: &str| short(ui, t, i18n, (name, Tone::Bad), line, info);
            match state {
                State::Waiting => parts::hint(ui, t, &i18n.t("drive-queued")),
                State::Counting(_) => parts::waiting(ui, &i18n.t("drive-whole-counting")),
                State::Failed(why) => bad(ui, &why.reason(i18n), ""),
                State::Counted(m) if !m.problem.is_empty() => {
                    let (title, help) = problem(i18n, &m.problem);
                    bad(ui, &title, [help, m.reason.clone()].join("\n").trim());
                }
                State::Counted(m) if !m.over.is_empty() => bad(ui, &i18n.t("drive-whole-over"), ""),
                State::Counted(m) => {
                    known = Some(&m.limits);
                    found(i18n, &m.tree).iter().for_each(|line| parts::hint(ui, t, line));
                }
            }
        });
    }
    ui.separator();
    to(ui, i18n, whole, taildrop);
    words(ui, i18n.t("xfer-chosen-new"));
    if let Some(known) = known {
        words(ui, limits(i18n, known));
    }
}

fn content(ui: &mut Ui, cx: &Cx, t: &Tokens, whole: &Whole, taildrop: &str) {
    let i18n = cx.i18n;
    let words = |ui: &mut Ui, text: String| _ = ui.add(Label::new(text).wrap());
    let Some((path, state)) = whole.folders.first() else { return };
    small(ui, t, &path.join(" / "));
    let measured = match state {
        State::Waiting | State::Counting(_) => return parts::waiting(ui, &i18n.t("drive-whole-counting")),
        State::Failed(why) => return why.show(ui, cx),
        State::Counted(measured) => measured,
    };
    if !measured.problem.is_empty() {
        let (title, help) = problem(i18n, &measured.problem);
        for text in [title, help].into_iter().filter(|text| !text.is_empty()) {
            words(ui, text);
        }
        return small(ui, t, &measured.reason);
    }
    if !measured.over.is_empty() {
        words(ui, i18n.t("drive-whole-over"));
        return words(ui, limits(i18n, &measured.limits));
    }
    found(i18n, &measured.tree).into_iter().for_each(|text| words(ui, text));
    to(ui, i18n, whole, taildrop);
    words(ui, i18n.t("drive-whole-new"));
    words(ui, limits(i18n, &measured.limits));
}

/// What is saved so far, or was in the end.
pub(super) fn progress(i18n: &I18n, saved: &DriveSaved, loaded: i64, over: bool) -> Vec<String> {
    if saved.all_folders == 0 {
        return vec![i18n.t(if over { "drive-whole-nothing" } else { "drive-whole-counting" })];
    }
    let args = [
        ("files", saved.files.into()),
        ("all-files", saved.all_files.into()),
        ("folders", saved.folders.into()),
        ("all-folders", saved.all_folders.into()),
    ];
    let mut lines = vec![i18n.tf("drive-whole-saved", &args)];
    if over {
        lines[0] = format!("{} · {}", lines[0], size(i18n, loaded));
    }
    for (id, count) in [
        ("drive-whole-left-out", saved.skipped),
        ("drive-whole-failed", saved.failed),
        ("drive-whole-unread", saved.unlisted),
    ] {
        if count > 0 {
            lines.push(i18n.tf(id, &[("count", count.into())]));
        }
    }
    lines
}

/// The same on the list of downloads, and where it is.
pub(super) fn show(ui: &mut Ui, cx: &Cx, t: &Tokens, file: &str, lines: &[String], saved: &str) {
    for line in lines {
        short(ui, t, cx.i18n, (file, Tone::Info), line, "");
    }
    if !saved.is_empty() {
        short(ui, t, cx.i18n, (file, Tone::Info), saved, "");
    }
}

#[cfg(test)]
mod tests {
    use serde_json::json;
    use tailsocks_backend::protocol::{DownloadState, Drive, DriveDownload};

    use super::super::super::super::nodes::testing::{Window, account};
    use super::super::{Place, Tab};
    use super::*;

    fn with_drive(downloads: Vec<DriveDownload>) -> Account {
        Account { drive: Some(Drive { downloads, ..Drive::default() }), ..account(0) }
    }

    fn opened(path: &[&str]) -> Screen {
        let path = path.iter().map(|name| (*name).to_owned()).collect();
        let place = Place { account: "a1".into(), node: "self".into(), path, after: None };
        Screen { open: true, place, ..Screen::default() }
    }

    fn window(a: Account) -> Window {
        let mut window = Window::new(vec![a]);
        window.size = eframe::egui::vec2(500.0, 1200.0);
        window
    }

    fn answer(window: &Window, value: Value) {
        window.fake.answers.lock().unwrap().push(Ok(value));
    }

    fn calls(window: &Window) -> Vec<Value> {
        window.fake.calls.lock().unwrap().drain(..).map(|call| serde_json::to_value(&call).unwrap()).collect()
    }

    fn measured() -> Value {
        json!({
            "tree": {"files": 12, "folders": 3, "size": 1500, "skipped": 4, "unlisted": 5},
            "limits": {"depth": 20, "entries": 5000, "size": 2_000_000_000_000_i64},
        })
    }

    #[test]
    fn a_folder_is_counted_then_asked_about_and_only_then_downloaded() {
        let (mut screen, mut window) = (opened(&["nas", "docs"]), window(with_drive(vec![])));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        answer(&window, json!({"entries": []}));
        window.settle(&mut draw);
        calls(&window);
        answer(&window, measured());
        window.click("Download…", &mut draw);
        let count = json!({"method": "drive.measure", "params": {"id": "a1", "path": ["nas", "docs"]}});
        assert_eq!(calls(&window), std::slice::from_ref(&count), "nothing is downloaded yet");
        for text in ["Files: 12", "folders: 3", "1.5 kB", ": 4", ": 5", "5000", "20"] {
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
        }
        window.click("Cancel", &mut draw);
        assert!(!window.shows("Files: 12") && calls(&window).is_empty());

        answer(&window, measured());
        window.click("Download…", &mut draw);
        window.click("Download folder", &mut draw);
        let tree = measured()["tree"].clone();
        let params = json!({"id": "a1", "path": ["nas", "docs"], "tree": tree});
        assert_eq!(calls(&window), [count, json!({"method": "drive.download", "params": params})]);
    }

    #[test]
    fn what_could_not_be_counted_cannot_be_downloaded() {
        let part = json!({"files": 1, "folders": 1, "size": 1});
        let limits = measured()["limits"].clone();
        for (value, text) in [
            (json!({"tree": part, "limits": limits, "over": "size"}), "more than"),
            (json!({"tree": part, "limits": limits, "problem": "offline", "reason": "its words"}), "its words"),
            (json!("no measure"), "expected struct"),
        ] {
            let (mut screen, mut window) = (opened(&["nas", "docs"]), window(with_drive(vec![])));
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
            answer(&window, json!({"entries": []}));
            window.settle(&mut draw);
            answer(&window, value);
            window.click("Download…", &mut draw);
            assert!(window.shows(text) && !window.shows("Files: 1"), "{text}: {:?}", window.texts());
            calls(&window);
            window.click("Download folder", &mut draw);
            assert!(calls(&window).is_empty(), "{text}");
        }
    }

    #[test]
    fn a_device_is_no_folder_and_another_network_ends_the_question() {
        let (mut screen, mut one) = (opened(&["nas"]), window(with_drive(vec![])));
        answer(&one, json!({"entries": [{"name": "docs", "folder": true, "size": -1}]}));
        one.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(one.shows("docs") && !one.shows("Download…"), "{:?}", one.texts());

        let (mut screen, mut window) = (opened(&["nas", "docs"]), window(with_drive(vec![])));
        answer(&window, json!({"entries": []}));
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        answer(&window, measured());
        window.click("Download…", &mut |ui, cx| screen.ui(ui, cx));
        assert!(window.shows("Files: 12"));
        window.change(|a| a.node.as_mut().unwrap().id = "another".into());
        window.settle(&mut |ui, cx| screen.ui(ui, cx));
        assert!(!window.shows("Files: 12") && screen.whole.is_none());
    }

    #[test]
    fn says_exactly_what_was_saved_and_counts_again_before_the_next_try() {
        let tree =
            DriveSaved { all_files: 9, all_folders: 3, files: 2, folders: 3, skipped: 4, failed: 1, unlisted: 5 };
        let canceled = DriveDownload {
            id: "D1".into(),
            path: ["nas", "docs"].map(str::to_owned).to_vec(),
            folder: "/chosen".into(),
            size: 9000,
            loaded: 1500,
            state: DownloadState::Canceled,
            saved: "/chosen/docs (1)".into(),
            tree: Some(tree.clone()),
            ..DriveDownload::default()
        };
        let mut screen = Screen { tab: Tab::Downloads, ..opened(&[]) };
        let mut window = window(with_drive(vec![canceled]));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        for text in ["files 2 of 9", "folders 3 of 3", "1.5 kB", ": 4", ": 1", ": 5", "/chosen/docs (1)"] {
            assert!(window.shows(text), "no {text:?}: {:?}", window.texts());
        }
        answer(&window, measured());
        window.click("Try again", &mut draw);
        let count = json!({"method": "drive.measure", "params": {"id": "a1", "path": ["nas", "docs"]}});
        assert_eq!(calls(&window), [count]);
        window.click("Download folder", &mut draw);
        assert_eq!(calls(&window)[0]["params"]["folder"], "/chosen");

        let i18n = I18n::new(Some("en"));
        let none = DriveSaved::default();
        assert_ne!(progress(&i18n, &none, 0, true), progress(&i18n, &none, 0, false));
        assert!(!progress(&i18n, &tree, 1500, false)[0].contains("1.5 kB"), "a part of a file is not saved yet");
    }

    #[test]
    fn the_question_and_the_numbers_fit() {
        let long = "a-very-long-name-".repeat(60);
        let canceled = DriveDownload {
            id: "D1".into(),
            path: vec![long.clone(), long.clone()],
            state: DownloadState::Canceled,
            saved: format!("/files/{long}"),
            tree: Some(DriveSaved {
                all_files: 5000,
                all_folders: 5000,
                skipped: 1,
                failed: 1,
                unlisted: 1,
                ..DriveSaved::default()
            }),
            ..DriveDownload::default()
        };
        for (at, mut window) in Window::all(&[with_drive(vec![canceled])]) {
            let mut screen = Screen { tab: Tab::Downloads, ..opened(&[]) };
            window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            let mut screen = opened(&["nas", &long]);
            answer(&window, json!({"entries": []}));
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            assert!(seen.contains(&window.i18n.t("drive-whole-count")), "{at}: {seen:?}");
            answer(&window, measured());
            let button = window.i18n.t("drive-whole-count");
            window.click(&button, &mut |ui, cx| screen.ui(ui, cx));
            for id in ["drive-whole-yes", "files-cancel"] {
                assert!(window.shows(&window.i18n.t(id)), "{at}: {:?}", window.texts());
            }
        }
    }
}
