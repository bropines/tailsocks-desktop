//! The webhooks of a tailnet. Their secrets are only in the dialog of
//! `change.rs`. The address of a new one can be like a password, so it is
//! forgotten when nobody looks.

use eframe::egui::text_edit::TextEditState;
use eframe::egui::{Id, TextEdit, Ui};
use tailsocks_backend::protocol::admin::{Change, Profile};
use tailsocks_backend::protocol::admin_tailnet::{Webhook, Webhooks};

use super::super::super::device::now;
use super::super::super::nodes;
use super::super::super::settings::rows::{self, Words};
use super::super::lists::{At, Entry, empty, state_width};
use super::super::loaded::Loaded;
use super::super::text;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::ui::Cx;

/// The same as in Android's `WebhookGroups`.
const EVENTS: [&str; 18] = [
    "nodeCreated",
    "nodeNeedsApproval",
    "nodeApproved",
    "nodeKeyExpiringInOneDay",
    "nodeKeyExpired",
    "nodeDeleted",
    "nodeSigned",
    "nodeNeedsSignature",
    "userCreated",
    "userNeedsApproval",
    "userApproved",
    "userSuspended",
    "userRestored",
    "userDeleted",
    "userRoleUpdated",
    "policyUpdate",
    "subnetIPForwardingNotEnabled",
    "exitNodeIPForwardingNotEnabled",
];
/// Those that somebody has to act on.
const USUAL: [&str; 4] = ["nodeNeedsApproval", "userNeedsApproval", "nodeKeyExpiringInOneDay", "nodeKeyExpired"];
const PROVIDERS: [&str; 5] = ["", "slack", "mattermost", "googlechat", "discord"];

#[derive(Default)]
pub struct Screen {
    pub list: Loaded<Webhooks>,
    /// The ID of the one whose details are shown, and the events that are
    /// chosen for it, if they are not those of the server.
    open: Option<(String, Option<Vec<String>>)>,
    form: Option<Form>,
}

struct Form {
    url: String,
    provider: String,
    events: Vec<String>,
}

impl Default for Form {
    fn default() -> Form {
        Form { url: String::new(), provider: String::new(), events: USUAL.map(str::to_owned).to_vec() }
    }
}

fn name(webhook: &Webhook) -> &str {
    if webhook.host.is_empty() { &webhook.id } else { &webhook.host }
}

fn provider(i18n: &I18n, provider: &str) -> String {
    let id = text::id("provider", if provider.is_empty() { "none" } else { provider });
    if i18n.has(&id) { i18n.t(&id) } else { provider.to_owned() }
}

fn url_field() -> Id {
    Id::unique("admin webhook address")
}

impl Screen {
    #[cfg(test)]
    pub fn type_url(&mut self, url: &str) {
        self.form = Some(Form { url: url.to_owned(), ..Form::default() });
    }

    #[cfg(test)]
    pub fn has_form(&self) -> bool {
        self.form.is_some()
    }

    /// Forgets what is typed, and also a form that was sent.
    pub fn forget(&mut self) {
        self.form = None;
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
        let data = self.list.data.as_ref()?;
        let at = At { profile, about: &data.list };
        if let Some((id, chosen)) = &mut self.open {
            let Some(webhook) = data.webhooks.iter().find(|w| w.id == *id) else {
                parts::empty_state(ui, &t, Icon::Send, &cx.t("admin-gone"), "", None);
                return None;
            };
            return details(ui, cx, &at, webhook, chosen);
        }
        if let Some(form) = &mut self.form {
            return form_ui(ui, cx, &at, form);
        }
        if at.knows("webhook.create") {
            let clicked = rows::group(ui, cx, "", false, |group| {
                let words = Words::new(cx, "tnet-webhook-new", &["tnet-webhook-new-info"]).blocked(at.blocked(cx));
                group.button(words.row(), &cx.t("admin-create")).clicked()
            });
            if clicked {
                self.form = Some(Form::default());
                ui.ctx().request_repaint();
            }
        }
        let width = state_width(ui, cx, &["tnet-webhook-events"]);
        let mut opened = None;
        nodes::rows(ui, &t, data.webhooks.len(), |ui, n, place| {
            let webhook = &data.webhooks[n];
            let count = cx.i18n.tf("tnet-webhook-count", &[("count", (webhook.events.len() as i64).into())]);
            let entry = Entry {
                id: Id::unique(("admin webhook", &profile.id, &webhook.id)),
                name: name(webhook),
                columns: &[provider(cx.i18n, &webhook.provider), webhook.creator.clone()],
                state: (Tone::Plain, &count),
                state_width: width,
                chosen: None,
            };
            if entry.show(ui, &t, place) {
                opened = Some((webhook.id.clone(), None));
            }
        });
        if data.webhooks.is_empty() {
            empty(ui, &t, cx, false);
        }
        if opened.is_some() {
            self.open = opened;
        }
        None
    }
}

