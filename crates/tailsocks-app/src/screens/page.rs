//! What the pages for files, programs, diagnostics and settings, and the
//! window for sending, are made of besides [`parts`].

use std::cell::RefCell;
use std::sync::Arc;

use eframe::egui::{
    Align, Context, CornerRadius, Id, Label, Layout, Rect, Response, RichText, Role, Sense, Ui, WidgetInfo, vec2,
};

use pinus_egui_kit::theme::Theme;

use super::nodes;
use crate::design::layout;
use crate::design::parts::{self, Dialog};
use crate::design::{Tokens, Tone};
use crate::ui::Cx;

/// A page that is one form or one flow of steps is not wider than this, and
/// is at the left. See [`layout::measure`].
pub const MEASURE: f32 = 760.0;

/// Two groups of a page next to each other from [`layout::Class::Wide`] on,
/// and one below the other otherwise. Both of them need `state`, which
/// [`layout::two`] cannot give twice, so each gets it in its turn. The groups
/// must not depend on each other.
pub fn two<S>(ui: &mut Ui, state: &mut S, first: impl FnOnce(&mut S, &mut Ui), second: impl FnOnce(&mut S, &mut Ui)) {
    let shared = RefCell::new(state);
    layout::two(ui, layout::GAP, |ui| first(&mut shared.borrow_mut(), ui), |ui| second(&mut shared.borrow_mut(), ui));
}

/// The title of a page, which is a message. `right` draws from right to left.
/// After it comes the choice of the account, if `accounts` and if there are
/// several.
pub fn header(ui: &mut Ui, cx: &mut Cx, title: &str, accounts: bool, right: impl FnOnce(&mut Ui)) {
    let (t, i18n) = (Tokens::new(cx.theme), cx.i18n);
    parts::page_header(ui, &t, i18n, &i18n.t(title), |ui| {
        right(ui);
        if accounts {
            nodes::picker(ui, cx);
        }
    });
}

/// The tokens of the theme. A page with many parts asks for them often, and
/// to make them takes long, so each window keeps those of its theme.
pub fn tokens(ctx: &Context, cx: &Cx) -> Arc<Tokens> {
    let id = Id::unique(("the tokens of a page", ctx.viewport_id()));
    let known = ctx.data(|data| data.get_temp::<(Arc<Theme>, Arc<Tokens>)>(id));
    if let Some((_, tokens)) = known.filter(|(theme, _)| **theme == *cx.theme) {
        return tokens;
    }
    let tokens = Arc::new(Tokens::new(cx.theme));
    ctx.data_mut(|data| data.insert_temp(id, (Arc::new(cx.theme.clone()), tokens.clone())));
    tokens
}

// The same parts for the sections of the settings, which have no tokens.

pub fn card<R>(ui: &mut Ui, cx: &Cx, content: impl FnOnce(&mut Ui) -> R) -> R {
    parts::card(ui, &tokens(ui.ctx(), cx), content)
}

pub fn hint(ui: &mut Ui, cx: &Cx, text: &str) {
    parts::hint(ui, &tokens(ui.ctx(), cx), text);
}

/// An error or a warning that the user must see.
pub fn bad(ui: &mut Ui, cx: &Cx, text: &str) {
    words(ui, &tokens(ui.ctx(), cx), Tone::Bad, text);
}

pub fn primary(ui: &mut Ui, cx: &Cx, text: &str) -> Response {
    let t = tokens(ui.ctx(), cx);
    ui.add(parts::button(&t, text, true))
}

/// A call runs, and what it does is clear from where this is.
pub fn working(ui: &mut Ui, cx: &Cx) {
    parts::waiting(ui, &cx.t("app-working"));
}

/// A card with its title above it.
pub fn group<R>(ui: &mut Ui, t: &Tokens, text: &str, content: impl FnOnce(&mut Ui) -> R) -> R {
    parts::title(ui, t, text);
    parts::card(ui, t, content)
}

/// Words that the user must see, in the colour of [`Tone::Bad`] or
/// [`Tone::Warn`].
pub fn words(ui: &mut Ui, t: &Tokens, tone: Tone, text: &str) {
    ui.add(Label::new(RichText::new(text).color(t.tone(tone))).wrap());
}

/// `right` is at the end of the row, and `left` gets the rest.
pub fn row(ui: &mut Ui, right: impl FnOnce(&mut Ui), left: impl FnOnce(&mut Ui)) {
    ui.with_layout(Layout::right_to_left(Align::Min), |ui| {
        right(ui);
        ui.with_layout(Layout::top_down(Align::Min), left);
    });
}

