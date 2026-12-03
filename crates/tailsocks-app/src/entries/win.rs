//! The registry and the shortcut of [`super`]. No test runs this.
//!
//! Shortcuts need COM. Each call makes and ends its own apartment, so these
//! methods must not be called on the thread of the window.

use std::os::windows::ffi::OsStringExt;
use std::path::PathBuf;
use std::ptr::{null, null_mut};

use windows::Win32::System::Com::{
    CLSCTX_INPROC_SERVER, COINIT_APARTMENTTHREADED, CoCreateInstance, CoInitializeEx, CoTaskMemFree, CoUninitialize,
    IPersistFile, STGM_READ,
};
use windows::Win32::UI::Shell::{
    FOLDERID_SendTo, IShellLinkW, KF_FLAG_DEFAULT, SHGetKnownFolderPath, SLGP_RAWPATH, ShellLink,
};
use windows::core::{HSTRING, Interface};
use windows_sys::Win32::Foundation::{
    ERROR_FILE_NOT_FOUND, ERROR_MORE_DATA, ERROR_NO_MORE_ITEMS, ERROR_PATH_NOT_FOUND, ERROR_SUCCESS,
};
use windows_sys::Win32::System::Registry::{
    HKEY, HKEY_CURRENT_USER, HKEY_LOCAL_MACHINE, KEY_READ, REG_SZ, RegCloseKey, RegDeleteKeyValueW, RegDeleteKeyW,
    RegEnumKeyExW, RegEnumValueW, RegOpenKeyExW, RegSetKeyValueW,
};
use windows_sys::Win32::UI::Shell::{SHCNE_ASSOCCHANGED, SHCNF_IDLIST, SHChangeNotify};

use super::{Key, Shortcut, System, Value};

const CLASSES: &str = r"Software\Classes";
const CHOICE: &str = r"Software\Microsoft\Windows\Shell\Associations\UrlAssociations\tailsocks\UserChoice";
const SEND_TO: &str = "TailSocks.lnk";

/// The longest name of a value, with its zero.
const NAME: usize = 16384;
/// Ours are much shorter. A longer one is not ours, and is not read.
const DATA: usize = 64 << 10;
/// Of the keys and values in one key. Ours have a few.
const MOST: u32 = 64;

pub struct Windows;

fn wide(text: &str) -> Vec<u16> {
    text.encode_utf16().chain([0]).collect()
}

fn in_classes(key: &str) -> Vec<u16> {
    wide(&format!(r"{CLASSES}\{key}"))
}

fn error(code: u32) -> String {
    std::io::Error::from_raw_os_error(code as i32).to_string()
}

fn done(code: u32) -> Result<(), String> {
    if code == ERROR_SUCCESS { Ok(()) } else { Err(error(code)) }
}

fn is_missing(code: u32) -> bool {
    matches!(code, ERROR_FILE_NOT_FOUND | ERROR_PATH_NOT_FOUND)
}

/// Closed at the end.
struct Open(HKEY);

impl Drop for Open {
    fn drop(&mut self) {
        // SAFETY: it is an open key, and only this closes it.
        unsafe { RegCloseKey(self.0) };
    }
}

fn read(root: HKEY, key: &[u16]) -> Result<Option<Key>, String> {
    let mut open = null_mut();
    // SAFETY: the name ends with a zero, and `open` can be written.
    match unsafe { RegOpenKeyExW(root, key.as_ptr(), 0, KEY_READ, &mut open) } {
        ERROR_SUCCESS => {}
        code if is_missing(code) => return Ok(None),
        code => return Err(error(code)),
    }
    let open = Open(open);
    let mut found = Key::default();
    for n in 0..=MOST {
        if n == MOST {
            return Err(format!("a key has more than {MOST} values or keys"));
        }
        let (mut name, mut data) = (vec![0u16; NAME], vec![0u8; DATA]);
        let (mut name_len, mut data_len, mut kind) = (NAME as u32, DATA as u32, 0);
        // SAFETY: the lengths are those of the buffers, in their units.
        let code = unsafe {
            RegEnumValueW(
                open.0,
                n,
                name.as_mut_ptr(),
                &mut name_len,
                null(),
                &mut kind,
                data.as_mut_ptr(),
                &mut data_len,
            )
        };
        let value = match code {
            ERROR_NO_MORE_ITEMS => break,
            ERROR_MORE_DATA => Value::Other,
            ERROR_SUCCESS if kind == REG_SZ => text(&data[..data_len as usize]),
            ERROR_SUCCESS => Value::Other,
            code => return Err(error(code)),
        };
        found.values.push((String::from_utf16_lossy(&name[..(name_len as usize).min(NAME)]), value));
    }
    for n in 0..=MOST {
        if n == MOST {
            return Err(format!("a key has more than {MOST} values or keys"));
        }
        let (mut name, mut len) = (vec![0u16; 256], 256); // the longest one has 255
        // SAFETY: the length is that of the buffer. The rest is not wanted.
        let code = unsafe {
            RegEnumKeyExW(open.0, n, name.as_mut_ptr(), &mut len, null(), null_mut(), null_mut(), null_mut())
        };
        match code {
            ERROR_NO_MORE_ITEMS => break,
            ERROR_SUCCESS => found.keys.push(String::from_utf16_lossy(&name[..len as usize])),
            code => return Err(error(code)),
        }
    }
    Ok(Some(found))
}

/// Without the zero at its end. With another one inside or half a letter it is
/// not ours.
fn text(data: &[u8]) -> Value {
    let units: Vec<u16> = data.as_chunks().0.iter().map(|two| u16::from_le_bytes(*two)).collect();
    let units = units.strip_suffix(&[0]).unwrap_or(&units);
    match String::from_utf16(units) {
        Ok(text) if !text.contains('\0') && data.len().is_multiple_of(2) => Value::Text(text),
        _ => Value::Other,
    }
}

