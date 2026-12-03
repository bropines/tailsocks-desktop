//! gvfs mounts the proxy, as the file manager does with `dav://`. `gio mount`
//! gets only the address; it asks for the user and the password, and reads
//! both from its input. Programs find the disk in gvfs-fuse's folder,
//! `$XDG_RUNTIME_DIR/gvfs`, if that runs.

use std::io::{Read, Write};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::time::{Duration, Instant};

use super::{Missing, Mounted, Request, Sys};
use crate::backup::file::short;

/// How long `gio mount` may take. The proxy waits for a device up to a minute.
const LIMIT: Duration = Duration::from_secs(75);

pub struct Linux;

fn on_path(name: &str) -> Option<PathBuf> {
    let dirs = std::env::var_os("PATH")?;
    std::env::split_paths(&dirs).map(|dir| dir.join(name)).find(|file| file.is_file())
}

fn has_dav() -> bool {
    let dirs = std::env::var_os("XDG_DATA_DIRS").filter(|dirs| !dirs.is_empty());
    let dirs = dirs.unwrap_or_else(|| "/usr/local/share:/usr/share".into());
    std::env::split_paths(&dirs).any(|dir| dir.join("gvfs/mounts/dav.mount").is_file())
}

fn fuse_dir() -> Option<PathBuf> {
    Some(PathBuf::from(std::env::var_os("XDG_RUNTIME_DIR")?).join("gvfs"))
}

/// The folder of gvfs-fuse for a port, if it is there.
fn folder(port: u16) -> PathBuf {
    let found = fuse_dir().and_then(|dir| {
        let entries = std::fs::read_dir(&dir).ok()?;
        entries
            .flatten()
            .map(|e| e.path())
            .find(|p| p.file_name().and_then(|n| n.to_str()).and_then(super::gvfs_port) == Some(port))
    });
    found.unwrap_or_default()
}

/// Waits for the program, at most until `limit`, and ends it after that.
fn finish(mut child: Child, limit: Instant) -> Result<(), String> {
    loop {
        match child.try_wait() {
            Ok(Some(status)) => {
                if status.success() {
                    return Ok(());
                }
                let mut said = String::new();
                if let Some(mut err) = child.stderr.take() {
                    let _ = err.read_to_string(&mut said);
                }
                let said = short(said.trim(), 300);
                return Err(if said.is_empty() { format!("gio mount: {status}") } else { said });
            }
            Ok(None) if Instant::now() >= limit => {
                let _ = child.kill(); // ours, by its handle
                let _ = child.wait();
                return Err(format!("gio mount did not finish in {} s", LIMIT.as_secs()));
            }
            Ok(None) => std::thread::sleep(Duration::from_millis(100)),
            Err(e) => return Err(format!("gio mount: {e}")),
        }
    }
}

fn gio(args: &[&str], input: Option<&[u8]>) -> Result<(), String> {
    let gio = on_path("gio").ok_or("gio is missing")?;
    let mut child = Command::new(gio)
        .args(args)
        .stdin(if input.is_some() { Stdio::piped() } else { Stdio::null() })
        .stdout(Stdio::null())
        .stderr(Stdio::piped())
        .spawn()
        .map_err(|e| format!("gio: {e}"))?;
    if let (Some(input), Some(mut stdin)) = (input, child.stdin.take()) {
        stdin.write_all(input).map_err(|e| format!("gio: {e}"))?;
    }
    finish(child, Instant::now() + LIMIT)
}

impl Sys for Linux {
    fn missing(&self) -> Option<Missing> {
        super::linux_missing(on_path("gio").is_some(), has_dav())
    }

    fn mounted(&self) -> Result<Vec<Mounted>, String> {
        let gio = on_path("gio").ok_or("gio is missing")?;
        let out = Command::new(gio).args(["mount", "-l"]).stdin(Stdio::null()).output();
        let out = out.map_err(|e| format!("gio mount -l: {e}"))?;
        if !out.status.success() {
            return Err(short(String::from_utf8_lossy(&out.stderr).trim(), 300));
        }
        let ports = super::from_gio_list(&String::from_utf8_lossy(&out.stdout));
        Ok(ports.into_iter().map(|port| Mounted { port, path: folder(port) }).collect())
    }

    fn connect(&self, request: &Request) -> Result<Mounted, String> {
        let input = super::gio_input(&request.password);
        gio(&["mount", &super::gio_location(request.addr)], Some(input.expose().as_bytes()))?;
        Ok(Mounted { port: request.addr.port(), path: folder(request.addr.port()) })
    }

    fn disconnect(&self, disk: &Mounted) -> Result<(), String> {
        let addr = std::net::SocketAddr::from(([127, 0, 0, 1], disk.port));
        gio(&["mount", "-u", &super::gio_location(addr)], None)
    }
}
