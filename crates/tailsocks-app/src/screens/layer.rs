//! Says that the layer is of another build than the app, and replaces it
//! after a click. Quitting the app does not end the layer, so after an update
//! the old one would go on running for days.

use std::sync::{Arc, Mutex};

use eframe::egui::{Context, Id, Ui};
use tailsocks_backend::protocol::SendState;
use tailsocks_backend::{Age, Build, Link, Snapshot, View};

use super::page;
use super::settings::rows::{self, Words};
use crate::design::Tone;
use crate::design::parts::{self, Group};
use crate::errors::Failure;
use crate::general::about;
use crate::general::login_item::LoginItem;
use crate::ui::{Cx, Job};

/// The last click. It is the same on every page, so it is in egui's memory.
#[derive(Clone, Default)]
struct Replacement(Arc<Mutex<State>>);

#[derive(Default)]
struct State {
    job: Option<Job>,
    error: Failure,
}

impl Replacement {
    fn of(ctx: &Context) -> Replacement {
        ctx.data_mut(|d| d.get_temp_mut_or_default::<Replacement>(Id::unique("replacing the layer")).clone())
    }

    /// Looks for the answer. Returns whether it still runs, and what failed.
    fn update(&self) -> (bool, Failure) {
        let mut state = self.0.lock().unwrap();
        if let Some(answer) = state.job.as_ref().and_then(Job::take) {
            state.job = None;
            // Its own words say more than the text for the code.
            state.error = answer.err().map(|e| Failure::from(e.message)).unwrap_or_default();
        }
        (state.job.is_some(), state.error.clone())
    }

    fn start(&self, ui: &Ui, cx: &Cx, old: Build) {
        let job = cx.replace(ui, old);
        *self.0.lock().unwrap() = State { job: Some(job), error: Failure::default() };
    }

    fn dismiss(&self) {
        self.0.lock().unwrap().error.clear();
    }
}

/// How old the connected layer is, next to `own`.
fn age(view: &View, layer: Option<Build>, own: &Build) -> Option<(Age, Build)> {
    let layer = layer.filter(|_| view.link == Link::Connected)?;
    Some((layer.age(own), layer))
}

/// Files that the end of the layer would interrupt. Those that arrive are
/// only interrupted if their account restarts.
fn transfers(snapshot: &Snapshot) -> bool {
    snapshot.accounts.iter().filter_map(|a| a.taildrop.as_ref()).any(|t| {
        let sending = t.sends.iter().any(|s| matches!(s.state, SendState::Queued | SendState::Sending));
        sending || !t.incoming.is_empty()
    })
}

/// What replacing it does, as messages. All of it is behind an "i".
const EFFECTS: [&str; 2] = ["layer-effects", "layer-files"];

/// What else the user must know now, before the click. It is always visible.
fn warnings(cx: &Cx) -> Vec<Words> {
    let warning = |title, line| Words::new(cx, title, &[]).state(Tone::Bad, cx.t(line));
    let files = transfers(&cx.view.snapshot).then(|| warning("layer-files-now", "layer-files-short"));
    // The new one starts from where this app is.
    let place = LoginItem::real().and_then(|item| item.place());
    files.into_iter().chain(place.map(|place| warning("layer-place", place.text()))).collect()
}

/// What the user must know before the click, for above a page.
pub fn effects(ui: &mut Ui, cx: &Cx) {
    let words = Words::new(cx, "layer-effects-title", &EFFECTS);
    rows::group(ui, cx, "", false, |group| {
        group.fact(words.row());
        warnings(cx).iter().for_each(|warning| group.fact(warning.row()));
    });
}

/// The button that replaces the layer. Returns whether it was clicked.
fn offer(group: &mut Group, cx: &Cx, words: Words, can: bool) -> bool {
    let words = EFFECTS.iter().fold(words, |words, text| words.more(&cx.t(text)));
    let words = words.blocked((!can).then(|| cx.t("app-working")));
    let clicked = group.button(words.row(), &cx.t("app-link-replace")).clicked();
    warnings(cx).iter().for_each(|warning| group.fact(warning.row()));
    clicked
}

/// For a layer with another version of the protocol: whether it is certainly
/// newer. Replacing it would be a step back.
pub fn refuses_as_newer(cx: &Cx) -> bool {
    cx.backend.layer().is_some_and(|layer| layer.age(&about::build()) == Age::Newer)
}

/// Above every page. Call it once per frame.
pub fn notice(ui: &mut Ui, cx: &Cx) {
    notice_for(ui, cx, &about::build());
}

