//! The DNS of a tailnet. Lists are changed as a text. The layer checks them.

use eframe::egui::{Id, TextEdit, Ui};
use tailsocks_backend::protocol::admin::{Change, Profile};
use tailsocks_backend::protocol::admin_tailnet::{Dns, DnsAll, Resolver, TAILNET};

use super::super::super::nodes;
use super::super::super::settings::rows::{self, Words};
use super::super::lists::{At, Entry, state_width, tags};
use super::super::loaded::Loaded;
use crate::design::parts::{self, Group};
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

#[derive(Default)]
pub struct Screen {
    pub list: Loaded<Dns>,
    servers: Option<String>,
    search: Option<String>,
    split: Split,
}

/// What is typed for one domain.
#[derive(Default)]
struct Split {
    domain: String,
    servers: String,
}

fn addresses(servers: &[Resolver]) -> String {
    servers.iter().map(|server| server.address.as_str()).collect::<Vec<_>>().join(", ")
}

/// Without `exit_node`, those that stay keep theirs.
fn resolvers(text: &str) -> Vec<Resolver> {
    tags(text).into_iter().map(|address| Resolver { address, exit_node: None }).collect()
}

impl Screen {
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, profile: &Profile, again: &mut bool) -> Option<Change> {
        *again |= self.list.update(ui, cx, &profile.id);
        self.list.status(ui, &Tokens::new(cx.theme), cx, |_| {});
        let data = self.list.data.as_ref()?;
        let (at, dns) = (At { profile, about: &data.list }, &data.dns);
        let mut change = rows::group(ui, cx, "", false, |group| switches(group, cx, &at, dns));
        let lists = rows::group(ui, cx, "tnet-dns-all", false, |group| {
            let servers = addresses(&dns.servers);
            let words = ("tnet-dns-servers", "tnet-dns-servers-info", "dns.servers");
            let servers = at.text(group, cx, words, (&mut self.servers, &servers), TAILNET);
            let servers = servers.map(|c| Change { resolvers: resolvers(&c.value), value: String::new(), ..c });
            let flag = flags(group, cx, &at, &dns.servers);
            let search = dns.search.join(", ");
            let words = ("tnet-dns-search", "tnet-dns-search-info", "dns.search");
            let search = at.text(group, cx, words, (&mut self.search, &search), TAILNET);
            let search = search.map(|c| Change { values: tags(&c.value), value: String::new(), ..c });
            servers.or(flag).or(search)
        });
        change = change.or(lists);
        let split = self.split.ui(ui, cx, &at, dns);
        change.or(split)
    }
}

