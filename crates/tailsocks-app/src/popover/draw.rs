//! The content of the popover. The demo page draws the same.

use std::collections::BTreeSet;
use std::time::Duration;

use eframe::egui::{Align, CornerRadius, Frame, Key, Layout, Margin, Stroke, Ui};
use tailsocks_backend::Account;

use super::flyout::{Skin, fill};
use super::model::{Card, Found, Model, Switch, connected, search};
use super::toggles::{self, Click, Grid};
use crate::design::parts::{self, Row};
use crate::design::{Tokens, Tone};
use crate::i18n::I18n;
use crate::tray::{Action, Command};

/// What a click in the popover wants.
#[derive(Clone, Debug, PartialEq)]
pub struct Clicked {
    pub command: Command,
    /// The popover closes after it: it opens a window or quits.
    pub closes: bool,
}

fn closes(command: &Command) -> bool {
    matches!(
        command,
        Command::Show | Command::ShowLogin(_) | Command::ShowExitNodes(_) | Command::Quit | Command::StopAllAndQuit
    )
}

/// How long "Copied" stays, in seconds.
const COPIED: f64 = 1.5;
const RADIUS: u8 = 12;
/// Of a flyout on Windows.
const FLUENT_RADIUS: u8 = 8;
pub const MARGIN: f32 = 12.0;

/// The frame of the popover, in its window or on the demo page.
pub fn framed<R>(ui: &mut Ui, t: &Tokens, content: impl FnOnce(&mut Ui) -> R) -> R {
    framed_with(ui, t, Skin::default(), content)
}

/// The same in a window that the system may draw acrylic behind, or the
/// border of.
pub fn framed_with<R>(ui: &mut Ui, t: &Tokens, skin: Skin, content: impl FnOnce(&mut Ui) -> R) -> R {
    let radius = if t.is_fluent() { FLUENT_RADIUS } else { RADIUS };
    let stroke = if skin.system_frame { Stroke::NONE } else { Stroke::new(1.0, t.stroke) };
    let frame = Frame::new().fill(fill(t.layer, skin.blurs)).stroke(stroke);
    let frame = frame.corner_radius(CornerRadius::same(radius)).inner_margin(Margin::same(MARGIN as i8));
    frame.show(ui, content).inner
}

/// Whether the popover closes after a click on a quick toggle: it opens a
/// window.
pub fn toggle_closes(click: &Click) -> bool {
    match click {
        Click::Open(_) => true,
        Click::Do(_, toggles::Act::Send) => true,
        Click::Do(_, toggles::Act::Menu(command)) => closes(command),
        _ => false,
    }
}

/// What the user does in the popover that is not a command.
#[derive(Default)]
pub struct Panel {
    /// Of the device search.
    pub query: String,
    /// The address that was copied last, and when.
    copied: Option<(String, f64)>,
    /// The quick toggles: whether they are edited, and their question.
    pub quick: toggles::State,
    /// The last click on a quick toggle, for the shell.
    pub toggled: Option<Click>,
}

impl Panel {
    /// Draws everything but the frame. `accounts` are those of the view,
    /// for the search.
    pub fn ui(
        &mut self,
        ui: &mut Ui,
        t: &Tokens,
        i18n: &I18n,
        (model, grid): (&Model, &Grid),
        accounts: &[Account],
    ) -> Option<Clicked> {
        ui.spacing_mut().item_spacing.y = 8.0;
        let mut wanted = header(ui, t, model);
        if let Some(retry) = &model.retry {
            wanted = wanted.or(button(ui, t, retry, true));
        }
        for card in &model.accounts {
            wanted = wanted.or(ui.push_id(&card.menu.id, |ui| account(ui, t, i18n, card)).inner);
        }
        let toggled = ui.push_id("quick toggles", |ui| toggles::ui(ui, t, i18n, grid, &mut self.quick)).inner;
        self.toggled = self.toggled.take().or(toggled);
        // Only connected accounts know their devices now.
        if !model.accounts.is_empty() && accounts.iter().any(connected) {
            self.search(ui, t, i18n, accounts);
        }
        wanted = wanted.or(footer(ui, t, model));
        wanted.map(|command| Clicked { closes: closes(&command), command })
    }

