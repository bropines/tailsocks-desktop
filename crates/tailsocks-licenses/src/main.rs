//! Copies the licence texts of everything from Rust that is in the app:
//!
//! ```text
//! tailsocks-licenses TARGET FOLDER
//! ```
//!
//! `TARGET` is a Rust target, such as aarch64-apple-darwin. Every crate gets
//! its own folder in `FOLDER`. A crate without a text is an error.
//!
//! It only reads `Cargo.lock` and what cargo has already downloaded, and it
//! never uses the network. `cargo tree` says which crates are linked into the
//! program on that system, with the features that are on there. Build scripts,
//! procedural macros and tests are not. `cargo metadata` says where they are.

use std::collections::{BTreeMap, BTreeSet};
use std::fs;
use std::path::{Path, PathBuf};
use std::process::Command;

use serde_json::Value;

const APP: &str = "tailsocks-app";
/// The workspace. Cargo sets CARGO_MANIFEST_DIR when it runs the program, so
/// that comes first: a cached build (sccache) may carry the path of another,
/// since deleted, worktree in the compiled-in value.
fn workspace() -> PathBuf {
    let dir =
        std::env::var_os("CARGO_MANIFEST_DIR").map_or_else(|| PathBuf::from(env!("CARGO_MANIFEST_DIR")), PathBuf::from);
    dir.join("../..")
}

/// Crates that are published without their text: the licence as their manifest
/// says, the file in `texts` that we use, and their names. Where there is a
/// choice, it is Apache-2.0, whose text is the same for everyone. If the
/// licence of such a crate changes, this fails, and a person has to look.
///
/// `Apache-2.0.txt` is from eframe and `BSL-1.0.txt` from ryu, both unchanged.
/// `MIT-objc2.txt` says itself what it is. The other files are for [`OFL`].
const TEXTS: &[(&str, &str, &[&str])] = &[
    (
        "MIT OR Apache-2.0",
        "Apache-2.0.txt",
        &[
            "accesskit",
            "ecolor",
            "egui",
            "egui-winit",
            "egui_glow",
            "emath",
            "epaint",
            "mac-usernotifications",
            "profiling",
        ],
    ),
    (FONTS, "Apache-2.0.txt", &["epaint_default_fonts"]),
    ("Apache-2.0 OR MIT", "Apache-2.0.txt", &["fluent-langneg"]),
    ("Apache-2.0/MIT", "Apache-2.0.txt", &["intl_pluralrules"]),
    (
        "Zlib OR Apache-2.0 OR MIT",
        "Apache-2.0.txt",
        &[
            "dispatch2",
            "objc2-app-kit",
            "objc2-core-foundation",
            "objc2-core-graphics",
            "objc2-core-location",
            "objc2-uniform-type-identifiers",
            "objc2-user-notifications",
        ],
    ),
    (
        "MIT",
        "MIT-objc2.txt",
        &["block2", "dispatch", "objc-sys", "objc2", "objc2-app-kit", "objc2-encode", "objc2-foundation"],
    ),
    ("BSL-1.0", "BSL-1.0.txt", &["clipboard-win"]),
];

/// Fonts inside a program with the SIL Open Font License, whose copyright is
/// only in the font: the crate, the font, and the file in `texts` with the
/// notice and the licence. Each line of the notice must be in the font, so a
/// changed font fails, and a person has to look. The licence in them is
/// `OFL.txt` of epaint_default_fonts, unchanged.
///
/// Read all crates for `include_bytes!` when a dependency changes: nothing
/// here finds a new font.
const OFL: &[(&str, &str, &str)] = &[
    ("epaint_default_fonts", "fonts/NotoEmoji-Regular.ttf", "NotoEmoji-OFL.txt"),
    // winit has it on Linux for the title bar, see wayland-csd-adwaita.
    ("sctk-adwaita", "src/title/Cantarell-Regular.ttf", "Cantarell-OFL.txt"),
];

const FONTS: &str = "(MIT OR Apache-2.0) AND OFL-1.1 AND Ubuntu-font-1.0";

#[derive(Clone, Debug, PartialEq)]
struct Package {
    name: String,
    version: String,
    license: String,
    license_file: Option<PathBuf>,
    folder: PathBuf,
}

