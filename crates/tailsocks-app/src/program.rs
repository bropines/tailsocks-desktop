//! Which copy of the app something is. A start that only shows the window of
//! the app that already runs tells it this, see [`crate::instance`].

use serde::{Deserialize, Serialize};
use tailsocks_backend::Build;

use crate::general::{about, login_item};

/// It may come from a newer or an older app. So all of it is optional, what
/// is not known here is ignored, and an empty text is not known. It is only
/// shown: nothing is ever opened or started because of it.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(default)]
pub struct Program {
    pub version: String,
    /// See [`Build::time`].
    pub build: String,
    /// The program file, without links.
    pub path: String,
}

/// Of what is shown of another one, in characters.
const MAX_BUILD: usize = 60;
const MAX_PATH: usize = 200;

impl Program {
    /// This one. Call it at the start: an update may replace or remove the
    /// file later.
    pub fn own() -> Program {
        let Build { version, time } = about::build();
        let path = login_item::own_program().map(|path| path.canonicalize().unwrap_or(path));
        let path = path.map(|path| plain(&path.to_string_lossy())).unwrap_or_default();
        Program { version, build: time, path }
    }

    /// Whether it is certainly another file or build than `own`.
    pub fn is_other(&self, own: &Program) -> bool {
        let differ = |a: &str, b: &str| !a.is_empty() && !b.is_empty() && a != b;
        differ(&self.version, &own.version) || differ(&self.build, &own.build) || differ(&self.path, &own.path)
    }

    /// Both are one line and not too long. Each may be empty.
    pub fn shown(&self) -> (String, String) {
        let build = Build { version: self.version.clone(), time: self.build.clone() };
        (short(&build.to_string(), MAX_BUILD), short(&self.path, MAX_PATH))
    }
}

/// Windows puts something before real paths that people do not know.
fn plain(path: &str) -> String {
    match path.strip_prefix(r"\\?\UNC\") {
        Some(rest) => format!(r"\\{rest}"),
        None => path.strip_prefix(r"\\?\").unwrap_or(path).to_owned(),
    }
}

/// One line of at most `max` characters. The start and the end of a path say
/// more than its middle.
pub fn short(text: &str, max: usize) -> String {
    let all: Vec<char> = text.chars().map(|c| if c.is_control() { ' ' } else { c }).collect();
    if all.len() <= max {
        return all.into_iter().collect();
    }
    let start = max / 2;
    let end = all.len() - (max - start - 1);
    let mut out: String = all[..start].iter().collect();
    out.push('…');
    out.extend(&all[end..]);
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    fn program(version: &str, build: &str, path: &str) -> Program {
        Program { version: version.into(), build: build.into(), path: path.into() }
    }

    #[test]
    fn only_a_certain_difference_is_another_program() {
        let own = program("0.1.0", "20261201021800", "/a/tailsocks-desktop");
        assert!(!own.clone().is_other(&own));
        for other in [
            program("0.2.0", "20261201021800", "/a/tailsocks-desktop"),
            program("0.1.0", "20261201021801", "/a/tailsocks-desktop"), // replaced in its place
            program("0.1.0", "20261201021800", "/b/tailsocks-desktop"),
            program("", "", "/b/tailsocks-desktop"),
            program("0.2.0", "", ""),
        ] {
            assert!(other.is_other(&own) && own.is_other(&other), "{other:?}");
        }
        for unknown in [program("", "", ""), program("0.1.0", "", ""), program("", "", "/a/tailsocks-desktop")] {
            assert!(!unknown.is_other(&own) && !own.is_other(&unknown), "{unknown:?}");
        }
    }

    #[test]
    fn the_own_program_is_this_one() {
        let own = Program::own();
        assert_eq!(own.version, about::VERSION);
        assert!(std::path::Path::new(&own.path).is_file() && !own.path.starts_with(r"\\?\"), "{own:?}");
        assert!(!Program::own().is_other(&own));
    }

    #[test]
    fn what_is_shown_is_short_and_one_line() {
        let long = format!("C:\\start\n{}\\end.exe", "я".repeat(500));
        let (build, path) = program(&"1".repeat(500), "2\r3", &long).shown();
        assert_eq!((build.chars().count(), path.chars().count()), (MAX_BUILD, MAX_PATH));
        assert!(path.starts_with("C:\\start я") && path.contains('…') && path.ends_with("\\end.exe"), "{path}");
        assert!(!build.contains('\r'), "{build}");
        assert_eq!(program("0.1.0", "", "/a b").shown(), ("0.1.0".into(), "/a b".into()));
        assert_eq!([short("abcd", 4), short("abcde", 4)], ["abcd", "ab…e"]);
        assert_eq!(Program::default().shown(), (String::new(), String::new()));
    }

    #[test]
    fn real_paths_of_windows_look_usual() {
        for (real, usual) in [
            (r"\\?\C:\TailSocks\a.exe", r"C:\TailSocks\a.exe"),
            (r"\\?\UNC\nas\share\a.exe", r"\\nas\share\a.exe"),
            ("/opt/a", "/opt/a"),
        ] {
            assert_eq!(plain(real), usual);
        }
    }
}