fn notice_for(ui: &mut Ui, cx: &Cx, own: &Build) {
    let replacement = Replacement::of(ui.ctx());
    let (running, failed) = replacement.update();
    let found = age(cx.view, cx.backend.layer(), own);
    if running {
        page::card(ui, cx, |ui| parts::waiting(ui, &cx.t("layer-replacing")));
        ui.add_space(8.0);
        return;
    }
    if matches!(found, Some((Age::Same, _))) && !failed.is_empty() {
        replacement.dismiss(); // it came later, but it is there
        return;
    }
    let (newer, old) = match found {
        Some((Age::Older, old)) => (false, Some(old)),
        Some((Age::Newer, _)) => (true, None),
        _ if !failed.is_empty() => (false, None),
        _ => return,
    };
    let (mut replace, mut dismiss) = (false, false);
    rows::group(ui, cx, "", false, |group| {
        if newer {
            let words = Words::new(cx, "layer-newer", &[]);
            group.fact(words.state(Tone::Warn, cx.t("layer-newer-short")).row());
        }
        if let Some(old) = &old {
            let builds = [("old", old.to_string().into()), ("new", own.to_string().into())];
            let words = Words::new(cx, "layer-old", &["layer-old-hint"]);
            let words = words.state(Tone::Warn, cx.i18n.tf("layer-builds", &builds));
            replace = offer(group, cx, words, true);
        }
        if !failed.is_empty() {
            let words = Words::new(cx, "layer-failed", &[]).state(Tone::Bad, failed.reason(cx.i18n));
            if old.is_some() {
                group.fact(words.row()); // the button above tries again
            } else {
                dismiss = group.button(words.row(), &cx.t("app-dismiss")).clicked();
            }
        }
    });
    if let Some(old) = old.filter(|_| replace) {
        replacement.start(ui, cx, old);
    }
    if dismiss {
        replacement.dismiss();
    }
    ui.add_space(8.0);
}

/// Where the app says which build it is. It is not known which one is newer,
/// so nothing is offered above the pages, but the user can still replace it.
/// Returns what to give to [`replace`] after a click.
pub fn unknown(ctx: &Context, group: &mut Group, cx: &Cx) -> Option<Build> {
    let found = age(cx.view, cx.backend.layer(), &about::build());
    let Some((Age::Unknown, layer)) = found else { return None };
    let (running, _) = Replacement::of(ctx).update(); // the notice shows what failed
    let words = Words::new(cx, "layer-unknown-title", &["layer-unknown"]);
    let words = words.state(Tone::Unknown, cx.t("layer-unknown-short"));
    offer(group, cx, words, !running).then_some(layer)
}

