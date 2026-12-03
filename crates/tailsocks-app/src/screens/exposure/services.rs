//! The Tailscale Services of this device. Their entries are with all others.
//! Whether devices can connect is only known from the network, and not from
//! what was set up here.

use eframe::egui::Ui;
use tailsocks_backend::protocol::admin_hosted::HostedService as Answer;
use tailsocks_backend::protocol::{HostedService, HostedServices, Serve, ServeChange, ServeEntry};

use super::super::admin::hosted::Section;
use super::super::settings::rows::{self, Words};
use super::entry;
use crate::design::Tone;
use crate::design::parts::{self, Row};
use crate::i18n::I18n;
use crate::ui::Cx;

/// Why this device cannot host more of them. A new reason counts too.
pub fn blocked(services: &HostedServices) -> Option<&'static str> {
    Some(match services.blocked.as_str() {
        "" => return None,
        "server" => "svc-blocked-server",
        "untagged" => "svc-blocked-untagged",
        _ => "svc-blocked",
    })
}

/// As in Android, only the network of the device says that it works. What the
/// admin console has answered, `admin`, can only say why it does not yet.
fn state(i18n: &I18n, services: &HostedServices, service: &HostedService, admin: Option<&Answer>) -> (Tone, String) {
    let waits = admin.and_then(|answer| match answer.state.as_str() {
        "missing" => Some((Tone::Warn, "svc-admin-missing")),
        "unlisted" => Some((Tone::Warn, "svc-admin-unlisted")),
        "waiting" => Some((Tone::Warn, "svc-admin-waiting")),
        "approved" if answer.auto => Some((Tone::Info, "svc-admin-auto")),
        "approved" => Some((Tone::Info, "svc-admin-approved")),
        _ => None,
    });
    let (tone, id) = match (service.advertised, service.configured, service.approved) {
        (false, _, _) => (Tone::Idle, "svc-off"),
        (true, false, _) => (Tone::Warn, "svc-empty"),
        (true, true, Some(true)) => (Tone::Good, "svc-approved"),
        (true, true, None) => waits.unwrap_or((Tone::Unknown, "svc-unknown")),
        (true, true, Some(false)) => match blocked(services) {
            Some(why) => (Tone::Warn, why),
            None => waits.unwrap_or((Tone::Warn, "svc-waiting")),
        },
    };
    (tone, i18n.t(id))
}

/// The ports for the Service in the tailnet, or none if that cannot be said.
pub fn ports(serve: &Serve, name: &str) -> Vec<String> {
    let entries = || serve.entries.iter().filter(|e| e.service == name);
    if !serve.fixed.is_empty() || entries().any(|e| e.kind == "tun") {
        return Vec::new();
    }
    let mut ports: Vec<_> = entries().filter(|e| !e.unused && e.kind != "nothing").map(|e| e.port).collect();
    ports.sort_unstable();
    ports.dedup();
    ports.iter().map(|port| format!("tcp:{port}")).collect()
}

/// The names that can be meant by what was typed, in the order of `known`. The
/// rules are those of Android (ServeServices.kt, a9dae8cc).
pub fn suggestions<'a>(typed: &str, known: impl Iterator<Item = &'a str>) -> Vec<String> {
    const MOST: usize = 6;
    let plain = |name: &str| {
        let name = name.trim().to_lowercase();
        name.strip_prefix("svc:").map(str::to_owned).unwrap_or(name)
    };
    let is_name = |name: &String| {
        let allowed = |c: char| c.is_ascii_lowercase() || c.is_ascii_digit() || c == '-';
        (1..=63).contains(&name.len()) && name.chars().all(allowed) && !name.starts_with('-') && !name.ends_with('-')
    };
    let typed = plain(typed);
    let mut out: Vec<String> = Vec::new();
    for name in known.map(plain).filter(is_name).filter(|name| *name != typed && name.contains(&typed)) {
        if out.len() < MOST && !out.contains(&name) {
            out.push(name);
        }
    }
    out
}

