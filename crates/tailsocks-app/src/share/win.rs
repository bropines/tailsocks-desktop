//! The share window of Windows, for a program without a package.
//!
//! 1. A click only keeps the offer and sets a timer. These calls may run a
//!    message loop, and winit panics if Windows asks it to draw while it still
//!    handles the click (it keeps all other events for later, but not that
//!    one). The timer comes from winit's message loop, where nothing is handled.
//!    It is the thread of the window, whose COM apartment winit has made (an
//!    STA, for dropped files).
//! 2. `GetForWindow` gives the manager of our window. Its handler stays until
//!    the next click, because Windows calls it after `ShowShareUIForWindow` has
//!    returned. See [`Offers`] for several clicks and closed windows.
//! 3. The handler gives a title, and the address. A file has to be opened
//!    first, so the request is put off with a deferral, and nothing waits. The
//!    deferral is always completed, see [`Deferral`].
//!
//! Windows says nothing to us when the user cancels, and nothing is left to do
//! then. Each error goes to the app's window, or to the next one. An error
//! while Windows waits for the offer also goes to the share window.
//!
//! We only read the file's path. Windows opens it, and gives it to the other
//! program for reading only.

use std::cell::Cell;
use std::mem::ManuallyDrop;
use std::ptr::null_mut;
use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Duration;

use windows::ApplicationModel::DataTransfer::{
    DataPackage, DataRequest, DataRequestDeferral, DataRequestedEventArgs, DataTransferManager,
};
use windows::Foundation::TypedEventHandler;
use windows::Storage::{IStorageItem, StorageFile};
use windows::Win32::Foundation::HWND;
use windows::Win32::UI::Shell::IDataTransferManagerInterop;
use windows::core::{Error, HSTRING, Interface, Result, factory};
use windows_sys::Win32::UI::Input::KeyboardAndMouse::GetActiveWindow;
use windows_sys::Win32::UI::WindowsAndMessaging::{KillTimer, SetTimer};

use super::offers::{Manager, Offers, Slot};
use super::{Item, Offer, Problem};

/// Windows asks at once. After this time it has most likely opened nothing.
const ANSWER: Duration = Duration::from_secs(10);

/// Windows has said that it has no share window.
static NONE: AtomicBool = AtomicBool::new(false);

thread_local! {
    /// The window of the last click, and what is to be shared, until the timer.
    static CLICKED: Cell<Option<(HWND, Offer)>> = const { Cell::new(None) };

    /// Never dropped: at the end of the thread COM may already be gone.
    static OFFERS: ManuallyDrop<Offers<Window>> = ManuallyDrop::new(Offers::default());
}

pub fn available() -> bool {
    !NONE.load(Ordering::Relaxed)
}

pub fn share(offer: Offer) {
    let report = offer.report.clone();
    // SAFETY: no arguments. It only finds windows of this thread, which is
    // the one that draws, so it is the window that was clicked.
    let window = unsafe { GetActiveWindow() };
    if window.is_null() {
        return report(Problem::Failed("Windows: no active window".into()));
    }
    CLICKED.set(Some((HWND(window), offer))); // the newest click counts
    // SAFETY: without a window the timer belongs to this thread, and `later`
    // has the right type.
    if unsafe { SetTimer(null_mut(), 0, 0, Some(later)) } == 0 {
        let why = std::io::Error::last_os_error();
        CLICKED.set(None);
        report(Problem::Failed(why.to_string()));
    }
}

unsafe extern "system" fn later(_: windows_sys::Win32::Foundation::HWND, _: u32, timer: usize, _: u32) {
    // SAFETY: Windows gives the ID of this timer. It must come only once.
    unsafe { KillTimer(null_mut(), timer) };
    let Some((window, offer)) = CLICKED.take() else { return }; // an earlier timer took it
    let offer = Arc::new(offer);
    if let Err(problem) = show(window, offer.clone()) {
        (offer.report)(problem);
    }
}