    /// Copies the first address of a device that was clicked, or of the first
    /// one on Enter. Nothing goes to the layer.
    fn search(&mut self, ui: &mut Ui, t: &Tokens, i18n: &I18n, accounts: &[Account]) {
        let field = parts::search_field(ui, t, &mut self.query, &i18n.t("traypop-search"));
        let enter = field.lost_focus() && ui.input(|i| i.key_pressed(Key::Enter));
        if self.query.trim().is_empty() {
            return;
        }
        let found = search(accounts, &self.query);
        if found.is_empty() {
            parts::hint(ui, t, &i18n.t("traypop-not-found"));
            return;
        }
        let now = ui.input(|i| i.time);
        let mut copy = if enter { found[0].address.clone() } else { None };
        let several = found.iter().any(|f| f.account != found[0].account);
        let mut titles = BTreeSet::new();
        parts::setting_group(ui, t, i18n, "", |group| {
            for f in &found {
                let mut title = if several { format!("{} · {}", f.name, f.account) } else { f.name.clone() };
                if !titles.insert(title.clone()) {
                    // A row is known by its title.
                    title = format!("{title} ({})", f.address.as_deref().unwrap_or("?"));
                    titles.insert(title.clone());
                }
                let (tone, line) = self.line(f, i18n, now);
                let row = Row::new(&title).os_icon(f.os).state(tone, &line);
                if group.button_if(f.address.is_some(), row, &i18n.t("traypop-copy")).clicked() {
                    copy = f.address.clone();
                }
            }
        });
        if let Some(address) = copy {
            ui.ctx().copy_text(address.clone());
            self.copied = Some((address, now));
            ui.ctx().request_repaint_after(Duration::from_secs_f64(COPIED)); // once, to take "Copied" away
        }
    }

    fn line(&self, found: &Found, i18n: &I18n, now: f64) -> (Tone, String) {
        let copied = self
            .copied
            .as_ref()
            .is_some_and(|(address, at)| Some(address) == found.address.as_ref() && now - at < COPIED);
        match &found.address {
            _ if copied => (Tone::Good, i18n.t("traypop-copied")),
            Some(address) if found.online => {
                (Tone::Good, i18n.tf("traypop-online", &[("address", address.clone().into())]))
            }
            Some(address) => (Tone::Idle, i18n.tf("traypop-offline", &[("address", address.clone().into())])),
            None => (Tone::Unknown, i18n.t("traypop-no-address")),
        }
    }
}

fn button(ui: &mut Ui, t: &Tokens, action: &Action, primary: bool) -> Option<Command> {
    let clicked = ui.add_enabled(action.enabled, parts::button(t, &action.text, primary)).clicked();
    clicked.then(|| action.command.clone())
}

/// The name of the app, the state of everything, and "Open window".
fn header(ui: &mut Ui, t: &Tokens, model: &Model) -> Option<Command> {
    let row = ui.horizontal(|ui| {
        parts::sized_title(ui, t, "TailSocks", 15.0);
        ui.with_layout(Layout::right_to_left(Align::Center), |ui| button(ui, t, &model.open, false)).inner
    });
    parts::status(ui, t, model.tone, &model.summary);
    row.inner
}

/// The switch of an account, as the menu offers it, and its exit node.
fn account(ui: &mut Ui, t: &Tokens, i18n: &I18n, card: &Card) -> Option<Command> {
    let menu = &card.menu;
    let busy = i18n.t("traypop-busy");
    let blocked = (!menu.button.enabled).then_some(busy.as_str());
    let mut wanted = None;
    parts::setting_group(ui, t, i18n, "", |group| {
        let row = Row::new(&menu.name).state(menu.tone, &menu.state).blocked(blocked);
        let clicked = match card.switch {
            Switch::Button => group.button_if(menu.button.enabled, row, &menu.button.text).clicked(),
            switch => group.switch(row, &mut (switch == Switch::On)).changed(),
        };
        if clicked {
            wanted = Some(menu.button.command.clone());
        }
        let Some(exit) = &menu.exit else { return };
        let Some((_, current, _)) = exit.choices.iter().find(|(_, _, chosen)| *chosen) else { return };
        let mut all: Vec<(Command, String)> =
            exit.choices.iter().map(|(text, command, _)| (command.clone(), text.clone())).collect();
        all.extend(exit.all.iter().map(|action| (action.command.clone(), action.text.clone())));
        let label = i18n.t("traypop-exit");
        let row = Row::new(&label).inline().blocked(if exit.enabled { None } else { blocked });
        wanted = wanted.take().or(group.choice(row, current, &all));
    });
    wanted
}

