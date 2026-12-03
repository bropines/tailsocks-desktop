//! The check for a new version: its part of the settings, the offer above
//! every page, and the notes of the new version. Texts from GitHub are only
//! shown, without any formatting.

use eframe::egui::{self, OpenUrl, ScrollArea, Ui};
use tailsocks_backend::protocol::{Release, UpdateCheck, UpdateProxy};

use super::device::now;
use super::page::{self, hint};
use super::settings::rows::{self, Words};
use crate::design::{Tone, parts};
use crate::errors::Failure;
use crate::general::General;
use crate::general::updates::{Launch, Updates, kill_switch};
use crate::i18n::I18n;
use crate::ui::Cx;

/// How the question gets to GitHub, and whether the text is an error.
fn route(i18n: &I18n, proxy: &Result<UpdateProxy, Failure>) -> (String, bool) {
    match proxy {
        Err(why) => (i18n.tf("updates-route-unknown", &[("reason", why.reason(i18n).into())]), true),
        Ok(p) if !p.error.is_empty() => (i18n.tf("updates-route-bad", &[("reason", p.error.as_str().into())]), true),
        Ok(p) if p.proxy.is_empty() => {
            let id = if p.source == "system" { "updates-route-system-none" } else { "updates-route-direct" };
            (i18n.t(id), false)
        }
        Ok(p) => {
            let id = match p.source.as_str() {
                "env" => "updates-route-proxy-env",
                "system" => "updates-route-proxy-system",
                "account" => "updates-route-proxy-account",
                "custom" => "updates-route-proxy-custom",
                _ => "updates-route-proxy",
            };
            (i18n.tf(id, &[("proxy", p.proxy.as_str().into())]), false)
        }
    }
}

/// What the answer means, and a reason to show as an error.
fn describe<'a>(i18n: &I18n, check: &'a UpdateCheck, betas: bool, now: i64) -> (String, &'a str) {
    let text = match (check.result.as_str(), &check.release) {
        ("available", Some(release)) => return (name(i18n, release), ""),
        ("current", _) if betas => i18n.t("updates-current-betas"),
        ("current", _) => i18n.t("updates-current"),
        ("none", _) if betas => i18n.t("updates-none"),
        ("none", _) => i18n.t("updates-none-stable"),
        ("limited", _) if check.retry_at > now => {
            let minutes = (check.retry_at - now + 59) / 60;
            i18n.tf("updates-limited-until", &[("minutes", minutes.into())])
        }
        ("limited", _) => i18n.t("updates-limited"),
        ("refused", _) => i18n.tf("updates-refused", &[("status", check.status.into())]),
        ("broken", _) => i18n.t("updates-broken"),
        ("failed", _) => i18n.t("updates-failed"),
        _ => i18n.t("updates-unknown"),
    };
    (text, &check.error)
}

fn name(i18n: &I18n, release: &Release) -> String {
    let id = if release.beta { "updates-new-beta" } else { "updates-new" };
    i18n.tf(id, &[("version", release.tag.as_str().into())])
}

/// Above every page: offers a version that the check at launch has found.
/// Call it once per frame.
pub fn offer(ui: &mut Ui, cx: &Cx, general: &General) {
    let settings = general.settings().updates;
    let mut updates = general.updates.lock().unwrap();
    updates.update(ui, cx, &settings);
    if let Some(release) = updates.offered(&settings).cloned() {
        let (mut details, mut later) = (false, false);
        page::card(ui, cx, |ui| {
            ui.label(name(cx.i18n, &release));
            ui.horizontal_wrapped(|ui| {
                details = page::primary(ui, cx, &cx.t("updates-details")).clicked();
                later = ui.button(cx.t("updates-later")).clicked();
            });
        });
        ui.add_space(8.0);
        updates.details |= details;
        if later {
            updates.later();
        }
    }
    if !updates.details {
        return;
    }
    let Some(release) = updates.found().cloned() else { return };
    let skipped = settings.skipped == release.tag;
    let wish = notes(ui, cx, &release, skipped);
    updates.details = wish.is_none();
    if let Some(Wish::Skip) = wish {
        general.change(|s| s.updates.skipped = release.tag);
    }
}

#[derive(Debug, PartialEq)]
enum Wish {
    Close,
    Skip,
}

