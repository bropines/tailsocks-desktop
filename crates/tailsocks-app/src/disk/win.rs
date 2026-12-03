//! `tailsocks-mount.exe`, beside the app, shows the proxy as a drive through
//! WinFsp. It gets the password on its input and says in one line how it
//! went. It outlives the app, like the layer: the drive stays until it is
//! disconnected. Its drive has the label `TailSocks-PORT`, and the event
//! `Local\TailSocks-Disk-PORT` of this session ends it once no file is open
//! (`…-force` ends it at once). After "mounted" it says what failed and why a
//! disconnect was refused in its status file, see [`super::status_file`].
//! Nothing is installed, and the registry is only read, to find WinFsp.

use std::io::{BufRead, BufReader, Write};
use std::os::windows::process::CommandExt;
use std::path::PathBuf;
use std::process::{Command, Stdio};
use std::time::{Duration, Instant};

use windows_sys::Win32::Foundation::{CloseHandle, ERROR_SUCCESS};
use windows_sys::Win32::Storage::FileSystem::{GetDriveTypeW, GetLogicalDrives, GetVolumeInformationW};
use windows_sys::Win32::System::Registry::{HKEY_LOCAL_MACHINE, RRF_RT_REG_SZ, RRF_SUBKEY_WOW6432KEY, RegGetValueW};
use windows_sys::Win32::System::Threading::{CREATE_NO_WINDOW, OpenEventW, SetEvent};

use super::{Missing, Mounted, Request, Sys};

const DRIVE_FIXED: u32 = 3;
const EVENT_MODIFY_STATE: u32 = 2;
/// How long the helper may take: it asks the proxy first.
const LIMIT: Duration = Duration::from_secs(90);
/// How long a disconnect waits: the helper waits up to 10 s for open files.
const DISCONNECT: Duration = Duration::from_secs(15);

pub struct Win;

fn wide(text: &str) -> Vec<u16> {
    text.encode_utf16().chain([0]).collect()
}

fn helper() -> Option<PathBuf> {
    Some(std::env::current_exe().ok()?.with_file_name("tailsocks-mount.exe"))
}

/// WinFsp's folder, as its installer writes it for 32-bit programs.
fn winfsp() -> Option<PathBuf> {
    let (key, name) = (wide(r"SOFTWARE\WinFsp"), wide("InstallDir"));
    let mut value = vec![0u16; 1024];
    let mut bytes = (value.len() * 2) as u32;
    // SAFETY: the names end with a zero, and `bytes` is the size of `value`.
    let result = unsafe {
        RegGetValueW(
            HKEY_LOCAL_MACHINE,
            key.as_ptr(),
            name.as_ptr(),
            RRF_RT_REG_SZ | RRF_SUBKEY_WOW6432KEY,
            std::ptr::null_mut(),
            value.as_mut_ptr().cast(),
            &mut bytes,
        )
    };
    if result != ERROR_SUCCESS {
        return None;
    }
    let text = String::from_utf16_lossy(&value[..bytes as usize / 2]);
    Some(PathBuf::from(text.trim_end_matches('\0')))
}

fn letters() -> impl Iterator<Item = String> {
    // SAFETY: no arguments.
    let mask = unsafe { GetLogicalDrives() };
    (0..26u8).filter(move |i| mask & (1 << i) != 0).map(|i| format!("{}:\\", char::from(b'A' + i)))
}

/// The label of a fixed drive. Network drives are skipped: one that is gone
/// can keep this waiting for long.
fn label_of(root: &str) -> Option<String> {
    let root = wide(root);
    // SAFETY: `root` ends with a zero; the buffer has the size that is given.
    unsafe {
        if GetDriveTypeW(root.as_ptr()) != DRIVE_FIXED {
            return None;
        }
        let mut label = [0u16; 261];
        let null = std::ptr::null_mut();
        let ok = GetVolumeInformationW(
            root.as_ptr(),
            label.as_mut_ptr(),
            label.len() as u32,
            null,
            null,
            null,
            std::ptr::null_mut(),
            0,
        );
        let end = label.iter().position(|c| *c == 0).unwrap_or(label.len());
        (ok != 0).then(|| String::from_utf16_lossy(&label[..end]))
    }
}

