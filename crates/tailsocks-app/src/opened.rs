//! Files that are dropped on the app's icon on macOS, or opened with the app.
//! macOS starts no second process for them, but sends an Apple event.

use std::cell::RefCell;
use std::path::PathBuf;

use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{AllocAnyThread, DefinedClass, define_class, msg_send, sel};
use objc2_foundation::{NSAppleEventManager, NSObject, NSString, NSURL};

pub mod service;

define_class!(
    // SAFETY: NSObject asks nothing of its subclasses, and there is no Drop.
    #[unsafe(super(NSObject))]
    #[name = "TailSocksOpenFiles"]
    #[ivars = Box<dyn Fn(Vec<PathBuf>)>]
    struct OpenFiles;

    impl OpenFiles {
        // SAFETY: NSAppleEventManager calls it with two descriptors.
        #[unsafe(method(open:reply:))]
        fn open(&self, event: &AnyObject, _reply: &AnyObject) {
            // SAFETY: it is called with the event.
            (self.ivars())(unsafe { files(event) });
        }
    }
);

thread_local! {
    /// The event manager does not keep it alive.
    static HANDLER: RefCell<Option<Retained<OpenFiles>>> = const { RefCell::new(None) };
}

/// Calls `f` with their paths, on the main thread. Nothing reads the files.
pub fn watch(f: impl Fn(Vec<PathBuf>) + 'static) {
    let handler = OpenFiles::alloc().set_ivars(Box::new(f));
    // SAFETY: this is the initializer of its superclass.
    let handler: Retained<OpenFiles> = unsafe { msg_send![super(handler), init] };
    HANDLER.set(Some(handler));
    listen();
}

/// AppKit has its own handler, which would say that the app cannot open files.
/// Call this again after AppKit has started. Without [`watch`] it does nothing.
pub fn listen() {
    let [class, id] = [*b"aevt", *b"odoc"].map(u32::from_be_bytes); // kAEOpenDocuments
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

/// # Safety
/// `event` must be an `NSAppleEventDescriptor`.
unsafe fn files(event: &AnyObject) -> Vec<PathBuf> {
    let direct = u32::from_be_bytes(*b"----"); // keyDirectObject
    // SAFETY: these are methods of NSAppleEventDescriptor and NSURL, with
    // their types. The items of a list have the numbers from 1.
    unsafe {
        let list: Option<Retained<AnyObject>> = msg_send![event, paramDescriptorForKeyword: direct];
        let Some(list) = list else { return Vec::new() };
        let count: isize = msg_send![&*list, numberOfItems];
        let item = |n: isize| -> Option<Retained<AnyObject>> { msg_send![&*list, descriptorAtIndex: n] };
        let path = |item: &AnyObject| -> Option<PathBuf> {
            let url: Option<Retained<NSURL>> = msg_send![item, fileURLValue];
            let path: Option<Retained<NSString>> = msg_send![&*url?, path];
            Some(path?.to_string().into())
        };
        if count == 0 {
            return path(&list).into_iter().collect(); // it is no list
        }
        (1..=count).filter_map(item).filter_map(|item| path(&item)).collect()
    }
}
