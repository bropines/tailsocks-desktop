//! The system's own font, in a regular and a semibold weight. The kit only
//! names fonts and finds files. Without [`install`], egui uses its built-in
//! one, which is light.
//!
//! Each file is read once for a window, and is gone with it. Both weights of a
//! variable font are one file. egui's own fonts stay behind the system's one,
//! for Cyrillic, icons and emoji (in one colour), and are part of the program.
//! One more font with symbols is only read if a text needs it. What none of
//! them has is drawn as a box. Chinese, Japanese and Korean characters are the
//! exception, see [`cjk`]: their font is read only when a text needs it.

mod cjk;

pub use cjk::{missing as cjk_missing, prefer as prefer_cjk};

use std::fs::File;
use std::io::Read;
use std::path::PathBuf;
use std::sync::{Arc, OnceLock};

use eframe::egui::epaint::text::{Blob, VariationCoords};
use eframe::egui::{
    Context, FallbackRequest, FontData, FontDefinitions, FontFamily, FontId, FontInsert, FontProvider, FontTweak, Id,
    Style, TextStyle,
};

/// The name of the family and of the text style, if there is one.
const SEMIBOLD: &str = "semibold";
const REGULAR_FONT: &str = "system";
const SEMIBOLD_FONT: &str = "system semibold";
/// Where the weights are on the axis of a variable font.
const WEIGHTS: [f32; 2] = [400.0, 600.0];
/// Some variable fonts have shapes for each size. This is for ordinary text.
const TEXT_SIZE: f32 = 10.5;
/// A larger file is no font for an interface, and it would stay in the memory.
const MOST: u64 = 32 << 20;

/// The family of the optional icon font of Windows, Segoe Fluent Icons or
/// Segoe MDL2 Assets: use it with [`FontFamily::Name`], and only if
/// [`has_fluent_icons`] says it is there. Its codepoints are those of the
/// private use area, such as `\u{E70D}` for a chevron.
pub const FLUENT_ICONS: &str = "fluent-icons";
const ICON_FONT: &str = "fluent icons";

/// The icon font is there, in this window's `Context`.
pub fn has_fluent_icons(ctx: &Context) -> bool {
    ctx.data(|data| data.get_temp::<bool>(icons_id())).unwrap_or(false)
}

fn icons_id() -> Id {
    Id::unique("the icon font of Windows")
}

/// The steps of the type ramp of WinUI, as sizes in points: the font size, the
/// line height and whether it is semibold.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Step {
    Caption,
    Body,
    BodyStrong,
    BodyLarge,
    Subtitle,
    Title,
}

#[derive(Clone, Copy, Debug, PartialEq)]
pub struct Ramp {
    pub size: f32,
    pub line: f32,
    pub strong: bool,
}

impl Step {
    pub const ALL: [Step; 6] =
        [Step::Caption, Step::Body, Step::BodyStrong, Step::BodyLarge, Step::Subtitle, Step::Title];

    /// Caption 12/16, Body 14/20, Body Strong 14/20 semibold, Body Large 18/24,
    /// Subtitle 20/28 semibold, Title 28/36 semibold.
    pub const fn ramp(self) -> Ramp {
        let (size, line, strong) = match self {
            Step::Caption => (12.0, 16.0, false),
            Step::Body => (14.0, 20.0, false),
            Step::BodyStrong => (14.0, 20.0, true),
            Step::BodyLarge => (18.0, 24.0, false),
            Step::Subtitle => (20.0, 28.0, true),
            Step::Title => (28.0, 36.0, true),
        };
        Ramp { size, line, strong }
    }

    /// The font of this step: semibold where the ramp says so.
    pub fn font(self, style: &Style) -> FontId {
        let Ramp { size, strong, .. } = self.ramp();
        if strong { semibold(style, size) } else { FontId::proportional(size) }
    }
}

/// One font of a file, which may have several.
#[derive(Clone, Debug, PartialEq)]
struct Face {
    path: PathBuf,
    index: u32,
}

/// A font that could be used. `semibold` is for one that is not variable.
#[derive(Clone, Debug, PartialEq)]
struct Candidate {
    regular: Face,
    semibold: Option<Face>,
}

#[derive(Debug)]
struct Loaded {
    regular: FontData,
    semibold: Option<FontData>,
}

