//! The app's own settings, in `app.json` in the data folder. What belongs to
//! an account is in the layer instead.
//!
//! Only the first app with this data folder writes, so two apps never
//! overwrite each other. Before it writes, it reads the file again and changes
//! only what was changed here. So everything that a newer version has written
//! stays, also a value that is not known here. Such a version keeps
//! [`VERSION`] if this one can still read the file.

use std::fs;
use std::io::{ErrorKind, Write};
use std::path::{Path, PathBuf};

use serde::de::DeserializeOwned;
use serde::{Deserialize, Deserializer, Serialize};
use serde_json::{Value, json};

use crate::design::look::titlebar::TitleBar;
use crate::design::look::{self, MacStyle, Transparency, WindowBack};
use crate::icon::AppIcon;

const FILE: &str = "app.json";
const VERSION: u64 = 1;
/// Empty files that older versions made instead, see [`Seen`].
const OLD_HIDES: &str = "app-close-hides.seen";
const OLD_QUITS: &str = "app-close-quits.seen";

#[derive(Clone, Debug, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Settings {
    #[serde(deserialize_with = "known")]
    pub language: Language,
    #[serde(deserialize_with = "known")]
    pub theme: Theme,
    /// Only the icon in the tray after a start at login.
    pub start_hidden: bool,
    pub notifications: Notifications,
    pub seen: Seen,
    pub updates: super::updates::UpdateSettings,
    /// The size of everything in percent, see [`Settings::scale`].
    pub scale: u32,
    /// What's new, once after an update.
    pub show_news: bool,
    #[serde(deserialize_with = "known")]
    pub mac_style: MacStyle,
    #[serde(deserialize_with = "known")]
    pub transparency: Transparency,
    /// See [`crate::home::layout`], which can read whatever it is.
    pub home: Value,
    #[serde(deserialize_with = "known")]
    pub window_back: WindowBack,
    #[serde(deserialize_with = "known")]
    pub icon: AppIcon,
    /// It can read whatever it is.
    pub experimental: crate::experimental::Switches,
    /// The same.
    pub hotkeys: crate::hotkeys::Chosen,
    /// The quick toggles of the popover at the tray icon. It can read
    /// whatever it is.
    pub quick_toggles: crate::popover::toggles::Chosen,
    /// On Windows. A change is used by the next window.
    #[serde(deserialize_with = "known")]
    pub title_bar: TitleBar,
    /// [`crate::design::look::Look::tint`]. Whatever number a newer version
    /// wrote stays, see [`Settings::panel_tint`].
    #[serde(deserialize_with = "number")]
    pub panel_tint: u8,
    /// Disks of the WebDAV proxy are disconnected when their account stops
    /// and when the app quits, see [`crate::disk`].
    pub disk_disconnect: bool,
    /// The old setting. The confirmation of [`crate::confirm::needs`] is now
    /// always on, so this is only read from old files and never written.
    #[serde(skip_serializing)]
    pub confirm_actions: bool,
}

/// The same as on Android.
pub const SCALES: [u32; 5] = [80, 90, 100, 110, 120];

impl Settings {
    /// As far as this version can use it.
    pub fn panel_tint(&self) -> u8 {
        look::tint(self.panel_tint)
    }

    /// 100 if the file has another one. It stays there until the user chooses.
    pub fn scale(&self) -> u32 {
        if SCALES.contains(&self.scale) { self.scale } else { 100 }
    }
}

