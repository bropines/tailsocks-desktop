//! A connection to the layer: a Unix socket, or a named pipe on Windows.
//!
//! The pipe is opened for blocking use. Windows does not read and write such a
//! handle at the same time, so one connection must never need both at once.

use std::io::{self, Read, Write};

pub trait Stream: Read + Write + Send {}
impl<T: Read + Write + Send> Stream for T {}

#[cfg(unix)]
pub fn connect(path: &str) -> io::Result<Box<dyn Stream>> {
    // `tailsocksd --print-socket` has checked that the folder is private.
    Ok(Box::new(std::os::unix::net::UnixStream::connect(path)?))
}

#[cfg(windows)]
pub fn connect(path: &str) -> io::Result<Box<dyn Stream>> {
    use std::os::windows::fs::OpenOptionsExt;
    use std::time::{Duration, Instant};
    use windows_sys::Win32::Foundation::ERROR_PIPE_BUSY;

    const SECURITY_IDENTIFICATION: u32 = 1 << 16; // SECURITY_SQOS_PRESENT is set by std

    let end = Instant::now() + Duration::from_secs(5);
    loop {
        let opened = std::fs::OpenOptions::new()
            .read(true)
            .write(true)
            // The server may see who we are, but not act as us.
            .security_qos_flags(SECURITY_IDENTIFICATION)
            .open(path);
        match opened {
            Ok(pipe) => {
                owner::check(&pipe)?;
                return Ok(Box::new(pipe));
            }
            // Between two clients the pipe is busy for a moment.
            Err(e) if e.raw_os_error() == Some(ERROR_PIPE_BUSY as i32) && Instant::now() < end => {
                std::thread::sleep(Duration::from_millis(20));
            }
            Err(e) => return Err(e),
        }
    }
}

/// The same check as `checkPipeExclusiveToCurrentUser` in Tailscale's
/// safesocket. Another user of this computer could have created the pipe
/// first, and auth keys go through it.
#[cfg(windows)]
mod owner {
    use std::ffi::c_void;
    use std::fs::File;
    use std::io;
    use std::os::windows::io::AsRawHandle;
    use std::ptr::null_mut;

    use windows_sys::Win32::Foundation::{CloseHandle, ERROR_SUCCESS, HANDLE, LocalFree};
    use windows_sys::Win32::Security::Authorization::{GetSecurityInfo, SE_KERNEL_OBJECT};
    use windows_sys::Win32::Security::{
        ACCESS_ALLOWED_ACE, ACL, DACL_SECURITY_INFORMATION, EqualSid, GetAce, GetTokenInformation,
        OWNER_SECURITY_INFORMATION, PSECURITY_DESCRIPTOR, PSID, TOKEN_QUERY, TOKEN_USER, TokenUser,
    };
    use windows_sys::Win32::System::Threading::{GetCurrentProcess, OpenProcessToken};

    const ACCESS_ALLOWED_ACE_TYPE: u8 = 0;

    fn refused(why: &str) -> io::Error {
        io::Error::new(io::ErrorKind::PermissionDenied, format!("{why}, so it may not be TailSocks; not connected"))
    }

    fn ok(result: i32) -> io::Result<()> {
        if result == 0 { Err(io::Error::last_os_error()) } else { Ok(()) }
    }

    pub fn check(pipe: &File) -> io::Result<()> {
        let user = token_user()?;
        // SAFETY: GetTokenInformation has filled the buffer with a TOKEN_USER
        // whose SID is in the same buffer. u64 gives the alignment.
        let me = unsafe { (*user.as_ptr().cast::<TOKEN_USER>()).User.Sid };

        let (mut owner, mut dacl): (PSID, *mut ACL) = (null_mut(), null_mut());
        let mut sd: PSECURITY_DESCRIPTOR = null_mut();
        // SAFETY: the handle is open and the pointers are valid. owner and
        // dacl point into sd, which is freed only after their last use.
        unsafe {
            let code = GetSecurityInfo(
                pipe.as_raw_handle() as HANDLE,
                SE_KERNEL_OBJECT,
                OWNER_SECURITY_INFORMATION | DACL_SECURITY_INFORMATION,
                &mut owner,
                null_mut(),
                &mut dacl,
                null_mut(),
                &mut sd,
            );
            if code != ERROR_SUCCESS {
                return Err(io::Error::from_raw_os_error(code as i32));
            }
            let result = check_parts(owner, dacl, me);
            LocalFree(sd);
            result
        }
    }

    /// # Safety
    /// `owner` and `me` must be valid SIDs or null, and `dacl` a valid ACL or null.
    unsafe fn check_parts(owner: PSID, dacl: *const ACL, me: PSID) -> io::Result<()> {
        unsafe {
            if owner.is_null() || EqualSid(owner, me) == 0 {
                return Err(refused("the pipe belongs to another user"));
            }
            if dacl.is_null() {
                return Err(refused("any user may serve the pipe"));
            }
            for i in 0..u32::from((*dacl).AceCount) {
                let mut ace: *mut c_void = null_mut();
                ok(GetAce(dacl, i, &mut ace))?;
                let ace = ace.cast::<ACCESS_ALLOWED_ACE>();
                if (*ace).Header.AceType != ACCESS_ALLOWED_ACE_TYPE {
                    continue; // one that denies cannot let anyone in
                }
                let sid = &raw mut (*ace).SidStart;
                if EqualSid(sid.cast(), me) == 0 {
                    return Err(refused("another user may serve the pipe"));
                }
            }
        }
        Ok(())
    }

    fn token_user() -> io::Result<Vec<u64>> {
        let mut token: HANDLE = null_mut();
        // SAFETY: the pointers are valid, the size is that of the buffer, and
        // the token is closed once.
        unsafe {
            ok(OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &mut token))?;
            let mut len = 0;
            GetTokenInformation(token, TokenUser, null_mut(), 0, &mut len); // only asks for the size
            let mut buf = vec![0u64; (len as usize).div_ceil(8).max(1)];
            let result = ok(GetTokenInformation(token, TokenUser, buf.as_mut_ptr().cast(), len, &mut len));
            CloseHandle(token);
            result.map(|()| buf)
        }
    }
}
