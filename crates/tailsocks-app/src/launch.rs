//! Whether the start of the app may also start the layer, and with it what the
//! user has left on there. A file manager or a link starts the app too, but
//! only to show something: what the user has turned off stays off. Then the
//! app only connects to a layer that runs, and otherwise says that TailSocks
//! is turned off.
//!
//! On Windows and Linux the arguments say it. On macOS there are none: files,
//! links and services come as events after the launch. So there the layer
//! waits until the system says what kind of launch it was.

use std::time::{Duration, Instant};

/// How long files, a link or a service may take to come after a launch that
/// macOS does not call an ordinary one. It also says that when it opens the
/// windows of the last session again, where nothing comes.
const LATE: Duration = Duration::from_secs(5);

/// When the layer may be started.
#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Start {
    Now,
    /// When [`Launch`] says it.
    Later,
    /// Only by the user.
    Never,
}

/// `shows` is a start that only wants the window. `sure` is one that nobody
/// else could want, such as at login or for a picture of the window.
pub fn start(shows: bool, sure: bool, mac: bool) -> Start {
    match (shows, sure, mac) {
        (_, true, _) | (true, false, false) => Start::Now,
        (true, false, true) => Start::Later,
        (false, false, _) => Start::Never,
    }
}

/// Since when the layer waits, if it does.
#[derive(Default)]
pub struct Launch(Option<Instant>);

#[derive(Clone, Copy, Debug, PartialEq)]
pub enum Step {
    /// There is nothing to do, now or later.
    Nothing,
    Start,
    /// Ask again after this time, or when more is known.
    Wait(Duration),
}

impl Launch {
    /// The layer was not started yet.
    pub fn waits(now: Instant) -> Launch {
        Launch(Some(now))
    }

    /// Something from outside has come, so only the user starts the layer.
    pub fn asked(&mut self) {
        self.0 = None;
    }

    /// `ordinary` is what the system has said about the launch, if it has.
    /// Call it after all that has come was handled.
    pub fn step(&mut self, ordinary: Option<bool>, now: Instant) -> Step {
        let Some(since) = self.0 else { return Step::Nothing };
        let rest = LATE.saturating_sub(now.saturating_duration_since(since));
        if ordinary != Some(true) && !rest.is_zero() {
            return Step::Wait(rest);
        }
        self.0 = None;
        Step::Start
    }
}

/// What the system has said about this launch.
#[cfg(not(target_os = "macos"))]
pub fn ordinary() -> Option<bool> {
    None
}

#[cfg(target_os = "macos")]
pub use mac::{ordinary, watch};

#[cfg(target_os = "macos")]
mod mac {
    use std::cell::RefCell;
    use std::sync::OnceLock;

    use objc2::rc::Retained;
    use objc2::runtime::AnyObject;
    use objc2::{AllocAnyThread, DefinedClass, class, define_class, msg_send, sel};
    use objc2_foundation::{NSObject, NSString};

    #[link(name = "AppKit", kind = "framework")]
    unsafe extern "C" {
        static NSApplicationDidFinishLaunchingNotification: &'static NSString;
        static NSApplicationLaunchIsDefaultLaunchKey: &'static NSString;
    }

    static ORDINARY: OnceLock<bool> = OnceLock::new();

    pub fn ordinary() -> Option<bool> {
        ORDINARY.get().copied()
    }

    define_class!(
        // SAFETY: NSObject asks nothing of its subclasses, and there is no Drop.
        #[unsafe(super(NSObject))]
        #[name = "TailSocksLaunched"]
        #[ivars = Box<dyn Fn()>]
        struct Launched;

        impl Launched {
            // SAFETY: the centre calls it with the notification.
            #[unsafe(method(launched:))]
            fn launched(&self, notification: &AnyObject) {
                // SAFETY: the same.
                if let Some(ordinary) = unsafe { read(notification) } {
                    let _ = ORDINARY.set(ordinary);
                }
                (self.ivars())();
            }
        }
    );