impl Default for Settings {
    fn default() -> Settings {
        Settings {
            language: Language::default(),
            theme: Theme::default(),
            start_hidden: true,
            notifications: Notifications::default(),
            seen: Seen::default(),
            updates: Default::default(),
            scale: 100,
            show_news: true,
            mac_style: MacStyle::default(),
            transparency: Transparency::default(),
            home: Value::Null,
            window_back: WindowBack::default(),
            icon: AppIcon::default(),
            experimental: Default::default(),
            hotkeys: Default::default(),
            quick_toggles: Default::default(),
            title_bar: TitleBar::default(),
            panel_tint: look::TINT,
            disk_disconnect: true,
            confirm_actions: false,
        }
    }
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
pub enum Language {
    #[default]
    #[serde(rename = "system")]
    System,
    #[serde(rename = "ru")]
    Russian,
    #[serde(rename = "en")]
    English,
    #[serde(rename = "ja")]
    Japanese,
    #[serde(rename = "ko")]
    Korean,
    #[serde(rename = "zh-CN")]
    ChineseSimplified,
    #[serde(rename = "zh-TW")]
    ChineseTraditional,
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Theme {
    #[default]
    System,
    Light,
    Dark,
}

/// `on` is for all of them. The others say which ones come then.
#[derive(Clone, Debug, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Notifications {
    pub on: bool,
    pub login: bool,
    pub key_expiry: bool,
    pub stopped: bool,
    pub exit_node: bool,
    pub files: bool,
    pub kill_switch: bool,
    pub admin: bool,
    pub managed_changes: bool,
}

impl Default for Notifications {
    fn default() -> Notifications {
        Notifications {
            on: false,
            login: true,
            key_expiry: true,
            stopped: true,
            exit_node: true,
            files: true,
            kill_switch: true,
            admin: true,
            managed_changes: true,
        }
    }
}

/// What the user already knows.
#[derive(Clone, Debug, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Seen {
    /// That closing the window leaves the tray icon, or quits without one.
    pub close_hides: bool,
    pub close_quits: bool,
    /// What's new in this version of the app.
    pub version: String,
}

/// A word that only a newer version knows is the default here. It stays in
/// the file until the user chooses something else.
pub(super) fn known<'de, D: Deserializer<'de>, T: DeserializeOwned + Default>(d: D) -> Result<T, D::Error> {
    let word = String::deserialize(d)?;
    Ok(serde_json::from_value(Value::String(word)).unwrap_or_default())
}

/// The tint of the panels, or the usual one if it is not a small number.
fn number<'de, D: Deserializer<'de>>(d: D) -> Result<u8, D::Error> {
    let value = Value::deserialize(d)?;
    Ok(value.as_u64().and_then(|n| u8::try_from(n).ok()).unwrap_or(look::TINT))
}

/// Why a change only lasts until the app quits.
#[derive(Clone, Debug, PartialEq)]
pub enum NotSaved {
    /// Another app with this data folder runs, and that one saves.
    NotFirst,
    /// See [`Store::broken`].
    Broken,
    Failed(String),
}

#[derive(Default)]
pub struct Store {
    /// `None` keeps everything only in memory.
    root: Option<PathBuf>,
    first: bool,
    settings: Settings,
    /// What the file says, as far as it is known here. `None` if there is none.
    saved: Option<Settings>,
    broken: Option<String>,
    not_saved: Option<NotSaved>,
    /// There was nothing from an earlier start.
    new: bool,
    /// See [`Store::has_chosen_channel`].
    channel: bool,
}

/// Only a choice of the channel is in the file, see [`Store::text`].
fn has_channel(all: &Value) -> bool {
    all["updates"].get("betas").is_some()
}

impl Store {
    /// For demos. Nothing is read or written.
    pub fn memory() -> Store {
        Store { new: true, ..Store::default() }
    }

    /// `first` means that this is the first app with this data folder. It
    /// must already be known, so that nobody else can write after the reading.
    pub fn open(root: &Path, first: bool) -> Store {
        let mut store = Store { root: Some(root.into()), first, ..Store::default() };
        let (hides, quits) = (root.join(OLD_HIDES).exists(), root.join(OLD_QUITS).exists());
        match read(&root.join(FILE)) {
            Ok(None) => store.new = !hides && !quits,
            Ok(Some((all, settings))) => {
                store.channel = has_channel(&all);
                store.settings = settings.clone();
                store.saved = Some(settings);
            }
            Err(e) => store.broken = Some(e),
        }
        store.settings.seen.close_hides |= hides;
        store.settings.seen.close_quits |= quits;
        if first && store.broken.is_none() && (hides || quits) {
            store.save();
        }
        store
    }

    pub fn settings(&self) -> &Settings {
        &self.settings
    }

    /// Why the file cannot be read. Until [`Store::replace`] it is never
    /// written, and the settings began as the defaults.
    pub fn broken(&self) -> Option<&str> {
        self.broken.as_deref()
    }

    /// Why the last change was not saved.
    pub fn not_saved(&self) -> Option<&NotSaved> {
        self.not_saved.as_ref()
    }

    pub fn is_new(&self) -> bool {
        self.new
    }

    /// Changes the settings at once, and saves them if possible.
    pub fn change(&mut self, f: impl FnOnce(&mut Settings)) {
        let betas = self.settings.updates.betas;
        f(&mut self.settings);
        self.channel |= self.settings.updates.betas != betas;
        self.save();
    }