fn run(program: &str, args: &[&str]) -> Result<String, String> {
    let command = format!("{program} {}", args.join(" "));
    let out = Command::new(program).args(args).current_dir(workspace()).output();
    let out = out.map_err(|e| format!("cannot run {command}: {e}"))?;
    if !out.status.success() {
        return Err(format!("{command}: {}", String::from_utf8_lossy(&out.stderr).trim()));
    }
    String::from_utf8(out.stdout).map_err(|e| format!("{command}: {e}"))
}

/// Names and versions from lines such as `egui v0.37.0 (https://…)`.
fn linked(tree: &str) -> Result<BTreeSet<(String, String)>, String> {
    let line = |l: &str| {
        let mut words = l.split(' ');
        let (name, version) = (words.next()?, words.next()?.strip_prefix('v')?);
        Some((name.to_owned(), version.to_owned()))
    };
    tree.lines().filter(|l| !l.is_empty()).map(|l| line(l).ok_or(format!("cargo tree: {l:?}"))).collect()
}

/// `None` is a crate of this workspace, which is our own.
fn packages(metadata: &Value) -> Option<BTreeMap<(String, String), Option<Package>>> {
    let mut out = BTreeMap::new();
    for p in metadata["packages"].as_array()? {
        let folder = Path::new(p["manifest_path"].as_str()?).parent()?;
        let (name, version) = (p["name"].as_str()?.to_owned(), p["version"].as_str()?.to_owned());
        let package = Package {
            name: name.clone(),
            version: version.clone(),
            license: p["license"].as_str().unwrap_or_default().into(),
            license_file: p["license_file"].as_str().map(|f| folder.join(f)),
            folder: folder.into(),
        };
        out.insert((name, version), (!p["source"].is_null()).then_some(package));
    }
    Some(out)
}

/// What is linked into the app on `target`, without our own crates.
fn collect(target: &str) -> Result<Vec<Package>, String> {
    let offline = ["--locked", "--offline"];
    let tree = ["tree", "--package", APP, "--edges", "normal,no-proc-macro", "--target", target];
    let format = ["--prefix", "none", "--no-dedupe", "--format", "{p}"];
    let tree = run("cargo", &[&tree[..], &format, &offline].concat())?;
    let metadata = ["metadata", "--format-version", "1", "--filter-platform", target];
    let metadata = run("cargo", &[&metadata[..], &offline].concat())?;
    let metadata: Value = serde_json::from_str(&metadata).map_err(|e| format!("cargo metadata: {e}"))?;
    let mut packages = packages(&metadata).ok_or("cargo metadata has another format")?;
    let mut out = Vec::new();
    for key in linked(&tree)? {
        match packages.remove(&key) {
            Some(package) => out.extend(package),
            None => return Err(format!("cargo metadata does not know {} {}", key.0, key.1)),
        }
    }
    Ok(out)
}

fn begins(file: &Path, prefixes: &[&str]) -> bool {
    let name = file.file_name().unwrap_or_default().to_string_lossy().to_ascii_uppercase();
    prefixes.iter().any(|p| name.starts_with(p))
}

/// The files of `folder`, sorted.
fn files(folder: &Path) -> Result<Vec<PathBuf>, String> {
    let error = |e: std::io::Error| format!("{}: {e}", folder.display());
    let mut out = Vec::new();
    for entry in fs::read_dir(folder).map_err(error)? {
        let path = entry.map_err(error)?.path();
        if path.is_file() {
            out.push(path);
        }
    }
    out.sort();
    Ok(out)
}