/// What goes through Tailscale, and the ways to quit.
fn footer(ui: &mut Ui, t: &Tokens, model: &Model) -> Option<Command> {
    ui.separator();
    parts::hint(ui, t, &model.scope);
    let row = ui.horizontal_wrapped(|ui| {
        let quit = button(ui, t, &model.quit, false);
        quit.or(button(ui, t, &model.stop_all, false))
    });
    row.inner
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use eframe::egui::{Event, vec2};
    use pinus_egui_kit::theme::Preset;
    use tailsocks_backend::{Link, Process, Snapshot, View};

    use super::*;
    use crate::design::parts::testing::{Window, middle, press};
    use crate::popover::model::build;
    use crate::popover::place::{MOST, WIDTH};
    use crate::screens::nodes::testing::account as with_peers;
    use crate::tray::Busy;

    fn accounts() -> Vec<Account> {
        let mut first = with_peers(30);
        first.name = "A personal tailnet with a rather long name for its card".into();
        first.exit_node = "n10".into();
        let second = Account { id: "a2".into(), name: "Work".into(), process: Process::Stopped, ..Account::default() };
        let login = Account {
            id: "a3".into(),
            name: "School".into(),
            process: Process::Running,
            state: "NeedsLogin".into(),
            ..Account::default()
        };
        vec![first, second, login]
    }

    fn view(link: Link) -> View {
        View { link, snapshot: Arc::new(Snapshot { seq: 1, accounts: accounts(), ..Snapshot::default() }) }
    }

    /// Draws it as its window does, at its width.
    fn draw(window: &mut Window, panel: &mut Panel, view: &View, busy: &Busy, events: Vec<Event>) -> Option<Clicked> {
        let model = build(view, &window.i18n, busy);
        let grid = Grid::default();
        let all = &view.snapshot.accounts;
        window.frame(events, |ui, t, i18n| framed(ui, t, |ui| panel.ui(ui, t, i18n, (&model, &grid), all)))
    }

    /// As wide as the popover, and so high that all of it is drawn: its
    /// window scrolls.
    fn window(preset: Preset, language: &str) -> Window {
        Window::new(preset, language, vec2(WIDTH, 3.0 * MOST))
    }

    #[test]
    fn nothing_is_cut_off_in_its_width() {
        for preset in [Preset::Mac, Preset::Fluent] {
            for language in ["en", "ru"] {
                let at = format!("{preset:?} {language}");
                let mut window = window(preset, language);
                let mut panel = Panel { query: "host".into(), ..Panel::default() };
                for link in [Link::Connected, Link::Failed("refused".into())] {
                    let view = view(link);
                    draw(&mut window, &mut panel, &view, &Busy::default(), vec![]);
                    window.assert_fits(&at);
                    let busy = Busy { stopping: true, ..Busy::default() };
                    draw(&mut window, &mut panel, &view, &busy, vec![]);
                    window.assert_fits(&at);
                }
                let texts = ["TailSocks", &window.i18n.t("traypop-open"), &window.i18n.t("tray-stop-all")];
                draw(&mut window, &mut panel, &view(Link::Connected), &Busy::default(), vec![]);
                for text in texts {
                    assert!(window.shows(text), "{at}: {text}");
                }
            }
        }
    }

    /// Clicks on a part of the last frame, and returns what it wants.
    fn click(window: &mut Window, panel: &mut Panel, view: &View, name: &str) -> Option<Clicked> {
        let at = middle(window.named(name));
        let mut wanted = None;
        for event in press(at) {
            wanted = wanted.or(draw(window, panel, view, &Busy::default(), vec![event]));
        }
        wanted
    }

    #[test]
    fn clicks_send_what_the_menu_offers() {
        let view = view(Link::Connected);
        let mut window = window(Preset::Mac, "en");
        let mut panel = Panel::default();
        draw(&mut window, &mut panel, &view, &Busy::default(), vec![]);
        let first = crate::tray::short(&view.snapshot.accounts[0].name, crate::tray::MAX_NAME);
        let cases = [
            ("Open window", Command::Show, true),
            (first.as_str(), Command::Connect("a1".into(), false), false),
            ("Work", Command::Start("a2".into()), false),
            ("Log in…: School", Command::ShowLogin("a3".into()), true),
            ("Stop all accounts and quit", Command::StopAllAndQuit, true),
        ];
        for (name, command, closes) in cases {
            assert_eq!(click(&mut window, &mut panel, &view, name), Some(Clicked { command, closes }), "{name}");
        }
    }

    #[test]
    fn a_busy_account_cannot_be_switched() {
        let view = view(Link::Connected);
        let mut window = window(Preset::Mac, "en");
        let mut panel = Panel::default();
        let busy = Busy { accounts: ["a2".to_owned()].into(), stopping: false };
        draw(&mut window, &mut panel, &view, &busy, vec![]);
        let at = middle(window.named("Work"));
        for event in press(at) {
            assert_eq!(draw(&mut window, &mut panel, &view, &busy, vec![event]), None);
        }
        assert!(window.shows("Waiting for an answer"));
    }

    #[test]
    fn the_search_copies_an_address() {
        let view = view(Link::Connected);
        let mut window = window(Preset::Mac, "en");
        let mut panel = Panel { query: "host-0002".into(), ..Panel::default() };
        draw(&mut window, &mut panel, &view, &Busy::default(), vec![]);
        assert!(window.shows("100.64.0.2 (online)"), "{:?}", window.texts);
        assert_eq!(click(&mut window, &mut panel, &view, "Copy: host-0002"), None, "nothing for the layer");
        draw(&mut window, &mut panel, &view, &Busy::default(), vec![]);
        assert!(window.shows("Copied"));
        assert_eq!(panel.copied.as_ref().map(|(address, _)| address.as_str()), Some("100.64.0.2"));

        let mut panel = Panel { query: "nothing like it".into(), ..Panel::default() };
        draw(&mut window, &mut panel, &view, &Busy::default(), vec![]);
        assert!(window.shows("No devices found"));
        // Not while no account is connected: nothing would be known.
        let failed = View { link: Link::Stopped, ..view.clone() };
        draw(&mut window, &mut panel, &failed, &Busy::default(), vec![]);
        assert!(!window.shows("No devices found"));
    }
}