/// Call it before the first text of a window is drawn. What cannot be used is
/// replaced, and said on stderr: the app has no other log.
pub fn install(ctx: &Context) {
    let mut log = |problem: String| eprintln!("fonts: {problem}");
    let loaded = load(&system::candidates(&mut log), &mut log);
    if loaded.is_none() {
        log("no font of the system can be used, so the built-in one is".into());
    }
    let icons = system::icons().and_then(|face| match read(&face) {
        Ok(file) => Some(FontData::from_blob(file, face.index)),
        Err(e) => {
            log(e);
            None
        }
    });
    use_fonts_with(ctx, loaded, icons);
    ctx.add_font_provider(Arc::new(Symbols::new(|| {
        let face = system::symbols()?;
        match read(&face) {
            Ok(file) => Some(FontInsert::new("symbols", weighted(&file, face.index, WEIGHTS[0]).0, Vec::new())),
            Err(e) => {
                eprintln!("fonts: {e}");
                None
            }
        }
    })));
    ctx.add_font_provider(Arc::new(cjk::Provider::new()));
}

/// A semibold font of this size, or the regular one if there is none.
pub fn semibold(style: &Style, size: f32) -> FontId {
    let font = style.text_styles.get(&TextStyle::Name(SEMIBOLD.into()));
    FontId::new(size, font.map_or(FontFamily::Proportional, |font| font.family.clone()))
}

/// Titles are semibold. The kit sets them anew with each theme.
pub(super) fn restyle(style: &mut Style) {
    let size = TextStyle::Heading.resolve(style).size;
    let font = semibold(style, size);
    style.text_styles.insert(TextStyle::Heading, font);
}

/// The first one that can be used.
fn load(candidates: &[Candidate], log: &mut impl FnMut(String)) -> Option<Loaded> {
    candidates.iter().find_map(|candidate| {
        let file = read(&candidate.regular).map_err(&mut *log).ok()?;
        let (regular, _) = weighted(&file, candidate.regular.index, WEIGHTS[0]);
        let (semibold, varies) = weighted(&file, candidate.regular.index, WEIGHTS[1]);
        if varies {
            return Some(Loaded { regular, semibold: Some(semibold) });
        }
        let other = candidate.semibold.as_ref().filter(|face| **face != candidate.regular);
        let semibold = other.and_then(|face| {
            let file = read(face).map_err(&mut *log).ok()?;
            Some(weighted(&file, face.index, WEIGHTS[1]).0)
        });
        Some(Loaded { regular, semibold })
    })
}

/// The font in this weight, and whether the file can be made so heavy.
fn weighted(file: &Blob, index: u32, weight: f32) -> (FontData, bool) {
    let font = FontData::from_blob(file.clone(), index);
    let (mut coords, mut varies) = (VariationCoords::default(), false);
    for axis in font.variation_axes() {
        let wanted = match &axis.tag.to_be_bytes() {
            b"wght" => weight,
            b"opsz" => TEXT_SIZE,
            _ => continue,
        };
        varies |= &axis.tag.to_be_bytes() == b"wght" && axis.range.max >= weight;
        coords.push(axis.tag, wanted.max(axis.range.min).min(axis.range.max));
    }
    // macOS never changes the shapes of its letters to fit the pixels.
    let hinting = cfg!(target_os = "macos").then_some(false);
    (font.tweak(FontTweak { coords, hinting, ..FontTweak::default() }), varies)
}

/// The built-in fonts behind the loaded ones.
fn definitions(loaded: Option<Loaded>) -> FontDefinitions {
    definitions_with(loaded, None)
}