fn switches(group: &mut Group, cx: &Cx, at: &At, dns: &DnsAll) -> Option<Change> {
    let mut change = None;
    for (title, info, action, value) in [
        ("tnet-dns-magic", "tnet-dns-magic-info", "dns.magic", dns.magic),
        ("tnet-dns-override", "tnet-dns-override-info", "dns.override", dns.r#override),
    ] {
        let mut words = Words::new(cx, title, &[info]);
        if value.is_none() {
            words = words.state(Tone::Unknown, cx.t("admin-unknown"));
        }
        if let Some(on) = rows::switch(group, &words.blocked(at.blocked(cx)), value) {
            change = Some(Change { value: on.to_string(), ..at.change(action, TAILNET) });
        }
    }
    change
}

/// Whether each nameserver is also used with an exit node. The API leaves it
/// out if it is off.
fn flags(group: &mut Group, cx: &Cx, at: &At, servers: &[Resolver]) -> Option<Change> {
    let mut change = None;
    for (n, server) in servers.iter().enumerate() {
        let name = cx.i18n.tf("tnet-dns-exit", &[("address", server.address.as_str().into())]);
        let words = Words::named(name).more(&cx.t("tnet-dns-exit-info")).blocked(at.blocked(cx));
        if let Some(on) = rows::switch(group, &words, Some(server.exit_node == Some(true))) {
            let mut all = servers.to_vec();
            all[n].exit_node = Some(on);
            change = Some(Change { resolvers: all, ..at.change("dns.servers", TAILNET) });
        }
    }
    change
}

impl Split {
    /// All domains. A click puts one into the form below. Long names are cut,
    /// and whole in the tooltip.
    fn ui(&mut self, ui: &mut Ui, cx: &Cx, at: &At, dns: &DnsAll) -> Option<Change> {
        let t = Tokens::new(cx.theme);
        let (width, edit) = (state_width(ui, cx, &["tnet-edit"]), cx.t("tnet-edit"));
        parts::title(ui, &t, &cx.t("tnet-dns-split"));
        nodes::rows(ui, &t, dns.split.len(), |ui, n, place| {
            let split = &dns.split[n];
            let entry = Entry {
                id: Id::unique(("admin split dns", &at.profile.id, &split.domain)),
                name: &split.domain,
                columns: &[addresses(&split.servers)],
                state: (Tone::Plain, &edit),
                state_width: width,
                chosen: None,
            };
            if entry.show(ui, &t, place) {
                *self = Split { domain: split.domain.clone(), servers: addresses(&split.servers) };
            }
        });
        rows::group(ui, cx, "", false, |group| self.form(group, cx, at, dns))
    }

    fn form(&mut self, group: &mut Group, cx: &Cx, at: &At, dns: &DnsAll) -> Option<Change> {
        let blocked = at.blocked(cx);
        let mut change = None;
        for (title, text, hint) in [
            ("tnet-dns-domain", &mut self.domain, "corp.example.com"),
            ("tnet-dns-domain-servers", &mut self.servers, "10.0.0.53"),
        ] {
            group.custom(Words::new(cx, title, &[]).row(), rows::FIELD, |ui| {
                rows::field(ui, cx, title, TextEdit::singleline(text).hint_text(hint));
            });
        }
        // Without nameservers it would remove the domain.
        let (domain, servers) = (self.domain.trim(), resolvers(&self.servers));
        let can = blocked.is_none() && !domain.is_empty() && !servers.is_empty();
        let words = Words::new(cx, "tnet-dns-domain-set", &["tnet-dns-split-info"]);
        if group.button_if(can, words.row(), &cx.t("admin-ask-change")).clicked() {
            change = Some(Change { resolvers: servers, ..at.change("dns.split", domain) });
        }
        if dns.split.iter().any(|split| split.domain == domain) {
            change = at.button(group, cx, ("tnet-dns-domain-remove", "dns.split"), domain).or(change);
        }
        change
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::testing::{about, run};
    use super::*;

    fn answer() -> Value {
        json!({"list": about(&["dns.servers", "dns.search", "dns.magic", "dns.split"]), "dns": {
            "servers": [{"address": "1.1.1.1"}, {"address": "9.9.9.9", "exit_node": true}],
            "split": [{"domain": "corp.example", "servers": [{"address": "10.0.0.53"}]}],
            "search": ["corp.example"], "magic": true,
        }})
    }

    fn shown(screen: &mut Screen, writable: bool, clicks: &[&str]) -> (Vec<Value>, String) {
        let (changes, window) =
            run(answer(), writable, clicks, &mut |ui, cx, profile| screen.ui(ui, cx, profile, &mut false));
        (changes, window.texts().join("\n"))
    }

    #[test]
    fn each_part_asks_only_about_itself() {
        let (changes, texts) = shown(&mut Screen::default(), true, &["MagicDNS"]);
        let base = json!({"profile": "p1", "action": "dns.magic", "targets": ["tailnet"], "value": "false"});
        assert_eq!(changes, [base]);
        assert!(texts.contains("Not known"), "an unknown switch is not off: {texts}");

        let (changes, _) = shown(&mut Screen::default(), true, &["Use 1.1.1.1 with an exit node too"]);
        let all = json!([{"address": "1.1.1.1", "exit_node": true}, {"address": "9.9.9.9", "exit_node": true}]);
        assert_eq!((&changes[0]["action"], &changes[0]["resolvers"]), (&json!("dns.servers"), &all));

        let mut screen = Screen { servers: Some("1.1.1.1 8.8.8.8".into()), ..Screen::default() };
        let (changes, _) = shown(&mut screen, true, &["Save"]);
        assert_eq!(changes[0]["resolvers"], json!([{"address": "1.1.1.1"}, {"address": "8.8.8.8"}]));
        assert!(changes[0].get("value").is_none());

        let mut screen = Screen { search: Some(String::new()), ..Screen::default() };
        let (changes, _) = shown(&mut screen, true, &["Save"]);
        let none = json!({"profile": "p1", "action": "dns.search", "targets": ["tailnet"]});
        assert_eq!(changes, [none]);
    }

    #[test]
    fn a_domain_is_only_removed_with_its_own_button() {
        let (entry, remove) = ("corp.example, Edit, 10.0.0.53", "Look…: Remove the domain");
        let (changes, texts) = shown(&mut Screen::default(), true, &[]);
        assert!(changes.is_empty() && !texts.contains("Remove the domain"), "no domain is chosen: {texts}");
        let (changes, _) = shown(&mut Screen::default(), true, &[entry, remove]);
        assert_eq!(changes, [json!({"profile": "p1", "action": "dns.split", "targets": ["corp.example"]})]);

        let split = Split { domain: "lab.example".into(), servers: " ".into() };
        let name = "Look…: Set the nameservers of the domain";
        let (changes, _) = shown(&mut Screen { split, ..Screen::default() }, true, &[name]);
        assert!(changes.is_empty(), "no nameservers would remove it: {changes:?}");
        let mut screen = Screen::default();
        let (changes, _) = shown(&mut screen, true, &[entry, name]);
        assert_eq!(changes[0]["resolvers"], json!([{"address": "10.0.0.53"}]));
        assert_eq!(changes[0]["targets"], json!(["corp.example"]));
    }

    #[test]
    fn a_read_only_profile_changes_nothing() {
        for clicks in [&["MagicDNS"][..], &["corp.example, Edit, 10.0.0.53", "Look…: Remove the domain"]] {
            let (changes, texts) = shown(&mut Screen::default(), false, clicks);
            assert!(changes.is_empty() && texts.contains("The profile is read-only"), "{clicks:?}: {changes:?}");
        }
    }
}
