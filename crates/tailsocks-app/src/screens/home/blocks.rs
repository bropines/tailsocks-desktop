//! The views with a block for each account, and with one account: the name, the
//! state and the buttons of an account, and the buttons for the other ones.

use eframe::egui::{Align, Layout as Place, Popup, RichText, TextStyle, Ui, Vec2, vec2};
use tailsocks_backend::Account;

use super::{Act, Draw, MOST_OTHERS, menu_item};
use crate::design::{Icon, Tone, parts};
use crate::home::layout::{Change, HomeView, List};
use crate::home::tiles::{self, Command};
use crate::screens::accounts::Action;
use crate::ui::Page;

impl<'a> Draw<'a> {
    /// The states of the accounts that are not chosen.
    pub(super) fn others(&mut self, ui: &mut Ui) {
        let chosen = self.selected.map(|account| account.id.as_str());
        let others = self.home.accounts().iter().filter(|account| Some(account.id.as_str()) != chosen);
        let others: Vec<_> = others
            .map(|account| {
                let (mut tone, state) = self.home.state(account);
                let mut text = format!("{}: {state}", account.name);
                // Their warnings have no room here, but they must be seen.
                if self.home.needs_attention(account) {
                    text = self.named("home-has-warnings", tiles::without_stop(&text));
                    if tone != Tone::Bad {
                        tone = Tone::Warn;
                    }
                }
                (account, tone, text)
            })
            .collect();
        if others.len() > MOST_OTHERS {
            let worst = others.iter().map(|(_, tone, _)| *tone).min_by_key(|tone| tiles::rank(*tone));
            let tone = worst.filter(|tone| tiles::rank(*tone) < tiles::rank(Tone::Plain)).unwrap_or_default();
            let title = self.count("home-others-count", others.len());
            self.line(ui, self.root.with("others"), tone, ["", &title, ""], |draw, ui| {
                ui.horizontal_wrapped(|ui| draw.choose(ui, &others));
            });
        } else if !others.is_empty() {
            let title = RichText::new(self.text("home-others")).color(self.t.weak).small();
            ui.horizontal_wrapped(|ui| {
                ui.label(title);
                self.choose(ui, &others);
            });
        }
    }

    /// A button for each of these accounts with its state, in a wrapping row.
    fn choose(&mut self, ui: &mut Ui, accounts: &[(&Account, Tone, String)]) {
        ui.spacing_mut().item_spacing = Vec2::splat(6.0);
        for (account, tone, text) in accounts {
            if parts::status_button(ui, &self.t, *tone, text).clicked() {
                let open = Command::Open { page: Page::Home, account: Some(account.id.clone()) };
                self.acts.push(Act::Do(open));
            }
        }
    }

    /// `alert` is whether its line is shown.
    pub(super) fn block(&mut self, ui: &mut Ui, account: &'a Account, alert: bool) {
        let (t, has_tiles) = (self.t.clone(), tiles::has_tiles(account));
        // With one account there is nothing to make room for.
        let fold = (has_tiles && self.ids.len() > 1).then(|| self.layout.is_folded(&account.id));
        parts::card(ui, &t, |ui| {
            self.head(ui, account, fold);
            if let Some(alert) = self.home.alert(account).filter(|_| alert) {
                self.alert(ui, &alert);
            }
            self.failure(ui, account);
            if has_tiles && fold != Some(true) {
                self.grid(ui, List::Account, Some(account));
            } else if has_tiles && self.home.is_current() {
                parts::hint(ui, &t, &self.home.exit_line(account));
            }
        });
    }

