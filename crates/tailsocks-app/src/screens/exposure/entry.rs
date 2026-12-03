//! One thing that is shared: its row in the list, and its page.

use eframe::egui::Ui;
use tailsocks_backend::protocol::{Serve, ServeChange, ServeEntry, ServeRef};

use super::super::qr::show;
use super::super::settings::rows::{self, Words};
use super::ports;
use crate::design::Tone;
use crate::design::parts;
use crate::i18n::I18n;
use crate::ui::Cx;

/// How much of an address fits into the title of a row. Its page has all of it.
const TITLE: usize = 60;

/// What it leads to. The texts in it are only texts.
pub fn target(i18n: &I18n, e: &ServeEntry) -> String {
    let id = match e.kind.as_str() {
        "forward" if e.proxy_protocol > 0 => {
            let args = [("target", e.target.as_str().into()), ("version", i64::from(e.proxy_protocol).into())];
            return i18n.tf("serve-target-proxy-protocol", &args);
        }
        "proxy" | "forward" => return e.target.clone(),
        "text" => "serve-target-text",
        "file" => "serve-target-file",
        "redirect" => "serve-target-redirect",
        "nothing" => return i18n.t("serve-target-nothing"),
        "tun" => return i18n.t("serve-target-tun"),
        _ => "serve-target-unknown",
    };
    i18n.tf(id, &[("target", e.target.as_str().into())])
}

/// Who can reach it now, the worst first.
fn access(e: &ServeEntry) -> (Tone, &'static str) {
    match (e.internet, e.unused) {
        (true, true) => (Tone::Warn, "serve-access-left"),
        (true, false) => (Tone::Bad, "serve-access-internet"),
        (false, true) => (Tone::Idle, "serve-access-nobody"),
        (false, false) if e.fixed == "service" => (Tone::Plain, "svc-access"),
        (false, false) => (Tone::Plain, "serve-access-tailnet"),
    }
}

/// The line of its row.
pub fn state(i18n: &I18n, e: &ServeEntry) -> (Tone, String) {
    let (tone, who) = access(e);
    let line = match e.unused {
        true => i18n.t(who),
        false => format!("{} · {}", i18n.t(who), target(i18n, e)),
    };
    if e.own_proxy { (Tone::Bad, format!("{} · {line}", i18n.t("serve-own-proxy"))) } else { (tone, line) }
}

/// The titles of the rows. No two are the same.
pub fn titles(entries: &[ServeEntry]) -> Vec<String> {
    let mut out: Vec<String> = Vec::new();
    for (n, e) in entries.iter().enumerate() {
        let mut title: String = e.address.chars().take(TITLE).collect();
        if title.len() < e.address.len() {
            title.push('…');
        }
        if out.contains(&title) {
            title = format!("{}. {title}", n + 1);
        }
        out.push(title);
    }
    out
}

/// Whether both are the same entry, also if something about it has changed.
pub fn same(a: &ServeEntry, b: &ServeEntry) -> bool {
    let key = |e: &ServeEntry| (named(e), e.fixed.clone(), e.unused);
    // Those that cannot be changed may have nothing else to name them.
    key(a) == key(b) && (a.fixed.is_empty() || a.address == b.address)
}

/// Why an entry cannot be changed, as a message.
fn fixed(serve: &Serve, e: &ServeEntry) -> Option<&'static str> {
    match e.fixed.as_str() {
        _ if !serve.fixed.is_empty() => Some("serve-fixed-config"),
        "" => None,
        "foreground" => Some("serve-fixed-foreground"),
        "service" if e.kind == "tun" => Some("svc-whole"),
        "service" if !e.service.is_empty() && serve.services.is_some() => None,
        "service" => Some("serve-fixed-service"),
        _ => Some("serve-fixed-unknown"),
    }
}

/// Why Funnel is not possible in this network. A new reason counts too.
pub fn funnel_blocked(serve: &Serve) -> Option<&'static str> {
    Some(match serve.funnel.blocked.as_str() {
        "" => return None,
        "shields_up" => "serve-funnel-shields",
        "server" => "serve-funnel-server",
        "no_https" => "serve-funnel-no-https",
        "no_access" => "serve-funnel-no-access",
        "no_ports" => "serve-funnel-no-ports",
        _ => "serve-funnel-no",
    })
}

