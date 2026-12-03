//! TailSocks Desktop.
//!
//! ```text
//! tailsocks-desktop [options]
//!   --version          print the name and the version, and exit (nothing else starts)
//!   --root DIR         the data folder (default: the user's own)
//!   --layer FILE       tailsocksd (default: next to this program)
//!   --lang LANGUAGE    en or ru (default: as in the settings)
//!   --dark, --light    (default: as in the settings)
//!   --hidden           only the tray icon, as at login. The settings can
//!                      turn this off. Without a tray icon, or with --send,
//!                      the window opens
//!   --page PAGE        home, home-edit, accounts, devices, tailnet-map, exit-nodes,
//!                      settings, files, diagnostics, logs or apps, and with
//!                      --demo also parts: everything the pages are made of,
//!                      and tray-popover: what the popover at the tray icon
//!                      shows
//!   --home VIEW        of the home page: accounts, one or all (default: as in
//!                      the settings)
//!   --demo            made-up accounts, nothing real is started
//!   --demo-empty       the same without accounts
//!   --screenshot FILE  save a PNG of the window and exit
//!   --size WxH         the first size of the window in points, such as
//!                      1440x900, only with --demo or --demo-empty. It is at
//!                      least 560x420
//!   --look LOOK        fluent, mac, breeze or adwaita: draw the window in the
//!                      look of that system, only with --demo or --demo-empty.
//!                      The title bar of Windows is then drawn under the
//!                      system's own one
//!   --system-frame     on Windows the system's title bar, whatever the
//!                      settings say, if the app's own one does not work
//!   --send FILE...     choose these files in the small window for sending; it
//!                      must be the last one. Without it, the first argument
//!                      may be the full path of a file, as when files are
//!                      dropped on the icon of the program
//!   --link [LINK]      open the page of a tailsocks:// link, and nothing
//!                      else, see links/mod.rs. It must be the last one, and
//!                      whatever comes after it is never an option or a file.
//!                      Without a link it changes nothing
//!   --do ACTION        an action of the Jump List of Windows, see
//!                      quick/mod.rs. It must be the last one. It is only done
//!                      if the app runs and its tray menu offers it now
//! ```
//!
//! A second start with the same data folder shows the window of the first
//! one. With files it only shows the window for sending, and adds the files
//! there. Nothing is sent without clicks in that window. With files or a link
//! the first start only connects to a layer that already runs, see launch.rs,
//! so what the user has turned off stays off. If the second start
//! is another program file or build, the first one always shows its main
//! window and says that. Demos and screenshots are separate, and have no tray
//! icon. A screenshot shows the files page instead.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod app;
mod apps;
mod backup;
mod confirm;
mod demo;
#[allow(dead_code)] // the pages move to it one after the other
mod design;
mod disk;
mod entries;
mod errors;
mod experimental;
mod export;
mod fatal;
mod general;
mod home;
mod hotkeys;
#[allow(dead_code)] // the first screens are being written
mod i18n;
mod icon;
mod instance;
mod launch;
mod links;
#[cfg(target_os = "macos")]
mod opened;
mod popover;
mod program;
mod proxy_pick;
mod quick;
mod reasons;
mod scan;
mod screens;
mod send_window;
mod share;
mod shell;
mod ssh;
mod system;
mod tray;
#[allow(dead_code)] // the same
mod ui;
#[cfg_attr(not(target_os = "macos"), allow(dead_code))]
mod widgets;
mod windowing;

use std::error::Error;
use std::ffi::OsString;
use std::io::Write;
use std::path::{Path, PathBuf};
use std::process::ExitCode;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Instant;

use eframe::egui;
use fatal::{Fatal, Kind};
use general::{General, Given};
use home::layout::HomeView;
use i18n::I18n;
use instance::{Request, Start};
use launch::Launch;
use pinus_egui_kit::platform::appearance;
use program::Program;
use shell::{CLOSE_TO_HIDE, Event, Open, Shell, Waker};
use tailsocks_backend::{Backend, Client};
use ui::Page;

/// Of the macOS app and of notifications on Windows. On Linux, a desktop finds
/// the icon and the name of a window in the `.desktop` file that is named like
/// this. Installers have to use it too.
const APP_ID: &str = "io.github.bropines.tailsocks-desktop";

