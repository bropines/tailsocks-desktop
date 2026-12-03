use std::cell::RefCell;
use std::collections::{HashMap, HashSet};

use eframe::egui::text_edit::TextEditState;
use eframe::egui::{
    Align, Button, Context, Id, Key, Label, Layout, OpenUrl, Popup, Rect, RichText, TextEdit, TextStyle, Ui, UiBuilder,
    Vec2, pos2, vec2,
};
use tailsocks_backend::{Account, Call, Link, Process};

use super::account_form::{Form, Jobs};
use super::{alerts, nodes, page, scan, tv};
use crate::design::layout::{self, GAP};
use crate::design::parts::{self, Dialog, Look};
use crate::design::{self, Icon, Tokens};
use crate::experimental::{self, Feature};
use crate::home::tiles::{Command, Home, SystemProxy};
use crate::links::Target;
use crate::ui::{Cx, Page};

/// The form of a new account is not wider than this, at the left.
const FORM: f32 = 720.0;
/// An account is at least this wide, and at most this many are side by side.
const CARD: f32 = 320.0;
const MOST_CARDS: usize = 3;

/// One account alone is not wider than this, so that its parts stay close.
const ONE_CARD: f32 = 680.0;
/// The column of tools beside the accounts, from [`layout::Class::Wide`] on.
const TOOLS: f32 = 300.0;
/// Below the accounts, each tool is at least this wide.
const TOOL: f32 = 240.0;
/// A card this wide has the addresses at the left and what copies them with
/// the password at the right.
const CARD_TWO: f32 = 560.0;

/// What the page offers besides the accounts.
#[derive(Clone, Copy, Debug, PartialEq)]
enum Tool {
    Admin,
    Scan,
    Tv,
}

/// The most that the accounts may take next to the tools: one account alone
/// stays [`ONE_CARD`] wide.
fn cards_most(count: usize) -> f32 {
    if count == 1 { ONE_CARD } else { f32::INFINITY }
}

/// How many columns of accounts there are in `width`.
fn card_columns(width: f32) -> usize {
    layout::columns(width, CARD, GAP, MOST_CARDS)
}

