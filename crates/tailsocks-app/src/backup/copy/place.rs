//! A new file that is whole or not there, and never in the place of another
//! one. After a crash only an encrypted file with a name that begins with a
//! dot can be left.

use std::fs::{self, File, OpenOptions};
use std::io::{self, Read, Write};
use std::path::Path;

use tailsocks_backend::protocol::backup::MAX_BACKUP;

use super::failure;
use crate::errors::Failure;

/// The steps, in their order. Tests fail before each of them.
#[cfg(test)]
pub const STEPS: [&str; 5] = ["open", "write", "sync", "read", "name"];

/// What a file has, if it is a normal one and not too large.
pub fn read(path: &Path) -> Result<Vec<u8>, Failure> {
    let failed = |e: io::Error| failure("backup_read", format!("{}: {e}", path.display()));
    if !fs::metadata(path).map_err(failed)?.is_file() {
        return Err(failure("backup_file", "this is no normal file".into()));
    }
    let mut out = Vec::new();
    // One more, so that a file that is too large is noticed.
    File::open(path).map_err(failed)?.take(MAX_BACKUP + 1).read_to_end(&mut out).map_err(failed)?;
    if out.len() as u64 > MAX_BACKUP {
        return Err(failure("backup_file", format!("the file is larger than {MAX_BACKUP} bytes")));
    }
    Ok(out)
}

/// Saves a new file. `check` gets what can be read of it, before it has its
/// name.
pub fn save(path: &Path, content: &[u8], check: impl FnOnce(&[u8]) -> Result<(), Failure>) -> Result<(), Failure> {
    steps(path, content, check, |_| Ok(()))
}

fn steps(
    path: &Path,
    content: &[u8],
    check: impl FnOnce(&[u8]) -> Result<(), Failure>,
    mut step: impl FnMut(&str) -> io::Result<()>,
) -> Result<(), Failure> {
    let taken = || failure("backup_taken", path.display().to_string());
    let failed = |e: io::Error| failure("backup_write", format!("{}: {e}", path.display()));
    if fs::symlink_metadata(path).is_ok() {
        return Err(taken()); // also a link that leads nowhere
    }
    let name = path.file_name().ok_or_else(|| failed(io::ErrorKind::InvalidInput.into()))?.to_string_lossy();
    let new = path.with_file_name(format!(".{name}.{}.new", std::process::id()));
    let mut options = OpenOptions::new();
    options.write(true).create_new(true);
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(&mut options, 0o600);
    step("open").map_err(failed)?;
    let mut out = options.open(&new).map_err(failed)?; // if it is there, it is not ours
    let mut write = || {
        step("write")?;
        out.write_all(content)?;
        step("sync")?;
        out.sync_all()
    };
    let written = write().map_err(failed);
    drop(out); // Windows cannot rename it before
    let saved = written.and_then(|()| {
        step("read").map_err(failed)?;
        let found = read(&new)?;
        if found != content {
            return Err(failure("backup_write", "what was written is not what can be read".into()));
        }
        check(&found)?;
        let named = step("name").and_then(|()| give_name(&new, path));
        named.map_err(|e| if e.kind() == io::ErrorKind::AlreadyExists { taken() } else { failed(e) })
    });
    if saved.is_err() {
        let _ = fs::remove_file(&new);
    }
    // The name too should survive a power failure. The file is whole anyway.
    #[cfg(unix)]
    if let Some(folder) = path.parent().filter(|_| saved.is_ok()) {
        let _ = File::open(folder).and_then(|folder| folder.sync_all());
    }
    saved
}

/// Fails if the name is taken, also if that happens at the same moment.
/// [`fs::rename`] would replace what is there.
///
/// On macOS and Linux a second name for the file does this almost everywhere.
/// Drives with FAT and many network drives have no such names, so there the
/// system's own call is tried. If a drive can do neither, nothing is saved.
#[cfg(unix)]
fn give_name(new: &Path, path: &Path) -> io::Result<()> {
    match fs::hard_link(new, path) {
        Ok(()) => {
            let _ = fs::remove_file(new); // only the second name of a whole file
            Ok(())
        }
        Err(e) if e.kind() == io::ErrorKind::AlreadyExists => Err(e),
        Err(_) => rename_new(new, path),
    }
}

#[cfg(any(target_os = "macos", target_os = "linux"))]
fn rename_new(new: &Path, path: &Path) -> io::Result<()> {
    use std::ffi::{CString, c_char, c_int, c_uint};
    use std::os::unix::ffi::OsStrExt;

    let text = |path: &Path| CString::new(path.as_os_str().as_bytes());
    let (new, path) = (text(new)?, text(path)?);
    #[cfg(target_os = "macos")]
    let result = {
        const RENAME_EXCL: c_uint = 4;
        unsafe extern "C" {
            fn renamex_np(from: *const c_char, to: *const c_char, flags: c_uint) -> c_int;
        }
        // SAFETY: both are texts with a zero at the end, and live long enough.
        unsafe { renamex_np(new.as_ptr(), path.as_ptr(), RENAME_EXCL) }
    };
    #[cfg(target_os = "linux")]
    let result = {
        const AT_FDCWD: c_int = -100;
        const RENAME_NOREPLACE: c_uint = 1;
        unsafe extern "C" {
            fn renameat2(
                from_dir: c_int,
                from: *const c_char,
                to_dir: c_int,
                to: *const c_char,
                flags: c_uint,
            ) -> c_int;
        }
        // SAFETY: the same.
        unsafe { renameat2(AT_FDCWD, new.as_ptr(), AT_FDCWD, path.as_ptr(), RENAME_NOREPLACE) }
    };
    if result == 0 { Ok(()) } else { Err(io::Error::last_os_error()) }
}

