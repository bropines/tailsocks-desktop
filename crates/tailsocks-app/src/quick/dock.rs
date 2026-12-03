//! The Dock menu of macOS. It has no items that stay anywhere: macOS asks for
//! it each time, through a method of the app's delegate. winit 0.30 has its
//! own delegate without that method, so it is added to its class.

use std::cell::RefCell;

use objc2::ffi::class_addMethod;
use objc2::rc::Retained;
use objc2::runtime::{AnyClass, AnyObject, Imp, Sel};
use objc2::{class, msg_send, sel};
use tray_icon::menu::{ContextMenu, Menu};

use crate::tray::{self, Item};

thread_local! {
    /// What the tray menu has now.
    static ITEMS: RefCell<Vec<Item>> = const { RefCell::new(Vec::new()) };
    /// The last menu that macOS got, which nothing else keeps. A click on it
    /// may come after it is closed.
    static SHOWN: RefCell<Option<Menu>> = const { RefCell::new(None) };
}

/// For the next time that it is opened.
pub fn update(items: &[Item]) {
    ITEMS.with_borrow_mut(|old| {
        if old != items {
            items.clone_into(old);
        }
    });
}

type Method = unsafe extern "C-unwind" fn(*mut AnyObject, Sel, *mut AnyObject) -> *mut AnyObject;

unsafe extern "C-unwind" fn menu(_this: *mut AnyObject, _method: Sel, _app: *mut AnyObject) -> *mut AnyObject {
    // Without one, macOS shows only its own items.
    let Ok(menu) = ITEMS.with_borrow(|items| tray::build(items)) else { return std::ptr::null_mut() };
    let shown = menu.ns_menu();
    SHOWN.set(Some(menu));
    shown.cast()
}

/// Call it on the main thread, when the app has its delegate. The clicks go
/// where those of the tray menu go.
pub fn install() -> Result<(), String> {
    // SAFETY: these are methods of NSApplication and NSObject. AppKit has been
    // loaded, as there is a window.
    let class = unsafe {
        let app: Retained<AnyObject> = msg_send![class!(NSApplication), sharedApplication];
        let delegate: Option<Retained<AnyObject>> = msg_send![&*app, delegate];
        delegate.ok_or("macOS: the app has no delegate")?.class()
    };
    add(class)
}

/// Also says that it worked if it was added before, when there was another
/// window. It replaces no other method.
fn add(class: &'static AnyClass) -> Result<(), String> {
    let name = sel!(applicationDockMenu:);
    if let Some(old) = class.instance_method(name) {
        let ours = old.implementation() as usize == menu as Method as usize;
        return if ours { Ok(()) } else { Err("macOS: the app already has another Dock menu".into()) };
    }
    // SAFETY: the method takes and returns an object, as the types say, and
    // the class lives as long as the app.
    let added = unsafe {
        let method = std::mem::transmute::<Method, Imp>(menu);
        class_addMethod(std::ptr::from_ref(class).cast_mut(), name, method, c"@@:@".as_ptr())
    };
    if added.as_bool() { Ok(()) } else { Err("macOS: the Dock menu could not be added".into()) }
}

#[cfg(test)]
mod tests {
    use objc2::define_class;
    use objc2_foundation::NSObject;

    use super::*;

    define_class!(
        // SAFETY: NSObject asks nothing of its subclasses, and there is no Drop.
        #[unsafe(super(NSObject))]
        #[name = "TailSocksTestWithoutDockMenu"]
        struct Without;
    );

    define_class!(
        // SAFETY: the same.
        #[unsafe(super(NSObject))]
        #[name = "TailSocksTestWithDockMenu"]
        struct With;

        impl With {
            // SAFETY: nothing calls it.
            #[unsafe(method(applicationDockMenu:))]
            fn menu(&self, _app: Option<&AnyObject>) -> *mut AnyObject {
                std::ptr::null_mut()
            }
        }
    );

    /// With its own classes: there is no app, and nothing is in the Dock.
    #[test]
    fn it_is_added_once_and_replaces_nothing() {
        use objc2::ClassType;
        let name = sel!(applicationDockMenu:);
        assert!(Without::class().instance_method(name).is_none());
        assert_eq!([add(Without::class()), add(Without::class())], [Ok(()), Ok(())]);
        let added = Without::class().instance_method(name).unwrap().implementation() as usize;
        assert_eq!(added, menu as Method as usize);
        let theirs = With::class().instance_method(name).unwrap().implementation() as usize;
        assert!(add(With::class()).unwrap_err().contains("another"));
        assert_eq!(With::class().instance_method(name).unwrap().implementation() as usize, theirs);
    }
}
