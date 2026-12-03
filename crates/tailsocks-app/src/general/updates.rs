//! The check for a new version of the app. The layer asks GitHub. It
//! downloads and installs nothing. The choices are those of Android's
//! GlobalSettings.kt, plus a version to skip.

use eframe::egui::Ui;
use serde::{Deserialize, Serialize, de::DeserializeOwned};
use serde_json::Value;
use tailsocks_backend::protocol::{Release, UpdateCheck, UpdateProxy};
use tailsocks_backend::{Call, Error, Link, View};

use super::about::VERSION;
use super::route::Route;
use crate::errors::Failure;
use crate::ui::{Cx, Job};

#[derive(Clone, Debug, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct UpdateSettings {
    pub on_launch: bool,
    /// Until the user chooses, it is not in the file, and each version has its
    /// own default, see [`betas_by_default`] and `Store::text`.
    pub betas: bool,
    /// The tag of the only version that is not offered after a launch.
    pub skipped: String,
    /// How the question reaches GitHub.
    pub route: Route,
}

impl Default for UpdateSettings {
    fn default() -> UpdateSettings {
        UpdateSettings {
            on_launch: true,
            betas: betas_by_default(VERSION),
            skipped: String::new(),
            route: Route::default(),
        }
    }
}

/// An alpha or a beta also looks for pre-releases. Otherwise its user would
/// never hear of the next one. Like the layer, it takes 0.1.0-beta.2-dev for
/// a beta.
fn betas_by_default(version: &str) -> bool {
    ["-alpha.", "-beta."]
        .iter()
        .any(|mark| version.split_once(mark).is_some_and(|(_, n)| n.starts_with(|c: char| c.is_ascii_digit())))
}

/// What became of the check at launch.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Launch {
    /// The layer is not connected yet, so the accounts are not known.
    Waiting,
    Off,
    /// An account has its kill switch on, and the question would go around
    /// its exit node. So only the user's click sends it.
    KillSwitch,
    Asked,
}

pub fn kill_switch(view: &View) -> bool {
    view.snapshot.accounts.iter().any(|a| a.options.kill_switch)
}

fn at_launch(settings: &UpdateSettings, view: &View) -> Launch {
    if !settings.on_launch {
        Launch::Off
    } else if view.link != Link::Connected {
        Launch::Waiting
    } else if kill_switch(view) {
        Launch::KillSwitch
    } else {
        Launch::Asked
    }
}

/// It stays as long as the app, also while there is no window.
pub struct Updates {
    /// False with another data folder than the default one, in demos, and if
    /// another app already runs with this folder.
    pub can_at_launch: bool,
    pub launch: Launch,
    /// `None` until the layer has said it.
    pub proxy: Option<Result<UpdateProxy, Failure>>,
    asking_proxy: Option<Job>,
    /// The route that `proxy` and `asking_proxy` are for.
    proxy_route: Route,
    checking: Option<Job>,
    /// Of the last check, for the chosen channel.
    pub answer: Option<Result<UpdateCheck, Failure>>,
    /// The window may offer what the check at launch has found.
    offer: bool,
    /// The notes are open.
    pub details: bool,
    /// An address for the way to GitHub that is typed and not saved yet.
    pub route_draft: Option<String>,
}

fn read<T: DeserializeOwned>(answer: Result<Value, Error>) -> Result<T, Failure> {
    serde_json::from_value(answer?).map_err(|e| e.to_string().into())
}

impl Updates {
    pub fn new(can_at_launch: bool) -> Updates {
        Updates {
            can_at_launch,
            launch: if can_at_launch { Launch::Waiting } else { Launch::Off },
            proxy: None,
            asking_proxy: None,
            proxy_route: Route::default(),
            checking: None,
            answer: None,
            offer: false,
            details: false,
            route_draft: None,
        }
    }

    /// Call it once per frame. It sends the check at launch, once.
    pub fn update(&mut self, ui: &Ui, cx: &Cx, settings: &UpdateSettings) {
        if let Some(answer) = self.checking.as_ref().and_then(Job::take) {
            (self.checking, self.answer) = (None, Some(read(answer)));
        }
        if let Some(answer) = self.asking_proxy.as_ref().and_then(Job::take) {
            (self.asking_proxy, self.proxy) = (None, Some(read(answer)));
        }
        if cx.view.link != Link::Connected {
            (self.proxy, self.asking_proxy) = (None, None); // another layer may have another one
        }
        if self.launch == Launch::Waiting {
            self.launch = at_launch(settings, cx.view);
            if self.launch == Launch::Asked {
                self.send(ui, cx, settings.betas, &settings.route);
                self.offer = true;
            }
        }
    }

    /// Asks the layer how it would reach GitHub, if that is not known. It asks
    /// nobody else.
    /// Another route makes the old answer wrong, and a question that is still
    /// out for it is not waited for.
    pub fn need_proxy(&mut self, ui: &Ui, cx: &Cx, route: &Route) {
        if &self.proxy_route != route {
            (self.proxy, self.asking_proxy, self.proxy_route) = (None, None, route.clone());
        }
        if cx.view.link == Link::Connected && self.proxy.is_none() && self.asking_proxy.is_none() {
            self.asking_proxy = Some(cx.call(ui, Call::UpdateProxy { route: route.to_protocol() }));
        }
    }

