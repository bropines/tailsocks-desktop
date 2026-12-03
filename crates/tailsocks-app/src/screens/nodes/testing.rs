//! Runs a screen without a window, for the tests of many screens.

use std::sync::{Arc, Mutex};

use eframe::egui::{self, Event, FontFamily, Id, Modifiers, PointerButton, Pos2, RawInput, Rect, Shape, Ui, pos2};
use pinus_egui_kit::theme::{Preset, Theme};
use tailsocks_backend::{Account, Backend, Fake, Link, Node, Process, Snapshot, View};

use crate::i18n::I18n;
use crate::ui::{Cx, Page};

pub fn node(id: &str, name: &str, os: &str, n: usize, online: bool) -> Node {
    let ips = vec![format!("100.64.{}.{}", n / 256, n % 256), format!("fd7a:115c:a1e0::{n:x}")];
    Node { id: id.into(), name: format!("{name}.example.ts.net"), os: os.into(), ips, online, ..Node::default() }
}

/// A connected account with `count` other devices. Every second one is
/// online and every tenth one offers an exit node.
pub fn account(count: usize) -> Account {
    let peer = |n: usize| {
        let os = ["linux", "windows", "macOS", "android", "iOS"][n % 5];
        let peer = node(&format!("n{n}"), &format!("host-{n:04}"), os, n, n.is_multiple_of(2));
        Node { exit_node_option: n.is_multiple_of(10), ..peer }
    };
    Account {
        id: "a1".into(),
        name: "Personal".into(),
        socks_addr: "127.0.0.1:1055".into(),
        process: Process::Running,
        state: "Running".into(),
        node: Some(node("self", "laptop", "macOS", 5000, true)),
        peers: (1..=count).map(peer).collect(),
        ..Account::default()
    }
}

pub type Draw<'a> = &'a mut dyn FnMut(&mut Ui, &mut Cx);

pub struct Window {
    pub fake: Arc<Fake>,
    pub account: Option<String>,
    pub page: Page,
    pub copied: Option<String>,
    /// All links that the browser was asked to open.
    pub opened: Vec<String>,
    pub time: f64,
    pub minimized: Option<bool>,
    pub occluded: Option<bool>,
    /// Held while clicking, such as Shift.
    pub modifiers: Modifiers,
    /// At first about what is left for a page in the smallest window.
    pub size: egui::Vec2,
    /// What can be seen of the last frame.
    texts: Vec<(String, Rect)>,
    /// What [`Window::walk`] checks of the same texts.
    looks: Vec<LookOfText>,
    /// What a screen reader got from the last frame.
    heard: Vec<egui::accesskit::Node>,
    ctx: egui::Context,
    pub i18n: I18n,
    theme: Theme,
}

struct LookOfText {
    rows: usize,
    /// Its window or a list cuts something off at its left or right side.
    cut: bool,
    /// The lines of logs and reports: they scroll sideways or are long.
    monospace: bool,
}

impl Window {
    /// What a page gets in the smallest and in the usual window, in both
    /// languages and in the app's own style. `where` is for messages.
    pub fn all(accounts: &[Account]) -> impl Iterator<Item = (String, Window)> {
        // Without the header, the last line, the margins and the navigation.
        let sizes = [(560, egui::vec2(536.0, 325.0)), (900, egui::vec2(670.0, 520.0))];
        let all = sizes.into_iter().flat_map(|size| ["en", "ru"].map(|language| (size, language)));
        let all = all.flat_map(|one| [Preset::Fluent, Preset::Mac].map(|preset| (one, preset)));
        all.map(move |(((name, size), language), preset)| {
            let mut window = Window { size, i18n: I18n::new(Some(language)), ..Window::new(accounts.to_vec()) };
            window.theme = crate::design::apply(&window.ctx, preset.theme(true), Default::default());
            window.ctx.all_styles_mut(|style| style.animation_time = 0.0);
            (format!("{name} {language} {preset:?}"), window)
        })
    }

    pub fn new(accounts: Vec<Account>) -> Window {
        let account = accounts.first().map(|a| a.id.clone());
        let snapshot = Arc::new(Snapshot { seq: 1, accounts, ..Snapshot::default() });
        let fake = Fake { view: Mutex::new(View { link: Link::Connected, snapshot }), ..Fake::default() };
        let ctx = egui::Context::default();
        crate::experimental::show_all(&ctx);
        ctx.enable_accesskit();
        Window {
            fake: Arc::new(fake),
            account,
            page: Page::Devices,
            copied: None,
            opened: Vec::new(),
            time: 0.0,
            minimized: None,
            occluded: None,
            modifiers: Modifiers::NONE,
            size: egui::vec2(370.0, 420.0),
            texts: Vec::new(),
            looks: Vec::new(),
            heard: Vec::new(),
            ctx,
            i18n: I18n::new(Some("en")),
            theme: pinus_egui_kit::platform::appearance::native_preset().theme(true),
        }
    }

