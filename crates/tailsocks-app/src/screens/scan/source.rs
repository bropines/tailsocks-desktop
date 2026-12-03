//! Where a picture with a code comes from: a file, the clipboard, or a file
//! that is dropped on the page. Nothing else ever starts to read one.

use eframe::egui::{Context, Ui};

use crate::design::parts::{self, Row};
use crate::design::{Icon, Tokens, Tone};
use crate::i18n::I18n;
use crate::scan::{Place, Problem, Reader};
use crate::system::{Pick, Picked, System, Task};

/// Why nothing was read.
enum Trouble {
    Picture(Problem),
    NoDialog,
    /// Several files were dropped, or chosen.
    Several,
}

#[derive(Default)]
pub struct Source {
    picking: Option<Task<Picked>>,
    reading: Option<Task<Result<String, Problem>>>,
    /// The next one. Only one is read at a time, and its answer does not count
    /// if there is a next one.
    next: Option<Place>,
    trouble: Option<Trouble>,
    pub system: System,
    pub reader: Reader,
}

impl Source {
    /// Nobody waits for an answer any more.
    pub fn forget(&mut self) {
        *self = Source { system: self.system, reader: self.reader, ..Source::default() };
    }

    fn read(&mut self, ctx: &Context, place: Place) {
        self.trouble = None;
        if self.reading.is_some() {
            self.next = Some(place);
        } else {
            self.reading = Some((self.reader.read)(ctx, place));
        }
    }

    /// Reads a file that was dropped on the window, and says whether there was
    /// any. Call it in each frame while the page is open.
    pub fn take_dropped(&mut self, ctx: &Context) -> bool {
        let dropped = ctx.input(|i| i.raw.dropped_files.iter().map(|f| f.path().to_owned()).collect::<Vec<_>>());
        self.take_files(ctx, dropped)
    }

    fn take_files(&mut self, ctx: &Context, mut files: Vec<std::path::PathBuf>) -> bool {
        match files.len() {
            0 => return false,
            1 => self.read(ctx, Place::File(files.remove(0))),
            _ => self.trouble = Some(Trouble::Several),
        }
        true
    }

    /// Returns the text of a code, once.
    pub fn poll(&mut self, ctx: &Context) -> Option<String> {
        if let Some(picked) = self.picking.as_ref().and_then(Task::take) {
            self.picking = None;
            match picked {
                Picked::Paths(files) => _ = self.take_files(ctx, files),
                Picked::NoDialog => self.trouble = Some(Trouble::NoDialog),
                Picked::Canceled => {}
            }
        }
        let read = self.reading.as_ref().and_then(Task::take)?;
        self.reading = None;
        if let Some(next) = self.next.take() {
            self.read(ctx, next);
            return None;
        }
        read.map_err(|problem| self.trouble = Some(Trouble::Picture(problem))).ok()
    }

    pub fn ui(&mut self, ui: &mut Ui, t: &Tokens, i18n: &I18n) {
        let (mut pick, mut paste) = (false, false);
        let can = self.picking.is_none() && self.reading.is_none();
        parts::setting_group(ui, t, i18n, &i18n.t("scan-from"), |group| {
            let (title, line, info) = (i18n.t("scan-file"), i18n.t("scan-file-line"), i18n.t("scan-file-info"));
            let row = Row::new(&title).icon(Icon::File).line(&line).info(&info);
            pick = group.button_if(can, row, &i18n.t("scan-file-choose")).clicked();
            let (title, info) = (i18n.t("scan-clipboard"), i18n.t("scan-clipboard-info"));
            let row = Row::new(&title).icon(Icon::Copy).info(&info);
            paste = group.button_if(can, row, &i18n.t("scan-clipboard-read")).clicked();
        });
        if pick {
            self.trouble = None;
            self.picking = Some((self.system.pick)(ui.ctx(), Pick::File));
        } else if paste {
            self.read(ui.ctx(), Place::Clipboard);
        }
        if self.reading.is_some() {
            parts::waiting(ui, &i18n.t("scan-reading"));
        }
        let Some(trouble) = &self.trouble else { return };
        let (id, reason) = match trouble {
            Trouble::Picture(problem @ Problem::Failed(reason)) => (problem.id(), reason.as_str()),
            Trouble::Picture(problem) => (problem.id(), ""),
            Trouble::NoDialog => ("scan-no-dialog", ""),
            Trouble::Several => ("scan-several-files", ""),
        };
        parts::notice(ui, t, Tone::Bad, &i18n.t(id), |ui| {
            if !reason.is_empty() {
                parts::hint(ui, t, reason);
            }
        });
    }
}