/// So that the Explorer sees it at once.
fn changed() {
    // SAFETY: this event has no items.
    unsafe { SHChangeNotify(SHCNE_ASSOCCHANGED as i32, SHCNF_IDLIST, null(), null()) };
}

fn send_to() -> Result<PathBuf, String> {
    // SAFETY: the text is valid until it is freed, also after an error it may
    // be freed, and it ends with a zero.
    unsafe {
        let path = SHGetKnownFolderPath(&FOLDERID_SendTo, KF_FLAG_DEFAULT, None).map_err(|e| e.to_string())?;
        let folder = PathBuf::from(std::ffi::OsString::from_wide(path.as_wide()));
        CoTaskMemFree(Some(path.0.cast()));
        Ok(folder.join(SEND_TO))
    }
}

/// With its own apartment. `f` must not keep anything of COM.
fn with_link<T>(f: impl FnOnce(&IShellLinkW) -> windows::core::Result<T>) -> Result<T, String> {
    // SAFETY: an apartment that could be made is ended after the last use of
    // the link, which is only used here.
    unsafe {
        CoInitializeEx(None, COINIT_APARTMENTTHREADED).ok().map_err(|e| e.to_string())?;
        let result = {
            let link: windows::core::Result<IShellLinkW> = CoCreateInstance(&ShellLink, None, CLSCTX_INPROC_SERVER);
            link.and_then(|link| f(&link))
        };
        CoUninitialize();
        result.map_err(|e| e.to_string())
    }
}

impl System for Windows {
    fn key(&self, key: &str) -> Result<Option<Key>, String> {
        read(HKEY_CURRENT_USER, &in_classes(key))
    }

    fn set(&self, key: &str, name: &str, text: &str) -> Result<(), String> {
        let (key, name, text) = (in_classes(key), wide(name), wide(text));
        let bytes = (text.len() * 2) as u32;
        // SAFETY: the texts end with a zero, and `bytes` is the size of `text`.
        done(unsafe {
            RegSetKeyValueW(HKEY_CURRENT_USER, key.as_ptr(), name.as_ptr(), REG_SZ, text.as_ptr().cast(), bytes)
        })?;
        changed();
        Ok(())
    }

    fn delete_value(&self, key: &str, name: &str) -> Result<(), String> {
        let (key, name) = (in_classes(key), wide(name));
        // SAFETY: the texts end with a zero.
        done(unsafe { RegDeleteKeyValueW(HKEY_CURRENT_USER, key.as_ptr(), name.as_ptr()) })?;
        changed();
        Ok(())
    }

    /// Windows refuses if there is a key in it.
    fn delete_key(&self, key: &str) -> Result<(), String> {
        let key = in_classes(key);
        // SAFETY: the text ends with a zero.
        done(unsafe { RegDeleteKeyW(HKEY_CURRENT_USER, key.as_ptr()) })?;
        changed();
        Ok(())
    }

    fn for_all_users(&self, key: &str) -> Result<Option<Value>, String> {
        let found = read(HKEY_LOCAL_MACHINE, &in_classes(key))?;
        Ok(found.map(|key| {
            let default = key.values.into_iter().find(|(name, _)| name.is_empty());
            default.map_or(Value::Other, |(_, value)| value)
        }))
    }

    fn chosen_for_links(&self) -> Result<Option<String>, String> {
        let Some(key) = read(HKEY_CURRENT_USER, &wide(CHOICE))? else { return Ok(None) };
        let id = key.values.into_iter().find(|(name, _)| name.eq_ignore_ascii_case("ProgId"));
        Ok(id.map(|(_, value)| super::text(&value)))
    }

    fn shortcut(&self) -> Result<Option<Shortcut>, String> {
        let path = send_to()?;
        match std::fs::symlink_metadata(&path) {
            Ok(found) if found.is_file() => {}
            Ok(_) => return Err(format!("{}: this is no file", path.display())),
            Err(e) if e.kind() == std::io::ErrorKind::NotFound => return Ok(None),
            Err(e) => return Err(format!("{}: {e}", path.display())),
        }
        let file = HSTRING::from(path.as_path());
        with_link(|link| {
            let (mut program, mut arguments) = ([0u16; 1024], [0u16; 1024]);
            // SAFETY: the buffers are writable, and the file is not changed or
            // looked for.
            unsafe {
                link.cast::<IPersistFile>()?.Load(&file, STGM_READ)?;
                link.GetPath(&mut program, null_mut(), SLGP_RAWPATH.0 as u32)?;
                link.GetArguments(&mut arguments)?;
            }
            let text = |all: &[u16]| String::from_utf16_lossy(all.split(|c| *c == 0).next().unwrap_or_default());
            Ok(Some(Shortcut { program: text(&program), arguments: text(&arguments) }))
        })
    }

    fn make_shortcut(&self, shortcut: &Shortcut) -> Result<(), String> {
        let file = HSTRING::from(send_to()?.as_path());
        let (program, arguments) = (HSTRING::from(&shortcut.program), HSTRING::from(&shortcut.arguments));
        with_link(|link| {
            // SAFETY: all texts are valid during the calls.
            unsafe {
                link.SetPath(&program)?;
                link.SetArguments(&arguments)?;
                link.SetIconLocation(&program, 0)?;
                link.cast::<IPersistFile>()?.Save(&file, true)
            }
        })
    }

    fn remove_shortcut(&self) -> Result<(), String> {
        let path = send_to()?;
        std::fs::remove_file(&path).map_err(|e| format!("{}: {e}", path.display()))
    }
}
