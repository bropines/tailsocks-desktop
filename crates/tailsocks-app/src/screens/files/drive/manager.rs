//! Opens the WebDAV proxy in the system's file manager. The system asks for
//! the password, which is never here: the user copies it with its own button.

use std::net::SocketAddr;
use std::path::Path;

use eframe::egui::Ui;
use tailsocks_backend::Account;
use tailsocks_backend::protocol::DriveProxy;

use super::super::super::settings::rows::{self, Words};
use crate::errors::Failure;
use crate::system::{Show, System, Task, webdav};
use crate::ui::Cx;

/// Why this system cannot do it, as a message. Tests use another one.
#[derive(Clone, Copy)]
pub(super) struct Refusal(pub fn() -> Option<&'static str>);

impl Default for Refusal {
    fn default() -> Refusal {
        Refusal(webdav::refusal)
    }
}

#[derive(Default)]
pub(super) struct Manager {
    pub(super) refusal: Refusal,
    /// What it has said when this page was opened.
    refused: Option<&'static str>,
    showing: Option<Task<Result<(), String>>>,
    error: Failure,
}

/// The address to open, or the message that says why there is none now. It is
/// only the layer's own one, and only on this computer.
fn address(account: &Account, proxy: &DriveProxy) -> Result<SocketAddr, &'static str> {
    if proxy.state != "open" {
        return Err("xfer-dav-closed");
    }
    if account.state != "Running" {
        return Err("drive-proxy-waits");
    }
    let addr = proxy.addr.parse().ok().filter(|addr| webdav::is_own(*addr));
    addr.ok_or("xfer-dav-address")
}

impl Manager {
    /// The system was asked, or has said why it did not work.
    pub(super) fn holds(&self) -> bool {
        self.showing.is_some() || !self.error.is_empty()
    }

    /// `opened` says that the user has just come to this page.
    pub(super) fn ui(
        &mut self,
        ui: &mut Ui,
        cx: &Cx,
        system: &System,
        (account, proxy): (&Account, &DriveProxy),
        opened: bool,
    ) {
        if opened {
            self.refused = (self.refusal.0)();
        }
        if let Some(result) = self.showing.as_ref().and_then(Task::take) {
            self.showing = None;
            self.error = result.err().unwrap_or_default().into();
        }
        let waits = self.showing.is_some().then_some("xfer-dav-asked");
        let found = address(account, proxy);
        let why = self.refused.or(found.err()).or(waits);
        let why = rows::offline(cx).or(why.map(|why| cx.t(why)));
        let words = Words::new(cx, "xfer-dav", &["xfer-dav-info", "xfer-dav-password"]).blocked(why.clone());
        let clicked =
            rows::group(ui, cx, "", false, |group| group.button(words.row(), &cx.t("xfer-dav-open")).clicked());
        if let (true, None, Ok(addr)) = (clicked, why, found) {
            self.error.clear();
            self.showing = Some((system.show)(ui.ctx(), Show::WebDav(addr), Path::new("")));
        }
        self.error.show(ui, cx);
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Mutex;

    use tailsocks_backend::Link;
    use tailsocks_backend::protocol::Drive;

    use super::super::super::super::nodes::testing::{Window, account};
    use super::super::{Screen, Tab};
    use super::*;

    type Shown = Vec<(Show, String)>;

    const OPEN: &str = "Connect…: Open in the file manager";

    /// What the fake system was asked to show, and its answer.
    static SHOWN: Mutex<(Shown, Option<String>)> = Mutex::new((Vec::new(), None));

    /// Runs one test after another: the fake system is shared.
    fn alone() -> std::sync::MutexGuard<'static, ()> {
        static ALONE: Mutex<()> = Mutex::new(());
        let alone = ALONE.lock().unwrap_or_else(|e| e.into_inner());
        *SHOWN.lock().unwrap_or_else(|e| e.into_inner()) = (Vec::new(), None);
        alone
    }