/// A switch for each event. Those that are new to us stay chosen until
/// somebody turns them off. Returns whether something was clicked.
fn events_ui(ui: &mut Ui, cx: &Cx, events: &mut Vec<String>, old: &[String], can: bool) -> bool {
    let new = old.iter().map(String::as_str).filter(|event| !EVENTS.contains(event));
    let all: Vec<_> = EVENTS.into_iter().chain(new).collect();
    let mut clicked = false;
    rows::group(ui, cx, "tnet-webhook-events", !can, |group| {
        for event in all {
            let mut on = events.iter().any(|e| e == event);
            let words = Words::named(text::value(cx.i18n, "webhook.events", event));
            if group.switch(words.row(), &mut on).clicked() {
                events.retain(|e| e != event);
                if on {
                    events.push(event.to_owned());
                }
                clicked = true;
            }
        }
    });
    clicked
}

fn details(ui: &mut Ui, cx: &Cx, at: &At, webhook: &Webhook, chosen: &mut Option<Vec<String>>) -> Option<Change> {
    let t = Tokens::new(cx.theme);
    let created = if webhook.created == 0 { String::new() } else { text::ago(cx.i18n, webhook.created, now()) };
    let facts = [
        ("tnet-webhook-provider", provider(cx.i18n, &webhook.provider)),
        ("admin-owner", webhook.creator.clone()),
        ("admin-created", created),
        ("admin-id", webhook.id.clone()),
    ];
    parts::setting_group(ui, &t, cx.i18n, name(webhook), |group| {
        for (id, line) in facts.iter().filter(|(_, line)| !line.is_empty()) {
            group.fact(Row::new(&cx.t(id)).state(Tone::Plain, line));
        }
    });
    let mut events = chosen.clone().unwrap_or_else(|| webhook.events.clone());
    let can = at.blocked(cx).is_none() && at.knows("webhook.events");
    if events_ui(ui, cx, &mut events, &webhook.events, can) {
        *chosen = Some(events.clone());
    }
    rows::group(ui, cx, "admin-changes", false, |group| {
        let mut change = None;
        if chosen.is_some() && at.knows("webhook.events") {
            let words = Words::new(cx, "tnet-webhook-save", &[]);
            if group.button_if(can && !events.is_empty(), words.row(), &cx.t("admin-ask-change")).clicked() {
                change = Some(Change { values: events, ..at.change("webhook.events", &webhook.id) });
            }
        }
        for (title, action) in [
            ("tnet-webhook-test", "webhook.test"),
            ("tnet-webhook-rotate", "webhook.rotate"),
            ("tnet-webhook-delete", "webhook.delete"),
        ] {
            change = at.button(group, cx, (title, action), &webhook.id).or(change.take());
        }
        change
    })
}

fn form_ui(ui: &mut Ui, cx: &Cx, at: &At, form: &mut Form) -> Option<Change> {
    rows::group(ui, cx, "tnet-webhook-new", false, |group| {
        let words = Words::new(cx, "tnet-webhook-url", &["tnet-webhook-url-info"]);
        group.custom(words.row(), rows::FIELD, |ui| {
            let edit = TextEdit::singleline(&mut form.url).id(url_field()).hint_text("https://");
            rows::field(ui, cx, "tnet-webhook-url", edit);
            // Undo must never know it, whatever happens to this page.
            if let Some(mut state) = TextEditState::load(ui.ctx(), url_field()) {
                state.clear_undoer();
                state.store(ui.ctx(), url_field());
            }
        });
        let all = PROVIDERS.map(|id| (id.to_owned(), provider(cx.i18n, id)));
        let words = Words::new(cx, "tnet-webhook-provider", &["tnet-webhook-provider-info"]);
        if let Some(chosen) = group.choice(words.row(), &form.provider, &all) {
            form.provider = chosen;
        }
    });
    let can = at.blocked(cx).is_none();
    events_ui(ui, cx, &mut form.events, &[], can);
    let can = can && !form.url.trim().is_empty() && !form.events.is_empty();
    let clicked = rows::group(ui, cx, "", false, |group| {
        let words = Words::new(cx, "admin-look", &[]);
        group.button_if(can, words.row(), &cx.t("admin-ask-change")).clicked()
    });
    clicked.then(|| Change {
        value: form.url.trim().to_owned(),
        provider: form.provider.clone(),
        values: form.events.clone(),
        ..at.change("webhook.create", "")
    })
}