#[cfg(windows)]
fn give_name(new: &Path, path: &Path) -> io::Result<()> {
    use std::os::windows::ffi::OsStrExt;
    use windows_sys::Win32::Storage::FileSystem::{MOVEFILE_WRITE_THROUGH, MoveFileExW};

    let text = |path: &Path| path.as_os_str().encode_wide().chain([0]).collect::<Vec<u16>>();
    let (new, path) = (text(new), text(path));
    // Without MOVEFILE_REPLACE_EXISTING it fails if the name is taken.
    // SAFETY: both are texts with a zero at the end, and live long enough.
    if unsafe { MoveFileExW(new.as_ptr(), path.as_ptr(), MOVEFILE_WRITE_THROUGH) } != 0 {
        Ok(())
    } else {
        Err(io::Error::last_os_error())
    }
}

#[cfg(test)]
mod tests {
    use std::path::PathBuf;

    use super::*;

    fn folder(name: &str) -> PathBuf {
        let folder = std::env::temp_dir().join(format!("tailsocks-place-{name}-{}", std::process::id()));
        let _ = fs::remove_dir_all(&folder);
        fs::create_dir_all(&folder).unwrap();
        folder
    }

    fn names(folder: &Path) -> Vec<String> {
        fs::read_dir(folder).unwrap().map(|f| f.unwrap().file_name().into_string().unwrap()).collect()
    }

    fn code(result: Result<(), Failure>) -> Failure {
        result.expect_err("it fails")
    }

    #[test]
    fn a_failure_at_any_step_leaves_nothing() {
        let folder = folder("steps");
        let path = folder.join("a");
        for fails in STEPS {
            let full = |step: &str| if step == fails { Err(io::ErrorKind::StorageFull.into()) } else { Ok(()) };
            let e = code(steps(&path, b"content", |_| Ok(()), full));
            assert!(e.text.starts_with(&format!("{}: ", path.display())), "{fails}: {}", e.text);
            assert!(names(&folder).is_empty(), "{fails}: {:?}", names(&folder));
        }
        let refused = failure("backup_password", "the check".into());
        let checked = save(&path, b"content", |found| {
            assert_eq!(found, b"content");
            assert!(!path.exists() && names(&folder).len() == 1, "it has no name yet");
            Err(refused.clone())
        });
        assert_eq!((code(checked), names(&folder).len()), (refused, 0));

        let mut seen = Vec::new();
        let all = |step: &str| {
            seen.push(step.to_owned());
            Ok(())
        };
        steps(&path, b"content", |_| Ok(()), all).unwrap();
        assert_eq!((seen, names(&folder)), (STEPS.map(str::to_owned).to_vec(), vec!["a".to_owned()]));
        assert_eq!(fs::read(&path).unwrap(), b"content");
        #[cfg(unix)]
        assert_eq!(std::os::unix::fs::MetadataExt::mode(&fs::metadata(&path).unwrap()) & 0o777, 0o600);
        fs::remove_dir_all(folder).unwrap();
    }

    /// Also one that comes right before the name is given.
    #[test]
    fn nothing_is_ever_replaced() {
        let folder = folder("taken");
        let path = folder.join("a");
        let late = |step: &str| if step == "name" { fs::write(&path, "theirs") } else { Ok(()) };
        let taken = failure("backup_taken", path.display().to_string());
        assert_eq!(code(steps(&path, b"content", |_| Ok(()), late)), taken);
        assert_eq!((fs::read(&path).unwrap(), names(&folder).len()), (b"theirs".to_vec(), 1));
        let early = save(&path, b"content", |_| panic!("it is refused before anything is written"));
        assert_eq!(code(early), taken);

        // If there is no second name, this one decides.
        #[cfg(any(target_os = "macos", target_os = "linux"))]
        {
            let new = folder.join("new");
            fs::write(&new, "new").unwrap();
            assert_eq!(rename_new(&new, &path).unwrap_err().kind(), io::ErrorKind::AlreadyExists);
            assert_eq!((fs::read(&path).unwrap(), fs::read(&new).unwrap()), (b"theirs".to_vec(), b"new".to_vec()));
            rename_new(&new, &folder.join("free")).unwrap();
            assert!(!new.exists() && fs::read(folder.join("free")).unwrap() == b"new");
        }

        // A file of somebody else in the way of the temporary one stays too.
        let path = folder.join("b");
        let others = folder.join(format!(".b.{}.new", std::process::id()));
        fs::write(&others, "theirs").unwrap();
        assert!(save(&path, b"content", |_| Ok(())).is_err());
        assert!(!path.exists() && fs::read(&others).unwrap() == b"theirs");
        fs::remove_dir_all(folder).unwrap();
    }

    #[test]
    fn reads_only_files_that_are_not_too_large() {
        let folder = folder("read");
        assert!(read(&folder).is_err() && read(&folder.join("none")).is_err());
        let path = folder.join("a");
        fs::write(&path, vec![0; MAX_BACKUP as usize]).unwrap();
        assert!(read(&path).is_ok());
        fs::write(&path, vec![0; MAX_BACKUP as usize + 10]).unwrap();
        assert!(read(&path).unwrap_err().text.contains("larger"));
        fs::remove_dir_all(folder).unwrap();
    }
}
