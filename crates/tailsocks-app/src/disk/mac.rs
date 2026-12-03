//! NetFS mounts the proxy as Finder's "Connect to Server" does, in `/Volumes`.
//! The name and the password are CFStrings in memory: they are in no
//! argument, no address and no log. NetFS shows no dialog (`NoUI`), so a
//! wrong password is an error here and not a question of the system.
//!
//! What is mounted comes from `getmntinfo`. A disk is unmounted with
//! `unmount(2)`, which a user may do with a mount of their own.

use std::ffi::{CStr, CString, c_char, c_int, c_void};
use std::path::PathBuf;
use std::ptr::null_mut;

use objc2::rc::Retained;
use objc2::runtime::AnyObject;
use objc2_foundation::{NSArray, NSMutableDictionary, NSNumber, NSString, NSURL};

use super::{Missing, Mounted, Request, Sys, USER};

#[link(name = "NetFS", kind = "framework")]
unsafe extern "C" {
    /// NetFS/NetFS.h. The CF types are toll-free bridged with these.
    fn NetFSMountURLSync(
        url: *const c_void,
        mountpath: *const c_void,
        user: *const c_void,
        passwd: *const c_void,
        open_options: *mut c_void,
        mount_options: *mut c_void,
        mountpoints: *mut *mut c_void,
    ) -> c_int;
}

/// NetFS's error for a canceled mount, and that of a wrong password.
const USER_CANCELED: c_int = -128;
const AUTH_FAILED: c_int = 80; // EAUTH

pub struct Mac;

fn text(chars: &[c_char]) -> String {
    // SAFETY: the kernel ends them with a zero within the array.
    let bytes: &[u8] = unsafe { std::slice::from_raw_parts(chars.as_ptr().cast(), chars.len()) };
    CStr::from_bytes_until_nul(bytes).map(|s| s.to_string_lossy().into_owned()).unwrap_or_default()
}

impl Sys for Mac {
    fn missing(&self) -> Option<Missing> {
        None
    }

    fn mounted(&self) -> Result<Vec<Mounted>, String> {
        let mut list: *mut libc::statfs = null_mut();
        // SAFETY: the list belongs to the C library and is read at once.
        let count = unsafe { libc::getmntinfo(&mut list, libc::MNT_NOWAIT) };
        if count <= 0 || list.is_null() {
            return Err(format!("getmntinfo: {}", std::io::Error::last_os_error()));
        }
        // SAFETY: getmntinfo said how many there are.
        let all = unsafe { std::slice::from_raw_parts(list, count as usize) };
        let mounted = all.iter().filter_map(|fs| {
            super::from_mount(&text(&fs.f_fstypename), &text(&fs.f_mntfromname), &text(&fs.f_mntonname))
        });
        Ok(mounted.collect())
    }

    fn connect(&self, request: &Request) -> Result<Mounted, String> {
        let address = format!("http://{}/", request.addr);
        let url = NSURL::URLWithString(&NSString::from_str(&address)).ok_or("not an address")?;
        let user = NSString::from_str(USER);
        let password = NSString::from_str(request.password.expose());
        let no_ui = NSString::from_str("NoUI");
        let open = NSMutableDictionary::<NSString, AnyObject>::from_slices(
            &[&*NSString::from_str("UIOption")],
            &[&*no_ui as &AnyObject],
        );
        // A soft mount gives up when the proxy is gone, instead of hanging.
        let yes = NSNumber::new_bool(true);
        let mount = NSMutableDictionary::<NSString, AnyObject>::from_slices(
            &[&*NSString::from_str("SoftMount")],
            &[&*yes as &AnyObject],
        );
        let mut points: *mut c_void = null_mut();
        let ptr = |object: &AnyObject| object as *const AnyObject as *const c_void;
        // SAFETY: each object is of the CF type that NetFS takes and outlives
        // the call. `points` is a new CFArray that we own.
        let code = unsafe {
            NetFSMountURLSync(
                ptr(&url),
                std::ptr::null(),
                ptr(&user),
                ptr(&password),
                ptr(&open) as *mut c_void,
                ptr(&mount) as *mut c_void,
                &mut points,
            )
        };
        // SAFETY: NetFS returns a CFArray of CFStrings with a +1 count, or none.
        let points: Option<Retained<NSArray<NSString>>> = unsafe { Retained::from_raw(points.cast()) };
        match code {
            0 => {}
            USER_CANCELED => return Err("canceled".into()),
            AUTH_FAILED => return Err("the proxy did not accept the password".into()),
            code if code > 0 => return Err(std::io::Error::from_raw_os_error(code).to_string()),
            code => return Err(format!("NetFS error {code}")),
        }
        let path = points.and_then(|points| points.firstObject()).map(|p| PathBuf::from(p.to_string()));
        Ok(Mounted { port: request.addr.port(), path: path.unwrap_or_default() })
    }

    fn disconnect(&self, disk: &Mounted) -> Result<(), String> {
        if disk.path.as_os_str().is_empty() {
            return Err("macOS did not say where it is".into());
        }
        let path = CString::new(disk.path.as_os_str().as_encoded_bytes()).map_err(|e| e.to_string())?;
        // SAFETY: the path ends with a zero.
        if unsafe { libc::unmount(path.as_ptr(), 0) } == 0 {
            return Ok(());
        }
        let error = std::io::Error::last_os_error();
        Err(match error.raw_os_error() {
            Some(libc::EBUSY) => format!("{}: a program still uses it", disk.path.display()),
            _ => format!("{}: {error}", disk.path.display()),
        })
    }
}