impl Sys for Win {
    fn missing(&self) -> Option<Missing> {
        let dll = winfsp().is_some_and(|dir| dir.join("bin").join("winfsp-x64.dll").is_file());
        super::windows_missing(dll, helper().is_some_and(|h| h.is_file()))
    }

    fn mounted(&self) -> Result<Vec<Mounted>, String> {
        let found = letters().filter_map(|root| {
            let port = super::port_of_label(&label_of(&root)?)?;
            Some(Mounted { port, path: PathBuf::from(root) })
        });
        Ok(found.collect())
    }

    fn connect(&self, request: &Request) -> Result<Mounted, String> {
        let program = helper().ok_or("the folder of the app is not known")?;
        let mut child = Command::new(&program)
            .args(super::helper_args(request.addr, &super::status_file(request.addr.port())))
            .stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::null())
            .creation_flags(CREATE_NO_WINDOW)
            .spawn()
            .map_err(|e| format!("{}: {e}", program.display()))?;
        {
            let line = super::Secret::new(format!("{}\n", request.password.expose()));
            let mut stdin = child.stdin.take().ok_or("no input")?;
            stdin.write_all(line.expose().as_bytes()).map_err(|e| format!("tailsocks-mount: {e}"))?;
        } // the input closes here, and the copy is overwritten
        let stdout = child.stdout.take().ok_or("no output")?;
        let (sent, answer) = std::sync::mpsc::channel();
        std::thread::spawn(move || {
            let mut line = String::new();
            let _ = BufReader::new(stdout).read_line(&mut line);
            let _ = sent.send(line);
        });
        let line = match answer.recv_timeout(LIMIT) {
            Ok(line) => line,
            Err(_) => {
                let _ = child.kill(); // ours, by its handle
                let _ = child.wait();
                return Err(format!("tailsocks-mount did not answer in {} s", LIMIT.as_secs()));
            }
        };
        match super::helper_answer(&line) {
            Ok(path) => Ok(Mounted { port: request.addr.port(), path }),
            Err(why) => {
                let _ = child.wait();
                Err(why)
            }
        }
    }

    fn disconnect(&self, disk: &Mounted) -> Result<(), String> {
        let before = status(disk.port).refused_at;
        set(&super::stop_event(disk.port), disk)?;
        let limit = Instant::now() + DISCONNECT;
        while Instant::now() < limit {
            let still = self.mounted()?.contains(disk);
            if let Some(result) = super::disconnect_result(still, &status(disk.port), before) {
                return result;
            }
            std::thread::sleep(Duration::from_millis(200));
        }
        Err(format!("{} is still connected: a program may use it", disk.path.display()))
    }

    fn forces(&self) -> bool {
        true
    }

    fn force(&self, disk: &Mounted) -> Result<(), String> {
        set(&super::force_event(disk.port), disk)?;
        let limit = Instant::now() + Duration::from_secs(10);
        while Instant::now() < limit {
            if !self.mounted()?.contains(disk) {
                return Ok(());
            }
            std::thread::sleep(Duration::from_millis(200));
        }
        Err(format!("{} is still connected", disk.path.display()))
    }

    fn report(&self, port: u16) -> Option<String> {
        Some(status(port).failed).filter(|failed| !failed.is_empty())
    }
}

/// The helper's status. One that cannot be read says nothing: an older
/// helper keeps none.
fn status(port: u16) -> super::HelperStatus {
    std::fs::read_to_string(super::status_file(port)).map(|text| super::helper_status(&text)).unwrap_or_default()
}

/// Sets an event of the helper of this disk.
fn set(event: &str, disk: &Mounted) -> Result<(), String> {
    let name = wide(event);
    // SAFETY: the name ends with a zero; the handle is closed here.
    unsafe {
        let event = OpenEventW(EVENT_MODIFY_STATE, 0, name.as_ptr());
        if event.is_null() {
            let why = std::io::Error::last_os_error();
            return Err(format!("{} was not connected by this TailSocks: {why}", disk.path.display()));
        }
        let set = SetEvent(event);
        CloseHandle(event);
        if set == 0 {
            return Err(std::io::Error::last_os_error().to_string());
        }
    }
    Ok(())
}
