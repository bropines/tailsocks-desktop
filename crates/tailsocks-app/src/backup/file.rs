//! The file itself. Reading one changes nothing, and a file that is wrong in
//! any known place is refused as a whole.

use std::fs::{self, OpenOptions};
use std::io::{self, Read, Write};
use std::path::{Path, PathBuf};

use serde_json::{Map, Value, json};
use tailsocks_backend::Account;

use super::fields::{self, ACCOUNT, APP, Field, Kind, Private, Values};
use crate::general::General;
use crate::general::about::VERSION;
use crate::i18n::I18n;

/// What the file is offered to be called.
pub const NAME: &str = "tailsocks-settings.json";
const TYPE: &str = "tailsocks-desktop-settings";
const FORMAT: u64 = 1;

/// Of the file, in bytes.
const MAX_SIZE: u64 = 256 << 10;
const MAX_ACCOUNTS: usize = 50;
/// Of an account's name, in characters.
const MAX_NAME: usize = 200;

#[derive(Default)]
pub struct File {
    /// Of the TailSocks that has written it, as it says.
    pub version: String,
    pub app: Values,
    pub accounts: Vec<Saved>,
    /// The places of what is not known here, and is left out.
    pub unknown: Vec<String>,
    /// The layouts that cannot be read. Only they are left out: nothing else
    /// depends on them, and they protect nothing.
    pub broken: Vec<&'static Field>,
}

#[derive(Default)]
pub struct Saved {
    /// Empty if it is not in the file.
    pub name: String,
    pub settings: Values,
}

/// Why a file is refused. Nothing in it comes from the file's own texts.
#[derive(Clone, Debug, PartialEq)]
pub enum Wrong {
    /// The system's reason.
    Unreadable(String),
    /// For example a folder or a pipe, which may never end.
    NoFile,
    TooLarge,
    /// It is no JSON, for this reason.
    Damaged(String),
    OtherType,
    Newer(u64),
    /// The known place of a wrong value.
    Value(String),
    TooMany,
}

impl Wrong {
    pub fn text(&self, i18n: &I18n) -> String {
        match self {
            Wrong::Unreadable(why) => why.clone(),
            Wrong::NoFile => i18n.t("backup-wrong-no-file"),
            Wrong::TooLarge => i18n.t("backup-wrong-large"),
            Wrong::Damaged(why) => i18n.tf("backup-wrong-damaged", &[("reason", why.as_str().into())]),
            Wrong::OtherType => i18n.t("backup-wrong-type"),
            Wrong::Newer(format) => i18n.tf("backup-wrong-newer", &[("format", format.to_string().into())]),
            Wrong::Value(place) => i18n.tf("backup-wrong-value", &[("place", place.as_str().into())]),
            Wrong::TooMany => i18n.tf("backup-wrong-many", &[("count", (MAX_ACCOUNTS as i64).into())]),
        }
    }
}

/// A text from a file or of an account, in one line and not too long. What
/// could change how the rest of the line looks is left out.
pub fn short(text: &str, most: usize) -> String {
    let hidden = |c: char| {
        matches!(c, '\u{ad}' | '\u{61c}' | '\u{200b}'..='\u{200f}' | '\u{2028}'..='\u{202e}')
            || matches!(c, '\u{2060}'..='\u{206f}' | '\u{feff}')
    };
    let mut all = text.chars().filter(|c| !hidden(*c)).map(|c| if c.is_control() { ' ' } else { c });
    let mut out: String = all.by_ref().take(most).collect();
    if all.next().is_some() {
        out.push('…');
    }
    out
}

fn object(value: Value, place: &str) -> Result<Map<String, Value>, Wrong> {
    match value {
        Value::Object(all) => Ok(all),
        _ => Err(Wrong::Value(place.into())),
    }
}

fn values(value: Value, known: &'static [Field], place: &str, unknown: &mut Vec<String>) -> Result<Values, Wrong> {
    let mut all = object(value, place)?;
    let mut out = Vec::new();
    for field in known {
        let Some(value) = all.remove(field.key) else { continue };
        if !field.accepts(&value) {
            return Err(Wrong::Value(format!("{place}.{}", field.key)));
        }
        out.push((field, value));
    }
    unknown.extend(all.into_iter().map(|(name, _)| format!("{place}.{name}")));
    Ok(out)
}

