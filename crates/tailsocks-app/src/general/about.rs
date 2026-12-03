//! What the app says about itself. Everything is in the program or in its
//! folder, so it needs no internet.

use std::path::{Path, PathBuf};

use tailsocks_backend::Build;

pub const VERSION: &str = env!("CARGO_PKG_VERSION");

/// This app. Only package.sh sets the time, the same for the layer.
pub fn build() -> Build {
    Build { version: VERSION.into(), time: option_env!("TAILSOCKS_BUILD").unwrap_or_default().into() }
}

/// Where the patches come from, as the build found it.
const CORE: &str = include_str!("../../../../patches/core.env");
const CHANGES: &str = include_str!("../../../../CHANGELOG.md");
const CHANGES_RU: &str = include_str!("../../../../CHANGELOG_RU.md");

/// A value of [`CORE`], such as `ANDROID_VERSION`.
pub fn core(name: &str) -> &'static str {
    CORE.lines().find_map(|l| l.strip_prefix(name)?.strip_prefix('=')).unwrap_or_default()
}

/// A version in the changelog.
#[derive(Debug, PartialEq)]
pub struct Release {
    /// Without brackets, or "Unreleased".
    pub version: String,
    pub date: String,
    pub lines: Vec<Line>,
}

#[derive(Debug, PartialEq)]
pub enum Line {
    /// Such as "Added".
    Group(String),
    Item(String),
    Text(String),
}

/// All releases, newest first.
pub fn changes(russian: bool) -> Vec<Release> {
    releases(if russian { CHANGES_RU } else { CHANGES })
}

/// Those that are new after an update from `seen`. This version's own changes
/// are under its number, or under "Unreleased" before its release.
pub fn changes_since(seen: &str, russian: bool) -> Vec<Release> {
    let mut all = changes(russian);
    let released = all.iter().any(|r| r.version == VERSION);
    all.retain(|r| if r.version == "Unreleased" { !released } else { is_newer(&r.version, seen) });
    all.retain(|r| !r.lines.is_empty());
    all
}

/// Understands only what the changelogs use.
fn releases(text: &str) -> Vec<Release> {
    let mut out: Vec<Release> = Vec::new();
    for line in text.lines().map(str::trim) {
        if let Some(title) = line.strip_prefix("## ") {
            let (version, date) = title.split_once(" - ").unwrap_or((title, ""));
            let version = version.trim_start_matches('[').trim_end_matches(']').to_owned();
            out.push(Release { version, date: date.into(), lines: Vec::new() });
        } else if let (Some(release), false) = (out.last_mut(), line.is_empty()) {
            release.lines.push(if let Some(group) = line.strip_prefix("### ") {
                Line::Group(group.into())
            } else if let Some(item) = line.strip_prefix("- ") {
                Line::Item(item.into())
            } else {
                Line::Text(line.into())
            });
        }
    }
    out
}

/// Such as 0.10.0 after 0.9.1. Two versions that differ only after a hyphen,
/// as betas do, both count as newer.
pub fn is_newer(version: &str, than: &str) -> bool {
    let numbers = |v: &str| -> Vec<u64> {
        let numbers = v.split(['-', '+']).next().unwrap_or_default();
        numbers.split('.').map(|n| n.parse().unwrap_or(0)).collect()
    };
    let (a, b) = (numbers(version), numbers(than));
    a > b || (a == b && version != than)
}

/// Where package.sh puts the licences of other software, next to `program` or
/// in the macOS bundle. `None` in a build without a package.
pub fn licenses_folder(program: &Path) -> Option<PathBuf> {
    let folder = program.parent()?;
    [folder.join("licenses"), folder.join("../Resources/licenses")].into_iter().find(|f| f.is_dir())
}

/// A program or a library with its licence texts.
#[derive(Clone, Debug, PartialEq)]
pub struct Component {
    /// Such as `rust/egui-0.37.0`.
    pub name: String,
    pub files: Vec<PathBuf>,
}

/// Every folder in `root` that has files, by name.
pub fn components(root: &Path) -> Result<Vec<Component>, String> {
    let mut out = Vec::new();
    let mut folders = vec![root.to_owned()];
    while let Some(folder) = folders.pop() {
        let error = |e: std::io::Error| format!("{}: {e}", folder.display());
        let mut files = Vec::new();
        for entry in std::fs::read_dir(&folder).map_err(error)? {
            let entry = entry.map_err(error)?;
            // A link could lead back here.
            if entry.file_type().map_err(error)?.is_dir() { &mut folders } else { &mut files }.push(entry.path());
        }
        if !files.is_empty() {
            files.sort();
            let name = folder.strip_prefix(root).unwrap_or(&folder);
            out.push(Component { name: name.to_string_lossy().replace('\\', "/"), files });
        }
    }
    out.sort_by(|a, b| a.name.cmp(&b.name));
    Ok(out)
}

