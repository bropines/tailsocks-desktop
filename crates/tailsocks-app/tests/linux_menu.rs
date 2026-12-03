//! `packaging/linux/menu.sh` with its own folders and pretended programs, so
//! nothing of the user's desktop is read or changed. No file manager runs.
#![cfg(unix)]

use std::fs;
use std::os::unix::fs::PermissionsExt;
use std::path::{Path, PathBuf};
use std::process::{Command, Output};

const ID: &str = "io.github.bropines.tailsocks-desktop";
const MANAGERS: [&str; 5] = ["nautilus", "nemo", "caja", "dolphin", "thunar"];

struct Home(PathBuf);

impl Home {
    /// The package is in a folder whose name is allowed but not simple.
    fn new(name: &str) -> Home {
        let home = std::env::temp_dir().join(format!("tailsocks-menu-{}-{name}", std::process::id()));
        fs::create_dir(&home).unwrap();
        let home = Home(home.canonicalize().unwrap());
        fs::create_dir_all(home.package()).unwrap();
        fs::create_dir_all(home.0.join("bin")).unwrap();
        let script = concat!(env!("CARGO_MANIFEST_DIR"), "/../../packaging/linux/menu.sh");
        fs::copy(script, home.package().join("menu.sh")).unwrap();
        fs::write(home.package().join("icon.png"), "picture").unwrap();
        // It writes its arguments, each with a zero at the end.
        home.program(&home.package().join("tailsocks-desktop"), "printf '%s\\0' \"$@\" > \"$0.args\"");
        home
    }

    fn package(&self) -> PathBuf {
        self.0.join("My it's & Загрузки/TailSocks 0.1")
    }

    fn program(&self, path: &Path, text: &str) {
        fs::write(path, format!("#!/bin/sh\n{text}\n")).unwrap();
        fs::set_permissions(path, fs::Permissions::from_mode(0o755)).unwrap();
    }

    fn install(&self, manager: &str) {
        self.program(&self.0.join("bin").join(manager), "exit 1");
    }

    fn menu(&self, what: &str, language: &str) -> Output {
        let mut menu = Command::new("/bin/sh");
        menu.arg(self.package().join("menu.sh")).arg(what).env_clear().env("HOME", &self.0).env("LANG", language);
        menu.env("PATH", format!("{}:/usr/bin:/bin", self.0.join("bin").display()));
        menu.env("XDG_CONFIG_HOME", "relative"); // it does not count
        menu.output().unwrap()
    }

    fn add(&self, language: &str) {
        let out = self.menu("add", language);
        assert!(out.status.success(), "{}", String::from_utf8_lossy(&out.stderr));
    }

    /// All files but those of the package and the pretended programs.
    fn files(&self) -> Vec<String> {
        fn walk(folder: &Path, all: &mut Vec<PathBuf>) {
            for entry in fs::read_dir(folder).unwrap().map(|entry| entry.unwrap().path()) {
                if entry.is_dir() { walk(&entry, all) } else { all.push(entry) }
            }
        }
        let mut all = Vec::new();
        for folder in [".local", ".config"].map(|name| self.0.join(name)) {
            if folder.exists() {
                walk(&folder, &mut all);
            }
        }
        let mut all: Vec<_> =
            all.iter().map(|path| path.strip_prefix(&self.0).unwrap().to_str().unwrap().to_owned()).collect();
        all.retain(|path| !path.ends_with("mimeinfo.cache"));
        all.sort();
        all
    }

    fn read(&self, file: &str) -> String {
        fs::read_to_string(self.0.join(file)).unwrap_or_else(|e| panic!("{file}: {e}"))
    }
}

impl Drop for Home {
    fn drop(&mut self) {
        let _ = fs::remove_dir_all(&self.0);
    }
}

fn own_entry() -> Vec<String> {
    vec![format!(".local/share/applications/{ID}.desktop"), format!(".local/share/icons/hicolor/256x256/apps/{ID}.png")]
}

/// What is added for the file managers.
fn entries(name: &str) -> Vec<String> {
    vec![
        format!(".config/caja/scripts/{name}"),
        format!(".local/share/Thunar/sendto/{ID}.desktop"),
        format!(".local/share/kio/servicemenus/{ID}.desktop"),
        format!(".local/share/nautilus/scripts/{name}"),
        format!(".local/share/nemo/scripts/{name}"),
    ]
}

fn sorted(all: &[Vec<String>]) -> Vec<String> {
    let mut all = all.concat();
    all.sort();
    all
}

#[test]
fn only_file_managers_that_are_installed_get_an_entry() {
    let home = Home::new("installed");
    home.add("en_US.UTF-8");
    assert_eq!(home.files(), sorted(&[own_entry()]));
    home.install("dolphin");
    home.add("en_US.UTF-8");
    let dolphin = format!(".local/share/kio/servicemenus/{ID}.desktop");
    assert_eq!(home.files(), sorted(&[own_entry(), vec![dolphin.clone()]]));
    let mode = fs::metadata(home.0.join(&dolphin)).unwrap().permissions().mode();
    assert_eq!(mode & 0o111, 0o111, "KDE ignores it otherwise");
}