/// `count` cards next to each other in columns, dealt out one by one: the
/// first at the left, the second next to it, then the next row. A card may
/// open and be higher than the others without moving them.
fn flow(ui: &mut Ui, count: usize, mut draw: impl FnMut(&mut Ui, usize)) {
    let whole = ui.available_rect_before_wrap();
    let n = card_columns(whole.width()).min(count.max(1));
    if n == 1 {
        return (0..count).for_each(|index| draw(ui, index));
    }
    let width = layout::column_width(whole.width(), n, GAP);
    let mut bottom = whole.top();
    for column in 0..n {
        let left = whole.left() + column as f32 * (width + GAP);
        let rect = Rect::from_min_max(pos2(left, whole.top()), pos2(left + width, whole.bottom()));
        let builder = UiBuilder::new().id_salt(("accounts", column)).max_rect(rect);
        let mut inside = ui.new_child(builder.layout(Layout::top_down(Align::Min)));
        inside.spacing_mut().item_spacing.y = ui.spacing().item_spacing.y;
        (column..count).step_by(n).for_each(|index| draw(&mut inside, index));
        bottom = bottom.max(inside.min_rect().bottom());
    }
    ui.advance_cursor_after_rect(Rect::from_min_max(whole.min, pos2(whole.right(), bottom)));
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Action {
    Start,
    Stop,
    Connect,
    Disconnect,
    /// Has its own part of the card, not just a button next to the others.
    Login,
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Tone {
    Off,
    Busy,
    Good,
    NeedsUser,
    Bad,
}

#[derive(Debug, PartialEq)]
pub struct Status {
    pub text: &'static str,
    pub tone: Tone,
    pub actions: &'static [Action],
}

/// What an account is doing and what the user can do about it. `state` is
/// tailscaled's own (Go's `ipn.State`) and only counts while it runs.
pub fn status(process: Process, state: &str) -> Status {
    use Action::*;
    let (text, tone, actions): (_, _, &[Action]) = match (process, state) {
        (Process::Stopped, _) => ("accounts-state-stopped", Tone::Off, &[Start]),
        (Process::Starting, _) | (Process::Running, "") => ("accounts-state-starting", Tone::Busy, &[Stop]),
        (Process::Waiting, _) => ("accounts-state-waiting", Tone::Bad, &[Stop]),
        (Process::Failed, _) => ("accounts-state-failed", Tone::Bad, &[Start, Stop]),
        // Normally short. It stays when the control server refuses the old
        // key, and then only a new login helps.
        (_, "NoState") => ("accounts-state-no-state", Tone::Busy, &[Login, Stop]),
        (_, "NeedsLogin") => ("accounts-state-needs-login", Tone::NeedsUser, &[Login, Stop]),
        (_, "NeedsMachineAuth") => ("accounts-state-needs-approval", Tone::NeedsUser, &[Disconnect, Stop]),
        (_, "Stopped") => ("accounts-state-disconnected", Tone::Off, &[Connect, Stop]),
        (_, "Starting") => ("accounts-state-connecting", Tone::Busy, &[Disconnect, Stop]),
        (_, "Running") => ("accounts-state-connected", Tone::Good, &[Disconnect, Stop]),
        (_, "InUseOtherUser") => ("accounts-state-other-user", Tone::Bad, &[Stop]),
        _ => ("accounts-state-unknown", Tone::Bad, &[Stop]),
    };
    Status { text, tone, actions }
}

/// The call, and the texts of its button and of the hint.
pub fn button(action: Action, id: &str) -> (Call, &'static str, &'static str) {
    let id = id.to_owned();
    let set = |id, connected| Call::Set { id, connected: Some(connected), exit_node: None };
    match action {
        Action::Start => (Call::Start { id }, "accounts-start", "accounts-start-hint"),
        Action::Stop => (Call::Stop { id }, "accounts-stop", "accounts-stop-hint"),
        Action::Connect => (set(id, true), "accounts-connect", "accounts-connect-hint"),
        Action::Disconnect => (set(id, false), "accounts-disconnect", "accounts-disconnect-hint"),
        Action::Login => (Call::Login { id, auth_key: String::new() }, "accounts-login", "accounts-login-hint"),
    }
}

#[derive(Default)]
struct Login {
    auth_key: String,
    /// A login was sent. Its result comes as a change of the account.
    sent: bool,
    /// Something was filled into the field, so it has to be seen.
    open: bool,
    qr: super::qr::Qr,
}

fn key_field(id: &str) -> Id {
    Id::unique(("auth key", id))
}

/// Takes the key out of its field, also out of what Undo would bring back.
fn take_key(ctx: &Context, id: &str, login: &mut Login) -> String {
    if let Some(mut state) = TextEditState::load(ctx, key_field(id)) {
        state.clear_undoer();
        state.store(ctx, key_field(id));
    }
    std::mem::take(&mut login.auth_key).trim().to_owned()
}

#[derive(Default)]
pub struct Screen {
    /// `None` is closed.
    form: Option<Form>,
    /// By the account's ID, only while it can log in.
    logins: HashMap<String, Login>,
    /// The ID of the account that the user is asked about.
    removing: Option<String>,
    /// The ID of the account that may get a new link, and the link it has.
    new_link: Option<(String, String)>,
    /// The IDs of the accounts whose warnings are shown with all details, until
    /// the window is closed. Their line is always there.
    open: HashSet<String>,
    urls: super::protection::Urls,
    pub admin: super::admin::Console,
    scan: scan::Screen,
    tv: tv::Screen,
    /// Where one of our links leads that was in a QR code, after a click.
    pub leads: Option<Target>,
    /// What else a click on a QR code wants from another page. It is there
    /// only until the end of the frame.
    pub scanned: Option<scan::Wish>,
}

/// The line with the warnings of an account.
fn warnings_id(account: &str) -> Id {
    Id::unique(("account warnings", account))
}

/// The line that programs go past Tailscale.
fn direct_id(account: &str) -> Id {
    Id::unique(("account goes directly", account))
}

/// The button with the menu of an account.
fn more_id(account: &str) -> Id {
    Id::unique(("account menu", account))
}

impl Screen {
    /// Opens the form for a new account, or leaves the open one as it is.
    pub fn add(&mut self) {
        self.scan.close();
        self.tv.leave();
        self.form.get_or_insert_default();
    }

    /// Opens the page for QR codes, unless another page is open here: someone
    /// may be writing something there. Says whether it is open now.
    pub fn show_free_scan(&mut self) -> bool {
        let free = !self.admin.is_open() && !self.tv.is_open();
        if free {
            self.scan.open();
        }
        free
    }

    #[cfg(test)]
    pub fn shows_scan(&self) -> bool {
        self.scan.is_open()
    }

    /// Opens the admin console, or leaves the open one as it is.
    pub fn show_admin(&mut self) {
        if !self.admin.is_open() {
            self.admin.open();
        }
    }

    /// Opens the page for QR codes. The admin console is above it, and asks
    /// first if something is not saved there.
    pub fn show_scan(&mut self, ctx: &Context) {
        if self.admin.leave(ctx) {
            self.tv.leave();
            self.scan.open();
        }
    }

    /// Takes files that were dropped on the window, if a page that is for them
    /// is open here. Call it in each frame in which the accounts are shown.
    pub fn take_dropped(&mut self, ctx: &Context) -> bool {
        self.tv.take_dropped(ctx) || self.scan.take_dropped(ctx)
    }

    /// See [`super::admin::Console::watch`]. `shown` says whether the accounts
    /// are the page of the window.
    pub fn watch(&mut self, ctx: &Context, hidden: bool, shown: bool) {
        self.admin.watch(ctx, hidden);
        let seen = shown && !super::admin::is_unseen(hidden, ctx.input(|i| i.viewport().minimized));
        if !seen {
            self.scan.forget();
        }
        self.tv.watch(ctx, seen);
    }

    /// Does what a click on the page for QR codes wants, and closes that page.
    /// What is filled in is only sent by the button next to it.
    fn grant(&mut self, ui: &Ui, cx: &Cx, wish: scan::Wish) {
        let ctx = ui.ctx();
        self.scan.close();
        match wish {
            scan::Wish::Tv(code) => self.tv.open_with(ui, cx, code),
            scan::Wish::Key { account, key } => {
                let login = self.logins.entry(account.clone()).or_default();
                take_key(ctx, &account, login); // also from what Undo would bring back
                (login.auth_key, login.open) = (key, true);
            }
            scan::Wish::Server(url) => self.form.get_or_insert_default().use_server(url),
            scan::Wish::Lead(target) => self.leads = Some(target),
            other @ (scan::Wish::Tailcat(_) | scan::Wish::Pair { .. }) => self.scanned = Some(other),
        }
        ctx.request_repaint();
    }

    /// The title of the page with its button.
    pub fn header(&mut self, ui: &mut Ui, cx: &mut Cx) {
        if self.admin.is_open() {
            return self.admin.header(ui, cx);
        }
        if self.tv.is_open() {
            return self.tv.header(ui, cx);
        }
        if self.scan.is_open() {
            return self.scan.header(ui, cx);
        }
        let t = Tokens::new(cx.theme);
        let title = cx.t("app-accounts");
        parts::page_header(ui, &t, cx.i18n, &title, |ui| {
            let text = cx.t("accounts-add");
            if ui.add_enabled(self.form.is_none(), parts::button(&t, &text, false)).clicked() {
                self.add();
            }
            let about = [cx.t("accounts-buttons"), cx.t("accounts-several")].join("\n");
            parts::info(ui, &t, cx.i18n, &title, &about);
        });
    }

    /// Everything under the header. It is as high as it needs to be.
    pub fn ui(&mut self, ui: &mut Ui, cx: &mut Cx) {
        let jobs = Jobs::of(ui.ctx());
        let accounts = &cx.view.snapshot.accounts;
        if let Some(id) = jobs.take_added(accounts) {
            *cx.account = Some(id);
            self.form = None;
        }
        self.forget_logins(ui.ctx(), accounts);
        if self.admin.is_open() {
            return self.admin.ui(ui, cx);
        }
        if self.tv.is_open() {
            return self.tv.ui(ui, cx);
        }
        if self.scan.is_open() {
            if let Some(wish) = self.scan.ui(ui, cx) {
                self.grant(ui, cx, wish);
            }
            return;
        }
        let t = Tokens::new(cx.theme);
        layout::page(ui, |ui| {
            ui.spacing_mut().item_spacing.y = 12.0;
            jobs.show_left(ui, cx);
            if let Some(form) = &mut self.form {
                let cancelled = layout::measure(ui, FORM, |ui| {
                    parts::card(ui, &t, |ui| {
                        ui.spacing_mut().item_spacing.y = 6.0;
                        parts::title(ui, &t, &cx.t("accounts-new"));
                        form.ui(ui, cx, "accounts-cancel")
                    })
                });
                if cancelled {
                    self.form = None;
                }
            }
            let tools = self.tools(ui, cx);
            let wide = layout::Class::of_ui(ui) >= layout::Class::Wide;
            // Both sides need them, one after the other.
            let this = RefCell::new((&mut *self, &mut *cx));
            let cards = |ui: &mut Ui| {
                let (screen, cx) = &mut *this.borrow_mut();
                let view = cx.view;
                let accounts = &view.snapshot.accounts;
                // An account opens in its own card (the login, the warnings),
                // so the columns have each their own height.
                layout::measure(ui, cards_most(accounts.len()), |ui| {
                    flow(ui, accounts.len(), |ui, n| {
                        let account = &accounts[n];
                        let card = |ui: &mut Ui| screen.account(ui, &t, cx, &jobs, account);
                        ui.push_id(&account.id, |ui| parts::card(ui, &t, card));
                    });
                });
                if accounts.is_empty() && view.link != Link::Connected {
                    parts::empty_state(ui, &t, Icon::Unknown, &cx.t("devices-unknown"), "", None);
                }
            };
            let aside = |ui: &mut Ui| {
                let (screen, cx) = &mut *this.borrow_mut();
                let mut tool = |ui: &mut Ui, n: usize| screen.tool(ui, &t, cx, tools[n]);
                if wide {
                    ui.spacing_mut().item_spacing.y = GAP;
                    (0..tools.len()).for_each(|n| tool(ui, n));
                } else {
                    layout::tiles(ui, tools.len(), TOOL, tools.len(), tool);
                }
            };
            layout::beside(ui, cards_most(accounts.len()), TOOLS, cards, aside);
        });
        self.ask_remove(ui, &t, cx, &jobs);
        self.ask_new_link(ui, &t, cx, &jobs);
    }

    /// What is offered besides the accounts now.
    fn tools(&self, ui: &Ui, cx: &Cx) -> Vec<Tool> {
        let admin = experimental::shown(ui, cx, Feature::Admin, false);
        let all = [(Tool::Admin, admin), (Tool::Scan, true), (Tool::Tv, self.tv.is_offered(ui, cx))];
        all.into_iter().filter(|(_, shown)| *shown).map(|(tool, _)| tool).collect()
    }

    /// The row that opens a tool.
    fn tool(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, tool: Tool) {
        match tool {
            Tool::Admin => self.admin.entry(ui, t, cx),
            Tool::Scan => ui.push_id("scan", |ui| self.scan.entry(ui, t, cx)).inner,
            Tool::Tv => ui.push_id("tv", |ui| self.tv.entry(ui, t, cx)).inner,
        }
    }

    /// The whole page, as the window draws it.
    #[cfg(test)]
    fn page(&mut self, ui: &mut Ui, cx: &mut Cx) {
        self.header(ui, cx);
        eframe::egui::ScrollArea::vertical().auto_shrink(false).show(ui, |ui| self.ui(ui, cx));
    }

    fn forget_logins(&mut self, ctx: &Context, accounts: &[Account]) {
        self.logins.retain(|id, login| {
            let account = accounts.iter().find(|a| a.id == *id);
            let keep = account.is_some_and(|a| status(a.process, &a.state).actions.contains(&Action::Login));
            if !keep {
                take_key(ctx, id, login);
            }
            keep
        });
    }

    fn account(&mut self, ui: &mut Ui, t: &Tokens, cx: &mut Cx, jobs: &Jobs, account: &Account) {
        let job = jobs.get(&account.id);
        let actions = status(account.process, &account.state).actions;
        let connected = cx.view.link == Link::Connected;

        ui.spacing_mut().item_spacing.y = 8.0;
        self.head(ui, t, cx, jobs, account);
        // This is the answer to a click, so it is seen at once.
        if !job.error.is_empty() {
            let title = cx.t("accounts-failed");
            parts::notice(ui, t, design::Tone::Bad, &title, |ui| job.error.show(ui, cx));
        }
        if connected && account.process == Process::Running && account.state == "NeedsLogin" {
            goes_directly(ui, t, cx, jobs, account);
        }
        self.warnings(ui, t, cx, account);
        if actions.contains(&Action::Login) {
            let usable = connected && !job.running;
            ui.add_enabled_ui(usable, |ui| self.login(ui, t, cx, jobs, account));
        }
        let cx = &*cx;
        let addresses = |ui: &mut Ui| {
            for (name, addr) in [("accounts-socks", &account.socks_addr), ("accounts-http", &account.http_addr)] {
                ui.horizontal(|ui| {
                    // As wide for both, so the addresses are below each other.
                    let size = vec2(52.0, ui.spacing().interact_size.y);
                    ui.allocate_ui_with_layout(size, Layout::left_to_right(Align::Center), |ui| {
                        ui.set_min_width(size.x);
                        ui.add(Label::new(RichText::new(cx.t(name)).color(t.weak)).extend());
                    });
                    if name == "accounts-http" && addr.is_empty() {
                        // The HTTP proxy is off: SOCKS5 is the way.
                        ui.add(Label::new(RichText::new(cx.t("apps-http-off")).color(t.weak)).extend());
                        return;
                    }
                    ui.add(Label::new(RichText::new(addr).monospace()).extend());
                    copy_button(ui, cx, addr);
                });
            }
        };
        let urls = &mut self.urls;
        if account.options.proxy_auth {
            layout::two_from(ui, CARD_TWO, GAP, addresses, |ui| urls.ui(ui, cx, account));
        } else {
            addresses(ui);
            urls.ui(ui, cx, account);
        }
    }

    /// All warnings of the account: the worst one in a line, and how many more
    /// there are. A click opens and closes their details.
    fn warnings(&mut self, ui: &mut Ui, t: &Tokens, cx: &mut Cx, account: &Account) {
        let home = Home { view: cx.view, i18n: cx.i18n, system_proxy: &SystemProxy::Off };
        let Some(alert) = home.details(account) else { return };
        let (worst, more, open) = (alert.worst(), alerts::more(cx.i18n, &alert), self.open.contains(&account.id));
        let (line, texts) = ((warnings_id(&account.id), worst.tone, open), ["", &worst.title, &more]);
        let mut command = None;
        let clicked = alerts::line(ui, t, cx.i18n, line, texts, |ui| {
            command = alerts::warnings(ui, t, &alert.warnings);
            ui.ctx().request_repaint_after_secs(30.0); // they say for how long
        });
        if clicked && !self.open.remove(&account.id) {
            self.open.insert(account.id.clone());
        }
        if let Some(Command::Open { page, account }) = command {
            (*cx.account, *cx.page) = (account, page);
        }
    }

    /// The name and the state, and next to them the main button and the menu.
    fn head(&mut self, ui: &mut Ui, t: &Tokens, cx: &mut Cx, jobs: &Jobs, account: &Account) {
        let size = vec2(ui.available_width(), t.control.max(24.0));
        ui.allocate_ui_with_layout(size, Layout::right_to_left(Align::Center), |ui| {
            let running = jobs.get(&account.id).running;
            let usable = cx.view.link == Link::Connected && !running;
            self.more(ui, t, cx, jobs, account, usable);
            self.main_button(ui, t, cx, jobs, account, usable);
            if running {
                ui.spinner();
            }
            ui.with_layout(Layout::top_down(Align::LEFT), |ui| who(ui, t, cx, account));
        });
    }

    /// The button that fits the state. With a link for the login, that is to
    /// open it.
    fn main_button(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, jobs: &Jobs, account: &Account, usable: bool) {
        let Some((action, _)) = status(account.process, &account.state).actions.split_first() else { return };
        let (call, text, hint) = button(*action, &account.id);
        let opens = *action == Action::Login && !account.login_url.is_empty();
        let text = cx.t(if opens { "accounts-open-browser" } else { text });
        let primary = matches!(action, Action::Start | Action::Connect | Action::Login);
        let response = ui.add_enabled(usable, parts::button(t, &text, primary));
        match response.on_hover_text(cx.t(hint)).clicked() {
            true if opens => ui.ctx().open_url(OpenUrl::new_tab(&account.login_url)),
            true => {
                if *action == Action::Login {
                    self.logins.entry(account.id.clone()).or_default().sent = true;
                }
                jobs.send(cx.backend, ui.ctx(), account, call);
            }
            false => {}
        }
    }

    /// Everything but the main button.
    fn more(&mut self, ui: &mut Ui, t: &Tokens, cx: &mut Cx, jobs: &Jobs, account: &Account, usable: bool) {
        let (_, rect) = ui.allocate_space(Vec2::splat(t.control.max(24.0)));
        let name = cx.i18n.tf("accounts-more", &[("name", account.name.as_str().into())]);
        let more = parts::icon_button_at(ui, t, rect, more_id(&account.id), (Icon::More, &name), true);
        Popup::menu(&more).show(|ui| {
            for action in status(account.process, &account.state).actions.iter().skip(1) {
                let (call, text, _) = button(*action, &account.id);
                if ui.add_enabled(usable, Button::new(cx.t(text))).clicked() {
                    jobs.send(cx.backend, ui.ctx(), account, call);
                    ui.close();
                }
            }
            if cx.view.snapshot.accounts.len() > 1 {
                let chosen = cx.account.as_deref() == Some(&account.id);
                if ui.add_enabled(!chosen, Button::new(cx.t("accounts-choose"))).clicked() {
                    *cx.account = Some(account.id.clone());
                    ui.close();
                }
            }
            for (text, page) in [("accounts-choose-exit", Page::ExitNodes), ("accounts-settings", Page::Settings)] {
                if ui.button(cx.t(text)).clicked() {
                    (*cx.account, *cx.page) = (Some(account.id.clone()), page);
                    ui.close();
                }
            }
            ui.separator();
            if ui.button(cx.t("accounts-remove")).clicked() {
                self.removing = Some(account.id.clone());
                ui.close();
            }
        });
    }

    fn login(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx, jobs: &Jobs, account: &Account) {
        let login = self.logins.entry(account.id.clone()).or_default();
        let link = &account.login_url;
        if !link.is_empty() {
            ui.add(Label::new(RichText::new(link).monospace()).truncate());
            let buttons = |ui: &mut Ui| {
                copy_button(ui, cx, link);
                ui.add(parts::button(t, &cx.t("accounts-new-link"), false)).clicked()
            };
            if ui.horizontal_wrapped(buttons).inner {
                self.new_link = Some((account.id.clone(), link.clone()));
            }
        }
        let error = &jobs.get(&account.id).error;
        if login.sent && link.is_empty() && account.problem.is_empty() && error.is_empty() {
            parts::hint(ui, t, &cx.t("accounts-login-sent"));
        }
        if !link.is_empty() {
            parts::expander(ui, t, &cx.t("setup-qr"), None, |ui| login.qr.ui(ui, cx, link));
        }
        let open = std::mem::take(&mut login.open).then_some(true);
        parts::expander(ui, t, &cx.t("accounts-with-key"), open, |ui| {
            parts::hint(ui, t, &cx.t("accounts-key-hint"));
            ui.horizontal_wrapped(|ui| {
                let field = TextEdit::singleline(&mut login.auth_key).id(key_field(&account.id)).password(true);
                let field = ui.add(field.desired_width(240.0));
                let entered = field.lost_focus() && ui.input(|i| i.key_pressed(Key::Enter));
                let complete = !login.auth_key.trim().is_empty();
                let send = ui.add_enabled_ui(complete, |ui| ui.button(cx.t("accounts-login"))).inner;
                if complete && (send.clicked() || entered) {
                    login.sent = true;
                    let auth_key = take_key(ui.ctx(), &account.id, login);
                    jobs.send(cx.backend, ui.ctx(), account, Call::Login { id: account.id.clone(), auth_key });
                }
            });
        });
    }

    fn ask_remove(&mut self, ui: &Ui, t: &Tokens, cx: &Cx, jobs: &Jobs) {
        let Some(id) = &self.removing else { return };
        let Some(account) = cx.view.snapshot.accounts.iter().find(|a| a.id == *id) else {
            self.removing = None;
            return;
        };
        let job = jobs.get(id);
        let usable = cx.view.link == Link::Connected && !job.running;
        let stopped = account.process == Process::Stopped;
        let title = cx.i18n.tf("accounts-remove-title", &[("name", account.name.as_str().into())]);
        let (stop, text, _) = button(Action::Stop, id);
        let (stop_text, remove, cancel) = (cx.t(text), cx.t("accounts-remove-now"), cx.t("accounts-cancel"));
        let mut all = vec![(&*remove, Look::Danger, usable && stopped), (&*cancel, Look::Plain, true)];
        if !stopped {
            all.insert(0, (&*stop_text, Look::Primary, usable));
        }
        let content = |ui: &mut Ui| {
            ui.label(cx.t("accounts-remove-keys"));
            ui.label(cx.t("accounts-remove-device"));
            status_line(ui, t, cx, account);
            if !stopped {
                ui.label(cx.t("accounts-remove-stop-first"));
            }
            job.error.show(ui, cx);
            if job.running {
                page::working(ui, cx);
            }
        };
        let dialog = Dialog::new(ui.ctx(), "remove account", &title, 420.0);
        let (clicked, left) = dialog.show(ui.ctx(), t, content, |ui, opened| parts::choices(ui, t, &all, opened));
        let mut close = left;
        match clicked.map(|n| all[n].1) {
            Some(Look::Primary) => jobs.send(cx.backend, ui.ctx(), account, stop),
            Some(Look::Danger) => {
                jobs.send(cx.backend, ui.ctx(), account, Call::Remove { id: id.clone() });
                close = true; // the card shows how it goes on
            }
            Some(Look::Plain) => close = true,
            None => {}
        }
        if close {
            self.removing = None;
        }
    }
}

impl Screen {
    /// A new link breaks the login under way. The question is only about the
    /// link it was asked for: it closes if that one is used up or replaced.
    fn ask_new_link(&mut self, ui: &Ui, t: &Tokens, cx: &Cx, jobs: &Jobs) {
        let Some((id, link)) = &self.new_link else { return };
        let waits = |a: &&Account| {
            let login = status(a.process, &a.state).actions.contains(&Action::Login);
            a.id == *id && a.login_url == *link && login
        };
        let Some(account) = cx.view.snapshot.accounts.iter().find(waits) else {
            self.new_link = None;
            return;
        };
        let usable = cx.view.link == Link::Connected && !jobs.get(id).running;
        let title = cx.i18n.tf("accounts-new-link-title", &[("name", account.name.as_str().into())]);
        let (get, cancel) = (cx.t("accounts-new-link"), cx.t("accounts-cancel"));
        let all = [(&*get, Look::Danger, usable), (&*cancel, Look::Plain, true)];
        let content = |ui: &mut Ui| drop(ui.label(cx.t("accounts-new-link-text")));
        let dialog = Dialog::new(ui.ctx(), "new login link", &title, 420.0);
        let (clicked, left) = dialog.show(ui.ctx(), t, content, |ui, opened| parts::choices(ui, t, &all, opened));
        if clicked == Some(0) {
            self.logins.entry(id.clone()).or_default().sent = true;
            jobs.send(cx.backend, ui.ctx(), account, button(Action::Login, id).0);
        }
        if left || clicked.is_some() {
            self.new_link = None;
        }
    }
}

/// Nothing protects the programs before the login. The line is always there,
/// and its details have the button that prevents it.
fn goes_directly(ui: &mut Ui, t: &Tokens, cx: &Cx, jobs: &Jobs, account: &Account) {
    let id = direct_id(&account.id);
    let open = ui.data(|data| data.get_temp::<bool>(id)).unwrap_or_default();
    let (title, mut stop) = (cx.t("accounts-direct"), false);
    let clicked = alerts::line(ui, t, cx.i18n, (id, design::Tone::Warn, open), ["", &title, ""], |ui| {
        ui.add(Label::new(cx.t("accounts-login-direct")).wrap());
        let can = !jobs.get(&account.id).running;
        stop = ui.add_enabled(can, parts::button(t, &cx.t("accounts-stop"), false)).clicked();
    });
    if clicked {
        ui.data_mut(|data| data.insert_temp(id, !open));
    }
    if stop {
        jobs.send(cx.backend, ui.ctx(), account, button(Action::Stop, &account.id).0);
    }
}

fn who(ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
    ui.spacing_mut().item_spacing.y = 2.0;
    let name = RichText::new(&account.name).text_style(TextStyle::Heading).color(t.text);
    ui.add(Label::new(name).truncate());
    status_line(ui, t, cx, account);
    let server = Some(&account.control_url).filter(|url| !url.is_empty());
    let server = server.cloned().unwrap_or_else(|| cx.t("setup-server-tailscale"));
    let whose = nodes::join(&[account.user.clone(), server]);
    ui.add(Label::new(RichText::new(whose).small().color(t.weak)).truncate());
    if cx.view.snapshot.accounts.len() > 1 && cx.account.as_deref() == Some(&account.id) {
        parts::hint(ui, t, &cx.t("accounts-chosen"));
    }
}

/// The same as on the home page. Without the layer it is unknown, with what it
/// was.
fn status_line(ui: &mut Ui, t: &Tokens, cx: &Cx, account: &Account) {
    let home = Home { view: cx.view, i18n: cx.i18n, system_proxy: &SystemProxy::Off };
    let (tone, text) = home.state(account);
    parts::status(ui, t, tone, &text);
    if !home.is_current() {
        parts::hint(ui, t, &home.who(account));
    }
}

/// Says for a moment that it has copied.
fn copy_button(ui: &mut Ui, cx: &Cx, text: &str) {
    const SHOWN: f64 = 2.0;
    let id = Id::unique(("copied", text));
    let now = ui.input(|i| i.time);
    let copied = ui.data(|d| d.get_temp::<f64>(id)).is_some_and(|at| now < at + SHOWN);
    if ui.button(cx.t(if copied { "accounts-copied" } else { "accounts-copy" })).clicked() {
        ui.ctx().copy_text(text.to_owned());
        ui.data_mut(|d| d.insert_temp(id, now));
        ui.ctx().request_repaint_after_secs(SHOWN as f32);
    }
}

#[cfg(test)]
mod tests {
    use std::sync::{Arc, Mutex};

    use eframe::egui::{Event, FullOutput, Modifiers, OutputCommand, PointerButton, Pos2, RawInput, Rect, Shape, vec2};
    use pinus_egui_kit::theme::Preset;
    use tailsocks_backend::{Backend, Error, Fake, Snapshot, View};

    use super::*;
    use crate::i18n::I18n;

    #[test]
    fn every_process_state() {
        use Action::*;
        // An old state of tailscaled must not matter while it does not run.
        for old in ["", "Running", "NeedsLogin"] {
            for (process, text, actions) in [
                (Process::Stopped, "accounts-state-stopped", &[Start][..]),
                (Process::Starting, "accounts-state-starting", &[Stop]),
                (Process::Waiting, "accounts-state-waiting", &[Stop]),
                (Process::Failed, "accounts-state-failed", &[Start, Stop]),
            ] {
                let s = status(process, old);
                assert_eq!((s.text, s.actions), (text, actions), "{process:?} {old:?}");
            }
        }
    }

    #[test]
    fn every_state_of_a_running_tailscaled() {
        use Action::*;
        for (state, text, tone, actions) in [
            ("", "accounts-state-starting", Tone::Busy, &[Stop][..]),
            ("NoState", "accounts-state-no-state", Tone::Busy, &[Login, Stop]),
            ("NeedsLogin", "accounts-state-needs-login", Tone::NeedsUser, &[Login, Stop]),
            ("NeedsMachineAuth", "accounts-state-needs-approval", Tone::NeedsUser, &[Disconnect, Stop]),
            ("Stopped", "accounts-state-disconnected", Tone::Off, &[Connect, Stop]),
            ("Starting", "accounts-state-connecting", Tone::Busy, &[Disconnect, Stop]),
            ("Running", "accounts-state-connected", Tone::Good, &[Disconnect, Stop]),
            ("InUseOtherUser", "accounts-state-other-user", Tone::Bad, &[Stop]),
            ("Something new", "accounts-state-unknown", Tone::Bad, &[Stop]),
        ] {
            assert_eq!(status(Process::Running, state), Status { text, tone, actions }, "{state:?}");
        }
    }

    #[test]
    fn buttons_send_their_calls() {
        let call = |action| button(action, "a1").0;
        assert!(matches!(call(Action::Start), Call::Start { id } if id == "a1"));
        assert!(matches!(call(Action::Stop), Call::Stop { id } if id == "a1"));
        assert!(matches!(call(Action::Login), Call::Login { id, auth_key } if id == "a1" && auth_key.is_empty()));
        for (action, on) in [(Action::Connect, true), (Action::Disconnect, false)] {
            assert!(matches!(call(action), Call::Set { id, connected: Some(c), exit_node: None }
                if id == "a1" && c == on));
        }
    }

    /// The accounts page without a window.
    struct Window {
        ctx: Context,
        fake: Arc<Fake>,
        screen: Screen,
        account: Option<String>,
    }

    impl Window {
        fn new(link: Link, accounts: Vec<Account>) -> Window {
            let view = View { link, snapshot: Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() }) };
            let fake = Arc::new(Fake { view: Mutex::new(view), ..Fake::default() });
            let ctx = Context::default();
            crate::experimental::show_all(&ctx);
            ctx.all_styles_mut(|s| s.animation_time = 0.0);
            Window { ctx, fake, screen: Screen::default(), account: None }
        }

        fn frame(&mut self, events: Vec<Event>) -> FullOutput {
            let backend: Arc<dyn Backend> = self.fake.clone();
            let (view, i18n, theme) = (backend.view(), I18n::new(Some("en")), Preset::Fluent.theme(true));
            let screen_rect = Some(Rect::from_min_size(Pos2::ZERO, vec2(700.0, 900.0)));
            let input = RawInput { screen_rect, events, ..RawInput::default() };
            let mut output = self.ctx.run_ui(input, |ui| {
                let mut page = Page::Accounts;
                let mut cx = Cx {
                    backend: &backend,
                    view: &view,
                    i18n: &i18n,
                    theme: &theme,
                    account: &mut self.account,
                    page: &mut page,
                };
                self.screen.page(ui, &mut cx);
            });
            output.textures_delta.clear(); // egui wants to know that nobody draws them
            output
        }

        /// Where each text is, from the top.
        fn texts(&mut self) -> Vec<(String, Pos2)> {
            fn add(shape: &Shape, out: &mut Vec<(String, Pos2)>) {
                match shape {
                    Shape::Text(t) => out.push((t.galley.text().to_owned(), t.visual_bounding_rect().center())),
                    Shape::Vec(all) => all.iter().for_each(|s| add(s, out)),
                    _ => {}
                }
            }
            self.frame(vec![]); // a new part is measured in its first frame
            let mut out = Vec::new();
            self.frame(vec![]).shapes.iter().for_each(|s| add(&s.shape, &mut out));
            out
        }

        fn shows(&mut self, text: &str) -> bool {
            self.texts().iter().any(|(t, _)| t == text)
        }

        fn click_at(&mut self, pos: Pos2) -> FullOutput {
            let button = |pressed| Event::PointerButton {
                pos,
                button: PointerButton::Primary,
                pressed,
                modifiers: Modifiers::NONE,
            };
            self.frame(vec![Event::PointerMoved(pos)]);
            self.frame(vec![button(true)]);
            self.frame(vec![button(false)])
        }

        /// Clicks the last such text: a dialog is drawn after the page.
        fn click(&mut self, text: &str) -> FullOutput {
            let texts = self.texts();
            let found = texts.iter().rfind(|(t, _)| t == text);
            let pos = found.unwrap_or_else(|| panic!("no {text:?} in {texts:?}")).1;
            self.click_at(pos)
        }

        /// Clicks this in the menu of an account.
        fn menu(&mut self, account: &str, text: &str) {
            self.texts();
            let more = self.ctx.read_response(more_id(account)).expect("the button of the menu");
            self.click_at(more.rect.center());
            self.click(text);
        }

        fn change(&mut self, change: impl FnOnce(&mut Account)) {
            let mut view = self.fake.view.lock().unwrap();
            change(&mut Arc::make_mut(&mut view.snapshot).accounts[0]);
        }

        fn calls(&self) -> usize {
            self.fake.calls.lock().unwrap().len()
        }
    }

    fn account(process: Process, state: &str) -> Account {
        Account { id: "a1".into(), name: "Home".into(), process, state: state.into(), ..Account::default() }
    }

    fn opened(output: &FullOutput) -> Option<&str> {
        output.platform_output.commands.iter().find_map(|c| match c {
            OutputCommand::OpenUrl(open) => Some(open.url.as_str()),
            _ => None,
        })
    }

    #[test]
    fn the_browser_opens_only_after_a_click() {
        let mut w = Window::new(Link::Connected, vec![account(Process::Running, "NeedsLogin")]);
        w.click("Log in");
        assert!(matches!(&w.fake.calls.lock().unwrap()[..], [Call::Login { id, auth_key }]
            if id == "a1" && auth_key.is_empty()));
        assert!(w.shows("Waiting for the control server…"));

        w.change(|a| a.login_url = "http://headscale.lan/register/1".into());
        assert_eq!(opened(&w.frame(vec![])), None);
        assert!(w.shows("http://headscale.lan/register/1") && !w.shows("Waiting for the control server…"));
        assert_eq!(opened(&w.click("Open in browser")), Some("http://headscale.lan/register/1"));
        assert_eq!(w.calls(), 1);
    }

    #[test]
    fn a_new_link_needs_a_yes_and_only_while_the_old_one_waits() {
        const TITLE: &str = "Get a new link for “Home”?";
        let mut waiting = account(Process::Running, "NeedsLogin");
        waiting.login_url = "http://headscale.lan/register/1".into();
        let mut w = Window::new(Link::Connected, vec![waiting.clone()]);
        w.click("Get a new link");
        assert!(w.shows(TITLE) && w.calls() == 0);
        w.click("Cancel");
        assert!(!w.shows(TITLE) && w.calls() == 0);

        // The login is done, or the link is another one: nothing to ask about.
        let done = account(Process::Running, "Running");
        let used = Account { login_url: waiting.login_url.clone(), ..done.clone() };
        let other = Account { login_url: "http://headscale.lan/register/2".into(), ..waiting.clone() };
        let none = account(Process::Running, "NeedsLogin");
        for now in [done, used, other, none] {
            w.change(|a| *a = waiting.clone());
            w.click("Get a new link");
            assert!(w.shows(TITLE));
            w.change(|a| *a = now.clone());
            assert!(!w.shows(TITLE), "{now:?}");
            w.change(|a| *a = waiting.clone());
            assert!(!w.shows(TITLE), "it came back after {now:?}");
        }
        assert_eq!(w.calls(), 0);

        w.click("Get a new link");
        w.click("Get a new link");
        assert!(matches!(&w.fake.calls.lock().unwrap()[..], [Call::Login { id, auth_key }]
            if id == "a1" && auth_key.is_empty()));
        assert!(!w.shows(TITLE));
    }

    /// Only a link gets a QR code, never a key, and only after a click.
    #[test]
    fn only_a_link_gets_a_qr_code() {
        const TITLE: &str = "QR code for another device";
        let has_code = |w: &mut Window| {
            w.frame(vec![]);
            w.frame(vec![]).shapes.iter().any(|s| matches!(s.shape, Shape::Mesh(_)))
        };
        let mut w = Window::new(Link::Connected, vec![account(Process::Running, "NeedsLogin")]);
        w.click("Log in with an auth key");
        w.texts();
        let field = w.ctx.read_response(key_field("a1")).expect("the field");
        w.click_at(field.rect.center());
        w.frame(vec![Event::Paste("tskey-auth-secret".into())]);
        assert!(!w.shows(TITLE) && !has_code(&mut w));

        w.change(|a| a.login_url = "https://login.example.com/a/1".into());
        assert!(w.shows(TITLE) && !has_code(&mut w));
        w.click(TITLE);
        assert!(has_code(&mut w));

        w.change(|a| a.login_url = format!("https://login.example.com/{}", "a".repeat(200)));
        assert!(!has_code(&mut w) && w.shows("This link is too long for a QR code here. Copy it instead."));
        assert_eq!(w.calls(), 0);
    }

    #[test]
    fn a_key_is_sent_once_and_forgotten() {
        let mut w = Window::new(Link::Connected, vec![account(Process::Running, "NeedsLogin")]);
        let refused = Error { reason_code: String::new(), code: "failed".into(), message: "it is refused".into() };
        w.fake.answers.lock().unwrap().push(Err(refused));
        w.click("Log in with an auth key");
        let click_field = |w: &mut Window| {
            w.texts();
            let field = w.ctx.read_response(key_field("a1")).expect("the field");
            w.click_at(field.rect.center());
        };
        click_field(&mut w);
        w.frame(vec![Event::Paste("tskey-auth-secret".into())]);
        assert_eq!(w.screen.logins["a1"].auth_key, "tskey-auth-secret");
        (0..120).for_each(|_| drop(w.frame(vec![]))); // so long that Undo remembers it
        assert!(w.texts().iter().all(|(t, _)| !t.contains("secret")));
        w.click("Log in");
        assert!(matches!(&w.fake.calls.lock().unwrap()[..], [Call::Login { auth_key, .. }]
            if auth_key == "tskey-auth-secret"));
        assert!(w.screen.logins["a1"].auth_key.is_empty());
        assert!(w.shows("it is refused") && !w.shows("Waiting for the control server…"));
        // Undo must not bring it back.
        click_field(&mut w);
        let modifiers = Modifiers::COMMAND;
        let undo = Event::Key { key: Key::Z, physical_key: None, pressed: true, repeat: false, modifiers };
        w.frame(vec![undo]);
        assert!(w.screen.logins["a1"].auth_key.is_empty());

        // A key that was not sent is forgotten when it is not needed any more.
        w.frame(vec![Event::Paste("tskey-auth-other".into())]);
        assert!(!w.screen.logins["a1"].auth_key.is_empty());
        w.change(|a| a.state = "Running".into());
        w.frame(vec![]);
        assert!(w.screen.logins.is_empty());
        assert_eq!(w.calls(), 1);
    }

    /// What was in a QR code is filled in after a click, and sent only by the
    /// button that always sends it.
    #[test]
    fn a_code_fills_in_and_sends_nothing() {
        const KEY: &str = "tskey-auth-kTEST-secret";
        let mut w = Window::new(Link::Connected, vec![account(Process::Running, "NeedsLogin")]);
        assert!(w.shows("Read a QR code") && !w.screen.take_dropped(&w.ctx));
        w.screen.logins.entry("a1".into()).or_default().auth_key = "another".into();
        w.screen.scan = scan::with_text(KEY);
        w.click("Fill in");
        assert!(!w.screen.scan.is_open() && w.screen.logins["a1"].auth_key == KEY);
        assert!(w.texts().iter().all(|(t, _)| !t.contains("secret") && !t.contains("tskey")));
        assert!(w.ctx.read_response(key_field("a1")).is_some(), "the field can be seen");
        assert_eq!(w.calls(), 0);

        w.screen.scan = scan::with_text("https://hs.example");
        w.click("Add account…");
        assert!(w.shows("https://hs.example") && w.shows("Add and start"), "{:?}", w.texts());
        w.screen.scan = scan::with_text("tailsocks://peers");
        w.click("Open");
        assert!(w.screen.leads == Some(Target::Page(Page::Devices)) && !w.screen.scan.is_open());
        assert_eq!(w.calls(), 0);

        w.screen.scan = scan::with_text("the text");
        assert!(w.shows("the text"));
        w.screen.watch(&w.ctx.clone(), true, true);
        assert!(!w.shows("the text") && w.screen.scan.is_open(), "nobody sees it");
        w.screen.scan = scan::with_text("the text");
        w.screen.watch(&w.ctx.clone(), false, true);
        assert!(w.shows("the text"), "CONTROL: somebody sees it");
        w.screen.watch(&w.ctx.clone(), false, false);
        assert!(!w.shows("the text"), "another page is shown");
        w.screen.add();
        assert!(w.shows("Add and start"), "{:?}", w.texts());
    }

    #[test]
    fn removes_only_a_stopped_account_and_after_a_question() {
        let mut w = Window::new(Link::Connected, vec![account(Process::Running, "Running")]);
        w.menu("a1", "Remove…");
        w.click("Remove");
        assert_eq!(w.calls(), 0);
        w.click("Stop");
        assert!(matches!(&w.fake.calls.lock().unwrap()[..], [Call::Stop { id }] if id == "a1"));

        w.change(|a| *a = account(Process::Stopped, ""));
        assert!(w.shows("Remove “Home”?"));
        w.click("Cancel");
        assert!(!w.shows("Remove “Home”?"));
        assert_eq!(w.calls(), 1);

        w.menu("a1", "Remove…");
        w.click("Remove");
        assert!(matches!(&w.fake.calls.lock().unwrap()[1..], [Call::Remove { id }] if id == "a1"));
        assert!(!w.shows("Remove “Home”?"));
    }

    #[test]
    fn without_the_layer_nothing_is_certain() {
        let mut w = Window::new(Link::Failed("gone".into()), vec![account(Process::Running, "Running")]);
        assert!(w.shows("Unknown") && w.shows("Last known state: Connected") && !w.shows("Connected"));
        w.click("Disconnect");
        w.menu("a1", "Stop");
        assert_eq!(w.calls(), 0);
    }

    /// Each state has one main button. The other actions are in the menu, and
    /// do the same as before.
    #[test]
    fn there_is_one_main_button_and_the_rest_is_in_the_menu() {
        for (process, state, main, other) in [
            (Process::Stopped, "", "Start", None),
            (Process::Waiting, "", "Stop", None),
            (Process::Failed, "", "Start", Some("Stop")),
            (Process::Running, "NoState", "Log in", Some("Stop")),
            (Process::Running, "NeedsLogin", "Log in", Some("Stop")),
            (Process::Running, "Stopped", "Connect", Some("Stop")),
            (Process::Running, "Running", "Disconnect", Some("Stop")),
        ] {
            let mut w = Window::new(Link::Connected, vec![account(process, state)]);
            let all = ["Start", "Stop", "Connect", "Disconnect", "Log in"];
            let shown: Vec<_> = all.into_iter().filter(|text| w.shows(text)).collect();
            assert_eq!(shown, [main], "{process:?} {state:?}");
            if let Some(other) = other {
                w.menu("a1", other);
                let calls = w.fake.calls.lock().unwrap();
                assert!(matches!(&calls[..], [Call::Stop { id }] if id == "a1"), "{process:?} {state:?}");
            }
        }
    }

    /// With very long names and reasons, and with a link and a warning.
    #[test]
    fn everything_fits_and_has_no_long_texts() {
        let long = Account {
            name: "a-very-long-name-".repeat(8),
            user: "somebody@example.com".repeat(6),
            control_url: "https://headscale.example/".repeat(5),
            socks_addr: "127.0.0.1:65535".into(),
            http_addr: "127.0.0.1:65534".into(),
            ..account(Process::Running, "NeedsLogin")
        };
        let link = Account { login_url: "https://login.example.com/a/".repeat(8), ..long.clone() };
        let failed = Account { problem: "a long reason ".repeat(12), ..account(Process::Failed, "") };
        for (n, a) in [long, link, failed].into_iter().enumerate() {
            let second = Account { id: "a2".into(), ..account(Process::Running, "Running") };
            for (at, mut window) in nodes::testing::Window::all(&[a.clone(), second]) {
                let mut screen = Screen::default();
                let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
                let main = ["accounts-login", "accounts-open-browser", "accounts-start"][n];
                for text in [main, "accounts-disconnect", "accounts-copy"].map(|id| window.i18n.t(id)) {
                    assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
                }
                assert_eq!(seen.contains(&window.i18n.t("accounts-direct")), n < 2, "{at}");
            }
        }
        for (at, mut window) in nodes::testing::Window::all(&[]) {
            let mut screen = Screen::default();
            screen.add();
            let seen = window.walk(&at, &mut |ui, cx| screen.ui(ui, cx));
            for text in ["accounts-name", "accounts-add-start", "accounts-more-options"].map(|id| window.i18n.t(id)) {
                assert!(seen.contains(&text), "{at}: no {text:?} in {seen:?}");
            }
        }
    }

    /// A logout deletes the key. One that was cut short is finished by the
    /// next "Connect", which refuses then. After both only a login helps.
    #[test]
    fn after_a_logout_there_is_only_the_login() {
        const DIRECT: &str = "Until you log in, programs connect directly";
        const ALL: &str = "You are not logged in. Until you are, programs that use this account's proxy connect \
                           directly, without Tailscale. To prevent this, stop the account.";
        let mut w = Window::new(Link::Connected, vec![account(Process::Running, "Stopped")]);
        let refused = Error {
            reason_code: String::new(),
            code: "wrong_state".into(),
            message: "it was logged out; log in again".into(),
        };
        w.fake.answers.lock().unwrap().push(Err(refused));
        w.click("Connect");
        assert!(w.shows("it was logged out; log in again") && !w.shows(DIRECT));
        w.change(|a| a.state = "NeedsLogin".into());
        assert!(w.shows(DIRECT) && w.shows("Log in") && !w.shows("Connect"));
        assert!(w.shows("it was logged out; log in again"), "the reason stays");
        // A click on the line shows all of it, with the button that helps.
        assert!(!w.shows(ALL) && !w.shows("Stop"));
        let line = w.ctx.read_response(direct_id("a1")).expect("its line").rect.center();
        w.click_at(line);
        assert!(w.shows(DIRECT) && w.shows(ALL) && w.shows("Stop"));
        w.click("Log in");
        assert!(matches!(&w.fake.calls.lock().unwrap()[..], [Call::Set { .. }, Call::Login { .. }]));
        assert!(!w.shows("it was logged out; log in again"));
        // Whether this is still so is not known.
        w.fake.view.lock().unwrap().link = Link::Connecting;
        assert!(!w.shows(DIRECT));
    }

    /// Always as one line, with the reason and what to do after a click.
    #[test]
    fn says_why_the_layer_has_stopped_the_account() {
        use tailsocks_backend::protocol::ReachStopped;

        let says = |w: &mut Window, text: &str| w.texts().iter().any(|(shown, _)| shown.contains(text));
        let mut w = Window::new(Link::Connected, vec![account(Process::Stopped, "")]);
        assert!(!says(&mut w, "stopped this account"), "nothing was stopped");
        let reason = "the disk is full".to_owned();
        w.change(|a| a.reach_stopped = Some(ReachStopped { reason, ..ReachStopped::default() }));
        assert!(says(&mut w, "stopped this account") && !says(&mut w, "the disk is full"));
        w.texts();
        let line = w.ctx.read_response(warnings_id("a1")).expect("its line").rect.center();
        w.click_at(line);
        assert!(says(&mut w, "stopped this account") && says(&mut w, "the disk is full"));
        assert!(!says(&mut w, "could not be saved"));
        let stopped =
            ReachStopped { reason: "the disk is full".into(), not_saved: "no space".into(), ..ReachStopped::default() };
        w.change(|a| a.reach_stopped = Some(stopped));
        assert!(says(&mut w, "could not be saved") && says(&mut w, "no space"));
        w.click_at(line);
        assert!(says(&mut w, "stopped this account") && !says(&mut w, "no space"), "only the details close");
    }

    #[test]
    fn the_kill_switch_keeps_its_line_its_advice_and_its_button() {
        use tailsocks_backend::protocol::{KillSwitch, Options, Prefs};

        let mut a = account(Process::Running, "Running");
        a.prefs = Some(Prefs::default());
        a.options = Options { kill_switch: true, ..Options::default() };
        a.kill_switch = Some(KillSwitch { blocking: true, ..KillSwitch::default() });
        a.exit_node = "gone".into();
        let says = |w: &mut Window, text: &str| w.texts().iter().any(|(shown, _)| shown.contains(text));
        let mut w = Window::new(Link::Connected, vec![a]);
        assert!(says(&mut w, "There is no route through gone") && !says(&mut w, "wait a little"));
        let line = w.ctx.read_response(warnings_id("a1")).expect("its line").rect.center();
        w.click_at(line);
        for text in ["There is no route through gone", "wait a little", "Choose an exit node"] {
            assert!(says(&mut w, text), "{text}: {:?}", w.texts());
        }
    }

    #[test]
    fn the_menu_chooses_the_account_for_the_other_pages() {
        let second = Account { id: "a2".into(), name: "Work".into(), ..account(Process::Running, "Running") };
        let mut w = Window::new(Link::Connected, vec![account(Process::Running, "Running"), second]);
        w.account = Some("a1".into());
        let chosen = |w: &mut Window| w.texts().iter().filter(|(t, _)| t == "Shown on the other pages").count();
        assert_eq!(chosen(&mut w), 1);
        w.menu("a2", "Show on the other pages");
        let chosen = chosen(&mut w);
        assert_eq!((w.account.as_deref(), chosen, w.calls()), (Some("a2"), 1, 0));
    }

    #[test]
    fn adds_starts_and_chooses_an_account() {
        let mut w = Window::new(Link::Connected, vec![account(Process::Running, "Running")]);
        w.account = Some("a1".into());
        let new = Account { id: "a2".into(), ..account(Process::Stopped, "") };
        w.fake.answers.lock().unwrap().push(Ok(serde_json::to_value(&new).unwrap()));
        w.click("Add account");
        w.click("Add and start"); // it has no name yet
        assert_eq!(w.calls(), 0);
        w.screen.form = Some(Form::named("Work".into()));
        w.click("Add and start"); // no control server is chosen yet
        assert_eq!(w.calls(), 0);
        // In the form, which is above the cards: they name the server too.
        let server = w.texts().iter().find(|(text, _)| text == "Tailscale").unwrap().1;
        w.click_at(server);
        w.click("Add and start");
        w.click("Add and start"); // not twice
        assert!(matches!(&w.fake.calls.lock().unwrap()[..], [Call::Add { name, .. }, Call::Start { id }]
            if name == "Work" && id == "a2"));
        assert_eq!(w.account.as_deref(), Some("a1"));

        Arc::make_mut(&mut w.fake.view.lock().unwrap().snapshot).accounts.push(new);
        w.frame(vec![]);
        assert_eq!(w.account.as_deref(), Some("a2"));
        assert!(w.screen.form.is_none());
    }

    #[test]
    fn the_columns_of_accounts_follow_the_width() {
        for (width, expected) in [(300.0, 1), (560.0, 1), (700.0, 2), (1000.0, 3), (1440.0, 3), (3000.0, 3)] {
            assert_eq!(card_columns(width), expected, "{width}");
        }
    }

    /// Wide: next to each other, in reading order, whole and inside of the
    /// window. Narrow: below each other.
    #[test]
    fn accounts_are_side_by_side_in_a_wide_window_and_below_each_other_in_a_narrow_one() {
        let names = ["Alpha", "Bravo", "Charlie", "Delta"];
        let all: Vec<_> = names
            .iter()
            .enumerate()
            .map(|(n, name)| Account {
                id: format!("a{n}"),
                name: (*name).into(),
                ..account(Process::Running, "Running")
            })
            .collect();
        // From a wide page on, the tools are a column of their own beside them.
        for (width, columns) in [(1500.0, 3), (1200.0, 2), (700.0, 2), (560.0, 1)] {
            let mut window = nodes::testing::Window::new(all.clone());
            window.size = vec2(width, 900.0);
            let mut screen = Screen::default();
            let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
            window.settle(&mut draw);
            let at = names.map(|name| window.place(name));
            let same_row = |a: usize, b: usize| (at[a].y - at[b].y).abs() < 6.0; // the glyphs differ
            for n in 0..names.len() {
                assert!(at[n].x > 0.0 && at[n].x < width, "{width}: {} is outside, at {:?}", names[n], at[n]);
            }
            assert_eq!(same_row(0, 1), columns > 1, "{width}");
            assert_eq!(same_row(1, 2), columns > 2, "{width}");
            assert!(at[0].x < at[1].x || columns == 1, "{width}: reading order");
            if columns == 1 {
                assert!(at[0].y < at[1].y && at[1].y < at[2].y && (at[0].x - at[1].x).abs() < 12.0, "{width}");
            } else {
                assert!(at[columns].y > at[0].y + 20.0 && (at[columns].x - at[0].x).abs() < 12.0, "{width}: next row");
            }
            let tool = window.place("Read a QR code");
            if width >= 900.0 {
                assert!(at.iter().all(|card| card.x < tool.x - CARD / 2.0), "{width}: the tools beside {tool:?}");
                assert!(tool.y < at[columns].y, "{width}: at the top");
            } else {
                assert!(at.iter().all(|card| card.y < tool.y), "{width}: the tools below {tool:?}");
            }
            window.walk(&format!("{width}"), &mut draw); // nothing over another, nothing cut off
        }
    }

    #[test]
    fn one_account_is_not_stretched_and_the_tools_are_next_to_it() {
        assert_eq!(cards_most(1), ONE_CARD);
        assert!(cards_most(2).is_infinite());
        let mut window = nodes::testing::Window::new(vec![account(Process::Running, "Running")]);
        window.size = vec2(1400.0, 900.0);
        let mut screen = Screen::default();
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        let tool = window.place("Read a QR code");
        assert!(tool.x > ONE_CARD && tool.x < ONE_CARD + GAP + TOOLS, "{tool:?}");
        window.walk("one", &mut draw);
    }
}