/// The group in the overview. `adds` is whether it says how to add one.
/// `admin` is what can ask the admin console, and whether that was clicked.
/// Returns the name of the one that was clicked.
pub fn group(
    ui: &mut Ui,
    cx: &Cx,
    services: &HostedServices,
    adds: bool,
    (admin, asks): (Option<&Section>, &mut bool),
) -> Option<String> {
    if services.list.is_empty() && !adds {
        return None;
    }
    parts::gap(ui);
    let entry = |service: &HostedService| ServeEntry { address: service.name.clone(), ..ServeEntry::default() };
    let entries: Vec<_> = services.list.iter().map(entry).collect();
    let mut clicked = None;
    rows::group(ui, cx, "svc-group", false, |group| {
        for (service, title) in services.list.iter().zip(entry::titles(&entries)) {
            let answer = admin.and_then(|admin| admin.service(&service.name));
            let (tone, line) = state(cx.i18n, services, service, answer);
            if group.link(Row::new(&title).state(tone, &line)).clicked() {
                clicked = Some(service.name.clone());
            }
        }
        if let Some(admin) = admin.filter(|_| services.blocked != "server") {
            *asks = admin.row(group, cx);
        }
        if !adds {
            return;
        }
        let words = Words::new(cx, "svc-new", &["svc-new-hint", "svc-approve-hint"]);
        let words = match blocked(services) {
            Some(why) => words.state(Tone::Info, cx.t(why)),
            None => words.line(cx.t("svc-new-line")),
        };
        group.fact(words.row());
    });
    if let Some(admin) = admin {
        admin.show_error(ui, cx);
    }
    clicked
}