    /// As if the layer sent a new snapshot.
    pub fn change(&self, f: impl FnOnce(&mut Account)) {
        let mut view = self.fake.view.lock().unwrap();
        let mut snapshot = (*view.snapshot).clone();
        f(&mut snapshot.accounts[0]);
        view.snapshot = Arc::new(snapshot);
    }

    pub fn frame(&mut self, events: Vec<Event>, draw: Draw) {
        self.time += 0.1;
        let mut input = RawInput {
            screen_rect: Some(Rect::from_min_size(Pos2::ZERO, self.size)),
            time: Some(self.time),
            events: [Event::ModifiersChanged(self.modifiers)].into_iter().chain(events).collect(),
            ..RawInput::default()
        };
        let viewport = input.viewports.entry(egui::ViewportId::ROOT).or_default();
        (viewport.minimized, viewport.occluded) = (self.minimized, self.occluded);
        let backend: Arc<dyn Backend> = self.fake.clone();
        let view = backend.view();
        let (i18n, theme, account, page) = (&self.i18n, &self.theme, &mut self.account, &mut self.page);
        let mut output = self.ctx.run_ui(input, |ui| {
            draw(ui, &mut Cx { backend: &backend, view: &view, i18n, theme, account, page });
        });
        output.textures_delta.clear();
        for command in &output.platform_output.commands {
            match command {
                egui::OutputCommand::CopyText(text) => self.copied = Some(text.clone()),
                egui::OutputCommand::OpenUrl(link) => self.opened.push(link.url.clone()),
                _ => {}
            }
        }
        let update = output.platform_output.accesskit_update.take();
        self.heard = update.map_or(Vec::new(), |update| update.nodes.into_iter().map(|(_, node)| node).collect());
        let mut found = Vec::new();
        for clipped in &output.shapes {
            collect(&clipped.shape, clipped.clip_rect, &mut found);
        }
        (self.texts, self.looks) = found.into_iter().unzip();
        std::hint::black_box(self.ctx.tessellate(output.shapes, output.pixels_per_point));
    }

    /// Until popups have their place.
    pub fn settle(&mut self, draw: Draw) {
        (0..4).for_each(|_| self.frame(vec![], draw));
    }

    pub fn texts(&self) -> Vec<&str> {
        self.texts.iter().map(|(text, _)| text.as_str()).collect()
    }

    pub fn shows(&self, text: &str) -> bool {
        self.texts().iter().any(|t| t.contains(text))
    }

    /// Where the last frame drew exactly this text.
    pub fn place(&self, text: &str) -> Pos2 {
        let found = self.texts.iter().find(|(t, _)| t == text);
        found.unwrap_or_else(|| panic!("no {text:?} in {:?}", self.texts())).1.center()
    }

    /// Whether a screen reader finds something with exactly this name.
    pub fn hears(&self, name: &str) -> bool {
        self.heard.iter().any(|node| node.label() == Some(name))
    }

    /// Whether a screen reader finds anything with this role.
    pub fn hears_role(&self, role: egui::accesskit::Role) -> bool {
        self.heard.iter().any(|node| node.role() == role)
    }

    /// Clicks what has this name for a screen reader, such as an icon.
    pub fn click_named(&mut self, name: &str, draw: Draw) {
        self.settle(draw);
        // The topmost of several: the order of `heard` follows egui's hashes of
        // the ids, which differ between processors (x86_64 and arm64).
        let found = self
            .heard
            .iter()
            .filter(|node| node.label() == Some(name))
            .filter_map(|node| node.bounds().map(|b| (node, b)))
            .min_by(|(_, a), (_, b)| a.y0.total_cmp(&b.y0).then(a.x0.total_cmp(&b.x0)))
            .map(|(node, _)| node);
        let names = || self.heard.iter().filter_map(|node| node.label()).collect::<Vec<_>>();
        let node = found.unwrap_or_else(|| panic!("nothing is called {name:?}: {:?}", names()));
        let pos = crate::design::parts::testing::middle(node);
        self.click_at(PointerButton::Primary, pos, draw);
    }

    /// Clicks what a screen reader hears under a name that begins like this.
    pub fn click_named_starting(&mut self, prefix: &str, draw: Draw) {
        self.settle(draw);
        let found = self.heard.iter().find(|node| node.label().is_some_and(|l| l.starts_with(prefix)));
        let names = || self.heard.iter().filter_map(|node| node.label()).collect::<Vec<_>>();
        let node = found.unwrap_or_else(|| panic!("nothing is called {prefix:?}…: {:?}", names()));
        let pos = crate::design::parts::testing::middle(node);
        self.click_at(PointerButton::Primary, pos, draw);
    }