#[derive(Default)]
struct Args {
    root: Option<PathBuf>,
    layer: Option<PathBuf>,
    given: Given,
    home: Option<HomeView>,
    /// `Some(true)` is without accounts.
    demo: Option<bool>,
    send: Option<Vec<PathBuf>>,
    app: app::Options,
    /// Or an action.
    link: Option<Request>,
}

fn parse(mut args: impl Iterator<Item = OsString>) -> Result<Args, String> {
    let text = |arg: OsString| arg.into_string().map_err(|arg| format!("{arg:?} is not Unicode"));
    let mut out = Args::default();
    while let Some(arg) = args.next() {
        // Explorer and file managers start the program like this with files
        // that are dropped on its icon. No option is a full path.
        if Path::new(&arg).is_absolute() {
            out.send = Some(std::iter::once(arg).chain(args).map(PathBuf::from).collect());
            break;
        }
        let arg = text(arg)?;
        if arg == "--send" {
            // Everything else is a file, whatever it is called.
            out.send = Some(args.map(PathBuf::from).collect());
            break;
        }
        if arg == "--link" {
            // The menu entry of Linux has it also without a link.
            let Some(link) = args.next() else { break };
            let link = link.to_str().filter(|_| args.next().is_none());
            out.link = Some(Request::link(link.unwrap_or(links::WRONG)));
            break;
        }
        if arg == "--do" {
            let code = args.next().ok_or("--do needs an action")?;
            let quick = code.to_str().filter(|_| args.next().is_none()).and_then(quick::Quick::parse);
            out.link = Some(Request::Do(quick.ok_or("there is no such action for --do")?));
            break;
        }
        let mut value = || text(args.next().ok_or(format!("{arg} needs a value"))?);
        match arg.as_str() {
            "--root" => out.root = Some(value()?.into()),
            "--layer" => out.layer = Some(value()?.into()),
            "--lang" => out.given.language = Some(value()?),
            "--dark" => out.given.dark = Some(true),
            "--light" => out.given.dark = Some(false),
            "--hidden" => out.app.hidden = true,
            "--demo" => out.demo = Some(false),
            "--demo-empty" => out.demo = Some(true),
            "--screenshot" => out.app.screenshot = Some(value()?.into()),
            "--size" => out.app.size = Some(size(&value()?)?),
            "--system-frame" => out.app.system_frame = true,
            "--look" => {
                let name = value()?;
                let preset = design::look::preset_named(&name).ok_or(format!("there is no look {name:?}"))?;
                out.app.look = Some(preset);
            }
            "--home" => {
                let view = value()?;
                out.home = Some(HomeView::from_id(&view).ok_or(format!("the home page has no view {view:?}"))?);
            }
            "--page" => {
                let name = value()?;
                out.app.map = name == "tailnet-map";
                out.app.page = Some(match name.as_str() {
                    "tailnet-map" => Page::Devices,
                    "home" => Page::Home,
                    "home-edit" => Page::HomeEdit,
                    "accounts" => Page::Accounts,
                    "devices" => Page::Devices,
                    "exit-nodes" => Page::ExitNodes,
                    "settings" => Page::Settings,
                    "files" => Page::Files,
                    "diagnostics" => Page::Diagnostics,
                    "serve" => Page::Serve,
                    "logs" => Page::Logs,
                    "apps" => Page::Apps,
                    "admin" => Page::Admin,
                    "agents" => Page::Agents,
                    "tun" => Page::Tun, // only if the layer can do it
                    "parts" => Page::Parts,
                    "tray-popover" => Page::TrayPopover,
                    other => return Err(format!("there is no page {other:?}")),
                });
            }
            other => return Err(format!("unknown option {other:?}")),
        }
    }
    if out.app.page == Some(Page::Parts) && out.demo.is_none() {
        return Err("the page \"parts\" needs --demo".into());
    }
    if out.app.page == Some(Page::TrayPopover) && out.demo.is_none() {
        return Err("the page \"tray-popover\" needs --demo".into());
    }
    if out.app.size.is_some() && out.demo.is_none() {
        return Err("--size needs --demo or --demo-empty".into());
    }
    if out.app.look.is_some() && out.demo.is_none() {
        return Err("--look needs --demo or --demo-empty".into());
    }
    Ok(out)
}

/// Such as "1440x900".
fn size(text: &str) -> Result<[f32; 2], String> {
    let wrong = || format!("{text:?} is not a size such as 1440x900");
    let (width, height) = text.split_once(['x', 'X']).ok_or_else(wrong)?;
    let number = |n: &str| n.parse::<u16>().ok().filter(|n| *n > 0).map(f32::from).ok_or_else(wrong);
    Ok([number(width)?, number(height)?])
}