pub fn parse(text: &[u8]) -> Result<File, Wrong> {
    if text.len() as u64 > MAX_SIZE {
        return Err(Wrong::TooLarge);
    }
    let all: Value = serde_json::from_slice(text).map_err(|e| Wrong::Damaged(e.to_string()))?;
    let Value::Object(mut all) = all else { return Err(Wrong::OtherType) };
    if all.remove("type").as_ref().and_then(Value::as_str) != Some(TYPE) {
        return Err(Wrong::OtherType);
    }
    match all.remove("format").as_ref().and_then(Value::as_u64) {
        Some(FORMAT) => {}
        Some(newer) if newer > FORMAT => return Err(Wrong::Newer(newer)),
        _ => return Err(Wrong::Value("format".into())),
    }
    let mut file = File::default();
    match all.remove("app_version") {
        Some(Value::String(version)) => file.version = version,
        _ => return Err(Wrong::Value("app_version".into())),
    }
    if let Some(app) = all.remove("app") {
        let mut app = object(app, "app")?;
        for field in APP.iter().filter(|field| matches!(field.kind, Kind::Layout(_))) {
            if app.get(field.key).is_some_and(|value| !field.accepts(value)) {
                app.remove(field.key);
                file.broken.push(field);
            }
        }
        file.app = values(app.into(), APP, "app", &mut file.unknown)?;
    }
    let accounts = match all.remove("accounts") {
        None => Vec::new(),
        Some(Value::Array(accounts)) => accounts,
        Some(_) => return Err(Wrong::Value("accounts".into())),
    };
    if accounts.len() > MAX_ACCOUNTS {
        return Err(Wrong::TooMany);
    }
    for (n, account) in accounts.into_iter().enumerate() {
        let place = format!("accounts[{n}]");
        let mut account = object(account, &place)?;
        let mut saved = Saved::default();
        match account.remove("name") {
            None => {}
            Some(Value::String(name)) if name.chars().count() <= MAX_NAME => saved.name = name,
            Some(_) => return Err(Wrong::Value(format!("{place}.name"))),
        }
        if let Some(settings) = account.remove("settings") {
            saved.settings = values(settings, ACCOUNT, &format!("{place}.settings"), &mut file.unknown)?;
        }
        file.unknown.extend(account.into_iter().map(|(name, _)| format!("{place}.{name}")));
        file.accounts.push(saved);
    }
    file.unknown.extend(all.into_iter().map(|(name, _)| name));
    Ok(file)
}

/// It may take a while, for example from another computer.
pub fn read(path: &Path) -> Result<File, Wrong> {
    let failed = |e: io::Error| Wrong::Unreadable(e.to_string());
    if !fs::metadata(path).map_err(failed)?.is_file() {
        return Err(Wrong::NoFile);
    }
    let mut text = Vec::new();
    // One more, so that a file that is too large is noticed.
    fs::File::open(path).map_err(failed)?.take(MAX_SIZE + 1).read_to_end(&mut text).map_err(failed)?;
    parse(&text)
}

/// What an account has that cannot be in the file, because it is not known.
pub fn missing(account: &Account) -> Vec<&'static Field> {
    ACCOUNT.iter().filter(|field| !field.now(account).is_ok_and(|value| field.accepts(&value))).collect()
}

/// The text of a file. Of what is private there is only what is wanted.
pub fn write(general: &General, accounts: &[Account], wanted: &[Private]) -> String {
    let is_wanted = |field: &Field| field.private.is_none_or(|private| wanted.contains(&private));
    let map = |values: Values| -> Map<String, Value> {
        values.into_iter().map(|(field, value)| (field.key.to_owned(), value)).collect()
    };
    let account = |account: &Account| {
        let known = ACCOUNT.iter().filter(|field| is_wanted(field));
        let known = known.filter_map(|field| Some((field, field.now(account).ok()?)));
        let mut out = json!({ "settings": map(known.filter(|(field, value)| field.accepts(value)).collect()) });
        if wanted.contains(&Private::Names) {
            out["name"] = account.name.chars().take(MAX_NAME).collect::<String>().into();
        }
        out
    };
    let all = json!({
        "type": TYPE,
        "format": FORMAT,
        "app_version": VERSION,
        "app": map(fields::to_export(general)),
        "accounts": accounts.iter().map(account).collect::<Vec<_>>(),
    });
    format!("{all:#}\n")
}

