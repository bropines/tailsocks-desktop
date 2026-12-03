//! The two protections of the WebDAV proxy that can be turned off. They are on
//! its own page and with the other protections in the settings.

use std::collections::HashMap;

use eframe::egui::{Context, Label, Ui};
use tailsocks_backend::protocol::DriveProxy;
use tailsocks_backend::{Account, Call, Link};

use super::page;
use super::settings::edit::Action;
use super::settings::rows::{self, Words};
use crate::design::Tone;
use crate::ui::Cx;

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Guard {
    Redirects,
    Pages,
}

/// What there is to say about one of them. All are messages.
struct Texts {
    title: &'static str,
    hint: &'static str,
    off: &'static str,
    ask: &'static str,
    risk: &'static str,
}

impl Guard {
    const ALL: [Guard; 2] = [Guard::Redirects, Guard::Pages];

    fn texts(self) -> Texts {
        match self {
            Guard::Redirects => Texts {
                title: "drive-guard-redirects",
                hint: "drive-guard-redirects-hint",
                off: "drive-guard-redirects-off",
                ask: "drive-guard-redirects-ask",
                risk: "drive-guard-redirects-risk",
            },
            Guard::Pages => Texts {
                title: "drive-guard-pages",
                hint: "drive-guard-pages-hint",
                off: "drive-guard-pages-off",
                ask: "drive-guard-pages-ask",
                risk: "drive-guard-pages-risk",
            },
        }
    }

    /// The layer says what is allowed without the protection.
    fn is_on(self, proxy: &DriveProxy) -> bool {
        match self {
            Guard::Redirects => !proxy.allow_redirects,
            Guard::Pages => !proxy.allow_any_pages,
        }
    }

    /// Changes this one and nothing else.
    fn turn(self, id: &str, on: bool) -> Call {
        Call::DriveProxy {
            id: id.to_owned(),
            on: None,
            read_only: None,
            allow_redirects: (self == Guard::Redirects).then_some(!on),
            allow_any_pages: (self == Guard::Pages).then_some(!on),
            new_port: false,
            new_password: false,
        }
    }
}

/// Those of all accounts, by their ID, see `exit_guard`.
#[derive(Default)]
pub struct Forms(HashMap<String, Form>);

impl Forms {
    pub fn of(&mut self, cx: &Cx, account: &Account) -> &mut Form {
        self.0.retain(|id, _| cx.view.snapshot.accounts.iter().any(|a| a.id == *id));
        self.0.entry(account.id.clone()).or_default()
    }

    /// See [`Form::holds`]. `id` is the account's.
    pub fn holds(&self, ctx: &Context, id: &str) -> bool {
        self.0.get(id).is_some_and(|form| form.holds(ctx))
    }
}

/// Of one account.
#[derive(Default)]
pub struct Form {
    /// The last frame with it.
    drawn: u64,
    change: Action,
    /// Something was changed since the user has come here.
    changed: bool,
    /// What the user wants to turn off.
    pub asking: Option<Guard>,
}

impl Form {
    /// A call, its error or a question is open here. It also stays after a
    /// change, until the user leaves the page.
    pub fn holds(&self, ctx: &Context) -> bool {
        let here = ctx.cumulative_frame_nr() <= self.drawn + 1;
        self.change.job.is_some() || !self.change.error.is_empty() || here && (self.changed || self.asking.is_some())
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, account: &Account) {
        let frame = ui.ctx().cumulative_frame_nr();
        if frame > self.drawn + 1 {
            (self.asking, self.changed) = (None, false); // nobody expects the question any more
        }
        self.drawn = frame;
        let (busy, mut send) = (self.change.busy(), None);
        self.changed |= self.change.answer.take().is_some();
        rows::group(ui, cx, "drive-guard", busy, |group| {
            for guard in Guard::ALL {
                let texts = guard.texts();
                let words = Words::new(cx, texts.title, &[texts.hint, "drive-proxy-breaks"]);
                // An older layer has no such proxy, which is not "off".
                let on = account.drive_proxy.as_ref().map(|proxy| guard.is_on(proxy));
                let words = match on {
                    None => words.line(cx.t("more-old-layer")),
                    Some(true) => words,
                    Some(false) => words.state(Tone::Warn, cx.t(texts.off)),
                };
                match rows::switch(group, &words.blocked(rows::offline(cx)), on) {
                    Some(true) => send = Some(guard.turn(&account.id, true)),
                    Some(false) => self.asking = Some(guard),
                    None => {}
                }
            }
        });
        if let Some(call) = send {
            self.change.send(ui, cx, call);
        }
        rows::result(ui, cx, "drive guard", busy.then_some("drive-proxy-working"), &self.change.error);
        self.question(ui, cx, account, busy);
    }