fn layer_program() -> std::io::Result<PathBuf> {
    Ok(std::env::current_exe()?.with_file_name(format!("tailsocksd{}", std::env::consts::EXE_SUFFIX)))
}

fn main() -> ExitCode {
    let args: Vec<OsString> = std::env::args_os().skip(1).collect();
    // Before anything of the app starts: no window, no backend, no display. The
    // build check of the packages uses it (scripts/smoke.sh). On Windows this
    // program has no console, so there it may print nothing; the exit code stays 0.
    if args.len() == 1 && args[0] == "--version" {
        let _ = writeln!(std::io::stdout(), "tailsocks-desktop {}", env!("CARGO_PKG_VERSION"));
        return ExitCode::SUCCESS;
    }
    if let Some(code) = scan::child::run(&args) {
        return code;
    }
    let fatal = Fatal::watch(&args);
    let args = match parse(args.into_iter()) {
        Ok(args) => args,
        Err(why) => return fatal.end(Kind::Options, &*Box::<dyn Error>::from(why)),
    };
    fatal::speak(args.given.language.clone());
    match start(args) {
        Ok(()) => ExitCode::SUCCESS,
        Err(e) => fatal.end(Kind::of(&*e), &*e),
    }
}

fn start(mut args: Args) -> Result<(), Box<dyn Error>> {
    if let Some(preset) = args.app.look {
        design::look::force_preset(preset);
    }
    args.app.hidden &= args.send.is_none() && args.link.is_none(); // the user has to choose where to send
    args.app.send = args.send.is_some() && args.app.screenshot.is_none();
    if args.send.is_some() && !args.app.send {
        args.app.page = Some(Page::Files);
    }
    let waker = Waker::default();
    let request = args.link.unwrap_or_else(|| args.send.map_or(Request::Show, Request::files));
    if let Some(empty) = args.demo {
        args.app.hidden = false; // it has no tray icon
        let general = General::pretended(args.given).showing(args.home);
        let i18n = I18n::new(general.language().as_deref());
        let mut shell = Shell::new(demo::backend(empty), i18n, waker, None).with(general);
        shell.request(request);
        return run(shell, args.app);
    }

    let program = match args.layer {
        Some(path) => path,
        None => layer_program()?,
    };
    let root = args.root.or_else(instance::default_root).ok_or("the user's folder for settings is not known")?;
    args.app.cli = ssh::Cli::new(&root);
    let own = Program::own();
    let screenshot = args.app.screenshot.is_some();
    // It holds the lock until the end.
    let (first, no_answer, request) = if screenshot {
        (None, None, request)
    } else {
        match instance::start(&root, request, !args.app.hidden, &own) {
            Start::First(first, request) => (Some(first), None, request),
            Start::Second => return Ok(()),
            // Otherwise each link would open one more window.
            Start::NoAnswer(e, Request::Link(_)) => {
                let why = format!("the link was not opened, because TailSocks runs but does not answer: {e}");
                return Err(Box::new(fatal::LinkNotOpened(why)));
            }
            Start::NoAnswer(e, Request::Do(_)) => {
                return Err(format!("nothing was done, because TailSocks runs but does not answer: {e}").into());
            }
            Start::NoAnswer(e, request) => (None, Some(e), request),
        }
    };
    // Now it is known who may write the settings.
    let general = General::open(&root, first.is_some(), is_default(&root), args.given).showing(args.home);
    let apps = apps::Apps::open(&root, first.is_some(), is_default(&root));
    let at_login = args.app.hidden; // the settings may still open a window
    args.app.hidden &= !screenshot && general.settings().start_hidden;
    fatal::speak(general.language());
    let i18n = I18n::new(general.language().as_deref());
    let client = tailsocks_backend::Options {
        own: general::about::build(),
        program,
        root: Some(root.clone()),
        tailscaled: None,
        name: "app".into(),
    };
    let changed = waker.clone();
    let changed = move || changed.wake();
    let start = launch::start(request == Request::Show, at_login || screenshot, cfg!(target_os = "macos"));
    let backend: Arc<dyn Backend> = Arc::new(match start {
        launch::Start::Now => Client::start(client, changed),
        launch::Start::Later | launch::Start::Never => Client::attach(client, changed),
    });
    let mut shell = Shell::new(backend, i18n, waker, (!screenshot).then_some(root)).with(general);
    (shell.apps, shell.own, shell.first) = (apps, own, first.is_some());
    if !screenshot {
        shell.disks = Arc::new(disk::Disks::with(disk::system(), Some(shell.general.clone())));
    }
    if start == launch::Start::Later {
        shell.launch = Launch::waits(Instant::now());
    }
    if let Some(first) = &first {
        let events = shell.events.clone();
        first.set_handler(move |request| events.send(Event::Request(request)));
        if !first.listening() {
            shell.notice("app-second-impossible", "");
        }
    }
    if let Some(e) = no_answer {
        shell.notice("app-second-no-answer", e);
    }
    shell.request(request);
    run(shell, args.app)
}