    fn send(&mut self, ui: &Ui, cx: &Cx, betas: bool, route: &Route) {
        if self.checking.is_none() {
            self.forget();
            let call = Call::UpdateCheck { version: VERSION.into(), betas, route: route.to_protocol() };
            self.checking = Some(cx.call(ui, call));
        }
    }

    /// The user's click. It replaces a check at launch that still waits.
    pub fn check(&mut self, ui: &Ui, cx: &Cx, betas: bool, route: &Route) {
        if self.launch == Launch::Waiting {
            self.launch = Launch::Off;
        }
        self.send(ui, cx, betas, route);
    }

    pub fn checking(&self) -> bool {
        self.checking.is_some()
    }

    /// The answer was for the other channel.
    pub fn forget(&mut self) {
        (self.answer, self.offer, self.details) = (None, false, false);
    }

    /// The newer version, also a skipped one.
    pub fn found(&self) -> Option<&Release> {
        let answer = self.answer.as_ref()?.as_ref().ok()?;
        answer.release.as_ref().filter(|_| answer.result == "available")
    }

    /// What the window offers by itself.
    pub fn offered(&self, settings: &UpdateSettings) -> Option<&Release> {
        self.found().filter(|r| self.offer && r.tag != settings.skipped)
    }

    /// Until the next launch.
    pub fn later(&mut self) {
        self.offer = false;
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use eframe::egui;
    use serde_json::json;
    use tailsocks_backend::protocol::Options;
    use tailsocks_backend::{Account, Backend, Fake, Snapshot};

    use super::*;
    use crate::i18n::I18n;
    use crate::ui::Page;

    fn view(link: Link, kill_switch: bool) -> View {
        let options = Options { kill_switch, ..Options::default() };
        let accounts = vec![Account::default(), Account { options, ..Account::default() }];
        View { link, snapshot: Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() }) }
    }

    fn frame(fake: &Arc<Fake>, view: &View, f: impl Fn(&Ui, &Cx) + Send + Sync) {
        let backend: Arc<dyn Backend> = fake.clone();
        let (i18n, theme) = (I18n::new(Some("en")), pinus_egui_kit::platform::appearance::native_preset().theme(true));
        let mut out = egui::Context::default().run_ui(egui::RawInput::default(), |ui| {
            let (mut account, mut page) = (None, Page::Accounts);
            let cx = Cx { backend: &backend, view, i18n: &i18n, theme: &theme, account: &mut account, page: &mut page };
            f(ui, &cx);
        });
        out.textures_delta.clear(); // nothing is painted
    }

    fn checks(fake: &Fake) -> Vec<bool> {
        let calls = fake.calls.lock().unwrap();
        let betas = calls.iter().map(|call| match call {
            Call::UpdateCheck { version, betas, .. } if version == VERSION => *betas,
            _ => panic!("another call"),
        });
        betas.collect()
    }

    /// Those of Android, except in a beta.
    #[test]
    fn has_its_defaults() {
        let settings = UpdateSettings::default();
        assert!(settings.on_launch && settings.skipped.is_empty());
        assert_eq!(settings.betas, betas_by_default(VERSION));
        assert_eq!(serde_json::from_value::<UpdateSettings>(json!({})).unwrap(), settings);
        for version in ["0.1.0-beta.1", "1.20.3-beta.12", "0.1.0-beta.2-dev", "0.1.0-alpha.1", "0.1.0-alpha.2-dev"] {
            assert!(betas_by_default(version), "{version}");
        }
        for version in [
            "0.1.0",
            "0.1.0-dev",
            "0.1.0-beta",
            "0.1.0-beta.",
            "0.1.0-beta.x",
            "0.1.0-alpha",
            "0.1.0-alpha.",
            "0.1.0-alpha.x",
            "",
        ] {
            assert!(!betas_by_default(version), "{version}");
        }
    }

    #[test]
    fn a_saved_choice_of_the_channel_wins() {
        for betas in [false, true] {
            let saved = serde_json::from_value::<UpdateSettings>(json!({"betas": betas})).unwrap();
            assert_eq!(saved.betas, betas);
        }
    }

    #[test]
    fn nothing_is_asked_by_itself_past_a_kill_switch() {
        let on = UpdateSettings::default();
        let off = UpdateSettings { on_launch: false, ..on.clone() };
        for link in [Link::Connecting, Link::Stopped, Link::Failed(String::new()), Link::WrongVersion(String::new())] {
            assert_eq!(at_launch(&on, &view(link, false)), Launch::Waiting, "the accounts are not known");
        }
        assert_eq!(at_launch(&on, &view(Link::Connected, true)), Launch::KillSwitch);
        assert_eq!(at_launch(&on, &view(Link::Connected, false)), Launch::Asked);
        assert_eq!(at_launch(&off, &view(Link::Connected, false)), Launch::Off);
    }

    #[test]
    fn asks_once_at_launch_and_skips_one_version() {
        let fake = Arc::new(Fake::default());
        let release = json!({"result": "available", "release": {"tag": "v9.0.0", "page": "https://example.com"}});
        fake.answers.lock().unwrap().push(Ok(release.clone()));
        let updates = std::sync::Mutex::new(Updates::new(true));
        let mut settings = UpdateSettings { betas: true, ..UpdateSettings::default() };
        let run = |link, kill_switch, settings: &UpdateSettings| {
            frame(&fake, &view(link, kill_switch), |ui, cx| updates.lock().unwrap().update(ui, cx, settings));
        };
        run(Link::Connecting, false, &settings);
        assert!(checks(&fake).is_empty());
        for _ in 0..3 {
            run(Link::Connected, false, &settings);
        }
        assert_eq!(checks(&fake), [true]);
        let offered = |settings: &UpdateSettings| updates.lock().unwrap().offered(settings).map(|r| r.tag.clone());
        assert_eq!(offered(&settings).as_deref(), Some("v9.0.0"));
        settings.skipped = "v9.0.0".into();
        assert_eq!(offered(&settings), None);
        assert!(updates.lock().unwrap().found().is_some(), "the settings still show it");
        settings.skipped = "v8.0.0".into();
        assert!(offered(&settings).is_some(), "only that version is skipped");
        updates.lock().unwrap().later();
        assert_eq!(offered(&settings), None);

        // The user's own check shows its answer in the settings only.
        fake.answers.lock().unwrap().push(Ok(release));
        frame(&fake, &view(Link::Connected, true), |ui, cx| {
            let mut updates = updates.lock().unwrap();
            if updates.answer.take().is_some() {
                updates.check(ui, cx, false, &Route::default());
            }
        });
        run(Link::Connected, true, &settings);
        assert_eq!(checks(&fake), [true, false]);
        assert!(updates.lock().unwrap().found().is_some() && offered(&settings).is_none());
    }

    #[test]
    fn does_not_ask_at_launch() {
        for (updates, link, kill_switch, launch) in [
            (Updates::new(false), Link::Connected, false, Launch::Off),
            (Updates::new(true), Link::Connected, true, Launch::KillSwitch),
        ] {
            let (fake, updates) = (Arc::new(Fake::default()), std::sync::Mutex::new(updates));
            let update = |link: &Link, kill_switch| {
                frame(&fake, &view(link.clone(), kill_switch), |ui, cx| {
                    updates.lock().unwrap().update(ui, cx, &UpdateSettings::default());
                });
            };
            update(&link, kill_switch);
            update(&link, false); // turned off later, which is not a launch
            assert_eq!((updates.lock().unwrap().launch, checks(&fake)), (launch, vec![]));
        }
    }

    #[test]
    fn a_wrong_answer_is_an_error() {
        let fake = Arc::new(Fake::default()); // it answers with {}
        let updates = std::sync::Mutex::new(Updates::new(true));
        for _ in 0..2 {
            frame(&fake, &view(Link::Connected, false), |ui, cx| {
                updates.lock().unwrap().update(ui, cx, &UpdateSettings::default());
            });
        }
        let updates = updates.lock().unwrap();
        assert!(updates.answer.as_ref().unwrap().is_err() && updates.found().is_none() && !updates.checking());
    }

    /// The way is sent with the question and the check, and another way asks
    /// again: the old answer is for the old way.
    #[test]
    fn sends_its_way_and_asks_again_when_it_changes() {
        use crate::general::route::Way;

        let fake = Arc::new(Fake::default());
        let updates = std::sync::Mutex::new(Updates::new(false));
        let direct = Route { way: Way::Direct, ..Route::default() };
        let custom = Route { way: Way::Custom, address: "socks5h://p:1".into(), ..Route::default() };
        let view = view(Link::Connected, false);
        for route in [&Route::default(), &direct, &direct, &custom] {
            frame(&fake, &view, |ui, cx| updates.lock().unwrap().need_proxy(ui, cx, route));
            // The answer comes and is read in the next frame.
            frame(&fake, &view, |ui, cx| updates.lock().unwrap().update(ui, cx, &UpdateSettings::default()));
        }
        frame(&fake, &view, |ui, cx| updates.lock().unwrap().check(ui, cx, false, &custom));
        let calls = fake.calls.lock().unwrap();
        let routes: Vec<_> = calls
            .iter()
            .map(|call| match call {
                Call::UpdateProxy { route } => ("proxy", route.clone()),
                Call::UpdateCheck { route, .. } => ("check", route.clone()),
                _ => panic!("another call"),
            })
            .collect();
        let (direct, custom) = (direct.to_protocol(), custom.to_protocol());
        assert_eq!(
            routes,
            [("proxy", None), ("proxy", direct), ("proxy", custom.clone()), ("check", custom)],
            "the same way is not asked twice"
        );
    }
}