/// Its page. Returns the change that was clicked. `id` is the account's.
pub fn ui(
    ui: &mut Ui,
    cx: &Cx,
    id: &str,
    serve: &Serve,
    (services, service): (&HostedServices, &HostedService),
    admin: Option<&Answer>,
    busy: bool,
) -> Option<ServeChange> {
    rows::group(ui, cx, "", false, |group| {
        group.fact(Words::new(cx, "svc-name", &[]).line(service.name.clone()).row());
        group.fact(Words::new(cx, "serve-address", &["svc-address-hint"]).line(service.host.clone()).row());
        let (tone, line) = state(cx.i18n, services, service, admin);
        group.fact(Words::new(cx, "svc-state", &["svc-state-hint", "svc-approve-hint"]).state(tone, line).row());
        if !service.ips.is_empty() {
            group.fact(Words::new(cx, "svc-ips", &[]).line(service.ips.join(", ")).row());
        }
    });
    parts::gap(ui);
    let offline = rows::offline(cx);
    let fixed = (!serve.fixed.is_empty()).then(|| cx.t("serve-fixed-config"));
    let why = offline.or(fixed);
    let mut action = None;
    rows::group(ui, cx, "", busy, |group| {
        if service.advertised {
            let words = Words::new(cx, "svc-offer", &["svc-offer-hint"]).line(cx.t("serve-on")).blocked(why.clone());
            if group.button(words.row(), &cx.t("svc-offer-off")).clicked() {
                action = Some("service_off");
            }
        } else {
            let cannot = blocked(services).or((!service.configured).then_some("svc-nothing"));
            let cannot = why.clone().or_else(|| cannot.map(|why| cx.t(why)));
            let words = Words::new(cx, "svc-offer", &["svc-offer-hint"]).line(cx.t("serve-off")).blocked(cannot);
            if group.button(words.row(), &cx.t("svc-offer-on")).clicked() {
                action = Some("service_on");
            }
        }
        let words = Words::new(cx, "svc-remove", &["svc-remove-hint"]).blocked(why);
        if group.button(words.row(), &cx.t("svc-remove-yes")).clicked() {
            action = Some("service_remove");
        }
    });
    action.map(|action| ServeChange {
        id: id.into(),
        action: action.into(),
        service: service.name.clone(),
        ..ServeChange::default()
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_the_network_says_that_it_works() {
        let all =
            HostedService { advertised: true, configured: true, approved: Some(true), ..HostedService::default() };
        let mut services = HostedServices::default();
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            services.blocked.clear();
            let says = |service: &HostedService| state(&i18n, &services, service, None);
            assert_eq!(says(&all), (Tone::Good, i18n.t("svc-approved")));
            for service in [
                HostedService { approved: Some(false), ..all.clone() },
                HostedService { approved: None, ..all.clone() },
                HostedService { configured: false, ..all.clone() },
                HostedService { advertised: false, ..all.clone() },
            ] {
                assert_ne!(says(&service).0, Tone::Good, "{service:?}");
            }
            assert_eq!(says(&HostedService { approved: None, ..all.clone() }).0, Tone::Unknown);
            let waiting = HostedService { approved: Some(false), ..all.clone() };
            assert_eq!(says(&waiting).1, i18n.t("svc-waiting"));
            // It would wait forever.
            for reason in ["server", "untagged", "something new"] {
                services.blocked = reason.into();
                let why = blocked(&services).unwrap();
                assert!(i18n.has(why) && state(&i18n, &services, &waiting, None).1 == i18n.t(why), "{reason}");
            }
        }
    }

    /// The cases of Android's ServeServicesTest.kt (a9dae8cc).
    #[test]
    fn the_admin_console_only_explains_why_it_does_not_work() {
        let i18n = I18n::new(Some("en"));
        let services = HostedServices::default();
        let of = |approved| HostedService { advertised: true, configured: true, approved, ..Default::default() };
        let says = |approved, state: &str, auto| {
            let answer = Answer { state: state.into(), auto, ..Answer::default() };
            super::state(&i18n, &services, &of(approved), Some(&answer))
        };
        for state in ["missing", "waiting", "approved", ""] {
            assert_eq!(says(Some(true), state, false), (Tone::Good, i18n.t("svc-approved")), "{state}");
        }
        for (state, auto, id) in [
            ("missing", false, "svc-admin-missing"),
            ("unlisted", false, "svc-admin-unlisted"),
            ("waiting", false, "svc-admin-waiting"),
            ("approved", false, "svc-admin-approved"),
            ("approved", true, "svc-admin-auto"),
        ] {
            for approved in [Some(false), None] {
                let (tone, line) = says(approved, state, auto);
                assert!(tone != Tone::Good && line == i18n.t(id), "{state}: {line}");
            }
        }
        for state in ["", "something new"] {
            assert_eq!(says(None, state, false), (Tone::Unknown, i18n.t("svc-unknown")));
            assert_eq!(says(Some(false), state, false).1, i18n.t("svc-waiting"));
        }
    }

    #[test]
    fn names_are_suggested_as_in_android() {
        let known = ["grafana", "wiki", "svc:grafana", "metrics", "Bad_Name", "graphite"];
        let of = |typed| suggestions(typed, known.into_iter());
        assert_eq!(of(""), ["grafana", "wiki", "metrics", "graphite"]);
        assert_eq!(of(" SVC:Gra "), ["grafana", "graphite"]);
        assert!(of("svc:grafana").is_empty(), "it is the one that was typed");
        let long = "a".repeat(64);
        assert!(suggestions("", ["", "-web", "web-", "web_app", "web.app", &long].into_iter()).is_empty());
        let many: Vec<_> = (0..9).map(|n| format!("web{n}")).collect();
        assert_eq!(suggestions("", many.iter().map(String::as_str)).len(), 6);
    }

    #[test]
    fn the_ports_are_those_that_answer() {
        let e = |service: &str, port| ServeEntry {
            service: service.into(),
            port,
            kind: "forward".into(),
            ..Default::default()
        };
        let unused = ServeEntry { unused: true, ..e("svc:web", 5) };
        let entries = vec![e("svc:web", 8443), e("svc:web", 443), e("svc:web", 443), e("svc:db", 1), e("", 2), unused];
        let mut serve = Serve { entries, ..Serve::default() };
        assert_eq!(ports(&serve, "svc:web"), ["tcp:443", "tcp:8443"]);
        assert!(ports(&serve, "svc:new").is_empty());
        let fixed = Serve { fixed: "something new".into(), ..serve.clone() };
        assert!(ports(&fixed, "svc:web").is_empty(), "there may be others");
        serve.entries.push(ServeEntry { kind: "tun".into(), ..e("svc:web", 0) });
        assert!(ports(&serve, "svc:web").is_empty(), "every port answers");
    }
}
