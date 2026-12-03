//! Changes what is shared: the layer says what a change would do, the person
//! agrees to exactly that, and only then it is done. If something is not so
//! any more, the person is asked again.

use eframe::egui::{Label, Ui};
use tailsocks_backend::protocol::{ServeChange, ServeEntry, ServePlan};
use tailsocks_backend::{Call, Error};

use super::super::page::{self, Question};
use super::entry;
use crate::errors::Failure;
use crate::i18n::I18n;
use crate::ui::{Cx, Job};

/// Those that [`text`] explains, so that somebody can agree to them.
const RISKS: [&str; 8] =
    ["internet", "tailnet", "service", "elsewhere", "proxy", "certificate", "service_certificate", "replaces"];

#[derive(Default)]
enum Step {
    #[default]
    None,
    Planning(Job),
    Asking(ServePlan),
    Applying(Job),
}

#[derive(Default)]
pub struct Flow {
    change: ServeChange,
    step: Step,
    /// It was not as in the plan, so this is the next try.
    again: bool,
    pub error: Failure,
}

/// Whether the person has to agree. It is always so if something opens.
fn asks(change: &ServeChange, plan: &ServePlan, again: bool) -> bool {
    let opens = !plan.risks.is_empty() || !plan.opens.is_empty() || !plan.advertises.is_empty();
    again || opens || matches!(change.action.as_str(), "remove_all" | "service_remove")
}

/// The messages of the question and of its "yes".
fn question(change: &ServeChange, plan: &ServePlan) -> [&'static str; 2] {
    match () {
        _ if plan.risks.iter().any(|risk| risk == "internet") => ["serve-ask-internet", "serve-ask-internet-yes"],
        _ if !plan.opens.is_empty() || !plan.risks.is_empty() => ["serve-ask-tailnet", "serve-ask-tailnet-yes"],
        _ if matches!(change.action.as_str(), "change" | "forget") => ["serve-ask-change", "serve-ask-change-yes"],
        _ => ["serve-ask-stop", "serve-ask-stop-yes"],
    }
}

/// All that it says: first what opens and for whom, each with its address.
fn text(i18n: &I18n, plan: &ServePlan) -> Vec<String> {
    let line = |id: &str, e: &ServeEntry| {
        i18n.tf(id, &[("address", e.address.as_str().into()), ("target", entry::target(i18n, e).into())])
    };
    let opens = plan.opens.iter().map(|e| {
        let id = if e.internet { "serve-ask-opens-internet" } else { "serve-ask-opens-tailnet" };
        line(id, e)
    });
    let closes = plan.closes.iter().map(|e| line("serve-ask-closes", e));
    let named = |id: &'static str, names: &[String]| -> Vec<String> {
        names.iter().map(|name| i18n.tf(id, &[("name", name.as_str().into())])).collect()
    };
    let services = named("svc-ask-on", &plan.advertises).into_iter().chain(named("svc-ask-off", &plan.withdraws));
    let risks = plan.risks.iter().map(|risk| {
        let args = [("proxy", plan.proxy.as_str().into())];
        i18n.tf(&format!("serve-risk-{risk}"), &args)
    });
    opens.chain(closes).chain(services).chain(risks).collect()
}

impl Flow {
    /// Something goes on that must not be left.
    pub fn busy(&self) -> bool {
        matches!(self.step, Step::Planning(_) | Step::Applying(_))
    }

    pub fn start(&mut self, ui: &Ui, cx: &Cx, change: ServeChange) {
        if matches!(self.step, Step::None) {
            let step = Step::Planning(cx.call(ui, Call::ServePlan(change.clone().into())));
            *self = Flow { change, step, ..Flow::default() };
        }
    }

    fn apply(&mut self, ui: &Ui, cx: &Cx, plan: &ServePlan) {
        let (change, etag, accept) = (self.change.clone().into(), plan.etag.clone(), plan.risks.clone());
        self.step = Step::Applying(cx.call(ui, Call::ServeApply { change, etag, accept }));
    }

