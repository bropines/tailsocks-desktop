//! Colours in the text of a policy, as in Android's `PolicyHighlight.kt`, with
//! the tokens of its `HuJson.kt` (a9dae8cc). They only change how the text
//! looks. The quotes, brackets and comment marks say the same without them,
//! and a comment is also slanted and a mistake underlined.

use std::ops::Range;
use std::sync::Arc;

use eframe::egui::cache::FramePublisher;
use eframe::egui::text::{ByteIndex, LayoutJob, LayoutSection, TextFormat};
use eframe::egui::{Color32, FontId, Galley, Id, Stroke, Ui};

use crate::design::{Tokens, Tone};

/// A longer text has no colours, as in Android, and the page says so. At this
/// size, a new layout takes about 5 ms in a release build (M4, see the test of
/// the time), and almost nothing if nothing has changed.
pub const MOST: usize = 200 << 10;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Kind {
    Space,
    Key,
    String,
    /// A number, or `true`, `false` or `null`.
    Value,
    Mark,
    Comment,
    Mistake,
}

/// All bytes of the text, in order. It accepts any text.
fn tokens(text: &str) -> Vec<(Kind, Range<usize>)> {
    let mut out: Vec<(Kind, Range<usize>)> = Vec::new();
    // The last string, if there are only spaces and comments after it.
    let mut string = None;
    let mut at = 0;
    while let Some(first) = text[at..].chars().next() {
        let rest = &text[at..];
        let while_ = |is: fn(char) -> bool| rest.find(|c| !is(c)).unwrap_or(rest.len());
        let (kind, length) = match first {
            c if c.is_whitespace() => (Kind::Space, while_(char::is_whitespace)),
            '/' if rest.starts_with("//") => (Kind::Comment, rest.find('\n').unwrap_or(rest.len())),
            '/' if rest.starts_with("/*") => (Kind::Comment, rest[2..].find("*/").map_or(rest.len(), |end| end + 4)),
            '"' => (Kind::String, string_length(rest)),
            '{' | '}' | '[' | ']' | ':' | ',' => (Kind::Mark, 1),
            '-' | '0'..='9' => (Kind::Value, while_(|c| c.is_alphanumeric() || ".+-".contains(c))),
            c if c.is_alphabetic() => {
                let length = while_(char::is_alphanumeric);
                let known = ["true", "false", "null"].contains(&&rest[..length]);
                (if known { Kind::Value } else { Kind::Mistake }, length)
            }
            c => (Kind::Mistake, c.len_utf8()),
        };
        match kind {
            Kind::String => string = Some(out.len()),
            Kind::Space | Kind::Comment => {}
            _ => {
                if let Some(key) = string.take().filter(|_| first == ':') {
                    out[key].0 = Kind::Key;
                }
            }
        }
        out.push((kind, at..at + length));
        at += length;
    }
    out
}

/// Until its closing quote, or the end of its line if there is none.
fn string_length(text: &str) -> usize {
    let mut escaped = false;
    for (at, c) in text.char_indices().skip(1) {
        match c {
            '\n' => return at,
            '"' if !escaped => return at + 1,
            _ => escaped = c == '\\' && !escaped,
        }
    }
    text.len()
}

/// How all of it looks. Another one needs another layout.
#[derive(Clone, PartialEq)]
struct Look {
    font: FontId,
    height: f32,
    width: f32,
    scale: f32,
    /// Text, strings, values, marks and comments, and mistakes.
    colors: [Color32; 5],
}

impl Look {
    fn format(&self, kind: Kind) -> TextFormat {
        let [text, string, value, weak, mistake] = self.colors;
        let color = match kind {
            Kind::Space | Kind::Key => text,
            Kind::String => string,
            Kind::Value => value,
            Kind::Mark | Kind::Comment => weak,
            Kind::Mistake => mistake,
        };
        let mut format = TextFormat::simple(self.font.clone(), color);
        format.line_height = Some(self.height);
        format.italics = kind == Kind::Comment;
        if kind == Kind::Mistake {
            format.underline = Stroke::new(1.0, color);
        }
        format
    }

    /// The same text in any case.
    fn job(&self, text: &str) -> LayoutJob {
        let mut job = LayoutJob { text: text.to_owned(), ..LayoutJob::default() };
        job.wrap.max_width = self.width;
        job.keep_trailing_whitespace = true; // as in a field without colours
        let all = if text.len() <= MOST { tokens(text) } else { Vec::new() };
        if all.is_empty() {
            let byte_range = ByteIndex(0)..ByteIndex(text.len());
            job.sections = vec![LayoutSection { leading_space: 0.0, byte_range, format: self.format(Kind::Space) }];
        }
        let mut last = None;
        for (kind, range) in all {
            // Spaces look the same in all parts but a mistake, so there are
            // fewer parts.
            let same = last == Some(kind) || kind == Kind::Space && last.is_some_and(|last| last != Kind::Mistake);
            match job.sections.last_mut().filter(|_| same) {
                Some(section) => section.byte_range.end = ByteIndex(range.end),
                None => {
                    let byte_range = ByteIndex(range.start)..ByteIndex(range.end);
                    job.sections.push(LayoutSection { leading_space: 0.0, byte_range, format: self.format(kind) });
                    last = Some(kind);
                }
            }
        }
        job
    }
}