/// Replaces what was there in one step: the dialog has asked about that. A
/// file that is only half there is never left under its name.
pub fn save(path: &Path, content: impl AsRef<[u8]>) -> io::Result<PathBuf> {
    // It may be a link to another folder, which then stays one.
    let file = fs::canonicalize(path).unwrap_or_else(|_| path.to_owned());
    let name = file.file_name().ok_or(io::ErrorKind::InvalidInput)?.to_string_lossy();
    let new = file.with_file_name(format!(".{name}.{}.new", std::process::id()));
    let mut options = OpenOptions::new();
    options.write(true).create_new(true);
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
    let mut out = options.open(&new)?; // if it is there, it is not ours
    let written = out.write_all(content.as_ref()).and_then(|()| out.sync_all());
    drop(out); // Windows cannot rename it before
    let saved = written.and_then(|()| fs::rename(&new, &file));
    if saved.is_err() {
        let _ = fs::remove_file(&new);
    }
    saved.map(|()| path.to_owned())
}

#[cfg(test)]
mod tests {
    use tailsocks_backend::Node;
    use tailsocks_backend::protocol::{Options, Sharing};

    use super::super::testing::{NOTHING, account, general};
    use super::*;
    use crate::home::layout::{Change as Arrange, HomeView};

    const ALL: [Private; 4] = [Private::Names, Private::Networks, Private::Dns, Private::Proxy];

    fn wrong(value: Value) -> Wrong {
        parse(value.to_string().as_bytes()).err().expect("it is refused")
    }

    fn with(key: &str, value: Value) -> Value {
        let mut all = json!({ "type": TYPE, "format": FORMAT, "app_version": "1.2.3" });
        all[key] = value;
        all
    }

    /// An account with everything that must not be in the file.
    fn secret() -> Account {
        let mut secret = account("a-secret-id", "Secret name");
        secret.control_url = "https://headscale.secret.example".into();
        (secret.socks_addr, secret.http_addr) = ("127.0.0.1:41001".into(), "127.0.0.1:41002".into());
        (secret.user, secret.exit_node) = ("user@secret.example".into(), "nSecretExit".into());
        secret.login_url = "https://login.secret.example".into();
        secret.prefs.as_mut().unwrap().hostname = "secret-host".into();
        secret.node = Some(Node { name: "secret-node".into(), ..Node::default() });
        secret.peers = vec![Node { name: "secret-peer".into(), ..Node::default() }];
        let reason = "/home/secret-folder".into();
        secret.sharing = Some(Sharing { on: true, served: 1, problem: "share_failed".into(), reason });
        secret.options = Options {
            proxy_auth: true,
            control_proxy: "socks5://secretname@10.9.8.7:1080".into(),
            control_proxy_password: true,
            dns_servers: "10.9.8.6".into(),
            kill_switch_allow: "10.9.0.0/16".into(),
            ..Options::default()
        };
        secret
    }

    #[test]
    fn a_file_has_no_secrets_and_only_the_private_parts_that_are_wanted() {
        let text = write(&general(), &[secret()], &[]);
        for hidden in ["ecret", "10.9.", "4100", "proxy_auth", "hostname", "nExit", "seen", "sharing"] {
            assert!(!text.contains(hidden), "{hidden} is in {text}");
        }
        for (wanted, shown) in ALL.into_iter().zip(["Secret name", "10.9.0.0/16", "10.9.8.6", "10.9.8.7:1080"]) {
            let text = write(&general(), &[secret()], &[wanted]);
            let found = ["Secret name", "10.9.0.0/16", "\"10.9.8.6\"", "10.9.8.7:1080"];
            assert!(text.contains(shown), "{wanted:?}: {text}");
            assert_eq!(found.iter().filter(|found| text.contains(*found)).count(), 1, "{wanted:?}: {text}");
        }
        let text = write(&general(), &[secret()], &ALL);
        for hidden in ["secretname", "secret.example", "secret-", "a-secret-id", "nSecretExit", "4100", "sharing"] {
            assert!(!text.contains(hidden), "{hidden} is in {text}");
        }
    }