fn definitions_with(loaded: Option<Loaded>, icons: Option<FontData>) -> FontDefinitions {
    let mut all = FontDefinitions::default();
    if let Some(icons) = icons {
        // Alone: a letter that it does not have is no icon, and is a box.
        all.font_data.insert(ICON_FONT.into(), Arc::new(icons));
        all.families.insert(FontFamily::Name(FLUENT_ICONS.into()), vec![ICON_FONT.into()]);
    }
    let Some(Loaded { regular, semibold }) = loaded else { return all };
    all.font_data.insert(REGULAR_FONT.into(), Arc::new(regular));
    all.families.entry(FontFamily::Proportional).or_default().insert(0, REGULAR_FONT.into());
    let monospace = all.families.entry(FontFamily::Monospace).or_default();
    monospace.insert(1.min(monospace.len()), REGULAR_FONT.into());
    if let Some(semibold) = semibold {
        all.font_data.insert(SEMIBOLD_FONT.into(), Arc::new(semibold));
        let mut family = all.families[&FontFamily::Proportional].clone();
        family.insert(0, SEMIBOLD_FONT.into());
        all.families.insert(FontFamily::Name(SEMIBOLD.into()), family);
    }
    all
}

/// The text style is only there together with its family: text in a family
/// that is not there would not be seen.
fn use_fonts(ctx: &Context, loaded: Option<Loaded>) {
    use_fonts_with(ctx, loaded, None);
}

fn use_fonts_with(ctx: &Context, loaded: Option<Loaded>, icons: Option<FontData>) {
    let has_icons = icons.is_some();
    let definitions = definitions_with(loaded, icons);
    ctx.data_mut(|data| data.insert_temp(icons_id(), has_icons));
    let family = FontFamily::Name(SEMIBOLD.into());
    let has_semibold = definitions.families.contains_key(&family);
    ctx.set_fonts(definitions);
    ctx.all_styles_mut(|style| {
        let name = TextStyle::Name(SEMIBOLD.into());
        if has_semibold {
            let size = TextStyle::Body.resolve(style).size;
            style.text_styles.insert(name, FontId::new(size, family.clone()));
        } else {
            style.text_styles.remove(&name);
        }
    });
}

fn read(face: &Face) -> Result<Blob, String> {
    let name = |e: &dyn std::fmt::Display| format!("{}: {e}", face.path.display());
    let file = File::open(&face.path).map_err(|e| name(&e))?;
    let size = file.metadata().map_err(|e| name(&e))?.len();
    let mut bytes = Vec::with_capacity(size.min(MOST) as usize);
    // It could grow while it is read.
    file.take(MOST + 1).read_to_end(&mut bytes).map_err(|e| name(&e))?;
    if bytes.len() as u64 > MOST {
        return Err(name(&"the file is too large"));
    }
    check(&bytes, face.index).map_err(|e| name(&e))?;
    Ok(Arc::new(bytes))
}

/// egui panics if it cannot read a font of [`FontDefinitions`], and without
/// some tables there would be no text. So this asks for more than egui does.
fn check(file: &[u8], index: u32) -> Result<(), &'static str> {
    const CUT: &str = "the file is cut off";
    let part = |at: usize, len: usize| file.get(at..at.checked_add(len)?);
    let number = |at: usize| part(at, 4).and_then(|b| b.try_into().ok()).map(u32::from_be_bytes).ok_or(CUT);
    let short = |at: usize| part(at, 2).and_then(|b| b.try_into().ok()).map(u16::from_be_bytes).ok_or(CUT);

    let collection = file.starts_with(b"ttcf");
    let start = match collection {
        true if index >= number(8)? => return Err("the collection has no such font"),
        true => number(12 + index as usize * 4)? as usize,
        false if index > 0 => return Err("the file has only one font"),
        false => 0,
    };
    let kind = part(start, 4).ok_or(CUT)?;
    if ![&[0u8, 1, 0, 0][..], &b"OTTO"[..], &b"true"[..]].contains(&kind) {
        return Err("it is no TrueType or OpenType font");
    }
    let (mut needed, mut letters) = (vec![*b"cmap", *b"head", *b"hhea", *b"hmtx", *b"maxp"], false);
    for n in 0..usize::from(short(start + 4)?) {
        let record = start + 12 + n * 16;
        let tag = part(record, 4).ok_or(CUT)?;
        let (at, len) = (number(record + 8)? as usize, number(record + 12)? as usize);
        part(at, len).ok_or(CUT)?;
        if tag == b"head" && !(16..=16384).contains(&short(at + 18)?) {
            return Err("it does not say how large its letters are");
        }
        letters |= [&b"glyf"[..], &b"CFF "[..], &b"CFF2"[..]].contains(&tag);
        needed.retain(|needed| needed != tag);
    }
    if needed.is_empty() && letters { Ok(()) } else { Err("it has no letters") }
}