/// Also if it was given as `--root`.
fn is_default(root: &std::path::Path) -> bool {
    let real = |path: &std::path::Path| path.canonicalize().ok();
    instance::default_root()
        .is_some_and(|default| default == *root || real(&default).is_some_and(|d| Some(d) == real(root)))
}

/// Runs the app until the user quits. A file that is being saved then is
/// finished first. With a window, [`app::App`] has already waited for it.
fn run(mut shell: Shell, options: app::Options) -> Result<(), Box<dyn Error>> {
    let exports = shell.general.exports.clone();
    let result = windows(&mut shell, options);
    shell.quit_disks();
    shell.end_lists();
    exports.finish(export::LIMIT);
    result
}

/// Whether the window is made as a unified one: only the main window of
/// macOS with its own look, not a picture of another system's look there.
fn unified(os: design::look::Os, mac_look: bool, send: bool) -> bool {
    os == design::look::Os::Mac && mac_look && !send
}

/// Shows the window, and again each time it is wanted, until the user quits.
/// A hidden start only makes the tray icon first.
fn windows(shell: &mut Shell, mut options: app::Options) -> Result<(), Box<dyn Error>> {
    let look_changed = Arc::new(AtomicBool::new(false));
    let (changed, waker) = (look_changed.clone(), shell.waker.clone());
    appearance::watch(move || {
        changed.store(true, Ordering::Relaxed);
        waker.wake();
    });
    #[cfg(target_os = "macos")]
    {
        let events = shell.events.clone();
        instance::on_reopen(move || events.send(Event::Request(Request::Show)));
        let events = shell.events.clone();
        opened::watch(move |files| events.send(Event::Request(Request::files(files).limited())));
        let waker = shell.waker.clone();
        launch::watch(move || waker.wake());
        let events = shell.events.clone();
        links::mac::watch(move |link| events.send(Event::Request(Request::link(&link))));
        // The window asks the system itself, and only has to be drawn again.
        let waker = shell.waker.clone();
        design::look::watch(move || waker.wake());
    }
    #[cfg(windows)]
    {
        let (changed, waker) = (look_changed.clone(), shell.waker.clone());
        design::look::watch(move || {
            changed.store(true, Ordering::Relaxed); // also the accent
            waker.wake();
        });
    }
    // A picture has nothing behind its window, so its colours would be wrong.
    options.see_through = options.screenshot.is_none() && design::look::system().may_be_see_through();
    let fluent = design::look::preset() == pinus_egui_kit::theme::Preset::Fluent;
    let setting = shell.general.settings().title_bar;
    options.frame = design::look::titlebar::Frame::of(design::look::Os::THIS, setting, options.system_frame, fluent);
    if options.hidden && CLOSE_TO_HIDE {
        let Some(open) = shell.wait_hidden() else { return Ok(()) };
        options.hidden = false;
        options.open(open);
    }
    let mut hidden = false;
    loop {
        // Either may become the main window, so both may become see-through.
        let viewport = if options.send {
            send_window::builder(&shell.i18n)
        } else {
            egui::ViewportBuilder::default()
                .with_title("TailSocks")
                .with_app_id(APP_ID)
                .with_inner_size(options.size.unwrap_or(send_window::MAIN_SIZE))
                .with_min_inner_size(send_window::MAIN_LEAST)
        };
        // Without decorations the app draws the title bar, see design/look/titlebar.rs.
        let decorated = options.frame != design::look::titlebar::Frame::Own;
        let viewport = viewport.with_decorations(decorated);
        // On macOS the main window is one with its title bar, see
        // design/look/unified.rs. The title stays for Mission Control and the
        // Window menu. The window for sending keeps the system's bar, also
        // when it becomes the main one.
        let mac_look = design::look::preset() == pinus_egui_kit::theme::Preset::Mac;
        options.unified = unified(design::look::Os::THIS, mac_look, options.send);
        let viewport = if options.unified {
            viewport.with_fullsize_content_view(true).with_titlebar_shown(false).with_title_shown(false)
        } else {
            viewport
        };
        let window = eframe::NativeOptions {
            viewport: viewport.with_icon(shell.general.settings().icon.picture()).with_transparent(options.see_through),
            ..Default::default()
        };
        let (now, hidden_now, look, start) = (&mut *shell, &mut hidden, look_changed.clone(), options.clone());
        let create = move |cc: &eframe::CreationContext| -> Result<Box<dyn eframe::App + '_>, _> {
            Ok(Box::new(app::App::new(&cc.egui_ctx, now, hidden_now, look, start)))
        };
        eframe::run_native("tailsocks-desktop", window, Box::new(create))?;
        shell.waker.set_window(None);
        options.hidden = false;
        if !hidden {
            return Ok(());
        }
        // On Linux the main window takes the one for sending with it, so that
        // opens again, as the first one.
        let open = if shell.send_open { Some(Open::Send) } else { shell.wait() };
        let Some(open) = open else { return Ok(()) };
        options.open(open);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn everything_after_send_is_a_file() {
        let parse = |args: &[&str]| parse(args.iter().map(OsString::from));
        let args = parse(&["--dark", "--send", "a b.txt", "--demo", "--send"]).ok().unwrap();
        assert_eq!(args.send, Some(["a b.txt", "--demo", "--send"].map(PathBuf::from).to_vec()));
        assert!(args.demo.is_none() && args.given.dark == Some(true));
        assert_eq!(parse(&["--send"]).ok().unwrap().send, Some(vec![]));
        assert_eq!(parse(&["--page", "files"]).ok().unwrap().send, None);
        assert!(parse(&["a.txt"]).is_err() && parse(&["--root"]).is_err());
    }

    /// Each page of the navigation, and the names that were there before.
    #[test]
    fn every_name_of_a_page_is_known() {
        let page =
            |name: &str| parse(["--page", name].map(OsString::from).into_iter()).ok().and_then(|args| args.app.page);
        for (name, shown) in [
            ("home", Page::Home),
            ("accounts", Page::Accounts),
            ("devices", Page::Devices),
            ("exit-nodes", Page::ExitNodes),
            ("admin", Page::Admin),
            ("agents", Page::Agents),
            ("files", Page::Files),
            ("serve", Page::Serve),
            ("apps", Page::Apps),
            ("logs", Page::Logs),
            ("diagnostics", Page::Diagnostics),
            ("tun", Page::Tun),
            ("settings", Page::Settings),
        ] {
            assert!(page(name) == Some(shown), "{name}");
        }
        assert!(page("no-such-page").is_none());
    }

    #[test]
    fn what_comes_after_link_is_never_an_option_or_a_file() {
        let parse = |args: &[&str]| parse(args.iter().map(OsString::from)).ok().unwrap();
        let args = parse(&["--demo", "--link", "tailsocks://peers"]);
        assert_eq!((args.link, args.demo), (Some(Request::link("tailsocks://peers")), Some(false)));
        let file = std::env::current_exe().unwrap();
        for link in [&["--demo"][..], &["--send", "a"], &["tailsocks://peers", "--demo"], &[file.to_str().unwrap()]] {
            let args = parse(&[&["--link"][..], link].concat());
            assert_eq!(args.link, Some(Request::Link(links::WRONG.into())), "{link:?}");
            assert!(args.demo.is_none() && args.send.is_none(), "{link:?}");
        }
        let args = parse(&["--hidden", "--link"]);
        assert!(args.link.is_none() && args.app.hidden, "without a link it changes nothing");
    }

    /// Nothing before it or after it makes it another one.
    #[test]
    fn an_action_is_one_known_word() {
        let parse = |args: &[&str]| parse(args.iter().map(OsString::from));
        let args = parse(&["--do", "start:0123456789ab"]).ok().unwrap();
        assert_eq!(args.link, quick::Quick::parse("start:0123456789ab").map(Request::Do));
        for wrong in [&[][..], &["quit"], &["start:a"], &["show", "--demo"], &["--demo"], &["show", "show"]] {
            assert!(parse(&[&["--do"][..], wrong].concat()).is_err(), "{wrong:?}");
        }
    }

    /// The same as a whole list of files after `--send`.
    #[test]
    fn files_can_be_dropped_on_the_icon() {
        let file = std::env::current_exe().unwrap();
        let args = |args: &[&Path]| parse(args.iter().map(|arg| arg.as_os_str().to_owned()));
        let parsed = args(&[&file, Path::new("--demo"), Path::new("a.txt")]).ok().unwrap();
        assert_eq!(parsed.send, Some(vec![file.clone(), "--demo".into(), "a.txt".into()]));
        assert!(parsed.demo.is_none());
        let parsed = args(&[Path::new("--root"), &file]).ok().unwrap();
        assert_eq!((parsed.root, parsed.send), (Some(file), None), "here it is a value");
    }

    #[test]
    fn the_page_with_the_parts_is_only_in_a_demo() {
        let parse = |args: &[&str]| parse(args.iter().map(OsString::from));
        for args in [&["--page", "parts", "--demo"], &["--demo", "--page", "parts"]] {
            assert_eq!(parse(args).ok().unwrap().app.page, Some(Page::Parts));
        }
        assert!(parse(&["--page", "parts"]).is_err());
        let args = parse(&["--demo", "--page", "tray-popover"]).ok().unwrap();
        assert_eq!(args.app.page, Some(Page::TrayPopover));
        assert!(parse(&["--page", "tray-popover"]).is_err());
    }

    #[test]
    fn only_the_main_window_of_macos_is_unified() {
        use design::look::Os;
        assert!(unified(Os::Mac, true, false));
        assert!(!unified(Os::Mac, false, false), "a picture of the Windows look");
        assert!(!unified(Os::Mac, true, true), "the window for sending");
        assert!(!unified(Os::Windows, true, false));
        assert!(!unified(Os::Linux, true, false));
    }

    #[test]
    fn a_size_is_only_for_a_demo() {
        let parse = |args: &[&str]| parse(args.iter().map(OsString::from));
        let args = parse(&["--demo", "--size", "1440x900"]).ok().unwrap();
        assert_eq!(args.app.size, Some([1440.0, 900.0]));
        assert_eq!(parse(&["--size", "640X480", "--demo-empty"]).ok().unwrap().app.size, Some([640.0, 480.0]));
        assert!(parse(&["--size", "1440x900"]).is_err(), "not without a demo");
        for wrong in ["1440", "x900", "1440x", "0x900", "-1x900", "1440x900x2", "1e3x900", "a x b"] {
            assert!(parse(&["--demo", "--size", wrong]).is_err(), "{wrong}");
        }
        assert!(parse(&["--demo", "--size"]).is_err());
        assert_eq!(parse(&["--demo"]).ok().unwrap().app.size, None);
    }

    #[test]
    fn a_look_of_another_system_is_only_for_a_demo() {
        use pinus_egui_kit::theme::Preset;
        let parse = |args: &[&str]| parse(args.iter().map(OsString::from));
        let args = parse(&["--demo", "--look", "fluent"]).ok().unwrap();
        assert_eq!(args.app.look, Some(Preset::Fluent));
        assert_eq!(parse(&["--look", "mac", "--demo-empty"]).ok().unwrap().app.look, Some(Preset::Mac));
        assert!(parse(&["--look", "fluent"]).is_err(), "not without a demo");
        assert!(parse(&["--demo", "--look", "aqua"]).is_err() && parse(&["--demo", "--look"]).is_err());
        assert_eq!(parse(&["--demo"]).ok().unwrap().app.look, None);
        // The way out of a broken title bar needs nothing else.
        let args = parse(&["--system-frame"]).ok().unwrap();
        assert!(args.app.system_frame && args.demo.is_none());
        assert!(!parse(&[]).ok().unwrap().app.system_frame);
    }

    #[test]
    fn chooses_the_view_of_the_home_page() {
        let parse = |args: &[&str]| parse(args.iter().map(OsString::from));
        for (id, view) in ["phone", "accounts", "one", "all"].into_iter().zip(HomeView::ALL) {
            let args = parse(&["--demo", "--home", id, "--page", "home-edit"]).ok().unwrap();
            assert_eq!((args.home, args.app.page), (Some(view), Some(Page::HomeEdit)));
        }
        assert!(parse(&["--home", "two"]).is_err() && parse(&["--home"]).is_err());
        assert_eq!(parse(&["--demo"]).ok().unwrap().home, None);
    }
}