/// The layout of the last frame. egui's own cache would need a copy of the
/// text and all its parts in each frame to find it.
struct Kept {
    look: Look,
    galley: Arc<Galley>,
    /// A tiny layout from egui's cache. When egui makes the images of the
    /// letters again, it makes this again as well, and then `galley` is wrong.
    probe: Arc<Galley>,
}

/// It only stays from one frame to the next, so a hidden page keeps nothing.
type Cache = FramePublisher<Id, Arc<Kept>>;

/// Instead of the layout of a field with this ID. The text stays the same.
pub fn layout(ui: &Ui, t: &Tokens, id: Id, font: &FontId, text: &str, width: f32) -> Arc<Galley> {
    let probe = ui.fonts_mut(|fonts| fonts.layout_no_wrap("x".to_owned(), font.clone(), t.text));
    let look = Look {
        font: font.clone(),
        height: ui.fonts_mut(|fonts| fonts.row_height(font)) + ui.spacing().extra_text_line_spacing,
        width,
        scale: ui.pixels_per_point(),
        colors: [t.text, t.tone(Tone::Good), t.tone(Tone::Warn), t.weak, t.tone(Tone::Bad)],
    };
    let old = ui.memory_mut(|memory| memory.caches.cache::<Cache>().get(&id).cloned());
    let still = |kept: &Arc<Kept>| kept.look == look && Arc::ptr_eq(&kept.probe, &probe) && kept.galley.text() == text;
    let kept = old.filter(still).unwrap_or_else(|| {
        let galley = ui.fonts_mut(|fonts| fonts.layout_job(look.job(text)));
        Arc::new(Kept { look, galley, probe })
    });
    ui.memory_mut(|memory| memory.caches.cache::<Cache>().set(id, kept.clone()));
    kept.galley.clone()
}

#[cfg(test)]
mod tests {
    use std::time::{Duration, Instant};

    use eframe::egui::{Context, RawInput};
    use pinus_egui_kit::theme::Preset;
    use tailsocks_backend::protocol::admin_policy::MAX;

    use super::*;

    fn kinds(text: &str) -> Vec<(Kind, &str)> {
        tokens(text).into_iter().filter(|(kind, _)| *kind != Kind::Space).map(|(kind, at)| (kind, &text[at])).collect()
    }

    #[test]
    fn knows_the_parts_of_a_policy() {
        use Kind::*;
        let text = "{ // ключ\n\"a\\\"b\" /* x */ : [\"v\", -1.5e+3, true, nope, 'я',], \"k\": {}}";
        let want = [
            (Mark, "{"),
            (Comment, "// ключ"),
            (Key, "\"a\\\"b\""),
            (Comment, "/* x */"),
            (Mark, ":"),
            (Mark, "["),
            (String, "\"v\""),
            (Mark, ","),
            (Value, "-1.5e+3"),
            (Mark, ","),
            (Value, "true"),
            (Mark, ","),
            (Mistake, "nope"),
            (Mark, ","),
            (Mistake, "'"),
            (Mistake, "я"),
            (Mistake, "'"),
            (Mark, ","),
            (Mark, "]"),
            (Mark, ","),
            (Key, "\"k\""),
            (Mark, ":"),
            (Mark, "{"),
            (Mark, "}"),
            (Mark, "}"),
        ];
        assert_eq!(kinds(text), want);
        // What has no end goes on until the end of its line, or of the text.
        assert_eq!(kinds("\"x\\\n1"), [(String, "\"x\\"), (Value, "1")]);
        assert_eq!(kinds("\"\\\\\"1"), [(String, "\"\\\\\""), (Value, "1")]);
        assert_eq!(kinds("/*я"), [(Comment, "/*я")]);
        assert_eq!(kinds("/*/"), [(Comment, "/*/")]);
        // A comma is not in between.
        assert_eq!(kinds("\"a\",:")[0].0, String);
    }

    fn look(width: f32) -> Look {
        let colors = [1, 2, 3, 4, 5].map(Color32::from_gray);
        Look { font: FontId::monospace(12.0), height: 15.0, width, scale: 1.0, colors }
    }

    #[test]
    fn the_text_is_always_the_same() {
        let long = "\"я\": 1, // x\n".repeat(MOST / 8);
        for text in ["", "я", "\"", "/*", "{\r\n\t\"a\": [1],\r\n} // end", "🦀 \"🦀\\", "\u{0}\u{feff}", long.as_str()]
        {
            for end in text.char_indices().map(|(at, _)| at).take(40).chain([text.len()]) {
                let part = &text[..end];
                let job = look(300.0).job(part);
                assert_eq!(job.text, part);
                let mut at = 0;
                for section in &job.sections {
                    assert_eq!(section.byte_range.start.0, at, "{part:?}");
                    at = section.byte_range.end.0;
                    assert!(part.is_char_boundary(at), "{part:?}");
                }
                assert_eq!(at, part.len());
            }
        }
        assert_eq!(look(300.0).job(&long).sections.len(), 1, "a long one has no colours");
        let all = look(300.0);
        assert!(all.format(Kind::Comment).italics && all.format(Kind::Mistake).underline != Stroke::NONE);
        assert!(!all.format(Kind::String).italics && all.format(Kind::String).underline == Stroke::NONE);
    }

