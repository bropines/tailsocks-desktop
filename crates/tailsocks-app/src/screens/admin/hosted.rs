//! What the tailnet knows about the services of an account's device, for the
//! page that shares them. The layer finds the profile for it, and asks only
//! after a click. Changes are asked about and made as in the console.

use eframe::egui::Ui;
use tailsocks_backend::protocol::admin::Change;
use tailsocks_backend::protocol::admin_hosted::{Hosted, HostedService};
use tailsocks_backend::protocol::admin_pages::ServiceParams;
use tailsocks_backend::{Account, Call};

use super::super::device::now;
use super::super::settings::rows::{self, Words};
use super::asked::Asked;
use super::{change, text};
use crate::design::parts::{self, Group};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// An answer is only for this device and these services.
#[derive(Default, PartialEq)]
struct Basis {
    pid: u32,
    state: String,
    node: String,
    names: Vec<String>,
}

/// Of one account.
#[derive(Default)]
pub struct Section {
    asked: Asked<Hosted>,
    basis: Basis,
    flow: change::Flow,
}

/// The messages of a change and its button, and the change.
type Offer = (&'static str, &'static str, Change);

/// What an admin would have to do for the service. `ports` are those that the
/// device serves, or empty if that cannot be said.
fn offers(hosted: &Hosted, account: &str, name: &str, ports: &[String]) -> Vec<Offer> {
    let Some(one) = hosted.services.iter().find(|one| one.name == name) else { return Vec::new() };
    let change = |action: &str| Change {
        profile: hosted.profile.clone(),
        action: action.to_owned(),
        account: account.to_owned(),
        ..Change::default()
    };
    let known = |action| Change { targets: vec![name.to_owned()], ..change(action) };
    let mut out = Vec::new();
    if one.state == "missing" && !ports.is_empty() {
        let service = Some(ServiceParams { ports: ports.to_vec(), ..ServiceParams::default() });
        let create = Change { value: name.to_owned(), service, ..change("service.create") };
        out.push(("svc-admin-create", "admin-create", create));
    }
    if let Some(service) = &one.service
        && !ports.is_empty()
        && !service.ports.iter().any(|port| port == "do-not-validate")
        && !(service.ports.len() == ports.len() && ports.iter().all(|port| service.ports.contains(port)))
    {
        let params = ServiceParams {
            display: service.display.clone(),
            comment: service.comment.clone(),
            ports: ports.to_vec(),
            tags: service.tags.clone(),
            ip: String::new(),
        };
        out.push(("svc-admin-ports", "admin-ask-change", Change { service: Some(params), ..known("service.edit") }));
    }
    if one.state == "waiting" {
        let approve = Change { value: hosted.node.clone(), ..known("service.approve") };
        out.push(("svc-admin-approve", "apages-svc-approve", approve));
    }
    out
}

/// What the last answer says, for the row with the button.
fn line(i18n: &I18n, hosted: &Hosted, now: i64) -> (Tone, String) {
    match () {
        _ if !hosted.profile.is_empty() => {
            let ago = text::ago(i18n, hosted.at, now);
            let args = [("profile", hosted.name.as_str().into()), ("ago", ago.into())];
            (Tone::Info, i18n.tf("svc-admin-from", &args))
        }
        _ if hosted.problems.is_empty() => (Tone::Info, i18n.t("svc-admin-no-profile")),
        _ => (Tone::Unknown, i18n.t("svc-admin-unknown")),
    }
}