#[test]
fn everything_is_removed_and_nothing_stays_in_another_language() {
    let home = Home::new("remove");
    MANAGERS.iter().for_each(|manager| home.install(manager));
    home.add("ru_RU.UTF-8");
    assert_eq!(home.files(), sorted(&[own_entry(), entries("Отправить через TailSocks")]));
    home.add("C");
    let all = sorted(&[own_entry(), entries("Send with TailSocks")]);
    assert_eq!(home.files(), all);
    home.add("C");
    assert_eq!(home.files(), all, "once more changes nothing");
    let program = home.package().join("tailsocks-desktop");
    for file in all.iter().filter(|file| file.ends_with(".desktop")) {
        let exec = home.read(file).lines().find_map(|line| line.strip_prefix("Exec=").map(str::to_owned)).unwrap();
        let end = if file.contains("applications") { "--link %u" } else { "--send %F" };
        assert_eq!(exec, format!("\"{}\" {end}", program.display()));
    }
    // Also after a file manager was removed, and whatever the language is.
    fs::remove_file(home.0.join("bin/nautilus")).unwrap();
    assert!(home.menu("remove", "ru_RU.UTF-8").status.success());
    assert_eq!(home.files(), Vec::<String>::new());
}

/// The names come from other people. Nothing of them is a command, an option
/// or two files.
#[test]
fn every_name_is_exactly_one_file() {
    let home = Home::new("names");
    ["nautilus", "nemo", "caja"].iter().for_each(|manager| home.install(manager));
    home.add("C");
    let folder = home.0.join("files");
    fs::create_dir(&folder).unwrap();
    let long = "я".repeat(120);
    let names = [
        "--demo",
        "--",
        "-n",
        "a b",
        " ",
        "it's",
        "\"quoted\"",
        "new\nline\n",
        "100%",
        "%F",
        "*",
        "~",
        "a;touch made",
        "$(touch made)",
        "`touch made`",
        "\\",
        &long,
    ];
    let scripts = entries("Send with TailSocks").into_iter().filter(|file| file.contains("/scripts/"));
    let mut count = 0;
    for script in scripts {
        count += 1;
        let status = Command::new(home.0.join(&script)).args(names).current_dir(&folder).status().unwrap();
        assert!(status.success(), "{script}");
        let args = fs::read(home.package().join("tailsocks-desktop.args")).unwrap();
        let args = String::from_utf8(args).unwrap();
        let args: Vec<&str> = args.strip_suffix('\0').unwrap().split('\0').collect();
        assert_eq!(args[0], "--send");
        assert_eq!(args[1..], names, "{script}");
        assert_eq!(fs::read_dir(&folder).unwrap().count(), 0, "{script}: a name was a command");
    }
    assert_eq!(count, 3);
}

#[test]
fn files_of_others_stay_and_nothing_is_added_then() {
    let home = Home::new("foreign");
    MANAGERS.iter().for_each(|manager| home.install(manager));
    let theirs = ".local/share/nautilus/scripts/Отправить через TailSocks";
    fs::create_dir_all(home.0.join(theirs).parent().unwrap()).unwrap();
    fs::write(home.0.join(theirs), "theirs").unwrap();
    let out = home.menu("add", "C");
    let why = String::from_utf8_lossy(&out.stderr).into_owned();
    assert!(!out.status.success() && why.contains("is not from menu.sh"), "{why}");
    assert_eq!(home.files(), [theirs]);

    // A link could lead to a file that has our name in it, or to anything.
    fs::remove_file(home.0.join(theirs)).unwrap();
    let target = home.0.join("target");
    fs::write(&target, ID).unwrap();
    std::os::unix::fs::symlink(&target, home.0.join(theirs)).unwrap();
    assert!(!home.menu("add", "C").status.success());
    let out = home.menu("remove", "C");
    assert!(out.status.success() && String::from_utf8_lossy(&out.stderr).contains("stays"));
    assert_eq!(home.files(), [theirs]);
    assert_eq!(fs::read_to_string(target).unwrap(), ID);
}

#[test]
fn a_path_that_could_be_a_command_is_refused() {
    for name in ["a$(touch made)", "a`id`", "a\"b", "a\\b", "a%b", "a\nb"] {
        let home = Home::new("path");
        home.install("nautilus");
        let other = home.0.join(name);
        fs::rename(home.package(), &other).unwrap();
        let mut menu = Command::new("/bin/sh");
        menu.arg(other.join("menu.sh")).arg("add").env_clear().env("HOME", &home.0);
        let out = menu.env("PATH", format!("{}:/usr/bin:/bin", home.0.join("bin").display())).output().unwrap();
        let why = String::from_utf8_lossy(&out.stderr).into_owned();
        assert!(!out.status.success() && why.contains("Move the folder"), "{name:?}: {why}");
        assert_eq!(home.files(), Vec::<String>::new(), "{name:?}");
    }
}
