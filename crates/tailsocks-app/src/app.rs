//! The main window: navigation, the state of the layer, the theme, and what
//! closing the window does.

use std::path::PathBuf;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::{Duration, Instant};

use eframe::egui::{self, ViewportCommand};
use pinus_egui_kit::platform::{appearance, window};
use pinus_egui_kit::theme::Theme;
use tailsocks_backend::{Link, View};

use crate::design::look::titlebar::{Bar, Frame};
use crate::design::look::{self, Behind, Look, Os, Through};
use crate::design::navigation::{self, Item, Section as NavSection};
use crate::design::{self, Icon, Tokens, Tone, motion, parts};
#[cfg(target_os = "macos")]
use crate::instance::Request;
use crate::links;
use crate::popover::{self, Popover};
use crate::screens::general::Section;
use crate::screens::settings::stop_all;
use crate::screens::share::Sharing;
use crate::screens::{Screens, layer, other_program, tun};
use crate::send_window::{self, Happened, SendWindow};
use crate::shell::{CLOSE_TO_HIDE, Closing, Event, Open, Shell, Wish};
use crate::tray::Command;
use crate::ui::{Cx, Page, error, primary_button};
use crate::windowing::Windowing;

#[derive(Clone, Default)]
pub struct Options {
    pub page: Option<Page>,
    /// The map of the tailnet is open on the page of the devices.
    pub map: bool,
    /// The ID of the account to show.
    pub account: Option<String>,
    /// The first window is the one for sending files.
    pub send: bool,
    /// Start with only the tray icon, if there is one.
    pub hidden: bool,
    /// Save a picture of the window and exit.
    pub screenshot: Option<PathBuf>,
    /// For the commands that the user can copy.
    pub cli: Option<crate::ssh::Cli>,
    /// The window was made so that it can be see-through.
    pub see_through: bool,
    /// The first inner size of the main window, if not the usual one. Only
    /// for demos, for screenshots.
    pub size: Option<[f32; 2]>,
    /// `--system-frame`: the system's title bar, whatever the settings say.
    pub system_frame: bool,
    /// `--look`, only for demos.
    pub look: Option<pinus_egui_kit::theme::Preset>,
    /// How the window gets its title bar, see [`Frame::of`].
    pub frame: Frame,
    /// The window was made as a unified one of macOS, see
    /// [`look::unified`]: without its own title bar.
    pub unified: bool,
}

impl Options {
    /// For the next first window.
    pub fn open(&mut self, open: Open) {
        self.send = open == Open::Send;
        if let Open::Main(target) = open {
            (self.page, self.account) = target.unzip();
        }
    }
}

pub struct App<'a> {
    send: SendWindow,
    /// At the tray icon, see [`crate::popover`].
    popover: Popover,
    /// What the demo page of the popover keeps.
    popover_demo: popover::Panel,
    shell: &'a mut Shell,
    /// The user closed the window, and the tray stays.
    hidden: &'a mut bool,
    /// The window is closing, and nothing may cancel that.
    leaving: bool,
    /// When it was hidden, if it only waits to lose the focus before it
    /// closes. See [`Windowing::close_after`].
    unfocusing: Option<Instant>,
    windowing: Windowing,
    /// See [`Closing::Explain`]. `Some` while the explanation is open.
    explain: Option<Result<(), String>>,
    theme: Theme,
    dark: Option<bool>,
    /// What `theme` was made with.
    look: Look,
    behind: Behind,
    see_through: bool,
    /// The app's own title bar, if the window has one.
    bar: Bar,
    /// See [`Options::unified`].
    unified: bool,
    /// The `dark` that the window itself was told, because the material
    /// behind it follows that.
    window_dark: Option<Option<bool>>,
    /// The system's accent or dark mode changed.
    look_changed: Arc<AtomicBool>,
    /// What egui knows of it. On macOS and Windows nothing else says that it
    /// has changed.
    system_theme: Option<egui::Theme>,
    page: Page,
    account: Option<String>,
    screens: Screens,
    screenshot: Option<PathBuf>,
    frames: u32,
}

