//! The services of a tailnet, and which devices may serve them. What this
//! computer serves is on the page for that.

use eframe::egui::{Id, TextEdit, Ui};
use tailsocks_backend::Call;
use tailsocks_backend::protocol::admin::{Change, Profile};
use tailsocks_backend::protocol::admin_pages::{Service, ServiceHost, ServiceHosts, ServiceParams, Services};

use super::super::super::nodes;
use super::super::super::settings::rows::{self, Words};
use super::super::asked::Asked;
use super::super::lists::{At, Entry, empty, state_width, tags};
use super::super::loaded::Loaded;
use super::super::text;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::ui::Cx;

#[derive(Default)]
pub struct Screen {
    pub list: Loaded<Services>,
    open: Option<Open>,
    /// Of a new one.
    form: Option<(String, Form)>,
}

/// The details of one service.
struct Open {
    name: String,
    rename: Option<String>,
    /// What is typed, and what the service was then.
    form: Option<(Service, Form)>,
    hosts: Asked<ServiceHosts>,
    /// The version of the list for which the devices were asked for.
    asked: Option<u64>,
}

/// The fields of a service as people type them.
#[derive(Clone, Default, PartialEq)]
struct Form {
    display: String,
    comment: String,
    ports: String,
    tags: String,
    ip: String,
}

impl Form {
    fn of(service: &Service) -> Form {
        Form {
            display: service.display.clone(),
            comment: service.comment.clone(),
            ports: service.ports.join(", "),
            tags: service.tags.join(", "),
            ip: String::new(),
        }
    }

    /// The layer checks them.
    fn params(&self) -> ServiceParams {
        ServiceParams {
            display: self.display.clone(),
            comment: self.comment.clone(),
            ports: tags(&self.ports),
            tags: tags(&self.tags),
            ip: self.ip.trim().to_owned(),
        }
    }

    fn rows(&mut self, group: &mut parts::Group, cx: &Cx, is_new: bool) {
        let mut all = vec![
            ("apages-svc-ports", &mut self.ports),
            ("admin-tags", &mut self.tags),
            ("apages-svc-display", &mut self.display),
            ("apages-svc-comment", &mut self.comment),
        ];
        if is_new {
            all.push(("apages-svc-ip", &mut self.ip));
        }
        for (id, text) in all {
            field(group, cx, id, text);
        }
    }
}

fn field(group: &mut parts::Group, cx: &Cx, id: &str, text: &mut String) {
    let info = if id == "admin-tags" { "apages-svc-tags-info".to_owned() } else { format!("{id}-info") };
    let words = Words::new(cx, id, &[info.as_str()]);
    group.custom(words.row(), rows::FIELD, |ui| {
        rows::field(ui, cx, id, TextEdit::singleline(text));
    });
}

/// The button that asks about what is typed.
fn look(group: &mut parts::Group, cx: &Cx, at: &At, can: bool) -> bool {
    let words = Words::new(cx, "admin-look", &[]).blocked(at.blocked(cx));
    group.button_if(can, words.row(), &cx.t("admin-ask-change")).clicked()
}