    /// Draws one frame, and returns when egui wants the next one.
    fn frame(ctx: &Context, draw: impl FnMut(&mut Ui)) -> Option<Duration> {
        let mut output = ctx.run_ui(RawInput::default(), draw);
        output.textures_delta.clear(); // nothing is painted
        output.viewport_output.values().map(|viewport| viewport.repaint_delay).min()
    }

    /// How long drawing each of the texts takes, in milliseconds.
    fn times<'a>(texts: impl IntoIterator<Item = &'a str>) -> Vec<f32> {
        let (ctx, t) = (Context::default(), Tokens::new(&Preset::Fluent.theme(true)));
        let mut time = |text: &str| {
            let began = Instant::now();
            frame(&ctx, |ui| {
                let galley = layout(ui, &t, Id::unique("x"), &FontId::monospace(12.0), text, 500.0);
                assert_eq!(galley.text(), text);
            });
            began.elapsed().as_secs_f32() * 1000.0
        };
        texts.into_iter().map(&mut time).collect()
    }

    #[test]
    fn a_layout_is_only_made_for_another_text_or_look() {
        let ctx = Context::default();
        let dark = Tokens::new(&Preset::Fluent.theme(true));
        let light = Tokens::new(&Preset::Fluent.theme(false));
        let (id, font) = (Id::unique("x"), FontId::monospace(12.0));
        let usual = |ui: &Ui| layout(ui, &dark, id, &font, "{}", 500.0);
        frame(&ctx, |ui| {
            for other in [
                layout(ui, &dark, id, &font, "[]", 500.0),
                layout(ui, &light, id, &font, "{}", 500.0),
                layout(ui, &dark, id, &font, "{}", 100.0),
                layout(ui, &dark, id, &FontId::monospace(20.0), "{}", 500.0),
            ] {
                let first = usual(ui);
                assert!(!Arc::ptr_eq(&first, &other) && Arc::ptr_eq(&first, &usual(ui)));
            }
        });

        // It stays in each frame that draws it, which asks for no more frames
        // by itself. egui wants some at first.
        let mut kept = None;
        frame(&ctx, |ui| kept = Some(usual(ui)));
        let kept = kept.unwrap();
        let mut next = None;
        for _ in 0..10 {
            next = frame(&ctx, |ui| assert!(Arc::ptr_eq(&kept, &usual(ui))));
        }
        assert!(next.is_none_or(|delay| delay > Duration::from_secs(1)), "{next:?}");

        // It is gone when nothing has drawn it.
        assert!(Arc::strong_count(&kept) > 1);
        frame(&ctx, |_| {});
        frame(&ctx, |_| {});
        assert_eq!(Arc::strong_count(&kept), 1);
    }

    /// The letters in a layout are places in one image. If that is a new one,
    /// an old layout would draw something else.
    #[test]
    fn a_new_image_of_the_letters_makes_a_new_layout() {
        let (ctx, t) = (Context::default(), Tokens::new(&Preset::Fluent.theme(true)));
        let font = FontId::monospace(12.0);
        let mut seen = Vec::new();
        for n in 0..4 {
            if n == 2 {
                ctx.all_styles_mut(|style| {
                    let hinting = &mut style.visuals.text_options.font_hinting;
                    *hinting = !*hinting;
                });
            }
            frame(&ctx, |ui| seen.push(layout(ui, &t, Id::unique("x"), &font, "{}", 500.0)));
        }
        let same: Vec<bool> = seen.windows(2).map(|two| Arc::ptr_eq(&two[0], &two[1])).collect();
        assert_eq!(same, [true, false, true]);
    }

    /// Prints the times. They depend on the computer, so nothing is checked.
    #[test]
    #[ignore = "it measures the time"]
    fn how_long_it_takes() {
        let line = "    {\"action\": \"accept\", \"src\": [\"group:dev\"], \"dst\": [\"tag:web:443\"]}, // 1\n";
        for size in [20 << 10, MOST, MAX] {
            let text = line.repeat(size / line.len());
            let typed = format!("{}x{}", &text[..text.len() / 2], &text[text.len() / 2..]);
            let took = times([text.as_str(), &text, &text, &typed, &typed]);
            let sections = look(500.0).job(&text).sections.len();
            println!("{} KB, {sections} parts: first, same, same, typed, same: {took:.1?} ms", text.len() >> 10);
        }
        let text = line.repeat(MAX / line.len());
        let began = Instant::now();
        let count = tokens(&text).len();
        println!("CONTROL: the {count} parts of {} KB alone: {:?}", text.len() >> 10, began.elapsed());
    }
}
