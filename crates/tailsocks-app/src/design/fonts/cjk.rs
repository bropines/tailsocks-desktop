//! A font of the system for Chinese, Japanese and Korean, which egui does not
//! have and the program does not carry (it would stay in the memory). The file
//! is read when the first text needs a character of these scripts, and never
//! before: a program in English or Russian does not spend memory on it. The
//! one of the language that the user has chosen is used; if none is chosen
//! (such as a Chinese name of a device in an English window), the one of the
//! language of the system, or Simplified Chinese.
//!
//! A font is read once. The shapes of Han characters differ by language, so
//! after a change from one of these languages to another they stay those of
//! the first, until the program starts again. The characters are all there.

use std::sync::{Mutex, OnceLock};

use eframe::egui::{FallbackRequest, FontInsert, FontProvider};

use super::{Face, WEIGHTS, read, weighted};

/// The languages of ours that need it.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Kind {
    Japanese,
    Korean,
    SimplifiedChinese,
    TraditionalChinese,
}

impl Kind {
    /// For a code of [`crate::i18n::I18n::code`]; `None` is for the others.
    pub fn of(code: &str) -> Option<Kind> {
        match code {
            "ja" => Some(Kind::Japanese),
            "ko" => Some(Kind::Korean),
            "zh-CN" => Some(Kind::SimplifiedChinese),
            "zh-TW" => Some(Kind::TraditionalChinese),
            _ => None,
        }
    }

    const ALL: [Kind; 4] = [Kind::Japanese, Kind::Korean, Kind::SimplifiedChinese, Kind::TraditionalChinese];

    fn index(self) -> usize {
        Kind::ALL.iter().position(|k| *k == self).unwrap_or_default()
    }

    /// The tag in the list of languages of a font of fontconfig.
    #[cfg(any(test, not(any(target_os = "macos", windows))))]
    fn tag(self) -> &'static str {
        match self {
            Kind::Japanese => "ja",
            Kind::Korean => "ko",
            Kind::SimplifiedChinese => "zh-cn",
            Kind::TraditionalChinese => "zh-tw",
        }
    }
}

static CHOSEN: Mutex<Option<Kind>> = Mutex::new(None);

/// Which language the window is in now. Call it whenever that changes.
pub fn prefer(code: &str) {
    *CHOSEN.lock().unwrap() = Kind::of(code);
}

/// The first file that is there, for each language once.
fn find(kind: Kind) -> Option<Face> {
    static FOUND: [OnceLock<Option<Face>>; 4] = [const { OnceLock::new() }; 4];
    FOUND[kind.index()]
        .get_or_init(|| {
            let found = system::candidates(kind).into_iter().find(|face| face.path.is_file());
            if found.is_none() {
                eprintln!("fonts: no font of the system for {kind:?}");
            }
            found
        })
        .clone()
}

/// Whether the language needs a font of the system and there is none, so its
/// texts would be boxes. It says so by itself the first time.
pub fn missing(code: &str) -> bool {
    Kind::of(code).is_some_and(|kind| find(kind).is_none())
}

/// A character that is Chinese, Japanese or Korean, or belongs to them.
pub fn is_cjk(c: char) -> bool {
    matches!(u32::from(c),
        0x1100..=0x11FF   // Hangul Jamo
        | 0x2E80..=0x2FDF // radicals
        | 0x3000..=0x303F // CJK punctuation
        | 0x3040..=0x30FF // Hiragana, Katakana
        | 0x3100..=0x312F // Bopomofo
        | 0x3130..=0x318F // Hangul compatibility Jamo
        | 0x31A0..=0x31FF
        | 0x3200..=0x33FF // enclosed and compatibility
        | 0x3400..=0x4DBF // Han extension A
        | 0x4E00..=0x9FFF // Han
        | 0xA960..=0xA97F
        | 0xAC00..=0xD7FF // Hangul syllables
        | 0xF900..=0xFAFF // Han compatibility
        | 0xFE30..=0xFE4F
        | 0xFF00..=0xFFEF // full-width forms
        | 0x20000..=0x3FFFF)
}

/// Hands the font to egui when it asks for a character that nothing has.
pub struct Provider {
    font: OnceLock<Option<FontInsert>>,
}

impl Provider {
    pub fn new() -> Provider {
        Provider { font: OnceLock::new() }
    }

    fn load() -> Option<FontInsert> {
        let kind = CHOSEN
            .lock()
            .unwrap()
            .or_else(|| sys_locale::get_locale().and_then(|locale| Kind::of(crate::i18n::code_of(&locale))))
            .unwrap_or(Kind::SimplifiedChinese);
        // The first that can be read: a file can be too large or broken.
        let faces = system::candidates(kind).into_iter().filter(|face| face.path.is_file());
        for face in faces {
            match read(&face) {
                Ok(file) => return Some(FontInsert::new("cjk", weighted(&file, face.index, WEIGHTS[0]).0, Vec::new())),
                Err(e) => eprintln!("fonts: {e}"),
            }
        }
        eprintln!("fonts: no font of the system for {kind:?} can be used");
        None
    }
}