type Load = Box<dyn Fn() -> Option<FontInsert> + Send + Sync>;

/// Reads its font when the first text needs it, and never again.
struct Symbols {
    load: Load,
    font: OnceLock<Option<FontInsert>>,
}

impl Symbols {
    fn new(load: impl Fn() -> Option<FontInsert> + Send + Sync + 'static) -> Symbols {
        Symbols { load: Box::new(load), font: OnceLock::new() }
    }
}

impl FontProvider for Symbols {
    /// egui looks itself whether the font has the character.
    fn font_for(&self, _: &FallbackRequest<'_>) -> Option<FontInsert> {
        self.font.get_or_init(|| (self.load)()).clone()
    }
}

#[cfg(target_os = "macos")]
mod system {
    use std::path::Path;

    use super::*;

    fn face(file: &str) -> Face {
        Face { path: Path::new("/System/Library/Fonts").join(file), index: 0 }
    }

    /// San Francisco is variable. The kit does not find it, because macOS
    /// hides the name of its own font.
    pub fn candidates(_: &mut impl FnMut(String)) -> Vec<Candidate> {
        ["SFNS.ttf", "HelveticaNeue.ttc", "Helvetica.ttc"]
            .map(|file| Candidate { regular: face(file), semibold: None })
            .into()
    }

    pub fn symbols() -> Option<Face> {
        Some(face("Apple Symbols.ttf"))
    }

    /// The icon font is only for Windows.
    pub fn icons() -> Option<Face> {
        None
    }
}

#[cfg(windows)]
mod system {
    use pinus_egui_kit::platform::fonts::registered_family;

    use super::*;

    fn face(family: &str) -> Option<Face> {
        registered_family(family).map(|(path, index)| Face { path, index })
    }

    /// Windows 10 only has Segoe UI, with a file for each weight.
    pub fn candidates(_: &mut impl FnMut(String)) -> Vec<Candidate> {
        let found = |family, semibold: Option<&str>| {
            Some(Candidate { regular: face(family)?, semibold: semibold.and_then(face) })
        };
        let both = [found("Segoe UI Variable", None), found("Segoe UI", Some("Segoe UI Semibold"))];
        both.into_iter().flatten().collect()
    }

    pub fn symbols() -> Option<Face> {
        face("Segoe UI Symbol")
    }

    /// Segoe Fluent Icons on Windows 11, Segoe MDL2 Assets before it. Neither
    /// is required: without them the painter draws the icons.
    pub fn icons() -> Option<Face> {
        face("Segoe Fluent Icons").or_else(|| face("Segoe MDL2 Assets"))
    }
}

#[cfg(not(any(target_os = "macos", windows)))]
mod system {
    use std::process::Command;

    use pinus_egui_kit::platform::appearance;
    use pinus_egui_kit::theme::Preset;

    use super::*;

    fn run(program: &str, args: &[&str]) -> Result<String, String> {
        let out = Command::new(program).args(args).output().map_err(|e| format!("{program}: {e}"))?;
        let text = String::from_utf8_lossy(&out.stdout).into_owned();
        if out.status.success() { Ok(text) } else { Err(format!("{program}: {}", out.status)) }
    }

    /// fontconfig's best font for the first of the families that is there.
    fn find(families: &[String], weight: &str) -> Result<Face, String> {
        let pattern = linux::pattern(families, weight);
        let found = run("fc-match", &["--format", linux::FORMAT, &pattern])?;
        linux::face(&found).ok_or(format!("fc-match found nothing for {pattern}"))
    }

    /// The font that the user has chosen in the desktop.
    fn chosen(preset: Preset) -> Vec<String> {
        if preset == Preset::Breeze {
            let file = dirs::config_dir().and_then(|dir| std::fs::read_to_string(dir.join("kdeglobals")).ok());
            file.as_deref().and_then(linux::kde).into_iter().collect()
        } else {
            let font = run("gsettings", &["get", "org.gnome.desktop.interface", "font-name"]);
            font.map_or(Vec::new(), |font| linux::gnome(&font))
        }
    }

