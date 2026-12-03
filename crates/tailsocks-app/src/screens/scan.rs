//! Reading a QR code: a page that the accounts page opens. It says what is in
//! the code, and each thing that can be done with it needs another click. What
//! that is depends only on [`Content`].

use std::time::{Duration, Instant};

use eframe::egui::{Align, Label, RichText, Ui};
use tailsocks_backend::{Account, Link};

use self::source::Source;
use super::{accounts, tv};
use crate::design::layout;
use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::links::Target;
use crate::scan::content::Content;
use crate::scan::{pairing, tailcat, web};
use crate::ui::Cx;

/// The page is a form of text, so it is not wider than this, at the left.
const PAGE: f32 = 720.0;

mod more;
pub mod source;

/// How long a button says that it has copied something.
const COPIED: Duration = Duration::from_secs(2);

/// What the accounts page has to do after a click. It only opens or fills in
/// something, and sends nothing. It has no `Debug`: it may hold a key.
#[derive(PartialEq)]
pub enum Wish {
    /// Into the field for the login of the account with this ID.
    Key {
        account: String,
        key: String,
    },
    /// Into the form for a new account.
    Server(String),
    Lead(Target),
    /// Opens the page for the code of a TV.
    Tv(String),
    /// Into the form for a new tunnel.
    Tailcat(tailcat::Found),
    /// Opens the page of this device in the account with this ID, with the
    /// code in its field.
    Pair {
        account: String,
        code: pairing::Code,
    },
}

/// Empty while it is closed.
#[derive(Default)]
pub struct Screen(Option<Box<Open>>);

#[derive(Default)]
struct Open {
    source: Source,
    content: Option<Content>,
    copied: Option<Instant>,
    /// The user is asked about this link.
    asks: Option<web::Page>,
    /// It was just opened.
    top: bool,
    /// When it was drawn last.
    seen: Option<u64>,
}

/// Only an account that can log in now has the field for a key.
fn can_log_in(account: &Account) -> bool {
    accounts::status(account.process, &account.state).actions.contains(&accounts::Action::Login)
}

impl Screen {
    pub fn is_open(&self) -> bool {
        self.0.is_some()
    }

    pub fn close(&mut self) {
        self.0 = None;
    }

    /// It reads nothing before a click. If it is open, nothing changes.
    pub fn open(&mut self) {
        self.0.get_or_insert_with(|| Box::new(Open { top: true, ..Open::default() }));
    }

    /// The row that opens it.
    pub fn entry(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) {
        let (title, line, info) = (cx.t("scan-title"), cx.t("scan-line"), cx.t("scan-info"));
        let row = Row::new(&title).icon(Icon::File).line(&line).info(&info);
        if parts::setting_group(ui, t, cx.i18n, "", |group| group.link(row).clicked()) {
            self.open();
            ui.ctx().request_repaint();
        }
    }

    /// See [`Source::take_dropped`]. `false` is also for a closed page.
    pub fn take_dropped(&mut self, ctx: &eframe::egui::Context) -> bool {
        self.0.as_mut().is_some_and(|open| open.source.take_dropped(ctx))
    }

    /// Nobody sees the page any more, so nothing of a code is kept.
    pub fn forget(&mut self) {
        if let Some(open) = &mut self.0 {
            open.source.forget();
            (open.content, open.asks) = (None, None);
        }
    }

    /// Instead of the header of the accounts page.
    pub fn header(&mut self, ui: &mut Ui, cx: &Cx) {
        let t = Tokens::new(cx.theme);
        if parts::sub_header(ui, &t, cx.i18n, &cx.t("scan-title"), |_| {}) {
            self.close();
            ui.ctx().request_repaint();
        }
    }

    /// Everything under the header.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) -> Option<Wish> {
        let frame = ui.ctx().cumulative_frame_nr();
        if self.0.as_mut()?.seen.replace(frame).is_some_and(|last| frame > last + 1) {
            self.forget(); // the user was on another page
        }
        let open = self.0.as_mut()?;
        if std::mem::take(&mut open.top) {
            ui.scroll_to_cursor(Some(Align::TOP));
        }
        let t = Tokens::new(cx.theme);
        layout::measure(ui, PAGE, |ui| {
            ui.spacing_mut().item_spacing.y = 10.0;
            if let Some(text) = open.source.poll(ui.ctx()) {
                (open.content, open.copied, open.asks) = (Some(Content::of(&text)), None, None);
            }
            open.source.ui(ui, &t, cx.i18n);
            let wish = open.result(ui, &t, cx);
            open.asks.take_if(|link| !more::ask(ui, &t, cx, link));
            wish
        })
    }
}

