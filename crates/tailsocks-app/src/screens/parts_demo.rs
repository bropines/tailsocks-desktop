//! All shared parts with made-up texts, to look at them. Only `--demo --page
//! parts` shows it, and nothing leads here. So its texts are here too, and not
//! with those of the app.

use eframe::egui::Ui;

use super::page::MEASURE;
use crate::design::layout;
use crate::design::parts::{self, Category, Power, Row, Tab};
use crate::design::{Icon, Tokens, Tone};
use crate::ui::Cx;

#[derive(Default)]
pub struct Screen {
    on: bool,
    theme: usize,
    proxy: usize,
    tab: usize,
    /// The number of the open category, from 1.
    category: usize,
}

impl Screen {
    pub fn header(&mut self, ui: &mut Ui, cx: &Cx) {
        let (t, text) = (Tokens::new(cx.theme), Texts { russian: cx.i18n.is("ru") });
        if self.category == 0 {
            parts::page_header(ui, &t, cx.i18n, text.get("Shared parts", "Общие компоненты"), |_| {});
        } else if parts::sub_header(ui, &t, cx.i18n, text.get("Protection", "Защита"), |_| {}) {
            self.category = 0;
        }
    }

    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx) {
        let (t, i18n, text) = (Tokens::new(cx.theme), cx.i18n, Texts { russian: cx.i18n.is("ru") });
        layout::page(ui, |ui| {
            layout::measure(ui, MEASURE, |ui| {
                for (power, state) in [
                    (Power::Off, text.get("Disconnected", "Отключён")),
                    (Power::Connecting, text.get("Connecting…", "Подключается…")),
                    (Power::Connected, text.get("Connected", "Подключён")),
                    (Power::Blocked, text.get("The kill switch is blocking", "Kill switch блокирует")),
                    (Power::NeedsLogin, text.get("Needs a login", "Нужно войти")),
                    (Power::Error, text.get("Does not work", "Не работает")),
                    (Power::Unknown, text.get("Unknown", "Неизвестно")),
                ] {
                    let action = (power != Power::Unknown).then_some(text.get("An action", "Действие"));
                    ui.push_id(state, |ui| parts::power_button(ui, &t, power, state, action));
                    parts::gap(ui);
                }

                let tab = |page, title, count| Tab { page, title, count };
                let all = [
                    tab(0, text.get("All", "Все"), Some(12)),
                    tab(1, text.get("Online", "В сети"), Some(5)),
                    tab(2, text.get("Exit nodes", "Exit nodes"), Some(0)),
                    tab(3, text.get("Shared with you", "С вами поделились"), None),
                ];
                self.tab = parts::tabs(ui, &t, "demo", self.tab, &all).unwrap_or(self.tab);
                parts::gap(ui);

                let why = text.get(
                "If there is no route through the exit node, connections are refused.\nOtherwise they would go out directly.",
                "Если маршрута через exit node нет, подключения отклоняются.\nИначе они пошли бы напрямую.",
            );
                let long = why.repeat(20);
                let values = |all: &[&str]| all.iter().map(|text| text.to_string()).enumerate().collect::<Vec<_>>();
                let themes = values(&[
                    text.get("System", "Как в системе"),
                    text.get("Light", "Светлая"),
                    text.get("Dark", "Тёмная"),
                ]);
                let proxies = values(&["SOCKS5", "HTTP", "HTTPS", text.get("No proxy", "Без прокси")]);
                parts::setting_group(ui, &t, i18n, text.get("Protection", "Защита"), |group| {
                    let working = text.get("On, nothing is blocked now", "Включён, ничего не блокирует");
                    let row = Row::new("Kill switch").icon(Icon::Shield).info(why);
                    group.switch(row.state(Tone::Good, working), &mut self.on);
                    let reason = text.get("First turn on the kill switch", "Сначала включите kill switch");
                    let row = Row::new(text.get("Local network", "Локальная сеть")).info(&long);
                    group.switch(row.blocked((!self.on).then_some(reason)), &mut false);
                    let row = Row::new(text.get("Theme", "Тема"));
                    self.theme = group.choice(row, &self.theme, &themes).unwrap_or(self.theme);
                    let row = Row::new(text.get("Proxy for the control server", "Прокси для управляющего сервера"));
                    self.proxy = group.choice(row.info(why), &self.proxy, &proxies).unwrap_or(self.proxy);
                    let row = Row::new(text.get("Folder", "Папка")).line("/home/alice/Downloads/TailSocks");
                    group.button(row.icon(Icon::File), text.get("Change…", "Изменить…"));
                    group.fact(Row::new("SOCKS5").line("127.0.0.1:1055"));
                    group.link(Row::new(text.get("Advanced", "Дополнительно")));
                });
                parts::gap(ui);

                let all = [
                    Category {
                        page: 1,
                        icon: Icon::Settings,
                        title: text.get("General", "Общие"),
                        line: text.get("Language, theme, start at login", "Язык, тема, запуск при входе"),
                    },
                    Category {
                        page: 2,
                        icon: Icon::Shield,
                        title: text.get("Protection and proxies", "Защита и прокси"),
                        line: text.get("The kill switch is on", "Kill switch включён"),
                    },
                ];
                self.category = parts::categories(ui, &t, i18n, &all).unwrap_or(self.category);
                parts::gap(ui);

                let (title, line) =
                    (text.get("No devices", "Устройств нет"), text.get("Connect first.", "Подключитесь."));
                parts::empty_state(ui, &t, Icon::Devices, title, line, Some(text.get("Connect", "Подключить")));
            })
        });
    }
}

struct Texts {
    russian: bool,
}

impl Texts {
    fn get(&self, english: &'static str, russian: &'static str) -> &'static str {
        if self.russian { russian } else { english }
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use eframe::egui::ScrollArea;
    use pinus_egui_kit::theme::Preset;
    use tailsocks_backend::Backend;

    use super::*;
    use crate::design::parts::testing::{SMALLEST, USUAL, Window};
    use crate::ui::Page;

    /// From its top to its end, also the page of a category.
    #[test]
    fn all_parts_fit_into_the_window() {
        let backend: Arc<dyn Backend> = crate::demo::backend(false);
        let view = backend.view();
        for (preset, size) in Preset::ALL.into_iter().flat_map(|preset| [(preset, SMALLEST), (preset, USUAL)]) {
            let theme = preset.theme(true);
            for (language, last) in [("en", "No devices"), ("ru", "Устройств нет")] {
                for category in [0, 1] {
                    let mut window = Window::new(preset, language, size);
                    let mut screen = Screen { category, ..Screen::default() };
                    let (mut offset, mut height, mut seen) = (0.0, 1.0, false);
                    while offset < height {
                        for _ in 0..2 {
                            height = window.frame(vec![], |ui, _, i18n| {
                                let (mut account, mut page) = (None, Page::Parts);
                                let (backend, view, theme) = (&backend, &view, &theme);
                                let cx = Cx { backend, view, i18n, theme, account: &mut account, page: &mut page };
                                screen.header(ui, &cx);
                                let area = ScrollArea::vertical().auto_shrink(false).vertical_scroll_offset(offset);
                                let content = |ui: &mut Ui| {
                                    ui.set_max_width(ui.available_width() - 12.0);
                                    screen.ui(ui, &cx);
                                };
                                area.show(ui, content).content_size.y
                            });
                        }
                        window.assert_fits(&format!("{preset:?} {language} {size:?} at {offset}"));
                        seen |= window.shows(last);
                        offset += 200.0;
                    }
                    assert!(seen, "{preset:?} {language} {size:?}: it ends with {last:?}");
                }
            }
        }
    }
}