    /// Takes the answers. After a call that may have changed something it
    /// returns the change, if all of it was done.
    pub fn update(&mut self, ui: &Ui, cx: &Cx) -> Option<Option<ServeChange>> {
        match &self.step {
            Step::Planning(job) => {
                let answer = job.take()?;
                self.step = Step::None;
                match answer.map(serde_json::from_value::<ServePlan>) {
                    Err(error) => self.error = error.into(),
                    Ok(Err(_)) => self.error = cx.t("serve-unclear").into(),
                    Ok(Ok(plan)) if !plan.risks.iter().all(|risk| RISKS.contains(&risk.as_str())) => {
                        self.error = cx.t("serve-risk-unknown").into();
                    }
                    Ok(Ok(plan)) if asks(&self.change, &plan, self.again) => self.step = Step::Asking(plan),
                    Ok(Ok(plan)) => self.apply(ui, cx, &plan),
                }
                None
            }
            Step::Applying(job) => {
                let answer = job.take()?;
                self.step = Step::None;
                match answer {
                    Ok(_) => Some(Some(self.change.clone())),
                    Err(Error { code, .. }) if code == "serve_changed" => {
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
            Step::None | Step::Asking(_) => None,
        }
    }

    /// The question. Call it in each frame.
    pub fn ask(&mut self, ui: &Ui, cx: &Cx) {
        let Step::Asking(plan) = &self.step else { return };
        let [title, yes] = question(&self.change, plan).map(|id| cx.t(id));
        let cancel = cx.t("settings-cancel");
        let id = format!("serve {}", self.change.id);
        let question = Question { id: &id, title: &title, yes: &yes, cancel: &cancel, can: true };
        let mut lines = text(cx.i18n, plan);
        if self.again {
            lines.insert(0, cx.t("serve-ask-again"));
        }
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            for line in &lines {
                ui.add(Label::new(line.as_str()).wrap());
            }
        });
        match answer {
            Some(true) => {
                let plan = plan.clone();
                self.apply(ui, cx, &plan);
            }
            Some(false) => self.step = Step::None,
            None => {}
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn plan(risks: &[&str], opens: usize) -> ServePlan {
        let open = ServeEntry {
            address: "https://pc.example.ts.net/".into(),
            kind: "proxy".into(),
            target: "http://localhost:3000".into(),
            internet: risks.contains(&"internet"),
            ..ServeEntry::default()
        };
        ServePlan {
            risks: risks.iter().map(|risk| (*risk).to_owned()).collect(),
            opens: vec![open; opens],
            proxy: "socks5://proxy.lan:1".into(),
            ..ServePlan::default()
        }
    }

    #[test]
    fn what_opens_is_always_asked() {
        let change = |action: &str| ServeChange { action: action.into(), ..ServeChange::default() };
        assert!(!asks(&change("remove"), &plan(&[], 0), false));
        assert!(asks(&change("remove"), &plan(&[], 0), true), "something else has changed");
        assert!(asks(&change("remove_all"), &plan(&[], 0), false));
        assert!(asks(&change("service_remove"), &plan(&[], 0), false));
        let offers = ServePlan { advertises: vec!["svc:web".into()], ..ServePlan::default() };
        assert!(asks(&change("service_on"), &offers, false));
        assert!(asks(&change("remove"), &plan(&[], 1), false));
        assert!(asks(&change("remove"), &plan(&["tailnet"], 0), false));
    }

    #[test]
    fn the_question_names_the_internet_and_the_exact_address() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for risk in RISKS {
                assert!(i18n.has(&format!("serve-risk-{risk}")), "{language}: {risk}");
            }
            let names = |name: &str| vec![name.to_owned()];
            let all = ServePlan { advertises: names("svc:web"), withdraws: names("svc:db"), ..plan(&RISKS, 1) };
            let text = text(&i18n, &all).join("\n");
            let parts = ["https://pc.example.ts.net/", "http://localhost:3000", "socks5://proxy.lan:1", "Funnel"];
            for part in parts.into_iter().chain(["svc:web", "svc:db"]) {
                assert!(text.contains(part), "{language}: no {part} in {text}");
            }
            let remove = ServeChange { action: "remove".into(), ..ServeChange::default() };
            assert_eq!(question(&remove, &all)[0], "serve-ask-internet");
            assert_eq!(question(&remove, &plan(&["tailnet"], 1))[0], "serve-ask-tailnet");
            assert_eq!(question(&remove, &plan(&[], 0))[0], "serve-ask-stop");
            let forget = ServeChange { action: "forget".into(), ..remove };
            assert_eq!(question(&forget, &all)[0], "serve-ask-internet");
            assert_eq!(question(&forget, &plan(&[], 0))[0], "serve-ask-change");
        }
    }
}