impl Screen {
    /// After a change, nothing that was read before is certain.
    pub fn refresh(&mut self) {
        self.list.refresh();
        self.form = None;
        if let Some(open) = &mut self.open {
            (open.form, open.rename, open.asked) = (None, None, None);
        }
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        *again |= self.list.update(ui, cx, &profile.id);
        let t = Tokens::new(cx.theme);
        let (is_list, mut back) = (self.open.is_none() && self.form.is_none(), false);
        self.list.status(ui, &t, cx, |ui| {
            if !is_list {
                back = ui.add(parts::button(&t, &cx.t("admin-back"), false)).clicked();
            }
        });
        if back {
            (self.open, self.form) = (None, None);
            ui.ctx().request_repaint();
        }
        let version = self.list.version;
        let data = self.list.data.as_ref()?;
        let at = At { profile, about: &data.list };
        if let Some(open) = &mut self.open {
            let Some(service) = data.services.iter().find(|s| s.name == open.name) else {
                parts::empty_state(ui, &t, Icon::Apps, &cx.t("admin-gone"), "", None);
                return None;
            };
            return open.ui(ui, cx, &at, (service, version), again);
        }
        if let Some((name, form)) = &mut self.form {
            let clicked = rows::group(ui, cx, "apages-svc-new", false, |group| {
                field(group, cx, "apages-svc-name", name);
                form.rows(group, cx, true);
                let can = !name.trim().is_empty() && !form.ports.trim().is_empty();
                look(group, cx, &at, can)
            });
            return clicked.then(|| Change {
                value: name.trim().to_owned(),
                service: Some(form.params()),
                ..at.change("service.create", "")
            });
        }
        if at.knows("service.create") {
            let clicked = rows::group(ui, cx, "", false, |group| {
                let words = Words::new(cx, "apages-svc-new", &["apages-svc-new-info"]).blocked(at.blocked(cx));
                group.button(words.row(), &cx.t("admin-create")).clicked()
            });
            if clicked {
                self.form = Some(Default::default());
                ui.ctx().request_repaint();
            }
        }
        let (width, mut opened) = (state_width(ui, cx, &["apages-svc-width"]), None);
        nodes::rows(ui, &t, data.services.len(), |ui, n, place| {
            let service = &data.services[n];
            let ip = service.ips.first().cloned().unwrap_or_default();
            let entry = Entry {
                id: Id::unique(("admin service", &profile.id, &service.name)),
                name: &service.name,
                columns: &[service.display.clone(), service.tags.join(", "), ip],
                state: (Tone::Plain, &ports(&service.ports)),
                state_width: width,
                chosen: None,
            };
            if entry.show(ui, &t, place) {
                opened = Some(Open {
                    name: service.name.clone(),
                    rename: None,
                    form: None,
                    hosts: Asked::default(),
                    asked: None,
                });
            }
        });
        if data.services.is_empty() {
            empty(ui, &t, cx, false);
        }
        if opened.is_some() {
            self.open = opened;
        }
        None
    }
}

impl Open {
    fn ui(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        at: &At,
        (service, version): (&Service, u64),
        again: &mut bool,
    ) -> Option<Change> {
        let t = Tokens::new(cx.theme);
        *again |= self.hosts.update() == Some(true);
        if self.asked != Some(version) {
            let call = Call::AdminServiceHosts { profile: at.profile.id.clone(), id: service.name.clone() };
            if self.hosts.ask(ui, cx, call) {
                self.asked = Some(version);
            }
        }
        let facts = [
            ("apages-svc-name", service.name.clone()),
            ("apages-svc-ips", service.ips.join(", ")),
            ("apages-svc-ports", service.ports.join(", ")),
        ];
        parts::setting_group(ui, &t, cx.i18n, &text::short(&service.name), |group| {
            for (id, line) in facts.iter().filter(|(_, line)| !line.is_empty()) {
                group.fact(Row::new(&cx.t(id)).state(Tone::Plain, line).info(line));
            }
        });
        let mut change = self.hosts_ui(ui, cx, at, service);
        rows::group(ui, cx, "admin-changes", false, |group| {
            if at.knows("service.edit") {
                // What somebody else has changed meanwhile must not come back.
                let typed = self.form.take().filter(|(was, _)| was == service);
                let (_, form) = self.form.insert(typed.unwrap_or_else(|| (service.clone(), Form::of(service))));
                form.rows(group, cx, false);
                let can = *form != Form::of(service) && !form.ports.trim().is_empty();
                if look(group, cx, at, can) {
                    let params = Some(form.params());
                    change = Some(Change { service: params, ..at.change("service.edit", &service.name) });
                }
            }
            let words = ("apages-svc-rename", "apages-svc-rename-info", "service.rename");
            let renamed = at.text(group, cx, words, (&mut self.rename, &service.name), &service.name);
            let deleted = at.button(group, cx, ("apages-svc-delete", "service.delete"), &service.name);
            change = renamed.or(deleted).or(change.take());
        });
        change
    }