#[cfg(test)]
mod tests {
    use eframe::egui::Context;
    use serde_json::{Value, json};

    use super::super::testing::{about, run};
    use super::*;

    const ACTIONS: [&str; 5] = ["webhook.create", "webhook.events", "webhook.test", "webhook.rotate", "webhook.delete"];

    fn shown(screen: &mut Screen, writable: bool, clicks: &[&str]) -> (Vec<Value>, String) {
        let answer = json!({"list": about(&ACTIONS), "webhooks": [
            {"id": "12345", "host": "hooks.example.com", "provider": "slack", "events": ["aNewEvent", "nodeCreated"]},
        ]});
        let (changes, window) =
            run(answer, writable, clicks, &mut |ui, cx, profile| screen.ui(ui, cx, profile, &mut false));
        (changes, window.texts().join("\n"))
    }

    fn opened() -> Screen {
        Screen { open: Some(("12345".into(), None)), ..Screen::default() }
    }

    #[test]
    fn a_new_one_needs_an_address_and_is_forgotten() {
        let look = "Look…: See what would change";
        let mut screen = Screen { form: Some(Form::default()), ..Screen::default() };
        assert!(shown(&mut screen, true, &[look]).0.is_empty());

        let form = Form { url: " https://hooks.example.com/x ".into(), ..Form::default() };
        let mut screen = Screen { form: Some(form), ..Screen::default() };
        let (changes, _) = shown(&mut screen, true, &[look]);
        let want = json!({"profile": "p1", "action": "webhook.create", "value": "https://hooks.example.com/x",
            "values": USUAL});
        assert_eq!(changes, [want]);
        screen.forget();
        assert!(screen.form.is_none());
    }

    #[test]
    fn undo_never_knows_the_address() {
        const ADDRESS: &str = "https://hooks.example.com/services/T0SECRET";
        let has_undo = |ctx: &Context| {
            let state = TextEditState::load(ctx, url_field()).unwrap();
            let now = (state.cursor.char_range().unwrap_or_default(), String::new());
            state.undoer().has_undo(&now)
        };
        let mut screen = Screen::default();
        screen.type_url(ADDRESS);
        let (mut frames, mut checked) = (0, 0);
        let answer = json!({"list": about(&ACTIONS), "webhooks": []});
        run(answer, true, &[], &mut |ui, cx, profile| {
            frames += 1;
            let mut state = TextEditState::load(ui.ctx(), url_field()).unwrap_or_default();
            let mut undoer = state.undoer();
            undoer.add_undo(&(Default::default(), ADDRESS.to_owned()));
            state.set_undoer(undoer);
            state.store(ui.ctx(), url_field());
            assert!(has_undo(ui.ctx()), "CONTROL: there is something to bring back");
            let change = screen.ui(ui, cx, profile, &mut false);
            if screen.list.data.is_some() {
                assert!(!has_undo(ui.ctx()), "in frame {frames}");
                checked += 1;
            }
            change
        });
        assert!(checked > 0, "CONTROL: the field was drawn");
    }

    #[test]
    fn new_events_stay_when_others_change() {
        let name = "A device was removed";
        let (changes, texts) = shown(&mut opened(), true, &[name, "Look…: Save the events"]);
        assert!(texts.contains("aNewEvent"), "{texts}");
        assert_eq!(changes[0]["values"], json!(["aNewEvent", "nodeCreated", "nodeDeleted"]));
        let (changes, _) = shown(&mut opened(), false, &[name]);
        assert!(changes.is_empty());
    }

    #[test]
    fn each_button_asks_about_its_action() {
        for (title, action) in [
            ("Send a test event", "webhook.test"),
            ("Make a new secret", "webhook.rotate"),
            ("Delete the webhook", "webhook.delete"),
        ] {
            let (changes, _) = shown(&mut opened(), true, &[format!("Look…: {title}").as_str()]);
            assert_eq!(changes, [json!({"profile": "p1", "action": action, "targets": ["12345"]})]);
        }
    }

    #[test]
    fn every_event_and_service_has_a_text() {
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            for event in EVENTS {
                assert_ne!(text::value(&i18n, "webhook.events", event), event, "{language}");
            }
            assert!(USUAL.iter().all(|event| EVENTS.contains(event)));
            for id in PROVIDERS {
                assert_ne!(provider(&i18n, id), id, "{language}");
            }
        }
    }
}