    pub fn candidates(log: &mut impl FnMut(String)) -> Vec<Candidate> {
        let preset = appearance::native_preset();
        let usual = preset.theme(true).fonts;
        let mut families = chosen(preset);
        families.push(usual.family);
        families.extend(usual.fallbacks);
        families.push("sans-serif".into());
        match find(&families, "regular") {
            Ok(regular) => {
                let semibold = find(&families, "semibold").map_err(log).ok();
                vec![Candidate { regular, semibold }]
            }
            Err(e) => {
                log(e);
                Vec::new()
            }
        }
    }

    pub fn symbols() -> Option<Face> {
        let families = ["Noto Sans Symbols 2", "Noto Sans Symbols", "Symbola", "DejaVu Sans"];
        find(&families.map(str::to_owned), "regular").ok()
    }

    /// The icon font is only for Windows.
    pub fn icons() -> Option<Face> {
        None
    }
}

/// What the programs and files of a Linux desktop say.
#[cfg(any(test, not(any(target_os = "macos", windows))))]
mod linux {
    use super::*;

    pub const FORMAT: &str = "%{index}\t%{file}\n";

    /// With [`FORMAT`]. The upper half of the number is a weight of a variable
    /// font, which is chosen here instead.
    pub fn face(found: &str) -> Option<Face> {
        let (index, path) = found.lines().next()?.split_once('\t')?;
        let index = index.trim().parse::<u32>().ok()? & 0xffff;
        (!path.is_empty()).then(|| Face { path: path.into(), index })
    }

    /// The families in fontconfig's own language.
    pub fn pattern(families: &[String], weight: &str) -> String {
        let mut pattern = String::new();
        for family in families {
            if !pattern.is_empty() {
                pattern.push(',');
            }
            for c in family.chars() {
                if ['\\', '-', ':', ','].contains(&c) {
                    pattern.push('\\');
                }
                pattern.push(c);
            }
        }
        format!("{pattern}:{weight}")
    }

    /// The family in `kdeglobals`, such as `font=Noto Sans,10,-1,5,50`.
    pub fn kde(file: &str) -> Option<String> {
        let lines = file.lines().map(str::trim).skip_while(|line| *line != "[General]").skip(1);
        let mut values = lines.take_while(|line| !line.starts_with('[')).filter_map(|line| line.split_once('='));
        let font = values.find(|(key, _)| key.trim() == "font")?.1;
        let family = font.split(',').next().unwrap_or_default().trim();
        (!family.is_empty()).then(|| family.to_owned())
    }

    /// Of `'Ubuntu Sans Medium 11'` the last words can be a style or a part of
    /// the name, so both are possible.
    pub fn gnome(font: &str) -> Vec<String> {
        const STYLES: [&str; 9] =
            ["Regular", "Book", "Light", "Medium", "Semi-Bold", "Semibold", "Bold", "Italic", "Oblique"];
        let mut words: Vec<&str> = font.trim().trim_matches('\'').split_whitespace().collect();
        if words.last().is_some_and(|word| word.parse::<f32>().is_ok()) {
            words.pop();
        }
        let whole = words.join(" ");
        while words.len() > 1 && words.last().is_some_and(|word| STYLES.contains(word)) {
            words.pop();
        }
        let family = words.join(" ");
        let mut found = vec![whole];
        if found[0] != family {
            found.push(family);
        }
        found.retain(|family| !family.is_empty());
        found
    }
}

#[cfg(test)]
mod tests {
    use std::sync::atomic::{AtomicUsize, Ordering};

    use super::*;

    struct Folder(PathBuf);

    impl Folder {
        fn new(name: &str) -> Folder {
            let path = std::env::temp_dir().join(format!("tailsocks-fonts-{name}-{}", std::process::id()));
            std::fs::create_dir_all(&path).unwrap();
            Folder(path)
        }

        fn face(&self, name: &str, content: &[u8]) -> Face {
            let path = self.0.join(name);
            std::fs::write(&path, content).unwrap();
            Face { path, index: 0 }
        }
    }

    impl Drop for Folder {
        fn drop(&mut self) {
            let _ = std::fs::remove_dir_all(&self.0);
        }
    }

    /// Two fonts that are always there, and different.
    fn built_in() -> [Vec<u8>; 2] {
        let all = FontDefinitions::default();
        ["Ubuntu-Light", "Hack"].map(|name| all.font_data[name].bytes().to_vec())
    }