    fn hosts_ui(&self, ui: &mut Ui, cx: &Cx, at: &At, service: &Service) -> Option<Change> {
        let t = Tokens::new(cx.theme);
        if self.hosts.is_busy() {
            parts::waiting(ui, &cx.t("admin-loading"));
        }
        self.hosts.show_error(ui, &t, cx);
        let data = self.hosts.data.as_ref()?;
        if data.unread > 0 {
            let words = cx.i18n.tf("admin-unread", &[("count", i64::from(data.unread).into())]);
            parts::status(ui, &t, Tone::Warn, &words);
        }
        if data.hosts.is_empty() {
            parts::hint(ui, &t, &cx.t("apages-svc-no-hosts"));
            return None;
        }
        let mut change = None;
        rows::group(ui, cx, "apages-svc-hosts", false, |group| {
            for host in &data.hosts {
                change = host_row(group, cx, at, service, host).or(change.take());
            }
        });
        change
    }
}

/// The first one, and how many more there are.
fn ports(all: &[String]) -> String {
    let first = all.first().map_or(String::new(), |first| text::short(first));
    if all.len() > 1 { format!("{first} +{}", all.len() - 1) } else { first }
}

/// Without knowing whether a device is approved, both can be asked about.
fn host_row(group: &mut parts::Group, cx: &Cx, at: &At, service: &Service, host: &ServiceHost) -> Option<Change> {
    let name = if host.name.is_empty() { &host.id } else { &host.name };
    let (tone, state) = match (host.approved, host.approval.as_str()) {
        (Some(true), _) => (Tone::Good, cx.t("apages-svc-approved")),
        (Some(false), _) => (Tone::Warn, cx.t("admin-waiting")),
        (None, "") => (Tone::Unknown, cx.t("admin-unknown")),
        (None, new) => (Tone::Unknown, text::known(cx.i18n, "approval", new)),
    };
    let words = Words::named(text::short(name)).state(tone, state).more(&host.configured).blocked(at.blocked(cx));
    let (can_approve, can_unapprove) = (host.approved != Some(true), host.approved != Some(false));
    let (approve, unapprove) = (cx.t("apages-svc-approve"), cx.t("apages-svc-unapprove"));
    let (yes, no) = ((approve.as_str(), can_approve), (unapprove.as_str(), can_unapprove));
    let clicked = rows::two_buttons(group, cx, words.row(), yes, no)?;
    let action = if clicked { "service.approve" } else { "service.unapprove" };
    at.knows(action).then(|| Change { value: host.id.clone(), ..at.change(action, &service.name) })
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::testing::{about, run};
    use super::*;

    const ACTIONS: [&str; 6] =
        ["service.create", "service.edit", "service.rename", "service.delete", "service.approve", "service.unapprove"];

    fn shown(screen: &mut Screen, writable: bool, clicks: &[&str]) -> (Vec<Value>, String) {
        let answer = json!({"list": about(&ACTIONS), "services": [{"name": "svc:web", "display": "Web",
            "comment": "old", "ips": ["100.100.1.1"], "ports": ["tcp:443"], "tags": ["tag:web"]}]});
        let (changes, window) =
            run(answer, writable, clicks, &mut |ui, cx, profile| screen.ui(ui, cx, profile, &mut false));
        (changes, window.texts().join("\n"))
    }

    fn opened(hosts: Value) -> Screen {
        let mut open = Open {
            name: "svc:web".into(),
            rename: None,
            form: None,
            hosts: Asked::default(),
            asked: Some(1), // the version of the first list
        };
        open.hosts.data = serde_json::from_value(json!({"at": 1, "hosts": hosts})).ok();
        Screen { open: Some(open), ..Screen::default() }
    }

    #[test]
    fn a_new_one_needs_a_name_and_a_port() {
        let look = "Look…: See what would change";
        let form =
            Form { ports: "443 tcp:80".into(), tags: "web".into(), ip: " 100.100.1.1 ".into(), ..Form::default() };
        for (name, form, count) in
            [("", form.clone(), 0), ("db", Form { ports: " ".into(), ..form.clone() }, 0), (" db ", form, 1)]
        {
            let mut screen = Screen { form: Some((name.into(), form)), ..Screen::default() };
            let (changes, _) = shown(&mut screen, true, &[look]);
            assert_eq!(changes.len(), count, "{name:?}");
            if count == 1 {
                let service = json!({"ports": ["443", "tcp:80"], "tags": ["web"], "ip": "100.100.1.1"});
                let want = json!({"profile": "p1", "action": "service.create", "value": "db", "service": service});
                assert_eq!(changes[0], want);
            }
        }
    }

    #[test]
    fn an_edit_has_all_fields_and_only_asks_if_something_differs() {
        let look = "Look…: See what would change";
        let mut screen = opened(json!([]));
        assert!(shown(&mut screen, true, &[look]).0.is_empty());
        let (was, form) = screen.open.as_mut().unwrap().form.as_mut().unwrap();
        form.comment = String::new();
        let was = was.clone();
        screen.list = Loaded::default();
        screen.open.as_mut().unwrap().asked = Some(1);
        let (changes, _) = shown(&mut screen, true, &[look]);
        let service = json!({"display": "Web", "ports": ["tcp:443"], "tags": ["tag:web"]});
        let want = json!({"profile": "p1", "action": "service.edit", "targets": ["svc:web"], "service": service});
        assert_eq!(changes, [want]);

        // It was another one when the user typed.
        let open = screen.open.as_mut().unwrap();
        let form = Form { comment: "typed".into(), ..Form::of(&was) };
        (open.form, open.asked) = (Some((Service { comment: "older".into(), ..was }, form)), Some(1));
        screen.list = Loaded::default();
        assert!(shown(&mut screen, true, &[look]).0.is_empty());
        assert_eq!(screen.open.unwrap().form.unwrap().1.comment, "old");
    }

    #[test]
    fn each_button_asks_about_its_action() {
        let hosts = json!([{"id": "nA", "name": "nas", "approval": "approved:auto", "approved": true},
            {"id": "nB", "approval": "not-approved", "approved": false}, {"id": "nC", "approval": "a-new-one"}]);
        let host =
            |action: &str, id: &str| json!([{"profile": "p1", "action": action, "targets": ["svc:web"], "value": id}]);
        for (click, number, want) in
            [("Remove approval", 0, host("service.unapprove", "nA")), ("Approve", 1, host("service.approve", "nB"))]
        {
            let one = Value::Array(vec![hosts[number].clone()]);
            let (changes, texts) = shown(&mut opened(one), true, &[click]);
            assert_eq!(Value::Array(changes), want, "{texts}");
        }
        let one = Value::Array(vec![hosts[2].clone()]);
        let (changes, texts) = shown(&mut opened(one.clone()), true, &["Remove approval", "Approve"]);
        assert!(changes.len() == 2 && texts.contains("a-new-one"), "{texts}");
        assert!(shown(&mut opened(one), false, &["Approve"]).0.is_empty());

        let (changes, _) = shown(&mut opened(json!([])), true, &["Look…: Delete the service"]);
        assert_eq!(changes, [json!({"profile": "p1", "action": "service.delete", "targets": ["svc:web"]})]);
    }

    #[test]
    fn many_ports_are_short() {
        let all = ["tcp:443", "tcp:80", "tcp:22"].map(str::to_owned);
        assert_eq!((ports(&[]), ports(&all[..1]), ports(&all)), ("".into(), "tcp:443".into(), "tcp:443 +2".into()));
    }

    #[test]
    fn the_devices_are_read_once_for_each_list() {
        let mut screen = opened(json!([]));
        screen.open.as_mut().unwrap().asked = None;
        let answer = json!({"list": about(&ACTIONS), "services": [{"name": "svc:web", "ports": [], "tags": []}]});
        let (_, window) = run(answer, true, &[], &mut |ui, cx, profile| screen.ui(ui, cx, profile, &mut false));
        let calls = window.fake.calls.lock().unwrap();
        let hosts = |call: &&Call| matches!(call, Call::AdminServiceHosts { id, .. } if id == "svc:web");
        assert_eq!(calls.iter().filter(hosts).count(), 1);
    }
}