    fn shown() -> Shown {
        std::mem::take(&mut SHOWN.lock().unwrap().0)
    }

    fn proxy(state: &str, addr: &str) -> DriveProxy {
        DriveProxy { on: true, state: state.into(), addr: addr.into(), ..DriveProxy::default() }
    }

    fn opened(proxy: DriveProxy, refusal: fn() -> Option<&'static str>) -> (Screen, Window) {
        let a = Account { drive: Some(Drive::default()), drive_proxy: Some(proxy), ..account(0) };
        let mut window = Window::new(vec![a.clone()]);
        window.size = eframe::egui::vec2(560.0, 1400.0);
        let mut screen = Screen { open: true, tab: Tab::Proxy, ..Screen::default() };
        screen.system.show = |_, what, path| {
            let mut shown = SHOWN.lock().unwrap();
            shown.0.push((what, path.to_string_lossy().into_owned()));
            Task::done(shown.1.clone().map_or(Ok(()), Err))
        };
        screen.proxy.use_refusal("a1", refusal);
        (screen, window)
    }

    /// And nothing is asked of the layer, so nobody has the password.
    #[test]
    fn opens_only_its_own_address_after_a_click_and_without_the_password() {
        let _alone = alone();
        let (mut screen, mut window) = opened(proxy("open", "127.0.0.1:20001"), || None);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| screen.ui(ui, cx);
        window.settle(&mut draw);
        assert!(shown().is_empty(), "nobody has clicked");
        window.click_named(OPEN, &mut draw);
        let addr = "127.0.0.1:20001".parse().unwrap();
        assert_eq!(shown(), [(Show::WebDav(addr), String::new())]);
        assert!(window.fake.calls.lock().unwrap().is_empty() && window.copied.is_none());

        SHOWN.lock().unwrap().1 = Some("there is no file manager".into());
        window.click_named(OPEN, &mut draw);
        assert_eq!(shown().len(), 1);
        assert!(window.shows("there is no file manager"), "{:?}", window.texts());
    }

    #[test]
    fn says_why_it_cannot_be_opened_and_starts_nothing() {
        let _alone = alone();
        let own = "127.0.0.1:20001";
        for (proxy, refusal, state, text) in [
            (proxy("open", own), (|| Some("xfer-dav-windows")) as fn() -> _, "Running", "Explorer"),
            (proxy("open", own), || Some("xfer-dav-no-webdav"), "Running", "no WebDAV"),
            (proxy("open", own), || Some("xfer-dav-unknown"), "Running", "not known"),
            (proxy("off", own), || None, "Running", "Open the proxy above first"),
            (proxy("starting", ""), || None, "Running", "Open the proxy above first"),
            (proxy("failed", own), || None, "Running", "Open the proxy above first"),
            (proxy("something new", own), || None, "Running", "Open the proxy above first"),
            (proxy("open", own), || None, "Stopped", "the account is not connected"),
            (proxy("open", "192.168.1.5:20001"), || None, "Running", "not one of this computer"),
            (proxy("open", "example.com:80"), || None, "Running", "not one of this computer"),
            (proxy("open", "127.0.0.1:1/@evil"), || None, "Running", "not one of this computer"),
        ] {
            let about = format!("{proxy:?} {state}");
            let (mut screen, mut window) = opened(proxy, refusal);
            window.change(|a| a.state = state.into());
            window.click_named(OPEN, &mut |ui, cx| screen.ui(ui, cx));
            assert!(shown().is_empty(), "{about}");
            assert!(window.shows(text), "{about}: no {text:?} in {:?}", window.texts());
        }
        let (mut screen, mut window) = opened(proxy("open", own), || None);
        window.fake.view.lock().unwrap().link = Link::Failed("gone".into());
        window.click_named(OPEN, &mut |ui, cx| screen.ui(ui, cx));
        assert!(shown().is_empty(), "the layer does not say any more that it is open");
    }
}
