//! "Send with TailSocks" in the menu "Services" and the context menu of the
//! Finder. `packaging/macos/Info.plist` declares it, and macOS starts the app
//! for it if necessary. Only an app bundle has it, and nothing is written.

use std::cell::RefCell;
use std::path::PathBuf;

use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2::{AllocAnyThread, DefinedClass, class, define_class, msg_send};
use objc2_foundation::{NSArray, NSObject, NSString, NSURL};

/// `NSPortName` in the plist. `setServicesProvider:` would choose a name, and
/// its documentation does not say which one.
const PORT: &str = "TailSocks";

#[link(name = "AppKit", kind = "framework")]
unsafe extern "C" {
    static NSPasteboardURLReadingFileURLsOnlyKey: &'static NSString;
    fn NSRegisterServicesProvider(provider: &AnyObject, name: &NSString);
}

define_class!(
    // SAFETY: NSObject asks nothing of its subclasses, and there is no Drop.
    #[unsafe(super(NSObject))]
    #[name = "TailSocksService"]
    #[ivars = Box<dyn Fn(Vec<PathBuf>)>]
    struct Service;

    impl Service {
        // SAFETY: AppKit calls it on the main thread with these types. Its
        // name is `NSMessage` in the plist. The error is for a text that only
        // the log of the system would get, so it stays as it is.
        #[unsafe(method(sendFiles:userData:error:))]
        fn send(&self, board: &AnyObject, _data: Option<&AnyObject>, _error: *mut *mut NSString) {
            // SAFETY: it is called with a pasteboard.
            (self.ivars())(unsafe { files(board) });
        }
    }
);

thread_local! {
    /// AppKit does not say that it keeps it alive.
    static PROVIDER: RefCell<Option<Retained<Service>>> = const { RefCell::new(None) };
}

/// Offers it while the app runs, and calls `f` with the paths, on the main
/// thread. Nothing reads the files. Call it after AppKit has started.
pub fn offer(f: impl Fn(Vec<PathBuf>) + 'static) {
    let service = service(f);
    // SAFETY: the provider has the method, and stays in `PROVIDER`.
    unsafe { NSRegisterServicesProvider(&service, &NSString::from_str(PORT)) };
    PROVIDER.set(Some(service));
}

fn service(f: impl Fn(Vec<PathBuf>) + 'static) -> Retained<Service> {
    let service = Service::alloc().set_ivars(Box::new(f));
    // SAFETY: this is the initializer of its superclass.
    unsafe { msg_send![super(service), init] }
}

/// # Safety
/// `board` must be an `NSPasteboard`.
unsafe fn files(board: &AnyObject) -> Vec<PathBuf> {
    // SAFETY: these are methods of NSPasteboard, NSNumber, NSDictionary and
    // NSURL with their types. Only file URLs are read.
    unsafe {
        let classes = NSArray::from_slice(&[class!(NSURL)]);
        let yes: Retained<AnyObject> = msg_send![class!(NSNumber), numberWithBool: true];
        let options: Retained<AnyObject> = msg_send![
            class!(NSDictionary),
            dictionaryWithObject: &*yes,
            forKey: NSPasteboardURLReadingFileURLsOnlyKey,
        ];
        let urls: Option<Retained<NSArray<NSURL>>> =
            msg_send![board, readObjectsForClasses: &*classes, options: &*options];
        let path = |url: Retained<NSURL>| -> Option<PathBuf> {
            let path: Option<Retained<NSString>> = msg_send![&*url, path];
            Some(path?.to_string().into())
        };
        urls.map(|urls| urls.to_vec().into_iter().filter_map(path).collect()).unwrap_or_default()
    }
}

#[cfg(test)]
mod tests {
    use objc2::sel;

    use super::*;

    const PLIST: &str = include_str!("../../../../packaging/macos/Info.plist");

    /// Otherwise the entry is in the menu and does nothing.
    #[test]
    fn the_plist_has_the_same_names() {
        let service = service(|_| ());
        let (_, declared) = PLIST.split_once("<key>NSServices</key>").unwrap();
        let (_, after) = declared.split_once("<key>NSMessage</key>").unwrap();
        let name = after.split_once("<string>").unwrap().1.split_once("</string>").unwrap().0;
        assert_eq!(name, "sendFiles");
        // SAFETY: any object can be asked this.
        let answers: bool = unsafe { msg_send![&*service, respondsToSelector: sel!(sendFiles:userData:error:)] };
        assert!(answers);
        assert!(declared.contains(&format!("<key>NSPortName</key>\n\t\t\t<string>{PORT}</string>")));
        assert!(declared.contains("<key>NSSendFileTypes</key>") && !declared.contains("NSReturnTypes"));
        // The name in Russian is found by the one in English.
        let russian = include_str!("../../../../packaging/macos/ru.lproj/ServicesMenu.strings");
        let (_, after) = declared.split_once("<key>default</key>").unwrap();
        let name = after.split_once("<string>").unwrap().1.split_once("</string>").unwrap().0;
        assert!(russian.contains(&format!("\"{name}\" = \"")), "{name}");
    }
}