/// `None` is not known. A text next to it must say the same.
pub fn progress(ui: &mut Ui, t: &Tokens, done: Option<f32>, name: &str) {
    let (rect, response) = ui.allocate_exact_size(vec2(ui.available_width(), 4.0), Sense::hover());
    response.widget_info(|| {
        let info = WidgetInfo::labeled(Role::ProgressIndicator, ui.is_enabled(), name);
        WidgetInfo { value: done.map(|done| f64::from(done * 100.0).floor()), ..info }
    });
    let (painter, round) = (ui.painter(), CornerRadius::same(2));
    painter.rect_filled(rect, round, t.stroke);
    let width = rect.width() * done.unwrap_or(0.0).clamp(0.0, 1.0);
    painter.rect_filled(Rect::from_min_size(rect.min, vec2(width, rect.height())), round, t.accent);
}

/// The height that is left of what can be seen of a page, for a long list in
/// it. It does not depend on how far the page is scrolled. In a low window the
/// list still gets `least`, and the page around it scrolls too.
pub fn rest(ui: &Ui, least: f32) -> f32 {
    let used = ui.cursor().top() - ui.min_rect().top();
    (ui.clip_rect().height() - used - 12.0).max(least)
}

/// A question over the window, whose buttons always stay in it.
pub struct Question<'a> {
    /// With the ID of the account that it is about, if there is one. Then
    /// nothing of one account's question is left in that of another one, such
    /// as the focus on "yes".
    pub id: &'a str,
    pub title: &'a str,
    pub yes: &'a str,
    pub cancel: &'a str,
    /// "Yes" can be chosen now.
    pub can: bool,
}

impl Question<'_> {
    /// Call it in each frame while the question is open. Returns the answer.
    /// When it opens, "Cancel" gets the focus.
    pub fn ask(&self, ctx: &Context, t: &Tokens, content: impl FnOnce(&mut Ui)) -> Option<bool> {
        let all = [(self.yes, parts::Look::Primary, self.can), (self.cancel, parts::Look::Plain, true)];
        let dialog = Dialog::new(ctx, self.id, self.title, 480.0);
        let (clicked, left) = dialog.show(ctx, t, content, |ui, opened| parts::choices(ui, t, &all, opened));
        clicked.map(|n| n == 0).or(left.then_some(false))
    }
}

#[cfg(test)]
mod tests {
    use eframe::egui::{Event, Key, Modifiers, ScrollArea};

    use tailsocks_backend::Account;
    use tailsocks_backend::protocol::{Settings, Taildrop};

    use super::super::nodes::testing::{Draw, Window, account};
    use super::*;
    use crate::i18n::I18n;

    /// All texts of a page, scrolled from its top to its end as the window
    /// does it at 560×420: without its header, its last line and its margins.
    fn walk(i18n: &I18n, account: &Account, draw: Draw) -> Vec<String> {
        let mut window = Window::new(vec![account.clone()]);
        window.size = vec2(536.0, 325.0);
        let (mut seen, mut offset, mut height) = (Vec::new(), 0.0, 1.0);
        while offset < height {
            window.settle(&mut |ui, cx| {
                let area = ScrollArea::vertical().auto_shrink(false).vertical_scroll_offset(offset);
                let drawn = area.show(ui, |ui| {
                    ui.set_max_width(ui.available_width() - 12.0);
                    let (backend, view, theme) = (cx.backend, cx.view, cx.theme);
                    let (account, page) = (&mut *cx.account, &mut *cx.page);
                    draw(ui, &mut Cx { backend, view, i18n, theme, account, page });
                    assert!(ui.min_rect().width() <= 524.5, "{} is cut off", ui.min_rect().width());
                });
                height = drawn.content_size.y;
            });
            seen.extend(window.texts().into_iter().map(str::to_owned));
            offset += 200.0;
        }
        seen
    }