    fn question(&mut self, ui: &Ui, cx: &Cx, account: &Account, busy: bool) {
        let Some(guard) = self.asking else { return };
        let texts = guard.texts();
        let question = page::Question {
            id: &format!("drive guard {}", account.id),
            title: &cx.t(texts.ask),
            yes: &cx.t("drive-guard-yes"),
            cancel: &cx.t("app-cancel"),
            can: cx.view.link == Link::Connected && !busy,
        };
        let answer = question.ask(ui.ctx(), &page::tokens(ui.ctx(), cx), |ui| {
            ui.add_space(4.0);
            ui.add(Label::new(cx.t(texts.risk)).wrap());
        });
        if answer == Some(true) {
            self.change.send(ui, cx, guard.turn(&account.id, false));
        }
        if answer.is_some() {
            self.asking = None;
        }
    }
}

#[cfg(test)]
mod tests {
    use serde_json::{Value, json, to_value};
    use tailsocks_backend::Error;

    use super::super::nodes::testing::{Window, account};
    use super::*;

    const ALL: [(Guard, &str, &str, &str, &str); 2] = [
        (
            Guard::Redirects,
            "Block redirects from devices",
            "Allow redirects from devices?",
            "kill switch",
            "allow_redirects",
        ),
        (
            Guard::Pages,
            "Protect pages opened in a browser",
            "Stop protecting pages?",
            "read or change files",
            "allow_any_pages",
        ),
    ];

    fn with(proxy: DriveProxy) -> Account {
        Account { drive_proxy: Some(proxy), ..account(0) }
    }

    fn allowing() -> DriveProxy {
        DriveProxy { allow_redirects: true, allow_any_pages: true, ..DriveProxy::default() }
    }

