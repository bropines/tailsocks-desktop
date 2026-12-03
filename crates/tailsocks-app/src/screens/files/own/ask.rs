//! Changes which folders are shared: the layer says what a change would open,
//! the person agrees to exactly that, and only then it is done. What closes
//! something is done at once, unless it also forgets something.

use eframe::egui::{Label, RichText, Ui};
use tailsocks_backend::protocol::{DriveAccess, DriveShare, DriveShareChange, DriveSharePlan};
use tailsocks_backend::{Call, Error};

use super::super::super::page::{self, Question};
use crate::design::Tone;
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

#[derive(Default)]
enum Step {
    #[default]
    None,
    Planning(Job),
    Asking(DriveSharePlan),
    /// It asks if it may forget what was agreed to.
    Forgetting,
    Applying(Job),
}

#[derive(Default)]
pub struct Flow {
    change: DriveShareChange,
    step: Step,
    /// It was not as in the plan, so this is the next try.
    again: bool,
    pub error: Failure,
}

/// What must be said about a folder. Each has a message of its own, and one
/// with "-info" that says more.
pub fn warnings(share: &DriveShare) -> Vec<&'static str> {
    let all = [
        (share.home, "own-warn-home"),
        (share.system, "own-warn-system"),
        (share.data, "own-warn-data"),
        (share.read_only, "own-warn-read-only"),
    ];
    all.into_iter().filter_map(|(is_so, id)| is_so.then_some(id)).collect()
}

/// Who may use a folder now, in one line.
pub fn access(i18n: &I18n, a: &DriveAccess) -> (Tone, String) {
    if !a.problem.is_empty() {
        return (Tone::Unknown, i18n.tf("own-access-unknown", &[("reason", a.problem.as_str().into())]));
    }
    let args = [("write", a.write.into()), ("read", a.read.into()), ("unchecked", a.unchecked.into())];
    let (tone, id) = match (a.write, a.read, a.unchecked) {
        (_, _, 1..) => (Tone::Unknown, "own-access-part"),
        (0, 0, 0) => (Tone::Idle, "own-access-none"),
        (0, ..) => (Tone::Info, "own-access-some"),
        _ => (Tone::Warn, "own-access-some"),
    };
    (tone, i18n.tf(id, &args))
}

/// Those that are named, each in its own line.
pub fn devices(i18n: &I18n, a: &DriveAccess) -> Vec<String> {
    let mut all: Vec<_> = a
        .devices
        .iter()
        .map(|device| {
            let name = match device.user.as_str() {
                "" => device.name.clone(),
                user => format!("{} ({user})", device.name),
            };
            i18n.tf(if device.write { "own-device-write" } else { "own-device-read" }, &[("name", name.into())])
        })
        .collect();
    let more = (a.read + a.write).saturating_sub(a.devices.len() as u64);
    all.extend((more > 0).then(|| i18n.tf("own-device-more", &[("count", more.into())])));
    all
}

/// All that the question says about one folder. The first one is the folder,
/// and the others are warnings if their flag is set.
fn about(i18n: &I18n, share: &DriveShare) -> Vec<(bool, String)> {
    let args = [("name", share.name.as_str().into()), ("path", share.path.as_str().into())];
    let mut all = vec![(false, i18n.tf("own-ask-folder", &args))];
    if !share.real.is_empty() {
        all.push((true, i18n.tf("own-real", &[("path", share.real.as_str().into())])));
    }
    all.extend(warnings(share).into_iter().map(|id| (true, i18n.t(&format!("{id}-info")))));
    match share.state.as_str() {
        "gone" => all.push((true, i18n.t("own-ask-gone"))),
        "denied" => all.push((true, i18n.tf("own-ask-denied", &[("reason", share.reason.as_str().into())]))),
        "silent" => all.push((true, i18n.t("own-ask-silent"))),
        _ => {}
    }
    match &share.access {
        Some(a) => {
            all.push((a.write > 0, access(i18n, a).1));
            all.extend(devices(i18n, a).into_iter().map(|device| (false, device)));
        }
        None => all.push((false, i18n.t("own-access-not-asked"))),
    }
    all
}