/// A page in the navigation: its icon and the ID of its text.
type NavPage = (Page, Icon, &'static str);

/// The sections of the navigation, each with the ID of its title, and their
/// pages. TUN is only there when it can be used. The last section is at the
/// bottom on macOS and Windows.
#[rustfmt::skip]
const SECTIONS: [(Option<&str>, &[NavPage]); 4] = [
    (None, &[(Page::Home, Icon::Home, "home-title")]),
    (Some("app-section-network"), &[
        (Page::Accounts, Icon::User, "app-accounts"),
        (Page::Devices, Icon::Devices, "app-devices"),
        (Page::ExitNodes, Icon::Exit, "app-exit-nodes"),
        (Page::Admin, Icon::Shield, "admin-title"),
    ]),
    (Some("app-section-tools"), &[
        (Page::Files, Icon::File, "files-title"),
        (Page::Serve, Icon::Globe, "app-serve"),
        (Page::Apps, Icon::Apps, "apps-title"),
        (Page::Agents, Icon::Plug, "agents-title"),
        (Page::Logs, Icon::Log, "diag-tab-logs"),
        (Page::Diagnostics, Icon::Diagnostics, "diag-title"),
        (Page::Tun, Icon::Tunnel, "tun-title"),
    ]),
    (None, &[(Page::Settings, Icon::Settings, "app-settings")]),
];

fn is_dark(dark: Option<bool>) -> bool {
    dark.or_else(appearance::system_prefers_dark).unwrap_or(true)
}

fn apply_theme(ctx: &egui::Context, dark: Option<bool>, look: Look) -> Theme {
    appearance::set_menu_theme(dark);
    let mut theme = look::preset().theme(is_dark(dark));
    theme.resolve_system_accent(appearance::system_accent().as_ref());
    design::apply(ctx, theme, look)
}

impl<'a> App<'a> {
    /// `hidden` says, after the window is gone, whether the tray stays.
    pub fn new(
        ctx: &egui::Context,
        shell: &'a mut Shell,
        hidden: &'a mut bool,
        look_changed: Arc<AtomicBool>,
        options: Options,
    ) -> App<'a> {
        shell.waker.set_window(Some(ctx.clone()));
        shell.make_tray();
        shell.make_lists();
        *hidden = false;
        design::fonts::prefer_cjk(shell.i18n.code());
        design::fonts::install(ctx);
        let dark = shell.general.dark();
        let mut screens = Screens::default();
        screens.settings.general = Section::new(shell.general.clone());
        screens.settings.agents.cli = options.cli.clone();
        screens.devices = crate::screens::devices::Screen::new(options.cli.clone());
        if options.map {
            screens.devices.show_map();
        }
        let events = shell.events.clone();
        let sharing = Sharing::new(move |problem| events.send(Event::Share(problem)));
        (screens.devices.sharing, screens.files.sharing) = (sharing.clone(), sharing);
        screens.files.sending = shell.sending.clone();
        screens.files.exports = shell.general.exports.clone();
        screens.files.set_disks(shell.disks.clone());
        screens.apps = crate::screens::apps::Screen::new(shell.apps.clone(), options.cli.clone());
        screens.home = crate::screens::home::Screen::new(shell.general.clone(), shell.apps.clone());
        // Until there is something behind the window.
        let look = shell.general.look(look::system()).opaque();
        let title_bar = (Os::THIS == Os::Windows).then(|| options.frame.setting());
        *shell.general.made.lock().unwrap() = Some(look::Made { see_through: options.see_through, title_bar });
        let mut app = App {
            send: SendWindow::default(),
            popover: Popover::default(),
            popover_demo: popover::Panel::default(),
            shell,
            hidden,
            leaving: false,
            unfocusing: None,
            windowing: Windowing::default(),
            explain: None,
            theme: apply_theme(ctx, dark, look),
            dark,
            look,
            behind: Behind::default(),
            see_through: options.see_through,
            bar: Bar::new(options.frame),
            unified: options.unified,
            window_dark: None,
            look_changed,
            system_theme: None,
            page: options.page.unwrap_or(Page::Home),
            account: options.account,
            screens,
            screenshot: options.screenshot,
            frames: 0,
        };
        if options.hidden {
            match app.shell.tray_visible() {
                Ok(()) => app.hide(ctx),
                Err(why) => app.shell.notice("general-login-no-tray", why),
            }
        }
        #[cfg(target_os = "macos")]
        crate::opened::listen(); // AppKit may have taken it back while it started
        #[cfg(target_os = "macos")]
        links::mac::listen(); // the same
        #[cfg(target_os = "macos")]
        if app.shell.is_known_to_system() {
            let events = app.shell.events.clone();
            let chosen = move |files| events.send(Event::Request(Request::files(files).limited()));
            crate::opened::service::offer(chosen);
        }
        if options.send {
            app.send.open_first(app.shell, &app.theme, app.account.clone());
        } else if app.shell.send_open {
            app.open_send(ctx);
        }
        app
    }

    /// Shows the window for sending files, or the files page if there can be
    /// no such window.
    fn open_send(&mut self, ctx: &egui::Context) {
        if self.send.open(ctx, self.shell, &self.theme, self.account.clone()) {
            window::set_in_app_switcher(true);
        } else {
            self.send_here(ctx);
        }
    }

    fn send_here(&mut self, ctx: &egui::Context) {
        self.page = Page::Files;
        self.show(ctx, None);
    }

    /// See [`SendWindow::update`]. Without any other window, closing it is
    /// like closing the main one. It says so itself, so nothing is explained.
    fn update_send(&mut self, ctx: &egui::Context) {
        let view = self.shell.backend.view();
        let alone = *self.hidden || self.send.is_first();
        let notices = if alone { self.shell.notices.len() } else { 0 };
        match self.send.update(ctx, &view, notices) {
            None => {}
            Some(Happened::Main(page, account)) => {
                self.page = page;
                self.account = account.or(self.account.take());
                self.show(ctx, None);
            }
            Some(Happened::Closed { first }) => {
                self.shell.send_open = false;
                if first {
                    send_window::make_main(ctx); // for the next time
                }
                if !alone {
                    return; // the files page still shows what is chosen
                }
                self.shell.sending.lock().unwrap().forget();
                if self.shell.tray_visible().is_ok() {
                    self.hide(ctx);
                } else {
                    *self.hidden = false;
                    self.leave(ctx);
                }
            }
        }
    }

    fn show(&mut self, ctx: &egui::Context, target: Option<(Page, String)>) {
        if self.send.is_first() {
            self.send.become_second(ctx);
        }
        if let Some((page, account)) = target {
            self.page = page;
            self.account = Some(account).filter(|account| !account.is_empty()).or(self.account.take());
        }
        *self.hidden = false;
        window::set_in_app_switcher(true);
        for command in [ViewportCommand::Visible(true), ViewportCommand::Minimized(false), ViewportCommand::Focus] {
            ctx.send_viewport_cmd(command);
        }
        if self.windowing.needs_attention(ctx.input(|i| i.viewport().focused)) {
            let kind = egui::UserAttentionType::Informational;
            ctx.send_viewport_cmd(ViewportCommand::RequestUserAttention(kind));
        }
    }

    /// Under an open question the page stays, so that a link cannot change
    /// what the answer is about.
    fn follow(&mut self, ctx: &egui::Context, target: links::Target) {
        if self.explain.is_some() || ctx.memory(|memory| memory.top_modal_layer().is_some()) {
            self.shell.notice("links-question", "");
        } else {
            if !links::lead(target, &mut self.page, &mut self.screens) {
                self.shell.notice("links-taken", "");
            }
            ctx.request_repaint();
        }
    }

    fn hide(&mut self, ctx: &egui::Context) {
        *self.hidden = true;
        self.screens.accounts.watch(ctx, *self.hidden, self.page == Page::Accounts); // a hidden window may have no other step
        self.screens.apps.tailcat.watch(ctx, *self.hidden, self.page == Page::Apps);
        if CLOSE_TO_HIDE {
            // It also takes the window for sending with it, which then opens
            // again. So there is always a window, and nothing to wait for.
            self.close_hidden(ctx, Instant::now(), self.send.is_open());
            if !self.leaving {
                ctx.send_viewport_cmd(ViewportCommand::Visible(false));
            }
        } else {
            ctx.send_viewport_cmd(ViewportCommand::Visible(false));
            if !self.send.is_open() {
                window::set_in_app_switcher(false);
            }
        }
    }

    /// `wanted` is something that cannot wait.
    fn close_hidden(&mut self, ctx: &egui::Context, since: Instant, wanted: bool) {
        let focused = ctx.input(|i| i.viewport().focused);
        match self.windowing.close_after(focused, since.elapsed(), wanted) {
            None => self.leave(ctx),
            Some(rest) => {
                self.unfocusing = Some(since);
                ctx.request_repaint_after(rest);
            }
        }
    }

    fn leave(&mut self, ctx: &egui::Context) {
        self.leaving = true;
        ctx.send_viewport_cmd(ViewportCommand::Close);
    }

    fn close_requested(&mut self, ctx: &egui::Context) {
        if self.send.is_open() && self.explain.is_none() {
            ctx.send_viewport_cmd(ViewportCommand::CancelClose);
            if self.send.is_first() {
                self.send.close(); // it may have to wait, see `update_send`
                ctx.request_repaint();
            } else {
                self.hide(ctx); // whether to quit is decided when that closes
            }
            return;
        }
        // To close once more, while the explanation is open, accepts it.
        let closing = if self.explain.is_some() { None } else { Some(self.shell.closing()) };
        if closing == Some(Closing::Quit) {
            self.leaving = true;
            return;
        }
        ctx.send_viewport_cmd(ViewportCommand::CancelClose);
        match closing {
            None => self.accept(ctx),
            Some(Closing::Explain(tray)) => {
                self.explain = Some(tray);
                ctx.request_repaint();
            }
            Some(_) => self.hide(ctx),
        }
    }

    fn accept(&mut self, ctx: &egui::Context) {
        let Some(tray) = self.explain.take() else { return };
        self.shell.explained(tray.is_ok());
        if tray.is_ok() { self.hide(ctx) } else { self.leave(ctx) }
    }

    fn explanation(&mut self, ctx: &egui::Context) {
        let Some(tray) = &self.explain else { return };
        let t = |id: &str| self.shell.i18n.t(id);
        let (title, text, button) = match tray {
            Ok(()) => ("app-close-hide-title", "app-close-hide", "app-close-hide-button"),
            Err(_) => ("app-close-quit-title", "app-close-quit", "app-close-quit-button"),
        };
        let mut accepted = false;
        let frame = egui::Frame::popup(&ctx.global_style()).inner_margin(16.0);
        let modal = egui::Modal::new(egui::Id::unique("closing")).frame(frame).show(ctx, |ui| {
            ui.set_width(400.0);
            ui.heading(t(title));
            ui.add_space(8.0);
            ui.label(self.shell.i18n.tf(text, &[("os", std::env::consts::OS.into())]));
            if let Err(why) = tray {
                if std::env::var("XDG_CURRENT_DESKTOP").is_ok_and(|desktop| desktop.contains("GNOME")) {
                    ui.add_space(8.0);
                    ui.label(t("app-close-quit-gnome"));
                }
                ui.add_space(8.0);
                error(ui, &self.theme, why);
            }
            ui.add_space(16.0);
            let buttons = egui::Layout::right_to_left(egui::Align::Center);
            let cancelled = ui.allocate_ui_with_layout(egui::vec2(400.0, 0.0), buttons, |ui| {
                accepted = primary_button(ui, &self.theme, &t(button)).clicked();
                ui.button(t("app-cancel")).clicked()
            });
            cancelled.inner
        });
        if accepted {
            self.accept(ctx);
        } else if modal.inner || modal.should_close() {
            self.explain = None;
        }
    }

    fn notices(&mut self, ui: &mut egui::Ui) {
        let (mut seen, t) = (None, Tokens::new(&self.theme));
        for (n, notice) in self.shell.notices.iter().enumerate() {
            parts::notice(ui, &t, Tone::Warn, &notice.title(&self.shell.i18n), |ui| {
                notice.reason.draw(ui, &self.theme, &self.shell.i18n);
                if ui.add(parts::button(&t, &self.shell.i18n.t("app-dismiss"), false)).clicked() {
                    seen = Some(n);
                }
            });
            ui.add_space(8.0);
        }
        if let Some(n) = seen {
            self.shell.notices.remove(n);
        }
    }

    /// What the user must know about other copies of the app. Returns whether
    /// it has opened a setting.
    fn copies(&mut self, ui: &mut egui::Ui, view: &View) -> bool {
        let cx = Cx {
            backend: &self.shell.backend,
            view,
            i18n: &self.shell.i18n,
            theme: &self.theme,
            account: &mut self.account,
            page: &mut self.page,
        };
        let other = self.shell.other.as_ref();
        let clicked = other.and_then(|other| other_program::notice(ui, &cx, &self.shell.own, other));
        if clicked == Some(false) {
            self.shell.other = None;
        }
        let setting = self.screens.settings.general.moved_ui(ui, &cx);
        let setting = setting.or((clicked == Some(true)).then_some(stop_all::TITLE));
        let Some(title) = setting else { return false };
        self.screens.settings.show(title);
        self.page = Page::Settings;
        ui.ctx().request_repaint();
        true
    }

    /// Keeps the theme and what is behind the window as the user and the
    /// system want them. What could not be done is in the settings.
    fn update_look(&mut self, ctx: &egui::Context, frame: &eframe::Frame) {
        let general = &self.shell.general;
        let dark = general.dark();
        let mut look = general.look(look::system());
        if !self.see_through {
            look = look.opaque();
        }
        // On Windows the title bar follows the theme too, also on an opaque
        // window.
        if (self.see_through || Os::THIS == Os::Windows) && self.window_dark != Some(dark) {
            self.window_dark = Some(dark);
            ctx.send_viewport_cmd(ViewportCommand::SetTheme(match dark {
                None => egui::SystemTheme::SystemDefault,
                Some(true) => egui::SystemTheme::Dark,
                Some(false) => egui::SystemTheme::Light,
            }));
        }
        let system_theme = ctx.system_theme();
        let other_system = std::mem::replace(&mut self.system_theme, system_theme) != system_theme;
        let changed = self.look_changed.swap(false, Ordering::Relaxed) || dark != self.dark || other_system;
        let is_dark = if changed { is_dark(dark) } else { self.theme.dark };
        if self.send.is_first() {
            look = look.opaque();
        }
        let back = look.back;
        let look = self.behind.update(look, is_dark, |on, dark| look::put(frame, on.then_some(back), dark));
        general.no_material.lock().unwrap().clone_from(&self.behind.problem);
        if changed || look != self.look {
            (self.dark, self.look) = (dark, look);
            self.theme = apply_theme(ctx, dark, look);
        }
    }

    /// Above everything else, also above the window for sending files when
    /// that is the first one.
    fn title_bar(&mut self, ui: &mut egui::Ui, frame: &eframe::Frame) {
        let ctx = ui.ctx().clone();
        let full_screen = look::unified::full_screen(&ctx);
        if self.unified {
            // The system moves them back whenever it lays the window out.
            frame.set_traffic_lights_position(&ctx, look::unified::lights_row(), look::unified::LIGHTS_LEFT);
        }
        let own = self.bar.frame() != Frame::System;
        navigation::keep_free(
            &ctx,
            navigation::Free {
                rows_top: if self.unified { look::unified::insets(full_screen, true).sidebar_top } else { 0.0 },
                over_top: if own { look::titlebar::HEIGHT } else { 0.0 },
            },
        );
        // In a narrow window the bar has the button of the navigation, as
        // the pane's column begins there. Hidden is as of the last frame.
        let menu = own && navigation::is_hidden(&ctx);
        navigation::button_in_title_bar(&ctx, menu);
        if !own {
            return;
        }
        // The saved material, not the effective one (`self.look.back`): with
        // "Leave to the system" the frame is never touched.
        let settings = self.shell.general.settings();
        let name = menu.then(|| self.shell.i18n.t("home-navigation"));
        let t = Tokens::new(&self.theme);
        if self.bar.show(ui, &t, frame, (settings.icon, settings.window_back), name.as_deref()) {
            navigation::open(&ctx);
        }
        let mut problem = self.shell.general.frame_problem.lock().unwrap();
        if *problem != self.bar.problem {
            problem.clone_from(&self.bar.problem);
        }
    }

    /// TUN is experimental: its page is there with its switch, while a service
    /// is installed or that is not known, and while the page is open.
    fn tun_shown(&mut self, ui: &egui::Ui, view: &View) -> bool {
        let open = self.page == Page::Tun;
        let cx = Cx {
            backend: &self.shell.backend,
            view,
            i18n: &self.shell.i18n,
            theme: &self.theme,
            account: &mut self.account,
            page: &mut self.page,
        };
        crate::experimental::shown(ui, &cx, crate::experimental::Feature::Tun, open)
    }

    fn navigation(&mut self, ui: &mut egui::Ui, t: &Tokens, can_tun: bool) {
        let i18n = &self.shell.i18n;
        let section = |(title, pages): &(Option<&str>, &[NavPage])| NavSection {
            title: title.map(|title| i18n.t(title)),
            items: pages
                .iter()
                .filter(|(page, ..)| can_tun || *page != Page::Tun)
                .map(|&(page, icon, text)| Item { page, icon, text: i18n.t(text) })
                .collect(),
        };
        let sections: Vec<_> = SECTIONS.iter().map(section).collect();
        let current = if self.page == Page::HomeEdit { Page::Home } else { self.page };
        if let Some(page) = navigation::show_sections(ui, t, i18n, &sections, current) {
            self.page = page;
        }
    }

    fn take_screenshot(&mut self, ctx: &egui::Context) {
        let Some(path) = self.screenshot.clone() else { return };
        self.frames += 1;
        if self.frames == 10 {
            let done = ctx.clone();
            ctx.send_viewport_cmd(ViewportCommand::Screenshot(egui::ScreenshotCallback::new(move |shot| {
                let [w, h] = shot.size;
                let rgba: Vec<u8> = shot.pixels.iter().flat_map(|p| p.to_array()).collect();
                let saved = image::save_buffer(&path, &rgba, w as u32, h as u32, image::ExtendedColorType::Rgba8);
                if let Err(e) = saved {
                    eprintln!("{}: {e}", path.display());
                }
                done.send_viewport_cmd(ViewportCommand::Close);
            })));
        }
        ctx.request_repaint();
    }
}

