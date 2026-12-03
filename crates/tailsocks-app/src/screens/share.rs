//! The button that opens the system's menu for sharing.

use std::net::IpAddr;
use std::sync::Arc;

use eframe::egui::{Button, Rect, Ui};
use tailsocks_backend::Node;

use crate::share::{Item, Offer, Problem, Report, Share, System};
use crate::ui::Cx;

/// What shares, and who hears about problems. The default one cannot share.
#[derive(Clone)]
pub struct Sharing {
    system: Arc<dyn Share>,
    report: Report,
}

struct Nothing;

impl Share for Nothing {
    fn available(&self) -> bool {
        false
    }

    fn share(&self, offer: Offer, _: Rect) {
        (offer.report)(Problem::NoMenu);
    }
}

impl Default for Sharing {
    fn default() -> Sharing {
        Sharing { system: Arc::new(Nothing), report: Arc::new(|_| {}) }
    }
}

/// A device's IPv4 address, or else its IPv6 one.
pub fn address(node: &Node) -> Option<IpAddr> {
    let ips = || node.ips.iter().filter_map(|ip| ip.parse::<IpAddr>().ok());
    ips().find(IpAddr::is_ipv4).or_else(|| ips().next())
}

impl Sharing {
    /// The real one. `report` must show each problem to the user.
    pub fn new(report: impl Fn(Problem) + Send + Sync + 'static) -> Sharing {
        Sharing { system: Arc::new(System), report: Arc::new(report) }
    }

    /// Where the system has no menu, the button cannot be clicked and says why.
    pub fn button(&self, ui: &mut Ui, cx: &Cx, item: &Item) {
        let (text, title) = match item {
            Item::File(_) => ("share-file", "share-title-file"),
            Item::Address(_) => ("share-address", "share-title-address"),
        };
        let button = ui.add_enabled(self.system.available(), Button::new(cx.t(text)));
        let button = button.on_disabled_hover_ui(|ui| {
            ui.label(cx.i18n.tf("share-none", &[("os", std::env::consts::OS.into())]));
        });
        if !button.clicked() {
            return;
        }
        if let Item::File(path) = item
            && !path.is_file()
        {
            return (self.report)(Problem::Missing(path.clone()));
        }
        let offer = Offer {
            item: item.clone(),
            title: cx.t(title),
            failure: cx.t("share-failed"),
            report: self.report.clone(),
        };
        // The system does not know about egui's zoom.
        self.system.share(offer, button.rect * ui.ctx().zoom_factor());
    }
}

#[cfg(test)]
pub mod testing {
    use std::sync::Mutex;

    use super::*;

    /// Opens nothing, and keeps what it was asked to share.
    #[derive(Clone, Default)]
    pub struct FakeShare {
        pub missing: bool,
        pub offers: Arc<Mutex<Vec<(Offer, Rect)>>>,
        pub problems: Arc<Mutex<Vec<Problem>>>,
    }

    impl Share for FakeShare {
        fn available(&self) -> bool {
            !self.missing
        }

        fn share(&self, offer: Offer, button: Rect) {
            self.offers.lock().unwrap().push((offer, button));
        }
    }

    impl FakeShare {
        pub fn sharing(&self) -> Sharing {
            let problems = self.problems.clone();
            let report = move |problem| problems.lock().unwrap().push(problem);
            Sharing { system: Arc::new(self.clone()), report: Arc::new(report) }
        }

        pub fn items(&self) -> Vec<Item> {
            self.offers.lock().unwrap().iter().map(|(offer, _)| offer.item.clone()).collect()
        }

        pub fn problems(&self) -> Vec<Problem> {
            self.problems.lock().unwrap().clone()
        }

        /// What the system finds out later about the last offer.
        pub fn fails(&self, problem: Problem) {
            let report = self.offers.lock().unwrap().last().expect("nothing was shared").0.report.clone();
            report(problem);
        }
    }
}

#[cfg(test)]
mod tests {
    use std::path::PathBuf;

    use super::super::nodes::testing::{Window, account, node};
    use super::testing::FakeShare;
    use super::*;

    /// Draws one button of an account with the name "Personal", and clicks it.
    /// All that has drawn it is gone afterwards.
    fn click(fake: &FakeShare, item: &Item, text: &str) {
        let sharing = fake.sharing();
        let mut window = Window::new(vec![account(0)]);
        let mut draw = |ui: &mut Ui, cx: &mut Cx| sharing.button(ui, cx, item);
        window.settle(&mut draw);
        assert!(fake.items().is_empty() && fake.problems().is_empty(), "before the click");
        window.click(text, &mut draw);
        assert!(window.shows(text));
    }

    fn one_address() -> Item {
        Item::Address("100.64.0.1".parse().unwrap())
    }

    #[test]
    fn only_addresses_are_shared() {
        let with = |ips: &[&str]| {
            let ips = ips.iter().map(|ip| ip.to_string()).collect();
            address(&Node { ips, ..node("n1", "a", "", 1, true) }).map(|ip| ip.to_string())
        };
        assert_eq!(with(&["fd7a::1", "100.64.0.1", "100.64.0.2"]).as_deref(), Some("100.64.0.1"));
        assert_eq!(with(&["fd7a::1"]).as_deref(), Some("fd7a::1"));
        assert_eq!(with(&[]), None);
        assert_eq!(with(&["https://login.example/a/1", "tskey-auth-x", "100.64.0.1/32"]), None);
    }

    #[test]
    fn a_click_shares_the_file_itself() {
        let file = Item::File(std::env::current_exe().unwrap());
        let fake = FakeShare::default();
        click(&fake, &file, "Share…");
        assert_eq!((fake.items(), fake.problems()), (vec![file], vec![]), "the same path, no copy");
        let rect = fake.offers.lock().unwrap()[0].1;
        assert!(rect.width() > 10.0 && rect.height() > 10.0, "{rect:?}");
    }

    /// The other program may show the title, and it stays in its history.
    #[test]
    fn titles_name_nothing() {
        for (item, text, title) in [
            (Item::File(std::env::current_exe().unwrap()), "Share…", "File"),
            (one_address(), "Share address…", "IP address"),
        ] {
            let fake = FakeShare::default();
            click(&fake, &item, text);
            let offers = fake.offers.lock().unwrap();
            let offer = &offers[0].0;
            assert_eq!((offer.title.as_str(), offer.failure.as_str()), (title, "Sharing did not work."));
        }
    }

    #[test]
    fn a_problem_is_told_after_the_button_is_gone() {
        let fake = FakeShare::default();
        click(&fake, &one_address(), "Share address…");
        fake.fails(Problem::NoAnswer);
        assert_eq!(fake.problems(), [Problem::NoAnswer]);
    }

    #[test]
    fn nothing_is_shared_without_a_file_or_a_menu() {
        for path in [PathBuf::from("/gone/a.txt"), std::env::temp_dir()] {
            let fake = FakeShare::default();
            click(&fake, &Item::File(path.clone()), "Share…");
            assert_eq!((fake.items(), fake.problems()), (vec![], vec![Problem::Missing(path)]));
        }
        let fake = FakeShare { missing: true, ..FakeShare::default() };
        click(&fake, &one_address(), "Share address…");
        assert_eq!((fake.items(), fake.problems()), (vec![], vec![]));
    }
}
