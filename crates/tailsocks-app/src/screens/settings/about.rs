//! Two long texts, which take the place of all settings: what's new, and the
//! licences.

use eframe::egui::{self, RichText, ScrollArea, TextStyle, Ui};

use super::super::page as common;
use crate::general::about::{self, Component, Line, Release};
use crate::i18n::I18n;
use crate::ui::Cx;

/// Of a long list, also in a window that is too low for it.
const LEAST_HEIGHT: f32 = 160.0;

pub fn news(ui: &mut Ui, i18n: &I18n, releases: &[Release]) {
    if releases.is_empty() {
        ui.label(i18n.t("general-news-empty"));
    }
    for release in releases {
        let version = match release.version.as_str() {
            "Unreleased" => i18n.t("general-news-unreleased"),
            version => version.to_owned(),
        };
        ui.label(RichText::new(format!("{version}   {}", release.date).trim_end()).heading());
        for line in &release.lines {
            match line {
                Line::Group(text) => {
                    ui.add_space(4.0);
                    ui.strong(text);
                }
                Line::Text(text) => _ = ui.label(text),
                Line::Item(text) => _ = ui.label(format!("•  {text}")),
            }
        }
        ui.add_space(12.0);
    }
}

pub struct Licenses {
    /// `None` if this program has no package.
    all: Option<Result<Vec<Component>, String>>,
    search: String,
    open: Option<Text>,
}

struct Text {
    name: String,
    lines: Vec<String>,
    /// The lines for the width of the window, in characters.
    wrapped: (usize, Vec<String>),
}

impl Licenses {
    pub fn open() -> Licenses {
        let folder = std::env::current_exe().ok().and_then(|program| about::licenses_folder(&program));
        Licenses { all: folder.map(|f| about::components(&f)), search: String::new(), open: None }
    }

    /// `back` is a click on "Back". Returns whether to leave the page.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, back: bool) -> bool {
        if back && self.open.take().is_some() {
            return false;
        }
        if let Some(text) = &mut self.open {
            text.ui(ui);
            return back;
        }
        match &self.all {
            None => _ = ui.label(cx.t("general-licenses-none")),
            Some(Err(why)) => {
                ui.label(cx.t("general-licenses-error"));
                common::bad(ui, cx, why);
            }
            Some(Ok(all)) => {
                let search = egui::TextEdit::singleline(&mut self.search);
                ui.add(search.hint_text(cx.t("general-licenses-search")).desired_width(240.0));
                ui.add_space(4.0);
                let found = search_for(all, &self.search);
                let (height, room) = (ui.spacing().interact_size.y, common::rest(ui, LEAST_HEIGHT));
                ScrollArea::vertical().auto_shrink(false).max_height(room).min_scrolled_height(room).show_rows(
                    ui,
                    height,
                    found.len(),
                    |ui, rows| {
                        for component in &found[rows] {
                            if ui.add(egui::Button::new(&component.name).frame(false).truncate()).clicked() {
                                let lines = about::license_lines(component);
                                self.open = Some(Text { name: component.name.clone(), lines, wrapped: (0, vec![]) });
                            }
                        }
                    },
                );
            }
        }
        back
    }
}

impl Text {
    /// Draws only the lines that are in view: some texts are very long.
    fn ui(&mut self, ui: &mut Ui) {
        ui.strong(&self.name);
        ui.add_space(4.0);
        let font = TextStyle::Monospace.resolve(ui.style());
        let letter = ui.fonts_mut(|f| f.glyph_width(&font, 'm'));
        let width = ((ui.available_width() - 20.0) / letter) as usize;
        if self.wrapped.0 != width {
            self.wrapped = (width, wrap(&self.lines, width));
        }
        let lines = &self.wrapped.1;
        let height = ui.text_style_height(&TextStyle::Monospace);
        let room = common::rest(ui, LEAST_HEIGHT);
        let area = ScrollArea::vertical().auto_shrink(false).max_height(room).min_scrolled_height(room);
        area.show_rows(ui, height, lines.len(), |ui, rows| {
            for line in &lines[rows] {
                ui.add(egui::Label::new(RichText::new(line).monospace()).extend());
            }
        });
    }
}

fn search_for<'a>(all: &'a [Component], text: &str) -> Vec<&'a Component> {
    let text = text.trim().to_lowercase();
    all.iter().filter(|c| c.name.to_lowercase().contains(&text)).collect()
}

/// Breaks lines at spaces so that none has more than `width` characters.
fn wrap(lines: &[String], width: usize) -> Vec<String> {
    let width = width.max(20);
    let mut out = Vec::new();
    for line in lines {
        let mut rest = line.as_str();
        while let Some((end, _)) = rest.char_indices().nth(width) {
            let at = rest[..end].rfind(' ').filter(|at| !rest[..*at].trim().is_empty()).unwrap_or(end);
            out.push(rest[..at].to_owned());
            rest = rest[at..].trim_start();
        }
        out.push(rest.to_owned());
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn breaks_long_lines() {
        let lines = ["one two three four five six".to_owned(), String::new(), "  x".into(), "й".repeat(45)];
        let wrapped = wrap(&lines, 20);
        assert_eq!(wrapped[..4], ["one two three four", "five six", "", "  x"]);
        assert_eq!(wrapped[4..].iter().map(|l| l.chars().count()).collect::<Vec<_>>(), [20, 20, 5]);
        assert_eq!(wrap(&[format!("{}word", " ".repeat(30))], 20).concat().trim(), "word");
    }

    #[test]
    fn searches_names() {
        let all = ["go/Example", "rust/egui-1"].map(|name| Component { name: name.into(), files: vec![] });
        assert_eq!(search_for(&all, " EXAMPLE "), [&all[0]]);
        assert_eq!(search_for(&all, "").len(), 2);
    }
}
