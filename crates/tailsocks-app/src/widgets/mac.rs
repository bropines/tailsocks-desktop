//! The parts of [`super`] that need macOS: where the extensions are, the
//! helper that has the widgets drawn again, and the notification that a
//! request has come.

use std::cell::RefCell;
use std::path::PathBuf;
use std::process::{Command, Stdio};
use std::sync::Arc;

use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{AllocAnyThread, DefinedClass, class, define_class, msg_send, sel};
use objc2_foundation::{NSObject, NSString};

use super::reload::{GAP, Reload};

/// What the extensions post, see `Requests.swift`. A sandbox lets them post
/// only a name.
const NOTIFICATION: &str = "io.github.bropines.tailsocks-desktop.widget";
/// In `Contents/MacOS`, see `scripts/package.sh`.
const HELPER: &str = "tailsocks-widgets";
const EXTENSION: &str = "PlugIns/TailSocksWidgets.appex";

/// The helper, if this program is in an app that has the widgets. A build
/// with cargo has none, and then nothing is written.
pub fn helper() -> Option<PathBuf> {
    let program = std::env::current_exe().ok()?;
    let macos = program.parent()?;
    let contents = macos.parent()?;
    let helper = macos.join(HELPER);
    (contents.join(EXTENSION).is_dir() && helper.is_file()).then_some(helper)
}

pub fn reload(helper: PathBuf) -> Reload {
    let run = move || {
        let out = Command::new(&helper)
            .arg("reload")
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::piped())
            .output()
            .map_err(|e| format!("{}: {e}", helper.display()))?;
        if out.status.success() {
            return Ok(());
        }
        let why = String::from_utf8_lossy(&out.stderr);
        Err(format!("{HELPER}: {} {}", out.status, crate::tray::short(why.trim(), 200)))
    };
    Reload::new(Arc::new(run), GAP)
}

define_class!(
    // SAFETY: NSObject asks nothing of its subclasses, and there is no Drop.
    #[unsafe(super(NSObject))]
    #[name = "TailSocksWidgetRequest"]
    #[ivars = Box<dyn Fn()>]
    struct Observer;

    impl Observer {
        // SAFETY: the center calls it with the notification.
        #[unsafe(method(request:))]
        fn request(&self, _notification: &AnyObject) {
            (self.ivars())();
        }
    }
);

thread_local! {
    /// The center does not keep it alive.
    static OBSERVER: RefCell<Option<Retained<Observer>>> = const { RefCell::new(None) };
}

/// Calls `f` on the main thread whenever an extension has written a request,
/// also while the app is not in front. Call it once, on the main thread.
pub fn watch(f: impl Fn() + 'static) {
    if OBSERVER.with_borrow(Option::is_some) {
        return;
    }
    let observer = Observer::alloc().set_ivars(Box::new(f));
    // SAFETY: this is the initializer of its superclass.
    let observer: Retained<Observer> = unsafe { msg_send![super(observer), init] };
    let name = NSString::from_str(NOTIFICATION);
    // NSNotificationSuspensionBehaviorDeliverImmediately: AppKit holds
    // distributed notifications back while the app is not active, as a tray
    // app mostly is.
    let immediately: usize = 4;
    // SAFETY: these are methods of NSDistributedNotificationCenter with their
    // types, and the observer stays in `OBSERVER`.
    unsafe {
        let center: Retained<AnyObject> = msg_send![class!(NSDistributedNotificationCenter), defaultCenter];
        let _: () = msg_send![
            &*center,
            addObserver: &*observer,
            selector: sel!(request:),
            name: &*name,
            object: std::ptr::null::<AnyObject>(),
            suspensionBehavior: immediately,
        ];
    }
    OBSERVER.set(Some(observer));
}