/// All of the question: first what opens and for whom, and then what is true
/// of every shared folder.
fn text(i18n: &I18n, plan: &DriveSharePlan) -> Vec<(bool, String)> {
    let mut all: Vec<_> = plan.opens.iter().flat_map(|share| about(i18n, share)).collect();
    if plan.shields_up {
        all.push((false, i18n.t("own-shields-info")));
    }
    all.push((true, i18n.t("own-ask-change")));
    all.extend(["own-ask-rules", "own-ask-links", "own-info-when"].map(|id| (false, i18n.t(id))));
    all
}

impl Flow {
    /// Something goes on that must not be left.
    pub fn busy(&self) -> bool {
        matches!(self.step, Step::Planning(_) | Step::Applying(_))
    }

    pub fn start(&mut self, ui: &Ui, cx: &Cx, change: DriveShareChange) {
        if !matches!(self.step, Step::None) {
            return;
        }
        let closes = matches!(change.action.as_str(), "off" | "remove" | "read_only");
        *self = Flow { change, ..Flow::default() };
        if closes {
            self.apply(ui, cx, String::new());
        } else {
            self.step = Step::Planning(cx.call(ui, Call::DriveSharePlan(self.change.clone())));
        }
    }

    /// Closes something after a question that says what is lost.
    pub fn forget(&mut self, ui: &Ui, change: DriveShareChange) {
        if matches!(self.step, Step::None) {
            *self = Flow { change, step: Step::Forgetting, ..Flow::default() };
            ui.ctx().request_repaint();
        }
    }

    fn apply(&mut self, ui: &Ui, cx: &Cx, token: String) {
        let change = self.change.clone();
        self.step = Step::Applying(cx.call(ui, Call::DriveShareApply { change, token }));
    }

    /// Takes the answers. After a call that may have changed something it
    /// returns the change, if all of it was done.
    pub fn update(&mut self, ui: &Ui, cx: &Cx) -> Option<Option<DriveShareChange>> {
        match &self.step {
            Step::Planning(job) => {
                let answer = job.take()?;
                self.step = Step::None;
                match answer.map(serde_json::from_value::<DriveSharePlan>) {
                    Err(error) => self.error = error.into(),
                    Ok(Err(_)) => self.error = cx.t("serve-unclear").into(),
                    Ok(Ok(plan)) if !plan.opens.is_empty() || self.again => self.step = Step::Asking(plan),
                    Ok(Ok(plan)) => self.apply(ui, cx, plan.token),
                }
                None
            }
            Step::Applying(job) => {
                let answer = job.take()?;
                self.step = Step::None;
                match answer {
                    Ok(_) => Some(Some(self.change.clone())),
                    Err(Error { code, .. }) if code == "drive_changed" => {
                        let change = self.change.clone();
                        self.start(ui, cx, change);
                        self.again = true;
                        Some(None)
                    }
                    Err(error) => {
                        self.error = error.into();
                        Some(None)
                    }
                }
            }
            Step::None | Step::Asking(_) | Step::Forgetting => None,
        }
    }

    /// The question. Call it in each frame.
    pub fn ask(&mut self, ui: &Ui, cx: &Cx) {
        let (title, yes, mut lines, token) = match &self.step {
            Step::Asking(plan) => ("own-ask", "own-ask-yes", text(cx.i18n, plan), plan.token.clone()),
            Step::Forgetting => {
                let lines =
                    [(true, "own-reset-ask-lost"), (false, "own-reset-ask-again"), (false, "own-reset-ask-file")];
                let lines = lines.map(|(warning, id)| (warning, cx.t(id))).to_vec();
                ("own-reset-ask", "own-reset-ask-yes", lines, String::new())
            }
            Step::None | Step::Planning(_) | Step::Applying(_) => return,
        };
        let id = format!("{title} {}", self.change.id);
        let [title, yes, cancel] = [title, yes, "settings-cancel"].map(|id| cx.t(id));
        let question = Question { id: &id, title: &title, yes: &yes, cancel: &cancel, can: true };
        if self.again {
            lines.insert(0, (true, cx.t("own-ask-again")));
        }
        let t = page::tokens(ui.ctx(), cx);
        let answer = question.ask(ui.ctx(), &t, |ui| {
            for (warning, line) in &lines {
                let line = RichText::new(line);
                ui.add(Label::new(if *warning { line.strong() } else { line }).wrap());
            }
        });
        match answer {
            Some(true) => self.apply(ui, cx, token),
            Some(false) => self.step = Step::None,
            None => {}
        }
    }
}