/// The files with the licence texts of `p`.
fn texts(p: &Package) -> Result<Vec<PathBuf>, String> {
    let licenses = ["LICENSE", "LICENCE", "COPYING", "COPYRIGHT", "UNLICENSE"];
    let notices = ["NOTICE", "PATENTS"];
    let mut out = files(&p.folder)?;
    out.retain(|f| begins(f, &licenses));
    if let Some(file) = &p.license_file {
        if !file.is_file() {
            return Err(format!("{} {} has no {}", p.name, p.version, file.display()));
        }
        if !out.contains(file) {
            out.push(file.clone());
        }
    }
    if out.is_empty()
        && let Some((_, file, _)) =
            TEXTS.iter().find(|(license, _, names)| *license == p.license && names.contains(&p.name.as_str()))
    {
        out.push(Path::new(env!("CARGO_MANIFEST_DIR")).join("texts").join(file));
    }
    if out.is_empty() {
        return Err(format!("{} {} ({}) has no licence text in {}", p.name, p.version, p.license, p.folder.display()));
    }
    out.extend(files(&p.folder)?.into_iter().filter(|f| begins(f, &notices)));

    // The fonts have their own licences next to them.
    if p.name == "epaint_default_fonts" {
        for font in ["OFL.txt", "UFL.txt", "Hack-Regular.txt", "egui-icons.txt", "emoji-icon-font-mit-license.txt"] {
            let file = p.folder.join("fonts").join(font);
            if !file.is_file() {
                return Err(format!("{} {} has no {}", p.name, p.version, file.display()));
            }
            out.push(file);
        }
    }
    for (_, font, text) in OFL.iter().filter(|(name, ..)| *name == p.name) {
        let error = |e: String| format!("{} {}: {text} and {font}: {e}", p.name, p.version);
        let file = Path::new(env!("CARGO_MANIFEST_DIR")).join("texts").join(text);
        let font = fs::read(p.folder.join(font)).map_err(|e| error(e.to_string()))?;
        let text = fs::read_to_string(&file).map_err(|e| error(e.to_string()))?;
        check_ofl(&font, &text).map_err(error)?;
        out.push(file);
    }
    Ok(out)
}

/// Whether the notice, the lines before the first empty one, is that of the
/// font, and the licence is there.
fn check_ofl(font: &[u8], text: &str) -> Result<(), String> {
    let (notice, license) = text.split_once("\n\n").unwrap_or_default();
    if notice.is_empty() || !license.contains("SIL OPEN FONT LICENSE Version 1.1") {
        return Err("has no notice or no licence".into());
    }
    // The names in a font have one byte per letter, or two.
    let has = |text: &str| {
        let wide: Vec<u8> = text.encode_utf16().flat_map(u16::to_be_bytes).collect();
        [text.as_bytes(), wide.as_slice()].into_iter().any(|text| font.windows(text.len()).any(|part| part == text))
    };
    for line in notice.lines() {
        if !has(line) {
            return Err(format!("has a notice that is not in the font: {line}"));
        }
    }
    if !has("SIL Open Font License, Version 1.1") {
        return Err("is for a font that does not name this licence".into());
    }
    Ok(())
}

fn save(file: &Path, text: &[u8]) -> Result<(), String> {
    fs::write(file, text).map_err(|e| format!("{}: {e}", file.display()))
}

fn make_folder(folder: &Path) -> Result<(), String> {
    fs::create_dir_all(folder).map_err(|e| format!("{}: {e}", folder.display()))
}

/// Writes the texts of all packages. First it finds all of them, so that the
/// error names everything that is missing.
fn write(packages: &[Package], to: &Path) -> Result<(), String> {
    let found: Vec<_> = packages.iter().map(|p| (p, texts(p))).collect();
    let missing: Vec<&str> = found.iter().filter_map(|(_, texts)| texts.as_ref().err()).map(String::as_str).collect();
    if !missing.is_empty() {
        return Err(missing.join("\n"));
    }
    for (p, files) in found {
        let folder = to.join(format!("{}-{}", p.name, p.version));
        make_folder(&folder)?;
        for file in files? {
            // Not a copy, which would keep read-only permissions.
            let text = fs::read(&file).map_err(|e| format!("{}: {e}", file.display()))?;
            save(&folder.join(file.file_name().unwrap_or_default()), &text)?;
        }
    }
    Ok(())
}

/// Rust's own library is in the program too. Its notices come with the
/// compiler. They are a web page, so only their text is taken.
fn write_std(to: &Path) -> Result<(), String> {
    let sysroot = run("rustc", &["--print", "sysroot"])?;
    let docs = Path::new(sysroot.trim()).join("share/doc/rust");
    let folder = to.join("rust-standard-library");
    make_folder(&folder)?;
    let read = |file: &str| {
        let path = docs.join(file);
        fs::read_to_string(&path).map_err(|e| format!("{}: {e}", path.display()))
    };
    for (name, text) in [
        ("COPYRIGHT.txt", plain(&read("COPYRIGHT-library.html")?)),
        ("LICENSE-APACHE.txt", read("licenses/Apache-2.0.txt")?),
        ("LICENSE-MIT.txt", read("licenses/MIT.txt")?),
        ("LICENSE-UNICODE.txt", read("licenses/Unicode-3.0.txt")?),
    ] {
        save(&folder.join(name), text.as_bytes())?;
    }
    Ok(())
}

