//! Saves a certificate and its private key. The person first chooses a place
//! and is then asked. The layer writes the file, so the key is never here.

use eframe::egui::{Label, Ui};
use tailsocks_backend::Call;

use super::super::page::{self, Question};
use super::super::settings::rows::{self, Words};
use crate::design::Tone;
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::system::{Pick, Picked, System, Task};
use crate::ui::{Cx, Job};

const NAME: &str = "certificate.pem";

/// For which name of which account, and where.
#[derive(Clone, Default)]
struct Export {
    id: String,
    name: String,
    path: String,
}

#[derive(Default)]
enum Step {
    #[default]
    None,
    Choosing(Task<Picked>),
    Asking,
    Saving(Job),
}

#[derive(Default)]
pub struct Flow {
    system: System,
    export: Export,
    step: Step,
    /// The name and the path of the last one.
    saved: Option<Export>,
    error: Failure,
}

fn text(i18n: &I18n, export: &Export) -> Vec<String> {
    let args = [("name", export.name.as_str().into()), ("path", export.path.as_str().into())];
    ["serve-cert-ask-what", "serve-cert-ask-key", "serve-cert-ask-new"].map(|id| i18n.tf(id, &args)).to_vec()
}

impl Flow {
    pub fn with(system: System) -> Flow {
        Flow { system, ..Flow::default() }
    }

    pub fn busy(&self) -> bool {
        matches!(self.step, Step::Choosing(_) | Step::Saving(_))
    }

    pub fn start(&mut self, ui: &Ui, id: &str, name: &str) {
        if matches!(self.step, Step::None) {
            let export = Export { id: id.to_owned(), name: name.to_owned(), path: String::new() };
            let step = Step::Choosing((self.system.pick)(ui.ctx(), Pick::Save(NAME)));
            *self = Flow { export, step, ..Flow::with(self.system) };
        }
    }

    /// What became of it, and the question. Call it in each frame.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        match &self.step {
            Step::Choosing(task) => {
                if let Some(picked) = task.take() {
                    self.step = Step::None;
                    self.picked(cx, picked);
                }
            }
            Step::Saving(job) => {
                if let Some(answer) = job.take() {
                    self.step = Step::None;
                    match answer {
                        Ok(_) => self.saved = Some(self.export.clone()),
                        Err(error) => self.error = error.into(),
                    }
                }
            }
            Step::None | Step::Asking => {}
        }
        rows::result(ui, cx, "cert", matches!(self.step, Step::Saving(_)).then_some("serve-cert-saving"), &self.error);
        if let Some(saved) = &self.saved {
            let words = Words::new(cx, "serve-cert-saved", &["serve-cert-saved-hint"]);
            rows::problem(ui, cx, "cert saved", &words.state(Tone::Good, saved.path.clone()));
        }
        self.ask(ui, cx);
    }

    fn picked(&mut self, cx: &Cx, picked: Picked) {
        let path = match picked {
            Picked::Canceled => return,
            Picked::NoDialog => {
                self.error = cx.t("backup-no-dialog").into();
                return;
            }
            Picked::Paths(paths) => paths.into_iter().next(),
        };
        // Another path than the chosen one would be wrong.
        match path.map(|path| path.into_os_string().into_string()) {
            Some(Ok(path)) => (self.export.path, self.step) = (path, Step::Asking),
            Some(Err(_)) => self.error = cx.t("serve-cert-bad-path").into(),
            None => {}
        }
    }

    fn ask(&mut self, ui: &Ui, cx: &Cx) {
        if !matches!(self.step, Step::Asking) {
            return;
        }
        let [title, yes, cancel] = ["serve-cert-ask", "serve-cert-ask-yes", "settings-cancel"].map(|id| cx.t(id));
        let can = rows::offline(cx).is_none();
        let id = format!("serve certificate {}", self.export.id);
        let question = Question { id: &id, title: &title, yes: &yes, cancel: &cancel, can };
        let lines = text(cx.i18n, &self.export);
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            for line in &lines {
                ui.add(Label::new(line.as_str()).wrap());
            }
        });
        match answer {
            Some(true) => {
                let Export { id, name, path } = self.export.clone();
                self.step = Step::Saving(cx.call(ui, Call::ServeCert { id, name, path }));
            }
            Some(false) => self.step = Step::None,
            None => {}
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_question_names_the_key_the_file_and_the_name() {
        let export = Export { id: "a1".into(), name: "pc.example.ts.net".into(), path: "/home/me/c.pem".into() };
        for language in ["en", "ru"] {
            let text = text(&I18n::new(Some(language)), &export).join("\n");
            for part in ["pc.example.ts.net", "/home/me/c.pem", "Let's Encrypt", "exit node"] {
                assert!(text.contains(part), "{language}: no {part} in {text}");
            }
        }
    }
}