    /// Who it is, its state, and its buttons. `fold` is whether its tiles are
    /// folded, if they can be.
    pub(super) fn head(&mut self, ui: &mut Ui, account: &'a Account, fold: Option<bool>) {
        let t = self.t.clone();
        let running = self.jobs.get(&account.id).running;
        let size = vec2(ui.available_width(), t.control);
        // The name can be higher than the buttons, which stay at the top. They
        // need their own layout: without it their texts would be at the top too.
        ui.allocate_ui_with_layout(size, Place::right_to_left(Align::TOP), |ui| {
            ui.with_layout(Place::right_to_left(Align::Center), |ui| {
                if let Some(folded) = fold {
                    let (icon, text) = if folded { (Icon::Down, "home-unfold") } else { (Icon::Up, "home-fold") };
                    if parts::icon_button(ui, &t, icon, &self.named(text, &account.name), true).clicked() {
                        self.acts.push(Act::Change(Change::Fold(account.id.clone())));
                    }
                }
                let more = parts::icon_button(ui, &t, Icon::More, &self.named("home-more", &account.name), true);
                Popup::menu(&more).show(|ui| self.account_menu(ui, account, running));
                if let Some(button) = self.home.main_button(account) {
                    let look = parts::button(&t, &button.text, button.primary);
                    if ui.add_enabled(!running, look).on_hover_text(&button.name).clicked() {
                        self.acts.push(Act::Do(button.command));
                    }
                }
                if running {
                    ui.spinner();
                }
                if self.editing && self.view == HomeView::Accounts {
                    self.order_buttons(ui, account);
                }
            });
            ui.with_layout(Place::top_down(Align::LEFT), |ui| {
                ui.spacing_mut().item_spacing.y = 2.0;
                let larger = if self.view == HomeView::One { 4.0 } else { 1.0 };
                let size = TextStyle::Body.resolve(ui.style()).size + larger;
                parts::sized_title(ui, &t, &account.name, size);
                let (tone, state) = self.home.state(account);
                parts::status(ui, &t, tone, &state);
                let who = self.home.who(account);
                if !who.is_empty() {
                    parts::hint(ui, &t, &who);
                }
            });
        });
    }

    /// Moves the block of an account while the page is arranged.
    fn order_buttons(&mut self, ui: &mut Ui, account: &Account) {
        let order = self.layout.order(&self.ids);
        let Some(n) = order.iter().position(|id| *id == account.id) else { return };
        let name = |text: &str| self.named(text, &account.name);
        let (down, up) = (name("home-order-down"), name("home-order-up"));
        let after = order.get(n + 1).map(|id| (*id).to_owned());
        let before = n.checked_sub(1).and_then(|m| order.get(m)).map(|id| (*id).to_owned());
        for (icon, text, to) in [(Icon::Down, down, after), (Icon::Up, up, before)] {
            let clicked = parts::icon_button(ui, &self.t, icon, &text, to.is_some()).clicked();
            if let Some(to) = to.filter(|_| clicked) {
                self.acts.push(Act::Change(Change::Account(account.id.clone(), to)));
            }
        }
    }

