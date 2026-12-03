//! The icon of the program on Windows, and the name that its Task Manager
//! shows. It needs the resource compiler of the Windows SDK, so a check from
//! another system is without them.

use std::path::Path;
use std::{env, fs};

const ICON: &str = "../../packaging/icon/fox_sock.png";

fn main() {
    println!("cargo::rerun-if-changed=build.rs");
    println!("cargo::rerun-if-changed={ICON}");
    if !cfg!(windows) || env::var("CARGO_CFG_WINDOWS").is_err() {
        return;
    }
    let file = Path::new(&env::var("OUT_DIR").expect("cargo sets it")).join("icon.ico");
    let png = fs::read(ICON).expect(ICON);
    fs::write(&file, ico(&png)).expect("the icon in OUT_DIR");
    let mut resource = winresource::WindowsResource::new();
    resource.set_icon(file.to_str().expect("a path in Unicode"));
    resource.set("ProductName", "TailSocks").set("FileDescription", "TailSocks");
    resource.compile().expect("the resource compiler of the Windows SDK");
}

/// An `.ico` file may hold a whole PNG. This one is 256 by 256, which is
/// written as 0 by 0. Windows makes the smaller sizes from it.
fn ico(png: &[u8]) -> Vec<u8> {
    const HEAD: u32 = 6 + 16;
    let size = u32::try_from(png.len()).expect("a small picture");
    let mut out = vec![0, 0, 1, 0, 1, 0]; // an icon, with one picture
    out.extend([0, 0, 0, 0, 1, 0, 32, 0]); // the sizes, the colours, the bits of a pixel
    out.extend(size.to_le_bytes());
    out.extend(HEAD.to_le_bytes());
    out.extend(png);
    out
}
