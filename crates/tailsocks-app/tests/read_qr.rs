//! The real process that reads a picture, see `src/scan/child.rs`. It opens no
//! window and needs no data folder.

use std::io::{Cursor, Write};
use std::process::{Command, Output, Stdio};
use std::time::{Duration, Instant};

use image::{GrayImage, ImageFormat, Luma};

/// Gives it the picture, and returns what it says until it ends.
fn run(origin: &str, limit: u64, picture: Vec<u8>) -> Output {
    let mut command = Command::new(env!("CARGO_BIN_EXE_tailsocks-desktop"));
    command.args(["--read-qr", origin, &limit.to_string()]);
    let mut child =
        command.stdin(Stdio::piped()).stdout(Stdio::piped()).stderr(Stdio::piped()).spawn().expect("it starts");
    let mut input = child.stdin.take().expect("a pipe");
    let writer = std::thread::spawn(move || input.write_all(&picture));
    let out = child.wait_with_output().expect("it ends");
    let _ = writer.join(); // it may have ended before it had read all
    out
}

fn says(out: &Output) -> &str {
    str::from_utf8(&out.stdout).expect("text").trim_end()
}

fn png(image: &GrayImage) -> Vec<u8> {
    let mut out = Cursor::new(Vec::new());
    image.write_to(&mut out, ImageFormat::Png).expect("it is saved");
    out.into_inner()
}

const LONG: u64 = 60_000;

/// The example in annex I of ISO/IEC 18004.
const CODE: [&str; 21] = [
    "#######..#.##.#######",
    "#.....#..####.#.....#",
    "#.###.#.#.....#.###.#",
    "#.###.#.##....#.###.#",
    "#.###.#.#.###.#.###.#",
    "#.....#.#...#.#.....#",
    "#######.#.#.#.#######",
    "........#..##........",
    "#.#####..#..#.#####..",
    "...#.#.##.#.#..#.##..",
    "..#...##.#.#.#..#####",
    "....#....#.....####..",
    "...######..#.#..#....",
    "........#.#####..##..",
    "#######..##.#.##.....",
    "#.....#.#.#####...#.#",
    "#.###.#.#...#..#.##..",
    "#.###.#.##..#..#.....",
    "#.###.#.#.##.#..#.#..",
    "#.....#........##.##.",
    "#######.####.#..#.#..",
];

#[test]
fn reads_a_code_and_says_only_that() {
    let dark = |x: u32, y: u32| CODE[y as usize].as_bytes()[x as usize] == b'#';
    let code = GrayImage::from_fn(29 * 5, 29 * 5, |x, y| {
        let (x, y) = ((x / 5).wrapping_sub(4), (y / 5).wrapping_sub(4));
        Luma([if x < 21 && y < 21 && dark(x, y) { 0 } else { 255 }])
    });
    let out = run("file", LONG, png(&code));
    assert_eq!((says(&out), out.stderr.len()), (r#"{"Ok":"01234567"}"#, 0));
    assert!(out.status.success());
}

#[test]
fn says_what_is_wrong() {
    for (picture, problem) in [
        (vec![], "WrongType"),
        (vec![0; (32 << 20) + 1], "TooBig"),
        (png(&GrayImage::new(50, 50))[..60].to_vec(), "Broken"),
        (png(&GrayImage::from_pixel(50, 50, Luma([255]))), "NoCode"),
    ] {
        let out = run("file", LONG, picture);
        assert_eq!(says(&out), format!(r#"{{"Err":"{problem}"}}"#));
    }
    assert!(!run("other", LONG, vec![]).status.success());
}

/// The search looks at all pairs of the squares that every code has three of,
/// and copies the picture for each. With hundreds of them it takes many
/// minutes. The process must end all the same, with nobody to end it.
#[test]
fn a_picture_that_takes_almost_forever_ends_in_time() {
    const SIDE: u32 = 2400;
    let squares = GrayImage::from_fn(SIDE, SIDE, |x, y| {
        let far = |at: u32| (at % 48 / 4).abs_diff(5);
        let ring = far(x).max(far(y));
        Luma([if ring <= 1 || ring == 3 { 0 } else { 255 }])
    });
    let began = Instant::now();
    let out = run("file", 3000, png(&squares));
    let took = began.elapsed();
    assert_eq!(says(&out), r#"{"Err":"Slow"}"#, "after {took:?}");
    assert!((Duration::from_secs(3)..Duration::from_secs(20)).contains(&took), "{took:?}");
}
