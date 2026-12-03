//! The two ways from the page of the files to the settings that belong to
//! them. They only open what is already in the settings, as a result of the
//! search does, so the page of the files itself stays as it is.

use eframe::egui::Ui;

use crate::design::Tokens;
use crate::design::parts;
use crate::i18n::I18n;

/// The message of the button and the title of the setting that it shows.
/// Taildrop is sent and received; the settings of Taildrive are those of
/// the proxy that reads the shared folders (they come with the switch that
/// shows them, as everywhere).
pub const LINKS: [(&str, &str); 2] =
    [("files-settings-taildrop", "more-watch"), ("files-settings-drive", "drive-guard-redirects")];

/// Returns the title of the setting that was clicked.
pub fn show(ui: &mut Ui, t: &Tokens, i18n: &I18n) -> Option<&'static str> {
    let mut clicked = None;
    ui.horizontal_wrapped(|ui| {
        for (text, setting) in LINKS {
            if ui.add(parts::button(t, &i18n.t(text), false)).clicked() {
                clicked = Some(setting);
            }
        }
    });
    clicked
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::screens::settings::table;

    #[test]
    fn both_lead_to_a_setting_that_exists() {
        for (text, setting) in LINKS {
            assert!(table::category_of(setting).is_some(), "{setting}");
            assert!(table::is_here(setting, crate::design::look::Os::THIS), "{setting}");
            for language in ["en", "ru", "ja", "ko", "zh-CN", "zh-TW"] {
                assert!(I18n::new(Some(language)).has(text), "{language}: {text}");
            }
        }
    }
}