    pub(super) fn account_menu(&mut self, ui: &mut Ui, account: &Account, running: bool) {
        let id = || account.id.clone();
        let stop = Command::Do(Action::Stop, id());
        let open = |page| Command::Open { page, account: Some(id()) };
        for (text, enabled, command) in [
            ("accounts-stop", !running && self.home.can_stop(account), stop),
            ("home-choose-exit", true, open(Page::ExitNodes)),
            ("home-open-settings", true, open(Page::Settings)),
            ("home-open-accounts", true, open(Page::Accounts)),
        ] {
            if menu_item(ui, self.text(text), enabled) {
                self.acts.push(Act::Do(command));
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use pinus_egui_kit::theme::Preset;
    use tailsocks_backend::Process;

    use super::super::testing::{Window, account, two};
    use super::*;

    #[test]
    fn every_view_says_whose_state_it_is() {
        let mut all = Window::new(HomeView::All, two());
        all.settle();
        for kind in ["Exit node", "Devices", "Proxy address"] {
            for name in ["Alpha", "Beta"] {
                assert!(all.shows(&format!("{kind} · {name}")), "{kind} {name}: {:?}", all.texts);
            }
        }
        let mut accounts = Window::new(HomeView::Accounts, two());
        assert!(accounts.shows("Alpha") && accounts.shows("Beta") && accounts.shows("Connected"));
        // The one that is chosen is in the header, and the others are below.
        let mut one = Window::new(HomeView::One, two());
        assert!(one.shows("Alpha") && one.shows("Beta: Disconnected"));
        let header = one.texts.iter().find(|(text, _)| text == "Alpha").unwrap().1;
        assert!(header.center().y < 64.0, "{header:?}");
        one.click("Beta: Disconnected");
        assert_eq!((one.account.as_deref(), one.page), (Some("a2"), Page::Home));
        assert!(one.shows("Alpha: Connected"));
        // A screen reader says it at every tile, also where it is not drawn.
        for (mut window, names) in [(one, &["Beta"][..]), (accounts, &["Alpha", "Beta"]), (all, &["Alpha", "Beta"])] {
            window.ctx.enable_accesskit();
            window.settle();
            for (kind, name) in
                ["Exit node", "Devices", "Proxy address"].iter().flat_map(|k| names.iter().map(move |n| (k, n)))
            {
                let heard = window.heard.iter().any(|label| label.starts_with(&format!("{kind}, {name}, ")));
                assert!(heard, "{kind}, {name}: {:?}", window.heard);
            }
        }
    }

    #[test]
    fn one_account_is_simple_in_every_view() {
        for view in HomeView::ALL {
            let mut window = Window::new(view, vec![account("a1", "Alpha", "Running")]);
            assert!(window.shows("Alpha"), "{view:?}");
            let names = window.texts.iter().filter(|(text, _)| text.contains("Alpha")).count();
            assert_eq!(names, 1, "{view:?}: {:?}", window.texts);
            assert!(!window.shows("Other accounts") && !window.shows("Shared"), "{view:?}");
        }
    }

    #[test]
    fn the_text_of_the_main_button_is_in_its_middle() {
        for (view, preset) in [HomeView::Accounts, HomeView::One].iter().flat_map(|v| Preset::ALL.map(|p| (*v, p))) {
            let mut window = Window::new(view, vec![account("a1", &"Alpha ".repeat(40), "Running")]);
            window.preset = preset;
            crate::design::apply(&window.ctx, preset.theme(true), Default::default());
            window.settle();
            let text = window.place("Disconnect");
            let around = window.fills.iter().filter(|fill| fill.contains_rect(text));
            let button = around.min_by(|a, b| a.area().total_cmp(&b.area())).expect("it has a fill");
            let off = (text.center().y - button.center().y).abs();
            assert!(button.height() < 60.0 && off <= 0.75, "{view:?} {preset:?}: {text:?} in {button:?}");
        }
    }

    #[test]
    fn the_other_accounts_are_next_to_each_other() {
        let mut all = two();
        all.push(Account { process: Process::Waiting, ..account("a3", "Gamma", "") });
        all.push(account("a4", &"Delta ".repeat(60), "Stopped"));
        let mut many = all.clone();
        let mut window = Window::new(HomeView::One, all);
        window.settle();
        let (beta, gamma) = ("Beta: Disconnected", "Gamma: Failed, will start again soon, with warnings");
        assert_eq!(window.place(beta).center().y, window.place(gamma).center().y);
        assert!(window.place(beta).right() < window.place(gamma).left());
        assert!(window.texts.iter().all(|(_, rect)| rect.right() <= 901.0), "{:?}", window.texts);
        // Nothing is cut off. Without room they go to the next row, each as a
        // whole.
        for width in [560.0, 420.0] {
            window.size.x = width;
            window.settle();
            assert!(window.texts.iter().all(|(_, rect)| rect.right() <= width + 1.0), "{:?}", window.texts);
        }
        assert!(window.place(beta).bottom() < window.place(gamma).top());
        window.click(gamma);
        assert_eq!((window.account.as_deref(), window.calls()), (Some("a3"), 0));
        let dots = |text: &str| text.contains(".,") || text.contains(". ,");
        assert!(!window.texts.iter().any(|(text, _)| dots(text)), "{:?}", window.texts);

        // More of them are one line, until it is opened.
        many.push(account("a5", "Epsilon", "Running"));
        let mut window = Window::new(HomeView::One, many);
        assert!(window.shows("Other accounts: 4") && !window.shows(beta));
        window.click("Other accounts: 4");
        assert!(window.shows("Epsilon: Connected") && window.shows("Other accounts: 4"));
        window.click(beta);
        assert_eq!((window.account.as_deref(), window.calls()), (Some("a2"), 0));
    }
}