    fn one_frame(ctx: &Context) {
        let mut out = ctx.run_ui(Default::default(), |ui| {
            let font = semibold(ui.style(), 15.0);
            ui.label("Text Ж");
            ui.label(eframe::egui::RichText::new("Text Ж").font(font));
            ui.heading("Text Ж");
        });
        out.textures_delta.clear(); // nothing is painted
    }

    fn has(ctx: &Context, font: &FontId, text: &str) -> bool {
        ctx.fonts_mut(|fonts| fonts.has_glyphs(font, text))
    }

    fn regular(face: Face) -> Candidate {
        Candidate { regular: face, semibold: None }
    }

    #[test]
    fn only_a_whole_font_is_used() {
        let [font, _] = built_in();
        assert_eq!(check(&font, 0), Ok(()));
        assert!(check(&font, 1).is_err(), "there is only one");
        for len in [0, 3, 4, 11, 12, 100, font.len() / 2, font.len() - 1] {
            assert!(check(&font[..len], 0).is_err(), "{len} bytes");
        }
        assert!(check(b"wOF2 is not for egui", 0).is_err() && check(&[0; 100], 0).is_err());
        let tables = usize::from(u16::from_be_bytes([font[4], font[5]]));
        let record = |tag: &[u8]| (0..tables).map(|n| 12 + n * 16).find(|at| &font[*at..*at + 4] == tag).unwrap();
        for tag in [&b"cmap"[..], b"head", b"hhea", b"hmtx", b"maxp", b"glyf"] {
            let (mut missing, at) = (font.clone(), record(tag));
            missing[at..at + 4].copy_from_slice(b"none");
            assert!(check(&missing, 0).is_err(), "{tag:?}");
        }
        let (mut no_size, at) = (font.clone(), record(b"head") + 8);
        let head = u32::from_be_bytes(font[at..at + 4].try_into().unwrap()) as usize;
        no_size[head + 18..head + 20].fill(0);
        assert!(check(&no_size, 0).is_err(), "egui would divide by it");

        // The same font in a collection, 16 bytes later.
        let mut collection = b"ttcf\0\x01\0\0\0\0\0\x01\0\0\0\x10".to_vec();
        collection.extend(&font);
        for n in 0..tables {
            let at = 16 + 12 + n * 16 + 8;
            let offset = u32::from_be_bytes(collection[at..at + 4].try_into().unwrap()) + 16;
            collection[at..at + 4].copy_from_slice(&offset.to_be_bytes());
        }
        assert_eq!(check(&collection, 0), Ok(()));
        assert!(check(&collection, 1).is_err() && check(&collection[..14], 0).is_err());
    }

    #[test]
    fn what_cannot_be_read_is_replaced_and_said() {
        let (folder, [font, other]) = (Folder::new("choice"), built_in());
        let missing = Face { path: folder.0.join("missing.ttf"), index: 0 };
        let broken = folder.face("broken.ttf", &font[..1000]);
        let (good, bold) = (folder.face("good.ttf", &font), folder.face("bold.ttf", &other));
        let load = |candidates: &[Candidate]| {
            let mut problems = Vec::new();
            let loaded = super::load(candidates, &mut |problem| problems.push(problem));
            (loaded, problems)
        };

        let both = Candidate { regular: good.clone(), semibold: Some(bold.clone()) };
        let (loaded, problems) = load(&[regular(missing.clone()), regular(broken.clone()), both.clone()]);
        assert_eq!(problems.len(), 2, "{problems:?}");
        assert!(problems[0].contains("missing.ttf") && problems[1].contains("broken.ttf"));
        let loaded = loaded.unwrap();
        assert_eq!((loaded.regular.bytes(), loaded.semibold.unwrap().bytes()), (&font[..], &other[..]));

        // The first one that works is enough, and nothing else is read.
        let (loaded, problems) = load(&[both, regular(missing.clone())]);
        assert!(loaded.is_some() && problems.is_empty(), "{problems:?}");
        // The regular one is used without the other one, which is not the same.
        for (semibold, count) in [(missing.clone(), 1), (broken.clone(), 1), (good.clone(), 0)] {
            let (loaded, problems) = load(&[Candidate { regular: good.clone(), semibold: Some(semibold) }]);
            assert!(loaded.unwrap().semibold.is_none() && problems.len() == count, "{problems:?}");
        }
        let (loaded, problems) = load(&[regular(missing), regular(broken)]);
        assert!(loaded.is_none() && problems.len() == 2);

        let large = folder.face("large.ttf", &[]);
        File::options().write(true).open(&large.path).unwrap().set_len(MOST + 1).unwrap();
        assert!(read(&large).err().unwrap().contains("too large"));
    }