    thread_local! {
        /// The centre does not keep it alive.
        static OBSERVER: RefCell<Option<Retained<Launched>>> = const { RefCell::new(None) };
    }

    /// Calls `f` when [`ordinary`] is known. Call it on the main thread,
    /// before the event loop.
    pub fn watch(f: impl Fn() + 'static) {
        let observer = Launched::alloc().set_ivars(Box::new(f));
        // SAFETY: the types are those of the methods, the names are constants
        // of AppKit, and the observer stays in `OBSERVER`.
        unsafe {
            let observer: Retained<Launched> = msg_send![super(observer), init];
            let center: Retained<AnyObject> = msg_send![class!(NSNotificationCenter), defaultCenter];
            let _: () = msg_send![
                &*center,
                addObserver: &*observer,
                selector: sel!(launched:),
                name: NSApplicationDidFinishLaunchingNotification,
                object: None::<&AnyObject>,
            ];
            OBSERVER.set(Some(observer));
        }
    }

    /// # Safety
    /// `notification` must be an `NSNotification`.
    unsafe fn read(notification: &AnyObject) -> Option<bool> {
        // SAFETY: these are methods of NSNotification, NSDictionary and
        // NSNumber with their types. AppKit puts a number there.
        unsafe {
            let info: Option<Retained<AnyObject>> = msg_send![notification, userInfo];
            let value: Option<Retained<AnyObject>> =
                msg_send![&*info?, objectForKey: NSApplicationLaunchIsDefaultLaunchKey];
            Some(msg_send![&*value?, boolValue])
        }
    }

    #[cfg(test)]
    mod tests {
        use super::*;

        /// Made here: nothing is posted.
        #[test]
        fn reads_what_the_system_says() {
            // SAFETY: the types are those of the methods.
            let said = |value: Option<bool>| unsafe {
                let info: Option<Retained<AnyObject>> = value.map(|value| {
                    let number: Retained<AnyObject> = msg_send![class!(NSNumber), numberWithBool: value];
                    let key = NSApplicationLaunchIsDefaultLaunchKey;
                    msg_send![class!(NSDictionary), dictionaryWithObject: &*number, forKey: key]
                });
                let notification: Retained<AnyObject> = msg_send![
                    class!(NSNotification),
                    notificationWithName: NSApplicationDidFinishLaunchingNotification,
                    object: None::<&AnyObject>,
                    userInfo: info.as_deref(),
                ];
                read(&notification)
            };
            assert_eq!([said(Some(true)), said(Some(false)), said(None)], [Some(true), Some(false), None]);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    /// On no system do files, a link or an action start the layer.
    #[test]
    fn the_arguments_decide_where_there_are_some() {
        for mac in [false, true] {
            assert_eq!([start(false, false, mac), start(true, true, mac)], [Start::Never, Start::Now], "{mac}");
        }
        assert_eq!([start(true, false, false), start(true, false, true)], [Start::Now, Start::Later]);
    }

    #[test]
    fn only_an_ordinary_launch_starts_at_once() {
        let start = Instant::now();
        assert_eq!(Launch::default().step(Some(true), start), Step::Nothing, "it was started already");
        let mut launch = Launch::waits(start);
        assert_eq!(launch.step(Some(true), start), Step::Start);
        assert_eq!(launch.step(Some(true), start), Step::Nothing, "once");
        for ordinary in [None, Some(false)] {
            let mut launch = Launch::waits(start);
            assert_eq!(launch.step(ordinary, start + Duration::from_secs(1)), Step::Wait(Duration::from_secs(4)));
            assert_eq!(launch.step(ordinary, start + LATE), Step::Start, "nothing has come");
        }
    }

    #[test]
    fn nothing_starts_for_what_comes_from_outside() {
        let start = Instant::now();
        let mut launch = Launch::waits(start);
        launch.asked();
        for ordinary in [None, Some(false), Some(true)] {
            assert_eq!(launch.step(ordinary, start + 2 * LATE), Step::Nothing);
        }
    }
}
