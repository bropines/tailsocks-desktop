//! The page to share something new, or to change what is shared or paused. It
//! only collects what to share: the layer checks it, and [`super::ask`] asks
//! before anything opens.

use eframe::egui::{TextEdit, Ui};
use tailsocks_backend::protocol::{HostedServices, Serve, ServeChange, ServeEntry, ServeRef};

use super::super::settings::rows::{self, Words};
use super::ports::{self, OnPort};
use super::{entry, services};
use crate::design::parts::{self, Group};
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

#[derive(Clone, Copy, Debug, Default, PartialEq)]
enum Kind {
    #[default]
    Program,
    Text,
    Redirect,
}

/// What a change replaces.
struct Old {
    from: ServeRef,
    /// The same on other ports.
    also: Vec<ServeRef>,
    kind: Kind,
    listen: String,
    /// The form does not have all of the target, so an empty one keeps it.
    short: bool,
}

#[derive(Default)]
pub struct Form {
    /// `None` for something new.
    old: Option<Old>,
    kind: Kind,
    target: String,
    text: String,
    redirect: String,
    /// `None` until the person chooses: then it is HTTPS if that is possible.
    listen: Option<&'static str>,
    /// One or several. `None` until the person types: then it is the usual one.
    port: Option<String>,
    path: String,
    /// The version, or 0. It is only for TCP.
    proxy_protocol: u16,
    /// The name of a Tailscale Service, or empty.
    service: String,
    /// Only for something new.
    funnel: bool,
}

const LISTEN: [&str; 4] = ["https", "http", "tcp", "tls"];

fn is_web(listen: &str) -> bool {
    matches!(listen, "https" | "http")
}

fn usual_port(listen: &str) -> &'static str {
    match listen {
        "https" => "443",
        "http" => "80",
        _ => "",
    }
}

impl Form {
    /// To change a group of them as one.
    pub fn edit_all<T: OnPort>(group: &[&T]) -> Option<Form> {
        let (first, others) = group.split_first()?;
        let mut form = Form::edit(first.entry(), first.named());
        form.port = Some(ports::text(group));
        if let Some(old) = &mut form.old {
            old.also = others.iter().map(|one| one.named()).collect();
        }
        Some(form)
    }

    /// To change an entry, which `from` names.
    fn edit(e: &ServeEntry, from: ServeRef) -> Form {
        let kind = match e.kind.as_str() {
            "text" => Kind::Text,
            "redirect" => Kind::Redirect,
            _ => Kind::Program,
        };
        let value = |wanted: Kind| if kind == wanted && !e.short { e.target.clone() } else { String::new() };
        Form {
            old: Some(Old { from, also: Vec::new(), kind, listen: e.listen.clone(), short: e.short }),
            kind,
            target: value(Kind::Program),
            text: value(Kind::Text),
            redirect: value(Kind::Redirect),
            listen: LISTEN.into_iter().find(|listen| *listen == e.listen),
            port: Some(e.port.to_string()),
            path: e.path.clone(),
            proxy_protocol: e.proxy_protocol,
            service: e.service.clone(),
            funnel: false,
        }
    }

    pub fn is_edit(&self) -> bool {
        self.old.is_some()
    }

    /// What was entered, and the message for when that is nothing.
    fn value(&self) -> (&str, &'static str) {
        match self.kind {
            Kind::Program => (&self.target, "serve-target-missing"),
            Kind::Text => (&self.text, "serve-text-missing"),
            Kind::Redirect => (&self.redirect, "serve-redirect-missing"),
        }
    }

    /// Whether an empty value keeps the old one.
    fn can_keep(&self, listen: &str) -> bool {
        self.old.as_ref().is_some_and(|old| old.short && old.kind == self.kind && is_web(&old.listen) == is_web(listen))
    }

    fn possible(&self, serve: &Serve, listen: &str) -> bool {
        let secure = matches!(listen, "https" | "tls");
        (serve.https || !secure) && (is_web(listen) || self.kind == Kind::Program)
    }