    fn draw(forms: &mut Forms) -> impl FnMut(&mut Ui, &mut Cx) + '_ {
        |ui, cx| {
            let account = cx.account().unwrap().clone();
            forms.of(cx, &account).ui(ui, cx, &account);
        }
    }

    /// What was sent since the last time.
    fn params(window: &Window) -> Vec<Value> {
        let calls = window.fake.calls.lock().unwrap().drain(..).collect::<Vec<_>>();
        calls.iter().map(|call| to_value(call).unwrap()["params"].take()).collect()
    }

    /// What an old file or a layer leaves out is protected.
    #[test]
    fn both_are_on_by_default() {
        let proxy: DriveProxy = serde_json::from_value(json!({"state": "open"})).unwrap();
        assert!(Guard::ALL.iter().all(|guard| guard.is_on(&proxy)));
        assert!(Guard::ALL.iter().all(|guard| !guard.is_on(&allowing())));
        for (guard, ..) in ALL {
            let one = DriveProxy {
                allow_redirects: guard == Guard::Redirects,
                allow_any_pages: guard == Guard::Pages,
                ..DriveProxy::default()
            };
            for other in Guard::ALL {
                assert_eq!(other.is_on(&one), other != guard, "{other:?}");
            }
        }
    }

    #[test]
    fn only_turning_one_off_is_asked_first() {
        for (guard, title, question, risk, key) in ALL {
            let (mut forms, mut window) = (Forms::default(), Window::new(vec![with(DriveProxy::default())]));
            let mut draw = draw(&mut forms);
            window.settle(&mut draw);
            let off = window.i18n.t(guard.texts().off);
            assert!(!window.shows(&off));
            window.click(title, &mut draw);
            assert!(params(&window).is_empty(), "{title}: it was only asked");
            assert!(window.shows(question) && window.shows(risk), "{title}: {:?}", window.texts());
            window.click("Cancel", &mut draw);
            assert!(params(&window).is_empty() && !window.shows(question));
            window.click(title, &mut draw);
            window.click("Turn off", &mut draw);
            assert_eq!(params(&window), [json!({"id": "a1", key: true})]);
            assert!(!window.shows(&off), "the layer has not said so yet");

            window.change(|a| a.drive_proxy = Some(allowing()));
            window.settle(&mut draw);
            assert!(window.shows(&off), "{:?}", window.texts());
            window.click(title, &mut draw);
            assert_eq!(params(&window), [json!({"id": "a1", key: false})], "a protection needs no question");
            assert!(!window.shows(question));
        }
    }

    #[test]
    fn a_question_a_call_and_its_error_stay_with_their_account() {
        let (mut forms, title) = (Forms::default(), ALL[0].1);
        let both = vec![with(allowing()), Account { id: "a2".into(), ..with(allowing()) }];
        let mut window = Window::new(both);
        let failed = Error { reason_code: String::new(), code: "failed".into(), message: "it is not certain".into() };
        window.fake.answers.lock().unwrap().push(Err(failed));
        window.click(title, &mut draw(&mut forms));
        assert!(window.shows("it is not certain"), "{:?}", window.texts());
        window.account = Some("a2".into());
        window.settle(&mut draw(&mut forms));
        assert!(!window.shows("it is not certain"), "{:?}", window.texts());
        forms.0.get_mut("a1").unwrap().change.job = Some(Default::default());
        params(&window);
        window.click(title, &mut draw(&mut forms));
        assert_eq!(params(&window)[0]["id"], "a2", "the other one's call does not block it");
        window.account = Some("a1".into());
        window.click(title, &mut draw(&mut forms));
        assert!(params(&window).is_empty() && window.shows("it is not certain"), "{:?}", window.texts());

        // A question that is open when the account changes.
        let mut forms = Forms::default();
        window.change(|a| a.drive_proxy = Some(DriveProxy::default()));
        let mut snapshot = window.fake.view.lock().unwrap().snapshot.as_ref().clone();
        for a in &mut snapshot.accounts {
            a.drive_proxy = Some(DriveProxy::default());
        }
        window.fake.view.lock().unwrap().snapshot = std::sync::Arc::new(snapshot);
        window.click(title, &mut draw(&mut forms));
        assert!(window.shows(ALL[0].2));
        window.account = Some("a2".into());
        window.settle(&mut draw(&mut forms));
        assert!(!window.shows(ALL[0].2), "nobody has asked this: {:?}", window.texts());
        window.account = Some("a1".into());
        window.settle(&mut draw(&mut forms));
        assert!(!window.shows(ALL[0].2) && params(&window).is_empty(), "nobody expects it any more");
    }

    #[test]
    fn what_is_not_known_is_not_off() {
        let mut forms = Forms::default();
        let mut window = Window::new(vec![account(0)]);
        let mut draw = draw(&mut forms);
        for (guard, title, question, ..) in ALL {
            window.click(title, &mut draw);
            let off = window.i18n.t(guard.texts().off);
            assert!(!window.shows(question) && !window.shows(&off), "{:?}", window.texts());
        }
        assert!(window.shows(&window.i18n.t("more-old-layer")) && params(&window).is_empty());

        window.change(|a| a.drive_proxy = Some(allowing()));
        window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
        window.click(ALL[0].1, &mut draw);
        assert!(params(&window).is_empty(), "it was sent without the layer");
    }

    #[test]
    fn everything_fits() {
        for (at, mut window) in Window::all(&[with(allowing())]) {
            let mut forms = Forms::default();
            let seen = window.walk(&at, &mut draw(&mut forms));
            assert!(seen.contains(&window.i18n.t("drive-guard-pages")), "{at}: {seen:?}");
            for guard in Guard::ALL {
                window.settle(&mut draw(&mut forms));
                forms.0.get_mut("a1").unwrap().asking = Some(guard);
                window.settle(&mut draw(&mut forms));
                let yes = window.i18n.t("drive-guard-yes");
                assert!(window.shows(&yes), "{at} {guard:?}: {:?}", window.texts());
            }
        }
    }
}
