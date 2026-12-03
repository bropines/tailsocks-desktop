//! The services that tell Tailscale about devices. A secret that somebody types
//! is forgotten when nobody looks, and after the question has it.

use eframe::egui::text_edit::TextEditState;
use eframe::egui::{Id, TextEdit, Ui};
use tailsocks_backend::protocol::admin::{Change, Profile};
use tailsocks_backend::protocol::admin_access::{Integration, Posture, PostureParams};

use super::super::super::device::now;
use super::super::super::nodes;
use super::super::super::settings::rows::{self, Words};
use super::super::lists::{At, Entry, empty, state_width};
use super::super::loaded::Loaded;
use super::super::text;
use crate::design::parts::{self, Group, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// Those of Tailscale's own client.
const PROVIDERS: [&str; 8] = ["falcon", "fleet", "huntress", "intune", "jamfpro", "kandji", "kolide", "sentinelone"];

#[derive(Default)]
pub struct Screen {
    pub list: Loaded<Posture>,
    open: Option<Open>,
    /// Of a new one.
    form: Option<PostureParams>,
    /// What is typed for the new one or the open one.
    secret: String,
}

struct Open {
    id: String,
    /// What is typed, and what it was then.
    form: Option<(PostureParams, PostureParams)>,
}

fn provider(i18n: &I18n, provider: &str) -> String {
    let id = text::id("posture", provider);
    if i18n.has(&id) { i18n.t(&id) } else { provider.to_owned() }
}

fn secret_field() -> Id {
    Id::unique("admin posture secret")
}

fn fields(group: &mut Group, cx: &Cx, form: &mut PostureParams) {
    for (id, text) in [
        ("access-posture-cloud", &mut form.cloud),
        ("access-posture-client", &mut form.client),
        ("access-posture-tenant", &mut form.tenant),
    ] {
        let words = Words::new(cx, id, &[format!("{id}-info").as_str()]);
        group.custom(words.row(), rows::FIELD, |ui| {
            rows::field(ui, cx, id, TextEdit::singleline(text));
        });
    }
}

fn secret_row(group: &mut Group, cx: &Cx, secret: &mut String) {
    let words = Words::new(cx, "access-posture-secret", &["access-posture-secret-info"]);
    group.custom(words.row(), rows::FIELD, |ui| {
        let edit = TextEdit::singleline(secret).id(secret_field()).password(true);
        rows::field(ui, cx, "access-posture-secret", edit);
        // Undo must never know it, whatever happens to this page.
        if let Some(mut state) = TextEditState::load(ui.ctx(), secret_field()) {
            state.clear_undoer();
            state.store(ui.ctx(), secret_field());
        }
    });
}

/// The button that asks about what is typed. `title` is a message.
fn look(group: &mut Group, cx: &Cx, at: &At, title: &str, can: bool) -> bool {
    let words = Words::new(cx, title, &[]).blocked(at.blocked(cx));
    group.button_if(can, words.row(), &cx.t("admin-ask-change")).clicked()
}

impl Screen {
    #[cfg(test)]
    pub fn type_secret(&mut self, secret: &str) {
        self.secret = secret.to_owned();
    }

    #[cfg(test)]
    pub fn has_typed(&self) -> bool {
        !self.secret.is_empty()
    }

    /// Forgets the secret that is typed.
    pub fn forget(&mut self) {
        self.secret = String::new();
    }

    /// After a change, nothing that was read before is certain.
    pub fn refresh(&mut self) {
        self.list.refresh();
        self.form = None;
        if let Some(open) = &mut self.open {
            open.form = None;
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
            self.forget();
            ui.ctx().request_repaint();
        }
        let data = self.list.data.as_ref()?;
        let at = At { profile, about: &data.list };
        if let Some(open) = &mut self.open {
            let Some(integration) = data.integrations.iter().find(|i| i.id == open.id) else {
                parts::empty_state(ui, &t, Icon::Shield, &cx.t("admin-gone"), "", None);
                return None;
            };
            return details(ui, cx, &at, (integration, open), &mut self.secret);
        }
        if let Some(form) = &mut self.form {
            let all = PROVIDERS.map(|id| (id.to_owned(), provider(cx.i18n, id)));
            let clicked = rows::group(ui, cx, "access-posture-new", false, |group| {
                let words = Words::new(cx, "access-posture-provider", &["access-posture-provider-info"]);
                if let Some(chosen) = group.choice(words.row(), &form.provider, &all) {
                    form.provider = chosen;
                }
                fields(group, cx, form);
                secret_row(group, cx, &mut self.secret);
                look(group, cx, &at, "admin-look", !self.secret.trim().is_empty())
            });
            // Only the question needs it now.
            return clicked.then(|| Change {
                posture: Some(form.clone()),
                secret: std::mem::take(&mut self.secret),
                ..at.change("posture.create", "")
            });
        }
        if at.knows("posture.create") {
            let clicked = rows::group(ui, cx, "", false, |group| {
                let words = Words::new(cx, "access-posture-new", &["access-posture-new-info"]).blocked(at.blocked(cx));
                group.button(words.row(), &cx.t("admin-create")).clicked()
            });
            if clicked {
                self.form = Some(PostureParams { provider: PROVIDERS[0].to_owned(), ..PostureParams::default() });
                ui.ctx().request_repaint();
            }
        }
        let (width, mut opened) = (state_width(ui, cx, &["access-posture-failed", "access-posture-works"]), None);
        nodes::rows(ui, &t, data.integrations.len(), |ui, n, place| {
            let integration = &data.integrations[n];
            let name = provider(cx.i18n, &integration.params.provider);
            let (tone, state) = state(cx.i18n, integration);
            let entry = Entry {
                id: Id::unique(("admin posture", &profile.id, &integration.id)),
                name: &name,
                columns: &[integration.params.cloud.clone(), integration.params.client.clone()],
                state: (tone, &state),
                state_width: width,
                chosen: None,
            };
            if entry.show(ui, &t, place) {
                opened = Some(Open { id: integration.id.clone(), form: None });
            }
        });
        if data.integrations.is_empty() {
            empty(ui, &t, cx, false);
        }
        if opened.is_some() {
            self.open = opened;
        }
        None
    }
}

/// Without an error it only works if there was a time.
fn state(i18n: &I18n, integration: &Integration) -> (Tone, String) {
    match (integration.error.as_str(), integration.synced) {
        ("", 0) => (Tone::Unknown, i18n.t("admin-unknown")),
        ("", _) => (Tone::Good, i18n.t("access-posture-works")),
        _ => (Tone::Bad, i18n.t("access-posture-failed")),
    }
}

fn details(
    ui: &mut Ui,
    cx: &Cx,
    at: &At,
    (integration, open): (&Integration, &mut Open),
    secret: &mut String,
) -> Option<Change> {
    let t = Tokens::new(cx.theme);
    let ago = |at: i64| if at == 0 { String::new() } else { text::ago(cx.i18n, at, now()) };
    let count = |count: Option<i64>| count.map(|count| count.to_string()).unwrap_or_default();
    let (tone, state) = state(cx.i18n, integration);
    let facts = [
        ("admin-state", tone, state),
        ("access-posture-error", Tone::Bad, integration.error.clone()),
        ("access-posture-synced", Tone::Plain, ago(integration.synced)),
        ("access-posture-updated", Tone::Plain, ago(integration.updated)),
        ("access-posture-hosts", Tone::Plain, count(integration.hosts)),
        ("access-posture-matched", Tone::Plain, count(integration.matched)),
        ("admin-id", Tone::Plain, integration.id.clone()),
    ];
    let title = text::short(&provider(cx.i18n, &integration.params.provider));
    parts::setting_group(ui, &t, cx.i18n, &title, |group| {
        for (id, tone, line) in facts.iter().filter(|(.., line)| !line.is_empty()) {
            group.fact(Row::new(&cx.t(id)).state(*tone, line).info(line));
        }
    });
    let mut change = None;
    let current = PostureParams { provider: String::new(), ..integration.params.clone() };
    rows::group(ui, cx, "admin-changes", false, |group| {
        if at.knows("posture.edit") {
            // What somebody else has changed meanwhile must not come back.
            let typed = open.form.take().filter(|(was, _)| *was == current);
            let (_, form) = open.form.insert(typed.unwrap_or_else(|| (current.clone(), current.clone())));
            fields(group, cx, form);
            if look(group, cx, at, "access-posture-save", *form != current) {
                let posture = Some(form.clone());
                change = Some(Change { posture, ..at.change("posture.edit", &integration.id) });
            }
        }
        if at.knows("posture.secret") {
            secret_row(group, cx, secret);
            if look(group, cx, at, "access-posture-replace", !secret.trim().is_empty()) {
                let secret = std::mem::take(secret);
                change = Some(Change { secret, ..at.change("posture.secret", &integration.id) });
            }
        }
        let deleted = at.button(group, cx, ("access-posture-delete", "posture.delete"), &integration.id);
        change = deleted.or(change.take());
    });
    change
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json};

    use super::super::testing::{about, run};
    use super::*;

    const SECRET: &str = "example-posture-secret";

    fn shown(screen: &mut Screen, writable: bool, clicks: &[&str]) -> (Vec<Value>, String) {
        let actions = about(&["posture.create", "posture.edit", "posture.secret", "posture.delete"]);
        let answer = json!({"list": actions, "integrations": [
            {"id": "p1", "provider": "intune", "cloud": "global", "client": "c", "error": "the reason", "synced": now()},
            {"id": "p2", "provider": "a-new-one"}]});
        let (changes, window) =
            run(answer, writable, clicks, &mut |ui, cx, profile| screen.ui(ui, cx, profile, &mut false));
        (changes, window.texts().join("\n"))
    }

    fn opened(id: &str) -> Screen {
        Screen { open: Some(Open { id: id.into(), form: None }), ..Screen::default() }
    }

    #[test]
    fn a_new_one_needs_a_secret_which_leaves_with_the_question() {
        let look = "Look…: See what would change";
        let form = PostureParams { provider: "kolide".into(), client: "c".into(), ..PostureParams::default() };
        let mut screen = Screen { form: Some(form), ..Screen::default() };
        assert!(shown(&mut screen, true, &[look]).0.is_empty());
        screen.list = Loaded::default();
        screen.type_secret(SECRET);
        assert!(shown(&mut screen, false, &[look]).0.is_empty() && screen.has_typed(), "it is read-only");
        screen.list = Loaded::default();
        let (changes, texts) = shown(&mut screen, true, &[look]);
        let want = json!({"profile": "p1", "action": "posture.create", "secret": SECRET,
            "posture": {"provider": "kolide", "client": "c"}});
        assert_eq!(changes, [want]);
        assert!(!screen.has_typed() && !texts.contains(SECRET), "{texts}");
    }

    #[test]
    fn an_edit_needs_no_secret_and_a_new_secret_no_edit() {
        let mut screen = opened("p1");
        screen.type_secret(SECRET);
        let (changes, texts) = shown(&mut screen, true, &["Look…: Save these values", "Look…: Replace the secret"]);
        let want = json!({"profile": "p1", "action": "posture.secret", "targets": ["p1"], "secret": SECRET});
        assert_eq!(changes, [want], "nothing else differs");
        assert!(!screen.has_typed() && texts.contains("the reason"), "{texts}");

        screen.type_secret(SECRET);
        screen.open.as_mut().unwrap().form.as_mut().unwrap().1.client = "new".into();
        screen.list = Loaded::default();
        let (changes, _) = shown(&mut screen, true, &["Look…: Save these values"]);
        let want = json!({"profile": "p1", "action": "posture.edit", "targets": ["p1"],
            "posture": {"cloud": "global", "client": "new"}});
        assert_eq!(changes, [want]);

        // It was another one when the user typed.
        let open = screen.open.as_mut().unwrap();
        open.form.as_mut().unwrap().0.cloud = "older".into();
        screen.list = Loaded::default();
        assert!(shown(&mut screen, true, &["Look…: Save these values"]).0.is_empty());
        screen.forget();
        assert!(!screen.has_typed());
    }

    #[test]
    fn without_a_time_nobody_knows_if_it_works() {
        let i18n = I18n::new(Some("en"));
        let state = |error: &str, synced: i64| {
            state(&i18n, &Integration { error: error.into(), synced, ..Integration::default() }).0
        };
        assert_eq!([state("", 0), state("", 1), state("x", 0)], [Tone::Unknown, Tone::Good, Tone::Bad]);
        let (changes, texts) = shown(&mut opened("p2"), true, &["Look…: Remove the service"]);
        assert_eq!(changes, [json!({"profile": "p1", "action": "posture.delete", "targets": ["p2"]})]);
        assert!(texts.contains("a-new-one") && texts.contains("Not known"), "{texts}");
    }
}