    #[test]
    fn only_a_chosen_channel_is_written_and_an_import_still_takes_it() {
        use super::super::{apply, plan};

        let channel = |general: &General| {
            let file = parse(write(general, &[], &[]).as_bytes()).unwrap();
            file.app.into_iter().find(|(field, _)| field.key == "update_betas").map(|(_, value)| value)
        };
        let here = general();
        let default = here.settings().updates.betas;
        assert_eq!(channel(&here), None, "it is only the default");
        here.change(|s| s.show_news = !s.show_news);
        assert_eq!(channel(&here), None);
        here.change(|s| s.updates.betas = !default);
        assert_eq!(channel(&here), Some(json!(!default)));
        let file = parse(write(&here, &[], &[]).as_bytes()).unwrap();
        here.change(|s| s.updates.betas = default);
        assert_eq!(channel(&here), Some(json!(default)), "the default can be a choice too");

        let other = general();
        let changes = plan::of_app(&file.app, &other, &NOTHING);
        assert!(changes.iter().any(|change| change.field.key == "update_betas"));
        apply::app(&other, &eframe::egui::Context::default(), &[], &changes);
        assert_eq!(other.settings().updates.betas, !default);
        assert_eq!(channel(&other), Some(json!(!default)), "now it is chosen there");
    }

    /// An import lists such a switch like any other change, and only what was
    /// left in the list is turned on.
    #[test]
    fn an_experimental_feature_is_never_turned_on_unseen() {
        use super::super::{apply, plan};
        use crate::experimental::GROUPS;

        let (here, other) = (general(), general());
        here.change(|s| GROUPS.iter().for_each(|group| s.experimental.set(group.feature, true)));
        let file = parse(write(&here, &[], &[]).as_bytes()).unwrap();
        let changes = plan::of_app(&file.app, &other, &NOTHING);
        assert!(other.settings().experimental == Default::default(), "reading it changes nothing");
        for group in GROUPS.iter().filter(|group| group.ready) {
            let listed = changes.iter().filter(|change| change.field.title == group.title).count();
            assert_eq!(listed, 1, "{}", group.id);
        }
        let ctx = eframe::egui::Context::default();
        let share = |change: &plan::Change| change.field.title == "exp-share";
        let rest: Vec<_> = changes.iter().filter(|change| !share(change)).cloned().collect();
        apply::app(&other, &ctx, &[], &rest);
        for group in GROUPS.iter() {
            let on = other.settings().experimental.is_on(group.feature);
            assert_eq!(on, group.ready && group.title != "exp-share", "{}", group.id);
        }
    }

    #[test]
    fn what_was_written_can_be_read() {
        let general = general();
        let betas = general.settings().updates.betas;
        // So these are written too.
        general.change(|s| s.updates.betas = !betas);
        HomeView::ALL.iter().for_each(|view| _ = general.change_home(*view, &[], &Arrange::Columns(2)).unwrap());
        let (home, mut stopped) = (secret(), account("a2", "Other"));
        stopped.process = tailsocks_backend::Process::Stopped;
        let file = parse(write(&general, &[home.clone(), stopped.clone()], &ALL).as_bytes()).unwrap();
        assert_eq!((file.version.as_str(), file.unknown.len(), file.accounts.len()), (VERSION, 0, 2));
        let plain = |values: &Values| values.iter().map(|(f, v)| (f.key, v.clone())).collect::<Vec<_>>();
        assert_eq!(plain(&file.app), plain(&fields::of_app(&general)));
        let saved = &file.accounts[0];
        assert_eq!((saved.name.as_str(), saved.settings.len()), ("Secret name", ACCOUNT.len()));
        assert!(saved.settings.iter().all(|(field, value)| field.now(&home).as_ref() == Ok(value)));
        assert!(missing(&home).is_empty());
        let missing: Vec<_> = missing(&stopped).iter().map(|field| field.key).collect();
        assert_eq!(missing, ["exit_node_lan", "shields_up", "accept_routes", "tailnet_dns_off"]);
        assert_eq!(file.accounts[1].settings.len(), ACCOUNT.len() - missing.len());
    }