    /// Whether the user has chosen to look for betas or not. Otherwise it is
    /// the default of this version.
    pub fn has_chosen_channel(&self) -> bool {
        self.channel
    }

    fn save(&mut self) {
        self.not_saved = self.try_save().err();
    }

    fn try_save(&mut self) -> Result<(), NotSaved> {
        let Some(root) = self.root.clone() else { return Ok(()) };
        if self.saved.as_ref() == Some(&self.settings) && self.broken.is_none() {
            return Ok(());
        }
        if !self.first {
            return Err(NotSaved::NotFirst);
        }
        if self.broken.is_some() {
            return Err(NotSaved::Broken);
        }
        let file = root.join(FILE);
        let text = match read(&file) {
            Ok(Some((all, _))) => self.text(all),
            Ok(None) => {
                self.saved = None;
                self.text(json!({}))
            }
            Err(e) => {
                self.broken = Some(e);
                return Err(NotSaved::Broken);
            }
        };
        // The file may be a link to another folder, which then stays one.
        let file = fs::canonicalize(&file).unwrap_or(file);
        let new = write_next_to(&file, &text)?;
        fs::rename(&new, &file).map_err(|e| failed(&file, e))?;
        self.was_saved(&root);
        Ok(())
    }

    /// The file's new text, where `all` is what it says now.
    fn text(&self, mut all: Value) -> String {
        all["version"] = VERSION.into();
        let value = |s: &Settings| serde_json::to_value(s).expect("settings are only texts and flags");
        // A new file has all defaults but this one: it is another one in a
        // beta, and only a choice may stay after an update.
        let new = || match self.channel {
            true => json!({}),
            false => json!({"updates": {"betas": Settings::default().updates.betas}}),
        };
        merge(&mut all, &self.saved.as_ref().map_or_else(new, value), &value(&self.settings));
        format!("{all:#}\n")
    }

    fn was_saved(&mut self, root: &Path) {
        self.saved = Some(self.settings.clone());
        // Now they are in the file. If one stays, it only says the same again.
        for old in [OLD_HIDES, OLD_QUITS] {
            let _ = fs::remove_file(root.join(old));
        }
    }

    /// Only after the user's click: renames the broken file and writes a new
    /// one with the current settings. Returns the old file's new name. If the
    /// file has been repaired since, it is used instead.
    pub fn replace(&mut self) -> Result<Option<PathBuf>, NotSaved> {
        let Some(root) = self.root.clone() else { return Ok(None) };
        if !self.first {
            return Err(NotSaved::NotFirst);
        }
        let file = root.join(FILE);
        if let Ok(repaired) = read(&file) {
            if let Some((all, settings)) = repaired {
                self.channel = has_channel(&all);
                self.settings = settings.clone();
                self.saved = Some(settings);
            }
            (self.broken, self.not_saved) = (None, None);
            self.save();
            return self.not_saved.clone().map_or(Ok(None), Err);
        }
        self.saved = None;
        // First the new file, so that a full disk changes nothing.
        let new = write_next_to(&file, &self.text(json!({})))?;
        let copy = (1..)
            .map(|n| root.join(format!("{FILE}.broken-{n}")))
            .find(|copy| fs::symlink_metadata(copy).is_err_and(|e| e.kind() == ErrorKind::NotFound))
            .expect("there is always a next number");
        fs::rename(&file, &copy).map_err(|e| failed(&file, e))?;
        fs::rename(&new, &file).map_err(|e| failed(&file, e))?;
        (self.broken, self.not_saved) = (None, None);
        self.was_saved(&root);
        Ok(Some(copy))
    }
}

fn failed(file: &Path, e: impl std::fmt::Display) -> NotSaved {
    NotSaved::Failed(format!("{}: {e}", file.display()))
}

/// All that the file says, and what of it is known here. `None` if there is
/// no file.
fn read(file: &Path) -> Result<Option<(Value, Settings)>, String> {
    let text = match fs::read(file) {
        Ok(text) => text,
        Err(e) if e.kind() == ErrorKind::NotFound => return Ok(None),
        Err(e) => return Err(format!("{}: {e}", file.display())),
    };
    let parse = || -> Result<(Value, Settings), String> {
        let all: Value = serde_json::from_slice(&text).map_err(|e| e.to_string())?;
        match all["version"].as_u64() {
            Some(VERSION) => {}
            Some(other) => return Err(format!("its format is version {other}, this TailSocks reads {VERSION}")),
            None => return Err("it has no format version".into()),
        }
        let settings = Settings::deserialize(&all).map_err(|e| e.to_string())?;
        Ok((all, settings))
    };
    parse().map(Some).map_err(|e| format!("{}: {e}", file.display()))
}