/// The text of a web page without its tags and without most empty lines.
fn plain(html: &str) -> String {
    let body = html.split_once("<body>").map_or(html, |(_, body)| body);
    let mut text = String::new();
    for (n, part) in body.split('<').enumerate() {
        // Before the first tag there is only text.
        text.push_str(if n == 0 { part } else { part.split_once('>').map_or("", |(_, after)| after) });
    }
    let mut out = String::new();
    for line in text.lines().map(str::trim_end) {
        if !line.is_empty() || !out.ends_with("\n\n") {
            out.push_str(line);
            out.push('\n');
        }
    }
    let entities = [("&lt;", "<"), ("&gt;", ">"), ("&quot;", "\""), ("&#34;", "\""), ("&#39;", "'"), ("&amp;", "&")];
    entities.iter().fold(out, |text, (entity, c)| text.replace(entity, c))
}

fn main() {
    let args: Vec<String> = std::env::args().skip(1).collect();
    let [target, folder] = args.as_slice() else {
        eprintln!("tailsocks-licenses TARGET FOLDER");
        std::process::exit(2);
    };
    // cargo and rustc run elsewhere, but the folder is the caller's.
    let result = collect(target).and_then(|packages| {
        write(&packages, Path::new(folder))?;
        write_std(Path::new(folder))?;
        Ok(packages.len())
    });
    match result {
        Ok(n) => println!("Licences of {n} crates for {target}"),
        Err(e) => {
            eprintln!("{e}");
            std::process::exit(1);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    /// check.sh runs clippy for all of them, so their crates are there. CI has
    /// only those of its own system.
    fn targets() -> Vec<&'static str> {
        let own = match std::env::consts::OS {
            "macos" => "aarch64-apple-darwin",
            "windows" => "x86_64-pc-windows-msvc",
            _ => "x86_64-unknown-linux-gnu",
        };
        let all = vec!["aarch64-apple-darwin", "x86_64-pc-windows-msvc", "x86_64-unknown-linux-gnu"];
        if std::env::var_os("CI").is_some() { vec![own] } else { all }
    }

    /// Otherwise a package cannot be made.
    #[test]
    fn every_crate_has_its_text() {
        for target in targets() {
            let packages = collect(target).unwrap();
            let missing: Vec<String> = packages.iter().filter_map(|p| texts(p).err()).collect();
            assert!(missing.is_empty(), "{target}:\n{}", missing.join("\n"));

            let names: BTreeSet<&str> = packages.iter().map(|p| p.name.as_str()).collect();
            for (name, there) in [
                ("egui", true),
                ("eframe", true), // from the repository of the kit
                ("pinus-egui-kit-platform", true),
                ("epaint_default_fonts", true),
                ("serde_derive", false), // a procedural macro
                (APP, false),
                ("tailsocks-backend", false),
                ("mac-usernotifications", target.contains("apple")),
                ("tauri-winrt-notification", target.contains("windows")),
                ("ksni", target.contains("linux")),
                ("sctk-adwaita", target.contains("linux")),
            ] {
                assert_eq!(names.contains(name), there, "{name} on {target}");
            }
            for (name, _, text) in OFL {
                for p in packages.iter().filter(|p| p.name == *name) {
                    let found = texts(p).unwrap().iter().any(|file| file.ends_with(text));
                    assert!(found, "{text} of {name} on {target}");
                }
            }
        }
    }

    #[test]
    fn writes_the_crates_the_fonts_and_the_standard_library() {
        let to = std::env::temp_dir().join(format!("tailsocks-licenses-test-{}", std::process::id()));
        let packages = collect(targets()[0]).unwrap();
        write(&packages, &to).unwrap();
        write_std(&to).unwrap();
        for p in &packages {
            assert!(!files(&to.join(format!("{}-{}", p.name, p.version))).unwrap().is_empty(), "{}", p.name);
        }
        let fonts = packages.iter().find(|p| p.name == "epaint_default_fonts").unwrap();
        let fonts = to.join(format!("{}-{}", fonts.name, fonts.version));
        assert!(fs::read_to_string(fonts.join("OFL.txt")).unwrap().contains("SIL OPEN FONT LICENSE"));
        assert!(fs::read_to_string(fonts.join("UFL.txt")).unwrap().contains("UBUNTU FONT LICENCE"));
        let std = fs::read_to_string(to.join("rust-standard-library/COPYRIGHT.txt")).unwrap();
        assert!(std.contains("The Rust Standard Library is dual-licensed") && !std.contains("<p>"));
        fs::remove_dir_all(to).unwrap();
    }

    #[test]
    fn a_crate_without_its_text_fails() {
        let folder = std::env::temp_dir().join(format!("tailsocks-licenses-empty-{}", std::process::id()));
        fs::create_dir_all(&folder).unwrap();
        let package = |name: &str, license: &str| Package {
            name: name.into(),
            version: "1.0.0".into(),
            license: license.into(),
            license_file: None,
            folder: folder.clone(),
        };
        let to = folder.join("to");
        let error = write(&[package("one", "MIT"), package("two", "MIT")], &to).unwrap_err();
        assert!(error.contains("one 1.0.0") && error.contains("two 1.0.0"), "{error}");
        assert!(!to.exists());

        assert!(texts(&package("egui", "MIT OR Apache-2.0")).unwrap()[0].ends_with("Apache-2.0.txt"));
        assert!(texts(&package("egui", "GPL-3.0")).is_err(), "its licence has changed");
        assert!(texts(&package("epaint_default_fonts", FONTS)).is_err(), "the texts of the fonts are missing");

        fs::write(folder.join("NOTICE"), "").unwrap();
        assert!(texts(&package("one", "MIT")).is_err(), "a notice alone is no licence");
        fs::write(folder.join("LICENSE-MIT"), "").unwrap();
        assert_eq!(texts(&package("one", "MIT")).unwrap().len(), 2);
        let missing = Package { license_file: Some(folder.join("other")), ..package("one", "") };
        assert!(texts(&missing).is_err());
        fs::remove_dir_all(folder).unwrap();
    }

    #[test]
    fn a_font_must_have_the_notice_and_the_licence() {
        let text = "Copyright One\nCopyright Two\n\nSIL OPEN FONT LICENSE Version 1.1 - 26 February 2007\n";
        let name = "Copyright One\r\nCopyright Two. SIL Open Font License, Version 1.1.";
        let wide: Vec<u8> = name.encode_utf16().flat_map(u16::to_be_bytes).collect();
        assert_eq!(check_ofl(name.as_bytes(), text), Ok(()));
        assert_eq!(check_ofl(&wide, text), Ok(()));
        assert!(check_ofl(name.replace("Two", "Three").as_bytes(), text).unwrap_err().contains("Copyright Two"));
        assert!(check_ofl(name.replace("1.1", "2.0").as_bytes(), text).is_err(), "another licence");
        for text in ["", "Copyright One\n\nMIT", "\n\nSIL OPEN FONT LICENSE Version 1.1", "Copyright One"] {
            assert!(check_ofl(name.as_bytes(), text).is_err(), "{text:?}");
        }
    }

    /// Also if the crate has its own licence, as sctk-adwaita does.
    #[test]
    fn a_missing_or_other_font_fails() {
        let folder = std::env::temp_dir().join(format!("tailsocks-licenses-font-{}", std::process::id()));
        for (name, font, text) in OFL.iter().filter(|(name, ..)| *name == "sctk-adwaita") {
            let package = Package {
                name: (*name).into(),
                version: "1.0.0".into(),
                license: "MIT".into(),
                license_file: None,
                folder: folder.clone(),
            };
            let font = folder.join(font);
            fs::create_dir_all(font.parent().unwrap()).unwrap();
            fs::write(folder.join("LICENSE"), "").unwrap();
            assert!(texts(&package).unwrap_err().contains("Cantarell"));
            fs::write(&font, "another font").unwrap();
            assert!(texts(&package).unwrap_err().contains(*text));
        }
        fs::remove_dir_all(folder).unwrap();
    }

    #[test]
    fn reads_the_lines_of_cargo_tree() {
        let tree = "a v1.0.0\nb v2.0.0-rc.1 (https://example.com/b?rev=1#1)\n\na v1.0.0 (*)\n";
        let wanted = [("a", "1.0.0"), ("b", "2.0.0-rc.1")].map(|(n, v)| (n.to_owned(), v.to_owned()));
        assert_eq!(linked(tree).unwrap(), BTreeSet::from(wanted));
        assert!(linked("something").is_err());
    }

    #[test]
    fn takes_the_text_of_a_page() {
        let page = "<html><body>\n<h1>A &lt;b&gt;</h1>\n\n\n\n<p title=\"x\">C &amp;lt;</p></body></html>";
        assert_eq!(plain(page), "\nA <b>\n\nC &lt;\n");
    }
}
