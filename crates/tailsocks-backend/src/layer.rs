//! Which of two programs of TailSocks is newer. See
//! `go/internal/protocol/layer.go`.

use std::cmp::Ordering;

use serde::{Deserialize, Serialize};

/// A version, and when its package was made. The app and the layer of one
/// package have the same. Builds that were not packaged have no time.
#[derive(Clone, Debug, Default, PartialEq, Eq, Deserialize, Serialize)]
pub struct Build {
    pub version: String,
    /// 14 digits in UTC, such as "20261201021800", or empty.
    #[serde(default, rename = "build", skip_serializing_if = "String::is_empty")]
    pub time: String,
}

/// How old something is next to something else.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Age {
    Older,
    Same,
    Newer,
    /// The versions are equal and a time is missing, or something cannot be
    /// read. It may be older or newer.
    Unknown,
}

impl Build {
    /// The version counts first, so an old version that was packaged again
    /// later is still old. The time only orders equal versions.
    pub fn age(&self, other: &Build) -> Age {
        let (Some(a), Some(b)) = (version(&self.version), version(&other.version)) else { return Age::Unknown };
        let order = match (a.cmp(&b), time(&self.time), time(&other.time)) {
            (Ordering::Equal, Some(a), Some(b)) => a.cmp(&b),
            (Ordering::Equal, _, _) => return Age::Unknown,
            (order, _, _) => order,
        };
        match order {
            Ordering::Less => Age::Older,
            Ordering::Equal => Age::Same,
            Ordering::Greater => Age::Newer,
        }
    }
}

impl std::fmt::Display for Build {
    fn fmt(&self, f: &mut std::fmt::Formatter) -> std::fmt::Result {
        f.write_str(&self.version)?;
        if self.time.is_empty() { Ok(()) } else { write!(f, " ({})", self.time) }
    }
}

/// Only what releases have, such as 0.2.0, 0.2.0-beta.1 and 0.2.0-alpha.1. An
/// alpha comes before a beta, and a beta before its release.
fn version(text: &str) -> Option<([u64; 3], (u8, u64))> {
    let (numbers, pre) = if let Some((numbers, n)) = text.split_once("-alpha.") {
        (numbers, (0, number(n)?))
    } else if let Some((numbers, n)) = text.split_once("-beta.") {
        (numbers, (1, number(n)?))
    } else {
        (text, (2, 0))
    };
    let mut parts = numbers.split('.').map(number);
    let numbers = [parts.next()??, parts.next()??, parts.next()??];
    parts.next().is_none().then_some((numbers, pre))
}

fn time(text: &str) -> Option<u64> {
    number(text).filter(|_| text.len() == 14)
}

fn number(text: &str) -> Option<u64> {
    let digits = !text.is_empty() && text.bytes().all(|b| b.is_ascii_digit());
    if digits { text.parse().ok() } else { None }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn knows_which_one_is_older() {
        let build = |(version, time): (&str, &str)| Build { version: version.into(), time: time.into() };
        let (old, new) = ("20261201021800", "20261201021801");
        for (a, b, age) in [
            (("0.1.0", old), ("0.1.0", new), Age::Older),
            (("0.1.0", new), ("0.1.0", new), Age::Same),
            // The version counts first, also without a time.
            (("0.1.0", new), ("0.2.0", old), Age::Older),
            (("0.9.0", ""), ("0.10.0", ""), Age::Older),
            (("0.2.0-beta.2", ""), ("0.2.0-beta.10", ""), Age::Older),
            (("0.2.0-beta.1", new), ("0.2.0", old), Age::Older),
            (("0.1.0-alpha.1", ""), ("0.1.0-alpha.2", ""), Age::Older),
            (("0.1.0-alpha.9", ""), ("0.1.0-beta.1", ""), Age::Older),
            (("0.1.0-alpha.1", new), ("0.1.0", old), Age::Older),
            (("0.1.0-alpha.1", ""), ("0.1.0-alpha.x", ""), Age::Unknown),
            (("0.1.9", ""), ("0.2.0-beta.1", ""), Age::Older),
            // What is missing or cannot be read is not old.
            (("0.1.0", ""), ("0.1.0", new), Age::Unknown),
            (("0.1.0", ""), ("0.1.0", ""), Age::Unknown),
            (("0.1.0", "2026"), ("0.1.0", new), Age::Unknown),
            (("0.1.0", "+2026120102180"), ("0.1.0", new), Age::Unknown),
            (("dev", new), ("dev", new), Age::Unknown),
            (("dev", old), ("0.1.0", new), Age::Unknown),
            (("0.1", old), ("0.1.0", new), Age::Unknown),
            (("0.1.0.1", old), ("0.1.0", new), Age::Unknown),
            (("0.2.0-rc.1", old), ("0.2.0", new), Age::Unknown),
            (("", ""), ("0.1.0", ""), Age::Unknown),
        ] {
            let back = match age {
                Age::Older => Age::Newer,
                Age::Newer => Age::Older,
                other => other,
            };
            assert_eq!(build(a).age(&build(b)), age, "{a:?} {b:?}");
            assert_eq!(build(b).age(&build(a)), back, "{b:?} {a:?}");
        }
        assert_eq!(build(("0.1.0", old)).to_string(), "0.1.0 (20261201021800)");
        assert_eq!(build(("0.1.0", "")).to_string(), "0.1.0");
    }
}
