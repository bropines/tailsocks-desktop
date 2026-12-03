//! The system's own menu or window for sharing something with other programs.
//!
//! Nothing leaves TailSocks before the user has chosen a program there. A file
//! is handed over as its path, never as a copy. So it keeps its mark that it
//! comes from the internet, and the system decides what that means.
//!
//! - macOS: `NSSharingServicePicker`.
//! - Windows: `IDataTransferManagerInterop`, see `win`.
//! - Linux: not available. Whether a portal could do it was not checked.

use std::net::IpAddr;
use std::path::PathBuf;
use std::sync::Arc;

use eframe::egui::Rect;

#[cfg(any(windows, test))]
mod offers;
#[cfg(windows)]
mod win;

/// All that can be shared. A login link or an auth key is neither of these,
/// and no text of a device or the network is.
#[derive(Clone, Debug, PartialEq)]
#[cfg_attr(not(any(windows, target_os = "macos")), allow(dead_code))]
pub enum Item {
    File(PathBuf),
    Address(IpAddr),
}

/// Why something was not shared. It may come long after the click.
#[derive(Clone, Debug, PartialEq)]
#[cfg_attr(not(windows), allow(dead_code))] // some come only from Windows
pub enum Problem {
    /// There is no such file any more.
    Missing(PathBuf),
    /// The system has said that it has no such menu.
    NoMenu,
    /// The system took the request, but then did not ask for the item.
    NoAnswer,
    /// With the reason of the system.
    Failed(String),
}

/// Tells the user, from any thread, also if the page or the window with the
/// button is gone by then.
pub type Report = Arc<dyn Fn(Problem) + Send + Sync>;

#[cfg_attr(not(windows), allow(dead_code))] // only Windows needs the texts
pub struct Offer {
    pub item: Item,
    /// The other program may show it. It never has a name of a device, a user
    /// or a network.
    pub title: String,
    /// What the system's window says after an error.
    pub failure: String,
    pub report: Report,
}

pub trait Share {
    /// Whether this system has such a menu, as far as we know.
    fn available(&self) -> bool;

    /// Opens the menu, now or soon, and reports each error. `button` is in the
    /// window, from its upper left corner, in the units of the system (logical
    /// pixels).
    fn share(&self, offer: Offer, button: Rect);
}

/// The real one.
pub struct System;

#[cfg(target_os = "macos")]
impl Share for System {
    fn available(&self) -> bool {
        true
    }

    fn share(&self, offer: Offer, button: Rect) {
        if let Err(why) = macos::share(&offer.item, button) {
            (offer.report)(Problem::Failed(why));
        }
    }
}

/// Windows chooses the place of its window itself.
#[cfg(windows)]
impl Share for System {
    fn available(&self) -> bool {
        win::available()
    }

    fn share(&self, offer: Offer, _: Rect) {
        win::share(offer);
    }
}

#[cfg(not(any(windows, target_os = "macos")))]
impl Share for System {
    fn available(&self) -> bool {
        false
    }

    fn share(&self, offer: Offer, _: Rect) {
        (offer.report)(Problem::NoMenu);
    }
}

#[cfg(target_os = "macos")]
mod macos {
    use std::cell::RefCell;

    use eframe::egui::Rect;
    use objc2::rc::{Allocated, Retained};
    use objc2::runtime::AnyObject;
    use objc2::{AllocAnyThread, DefinedClass, Message, class, define_class, msg_send, sel};
    use objc2_foundation::{NSArray, NSObject, NSPoint, NSRect, NSRectEdge, NSSize, NSString, NSURL};

    use super::Item;

    struct Menu {
        picker: Retained<AnyObject>,
        view: Retained<AnyObject>,
        button: NSRect,
    }

    define_class!(
        // SAFETY: NSObject asks nothing of its subclasses, and there is no Drop.
        #[unsafe(super(NSObject))]
        #[name = "TailSocksShare"]
        #[ivars = Menu]
        struct Later;

        impl Later {
            // SAFETY: performSelector calls it with its one argument.
            #[unsafe(method(show:))]
            fn show(&self, _argument: Option<&AnyObject>) {
                let Menu { picker, view, button } = self.ivars();
                // SAFETY: the arguments have the types of the method. The run
                // loop of the main thread calls this.
                unsafe {
                    let _: () = msg_send![
                        &**picker,
                        showRelativeToRect: *button,
                        ofView: &**view,
                        preferredEdge: NSRectEdge::MaxY,
                    ];
                }
            }
        }
    );

    thread_local! {
        /// AppKit does not say that it keeps the open menu alive.
        static LAST: RefCell<Option<Retained<Later>>> = const { RefCell::new(None) };
    }

    pub fn share(item: &Item, button: Rect) -> Result<(), String> {
        // SAFETY: the methods have these types. The window system has loaded
        // AppKit, and egui draws, so also clicks, on the main thread.
        unsafe {
            let app: Retained<AnyObject> = msg_send![class!(NSApplication), sharedApplication];
            let window: Option<Retained<AnyObject>> = msg_send![&*app, keyWindow];
            let window = window.ok_or("macOS: no key window")?;
            let view: Option<Retained<AnyObject>> = msg_send![&*window, contentView];
            let view = view.ok_or("macOS: no content view")?;

            let mut top = f64::from(button.min.y);
            let flipped: bool = msg_send![&*view, isFlipped];
            if !flipped {
                let bounds: NSRect = msg_send![&*view, bounds];
                top = bounds.size.height - f64::from(button.max.y);
            }
            let button = NSRect::new(
                NSPoint::new(button.min.x.into(), top),
                NSSize::new(button.width().into(), button.height().into()),
            );
            let picker = match item {
                Item::File(path) => {
                    let path = path.to_str().ok_or_else(|| path.display().to_string())?;
                    picker(&NSArray::from_retained_slice(&[NSURL::fileURLWithPath(&NSString::from_str(path))]))
                }
                Item::Address(ip) => picker(&NSArray::from_retained_slice(&[NSString::from_str(&ip.to_string())])),
            };

            // The menu runs its own loop until it is closed, and winit must
            // not get an event while it handles this click. So it opens when
            // this frame is over. The run loop keeps `later` until then.
            let later = Later::alloc().set_ivars(Menu { picker, view, button });
            let later: Retained<Later> = msg_send![super(later), init];
            let _: () = msg_send![
                &*later,
                performSelector: sel!(show:),
                withObject: None::<&AnyObject>,
                afterDelay: 0.0f64,
            ];
            LAST.set(Some(later));
        }
        Ok(())
    }

    /// # Safety
    /// The items must be ones that can be shared.
    unsafe fn picker<T: Message>(items: &NSArray<T>) -> Retained<AnyObject> {
        // SAFETY: initWithItems: takes an array.
        unsafe {
            let picker: Allocated<AnyObject> = msg_send![class!(NSSharingServicePicker), alloc];
            msg_send![picker, initWithItems: items]
        }
    }
}
