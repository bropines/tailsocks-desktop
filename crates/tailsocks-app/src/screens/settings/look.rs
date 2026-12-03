//! How the app looks: the language, the theme, the home page and the window.

use eframe::egui::Ui;

use super::super::home;
use super::rows::{self, Words};
use super::{Screen, icon};
use crate::design::{Tone, parts};
use crate::general::General;
use crate::general::store::{Language, SCALES, Theme};
use crate::ui::Cx;

/// What a theme is called, as a message.
pub fn theme(theme: Theme) -> &'static str {
    match theme {
        Theme::System => "general-theme-system",
        Theme::Light => "general-theme-light",
        Theme::Dark => "general-theme-dark",
    }
}

pub fn ui(screen: &mut Screen, ui: &mut Ui, cx: &mut Cx) {
    let general = screen.general.general.clone();
    app(ui, cx, &general);
    parts::gap(ui);
    icon::ui(&mut screen.pictures, ui, cx, &general);
    parts::gap(ui);
    home::settings(ui, cx, &general);
}

fn app(ui: &mut Ui, cx: &Cx, general: &General) {
    let settings = general.settings();
    let languages = [
        (Language::System, cx.t("general-language-system")),
        (Language::Russian, cx.t("general-language-ru")),
        (Language::English, cx.t("general-language-en")),
        (Language::Japanese, cx.t("general-language-ja")),
        (Language::Korean, cx.t("general-language-ko")),
        (Language::ChineseSimplified, cx.t("general-language-zh-cn")),
        (Language::ChineseTraditional, cx.t("general-language-zh-tw")),
    ];
    let themes = [Theme::System, Theme::Light, Theme::Dark].map(|value| (value, cx.t(theme(value))));
    let scales = SCALES.map(|scale| (scale, format!("{scale}%")));
    rows::group(ui, cx, "", false, |group| {
        let mut row = Words::new(cx, "general-language", &[]);
        if let Some(note) = font_warning(cx.i18n, crate::design::fonts::cjk_missing(cx.i18n.code())) {
            row = row.state(Tone::Bad, note);
        }
        if let Some(language) = group.choice(row.row(), &settings.language, &languages) {
            general.choose_language(language);
        }
        let row = Words::new(cx, "general-theme", &[]);
        if let Some(theme) = group.choice(row.row(), &settings.theme, &themes) {
            general.choose_theme(theme);
        }
        let row = Words::new(cx, "general-scale", &[]);
        if let Some(scale) = group.choice(row.row(), &settings.scale(), &scales) {
            general.change(|s| s.scale = scale);
        }
    });
}

fn font_warning(i18n: &crate::i18n::I18n, missing: bool) -> Option<String> {
    missing.then(|| i18n.t("general-language-font-missing"))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn settings_font_warning_is_translated_when_missing() {
        for lang in ["en", "ru", "ja", "ko", "zh-CN", "zh-TW"] {
            let i18n = crate::i18n::I18n::new(Some(lang));
            assert!(i18n.has("general-language-font-missing"));
            let warning = font_warning(&i18n, true).unwrap();
            assert!(!warning.is_empty());
            assert!(warning.contains("Noto Sans CJK"));
            assert_eq!(font_warning(&i18n, false), None);
        }
        assert!(font_warning(&crate::i18n::I18n::new(Some("ru")), true).unwrap().contains("шрифт"));
    }
}
