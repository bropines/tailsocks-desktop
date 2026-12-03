//! Links on macOS. It starts no second process for them, but sends an Apple
//! event, as for files (see [`crate::opened`]).

use std::cell::RefCell;

use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{AllocAnyThread, DefinedClass, define_class, msg_send, sel};
use objc2_foundation::{NSAppleEventManager, NSObject, NSString};

define_class!(
    // SAFETY: NSObject asks nothing of its subclasses, and there is no Drop.
    #[unsafe(super(NSObject))]
    #[name = "TailSocksOpenLink"]
    #[ivars = Box<dyn Fn(String)>]
    struct OpenLink;

    impl OpenLink {
        // SAFETY: NSAppleEventManager calls it with two descriptors.
        #[unsafe(method(open:reply:))]
        fn open(&self, event: &AnyObject, _reply: &AnyObject) {
            // SAFETY: it is called with the event.
            (self.ivars())(unsafe { link(event) });
        }
    }
);

thread_local! {
    /// The event manager does not keep it alive.
    static HANDLER: RefCell<Option<Retained<OpenLink>>> = const { RefCell::new(None) };
}

/// Calls `f` with each link, on the main thread. It is only text.
pub fn watch(f: impl Fn(String) + 'static) {
    let handler = OpenLink::alloc().set_ivars(Box::new(f));
    // SAFETY: this is the initializer of its superclass.
    let handler: Retained<OpenLink> = unsafe { msg_send![super(handler), init] };
    HANDLER.set(Some(handler));
    listen();
}

/// Call this again after AppKit has started, which may have taken it back.
/// Without [`watch`] it does nothing.
pub fn listen() {
    let [class, id] = [*b"GURL", *b"GURL"].map(u32::from_be_bytes); // kInternetEventClass, kAEGetURL
    HANDLER.with_borrow(|handler| {
        let Some(handler) = handler else { return };
        let manager = NSAppleEventManager::sharedAppleEventManager();
        // SAFETY: the arguments have the types of the method, and the handler
        // stays in `HANDLER`.
        let _: () = unsafe {
            msg_send![
                &manager,
                setEventHandler: &**handler,
                andSelector: sel!(open:reply:),
                forEventClass: class,
                andEventID: id,
            ]
        };
    });
}

/// Empty if there is none or if it is too long, which is not copied.
///
/// # Safety
/// `event` must be an `NSAppleEventDescriptor`.
unsafe fn link(event: &AnyObject) -> String {
    let direct = u32::from_be_bytes(*b"----"); // keyDirectObject
    // SAFETY: these are methods of NSAppleEventDescriptor with their types.
    let text: Option<Retained<NSString>> = unsafe {
        let item: Option<Retained<AnyObject>> = msg_send![event, paramDescriptorForKeyword: direct];
        let Some(item) = item else { return String::new() };
        msg_send![&*item, stringValue]
    };
    text.filter(|text| text.len_utf16() <= super::MAX).map(|text| text.to_string()).unwrap_or_default()
}