impl Open {
    fn result(&mut self, ui: &mut Ui, t: &Tokens, cx: &Cx) -> Option<Wish> {
        let content = self.content.as_ref()?;
        let (mut wish, mut copy) = (None, false);
        let tv_offered = tv::offered(ui, cx, false);
        let (offered, link) = (more::Offered::new(ui, cx, content), content.page());
        let mut opens = false;
        parts::setting_group(ui, t, cx.i18n, &cx.t("scan-found"), |group| {
            let title = cx.t(content.id());
            let info = cx.t(&format!("{}-info", content.id()));
            let row = Row::new(&title).info(&info);
            match content {
                Content::Link(Some(target)) => {
                    if group.button(row, &cx.t("scan-open")).clicked() {
                        wish = Some(Wish::Lead(*target));
                    }
                }
                Content::Tv(code) if tv_offered => {
                    if group.button(row, &cx.t("scan-open")).clicked() {
                        wish = Some(Wish::Tv(code.clone()));
                    }
                }
                Content::Server(url) => {
                    let offline = (cx.view.link != Link::Connected).then(|| cx.t("settings-offline"));
                    let row = row.blocked(offline.as_deref());
                    if group.button(row, &cx.t("scan-add-account")).clicked() {
                        wish = Some(Wish::Server(url.clone()));
                    }
                }
                Content::AuthKey(key) => {
                    group.fact(row);
                    wish = accounts_for(group, cx, key);
                }
                Content::Tv(_) => group.fact(row.line(&cx.t("scan-tv-off"))),
                Content::Tailcat(found, _) => wish = offered.tailcat(group, cx, row, found),
                Content::Pairing(Some(code)) => wish = offered.pairing(group, cx, row, code),
                _ => group.fact(row),
            }
            if link.is_some() {
                opens = group.button(Row::new(&cx.t("code-web-row")), &cx.t("code-web-open")).clicked();
            }
            if content.copyable().is_some() {
                let copied = self.copied.is_some_and(|at| at.elapsed() < COPIED);
                let button = cx.t(if copied { "accounts-copied" } else { "accounts-copy" });
                copy = group.button(Row::new(&cx.t("scan-text")), &button).clicked();
            }
        });
        if let Some(text) = content.copyable().filter(|_| copy) {
            ui.copy_text(text.to_owned());
            self.copied = Some(Instant::now());
            ui.ctx().request_repaint_after(COPIED);
        }
        if let Some(text) = content.shown() {
            parts::card(ui, t, |ui| ui.add(Label::new(RichText::new(text).monospace()).wrap()));
        }
        if opens {
            self.asks = link;
        }
        wish
    }
}

/// A row for each account that the key could log in.
fn accounts_for(group: &mut parts::Group, cx: &Cx, key: &str) -> Option<Wish> {
    let all = cx.view.snapshot.accounts.iter().filter(|account| can_log_in(account));
    let all: Vec<_> = all.map(|account| (account, String::new())).collect();
    if all.is_empty() || cx.view.link != Link::Connected {
        group.fact(Row::new(&cx.t("scan-no-field")).state(Tone::Info, &cx.t("scan-no-field-line")));
        return None;
    }
    let account = choose(group, &all, &cx.t("scan-fill-in"))?;
    Some(Wish::Key { account, key: key.to_owned() })
}

/// A row for each account, with a line. Returns the ID of the one whose
/// button was clicked.
fn choose(group: &mut parts::Group, all: &[(&Account, String)], button: &str) -> Option<String> {
    const LONGEST: usize = 40;
    let (mut chosen, mut titles) = (None, Vec::new());
    for (account, line) in all {
        let mut title: String = account.name.chars().take(LONGEST).collect();
        if title.len() < account.name.len() {
            title.push('…');
        }
        // Rows need different titles, and names may be the same.
        if titles.contains(&title) {
            title = format!("{title} ({})", account.id);
        }
        titles.push(title.clone());
        if group.button(Row::new(&title).icon(Icon::User).line(line), button).clicked() {
            chosen = Some(account.id.clone());
        }
    }
    chosen
}