/// The lines of all texts of a component. A file that cannot be read shows
/// why.
pub fn license_lines(component: &Component) -> Vec<String> {
    let mut out = Vec::new();
    for file in &component.files {
        if !out.is_empty() {
            out.extend([String::new(), "—".repeat(20), String::new()]);
        }
        match std::fs::read(file) {
            Ok(text) => out.extend(String::from_utf8_lossy(&text).lines().map(|l| l.replace('\t', "    "))),
            Err(e) => out.push(format!("{}: {e}", file.display())),
        }
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn knows_where_the_patches_come_from() {
        let version = core("ANDROID_VERSION");
        assert!(version.split('.').count() >= 3 && version.split('.').all(|n| n.parse::<u32>().is_ok()), "{version}");
        let commit = core("ANDROID_COMMIT");
        assert!(commit.len() == 40 && commit.chars().all(|c| c.is_ascii_hexdigit()), "{commit}");
        assert_eq!(core("ANDROID"), "", "only whole names");
    }

    /// The Russian changelog is a translation of the English one.
    #[test]
    fn both_changelogs_have_the_same_shape() {
        let shape = |russian| -> Vec<(String, String, String)> {
            let kinds = |r: &Release| {
                let kind = |l: &Line| match l {
                    Line::Group(_) => '#',
                    Line::Item(_) => '-',
                    Line::Text(_) => 't',
                };
                r.lines.iter().map(kind).collect()
            };
            changes(russian).into_iter().map(|r| (r.version.clone(), r.date.clone(), kinds(&r))).collect()
        };
        assert_eq!(shape(false), shape(true));
    }

    #[test]
    fn the_changelog_fits_this_version() {
        let all = changes(false);
        let newest = &all[0];
        assert!(newest.version == "Unreleased" || newest.version == VERSION, "{}", newest.version);
        for r in all.iter().skip_while(|r| r.version == "Unreleased") {
            // is_newer counts two versions that differ only after the hyphen
            // (alpha.1 and alpha.2) as newer both ways, so compare the numbers.
            let numbers = |v: &str| v.split(['-', '+']).next().unwrap_or_default().to_string();
            assert!(!is_newer(&numbers(&r.version), &numbers(VERSION)), "{} is not released yet", r.version);
            assert!(!r.date.is_empty(), "{} has no date", r.version);
        }
        assert!(!changes_since("0.0.1", false).is_empty() && !changes_since("0.0.1", true).is_empty());
        // The notes of the next release name the Android version.
        let named = newest.lines.iter().any(|l| matches!(l, Line::Item(t) if t.contains(core("ANDROID_VERSION"))));
        assert!(named, "{} does not name Android {}", newest.version, core("ANDROID_VERSION"));
        for text in [CHANGES, CHANGES_RU] {
            let shown = text.split_once("\n## ").unwrap().1;
            assert!(!shown.contains(['*', '`']) && !shown.contains("]("), "the app shows only plain text");
        }
    }

    #[test]
    fn reads_a_changelog() {
        let text = "# Title\n\nIntro\n- not this\n\n## [1.1.0] - 2026-02-01\n\nText.\n\n### Added\n\n- One: - two\n\n## [1.0.0]\n";
        let lines = vec![Line::Text("Text.".into()), Line::Group("Added".into()), Line::Item("One: - two".into())];
        assert_eq!(
            releases(text),
            [
                Release { version: "1.1.0".into(), date: "2026-02-01".into(), lines },
                Release { version: "1.0.0".into(), date: String::new(), lines: vec![] },
            ]
        );
    }

    #[test]
    fn compares_versions() {
        for (a, b) in [("0.10.0", "0.9.1"), ("1.0.0", "0.9"), ("1.0.0", ""), ("1.0.0", "1.0.0-beta.1")] {
            assert!(is_newer(a, b), "{a} after {b}");
        }
        for (a, b) in [("0.9.1", "0.10.0"), ("1.0.0", "1.0.0"), ("", "1.0.0"), ("1.0.0-beta.1", "1.0.1")] {
            assert!(!is_newer(a, b), "{a} after {b}");
        }
    }

    #[test]
    fn finds_the_licences() {
        let dir = std::env::temp_dir().join(format!("tailsocks-about-{}", std::process::id()));
        let bundle = dir.join("TailSocks.app/Contents");
        for folder in ["other", "TailSocks.app/Contents/MacOS", "TailSocks.app/Contents/Resources/licenses/go/x"] {
            std::fs::create_dir_all(dir.join(folder)).unwrap();
        }
        assert_eq!(licenses_folder(&dir.join("other/app")), None);
        let licenses = licenses_folder(&bundle.join("MacOS/app")).unwrap();
        std::fs::write(licenses.join("go/x/LICENSE"), "a\n\tb").unwrap();
        std::fs::write(licenses.join("go/x/NOTICE"), b"\xff").unwrap();
        std::fs::write(licenses.join("go/LICENSE"), "").unwrap();
        let found = components(&licenses).unwrap();
        let names: Vec<_> = found.iter().map(|c| (c.name.as_str(), c.files.len())).collect();
        assert_eq!(names, [("go", 1), ("go/x", 2)]);
        let lines = license_lines(&found[1]);
        assert_eq!((lines[1].as_str(), lines.last().unwrap().as_str()), ("    b", "\u{fffd}"));

        std::fs::create_dir_all(dir.join("licenses")).unwrap();
        assert_eq!(licenses_folder(&dir.join("app")), Some(dir.join("licenses")));
        std::fs::remove_dir_all(&dir).unwrap();
        assert!(components(&licenses).is_err());
        assert!(license_lines(&found[0])[0].contains("LICENSE"), "it says what is missing");
    }
}