/// Says what is wrong with the layer. The screens stay: they show what was
/// last known.
fn link_state(ui: &mut egui::Ui, cx: &Cx) {
    let (title, detail, button) = match &cx.view.link {
        Link::Connected => return,
        Link::Connecting => ("app-link-connecting", "", ""),
        Link::Stopped => ("app-link-stopped", "", "app-link-start"),
        Link::WrongVersion(why) if layer::refuses_as_newer(cx) => ("layer-newer", why.as_str(), ""),
        Link::WrongVersion(why) => ("app-link-version", why.as_str(), "app-link-replace"),
        Link::Failed(why) => ("app-link-failed", why.as_str(), "app-link-retry"),
    };
    let t = Tokens::new(cx.theme);
    let tone = if cx.view.link == Link::Connecting { Tone::Busy } else { Tone::Unknown };
    parts::notice(ui, &t, tone, &cx.t(title), |ui| {
        if !detail.is_empty() {
            error(ui, cx.theme, detail);
        }
        if button == "app-link-replace" {
            layer::effects(ui, cx);
        }
        if !button.is_empty() && ui.add(parts::button(&t, &cx.t(button), true)).clicked() {
            cx.backend.reconnect();
        }
    });
    ui.add_space(8.0);
}

impl eframe::App for App<'_> {
    /// Unlike `ui`, this runs on every system while the window is hidden.
    fn logic(&mut self, ctx: &egui::Context, frame: &mut eframe::Frame) {
        if self.leaving {
            return; // what comes now is for the next window, if there is one
        }
        if let Some(since) = self.unfocusing {
            let wanted = self.shell.poll_for_later();
            return self.close_hidden(ctx, since, wanted);
        }
        self.windowing = Windowing::of(frame);
        for wish in self.shell.poll() {
            match wish {
                Wish::Show(target) => self.show(ctx, target),
                Wish::Send => self.open_send(ctx),
                Wish::Popover(anchor) => {
                    self.popover.clicked(ctx, anchor, self.shell, &self.theme, self.look.through != Through::Opaque)
                }
                Wish::Quit => {
                    *self.hidden = false;
                    return self.leave(ctx);
                }
            }
        }
        if let Some(rest) = self.shell.finish_launch(crate::launch::ordinary(), Instant::now()) {
            ctx.request_repaint_after(rest);
        }
        if let Some(target) = self.shell.link.take() {
            self.follow(ctx, target);
        }
        self.update_send(ctx);
        if self.leaving || self.unfocusing.is_some() {
            return;
        }
        if self.shell.update_tray() {
            ctx.request_repaint_after(Duration::from_secs(1));
        }
        if let Some(due) = self.shell.watch() {
            ctx.request_repaint_after(due);
        }
        self.screens.accounts.watch(ctx, *self.hidden, self.page == Page::Accounts);
        self.screens.apps.tailcat.watch(ctx, *self.hidden, self.page == Page::Apps);
        if ctx.input(|i| i.viewport().close_requested()) {
            self.close_requested(ctx);
        }
    }

    /// After ⌘Q on macOS, this is the last thing that runs: [`crate::main`]
    /// does not go on.
    fn on_exit(&mut self, _: Option<&eframe::glow::Context>) {
        self.shell.general.exports.finish(crate::export::LIMIT);
        // Only when it quits: a hidden window leaves the tray, and the rest
        // of `main` does it on the other systems.
        #[cfg(target_os = "macos")]
        if !*self.hidden {
            self.shell.quit_disks();
        }
    }

    /// Behind everything. Only with a material there can be nothing.
    fn clear_color(&self, _visuals: &egui::Visuals) -> [f32; 4] {
        match self.look.through {
            Through::Opaque => Tokens::new(&self.theme).base.to_normalized_gamma_f32(),
            Through::Less | Through::Full => [0.0; 4],
        }
    }

    fn ui(&mut self, ui: &mut egui::Ui, frame: &mut eframe::Frame) {
        // It needs no main window, so it comes before what that draws.
        self.popover.show(ui.ctx(), self.shell, &self.theme, self.look.through != Through::Opaque);
        if *self.hidden && !self.send.is_open() {
            return; // nobody sees it, but macOS draws it
        }
        self.shell.update_language();
        self.update_look(ui.ctx(), frame);
        self.shell.general.apply_scale(ui.ctx());
        self.shell.general.publish_experimental(ui.ctx());
        self.title_bar(ui, frame);
        if !self.send.show(ui.ctx(), self.shell, &self.theme) {
            self.send_here(&ui.ctx().clone());
        }
        if self.send.is_first() {
            return self.send.draw_first(ui);
        } else if *self.hidden {
            return; // only the window for sending is there
        }
        // A page for QR codes takes what is dropped on it.
        if self.page != Page::Accounts || !self.screens.accounts.take_dropped(ui.ctx()) {
            self.screens.files.take(ui.ctx(), &mut self.page);
        }
        self.screens.settings.stop_all.running = self.shell.stopping();
        let view = self.shell.backend.view();
        let accounts = &view.snapshot.accounts;
        if !accounts.iter().any(|a| Some(&a.id) == self.account.as_ref()) {
            self.account = accounts.first().map(|a| a.id.clone());
        }
        // Only a connected layer knows that there are no accounts.
        let no_accounts = view.link == Link::Connected && accounts.is_empty();
        // The system's proxy may have to be put back after the last account.
        let can_tun = tun::available(&self.shell.backend) && self.tun_shown(ui, &view);
        self.screens.tun.guard.get_or_insert_with(|| self.shell.guard.clone());
        if self.page == Page::Tun && view.link == Link::Connected && !can_tun {
            self.page = Page::Accounts;
        }
        // TUN needs no account here, and turning it off must be possible.
        let nothing_here =
            no_accounts && !matches!(self.page, Page::Settings | Page::Apps | Page::Tun | Page::Admin | Page::Agents);
        let first_start = nothing_here && !self.screens.onboarding.later;
        let (t, narrow) = (Tokens::new(&self.theme), parts::is_narrow(ui.ctx()));
        if first_start {
            navigation::none(ui.ctx());
        } else {
            self.navigation(ui, &t, can_tun);
        }
        let hidden = navigation::is_hidden(ui.ctx());
        let side = t.side(narrow);
        let frame = egui::Frame::new().fill(t.layer);
        // On Windows the page has a round corner next to the navigation.
        let nw = if t.is_fluent() && !first_start && !hidden { 8 } else { 0 };
        let top = frame.corner_radius(egui::CornerRadius { nw, ..egui::CornerRadius::ZERO });
        // In a unified macOS window this is the row of the traffic lights.
        let row_left = if self.unified { look::unified::now(ui.ctx(), !first_start && !hidden).row_left } else { 0.0 };
        let left = (row_left as i8).max(side);
        let margin = egui::Margin { left, right: side, top: 0, bottom: 0 };
        let bar = egui::Panel::top("header").show_separator_line(t.is_mac());
        let unified = self.unified;
        let header = bar.frame(top.inner_margin(margin)).show(ui, |ui| {
            if unified {
                let inner = ui.max_rect();
                let row = egui::Rect::from_min_max(
                    egui::pos2(inner.left() - f32::from(left), inner.top()),
                    egui::pos2(inner.right() + f32::from(side), inner.top() + look::unified::ROW),
                );
                look::unified::drag_area(ui, row, "toolbar");
            }
            let mut cx = Cx {
                backend: &self.shell.backend,
                view: &view,
                i18n: &self.shell.i18n,
                theme: &self.theme,
                account: &mut self.account,
                page: &mut self.page,
            };
            match *cx.page {
                _ if first_start => self.screens.onboarding.header(ui, &mut cx, can_tun),
                Page::Accounts => self.screens.accounts.header(ui, &mut cx),
                Page::Devices => self.screens.devices.header(ui, &mut cx),
                Page::ExitNodes => self.screens.exit_nodes.header(ui, &mut cx),
                Page::Files => self.screens.files.header(ui, &mut cx),
                Page::Apps => self.screens.apps.header(ui, &mut cx),
                Page::Admin => self.screens.accounts.admin.page_header(ui, &cx),
                Page::Agents => parts::page_header(ui, &t, cx.i18n, &cx.t("agents-title"), |_| {}),
                Page::Serve => self.screens.diagnostics.serve_header(ui, &mut cx),
                Page::Logs => self.screens.diagnostics.logs_header(ui, &mut cx),
                Page::Diagnostics => self.screens.diagnostics.header(ui, &mut cx),
                Page::Settings => self.screens.settings.header(ui, &mut cx),
                Page::Tun => self.screens.tun.header(ui, &cx),
                Page::Parts => self.screens.parts_demo.header(ui, &cx),
                Page::TrayPopover => parts::page_header(ui, &t, cx.i18n, &cx.t("traypop-demo"), |_| {}),
                Page::Home | Page::HomeEdit => self.screens.home.header(ui, &mut cx),
            }
        });
        // The settings of Taildrop and Taildrive, under the header of the files.
        if self.page == Page::Files && self.screens.files.is_on_main() && !first_start {
            let strip = frame.inner_margin(egui::Margin::symmetric(side, 4));
            egui::Panel::top("files-settings").frame(strip).show_separator_line(false).show(ui, |ui| {
                if let Some(title) = crate::screens::files_settings::show(ui, &t, &self.shell.i18n) {
                    self.screens.settings.show(title);
                    self.page = Page::Settings;
                }
            });
        }
        // TUN is for the whole computer, so there it would not be true.
        if !matches!(self.page, Page::Tun | Page::Admin | Page::Agents) {
            egui::Panel::bottom("scope")
                .frame(frame.inner_margin(egui::Margin::symmetric(side, 5)))
                .show(ui, |ui| parts::hint(ui, &t, &self.shell.i18n.t("apps-scope")));
        }
        // Each page remembers how far it is scrolled, and so do a device, a
        // category of the settings and a test of the diagnostics.
        let one = self.page == Page::Devices && self.screens.devices.shows_one();
        let part = match self.page {
            Page::Settings => self.screens.settings.open_part(),
            Page::Diagnostics => self.screens.diagnostics.open_part(),
            Page::Serve => self.screens.diagnostics.serve_part(),
            Page::Apps => self.screens.apps.tailcat.open_part(),
            _ => "",
        };
        // Arranging the home page is the same page: no new scroll, no new entrance.
        let shown_page = if self.page == Page::HomeEdit { Page::Home } else { self.page };
        let page = ("page", shown_page as u8, one, part, first_start);
        // A new page comes in, but not another part of the same one.
        let appearing = egui::Id::unique(("appear", shown_page as u8, first_start));
        let scrolled = egui::ScrollArea::vertical().id_salt(page);
        let mut content = |ui: &mut egui::Ui| {
            if !first_start {
                // Nothing pushes the worst warning out of the window.
                let mut cx = Cx {
                    backend: &self.shell.backend,
                    view: &view,
                    i18n: &self.shell.i18n,
                    theme: &self.theme,
                    account: &mut self.account,
                    page: &mut self.page,
                };
                let page = *cx.page;
                self.screens.home.worst(ui, &mut cx);
                if *cx.page != page {
                    return; // the header and what scrolls are still those of the old page
                }
            }
            self.notices(ui);
            if self.copies(ui, &view) {
                return; // as above
            }
            let mut cx = Cx {
                backend: &self.shell.backend,
                view: &view,
                i18n: &self.shell.i18n,
                theme: &self.theme,
                account: &mut self.account,
                page: &mut self.page,
            };
            link_state(ui, &cx);
            layer::notice(ui, &cx);
            crate::screens::updates::offer(ui, &cx, &self.shell.general);
            self.screens.apps.warning(ui, &mut cx);
            self.screens.apps.tailcat.warning(ui, &mut cx);
            if nothing_here {
                self.screens.onboarding.ui(ui, &mut cx);
            }
            if first_start {
                return;
            }
            match *cx.page {
                Page::Home | Page::HomeEdit => self.screens.home.ui(ui, &mut cx),
                Page::Accounts => self.screens.accounts.ui(ui, &mut cx),
                Page::Devices => self.screens.devices.ui(ui, &mut cx),
                Page::ExitNodes => self.screens.exit_nodes.ui(ui, &mut cx),
                Page::Settings => self.screens.settings.ui(ui, &mut cx),
                Page::Files => self.screens.files.ui(ui, &mut cx),
                Page::Serve => self.screens.diagnostics.serve_ui(ui, &mut cx),
                Page::Logs => self.screens.diagnostics.logs_ui(ui, &mut cx),
                Page::Diagnostics => self.screens.diagnostics.ui(ui, &mut cx),
                Page::Apps => self.screens.apps.ui(ui, &mut cx),
                Page::Admin => self.screens.accounts.admin.page_ui(ui, &cx),
                Page::Agents => self.screens.settings.agents_page(ui, &mut cx),
                Page::Tun if can_tun => self.screens.tun.ui(ui, &cx),
                Page::Tun => {} // until a layer has said whether it can
                Page::Parts => self.screens.parts_demo.ui(ui, &cx),
                Page::TrayPopover => popover::demo(ui, self.shell, &mut self.popover_demo, &self.theme),
            }
        };
        let central = frame.inner_margin(egui::Margin::symmetric(side, 8));
        let page_rect = egui::CentralPanel::default().frame(central).show(ui, |ui| {
            scrolled.auto_shrink(false).show(ui, |ui| {
                ui.set_max_width(ui.available_width() - 12.0); // the scroll bar lies over the rest
                // Each look has its own duration, curve and distance.
                let feel = motion::feel(&t);
                let shown = motion::appear_with(ui.ctx(), appearing, &feel);
                let below =
                    egui::emath::TSTransform::from_translation(egui::vec2(0.0, motion::slide(shown, feel.page)));
                ui.with_visual_transform(below, |ui| {
                    ui.multiply_opacity(shown);
                    content(ui);
                });
            });
        });
        // WinUI's content layer: a line along its top and its round corner.
        if nw > 0 {
            let window = ui.ctx().content_rect();
            let layer = egui::Rect::from_min_max(
                header.response.rect.min,
                egui::pos2(page_rect.response.rect.right(), window.bottom()),
            );
            let (line, round) =
                (egui::Stroke::new(1.0, t.stroke), egui::CornerRadius { nw, ..egui::CornerRadius::ZERO });
            let wider = egui::Rect::from_min_max(layer.min, layer.max + egui::vec2(f32::from(nw), f32::from(nw)));
            ui.painter().with_clip_rect(layer).rect_stroke(wider, round, line, egui::StrokeKind::Inside);
        }
        self.screens.after_home(ui.ctx());
        self.screens.after_accounts(&mut self.page);
        self.screens.after_scan(ui.ctx(), &mut self.page, &mut self.account);
        self.screens.after_apps(&mut self.page);
        self.screens.after_devices();
        self.screens.after_diagnostics();
        if std::mem::take(&mut self.screens.settings.stop_all.wanted) {
            // As from the menu of the tray icon.
            self.shell.events.send(Event::Command(Command::StopAllAndQuit));
        }
        let ctx = ui.ctx().clone();
        if std::mem::take(&mut self.screens.files.open_window) {
            self.open_send(&ctx);
        }
        if let Some(account) = self.screens.files.take_policy() {
            self.screens.accounts.admin.open_taildrive(&account);
            self.page = Page::Accounts;
            ctx.request_repaint();
        }
        self.send.tell(&ctx, &view, false);
        self.explanation(&ctx);
        if self.explain.is_none() {
            self.screens.settings.general.news_once(&ctx, &self.shell.i18n, &self.theme);
        }
        self.take_screenshot(&ctx);
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::i18n::I18n;

    /// Whether the navigation has it. There is no wildcard, so a new page must
    /// be decided here.
    fn in_navigation(page: Page) -> bool {
        match page {
            Page::Home
            | Page::Accounts
            | Page::Devices
            | Page::ExitNodes
            | Page::Files
            | Page::Serve
            | Page::Apps
            | Page::Admin
            | Page::Agents
            | Page::Logs
            | Page::Diagnostics
            | Page::Tun
            | Page::Settings => true,
            // Inside of the home page, and only for demos.
            Page::HomeEdit | Page::Parts | Page::TrayPopover => false,
        }
    }

    fn listed() -> Vec<NavPage> {
        SECTIONS.iter().flat_map(|(_, pages)| pages.iter().copied()).collect()
    }

    #[test]
    fn every_page_of_the_navigation_is_there_once_and_in_order() {
        let pages: Vec<Page> = listed().iter().map(|(page, ..)| *page).collect();
        let all = [
            Page::Home,
            Page::Accounts,
            Page::Devices,
            Page::ExitNodes,
            Page::Admin,
            Page::Files,
            Page::Serve,
            Page::Apps,
            Page::Agents,
            Page::Logs,
            Page::Diagnostics,
            Page::Tun,
            Page::Settings,
        ];
        assert_eq!(pages, all, "the order of the sidebar, and TUN where it is only sometimes");
        assert!(all.into_iter().all(in_navigation));
        // The icons differ, so the compact rail tells the pages apart.
        let mut icons: Vec<_> = listed().iter().map(|(_, icon, _)| *icon as u8).collect();
        icons.sort_unstable();
        icons.dedup();
        assert_eq!(icons.len(), pages.len());
        // Settings is last, in a section of its own, which is at the bottom.
        let last = SECTIONS.last().unwrap();
        assert!(last.0.is_none() && last.1.len() == 1 && last.1[0].0 == Page::Settings);
    }

    #[test]
    fn every_title_is_translated_in_every_language() {
        let titles =
            listed().into_iter().map(|(_, _, text)| text).chain(SECTIONS.iter().filter_map(|(title, _)| *title));
        for text in titles {
            for language in ["en", "ru", "ja", "ko", "zh-CN", "zh-TW"] {
                assert!(I18n::new(Some(language)).has(text), "{language}: {text}");
            }
        }
    }
}