impl FontProvider for Provider {
    fn font_for(&self, request: &FallbackRequest<'_>) -> Option<FontInsert> {
        if !request.cluster.chars().next().is_some_and(is_cjk) {
            return None;
        }
        self.font.get_or_init(Provider::load).clone()
    }
}

/// The index of the font of this family in a collection, by the names inside.
#[cfg(any(test, target_os = "macos"))]
fn index_of(file: &[u8], family: &str) -> Option<u32> {
    let number = |at: usize| file.get(at..at.checked_add(4)?)?.try_into().ok().map(u32::from_be_bytes);
    let short = |at: usize| file.get(at..at.checked_add(2)?)?.try_into().ok().map(u16::from_be_bytes).map(usize::from);
    let collection = file.starts_with(b"ttcf");
    let faces = if collection { number(8)? } else { 1 };
    let has_name = |base: usize| -> Option<bool> {
        let (count, strings) = (short(base + 2)?, short(base + 4)?);
        for n in 0..count {
            let at = base + 6 + n * 12;
            // The family (1) or the typographic family (16).
            if ![1, 16].contains(&short(at + 6)?) {
                continue;
            }
            let from = base + strings + short(at + 10)?;
            let raw = file.get(from..from.checked_add(short(at + 8)?)?)?;
            let name = if [0, 3].contains(&short(at)?) {
                let units: Vec<u16> = raw.as_chunks::<2>().0.iter().map(|b| u16::from_be_bytes(*b)).collect();
                String::from_utf16_lossy(&units)
            } else {
                raw.iter().map(|b| char::from(*b)).collect()
            };
            if name == family {
                return Some(true);
            }
        }
        Some(false)
    };
    (0..faces).find(|n| {
        let start = if collection { number(12 + *n as usize * 4) } else { Some(0) };
        let Some(start) = start.map(|start| start as usize) else { return false };
        (0..short(start + 4).unwrap_or(0)).any(|table| {
            let record = start + 12 + table * 16;
            file.get(record..record + 4) == Some(b"name")
                && number(record + 8).and_then(|base| has_name(base as usize)) == Some(true)
        })
    })
}

#[cfg(target_os = "macos")]
mod system {
    use std::path::Path;

    use super::*;

    fn face(file: &str) -> Face {
        Face { path: Path::new("/System/Library/Fonts").join(file), index: 0 }
    }

    /// A face of a collection by the family that is inside.
    fn named(file: &str, family: &str) -> Face {
        let face = face(file);
        match std::fs::read(&face.path).ok().and_then(|bytes| index_of(&bytes, family)) {
            Some(index) => Face { index, ..face },
            None => face,
        }
    }

    pub fn candidates(kind: Kind) -> Vec<Face> {
        match kind {
            Kind::Japanese => {
                vec![face("ヒラギノ角ゴシック W3.ttc"), face("ヒラギノ角ゴシック W4.ttc"), face("AquaKana.ttc")]
            }
            Kind::Korean => vec![face("AppleSDGothicNeo.ttc"), face("AppleGothic.ttf")],
            Kind::SimplifiedChinese => {
                vec![named("PingFang.ttc", "PingFang SC"), face("Hiragino Sans GB.ttc"), face("STHeiti Light.ttc")]
            }
            Kind::TraditionalChinese => {
                vec![named("PingFang.ttc", "PingFang TC"), face("STHeiti Light.ttc"), face("Hiragino Sans GB.ttc")]
            }
        }
    }
}

#[cfg(windows)]
mod system {
    use pinus_egui_kit::platform::fonts::registered_family;

    use super::*;

    pub fn candidates(kind: Kind) -> Vec<Face> {
        let families: &[&str] = match kind {
            Kind::Japanese => &["Yu Gothic UI", "Yu Gothic", "Meiryo UI", "Meiryo", "MS Gothic"],
            Kind::Korean => &["Malgun Gothic", "Gulim", "Batang"],
            Kind::SimplifiedChinese => &["Microsoft YaHei UI", "Microsoft YaHei", "SimSun", "SimHei"],
            Kind::TraditionalChinese => &["Microsoft JhengHei UI", "Microsoft JhengHei", "MingLiU"],
        };
        families
            .iter()
            .filter_map(|family| registered_family(family))
            .map(|(path, index)| Face { path, index })
            .collect()
    }
}

#[cfg(not(any(target_os = "macos", windows)))]
mod system {
    use std::process::Command;

    use super::*;

    /// With the format of [`FORMAT`]: the face, and whether the font says that
    /// it is for this language.
    pub const FORMAT: &str = "%{index}\t%{lang}\t%{file}\n";