    #[test]
    fn text_can_always_be_drawn() {
        let (folder, [font, other]) = (Folder::new("draw"), built_in());
        let good =
            Candidate { regular: folder.face("good.ttf", &font), semibold: Some(folder.face("bold.ttf", &other)) };
        let load = |candidates: &[Candidate]| super::load(candidates, &mut |problem| panic!("{problem}"));
        for (candidates, with_semibold) in
            [(vec![], false), (vec![regular(good.regular.clone())], false), (vec![good], true)]
        {
            let ctx = Context::default();
            use_fonts(&ctx, load(&candidates));
            ctx.all_styles_mut(restyle);
            one_frame(&ctx);
            let style = ctx.global_style();
            let name = FontFamily::Name(SEMIBOLD.into());
            let family = if with_semibold { name.clone() } else { FontFamily::Proportional };
            assert_eq!(semibold(&style, 15.0), FontId::new(15.0, family.clone()));
            assert_eq!(TextStyle::Heading.resolve(&style).family, family);
            assert_eq!(definitions(load(&candidates)).families.contains_key(&name), with_semibold);
            // Also what only the built-in fonts have.
            for font in [FontId::proportional(13.0), FontId::monospace(13.0), semibold(&style, 13.0)] {
                assert!(has(&ctx, &font, "Phone Ж ё 1055 😀🏠💻"), "{font:?}");
            }
        }
        // Without any fonts of ours, as in the tests of the pages.
        let ctx = Context::default();
        assert_eq!(semibold(&ctx.global_style(), 15.0).family, FontFamily::Proportional);
        one_frame(&ctx);
    }

    #[test]
    fn the_symbols_are_read_once_and_only_if_they_are_needed() {
        let reads = Arc::new(AtomicUsize::new(0));
        let count = reads.clone();
        let ctx = Context::default();
        let [_, hack] = built_in();
        ctx.add_font_provider(Arc::new(Symbols::new(move || {
            count.fetch_add(1, Ordering::Relaxed);
            Some(FontInsert::new("symbols", FontData::from_owned(hack.clone()), Vec::new()))
        })));
        one_frame(&ctx);
        let font = FontId::proportional(13.0);
        assert!(has(&ctx, &font, "Ж"));
        assert_eq!(reads.load(Ordering::Relaxed), 0);
        assert!(has(&ctx, &font, "→"), "Hack has it, the others do not");
        for text in ["→", "漢", "한"] {
            has(&ctx, &font, text);
        }
        assert!(!has(&ctx, &font, "漢"), "it stays a box");
        assert_eq!(reads.load(Ordering::Relaxed), 1);
    }

    /// On a Mac and on Windows, the font is really there. A Linux computer may
    /// have none, and then this only shows that nothing fails.
    #[test]
    fn the_font_of_this_system_can_be_used() {
        let mut problems = Vec::new();
        let candidates = system::candidates(&mut |problem| problems.push(problem));
        let loaded = load(&candidates, &mut |problem| problems.push(problem));
        if cfg!(any(target_os = "macos", windows)) {
            assert!(problems.is_empty(), "{problems:?}");
            let loaded = loaded.as_ref().expect("the system has its font");
            let semibold = loaded.semibold.as_ref().expect("it has a semibold weight");
            assert_ne!(&loaded.regular, semibold, "another file or another weight");
            assert!(read(&system::symbols().unwrap()).is_ok());
        }
        if cfg!(target_os = "macos") {
            let loaded = loaded.as_ref().unwrap();
            let semibold = loaded.semibold.as_ref().unwrap();
            assert!(Arc::ptr_eq(&loaded.regular.font, &semibold.font), "it is in the memory once");
        }
        let ctx = Context::default();
        install(&ctx);
        one_frame(&ctx);
        assert!(has(&ctx, &semibold(&ctx.global_style(), 13.0), "Phone Ж 😀"));
    }