    /// How devices connect. What was chosen may not be possible any more.
    fn listen(&self, serve: &Serve) -> &'static str {
        let usual = if serve.https { "https" } else { "http" };
        self.listen.filter(|listen| self.possible(serve, listen)).unwrap_or(usual)
    }

    /// Why the name of a Service cannot be entered. What is changed can always
    /// leave the one that it is in.
    fn no_service(&self, services: &HostedServices) -> Option<&'static str> {
        if self.is_edit() { None } else { services::blocked(services) }
    }

    /// Only what can be entered, and never for a layer without Services.
    fn service(&self, serve: &Serve) -> &str {
        let possible = serve.services.as_ref().is_some_and(|services| self.no_service(services).is_none());
        if possible { self.service.trim() } else { "" }
    }

    fn can_funnel(&self, serve: &Serve) -> Option<&'static str> {
        match self.listen(serve) {
            _ if !self.service(serve).is_empty() => Some("svc-no-funnel"),
            listen if entry::has_tls(listen) => entry::funnel_blocked(serve),
            _ => Some("serve-funnel-only-tls"),
        }
    }

    /// What to ask the layer, or the message that says what is missing.
    fn change(&self, id: &str, serve: &Serve) -> Result<ServeChange, &'static str> {
        let listen = self.listen(serve);
        let mut ports = ports::parse(self.port.as_deref().unwrap_or(usual_port(listen)))?;
        let also = self.old.as_ref().map_or(Vec::new(), |old| old.also.clone());
        if !serve.several_ports && (ports.len() > 1 || !also.is_empty()) {
            return Err("serve-port-one"); // it would do only a part
        }
        let port = ports.remove(0);
        let (value, missing) = self.value();
        let empty = value.trim().is_empty();
        if empty && !self.can_keep(listen) {
            return Err(missing);
        }
        let web = is_web(listen);
        let only = |kind: Kind, value: &str| if self.kind == kind { value.to_owned() } else { String::new() };
        Ok(ServeChange {
            id: id.to_owned(),
            action: if self.is_edit() { "change" } else { "add" }.into(),
            port,
            path: if web { self.path.trim().to_owned() } else { String::new() },
            listen: listen.into(),
            target: only(Kind::Program, self.target.trim()),
            text: if empty { String::new() } else { only(Kind::Text, &self.text) },
            funnel: !self.is_edit() && self.funnel && self.can_funnel(serve).is_none(),
            redirect: only(Kind::Redirect, self.redirect.trim()),
            proxy_protocol: if web { 0 } else { self.proxy_protocol },
            from: self.old.as_ref().map(|old| old.from.clone()),
            service: self.service(serve).to_owned(),
            ports,
            also,
            ..ServeChange::default()
        })
    }

    /// Returns what the person wants to share. `known` are names of Services.
    pub fn ui(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        id: &str,
        serve: &Serve,
        known: &[&str],
        busy: bool,
    ) -> Option<ServeChange> {
        rows::group(ui, cx, "", busy, |group| self.what(group, cx, serve));
        parts::gap(ui);
        rows::group(ui, cx, "serve-how", busy, |group| self.how(group, cx, serve, known));
        parts::gap(ui);
        let change = self.change(id, serve);
        let missing = change.as_ref().err().map(|why| cx.t(why));
        let mut clicked = false;
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "serve-ready", &[]).line(cx.t("serve-ready-line"));
            let words = words.blocked(rows::offline(cx).or(missing));
            clicked = group.button(words.row(), &cx.t("serve-ready-yes")).clicked();
        });
        change.ok().filter(|_| clicked)
    }

    fn what(&mut self, group: &mut Group, cx: &Cx, serve: &Serve) {
        let kinds = [
            (Kind::Program, cx.t("serve-what-program")),
            (Kind::Text, cx.t("serve-what-text")),
            (Kind::Redirect, cx.t("serve-what-redirect")),
        ];
        let words = Words::new(cx, "serve-what", &["serve-what-hint"]);
        if let Some(kind) = group.choice(words.row(), &self.kind, &kinds) {
            self.kind = kind;
        }
        let keeps = self.value().0.trim().is_empty() && self.can_keep(self.listen(serve));
        let (title, hint, value, example) = match self.kind {
            Kind::Program => ("serve-form-target", "serve-form-target-hint", &mut self.target, "localhost:3000"),
            Kind::Text => ("serve-form-text", "serve-form-text-hint", &mut self.text, ""),
            Kind::Redirect => {
                ("serve-form-redirect", "serve-form-redirect-hint", &mut self.redirect, "https://example.com")
            }
        };
        let words = Words::new(cx, title, &[hint]);
        let words = if keeps { words.state(Tone::Info, cx.t("serve-form-keeps")) } else { words };
        group.custom(words.row(), rows::FIELD, |ui| {
            rows::field(ui, cx, title, TextEdit::singleline(value).hint_text(example));
        });
    }

    fn how(&mut self, group: &mut Group, cx: &Cx, serve: &Serve, known: &[&str]) {
        let listen = self.listen(serve);
        let name = |listen: &str| if listen == "tls" { cx.t("serve-listen-tls") } else { listen.to_uppercase() };
        let possible = LISTEN.into_iter().filter(|listen| self.possible(serve, listen));
        let possible: Vec<_> = possible.map(|listen| (listen, name(listen))).collect();
        let words = Words::new(cx, "serve-listen", &["serve-listen-hint"]);
        let words = if serve.https { words } else { words.state(Tone::Info, cx.t("serve-no-https")) };
        if let Some(chosen) = group.choice(words.row(), &listen, &possible) {
            // Another kind has another usual port, and tailscaled cannot
            // change the kind of a port in one step.
            (self.listen, self.port) = (Some(chosen), None);
        }
        let listen = self.listen(serve);
        let mut port = self.port.clone().unwrap_or_else(|| usual_port(listen).to_owned());
        group.custom(Words::new(cx, "serve-port", &["serve-port-hint"]).row(), rows::FIELD, |ui| {
            if rows::field(ui, cx, "serve-port", TextEdit::singleline(&mut port)).changed() {
                self.port = Some(port.clone());
            }
        });
        if is_web(listen) {
            group.custom(Words::new(cx, "serve-path", &["serve-path-hint"]).row(), rows::FIELD, |ui| {
                rows::field(ui, cx, "serve-path", TextEdit::singleline(&mut self.path).hint_text("/"));
            });
        } else {
            let versions = [(0, cx.t("serve-off")), (1, "1".to_owned()), (2, "2".to_owned())];
            let words = Words::new(cx, "serve-proxy-protocol", &["serve-proxy-protocol-hint"]);
            if let Some(version) = group.choice(words.row(), &self.proxy_protocol, &versions) {
                self.proxy_protocol = version;
            }
        }
        if let Some(services) = &serve.services {
            let why = self.no_service(services).map(|why| cx.t(why));
            let words = Words::new(cx, "svc-field", &["svc-field-hint", "svc-approve-hint"]).blocked(why);
            group.custom(words.row(), rows::FIELD, |ui| {
                rows::field(ui, cx, "svc-field", TextEdit::singleline(&mut self.service).hint_text("web"));
            });
            let names = services::suggestions(&self.service, known.iter().copied());
            if self.no_service(services).is_none() && !names.is_empty() {
                let (words, choose) = (Words::new(cx, "svc-known", &["svc-known-hint"]), cx.t("svc-known-choose"));
                group.custom(words.row(), rows::FIELD, |ui| {
                    let t = Tokens::new(cx.theme);
                    let width = ui.available_width();
                    let list = parts::combo(&t, "svc known", width).selected_text(&choose).show_ui(ui, |ui| {
                        for name in names {
                            if ui.selectable_label(false, &name).clicked() {
                                self.service = name;
                            }
                        }
                    });
                    list.response.accessible_name(&choose);
                });
            }
        }
        if self.is_edit() {
            return; // the page of the entry has it
        }
        let why = self.can_funnel(serve).map(|why| cx.t(why));
        let mut on = self.funnel && why.is_none();
        let words = Words::new(cx, "serve-funnel", &["serve-funnel-hint"]);
        let words = if on { words.state(Tone::Bad, cx.t("serve-access-internet")) } else { words };
        if group.switch(words.blocked(why).row(), &mut on).changed() {
            self.funnel = on;
        }
    }
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::ServeFunnel;

    use super::*;

    fn serve() -> Serve {
        Serve { https: true, ..Serve::default() }
    }

    #[test]
    fn a_target_is_enough() {
        let form = Form { target: " 3000 ".into(), ..Form::default() };
        let change = form.change("a1", &serve()).unwrap();
        assert_eq!((change.listen.as_str(), change.port, change.target.as_str()), ("https", 443, "3000"));
        assert!(!change.funnel && change.text.is_empty() && change.action == "add" && change.from.is_none());
        // Without certificates, as with Headscale.
        let change = form.change("a1", &Serve::default()).unwrap();
        assert_eq!((change.listen.as_str(), change.port), ("http", 80));
    }

    #[test]
    fn says_what_is_missing() {
        let missing = |form: Form| form.change("a1", &serve()).unwrap_err();
        assert_eq!(missing(Form::default()), "serve-target-missing");
        let other = |kind| Form { kind, target: "3000".into(), ..Form::default() };
        assert_eq!(missing(other(Kind::Text)), "serve-text-missing");
        assert_eq!(missing(other(Kind::Redirect)), "serve-redirect-missing");
        let tcp = || Form { listen: Some("tcp"), target: "5432".into(), path: "/old".into(), ..Form::default() };
        assert_eq!(missing(tcp()), "serve-port-missing");
        for port in ["0", "x", "70000", "-1"] {
            assert_eq!(missing(Form { port: Some(port.into()), ..tcp() }), "serve-port-wrong", "{port}");
        }
        let change = Form { port: Some("5432".into()), ..tcp() }.change("a1", &serve()).unwrap();
        assert_eq!((change.port, change.path.as_str()), (5432, ""));
        let tls = Form { listen: Some("tls"), proxy_protocol: 2, port: Some("1".into()), ..tcp() };
        let change = tls.change("a1", &serve()).unwrap();
        assert_eq!((change.listen.as_str(), change.path.as_str(), change.proxy_protocol), ("tls", "", 2));
        let change = tls.change("a1", &Serve::default()).unwrap();
        assert_eq!((change.listen.as_str(), change.proxy_protocol), ("http", 0), "there is no certificate");
    }

    /// An old layer would do only a part of it.
    #[test]
    fn several_ports_are_only_sent_to_a_layer_that_knows_them() {
        let new = Serve { several_ports: true, ..serve() };
        let form = || Form { target: "3000".into(), port: Some("8443, 443".into()), ..Form::default() };
        let change = form().change("a1", &new).unwrap();
        assert_eq!((change.port, &change.ports[..]), (443, &[8443][..]));
        assert_eq!(form().change("a1", &serve()).unwrap_err(), "serve-port-one");

        let on = |port| ServeEntry { port, listen: "tcp".into(), target: "x:1".into(), ..ServeEntry::default() };
        let edit = || Form::edit_all(&[&on(82), &on(81)]).unwrap();
        let change = edit().change("a1", &new).unwrap();
        assert_eq!((change.port, &change.ports[..]), (81, &[82][..]));
        assert_eq!((change.from, change.also), (Some(entry::named(&on(82))), vec![entry::named(&on(81))]));
        // Also if it becomes only one of them.
        let one = Form { port: Some("82".into()), ..edit() };
        assert_eq!(one.change("a1", &serve()).unwrap_err(), "serve-port-one");
        assert_eq!(one.change("a1", &new).unwrap().also.len(), 1);
    }

    /// What was chosen before must not open more than what is shown.
    #[test]
    fn funnel_is_only_asked_for_if_its_switch_is_on() {
        let form = |listen| Form { target: "3000".into(), funnel: true, listen, ..Form::default() };
        assert!(form(None).change("a1", &serve()).unwrap().funnel);
        for (listen, funnel) in [("http", false), ("tcp", false), ("tls", true)] {
            let form = Form { port: Some("443".into()), ..form(Some(listen)) };
            assert_eq!(form.change("a1", &serve()).unwrap().funnel, funnel, "{listen}");
        }
        let funnel = ServeFunnel { blocked: "something new".into(), ..ServeFunnel::default() };
        assert!(!form(None).change("a1", &Serve { funnel, ..serve() }).unwrap().funnel);
        assert_eq!(Form { kind: Kind::Text, ..form(Some("tcp")) }.listen(&serve()), "https");
        let edit = Form { old: Form::edit(&ServeEntry::default(), ServeRef::default()).old, ..form(None) };
        assert!(!edit.change("a1", &serve()).unwrap().funnel, "a change has no switch for it");
    }

    /// An old layer would share it under the name of the device instead.
    #[test]
    fn a_service_is_only_sent_to_a_layer_that_knows_them() {
        let form = || Form { target: "3000".into(), service: " web ".into(), funnel: true, ..Form::default() };
        let old = form().change("a1", &serve()).unwrap();
        assert!(old.service.is_empty() && old.funnel);
        let new = Serve { services: Some(HostedServices::default()), ..serve() };
        let change = form().change("a1", &new).unwrap();
        assert!(change.service == "web" && !change.funnel, "Funnel does not lead to a Service");
        let services = Some(HostedServices { blocked: "something new".into(), ..HostedServices::default() });
        let blocked = Serve { services, ..serve() };
        assert!(form().change("a1", &blocked).unwrap().service.is_empty());

        // What is in one stays there until the name is changed.
        let e = ServeEntry { service: "svc:web".into(), target: "x".into(), port: 80, ..ServeEntry::default() };
        let from = ServeRef { service: "svc:web".into(), port: 80, ..ServeRef::default() };
        let change = Form::edit(&e, from.clone()).change("a1", &blocked).unwrap();
        assert_eq!((change.service.as_str(), change.from.as_ref()), ("svc:web", Some(&from)));
        let own = Form { service: String::new(), ..Form::edit(&e, from) };
        assert!(own.change("a1", &blocked).unwrap().service.is_empty());
    }

    #[test]
    fn a_change_begins_with_what_is_there() {
        let e = ServeEntry {
            listen: "https".into(),
            kind: "redirect".into(),
            target: "301:https://example.com".into(),
            port: 8443,
            path: "/a".into(),
            ..ServeEntry::default()
        };
        let from = ServeRef { port: 8443, path: "/a".into(), ..ServeRef::default() };
        let change = Form::edit(&e, from.clone()).change("a1", &serve()).unwrap();
        assert_eq!((change.action.as_str(), change.port, change.path.as_str()), ("change", 8443, "/a"));
        assert_eq!((change.redirect.as_str(), change.from.as_ref()), ("301:https://example.com", Some(&from)));
        assert!(change.target.is_empty() && change.text.is_empty() && !change.funnel);

        // What was cut is never sent as if it was all of it.
        let short = || Form::edit(&ServeEntry { short: true, ..e.clone() }, from.clone());
        let change = short().change("a1", &serve()).unwrap();
        assert!(change.redirect.is_empty() && change.text.is_empty() && change.target.is_empty());
        let other = Form { kind: Kind::Text, ..short() };
        assert_eq!(other.change("a1", &serve()).unwrap_err(), "serve-text-missing");
        let tcp = Form { kind: Kind::Program, listen: Some("tcp"), ..short() };
        assert_eq!(tcp.change("a1", &serve()).unwrap_err(), "serve-target-missing");
    }
}