/// Whether tailscaled ends TLS for it, which Funnel needs.
pub fn has_tls(listen: &str) -> bool {
    matches!(listen, "https" | "tls")
}

/// Why Funnel cannot be turned on for this entry. The layer knows more about
/// its port.
fn cannot_open(serve: &Serve, e: &ServeEntry) -> Option<&'static str> {
    match () {
        _ if e.own_proxy => Some("serve-own-proxy"),
        _ if !has_tls(&e.listen) || e.unused || e.other_name => Some("serve-funnel-only-tls"),
        _ if e.listen == "https" && e.path.is_empty() => Some("serve-funnel-only-tls"), // it answers nothing
        _ => funnel_blocked(serve),
    }
}

/// Why it can only be removed. The layer knows more about it.
fn only_remove(e: &ServeEntry) -> Option<&'static str> {
    let known = matches!(e.kind.as_str(), "proxy" | "forward" | "text" | "redirect");
    (!known || e.unused).then_some("serve-only-remove")
}

/// What was clicked on a page.
pub enum Click {
    Change(Box<ServeChange>),
    /// To enter something else.
    Edit,
    Cert,
    /// To show the code of its address.
    Qr,
}

pub fn named(e: &ServeEntry) -> ServeRef {
    let (host, path, service) = (e.host.clone(), e.path.clone(), e.service.clone());
    ServeRef { port: e.port, host, path, service, ..ServeRef::default() }
}

/// The page of `all`, which differ only in their port. `id` is the account's.
pub fn ui(ui: &mut Ui, cx: &Cx, id: &str, serve: &Serve, all: &[&ServeEntry], busy: bool) -> Option<Click> {
    let e = *all.first()?;
    let (mut copy, mut qr) = (false, false);
    rows::group(ui, cx, "", false, |group| {
        let address = Words::new(cx, "serve-address", &["serve-address-hint"]).line(e.address.clone());
        copy = group.button(address.row(), &cx.t("serve-copy")).clicked();
        if show::shared(cx.i18n, e).is_some() {
            let words = Words::new(cx, "device-qr", &["device-qr-hint"]);
            qr = group.button(words.row(), &cx.t("device-qr-show")).clicked();
        }
        if all.len() > 1 {
            group.fact(Words::new(cx, "serve-ports", &["serve-ports-hint"]).line(ports::text(all)).row());
        }
        group.fact(Words::new(cx, "serve-target", &["serve-target-hint"]).line(target(cx.i18n, e)).row());
        let (tone, who) = access(e);
        group.fact(Words::new(cx, "serve-access", &["serve-access-hint"]).state(tone, cx.t(who)).row());
        if !e.service.is_empty() {
            group.fact(Words::new(cx, "svc-of", &["svc-of-hint"]).line(e.service.clone()).row());
        }
        if e.own_proxy {
            let words = Words::new(cx, "serve-own-proxy", &["serve-own-proxy-hint"]);
            group.fact(words.state(Tone::Bad, cx.t("serve-own-proxy-line")).row());
        }
        if e.other_name {
            let words = Words::new(cx, "serve-other-name", &["serve-other-name-hint"]);
            group.fact(words.state(Tone::Info, cx.t("serve-other-name-line")).row());
        }
    });
    if copy {
        ui.ctx().copy_text(e.address.clone());
    }
    parts::gap(ui);
    let why = rows::offline(cx).or_else(|| fixed(serve, e).map(|why| cx.t(why)));
    let (mut action, mut click) = (None, None);
    let cannot = why.clone().or_else(|| only_remove(e).map(|why| cx.t(why)));
    rows::group(ui, cx, "", busy, |group| {
        let words = Words::new(cx, "serve-edit", &["serve-edit-hint"]).blocked(cannot.clone());
        if group.button(words.row(), &cx.t("serve-edit-open")).clicked() {
            click = Some(Click::Edit);
        }
        let renamed = e.other_name.then(|| cx.t("serve-only-remove"));
        let words = Words::new(cx, "serve-pause", &["serve-pause-hint"]).blocked(cannot.or(renamed));
        if group.button(words.row(), &cx.t("serve-pause-yes")).clicked() {
            action = Some("pause");
        }
        let words = Words::new(cx, "serve-funnel", &["serve-funnel-hint"]);
        if e.internet {
            let words = words.state(Tone::Bad, cx.t("serve-funnel-on")).blocked(why.clone());
            if group.button(words.row(), &cx.t("serve-funnel-close")).clicked() {
                action = Some("funnel_off");
            }
        } else if e.fixed != "service" {
            let cannot = cannot_open(serve, e).map(|why| cx.t(why));
            let words = words.line(cx.t("serve-off")).blocked(why.clone().or(cannot));
            if group.button(words.row(), &cx.t("serve-funnel-open")).clicked() {
                action = Some("funnel_on");
            }
        }
        let words = Words::new(cx, "serve-remove", &["serve-remove-hint"]).blocked(why.clone());
        if group.button(words.row(), &cx.t("serve-remove-yes")).clicked() {
            action = Some("remove");
        }
    });
    if !e.cert.is_empty() {
        parts::gap(ui);
        rows::group(ui, cx, "", busy, |group| {
            let words = Words::new(cx, "serve-cert", &["serve-cert-hint"]).line(e.cert.clone());
            if group.button(words.blocked(rows::offline(cx)).row(), &cx.t("serve-cert-save")).clicked() {
                click = Some(Click::Cert);
            }
        });
    }
    let action = action.map(|action| Click::Change(change(id, action, e, &all[1..]).into()));
    action.or(click).or(qr.then_some(Click::Qr))
}