    #[test]
    fn reads_what_a_linux_desktop_says() {
        assert_eq!(linux::gnome("'Cantarell 11'\n"), ["Cantarell"]);
        assert_eq!(linux::gnome("'Ubuntu Sans Medium 11.5'"), ["Ubuntu Sans Medium", "Ubuntu Sans"]);
        assert_eq!(linux::gnome("'Bold'"), ["Bold"]);
        assert!(linux::gnome("''\n").is_empty() && linux::gnome("11").is_empty());

        let kde = "[Colors]\nfont=No,1\n[General]\nfixed=Hack,10\nfont=Noto Sans,10,-1,5,50\n[WM]\nfont=Other,9\n";
        assert_eq!(linux::kde(kde).as_deref(), Some("Noto Sans"));
        assert_eq!(linux::kde("[General]\nname=x\n[WM]\nfont=Other,9"), None, "that is another group");
        assert!(linux::kde("").is_none() && linux::kde("[General]\nfont=\n").is_none());

        let families = ["A-B: C,D\\E".to_owned(), "Noto Sans".to_owned()];
        assert_eq!(linux::pattern(&families, "semibold"), r"A\-B\: C\,D\\E,Noto Sans:semibold");
        let face = |index, path: &str| Some(Face { path: path.into(), index });
        assert_eq!(linux::face("1\t/fonts/a b.ttc\n"), face(1, "/fonts/a b.ttc"));
        assert_eq!(linux::face("262146\t/fonts/variable.ttf\n"), face(2, "/fonts/variable.ttf"));
        for nothing in ["", "\n", "0", "0\t", "x\t/a.ttf"] {
            assert_eq!(linux::face(nothing), None, "{nothing:?}");
        }
    }

    #[test]
    fn the_type_ramp_is_the_one_of_winui() {
        let all = Step::ALL.map(|step| (step.ramp().size, step.ramp().line, step.ramp().strong));
        let expected = [(12.0, 16.0, false), (14.0, 20.0, false), (14.0, 20.0, true)];
        assert_eq!(all[..3], expected);
        assert_eq!((all[3], all[4], all[5]), ((18.0, 24.0, false), (20.0, 28.0, true), (28.0, 36.0, true)));
        for step in Step::ALL {
            let Ramp { size, line, .. } = step.ramp();
            assert!(line >= size + 2.0 && line <= size * 1.5, "{step:?}: a line fits its text");
        }
        let ctx = Context::default();
        let [_, hack] = built_in();
        let icons = Some(FontData::from_owned(hack));
        use_fonts_with(&ctx, None, icons);
        let style = ctx.global_style();
        assert_eq!(Step::Body.font(&style), FontId::proportional(14.0));
        assert_eq!(Step::BodyStrong.font(&style).size, 14.0);
        assert_eq!(Step::Title.font(&style).size, 28.0);
    }

    /// Area W reads these two. The icon font is an optional family, which only
    /// exists if a file was found.
    #[test]
    fn the_icon_font_is_a_family_only_if_it_was_found() {
        let [_, hack] = built_in();
        let family = FontFamily::Name(FLUENT_ICONS.into());
        let without = Context::default();
        use_fonts_with(&without, None, None);
        assert!(!has_fluent_icons(&without));
        assert!(!definitions_with(None, None).families.contains_key(&family));

        let with = Context::default();
        use_fonts_with(&with, None, Some(FontData::from_owned(hack.clone())));
        assert!(has_fluent_icons(&with));
        assert_eq!(FLUENT_ICONS, "fluent-icons");
        let all = definitions_with(None, Some(FontData::from_owned(hack)));
        assert_eq!(all.families[&family], [ICON_FONT.to_owned()]);
        one_frame(&with);
        assert!(has(&with, &FontId::new(10.0, family), "A"), "the family can draw with its font");
        // Everything else is drawn as before.
        assert!(has(&with, &FontId::proportional(13.0), "Phone Ж"));
        // Nothing on this system needs the icon font unless it is Windows.
        assert!(!(system::icons().is_some() && !cfg!(windows)));
    }
}