fn show(window: HWND, offer: Arc<Offer>) -> std::result::Result<(), Problem> {
    let failed = |why: Error| Problem::Failed(why.to_string());
    if !DataTransferManager::IsSupported().map_err(failed)? {
        NONE.store(true, Ordering::Relaxed);
        return Err(Problem::NoMenu);
    }
    let interop: IDataTransferManagerInterop =
        factory::<DataTransferManager, IDataTransferManagerInterop>().map_err(failed)?;
    // SAFETY: Windows checks the handle. This is the thread of the window.
    let manager: DataTransferManager = unsafe { interop.GetForWindow(window) }.map_err(failed)?;
    let window = Window { interop, manager, window };
    let (number, slot) = OFFERS
        .with(|offers| offers.show(window, offer).map(|number| (number, offers.slot.clone())))
        .map_err(Problem::Failed)?;

    // It may say that all is well and open nothing.
    let watch = move || {
        std::thread::sleep(ANSWER);
        if let Some(offer) = slot.unasked(number) {
            (offer.report)(Problem::NoAnswer);
        }
    };
    let watch = std::thread::Builder::new().name("share".into()).spawn(watch);
    watch.map(drop).map_err(|why| Problem::Failed(why.to_string()))
}

#[derive(Clone)]
struct Window {
    interop: IDataTransferManagerInterop,
    manager: DataTransferManager,
    window: HWND,
}

impl Manager for Window {
    type Token = i64;

    fn add(&self, slot: &Slot) -> std::result::Result<i64, String> {
        let slot = slot.clone();
        let handler = TypedEventHandler::<DataTransferManager, DataRequestedEventArgs>::new(move |_sender, args| {
            // Without an offer Windows itself says that there is nothing.
            let Some(offer) = slot.ask() else { return Ok(()) };
            match args.ok().and_then(|args| args.Request()) {
                Ok(request) => answer(&request, &offer),
                Err(why) => (offer.report)(Problem::Failed(why.to_string())),
            }
            Ok(())
        });
        self.manager.DataRequested(&handler).map_err(|why| why.to_string())
    }

    fn remove(&self, token: i64) {
        let _ = self.manager.RemoveDataRequested(token); // see Slot
    }

    fn show(&self) -> std::result::Result<(), String> {
        // SAFETY: Windows checks the handle. This is the thread of the window.
        unsafe { self.interop.ShowShareUIForWindow(self.window) }.map_err(|why| why.to_string())
    }
}

/// Completes the request when nothing needs it any more, also after an error
/// and if Windows drops a callback without calling it. Otherwise the share
/// window would wait.
struct Deferral(DataRequestDeferral);

impl Drop for Deferral {
    fn drop(&mut self) {
        let _ = self.0.Complete(); // Windows has given up
    }
}

/// Call it before the deferral is completed.
fn fail(request: &DataRequest, offer: &Offer, why: &Error) {
    // Not every version of Windows shows this text, so the app says it too.
    let _ = request.FailWithDisplayText(&HSTRING::from(offer.failure.as_str()));
    (offer.report)(Problem::Failed(why.to_string()));
}

fn answer(request: &DataRequest, offer: &Arc<Offer>) {
    let data = || -> Result<DataPackage> {
        let data = request.Data()?;
        // Windows refuses an offer without a title.
        data.Properties()?.SetTitle(&HSTRING::from(offer.title.as_str()))?;
        Ok(data)
    };
    let result = data().and_then(|data| match &offer.item {
        Item::Address(ip) => data.SetText(&HSTRING::from(ip.to_string())),
        Item::File(path) => {
            open(request, offer, data, &HSTRING::from(path.as_path()), request.GetDeferral()?);
            Ok(())
        }
    });
    if let Err(why) = result {
        fail(request, offer, &why);
    }
}

/// Handles its own errors, because they must come before the deferral's end.
fn open(request: &DataRequest, offer: &Arc<Offer>, data: DataPackage, path: &HSTRING, deferral: DataRequestDeferral) {
    let deferral = Arc::new(Deferral(deferral));
    let (later, late_request, late_offer) = (deferral.clone(), request.clone(), offer.clone());
    let opened = move |file: Result<StorageFile>| {
        let _deferral = later; // until the end of this
        if let Err(why) = file.and_then(|file| add_file(&data, &file)) {
            fail(&late_request, &late_offer, &why);
        }
    };
    if let Err(why) = StorageFile::GetFileFromPathAsync(path).and_then(|file| file.when(opened)) {
        fail(request, offer, &why);
    }
    drop(deferral);
}

fn add_file(data: &DataPackage, file: &StorageFile) -> Result<()> {
    let item: IStorageItem = file.cast()?;
    // `Some` gives the compiler the type of the list, IIterable. It is in a
    // crate that we do not name. Reading only, as the name says.
    data.SetStorageItemsReadOnly(Some(&vec![Some(item)].into()))
}