pub fn replace(ui: &Ui, cx: &Cx, old: Build) {
    Replacement::of(ui.ctx()).start(ui, cx, old);
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::protocol::{IncomingFile, Send, Taildrop};
    use tailsocks_backend::{Account, Error};

    use super::super::nodes::testing::{Window, account};
    use super::*;

    fn build(version: &str, time: &str) -> Build {
        Build { version: version.into(), time: time.into() }
    }

    const OLD: &str = "20261201021800";
    const NEW: &str = "20261201021801";

    #[test]
    fn only_an_older_one_is_offered_and_only_a_click_replaces_it() {
        let own = build("0.1.0", NEW);
        let mut window = Window::new(vec![account(0)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| notice_for(ui, cx, &own);
        let set = |window: &Window, layer| *window.fake.layer.lock().unwrap() = Some(layer);
        for (layer, text) in [
            (build("0.1.0", NEW), ""),
            (build("0.1.0", ""), ""), // not known is not old
            (build("dev", ""), ""),
            (build("0.1.0", "20261201021802"), "The background program is newer"),
            (build("0.2.0", OLD), "The background program is newer"),
        ] {
            set(&window, layer.clone());
            window.settle(&mut draw);
            assert_eq!(window.texts().is_empty(), text.is_empty(), "{layer}: {:?}", window.texts());
            assert!(window.shows(text) || text.is_empty(), "{layer}: {:?}", window.texts());
            assert!(!window.shows("Replace"), "{layer}: {:?}", window.texts());
        }

        let old = build("0.1.0", OLD);
        set(&window, old.clone());
        window.settle(&mut draw);
        assert!(window.shows("The background program is older") && window.shows(OLD) && window.shows(NEW));
        assert!(window.fake.replaced.lock().unwrap().is_empty());
        let failed =
            Error { reason_code: String::new(), code: "client".into(), message: "it has not ended yet".into() };
        window.fake.answers.lock().unwrap().push(Err(failed));
        window.click("Replace", &mut draw);
        assert_eq!(*window.fake.replaced.lock().unwrap(), std::slice::from_ref(&old));
        assert!(window.shows("it has not ended yet"));

        // The error stays while nothing is known, and goes when the new one
        // has come after all.
        window.fake.view.lock().unwrap().link = Link::Failed("the disk is full".into());
        window.settle(&mut draw);
        assert!(window.shows("it has not ended yet") && !window.shows("Replace"));
        window.fake.view.lock().unwrap().link = Link::Connected;
        set(&window, own.clone());
        window.settle(&mut draw);
        assert!(window.texts().is_empty(), "{:?}", window.texts());

        set(&window, old);
        window.click("Replace", &mut draw);
        assert_eq!(window.fake.replaced.lock().unwrap().len(), 2);
        assert!(!window.shows("it has not ended yet"));
        assert!(window.fake.calls.lock().unwrap().is_empty());
    }

    /// In the tests this app has no time, so its own version is not known to
    /// be the same.
    #[test]
    fn what_is_not_known_can_be_replaced_where_the_app_says_what_it_is() {
        let mut window = Window::new(vec![account(0)]);
        let layer = build(about::VERSION, "");
        *window.fake.layer.lock().unwrap() = Some(layer.clone());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let ctx = ui.ctx().clone();
            let layer = rows::group(ui, cx, "", false, |group| unknown(&ctx, group, cx));
            if let Some(layer) = layer {
                replace(ui, cx, layer);
            }
        };
        window.click("Replace", &mut draw);
        assert_eq!(*window.fake.replaced.lock().unwrap(), [layer]);
        for other in ["0.0.1", "99.0.0"] {
            *window.fake.layer.lock().unwrap() = Some(build(other, ""));
            window.settle(&mut draw);
            assert!(window.texts().is_empty(), "{other}: the notice speaks of it");
        }
    }

    #[test]
    fn warns_of_files_that_are_on_their_way() {
        let with = |taildrop: Taildrop| Snapshot {
            seq: 1,
            accounts: vec![Account { taildrop: Some(taildrop), ..Account::default() }],
            ..Snapshot::default()
        };
        let send = |state| Taildrop { sends: vec![Send { state, ..Send::default() }], ..Taildrop::default() };
        for (state, want) in [
            (SendState::Queued, true),
            (SendState::Sending, true),
            (SendState::Done, false),
            (SendState::Failed, false),
            (SendState::Canceled, false),
        ] {
            assert_eq!(transfers(&with(send(state))), want, "{state:?}");
        }
        assert!(transfers(&with(Taildrop { incoming: vec![IncomingFile::default()], ..Taildrop::default() })));
        assert!(!transfers(&with(Taildrop::default())) && !transfers(&Snapshot::default()));
    }

    /// What replacing does is behind the "i", and what it interrupts now is
    /// visible next to the button.
    #[test]
    fn says_what_it_interrupts_before_the_click() {
        let transfer = Taildrop { incoming: vec![IncomingFile::default()], ..Taildrop::default() };
        for taildrop in [None, Some(transfer)] {
            let busy = taildrop.is_some();
            let mut window = Window::new(vec![Account { taildrop, ..account(0) }]);
            *window.fake.layer.lock().unwrap() = Some(build("0.1.0", OLD));
            let own = build("0.1.0", NEW);
            window.settle(&mut |ui, cx| notice_for(ui, cx, &own));
            assert_eq!(window.shows("Files are being transferred now"), busy);
            assert!(!window.shows("restarts once"));
            window.settle(&mut |ui, cx| effects(ui, cx));
            assert_eq!(window.shows("Files are being transferred now"), busy);
            assert!(window.shows("Accounts may restart once") && !window.shows("Replace"));
        }
        for language in ["en", "ru"] {
            let i18n = crate::i18n::I18n::new(Some(language));
            assert!(EFFECTS.iter().all(|text| i18n.t(text).chars().count() > 80), "{language}");
        }
    }

    #[test]
    fn a_second_click_waits_for_the_first() {
        let replacement = Replacement::default();
        assert_eq!(replacement.update(), (false, Failure::default()));
        replacement.0.lock().unwrap().job = Some(Job::default());
        assert!(replacement.update().0 && replacement.update().0);
    }
}