    /// Chooses a kind of devices in the menu of the filter in the bar. `page`
    /// draws the bar with the page.
    pub fn choose_kind(&mut self, title: &str, page: Draw) {
        let filter = self.i18n.t("devices-filter");
        self.click_named(&filter, &mut *page);
        self.click_named_starting(&format!("{title}, "), page);
    }

    /// Draws all of a page, scrolled from its top to its end as the window
    /// does it, and returns all its texts. Nothing may be over something else
    /// or cut off, and no text may have more than two rows.
    pub fn walk(&mut self, at: &str, draw: Draw) -> Vec<String> {
        let (mut seen, mut offset, mut height) = (Vec::new(), 0.0, 1.0);
        let most = self.size.x - 12.0;
        while offset < height {
            self.settle(&mut |ui, cx| {
                let area = egui::ScrollArea::vertical().auto_shrink(false).vertical_scroll_offset(offset);
                let drawn = area.show(ui, |ui| {
                    ui.set_max_width(most); // the scroll bar lies over the rest
                    draw(ui, cx);
                    let width = ui.min_rect().width();
                    assert!(width <= most + 0.5, "{at}: the page is {width} wide, not {most}");
                });
                height = drawn.content_size.y;
            });
            self.assert_readable(at);
            seen.extend(self.texts.iter().map(|(text, _)| text.clone()));
            offset += self.size.y / 2.0;
        }
        seen
    }

    /// What the last frame drew looks as [`Window::walk`] wants it.
    pub fn assert_readable(&self, at: &str) {
        for (n, ((text, rect), look)) in self.texts.iter().zip(&self.looks).enumerate() {
            if look.monospace || text.trim().is_empty() {
                continue;
            }
            assert!(look.rows <= 2, "{at}: {} rows: {text:?}", look.rows);
            assert!(!look.cut, "{at}: {text:?} is cut off at {rect:?}");
            for (other, place) in &self.texts[..n] {
                let over = place.shrink(1.5).intersects(rect.shrink(1.5));
                assert!(!over || other.trim().is_empty(), "{at}: {text:?} at {rect:?} over {other:?} at {place:?}");
            }
        }
    }

    pub fn click(&mut self, text: &str, draw: Draw) {
        self.click_with(PointerButton::Primary, text, draw);
    }

    /// Clicks the last one with exactly this text, such as the button of a
    /// dialog over a page with the same text.
    pub fn click_last(&mut self, text: &str, draw: Draw) {
        self.settle(draw);
        let found = self.texts.iter().rev().find(|(t, _)| t == text);
        let pos = found.unwrap_or_else(|| panic!("no {text:?} in {:?}", self.texts())).1.center();
        self.click_at(PointerButton::Primary, pos, draw);
    }

    pub fn click_with(&mut self, button: PointerButton, text: &str, draw: Draw) {
        self.settle(draw);
        let pos = self.place(text);
        self.click_at(button, pos, draw);
    }

    /// For what has no text.
    pub fn click_id(&mut self, id: Id, draw: Draw) {
        self.settle(draw);
        let pos = self.ctx.read_response(id).expect("it is on the page").rect.center();
        self.click_at(PointerButton::Primary, pos, draw);
    }

    fn click_at(&mut self, button: PointerButton, pos: Pos2, draw: Draw) {
        let modifiers = self.modifiers;
        let press = |pressed| Event::PointerButton { pos, button, pressed, modifiers };
        for event in [Event::PointerMoved(pos), press(true), press(false), Event::PointerMoved(pos2(1.0, 1.0))] {
            self.frame(vec![event], draw);
        }
        self.settle(draw);
    }

    /// Gives it the focus and presses a key.
    pub fn press(&mut self, id: Id, key: egui::Key, draw: Draw) {
        self.settle(draw);
        self.ctx.memory_mut(|memory| memory.request_focus(id));
        self.settle(draw);
        for pressed in [true, false] {
            let modifiers = Modifiers::NONE;
            let event = Event::Key { key, physical_key: None, pressed, repeat: false, modifiers };
            self.frame(vec![event], draw);
        }
        self.settle(draw);
    }
}

fn collect(shape: &Shape, clip: Rect, out: &mut Vec<((String, Rect), LookOfText)>) {
    match shape {
        Shape::Vec(shapes) => shapes.iter().for_each(|s| collect(s, clip, out)),
        Shape::Text(text) => {
            let whole = text.visual_bounding_rect();
            let rect = whole.intersect(clip);
            if rect.is_positive() {
                let first = text.galley.job.sections.first();
                let look = LookOfText {
                    rows: text.galley.rows.len(),
                    cut: whole.left() < clip.left() - 1.0 || whole.right() > clip.right() + 1.0,
                    monospace: first.is_some_and(|part| part.format.font_id.family == FontFamily::Monospace),
                };
                out.push(((text.galley.text().to_owned(), rect), look));
            }
        }
        _ => {}
    }
}