/// A page that is open, and has read this text.
#[cfg(test)]
pub fn with_text(text: &str) -> Screen {
    let content = Some(Content::of(text));
    Screen(Some(Box::new(Open { source: source::fake(), content, ..Open::default() })))
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::Process;

    use super::*;
    use crate::screens::nodes::testing::{Window, account};
    use crate::ui::Page;

    const KEY: &str = "tskey-auth-kTEST1CNTRL-secret";

    fn waiting(id: &str, name: &str) -> Account {
        Account { id: id.into(), name: name.into(), state: "NeedsLogin".into(), ..account(0) }
    }

    fn open() -> Screen {
        Screen(Some(Box::new(Open { source: source::fake(), ..Open::default() })))
    }

    /// Draws a page with this text, clicks, and returns what it wants. Nothing
    /// is ever sent or opened by it.
    fn click(text: &str, button: Option<&str>, accounts: Vec<Account>) -> (Option<Wish>, Window) {
        let (mut screen, mut window, mut wish) = (with_text(text), Window::new(accounts), None);
        window.size = eframe::egui::vec2(670.0, 1200.0);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            let wanted = screen.ui(ui, cx);
            assert!(wish.is_none() || wanted.is_none(), "once");
            wish = wish.take().or(wanted);
        };
        window.settle(&mut draw);
        if let Some(button) = button {
            window.click(button, &mut draw);
        }
        assert!(window.fake.calls.lock().unwrap().is_empty(), "{text}");
        assert!(window.page == Page::Devices, "{text}");
        (wish, window)
    }

    #[test]
    fn a_key_only_goes_into_a_field_and_is_never_shown() {
        let all = || vec![waiting("a1", "Home"), account(0), waiting("a3", "Home")];
        let (wish, window) = click(KEY, None, all());
        assert!(wish.is_none(), "not without a click");
        assert!(!window.shows("secret") && !window.shows("tskey") && !window.shows("Copy"), "{:?}", window.texts());
        assert!(!window.shows("Personal"), "that account is logged in");
        assert!(window.shows("Home (a3)"), "{:?}", window.texts());
        let (wish, window) = click(KEY, Some("Fill in"), all());
        assert!(wish == Some(Wish::Key { account: "a1".into(), key: KEY.into() }));
        assert_eq!(window.copied, None);

        let stopped = Account { process: Process::Stopped, ..waiting("a1", "Home") };
        let (_, window) = click(KEY, None, vec![stopped]);
        assert!(window.shows("No account waits for a login") && !window.shows("Fill in"), "{:?}", window.texts());
    }

    #[test]
    fn each_kind_only_does_what_it_may_and_only_after_a_click() {
        let tv = "TSP2:".to_owned() + &"7".repeat(78);
        let server = "https://hs.example.com";
        for (text, button, want) in [
            ("tailsocks://peers", "Open", Wish::Lead(Target::Page(Page::Devices))),
            (server, "Add account…", Wish::Server(server.into())),
            (&tv, "Open", Wish::Tv(tv.clone())),
        ] {
            assert!(click(text, None, vec![]).0.is_none(), "{text}");
            assert!(click(text, Some(button), vec![]).0 == Some(want), "{text}");
        }
        let login = "https://login.tailscale.com/a/1";
        let odd = "https://me:pw@example.com";
        for text in ["tailsocks://peers?device=a", login, odd, "javascript:alert(1)", "text", "tsremote:2?c=1&n=a"] {
            let (wish, window) = click(text, None, vec![]);
            let has = |button| window.texts().contains(&button);
            let none = !has("Open") && !has("Open…") && !has("Add account…") && !has("Fill in…");
            assert!(wish.is_none() && none, "{text}: {:?}", window.texts());
        }
    }

    /// The URLs that the browser got.
    fn opened(window: &Window) -> Vec<&str> {
        window.opened.iter().map(String::as_str).collect()
    }

    #[test]
    fn a_link_is_only_opened_after_a_question_that_shows_all_of_it() {
        let long = format!("http://bank.example.evil.example:8080/?{}#the-end", "a".repeat(1500));
        for (url, host) in [("https://example.com", "example.com"), (&*long, "bank.example.evil.example:8080")] {
            let (mut screen, mut window) = (with_text(url), Window::new(vec![]));
            window.size = eframe::egui::vec2(670.0, 1200.0);
            let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx).is_none());
            for yes in [false, true] {
                window.click("Open…", &mut draw);
                assert!(opened(&window).is_empty(), "it was only asked");
                assert!(window.shows(&format!("Site: {host}")), "{:?}", window.texts());
                assert!(window.texts().contains(&url), "not all of it: {:?}", window.texts());
                assert_eq!(window.shows("is not encrypted"), url.starts_with("http:"));
                window.click(if yes { "Open link" } else { "Cancel" }, &mut draw);
                assert!(!window.shows("Site: "), "{:?}", window.texts());
            }
            assert_eq!(opened(&window), [url]);
        }

        // It is gone with the text.
        let (mut screen, mut window) = (with_text("https://example.com"), Window::new(vec![]));
        window.size = eframe::egui::vec2(670.0, 1200.0);
        window.click("Open…", &mut |ui, cx| assert!(screen.ui(ui, cx).is_none()));
        assert!(window.shows("Open this link?"), "CONTROL: it is asked");
        screen.forget();
        window.settle(&mut |ui, cx| assert!(screen.ui(ui, cx).is_none()));
        assert!(!window.shows("Open this link?") && opened(&window).is_empty());
    }

    #[test]
    fn a_tailcat_address_only_fills_in_a_form_of_a_layer_that_has_it() {
        use tailsocks_backend::protocol::Tailcat;
        let address = tailcat::tests::address();
        let text = format!("tailcat forward {address} 22");
        assert!(click(&text, None, vec![]).1.shows("The background program has no TailCat"));
        let (mut screen, mut window, mut wish) = (with_text(&text), Window::new(vec![]), None);
        window.size = eframe::egui::vec2(670.0, 1200.0);
        {
            let mut view = window.fake.view.lock().unwrap();
            let mut snapshot = (*view.snapshot).clone();
            snapshot.tailcat = Some(Tailcat::default());
            view.snapshot = std::sync::Arc::new(snapshot);
        }
        let mut draw = |ui: &mut Ui, cx: &mut Cx| wish = wish.take().or(screen.ui(ui, cx));
        window.settle(&mut draw);
        assert!(!window.shows(&address[..10]), "it is a secret: {:?}", window.texts());
        window.click("Fill in…", &mut draw);
        assert!(window.fake.calls.lock().unwrap().is_empty());
        let found = tailcat::Found { address, forwards: "22".into(), socks: None };
        assert!(wish == Some(Wish::Tailcat(found)));
    }

    #[test]
    fn a_pairing_code_opens_only_a_device_that_the_account_has() {
        use tailsocks_backend::Node;
        let text = "tsremote:1?c=004200&h=Another+name&n=nTV";
        let tv =
            || Node { app: "tailsocks".into(), ..crate::screens::nodes::testing::node("nTV", "tv", "linux", 7, true) };
        let with = |id: &str| Account { id: id.into(), peers: vec![tv()], ..account(0) };
        let (wish, window) = click(text, None, vec![with("a1"), account(2), with("a3")]);
        assert!(wish.is_none() && window.shows("Personal (a3)"), "{:?}", window.texts());
        assert!(!window.shows("004200") && !window.shows("Another name"), "{:?}", window.texts());
        let (wish, _) = click(text, Some("Open…"), vec![account(2), with("a3")]);
        let code = pairing::Code { node: "nTV".into(), code: "004200".into() };
        assert!(wish == Some(Wish::Pair { account: "a3".into(), code }));

        let other = Node { app: String::new(), ..tv() };
        for (why, account) in [
            ("another network", account(2)),
            ("not TailSocks", Account { peers: vec![other], ..account(0) }),
            ("this computer", Account { node: Some(tv()), ..with("a1") }),
            ("not connected", Account { process: Process::Stopped, state: String::new(), ..with("a1") }),
        ] {
            let (_, window) = click(text, None, vec![account]);
            assert!(window.shows("none of your connected networks"), "{why}: {:?}", window.texts());
            assert!(!window.texts().contains(&"Open…"), "{why}");
        }
    }

    /// Without the switch there is no way to them, and nothing is hidden.
    #[test]
    fn says_if_the_feature_is_off() {
        let address = tailcat::tests::address();
        for (text, says) in
            [(address.as_str(), "Turn on TailCat"), ("tsremote:1?c=004200&n=nTV", "Turn on managing devices")]
        {
            let (mut screen, mut window) = (with_text(text), Window::new(vec![account(2)]));
            window.size = eframe::egui::vec2(670.0, 1200.0);
            let mut view = window.fake.view.lock().unwrap().clone();
            let snapshot = tailsocks_backend::Snapshot { tailcat: Some(<_>::default()), ..(*view.snapshot).clone() };
            view.snapshot = std::sync::Arc::new(snapshot);
            *window.fake.view.lock().unwrap() = view;
            // Whether a device is paired. Only the layer is asked.
            window.fake.answers.lock().unwrap().push(Ok(serde_json::json!({"devices": []})));
            let mut draw = |ui: &mut Ui, cx: &mut Cx| {
                crate::experimental::publish(ui.ctx(), <_>::default(), false);
                assert!(screen.ui(ui, cx).is_none());
            };
            window.settle(&mut draw);
            assert!(window.shows(says), "{:?}", window.texts());
            assert!(!window.shows("Fill in…") && !window.shows("Open…"), "{:?}", window.texts());
        }
    }

    #[test]
    fn what_may_be_copied_is_copied_as_it_is() {
        let long = "x".repeat(500);
        for text in ["https://login.tailscale.com/a/1", "a\u{202e}b", "tskey-api-k1-secret", &long] {
            let (_, window) = click(text, Some("Copy"), vec![]);
            assert_eq!(window.copied.as_deref(), Some(text));
            assert!(!window.shows("tskey") && !window.shows("\u{202e}"), "{:?}", window.texts());
        }
        for text in [KEY, "tailsocks://peers", "tailsocks://none"] {
            assert!(!click(text, None, vec![]).1.shows("Copy"), "{text}");
        }
    }

    #[test]
    fn nothing_is_kept_when_nobody_looks() {
        let (mut screen, mut window) = (with_text("the text"), Window::new(vec![]));
        window.settle(&mut |ui, cx| assert!(screen.ui(ui, cx).is_none()));
        assert!(window.shows("the text"));
        window.settle(&mut |_, _| {}); // another page
        window.settle(&mut |ui, cx| assert!(screen.ui(ui, cx).is_none()));
        assert!(screen.is_open() && !window.shows("the text"));

        let mut screen = with_text("the text");
        screen.forget();
        window.settle(&mut |ui, cx| assert!(screen.ui(ui, cx).is_none()));
        assert!(!window.shows("the text"), "the window was hidden");
    }

    #[test]
    fn a_picture_replaces_the_last_one() {
        let (mut screen, mut window) = (open(), Window::new(vec![]));
        window.size = eframe::egui::vec2(670.0, 1200.0);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| assert!(screen.ui(ui, cx).is_none());
        window.click("Read", &mut draw);
        assert!(window.shows("copied"));
        window.click("Choose…", &mut draw);
        assert!(window.shows("picked") && !window.shows("copied"), "{:?}", window.texts());
    }

    #[test]
    fn everything_fits() {
        let tv = "TSP2:".to_owned() + &"7".repeat(78);
        let long = waiting("a1", &"a-very-long-name-".repeat(8));
        let texts = [KEY, &tv, "tailsocks://peers", "tailsocks://x", "https://login.tailscale.com/a/1"];
        let address = tailcat::tests::address();
        let more =
            [&*address, "tsremote:1?c=004200&n=nTV", "tsremote:", "https://hs.example/?x", "https://a@hs.example"];
        let texts = texts.into_iter().chain(more);
        for text in texts.chain(["https://hs.example", "tskey-api-x", "text"]) {
            for (at, mut window) in Window::all(&[long.clone(), waiting("a2", "Home")]) {
                let mut screen = with_text(text);
                let seen = window.walk(&at, &mut |ui, cx| assert!(screen.ui(ui, cx).is_none()));
                let title = window.i18n.t(Content::of(text).id());
                assert!(seen.contains(&title), "{at}: no {title:?} in {seen:?}");
            }
        }
    }
}