/// Changes in `all` only what differs between `old` and `new`.
fn merge(all: &mut Value, old: &Value, new: &Value) {
    let Value::Object(fields) = new else {
        *all = new.clone();
        return;
    };
    if !all.is_object() {
        *all = json!({});
    }
    for (name, value) in fields.iter().filter(|(name, value)| old[name.as_str()] != **value) {
        merge(&mut all[name.as_str()], &old[name.as_str()], value);
    }
}

/// Writes a new file in the same folder, so that a rename can replace `file`
/// in one step. Returns its name.
fn write_next_to(file: &Path, text: &str) -> Result<PathBuf, NotSaved> {
    let new = file.with_extension("json.new");
    let write = || -> std::io::Result<()> {
        match fs::remove_file(&new) {
            Err(e) if e.kind() != ErrorKind::NotFound => return Err(e),
            _ => {} // left by a crash, or not there
        }
        let mut options = fs::OpenOptions::new();
        options.write(true).create_new(true);
        #[cfg(unix)]
        std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
        let mut f = options.open(&new)?;
        f.write_all(text.as_bytes())?;
        f.sync_all()
    };
    write().map_err(|e| failed(&new, e))?;
    Ok(new)
}

#[cfg(test)]
mod tests {
    use super::*;

    struct Folder(PathBuf);

    impl Folder {
        fn new(name: &str) -> Folder {
            let path = std::env::temp_dir().join(format!("tailsocks-store-{}-{name}", std::process::id()));
            fs::create_dir_all(&path).unwrap();
            Folder(path)
        }

        fn write(&self, name: &str, text: &str) {
            fs::write(self.0.join(name), text).unwrap();
        }

        fn read(&self, name: &str) -> Value {
            serde_json::from_slice(&fs::read(self.0.join(name)).unwrap()).unwrap()
        }

        fn names(&self) -> Vec<String> {
            let names = fs::read_dir(&self.0).unwrap().map(|e| e.unwrap().file_name().into_string().unwrap());
            let mut names: Vec<String> = names.collect();
            names.sort();
            names
        }

        fn open(&self) -> Store {
            Store::open(&self.0, true)
        }
    }

    impl Drop for Folder {
        fn drop(&mut self) {
            let _ = fs::remove_dir_all(&self.0);
        }
    }

    #[test]
    fn keeps_changes_for_the_next_start() {
        let folder = Folder::new("keeps");
        let mut store = folder.open();
        assert!(store.is_new() && folder.names().is_empty(), "opening alone writes nothing");
        assert_eq!(store.settings(), &Settings::default());
        assert!(!store.settings().notifications.on && store.settings().start_hidden);
        store.change(|s| (s.language, s.notifications.on) = (Language::Russian, true));
        assert_eq!(store.not_saved(), None);
        assert_eq!(folder.names(), [FILE]);
        assert_eq!(folder.read(FILE)["version"], VERSION);
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            let mode = fs::metadata(folder.0.join(FILE)).unwrap().permissions().mode();
            assert_eq!(mode & 0o777, 0o600);
        }