impl Section {
    /// Call it in each frame of the page. Without `names` it is not known now
    /// which services there are.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, account: &Account, names: Option<Vec<String>>) {
        let node = account.node.as_ref().map_or(String::new(), |node| node.id.clone());
        let names = names.unwrap_or_else(|| self.basis.names.clone());
        let basis = Basis { pid: account.pid, state: account.state.clone(), node, names };
        if self.basis != basis || text::offline(cx) {
            (self.asked, self.basis) = (Asked::default(), basis);
        }
        self.asked.update();
        // After a change nothing that was read before is certain, also if its
        // answer was lost. It is only read again after a click.
        if self.flow.ui(ui, cx) {
            self.asked = Asked::default();
            ui.ctx().request_repaint();
        }
    }

    /// The last answer, if it is from the right profile.
    pub fn known(&self) -> Option<&Hosted> {
        self.asked.data.as_ref().filter(|hosted| !self.asked.has_failed() && !hosted.profile.is_empty())
    }

    pub fn service(&self, name: &str) -> Option<&HostedService> {
        self.known()?.services.iter().find(|service| service.name == name)
    }

    /// Only after a click, see [`Section::row`].
    pub fn ask(&mut self, ui: &Ui, cx: &Cx, account: &str) {
        let names = self.basis.names.clone();
        self.asked.ask(ui, cx, Call::AdminHosted { account: account.to_owned(), names });
    }

    /// The row with the button that asks, and what could not be asked. Returns
    /// whether it was clicked.
    pub fn row(&self, group: &mut Group, cx: &Cx) -> bool {
        let answer = self.asked.data.as_ref().filter(|_| !self.asked.has_failed());
        let (tone, line) = match answer {
            _ if self.asked.is_busy() => (Tone::Busy, cx.t("app-working")),
            _ if self.asked.has_failed() => (Tone::Bad, cx.t("admin-failed")),
            Some(hosted) => line(cx.i18n, hosted, now()),
            None => (Tone::Plain, cx.t("svc-admin-line")),
        };
        let words = Words::new(cx, "svc-admin", &["svc-admin-hint"]).state(tone, line).blocked(rows::offline(cx));
        let clicked = group.button_if(!self.asked.is_busy(), words.row(), &cx.t("svc-admin-ask")).clicked();
        for problem in answer.iter().flat_map(|hosted| &hosted.problems) {
            let words = Words::named(text::short(&problem.name));
            group.fact(words.state(Tone::Unknown, problem.error.clone()).row());
        }
        clicked
    }

    pub fn show_error(&self, ui: &mut Ui, cx: &Cx) {
        self.asked.show_error(ui, &Tokens::new(cx.theme), cx);
    }

    /// The group on the page of a service.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &str, name: &str, ports: &[String]) {
        parts::gap(ui);
        let (mut asks, mut change) = (false, None);
        let offers = self.known().map_or(Vec::new(), |hosted| offers(hosted, account, name, ports));
        let writable = self.known().is_some_and(|hosted| hosted.writable);
        let error = self.service(name).map_or(String::new(), |service| service.error.clone());
        rows::group(ui, cx, "admin-title", false, |group| {
            asks = self.row(group, cx);
            if !error.is_empty() {
                group.fact(Words::new(cx, "svc-state", &[]).state(Tone::Unknown, error).row());
            }
            let why = rows::offline(cx).or_else(|| (!writable).then(|| cx.t("admin-read-only")));
            for (title, button, offered) in offers {
                let hint = format!("{title}-hint");
                let words = Words::new(cx, title, &[hint.as_str()]).blocked(why.clone());
                if group.button(words.row(), &cx.t(button)).clicked() {
                    change = Some(offered);
                }
            }
        });
        self.show_error(ui, cx);
        let profile = self.known().map_or(String::new(), |hosted| hosted.name.clone());
        if let Some(change) = change {
            self.flow.start(ui, cx, &profile, change);
            ui.ctx().request_repaint();
        } else if asks {
            self.ask(ui, cx, account);
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{from_value, json};

    use super::*;

    fn hosted(state: &str, ports: &[&str]) -> Hosted {
        let service = json!({"name": "svc:web", "display": "Web", "comment": "c", "ports": ports, "tags": ["tag:web"]});
        let service = (!ports.is_empty()).then_some(service);
        let one = json!({"name": "svc:web", "state": state, "service": service});
        from_value(json!({"profile": "p1", "name": "Work", "at": 100, "node": "nMe", "services": [one]})).unwrap()
    }

    #[test]
    fn only_what_is_known_to_be_missing_is_offered() {
        let ours = ["tcp:443".to_owned(), "tcp:80".to_owned()];
        let of = |state: &str, ports: &[&str], ours: &[String]| -> Vec<String> {
            let all = offers(&hosted(state, ports), "a1", "svc:web", ours);
            for (title, _, change) in &all {
                assert_eq!((change.profile.as_str(), change.account.as_str()), ("p1", "a1"), "{title}");
            }
            all.into_iter().map(|(_, _, change)| change.action).collect()
        };
        assert_eq!(of("missing", &[], &ours), ["service.create"]);
        assert!(of("missing", &[], &[]).is_empty(), "it is not known which ports");
        assert_eq!(of("waiting", &["tcp:80", "tcp:443"], &ours), ["service.approve"]);
        assert_eq!(of("waiting", &["tcp:443"], &ours), ["service.edit", "service.approve"]);
        assert_eq!(of("approved", &["tcp:443"], &ours), ["service.edit"]);
        for state in ["approved", "unlisted", "", "something new"] {
            assert!(of(state, &["tcp:80", "tcp:443"], &ours).is_empty(), "{state}");
            assert!(of(state, &["do-not-validate"], &ours).is_empty(), "{state}: every port is fine");
            assert!(of(state, &[], &ours).is_empty(), "{state}");
        }
        let all = offers(&hosted("waiting", &["tcp:1"]), "a1", "svc:web", &ours);
        let (edit, approve) = (&all[0].2, &all[1].2);
        let params = edit.service.as_ref().unwrap();
        assert_eq!((params.display.as_str(), params.comment.as_str()), ("Web", "c"), "the rest stays");
        assert_eq!((&params.ports[..], &params.tags[..]), (&ours[..], &["tag:web".to_owned()][..]));
        assert_eq!((approve.value.as_str(), &approve.targets[..]), ("nMe", &["svc:web".to_owned()][..]));
        assert!(offers(&hosted("missing", &[]), "a1", "svc:other", &ours).is_empty());
    }

    #[test]
    fn says_why_nothing_is_known() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            assert_eq!(line(&i18n, &Hosted::default(), 0).1, i18n.t("svc-admin-no-profile"));
            let problem = from_value(json!({"problems": [{"name": "Work", "error": "the reason"}]})).unwrap();
            assert_eq!(line(&i18n, &problem, 0), (Tone::Unknown, i18n.t("svc-admin-unknown")));
            assert!(line(&i18n, &hosted("waiting", &[]), 160).1.contains("Work"));
        }
    }
}