    #[test]
    fn wrong_files_are_refused_as_a_whole() {
        assert!(matches!(parse(b""), Err(Wrong::Damaged(_))));
        assert!(matches!(parse(&[0xff, 0xfe]), Err(Wrong::Damaged(_))));
        assert!(matches!(parse("[".repeat(1000).as_bytes()), Err(Wrong::Damaged(_))), "it is too deep");
        let whole = write(&general(), &[], &[]);
        assert!(matches!(parse(&whole.as_bytes()[..whole.len() / 2]), Err(Wrong::Damaged(_))));
        assert!(matches!(parse(&vec![b' '; MAX_SIZE as usize + 1]), Err(Wrong::TooLarge)));
        assert_eq!(wrong(json!([])), Wrong::OtherType);
        assert_eq!(wrong(json!({ "manifest": {}, "settings": {} })), Wrong::OtherType, "from Android");
        assert_eq!(wrong(with("type", json!("other"))), Wrong::OtherType);
        assert_eq!(wrong(with("format", json!(2))), Wrong::Newer(2));
        for format in [json!(0), json!("1"), json!(1.5), Value::Null] {
            assert_eq!(wrong(with("format", format)), Wrong::Value("format".into()));
        }
        for key in ["app_version", "app", "accounts"] {
            assert_eq!(wrong(with(key, json!(1))), Wrong::Value(key.into()));
        }
        assert_eq!(wrong(with("app", json!({ "theme": "dark", "scale": 95 }))), Wrong::Value("app.scale".into()));
        let account = |account: Value| wrong(with("accounts", json!([{}, account])));
        let place = |name: &str| Wrong::Value(format!("accounts[1]{name}"));
        assert_eq!(account(json!("a")), place(""));
        assert_eq!(account(json!({ "name": 1 })), place(".name"));
        assert_eq!(account(json!({ "name": "x".repeat(MAX_NAME + 1) })), place(".name"));
        assert_eq!(account(json!({ "settings": { "strict": "yes" } })), place(".settings.strict"));
        let password = json!({ "settings": { "control_proxy": "http://n:word@host:1" } });
        assert_eq!(account(password), place(".settings.control_proxy"));
        assert_eq!(wrong(with("accounts", json!(vec![json!({}); MAX_ACCOUNTS + 1]))), Wrong::TooMany);
    }

    #[test]
    fn a_layout_gets_into_the_file_without_the_ids_of_accounts() {
        let (general, ids) = (general(), ["0a1b2c3d4e5f", "abcdefabcdef"]);
        for view in HomeView::ALL {
            let id = if view == HomeView::All { format!("devices@{}", ids[1]) } else { "devices".to_owned() };
            general.change_home(view, &ids, &Arrange::Hide(view.lists()[0], id)).unwrap();
            general.change_home(view, &ids, &Arrange::Account(ids[1].into(), ids[0].into())).unwrap();
            general.change_home(view, &ids, &Arrange::Fold(ids[0].into())).unwrap();
            general.change(|s| {
                let tiles = s.home[view.id()]["tiles"].as_array_mut().unwrap();
                for id in [ids[1].to_owned(), format!("later-{}", ids[1]), format!("later@{}", ids[0])] {
                    tiles.push(json!({ "id": id, "wide": true, "account": ids[0] }));
                }
            });
        }
        let stored = general.settings().home.to_string();
        assert!(ids.iter().all(|id| stored.contains(id)), "CONTROL: {stored}");
        let text = write(&general, &[account(ids[0], "Home"), account(ids[1], "Work")], &ALL);
        assert!(ids.iter().all(|id| !text.contains(id)), "{text}");
        assert_eq!(text.matches("\"home_layout_").count(), HomeView::ALL.len(), "{text}");
        assert!(text.contains("later@+"), "CONTROL: a tile of a newer version is there: {text}");
    }