        let mut again = folder.open();
        assert!(!again.is_new());
        assert_eq!(again.settings(), store.settings());
        // A change of another field does not touch the first ones.
        folder.write(&format!("{FILE}.new"), "left by a crash");
        again.change(|s| s.theme = Theme::Dark);
        let third = folder.open();
        assert_eq!((third.settings().language, third.settings().theme), (Language::Russian, Theme::Dark));
        assert_eq!(folder.names(), [FILE]);
    }

    #[test]
    fn an_old_file_has_the_defaults() {
        let folder = Folder::new("old");
        folder.write(FILE, r#"{"version": 1, "theme": "dark", "start_hidden": false}"#);
        let mut store = folder.open();
        let s = store.settings();
        assert_eq!((s.theme, s.start_hidden, s.scale(), s.show_news), (Theme::Dark, false, 100, true));
        store.change(|s| (s.scale, s.show_news) = (90, false));
        assert_eq!((folder.read(FILE)["scale"].as_u64(), folder.open().settings().show_news), (Some(90), false));
        store.change(|s| s.scale = 1000);
        assert_eq!(folder.open().settings().scale(), 100);
    }

    /// Otherwise the default of a beta would stay after the stable release,
    /// and the other way round.
    #[test]
    fn only_a_choice_of_the_channel_is_saved() {
        let folder = Folder::new("channel");
        let mut store = folder.open();
        let default = store.settings().updates.betas;
        store.change(|s| s.theme = Theme::Dark);
        folder.open().change(|s| s.updates.on_launch = false);
        let updates = folder.read(FILE)["updates"].clone();
        assert_eq!((&updates["on_launch"], updates.get("betas")), (&json!(false), None));

        // Both ways, so that also the default itself is a choice.
        for betas in [!default, default] {
            let mut store = folder.open();
            store.change(|s| s.updates.betas = betas);
            assert_eq!(folder.read(FILE)["updates"]["betas"], betas);
            store.change(|s| s.start_hidden = !s.start_hidden);
            assert_eq!(folder.read(FILE)["updates"]["betas"], betas);
            assert_eq!(folder.open().settings().updates.betas, betas);
        }

        // The store says the same as the file, also after another start.
        let folder = Folder::new("channel-known");
        let mut store = folder.open();
        store.change(|s| s.theme = Theme::Dark);
        assert!(!store.has_chosen_channel() && !folder.open().has_chosen_channel());
        store.change(|s| s.updates.betas = !default);
        store.change(|s| s.updates.betas = default);
        assert!(store.has_chosen_channel() && folder.open().has_chosen_channel());
        // Also in the new file instead of a broken one.
        folder.write(FILE, "broken");
        let mut store = folder.open();
        assert!(!store.has_chosen_channel());
        store.change(|s| s.updates.betas = !default);
        store.change(|s| s.updates.betas = default);
        store.replace().unwrap();
        assert!(store.has_chosen_channel() && folder.open().has_chosen_channel());

        let folder = Folder::new("channel-first");
        folder.open().change(|s| s.updates.betas = !default);
        assert_eq!(folder.read(FILE)["updates"]["betas"], !default, "also in a new file");
    }

    /// And it never breaks the rest of the file.
    #[test]
    fn only_a_true_switch_of_an_experimental_feature_is_on() {
        use crate::experimental::{Feature, GROUPS};

        for value in ["null", "true", "1", "\"all\"", "[true]", "{}", r#"{"share": "true", "offer": 1, "admin": null}"#]
        {
            let folder = Folder::new("experimental");
            folder.write(FILE, &format!(r#"{{"version": 1, "theme": "dark", "experimental": {value}}}"#));
            let store = folder.open();
            assert!(store.broken().is_none() && store.settings().theme == Theme::Dark, "{value}");
            assert!(GROUPS.iter().all(|group| !store.settings().experimental.is_on(group.feature)), "{value}");
        }
        let folder = Folder::new("experimental-kept");
        folder.write(FILE, r#"{"version": 1, "experimental": {"share": true, "offer": false, "from_tomorrow": true}}"#);
        let mut store = folder.open();
        let on = |store: &Store| GROUPS.iter().filter(|g| store.settings().experimental.is_on(g.feature)).count();
        assert!(store.settings().experimental.is_on(Feature::Share) && on(&store) == 1);
        store.change(|s| s.experimental.set(Feature::Remote, true));
        let saved = folder.read(FILE)["experimental"].clone();
        assert_eq!(
            (&saved["share"], &saved["remote"], &saved["from_tomorrow"]),
            (&json!(true), &json!(true), &json!(true))
        );
        assert_eq!(on(&folder.open()), 2);
        assert_eq!(on(&Folder::new("experimental-new").open()), 0);
    }

    #[test]
    fn keeps_what_a_newer_version_wrote() {
        let folder = Folder::new("newer");
        let newer = r#"{"version": 1, "theme": "amoled", "zoom": 1.5, "language": "fr",
            "notifications": {"on": true, "sound": "ping"}, "seen": {"tour": [1, 2]}}"#;
        folder.write(FILE, newer);
        let mut store = folder.open();
        assert_eq!(store.broken(), None);
        assert_eq!((store.settings().theme, store.settings().language), (Theme::System, Language::System));
        assert!(store.settings().notifications.on && store.settings().notifications.login);

        store.change(|s| (s.notifications.login, s.language) = (false, Language::English));
        let mut wanted: Value = serde_json::from_str(newer).unwrap();
        wanted["notifications"]["login"] = false.into();
        wanted["language"] = "en".into();
        assert_eq!(folder.read(FILE), wanted, "also the theme that is not known here");
    }

    #[test]
    fn keeps_what_was_written_since_the_start() {
        let folder = Folder::new("since");
        let mut store = folder.open();
        store.change(|s| s.theme = Theme::Dark);
        let mut edited = folder.read(FILE);
        edited["language"] = "ru".into();
        folder.write(FILE, &edited.to_string());
        store.change(|s| s.start_hidden = false);
        edited["start_hidden"] = false.into();
        assert_eq!(folder.read(FILE), edited);

        // Without the file everything is written again.
        fs::remove_file(folder.0.join(FILE)).unwrap();
        store.change(|s| s.start_hidden = true);
        assert_eq!(folder.open().settings(), store.settings());
        assert_eq!(folder.read(FILE)["theme"], "dark");
    }

    #[test]
    fn a_broken_file_is_only_replaced_after_a_click() {
        let texts = [
            "{\"version\": 1, \"theme\": \"da",
            "",
            "[]",
            "{}",
            r#"{"version": 2}"#,
            r#"{"version": 1, "theme": 5}"#,
            r#"{"version": 1, "notifications": true}"#,
            "\u{0}\u{1}",
        ];
        for (n, text) in texts.into_iter().enumerate() {
            let folder = Folder::new(&format!("broken-{n}"));
            folder.write(FILE, text);
            folder.write(&format!("{FILE}.broken-1"), "an older one");
            folder.write(OLD_HIDES, "");
            let mut store = folder.open();
            assert!(store.broken().unwrap().contains(FILE), "{text}");
            assert!(!store.is_new());
            assert_eq!(store.settings().theme, Theme::System);
            assert!(store.settings().seen.close_hides, "the old file still counts");

            store.change(|s| s.theme = Theme::Light);
            assert_eq!(store.settings().theme, Theme::Light, "until it quits");
            assert_eq!(store.not_saved(), Some(&NotSaved::Broken));
            let file = || fs::read_to_string(folder.0.join(FILE)).unwrap();
            assert_eq!(file(), text, "it is not touched");

            let copy = folder.0.join(format!("{FILE}.broken-2"));
            assert_eq!(store.replace(), Ok(Some(copy.clone())));
            assert_eq!((store.broken(), store.not_saved()), (None, None));
            assert_eq!(fs::read_to_string(copy).unwrap(), text);
            let again = folder.open();
            assert_eq!(again.settings(), store.settings());
            assert!(again.settings().seen.close_hides && again.settings().theme == Theme::Light);
            assert_eq!(folder.names(), [FILE, &format!("{FILE}.broken-1"), &format!("{FILE}.broken-2")]);
        }
    }

    #[test]
    fn a_file_that_breaks_later_is_not_overwritten() {
        let folder = Folder::new("later");
        let mut store = folder.open();
        store.change(|s| s.theme = Theme::Dark);
        folder.write(FILE, "{");
        store.change(|s| s.theme = Theme::Light);
        assert_eq!(store.not_saved(), Some(&NotSaved::Broken));
        assert!(store.broken().is_some());
        assert_eq!(fs::read_to_string(folder.0.join(FILE)).unwrap(), "{");

        // The user repairs it and then clicks.
        folder.write(FILE, r#"{"version": 1, "language": "ru"}"#);
        assert_eq!(store.replace(), Ok(None));
        assert_eq!((store.settings().language, store.settings().theme), (Language::Russian, Theme::System));
        assert_eq!((store.broken(), folder.names()), (None, vec![FILE.to_owned()]));
    }

    #[test]
    fn the_old_files_move_into_it() {
        let folder = Folder::new("old");
        folder.write(OLD_HIDES, "");
        // Another app only reads them.
        let store = Store::open(&folder.0, false);
        assert!(store.settings().seen.close_hides && !store.settings().seen.close_quits);
        assert_eq!(folder.names(), [OLD_HIDES]);

        let store = folder.open();
        assert!(!store.is_new() && store.settings().seen.close_hides && !store.settings().seen.close_quits);
        assert_eq!(folder.names(), [FILE]);
        assert!(folder.open().settings().seen.close_hides);
    }

    #[test]
    fn only_the_first_app_writes() {
        let folder = Folder::new("first");
        let mut first = folder.open();
        let mut second = Store::open(&folder.0, false);
        first.change(|s| s.theme = Theme::Dark);
        second.change(|s| s.theme = Theme::Light);
        assert_eq!(second.settings().theme, Theme::Light);
        assert_eq!(second.not_saved(), Some(&NotSaved::NotFirst));
        assert_eq!(second.replace(), Err(NotSaved::NotFirst));
        assert_eq!(folder.read(FILE)["theme"], "dark");
    }

    #[test]
    fn says_why_it_cannot_save_and_tries_again() {
        let folder = Folder::new("fails");
        let mut store = folder.open();
        fs::remove_dir_all(&folder.0).unwrap();
        store.change(|s| s.theme = Theme::Dark);
        assert!(matches!(store.not_saved(), Some(NotSaved::Failed(why)) if why.contains(FILE)));
        fs::create_dir_all(&folder.0).unwrap();
        store.change(|s| s.start_hidden = false);
        assert_eq!(store.not_saved(), None);
        assert_eq!(folder.open().settings().theme, Theme::Dark, "also the change before");
    }

    #[cfg(unix)]
    #[test]
    fn a_link_stays_a_link() {
        let (folder, other) = (Folder::new("link"), Folder::new("link-target"));
        other.write(FILE, r#"{"version": 1}"#);
        std::os::unix::fs::symlink(other.0.join(FILE), folder.0.join(FILE)).unwrap();
        folder.open().change(|s| s.theme = Theme::Dark);
        assert!(fs::symlink_metadata(folder.0.join(FILE)).unwrap().is_symlink());
        assert_eq!(other.read(FILE)["theme"], "dark");
    }

    /// The layout of the home page is merged like everything else, and damage
    /// there breaks nothing else and stays until just that is changed.
    #[test]
    fn the_home_page_is_saved_with_the_rest() {
        use crate::home::layout::{self, Change, HomeView, Layout, List};

        let folder = Folder::new("home");
        let hide = |id: &str| Change::Hide(List::Account, id.into());
        let edit = |store: &mut Store, change: Change| {
            let mut home = store.settings().home.clone();
            let before = layout::change(&mut home, HomeView::Accounts, &["a1"], &change).unwrap();
            store.change(|s| s.home = home);
            assert_eq!(store.not_saved(), None);
            before
        };
        let shown = |store: &Store| {
            let layout = Layout::read(&store.settings().home, HomeView::Accounts);
            layout.shown(List::Account, &["a1"]).into_iter().map(|tile| tile.id).collect::<Vec<_>>().join(" ")
        };
        let saved = r#"{"version": 1, "theme": "dark", "home": {"view": "one", "newer": 1, "one": "damaged"}}"#;
        folder.write(FILE, saved);
        let mut store = folder.open();
        assert!(store.broken().is_none() && layout::damaged(&store.settings().home, HomeView::One));
        assert_eq!(store.settings().theme, Theme::Dark);
        store.change(|s| s.start_hidden = false);
        let mut wanted: Value = serde_json::from_str(saved).unwrap();
        wanted["start_hidden"] = false.into();
        assert_eq!(folder.read(FILE), wanted, "nothing in it was changed");

        let first = edit(&mut store, hide("files"));
        assert_eq!(shown(&folder.open()), "exit devices proxy");
        let second = edit(&mut store, hide("devices"));
        assert_eq!(shown(&folder.open()), "exit proxy");
        let home = &folder.read(FILE)["home"];
        assert_eq!((&home["newer"], &home["one"]), (&json!(1), &json!("damaged")));

        // Also after undo, when a key is not needed any more.
        for (before, expected) in [(second, "exit devices proxy"), (first, "exit devices files proxy")] {
            store.change(|s| layout::undo(&mut s.home, HomeView::Accounts, before));
            assert_eq!(shown(&folder.open()), expected);
        }
        edit(&mut store, Change::Fold("a1".into()));
        edit(&mut store, Change::Reset);
        let again = folder.open();
        assert!(!Layout::read(&again.settings().home, HomeView::Accounts).is_folded("a1"));
        assert!(layout::damaged(&again.settings().home, HomeView::One), "each view on its own");
        let mut home = again.settings().home.clone();
        layout::change(&mut home, HomeView::One, &["a1"], &Change::Reset).unwrap();
        store.change(|s| s.home = home);
        assert!(!layout::damaged(&folder.open().settings().home, HomeView::One));
    }

    /// Only a choice is a choice, whatever else is in the file. Starting, and
    /// changing something else, writes nothing about the home page.
    #[test]
    fn a_chosen_home_view_stays_and_no_choice_is_the_new_one() {
        use crate::home::layout::{self, HomeView};

        let tiles = r#""accounts": {"tiles": [{"id": "proxy"}, {"id": "exit"}], "known": ["files"]}"#;
        for (n, (home, expected)) in [
            (String::new(), HomeView::Phone),
            (format!(r#", "home": {{{tiles}}}"#), HomeView::Phone),
            (format!(r#", "home": {{"view": "accounts", {tiles}}}"#), HomeView::Accounts),
            (format!(r#", "home": {{"view": "one", {tiles}}}"#), HomeView::One),
            (format!(r#", "home": {{"view": "all", {tiles}}}"#), HomeView::All),
            (format!(r#", "home": {{"view": "carousel", {tiles}}}"#), HomeView::Phone),
            (format!(r#", "home": {{"view": 5, {tiles}}}"#), HomeView::Phone),
            (r#", "home": "damaged""#.into(), HomeView::Phone),
        ]
        .into_iter()
        .enumerate()
        {
            let folder = Folder::new(&format!("view-{n}"));
            folder.write(FILE, &format!(r#"{{"version": 1, "theme": "dark"{home}}}"#));
            let before = folder.read(FILE)["home"].clone();
            let mut store = folder.open();
            assert_eq!((store.broken(), layout::view(&store.settings().home)), (None, expected), "{home}");
            store.change(|s| s.start_hidden = false);
            assert_eq!((store.not_saved(), &folder.read(FILE)["home"]), (None, &before), "{home}");
            // Choosing the new one leaves the tiles of the others.
            store.change(|s| layout::set_view(&mut s.home, HomeView::Phone));
            let again = folder.open();
            assert_eq!(layout::view(&again.settings().home), HomeView::Phone, "{home}");
            assert_eq!(again.settings().home["accounts"], before["accounts"], "{home}");
        }
    }

    #[test]
    fn a_new_look_of_a_newer_version_stays() {
        let folder = Folder::new("look");
        let saved = r#"{"version": 1, "mac_style": "newest", "transparency": "more", "window_back": "glass"}"#;
        folder.write(FILE, saved);
        let mut store = folder.open();
        let s = store.settings();
        assert_eq!((s.mac_style, s.transparency), (MacStyle::Auto, Transparency::System));
        assert_eq!(s.window_back, WindowBack::Auto);
        store.change(|s| s.transparency = Transparency::Off);
        let saved = folder.read(FILE);
        assert_eq!((&saved["mac_style"], &saved["transparency"]), (&json!("newest"), &json!("off")));
        assert_eq!(saved["window_back"], "glass");
        store.change(|s| s.window_back = WindowBack::MicaAlt);
        assert_eq!(folder.read(FILE)["window_back"], "micaalt");
        assert_eq!(folder.open().settings().window_back, WindowBack::MicaAlt);
    }

    #[test]
    fn the_frame_and_the_tint_of_a_newer_version_stay() {
        let folder = Folder::new("frame");
        let saved = r#"{"version": 1, "title_bar": "glass", "panel_tint": 170, "window_back": "system"}"#;
        folder.write(FILE, saved);
        let mut store = folder.open();
        let s = store.settings();
        assert_eq!((s.title_bar, s.panel_tint, s.panel_tint()), (TitleBar::Fluent, 170, 100));
        assert_eq!(s.window_back, WindowBack::System);
        store.change(|s| s.start_hidden = false);
        let saved = folder.read(FILE);
        assert_eq!((&saved["title_bar"], &saved["panel_tint"]), (&json!("glass"), &json!(170)));
        store.change(|s| (s.title_bar, s.panel_tint) = (TitleBar::System, 50));
        let again = folder.open();
        assert_eq!((again.settings().title_bar, again.settings().panel_tint()), (TitleBar::System, 50));
        // What is no number at all is the usual one.
        folder.write(FILE, r#"{"version": 1, "panel_tint": "much"}"#);
        assert_eq!(folder.open().settings().panel_tint(), 100);
        assert_eq!(Settings::default().panel_tint(), 100);
    }

    #[test]
    fn a_demo_writes_nothing() {
        let mut store = Store::memory();
        store.change(|s| s.theme = Theme::Dark);
        assert_eq!((store.settings().theme, store.not_saved()), (Theme::Dark, None));
        assert_eq!(store.replace(), Ok(None));
    }
}