fn notes(ui: &mut Ui, cx: &Cx, release: &Release, skipped: bool) -> Option<Wish> {
    let ctx = ui.ctx().clone();
    let frame = egui::Frame::popup(ui.style()).inner_margin(16.0);
    let modal = egui::Modal::new(egui::Id::unique("updates-notes")).frame(frame).show(&ctx, |ui| {
        ui.set_width(460.0);
        ui.heading(name(cx.i18n, release));
        ui.add_space(8.0);
        let height = (ctx.content_rect().height() - 240.0).clamp(80.0, 420.0);
        ScrollArea::vertical().max_height(height).show(ui, |ui| {
            if !release.title.is_empty() && release.title != release.tag {
                ui.strong(&release.title);
            }
            if release.notes.is_empty() {
                ui.label(cx.t("updates-no-notes"));
            }
            for line in release.notes.lines() {
                ui.add(egui::Label::new(line).wrap());
            }
        });
        ui.add_space(8.0);
        hint(ui, cx, &cx.t("updates-page-hint"));
        ui.add_space(4.0);
        let mut wish = None;
        ui.horizontal_wrapped(|ui| {
            if page::primary(ui, cx, &cx.t("updates-page")).clicked() {
                ui.ctx().open_url(OpenUrl::new_tab(&release.page));
            }
            if !skipped && ui.button(cx.t("updates-skip")).clicked() {
                wish = Some(Wish::Skip);
            }
            if ui.button(cx.t("updates-close")).clicked() {
                wish = Some(Wish::Close);
            }
        });
        wish
    });
    let close = modal.should_close();
    modal.inner.or(close.then_some(Wish::Close))
}

/// The check itself: what the last one has found, and how it gets to GitHub.
/// Returns the row for what went wrong.
fn check_words(cx: &Cx, updates: &Updates, betas: bool) -> (Words, Option<Words>) {
    let words = Words::new(cx, "updates-title", &["updates-privacy"]);
    let failed = |title: String, why: String| Words::named(title).state(Tone::Bad, why);
    match &updates.answer {
        None => (words, None),
        Some(Err(why)) => (
            words.state(Tone::Unknown, cx.t("updates-unknown-short")),
            Some(failed(cx.t("updates-unknown"), why.reason(cx.i18n))),
        ),
        Some(Ok(check)) => {
            let (text, why) = describe(cx.i18n, check, betas, now());
            if why.is_empty() {
                (words.line(text), None)
            } else {
                let unknown = words.state(Tone::Unknown, cx.t("updates-unknown-short"));
                (unknown, Some(failed(text, why.to_owned())))
            }
        }
    }
}