/// A source whose reader answers with the name of the file, or if it ends with
/// "bad" with a problem. The clipboard has "copied".
#[cfg(test)]
pub fn fake() -> Source {
    let read = |_: &Context, place: Place| {
        Task::done(match place {
            Place::Clipboard => Ok("copied".into()),
            Place::File(path) if path.ends_with("bad") => Err(Problem::Failed("the disk is gone".into())),
            Place::File(path) => Ok(path.file_name().unwrap().to_string_lossy().into_owned()),
        })
    };
    let pick = |_: &Context, what| {
        assert_eq!(what, Pick::File);
        Task::done(Picked::Paths(vec!["/pictures/picked".into()]))
    };
    Source { reader: Reader { read }, system: System { pick, ..System::default() }, ..Source::default() }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::screens::nodes::testing::Window;
    use crate::ui::Cx;

    #[test]
    fn only_a_click_or_a_dropped_file_reads() {
        let mut window = Window::new(vec![]);
        let (mut source, mut texts) = (fake(), Vec::new());
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            texts.extend(source.poll(ui.ctx()));
            source.ui(ui, &Tokens::new(cx.theme), cx.i18n);
        };
        window.settle(&mut draw);
        window.click("Read", &mut draw);
        window.click("Choose…", &mut draw);
        assert_eq!(texts, ["copied", "picked"], "and not before");
    }

    #[test]
    fn says_why_nothing_was_read() {
        let mut window = Window::new(vec![]);
        let mut source = fake();
        let ctx = Context::default();
        assert!(!source.take_files(&ctx, vec![]));
        assert!(source.take_files(&ctx, vec!["/a".into(), "/b".into()]));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            assert_eq!(source.poll(ui.ctx()), None);
            source.ui(ui, &Tokens::new(cx.theme), cx.i18n);
        };
        window.settle(&mut draw);
        assert!(window.shows("one picture"), "{:?}", window.texts());

        assert!(source.take_files(&ctx, vec!["/bad".into()]));
        let mut draw = |ui: &mut Ui, cx: &mut Cx| {
            assert_eq!(source.poll(ui.ctx()), None);
            source.ui(ui, &Tokens::new(cx.theme), cx.i18n);
        };
        window.settle(&mut draw);
        assert!(window.shows("the disk is gone") && !window.shows("one picture"), "{:?}", window.texts());
    }

    /// The user has changed their mind, so the first answer is an old one.
    #[test]
    fn the_last_picture_counts() {
        let (mut source, ctx) = (fake(), Context::default());
        for file in ["/first", "/second", "/third"] {
            assert!(source.take_files(&ctx, vec![file.into()]));
        }
        assert_eq!((source.poll(&ctx), source.poll(&ctx), source.poll(&ctx)), (None, Some("third".into()), None));
        source.take_files(&ctx, vec!["/fourth".into()]);
        source.forget();
        assert_eq!(source.poll(&ctx), None, "the page was closed");
    }

    #[test]
    fn every_problem_has_a_text() {
        use Problem::*;
        for language in ["en", "ru"] {
            let i18n = I18n::new(Some(language));
            let all = [Empty, TooBig, TooManyPixels, WrongType, Broken, NoCode, Several, NotText, Slow];
            for problem in all.into_iter().chain([Failed(String::new())]) {
                assert!(i18n.has(problem.id()), "{language}: {problem:?}");
            }
        }
    }
}