    pub fn parse(found: &str, kind: Kind) -> Option<Face> {
        let mut parts = found.lines().next()?.splitn(3, '\t');
        let (index, langs, path) = (parts.next()?, parts.next()?, parts.next()?);
        let ours = langs.split('|').any(|lang| lang.eq_ignore_ascii_case(kind.tag()));
        let index = index.trim().parse::<u32>().ok()? & 0xffff;
        (ours && !path.is_empty()).then(|| Face { path: path.into(), index })
    }

    /// What fontconfig thinks is best for the language, then the usual names
    /// of fonts with these characters.
    pub fn candidates(kind: Kind) -> Vec<Face> {
        let tag = kind.tag();
        let patterns = [
            format!("sans-serif:lang={tag}"),
            format!(
                "Noto Sans CJK JP,Noto Sans CJK SC,Noto Sans CJK TC,Noto Sans CJK KR,Source Han Sans,WenQuanYi Micro Hei,Droid Sans Fallback:lang={tag}"
            ),
        ];
        patterns
            .iter()
            .filter_map(|pattern| {
                let out = Command::new("fc-match").args(["--format", FORMAT, pattern]).output().ok()?;
                parse(&String::from_utf8_lossy(&out.stdout), kind)
            })
            .collect()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn knows_the_languages_that_need_a_font() {
        let all = ["ja", "ko", "zh-CN", "zh-TW"].map(Kind::of);
        assert!(all.iter().all(Option::is_some));
        assert_eq!(all.map(|k| k.unwrap().index()), [0, 1, 2, 3]);
        assert!(["en", "ru", "zh", ""].iter().all(|code| Kind::of(code).is_none() && !missing(code)));
    }

    #[test]
    fn asks_only_for_characters_of_these_scripts() {
        for c in ['日', 'ひ', 'カ', '한', 'ㅎ', '，', '中', '繁'] {
            assert!(is_cjk(c), "{c}");
        }
        for c in ['a', 'Я', '→', '✓', '😀', ' ', 'é'] {
            assert!(!is_cjk(c), "{c}");
        }
        // The provider gives nothing for the others, so nothing is read.
        let provider = Provider::new();
        let request = |cluster| FallbackRequest { cluster, family: &eframe::egui::FontFamily::Proportional };
        assert!(provider.font_for(&request("→")).is_none());
        assert!(provider.font.get().is_none(), "the font was read for a character that is not Chinese");
    }

    /// A collection whose fonts have only the name table: the family names.
    fn names(families: &[&str]) -> Vec<u8> {
        let tables: Vec<Vec<u8>> = families
            .iter()
            .map(|family| {
                let text: Vec<u8> = family.encode_utf16().flat_map(u16::to_be_bytes).collect();
                // Format 0, one record, the strings after it. The record is: Windows, Unicode,
                // English, the name of the family, the length and where the text is.
                let mut table = vec![0, 0, 0, 1, 0, 18, 0, 3, 0, 1, 4, 9, 0, 1];
                table.extend((text.len() as u16).to_be_bytes());
                table.extend([0, 0]);
                table.extend(text);
                table
            })
            .collect();
        let mut file = b"ttcf\0\x01\0\0".to_vec();
        file.extend((families.len() as u32).to_be_bytes());
        let heads = 12 + families.len() * 4;
        for n in 0..families.len() {
            file.extend(((heads + n * 28) as u32).to_be_bytes());
        }
        let mut at = heads + families.len() * 28;
        for table in &tables {
            file.extend([0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0]); // a font with one table
            file.extend(*b"name");
            file.extend([0; 4]);
            file.extend((at as u32).to_be_bytes());
            file.extend((table.len() as u32).to_be_bytes());
            at += table.len();
        }
        for table in &tables {
            file.extend(table);
        }
        file
    }

    #[test]
    fn finds_a_face_of_a_collection_by_its_family() {
        let file = names(&["PingFang HK", "PingFang SC", "PingFang TC"]);
        assert_eq!(index_of(&file, "PingFang SC"), Some(1));
        assert_eq!(index_of(&file, "PingFang TC"), Some(2));
        assert_eq!(index_of(&file, "PingFang"), None);
        assert_eq!(index_of(&file[..40], "PingFang SC"), None, "a cut file is no panic");
    }

    #[cfg(not(any(target_os = "macos", windows)))]
    #[test]
    fn takes_a_font_of_fontconfig_only_if_it_says_that_it_is_for_the_language() {
        let line = "2\tzh-cn|zh-sg|ja\t/usr/share/fonts/NotoSansCJK-Regular.ttc\n";
        let face = system::parse(line, Kind::Japanese).unwrap();
        assert_eq!((face.index, face.path.to_str()), (2, Some("/usr/share/fonts/NotoSansCJK-Regular.ttc")));
        assert!(system::parse(line, Kind::Korean).is_none());
        assert!(system::parse("0\tko\t\n", Kind::Korean).is_none());
        assert!(system::parse("", Kind::Korean).is_none());
    }
}