    /// The rest of the file can still be used, and the layout is named.
    #[test]
    fn a_broken_layout_is_left_out_alone() {
        let app = json!({ "home_layout_one": "columns=9", "home_layout_phone": "columns=2", "theme": "dark" });
        let file = parse(with("app", app).to_string().as_bytes()).unwrap();
        assert_eq!(file.app.iter().map(|(f, _)| f.key).collect::<Vec<_>>(), ["theme", "home_layout_phone"]);
        assert_eq!(file.broken.iter().map(|f| f.key).collect::<Vec<_>>(), ["home_layout_one"]);
        assert!(file.unknown.is_empty());
        for wrong in [json!(1), Value::Null, json!("columns=0;tiles=exit@0a1b2c3d4e5f")] {
            let file = parse(with("app", json!({ "home_layout_all": wrong })).to_string().as_bytes()).unwrap();
            assert_eq!((file.app.len(), file.broken.len()), (0, 1));
        }
        let general = general();
        general.change(|s| s.home = json!({ "one": { "tiles": 1 }, "all": { "columns": 2 } }));
        assert_eq!(fields::broken(&general).iter().map(|f| f.key).collect::<Vec<_>>(), ["home_layout_one"]);
        let text = write(&general, &[], &[]);
        assert!(text.contains("home_layout_all") && !text.contains("home_layout_one"), "{text}");
    }

    /// Ports too: no import can change them.
    #[test]
    fn what_is_not_known_is_left_out_and_said() {
        let sharing = json!({ "on": true });
        let account = json!({ "id": "a1", "settings": { "strict": true, "socks_port": 1055 }, "sharing": sharing });
        let mut all = with("accounts", json!([account]));
        all["app"] = json!({ "seen": {} });
        all["more"] = json!(1);
        let file = parse(all.to_string().as_bytes()).unwrap();
        assert_eq!(
            file.unknown,
            ["app.seen", "accounts[0].settings.socks_port", "accounts[0].id", "accounts[0].sharing", "more"]
        );
        assert_eq!(file.accounts[0].settings.iter().map(|(f, _)| f.key).collect::<Vec<_>>(), ["strict"]);
        assert!(APP.iter().chain(ACCOUNT).all(|f| !["socks_port", "http_port", "socks_addr"].contains(&f.key)));
    }

    #[test]
    fn texts_are_one_short_line() {
        assert_eq!(short("a\nb\u{202e}c", 10), "a bc");
        assert_eq!((short("abc", 3), short("abcd", 3)), ("abc".into(), "abc…".into()));
        for i18n in ["en", "ru"].map(|language| I18n::new(Some(language))) {
            let reason = || "reason".to_owned();
            for wrong in [Wrong::Unreadable(reason()), Wrong::Damaged(reason()), Wrong::Value(reason())] {
                assert!(wrong.text(&i18n).contains("reason"));
            }
            for wrong in [Wrong::NoFile, Wrong::TooLarge, Wrong::OtherType, Wrong::Newer(2), Wrong::TooMany] {
                assert!(!wrong.text(&i18n).contains("backup-"), "{wrong:?}");
            }
        }
    }

    #[test]
    fn saves_in_one_step_and_reads_only_files() {
        let folder = std::env::temp_dir().join(format!("tailsocks-backup-{}", std::process::id()));
        fs::create_dir_all(&folder).unwrap();
        let path = folder.join(NAME);
        for text in ["first", &write(&general(), &[], &[])] {
            assert_eq!(save(&path, text).unwrap(), path);
            assert_eq!(fs::read_to_string(&path).unwrap(), text);
            assert_eq!(fs::read_dir(&folder).unwrap().count(), 1, "nothing else is left");
        }
        let chosen = APP.len() - 1 - HomeView::ALL.len();
        assert!(read(&path).is_ok_and(|file| file.app.len() == chosen), "all but the channel and the layouts");
        assert!(matches!(read(&folder), Err(Wrong::NoFile)));
        assert!(matches!(read(&folder.join("none")), Err(Wrong::Unreadable(_))));
        assert!(save(&folder.join("none").join(NAME), "").is_err());
        // What is not ours is not touched, and the old file stays.
        let others = folder.join(format!(".{NAME}.{}.new", std::process::id()));
        fs::write(&others, "theirs").unwrap();
        assert!(save(&path, "new").is_err());
        assert!(fs::read_to_string(&others).unwrap() == "theirs" && read(&path).is_ok());
        fs::write(&path, vec![b' '; MAX_SIZE as usize + 10]).unwrap();
        assert!(matches!(read(&path), Err(Wrong::TooLarge)));
        fs::remove_dir_all(folder).unwrap();
    }
}
