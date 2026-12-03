//! What Windows says about see-through windows, and when that changes.

use std::cell::OnceCell;
use std::ptr::{null, null_mut};

use windows_sys::Win32::Foundation::{ERROR_SUCCESS, HWND, LPARAM, LRESULT, WPARAM};
use windows_sys::Win32::System::Registry::{HKEY_CURRENT_USER, RRF_RT_REG_DWORD, RegGetValueW};
use windows_sys::Win32::UI::Accessibility::{HCF_HIGHCONTRASTON, HIGHCONTRASTW};
use windows_sys::Win32::UI::WindowsAndMessaging::{
    CreateWindowExW, DefWindowProcW, RegisterClassW, SPI_GETHIGHCONTRAST, SystemParametersInfoW,
    WM_DWMCOLORIZATIONCOLORCHANGED, WM_SETTINGCHANGE, WM_SYSCOLORCHANGE, WM_THEMECHANGED, WNDCLASSW, WS_EX_TOOLWINDOW,
    WS_POPUP,
};

fn wide(text: &str) -> Vec<u16> {
    text.encode_utf16().chain([0]).collect()
}

/// "Transparency effects" in the settings. `None` is not known.
pub fn effects() -> Option<bool> {
    let key = wide(r"Software\Microsoft\Windows\CurrentVersion\Themes\Personalize");
    let name = wide("EnableTransparency");
    let mut value = 0_u32;
    let mut size = size_of::<u32>() as u32;
    // SAFETY: the names end with a zero, and `size` is the size of `value`.
    let result = unsafe {
        RegGetValueW(
            HKEY_CURRENT_USER,
            key.as_ptr(),
            name.as_ptr(),
            RRF_RT_REG_DWORD,
            null_mut(),
            (&raw mut value).cast(),
            &mut size,
        )
    };
    (result == ERROR_SUCCESS).then_some(value != 0)
}

/// Whether a contrast theme is used. `None` is not known.
pub fn high_contrast() -> Option<bool> {
    let size = size_of::<HIGHCONTRASTW>() as u32;
    let mut info = HIGHCONTRASTW { cbSize: size, ..Default::default() };
    // SAFETY: `info` is what this asks for, and says its own size.
    let read = unsafe { SystemParametersInfoW(SPI_GETHIGHCONTRAST, size, (&raw mut info).cast(), 0) };
    (read != 0).then_some(info.dwFlags & HCF_HIGHCONTRASTON != 0)
}

thread_local! {
    static CHANGED: OnceCell<Box<dyn Fn()>> = const { OnceCell::new() };
}

unsafe extern "system" fn handle(window: HWND, message: u32, w: WPARAM, l: LPARAM) -> LRESULT {
    if matches!(message, WM_SETTINGCHANGE | WM_THEMECHANGED | WM_SYSCOLORCHANGE | WM_DWMCOLORIZATIONCOLORCHANGED) {
        // When the thread ends, it may be gone already.
        let _ = CHANGED.try_with(|changed| {
            if let Some(changed) = changed.get() {
                changed();
            }
        });
    }
    // SAFETY: these are what Windows has given.
    unsafe { DefWindowProcW(window, message, w, l) }
}

/// Windows tells every window that is not inside another one, so this makes
/// one that is never shown. The thread of the app's own window has to call it,
/// because that one handles the messages of all its windows.
pub fn watch(f: impl Fn() + 'static) -> Result<(), String> {
    let failed = || Err(std::io::Error::last_os_error().to_string());
    if CHANGED.with(|changed| changed.set(Box::new(f))).is_err() {
        return Err("it is already watched".into());
    }
    let name = wide("TailSocks look");
    let class = WNDCLASSW { lpfnWndProc: Some(handle), lpszClassName: name.as_ptr(), ..Default::default() };
    // SAFETY: the name ends with a zero, and `handle` is what a class needs.
    if unsafe { RegisterClassW(&class) } == 0 {
        return failed();
    }
    // SAFETY: the class is there. The window lives as long as this thread.
    let window = unsafe {
        CreateWindowExW(
            WS_EX_TOOLWINDOW,
            name.as_ptr(),
            null(),
            WS_POPUP,
            0,
            0,
            0,
            0,
            null_mut(),
            null_mut(),
            null_mut(),
            null(),
        )
    };
    if window.is_null() { failed() } else { Ok(()) }
}