    #[test]
    fn every_page_can_be_used_in_the_smallest_window() {
        let mut a = Account { problem: "a long reason ".repeat(12).trim().into(), ..account(12) };
        a.options.kill_switch = true;
        a.settings = Some(Settings { open_socks: true, ..Settings::default() });
        let problem = "no space left ".repeat(12).trim().to_owned();
        a.taildrop = Some(Taildrop { problem: problem.clone(), folder: "/a/folder".repeat(20), ..Taildrop::default() });
        let off = Account { state: "Stopped".into(), ..a.clone() };
        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            let check = |seen: Vec<String>, ids: &[&str], reason: &str| {
                for text in ids.iter().map(|id| i18n.t(id)).chain([reason.to_owned()]) {
                    assert!(seen.iter().any(|seen| seen.contains(&text)), "{text:?} cannot be reached: {seen:?}");
                }
            };
            let mut files = super::super::files::Screen::default();
            let seen = walk(&i18n, &a, &mut |ui, cx| files.ui(ui, cx));
            check(seen, &["files-choose", "files-send", "files-no-files"], &problem);
            let mut apps = super::super::apps::Screen::default();
            let seen = walk(&i18n, &off, &mut |ui, cx| apps.ui(ui, cx));
            check(seen, &["apps-check", "apps-connect-first", "apps-system-title"], "127.0.0.1:1055");
            let mut diagnostics = super::super::diagnostics::Screen::default();
            let seen = walk(&i18n, &a, &mut |ui, cx| diagnostics.ui(ui, cx));
            check(seen, &["diag-checks-again", "diag-tab-report"], &a.problem);
            // The tests of the settings look at the page of each category.
            let mut settings = super::super::settings::Screen::default();
            let seen = walk(&i18n, &a, &mut |ui, cx| settings.ui(ui, cx));
            let ids = ["settings-look", "settings-protection", "protection-short-unknown", "settings-diagnostics"];
            check(seen, &ids, &i18n.t("more-open-no-password"));
        }
    }

    /// Old colours on a new background could not be read.
    #[test]
    fn the_tokens_follow_the_theme() {
        let mut window = Window::new(vec![account(0)]);
        let light = pinus_egui_kit::platform::appearance::native_preset().theme(false);
        let mut found = Vec::new();
        for other in [false, true, false] {
            window.settle(&mut |ui, cx| {
                let theme = if other { &light } else { cx.theme };
                let (backend, view, i18n) = (cx.backend, cx.view, cx.i18n);
                let (mut account, mut page) = (None, crate::ui::Page::Files);
                let cx = Cx { backend, view, i18n, theme, account: &mut account, page: &mut page };
                let first = tokens(ui.ctx(), &cx);
                assert!(Arc::ptr_eq(&first, &tokens(ui.ctx(), &cx)), "they are made only once");
                assert_eq!(*first, Tokens::new(theme));
                found.push(first.card);
            });
        }
        assert!(found.iter().any(|card| *card != found[0]), "CONTROL: the themes differ");
    }

    #[test]
    fn the_long_list_gets_what_is_left_and_never_grows_with_scrolling() {
        let mut window = Window::new(vec![account(0)]);
        let mut heights = Vec::new();
        for offset in [0.0, 60.0, 120.0] {
            window.settle(&mut |ui, _| {
                let area = ScrollArea::vertical().auto_shrink(false).vertical_scroll_offset(offset);
                area.show(ui, |ui| {
                    ui.add_space(300.0);
                    let height = rest(ui, 250.0);
                    ui.allocate_space(vec2(10.0, height));
                    heights.push(height);
                });
            });
        }
        assert!(heights.iter().all(|height| *height == 250.0), "a low window: {heights:?}");

        heights.clear();
        for offset in [0.0, 60.0] {
            window.settle(&mut |ui, _| {
                let area = ScrollArea::vertical().auto_shrink(false).vertical_scroll_offset(offset);
                area.show(ui, |ui| {
                    ui.add_space(100.0);
                    heights.push(rest(ui, 50.0));
                    ui.add_space(800.0);
                });
            });
        }
        let first = heights[0];
        assert!(first > 200.0 && first < 320.0, "{first}");
        assert!(heights.iter().all(|height| (height - first).abs() < 1.0), "{heights:?}");
    }

    #[test]
    fn a_question_needs_its_button_and_can_always_be_left() {
        let mut answers = Vec::new();
        let mut run = |can: bool, click: Option<&str>, key: Option<Key>| {
            let mut window = Window::new(vec![account(0)]);
            let mut answer = None;
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                let question = Question { id: "test", title: "Really?", yes: "Do it", cancel: "Leave it", can };
                if answer.is_none() {
                    let t = Tokens::new(cx.theme);
                    let long = "a long text ".repeat(300);
                    answer = question.ask(ui.ctx(), &t, |ui| _ = ui.label(long));
                }
            };
            window.settle(&mut draw);
            assert!(window.shows("Really?") && window.shows("Leave it"));
            if let Some(text) = click {
                window.click(text, &mut draw);
            }
            if let Some(key) = key {
                let modifiers = Modifiers::NONE;
                let press = Event::Key { key, physical_key: None, pressed: true, repeat: false, modifiers };
                window.frame(vec![press], &mut draw);
            }
            answers.push(answer);
        };
        run(true, Some("Do it"), None);
        run(true, Some("Leave it"), None);
        run(false, Some("Do it"), None);
        run(false, Some("Leave it"), None);
        run(true, None, Some(Key::Enter));
        run(true, None, Some(Key::Escape));
        let expected = [Some(true), Some(false), None, Some(false), Some(false), Some(false)];
        assert_eq!(answers, expected, "Enter on a new question is not yes");
    }

    #[test]
    fn a_row_keeps_its_buttons_in_the_window() {
        let mut window = Window::new(vec![account(0)]);
        window.settle(&mut |ui, cx| {
            let t = Tokens::new(cx.theme);
            parts::card(ui, &t, |ui| {
                row(
                    ui,
                    |ui| _ = ui.button("Cancel it"),
                    |ui| _ = ui.add(Label::new("a-very-long-name".repeat(20)).truncate()),
                );
                progress(ui, &t, Some(0.5), "a file");
            });
            assert!(ui.min_rect().width() <= 370.0, "{}", ui.min_rect().width());
            assert!(ui.min_rect().height() < 100.0, "{}", ui.min_rect().height());
        });
        assert!(window.shows("Cancel it"));
    }
}