/// The part of the settings.
pub fn ui(ui: &mut Ui, cx: &Cx, general: &General) {
    let settings = general.settings().updates;
    let mut updates = general.updates.lock().unwrap();
    updates.need_proxy(ui, cx, &settings.route);
    let betas = settings.betas;
    let (mut check, mut details, mut other_channel) = (false, false, None);
    rows::group(ui, cx, "", false, |group| {
        let (words, problem) = check_words(cx, &updates, betas);
        let words = words.blocked(match updates.checking() {
            true => Some(cx.t("updates-checking")),
            false => rows::offline(cx),
        });
        check = group.button(words.row(), &cx.t("updates-check")).clicked();
        if let Some(problem) = problem {
            group.fact(problem.row());
        }
        if updates.found().is_some() {
            details = group.link(Words::new(cx, "updates-release", &[]).row()).clicked();
        }
        if !settings.skipped.is_empty() {
            let words = Words::new(cx, "updates-skipped", &[]).line(settings.skipped.clone());
            if group.button(words.row(), &cx.t("updates-unskip")).clicked() {
                general.change(|s| s.updates.skipped.clear());
            }
        }
    });
    parts::gap(ui);
    rows::group(ui, cx, "", false, |group| {
        super::update_route::rows(group, cx, general, &mut updates, &settings.route);
        if let Some(proxy) = &updates.proxy {
            let (text, wrong) = route(cx.i18n, proxy);
            let words = Words::new(cx, "updates-route-used", &[]);
            group.fact(words.state(if wrong { Tone::Bad } else { Tone::Plain }, text).row());
        }
    });
    parts::gap(ui);
    rows::group(ui, cx, "", false, |group| {
        let words = Words::new(cx, "updates-on-launch", &[]);
        let words = if !updates.can_at_launch {
            let words = words.state(Tone::Info, cx.t("updates-on-launch-not-here-short"));
            words.more(&cx.t("updates-on-launch-not-here"))
        } else if updates.launch == Launch::KillSwitch || kill_switch(cx.view) {
            words.state(Tone::Info, cx.t("updates-kill-switch-short")).more(&cx.t("updates-kill-switch"))
        } else {
            words
        };
        if let Some(on) = rows::switch(group, &words, Some(settings.on_launch)) {
            general.change(|s| s.updates.on_launch = on);
        }
        // A check that runs is for the old channel.
        let words = Words::new(cx, "updates-betas", &["updates-betas-hint"]);
        let words = words.blocked(updates.checking().then(|| cx.t("updates-checking")));
        other_channel = rows::switch(group, &words, Some(betas));
    });
    if let Some(betas) = other_channel {
        general.change(|s| s.updates.betas = betas);
        updates.forget();
    }
    if check {
        updates.check(ui, cx, other_channel.unwrap_or(betas), &settings.route);
    }
    updates.details |= details;
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use tailsocks_backend::protocol::Options;
    use tailsocks_backend::{Account, Backend, Fake, Link, Snapshot, View};

    use super::*;
    use crate::general::Given;

    fn check(result: &str) -> UpdateCheck {
        UpdateCheck { result: result.into(), ..UpdateCheck::default() }
    }

    fn release() -> Release {
        Release {
            tag: "v0.2.0-beta.1".into(),
            beta: true,
            title: "A title that is quite long and has no meaning at all".into(),
            notes: format!("## New\n\n- {}\n{}", "word ".repeat(60), "x".repeat(300)),
            page: "https://github.com/bropines/tailsocks-desktop/releases/tag/v0.2.0-beta.1".into(),
        }
    }

    /// No releases, an error and "up to date" must never look the same.
    #[test]
    fn every_answer_says_something_else() {
        let i18n = I18n::new(Some("en"));
        let limited = UpdateCheck { retry_at: 1000 + 61, ..check("limited") };
        let mut texts = vec![describe(&i18n, &limited, false, 1000).0];
        assert!(texts[0].contains("2 minutes"), "{}", texts[0]);
        assert_eq!(describe(&i18n, &limited, false, 2000), describe(&i18n, &check("limited"), false, 0));
        for betas in [false, true] {
            texts.extend(["current", "none"].map(|result| describe(&i18n, &check(result), betas, 0).0));
        }
        for result in ["limited", "refused", "broken", "failed", "something new"] {
            let check = UpdateCheck { error: "the reason".into(), ..check(result) };
            let (text, why) = describe(&i18n, &check, false, 0);
            assert_eq!(why, "the reason");
            texts.push(text);
        }
        texts.push(describe(&i18n, &UpdateCheck { release: Some(release()), ..check("available") }, false, 0).0);
        let count = texts.len();
        texts.sort();
        texts.dedup();
        assert_eq!(texts.len(), count);
        // Without a release it cannot be offered.
        assert_eq!(describe(&i18n, &check("available"), false, 0).0, i18n.t("updates-unknown"));
    }

    #[test]
    fn says_the_way_to_github() {
        let i18n = I18n::new(Some("en"));
        let proxy = |proxy: &str, error: &str| {
            Ok(UpdateProxy { proxy: proxy.into(), error: error.into(), ..UpdateProxy::default() })
        };
        assert_eq!(route(&i18n, &proxy("", "")), (i18n.t("updates-route-direct"), false));
        let (text, wrong) = route(&i18n, &proxy("socks5h://proxy.lan:1080", ""));
        assert!(text.contains("socks5h://proxy.lan:1080") && !wrong);
        let refused = tailsocks_backend::Error {
            reason_code: String::new(),
            code: "wrong_state".into(),
            message: "the reason".into(),
        };
        let own = Failure::from("the reason".to_owned());
        for proxy in [proxy("", "the reason"), Err(own), Err(Failure::from(refused.clone()))] {
            let (text, wrong) = route(&i18n, &proxy);
            assert!(text.contains("the reason") && wrong);
        }
        let russian = I18n::new(Some("ru"));
        let (text, _) = route(&russian, &Err(refused.into()));
        assert!(text.contains(&russian.t("errors-wrong_state")), "{text}");
    }

    /// Each source says where the way comes from, and a refused way is an error.
    #[test]
    fn says_where_the_way_comes_from() {
        let i18n = I18n::new(Some("en"));
        let said = |proxy: &str, source: &str, error: &str| {
            route(&i18n, &Ok(UpdateProxy { proxy: proxy.into(), source: source.into(), error: error.into() }))
        };
        let mut texts = Vec::new();
        for (source, word) in
            [("env", "variables"), ("system", "system"), ("account", "account"), ("custom", "your address")]
        {
            let (text, wrong) = said("http://p:1", source, "");
            assert!(text.contains("http://p:1") && text.contains(word) && !wrong, "{source}: {text}");
            texts.push(text);
        }
        texts.push(said("http://p:1", "a source that is new", "").0);
        texts.push(said("", "system", "").0);
        texts.push(said("", "direct", "").0);
        let count = texts.len();
        texts.sort();
        texts.dedup();
        assert_eq!(texts.len(), count, "{texts:?}");
        let (text, wrong) = said("", "", "the address of the proxy is empty");
        assert!(
            wrong && text.contains("nothing is asked") && text.contains("the address of the proxy is empty"),
            "{text}"
        );
    }

    /// What went wrong has its own row, and then nobody knows whether there is
    /// a new version. The way to GitHub and what it sees are there too.
    #[test]
    fn a_failed_check_is_unknown_and_says_why() {
        use super::super::nodes::testing::{Window, account};

        let general = General::pretended(Given::default());
        let mut window = Window::new(vec![account(0)]);
        window.size.y = 1000.0;
        let failed = UpdateCheck { error: "the reason".into(), ..check("failed") };
        for (answer, shown) in [
            (Some(Ok(failed)), "the reason"),
            (Some(Err(Failure::from("no such method".to_owned()))), "no such method"),
        ] {
            general.updates.lock().unwrap().answer = answer;
            window.settle(&mut |ui, cx| super::ui(ui, cx, &general));
            assert!(window.shows(shown) && window.shows("It is not known"), "{:?}", window.texts());
        }
        general.updates.lock().unwrap().answer = Some(Ok(check("current")));
        window.settle(&mut |ui, cx| super::ui(ui, cx, &general));
        // An alpha or a beta looks for pre-releases by default, and says so.
        let said = window.shows("There is no newer release.") || window.shows("There is no newer release or beta.");
        assert!(said && !window.shows("It is not known"));
        window.frame(vec![], &mut |_, cx| {
            let words = check_words(cx, &general.updates.lock().unwrap(), false).0;
            assert!(words.texts().1.contains("api.github.com"));
        });
    }

    /// Drawing asks only for the proxy, changes nothing, and fits.
    #[test]
    fn drawing_asks_nobody() {
        let look = pinus_egui_kit::platform::appearance::native_preset().theme(true);
        let options = Options { kill_switch: true, ..Options::default() };
        let accounts = vec![Account { options, ..Account::default() }];
        let snapshot = Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() });
        let view = View { link: Link::Connected, snapshot };
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let available = UpdateCheck { release: Some(release()), ..check("available") };
            let failed = Failure::from("the reason".to_owned());
            for answer in [None, Some(Err(failed)), Some(Ok(check("none"))), Some(Ok(available))] {
                let fake = Arc::new(Fake::default());
                let backend: Arc<dyn Backend> = fake.clone();
                let general = General::pretended(Given::default());
                general.change(|s| s.updates.skipped = "v0.2.0".into());
                let before = general.settings();
                let found = matches!(&answer, Some(Ok(check)) if check.release.is_some());
                {
                    let mut updates = general.updates.lock().unwrap();
                    (updates.answer, updates.details) = (answer, found);
                }
                let ctx = egui::Context::default();
                pinus_egui_kit::style::apply(&ctx, &look, &Default::default());
                for _ in 0..3 {
                    let screen = egui::Rect::from_min_size(egui::Pos2::ZERO, egui::vec2(560.0, 420.0));
                    let input = egui::RawInput { screen_rect: Some(screen), ..Default::default() };
                    let mut out = ctx.run_ui(input, |ui| {
                        let (mut account, mut page) = (None, crate::ui::Page::Settings);
                        let cx = Cx {
                            backend: &backend,
                            view: &view,
                            i18n: &i18n,
                            theme: &look,
                            account: &mut account,
                            page: &mut page,
                        };
                        let width = 560.0 - 180.0 - 32.0;
                        let drawn = ui.scope(|ui| {
                            ui.set_max_width(width);
                            offer(ui, &cx, &general);
                            super::ui(ui, &cx, &general);
                        });
                        assert!(drawn.response.rect.width() <= width + 0.5, "{}", drawn.response.rect.width());
                    });
                    out.textures_delta.clear(); // nothing is painted
                    let modal = ctx.memory(|m| m.area_rect(egui::Id::unique("updates-notes")));
                    assert_eq!(modal.is_some(), found);
                    assert!(modal.is_none_or(|m| screen.contains_rect(m)), "the notes are cut off: {modal:?}");
                }
                assert_eq!(general.updates.lock().unwrap().details, found, "only a click closes it");
                assert_eq!(general.settings(), before);
                let calls = fake.calls.lock().unwrap();
                assert!(matches!(calls[..], [tailsocks_backend::Call::UpdateProxy { route: None }]));
            }
        }
    }
}