/// `others` are the same on other ports.
fn change(id: &str, action: &str, e: &ServeEntry, others: &[&ServeEntry]) -> ServeChange {
    let all = ServeChange { id: id.into(), action: action.into(), port: e.port, ..ServeChange::default() };
    // Funnel is for all of the port, and never for a Service.
    match action {
        "remove" | "pause" => {
            let ServeRef { host, path, service, .. } = named(e);
            let also = others.iter().map(|other| named(other)).collect();
            ServeChange { host, path, service, also, ..all }
        }
        _ => {
            let port = |other: &&ServeEntry| ServeRef { port: other.port, ..ServeRef::default() };
            ServeChange { also: others.iter().map(port).collect(), ..all }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn web() -> ServeEntry {
        ServeEntry {
            address: "https://pc.example.ts.net/a".into(),
            listen: "https".into(),
            kind: "proxy".into(),
            target: "http://localhost:3000".into(),
            port: 443,
            host: "pc.example.ts.net".into(),
            path: "/a".into(),
            ..ServeEntry::default()
        }
    }

    #[test]
    fn the_internet_and_our_proxies_are_never_hidden() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let says = |e: &ServeEntry| state(&i18n, e);
            assert_eq!(says(&web()).0, Tone::Plain);
            assert!(says(&web()).1.ends_with("http://localhost:3000"));
            let public = ServeEntry { internet: true, ..web() };
            assert_eq!(says(&public).0, Tone::Bad);
            assert!(says(&public).1.starts_with(&i18n.t("serve-access-internet")));
            let own = says(&ServeEntry { own_proxy: true, internet: true, ..web() });
            assert!(own.0 == Tone::Bad && own.1.contains(&i18n.t("serve-own-proxy")));
            assert!(own.1.contains(&i18n.t("serve-access-internet")), "{}", own.1);
            assert_eq!(says(&ServeEntry { unused: true, ..web() }).0, Tone::Idle);
            assert_eq!(says(&ServeEntry { unused: true, internet: true, ..web() }).0, Tone::Warn);
            let tcp = target(&i18n, &ServeEntry { kind: "forward".into(), proxy_protocol: 2, ..web() });
            assert!(tcp.contains("http://localhost:3000") && tcp.contains("PROXY"), "{tcp}");
            for kind in ["text", "file", "redirect", "something new"] {
                let text = target(&i18n, &ServeEntry { kind: kind.into(), ..web() });
                assert!(text.contains("http://localhost:3000") && text != "http://localhost:3000", "{kind}: {text}");
            }
        }
    }

    #[test]
    fn a_change_names_all_of_its_ports() {
        let (one, other) = (web(), ServeEntry { port: 8443, ..web() });
        for action in ["remove", "pause"] {
            let all = change("a1", action, &one, &[&other]);
            assert_eq!((all.port, &all.also[..]), (443, &[named(&other)][..]), "{action}");
        }
        for action in ["funnel_on", "funnel_off"] {
            let port = ServeRef { port: 8443, ..ServeRef::default() };
            assert_eq!(change("a1", action, &one, &[&other]).also, [port], "{action}");
        }
    }

    #[test]
    fn a_change_names_exactly_this_entry() {
        let change = |id: &str, action: &str, e: &ServeEntry| super::change(id, action, e, &[]);
        let remove = change("a1", "remove", &web());
        assert_eq!((remove.port, remove.host.as_str(), remove.path.as_str()), (443, "pc.example.ts.net", "/a"));
        assert!(remove.also.is_empty());
        let pause = change("a1", "pause", &web());
        assert_eq!((pause.port, pause.host, pause.path), (443, "pc.example.ts.net".to_owned(), "/a".to_owned()));
        let funnel = change("a1", "funnel_off", &web());
        assert_eq!((funnel.port, funnel.host.as_str(), funnel.path.as_str()), (443, "", ""));
        assert!(same(&web(), &ServeEntry { internet: true, target: "other".into(), ..web() }));
        assert!(!same(&web(), &ServeEntry { path: "/b".into(), ..web() }));
        // The same port of a Service is another one.
        let service = ServeEntry { service: "svc:web".into(), ..web() };
        assert_eq!(change("a1", "remove", &service).service, "svc:web");
        assert_eq!(named(&service).service, "svc:web");
        assert!(!same(&web(), &service) && change("a1", "remove", &web()).service.is_empty());
    }

    #[test]
    fn says_why_something_is_not_possible() {
        let mut serve = Serve::default();
        assert_eq!(cannot_open(&serve, &web()), None);
        let tls = || ServeEntry { listen: "tls".into(), kind: "forward".into(), path: String::new(), ..web() };
        assert_eq!(cannot_open(&serve, &tls()), None);
        for e in [
            ServeEntry { listen: "tcp".into(), ..tls() },
            ServeEntry { other_name: true, ..tls() },
            ServeEntry { unused: true, ..tls() },
            ServeEntry { listen: "http".into(), ..web() },
            ServeEntry { path: String::new(), ..web() },
        ] {
            assert_eq!(cannot_open(&serve, &e), Some("serve-funnel-only-tls"), "{e:?}");
        }
        assert_eq!(cannot_open(&serve, &ServeEntry { own_proxy: true, ..web() }), Some("serve-own-proxy"));
        assert_eq!(only_remove(&web()), None);
        assert!(only_remove(&ServeEntry { unused: true, ..web() }).is_some());
        for kind in ["file", "nothing", "tun", "something new"] {
            assert!(only_remove(&ServeEntry { kind: kind.into(), ..web() }).is_some(), "{kind}");
        }
        let i18n = ["en", "ru"].map(|language| I18n::new(Some(language)));
        for blocked in ["shields_up", "server", "no_https", "no_access", "no_ports", "something new"] {
            serve.funnel.blocked = blocked.into();
            let why = cannot_open(&serve, &web()).unwrap();
            assert!(i18n.iter().all(|i18n| i18n.has(why)), "{why}");
        }
        for (what, why) in [
            ("", None),
            ("foreground", Some("serve-fixed-foreground")),
            ("service", Some("serve-fixed-service")),
            ("something new", Some("serve-fixed-unknown")),
        ] {
            assert_eq!(fixed(&serve, &ServeEntry { fixed: what.into(), ..web() }), why);
        }
        // Only a layer that knows Services may change them.
        let of = |kind: &str| {
            let (fixed, service) = ("service".to_owned(), "svc:web".to_owned());
            ServeEntry { kind: kind.into(), fixed, service, ..web() }
        };
        assert_eq!(fixed(&serve, &of("proxy")), Some("serve-fixed-service"));
        serve.services = Some(Default::default());
        assert_eq!(fixed(&serve, &of("proxy")), None);
        assert_eq!(fixed(&serve, &of("tun")), Some("svc-whole"));
        assert_eq!(access(&of("proxy")).1, "svc-access");
        serve.fixed = "something new".into();
        assert_eq!(fixed(&serve, &web()), Some("serve-fixed-config"));
    }

    #[test]
    fn no_two_rows_have_the_same_title() {
        let long = ServeEntry { address: "a".repeat(200), ..web() };
        let titles = titles(&[web(), web(), long.clone(), long]);
        assert!(titles.iter().enumerate().all(|(n, title)| !titles[..n].contains(title)), "{titles:?}");
        assert!(titles.iter().all(|title| title.chars().count() <= TITLE + 5));
    }
}
