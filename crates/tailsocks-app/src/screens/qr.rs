//! A QR code of the link for a login, made and drawn here: nobody else sees
//! the link. It is never used for an auth key. [`show`] has those of devices.
//!
//! This is the part of ISO/IEC 18004 that a link needs: bytes, the error
//! correction level M and the versions 1 to 10, which is up to 213 bytes.

use eframe::egui::{Color32, Mesh, Rect, Sense, Shape, Ui, Vec2, pos2, vec2};

use crate::design::{Tokens, parts};
use crate::ui::Cx;

pub mod show;

/// By version: the bytes of error correction in each block, and the blocks.
const PARITY: [usize; 10] = [10, 16, 26, 18, 24, 16, 18, 22, 22, 26];
const BLOCKS: [usize; 10] = [1, 1, 1, 2, 2, 4, 4, 4, 5, 5];
/// All bytes of a symbol.
const TOTAL: [usize; 10] = [26, 44, 70, 100, 134, 172, 196, 242, 292, 346];
/// The centers of the small squares, in both directions.
const ALIGNMENT: [&[i32]; 10] =
    [&[], &[6, 18], &[6, 22], &[6, 26], &[6, 30], &[6, 34], &[6, 22, 38], &[6, 24, 42], &[6, 26, 46], &[6, 28, 50]];

/// The empty border around a code, in modules.
const BORDER: usize = 4;

struct Code {
    size: usize,
    /// Row by row, `true` is dark.
    dark: Vec<bool>,
}

/// `None` if the text is too long.
fn encode(text: &str) -> Option<Code> {
    let (version, data) = words(text.as_bytes())?;
    (0..8).map(|mask| symbol(version, &data, mask)).min_by_key(penalty)
}

/// How many bytes of data a version has.
fn room(version: usize) -> usize {
    TOTAL[version - 1] - PARITY[version - 1] * BLOCKS[version - 1]
}

fn push(bits: &mut Vec<bool>, value: usize, count: usize) {
    bits.extend((0..count).rev().map(|i| (value >> i) & 1 == 1));
}

/// The smallest version for the text, and its data without error correction.
fn words(text: &[u8]) -> Option<(usize, Vec<u8>)> {
    let length_bits = |version: usize| if version < 10 { 8 } else { 16 };
    let version = (1..=TOTAL.len()).find(|&v| 4 + length_bits(v) + 8 * text.len() <= 8 * room(v))?;
    let mut bits = Vec::new();
    push(&mut bits, 0b0100, 4); // bytes
    push(&mut bits, text.len(), length_bits(version));
    for byte in text {
        push(&mut bits, usize::from(*byte), 8);
    }
    let end = (8 * room(version) - bits.len()).min(4);
    push(&mut bits, 0, end);
    let mut data: Vec<u8> = bits
        .chunks(8)
        .map(|byte| byte.iter().enumerate().fold(0, |out, (i, bit)| out | (u8::from(*bit) << (7 - i))))
        .collect();
    let missing = room(version) - data.len();
    data.extend([0xEC, 0x11].into_iter().cycle().take(missing));
    Some((version, data))
}

/// In the field of Reed-Solomon with the polynomial 0x11D.
fn multiply(a: u8, b: u8) -> u8 {
    let mut out: u16 = 0;
    for i in (0..8).rev() {
        out = (out << 1) ^ ((out >> 7) * 0x11D);
        out ^= u16::from((b >> i) & 1) * u16::from(a);
    }
    out as u8
}

/// The error correction of one block.
fn parity(data: &[u8], count: usize) -> Vec<u8> {
    let mut divisor = vec![0; count];
    divisor[count - 1] = 1;
    let mut root = 1;
    for _ in 0..count {
        for j in 0..count {
            divisor[j] = multiply(divisor[j], root);
            if j + 1 < count {
                divisor[j] ^= divisor[j + 1];
            }
        }
        root = multiply(root, 2);
    }
    let mut rest = vec![0; count];
    for byte in data {
        let factor = byte ^ rest[0];
        rest.rotate_left(1);
        rest[count - 1] = 0;
        for (r, d) in rest.iter_mut().zip(&divisor) {
            *r ^= multiply(*d, factor);
        }
    }
    rest
}

/// Splits the data into blocks, of which the last ones may have one byte more,
/// and takes one byte of each in turn. The error correction follows.
fn interleave(version: usize, data: &[u8]) -> Vec<u8> {
    let (blocks, count) = (BLOCKS[version - 1], PARITY[version - 1]);
    let (short, longer) = (data.len() / blocks, data.len() % blocks);
    let (first, last) = data.split_at(short * (blocks - longer));
    let parts: Vec<&[u8]> = first.chunks(short).chain(last.chunks(short + 1)).collect();
    let parities: Vec<Vec<u8>> = parts.iter().map(|part| parity(part, count)).collect();
    let mut out: Vec<u8> = Vec::new();
    for i in 0..=short {
        out.extend(parts.iter().filter_map(|part| part.get(i)));
    }
    for i in 0..count {
        out.extend(parities.iter().map(|part| part[i]));
    }
    out
}

/// Adds the remainder of a division by `divisor`, which protects a value.
fn protect(value: u32, bits: u32, divisor: u32) -> u32 {
    let added = divisor.ilog2();
    let mut rest = value << added;
    for i in (0..bits).rev() {
        if (rest >> (i + added)) & 1 == 1 {
            rest ^= divisor << i;
        }
    }
    (value << added) | rest
}

fn flips(mask: u32, x: usize, y: usize) -> bool {
    let n = match mask {
        0 => (x + y) % 2,
        1 => y % 2,
        2 => x % 3,
        3 => (x + y) % 3,
        4 => (x / 3 + y / 2) % 2,
        5 => x * y % 2 + x * y % 3,
        6 => (x * y % 2 + x * y % 3) % 2,
        _ => ((x + y) % 2 + x * y % 3) % 2,
    };
    n == 0
}

fn symbol(version: usize, data: &[u8], mask: u32) -> Code {
    let size = 17 + 4 * version;
    let end = size as i32;
    let mut dark = vec![false; size * size];
    let mut fixed = vec![false; size * size];
    let mut put = |x: i32, y: i32, is_dark: bool| {
        if (0..end).contains(&x) && (0..end).contains(&y) {
            let at = y as usize * size + x as usize;
            (dark[at], fixed[at]) = (is_dark, true);
        }
    };
    for i in 0..end {
        put(6, i, i % 2 == 0);
        put(i, 6, i % 2 == 0);
    }
    // The three large squares with their light border.
    let corners = [(3, 3), (end - 4, 3), (3, end - 4)];
    for (x, y) in corners {
        for dy in -4_i32..=4 {
            for dx in -4_i32..=4 {
                put(x + dx, y + dy, !matches!(dx.abs().max(dy.abs()), 2 | 4));
            }
        }
    }
    let places = ALIGNMENT[version - 1];
    for &x in places {
        for &y in places {
            if [(6, 6), (6, end - 7), (end - 7, 6)].contains(&(x, y)) {
                continue;
            }
            for dy in -2_i32..=2 {
                for dx in -2_i32..=2 {
                    put(x + dx, y + dy, dx.abs().max(dy.abs()) != 1);
                }
            }
        }
    }
    // The level, which is 0 for M, and the mask. Both are there twice.
    let format = protect(mask, 5, 0x537) ^ 0x5412;
    for i in 0..15 {
        let bit = (format >> i) & 1 == 1;
        match i {
            0..6 => put(8, i, bit),
            6..8 => put(8, i + 1, bit),
            8 => put(7, 8, bit),
            _ => put(14 - i, 8, bit),
        }
        if i < 8 {
            put(end - 1 - i, 8, bit);
        } else {
            put(8, end - 15 + i, bit);
        }
    }
    put(8, end - 8, true);
    if version >= 7 {
        let bits = protect(version as u32, 6, 0x1F25);
        for i in 0..18 {
            let (a, b, bit) = (end - 11 + i % 3, i / 3, (bits >> i) & 1 == 1);
            put(a, b, bit);
            put(b, a, bit);
        }
    }

    // The data goes up and down in columns of two, from the right, around
    // everything that is there already. What is left at its end is 0.
    let all = interleave(version, data);
    let mut bits = all.iter().flat_map(|byte| (0..8).rev().map(move |i| (byte >> i) & 1 == 1));
    for pair in 0..(size - 1) / 2 {
        let mut right = size - 1 - 2 * pair;
        if right <= 6 {
            right -= 1; // the column with the marks
        }
        let up = (right + 1) & 2 == 0;
        for step in 0..size {
            let y = if up { size - 1 - step } else { step };
            for x in [right, right - 1] {
                if !fixed[y * size + x] {
                    dark[y * size + x] = bits.next().unwrap_or(false) != flips(mask, x, y);
                }
            }
        }
    }
    Code { size, dark }
}

/// What makes a symbol hard to read. The mask with the lowest sum is used.
fn penalty(code: &Code) -> usize {
    // The shape of the large squares, with light modules after it.
    const SQUARE: [bool; 11] = [true, false, true, true, true, false, true, false, false, false, false];
    let size = code.size;
    let rows: Vec<Vec<bool>> = code.dark.chunks(size).map(<[bool]>::to_vec).collect();
    let columns: Vec<Vec<bool>> = (0..size).map(|x| rows.iter().map(|row| row[x]).collect()).collect();
    let mut total = 0;
    for line in rows.iter().chain(&columns) {
        let runs = line.chunk_by(|a, b| a == b).map(<[bool]>::len);
        total += runs.filter(|&n| n >= 5).map(|n| n - 2).sum::<usize>();
        let squares = line.windows(11).filter(|w| **w == SQUARE || w.iter().rev().eq(&SQUARE));
        total += 40 * squares.count();
    }
    for pair in rows.windows(2) {
        let blocks = pair[0].windows(2).zip(pair[1].windows(2)).filter(|(a, b)| a == b && a[0] == a[1]);
        total += 3 * blocks.count();
    }
    let dark = code.dark.iter().filter(|dark| **dark).count();
    let modules = size * size;
    total + (20 * dark).abs_diff(10 * modules) / modules * 10
}

/// Remembers the code of the last link.
#[derive(Default)]
pub struct Qr {
    link: String,
    /// `None` is for a link that is too long.
    code: Option<Code>,
}

impl Qr {
    /// Only for a link from the snapshot, never for something that was typed.
    pub fn ui(&mut self, ui: &mut Ui, cx: &Cx, login_url: &str) {
        if self.link != login_url {
            *self = Qr { link: login_url.into(), code: encode(login_url) };
        }
        match &self.code {
            Some(code) => {
                ui.horizontal(|ui| {
                    ui.label(cx.t("setup-qr-trust"));
                    let t = Tokens::new(cx.theme);
                    parts::info(ui, &t, cx.i18n, &cx.t("setup-qr"), &cx.t("setup-qr-hint"));
                });
                draw(ui, code);
            }
            None => {
                ui.label(cx.t("setup-qr-too-long"));
            }
        }
    }
}

/// The code of a pairing for TailSocks on Android, as the layer makes it. It
/// says no more than the digits next to it, and this computer's ID and name.
pub struct Pairing(Option<Code>);

impl Pairing {
    pub fn new(text: &str) -> Pairing {
        Pairing(encode(text).filter(|_| text.starts_with("tsremote:1?")))
    }

    /// Says whether there is one. It can be too long.
    pub fn ui(&self, ui: &mut Ui) -> bool {
        self.0.as_ref().map(|code| draw(ui, code)).is_some()
    }
}

/// The code of an address of TailCat, which is a secret. Only
/// `screens/tailcat/code.rs` makes one, and only while it is seen. The address
/// itself is not kept.
pub struct Tailcat(Option<Code>);

impl Tailcat {
    pub fn new(address: &str) -> Tailcat {
        Tailcat(Some(address).filter(|text| crate::scan::tailcat::is_address(text)).and_then(encode))
    }

    /// Says whether there is one. The address can be too long.
    pub fn ui(&self, ui: &mut Ui) -> bool {
        self.0.as_ref().map(|code| draw(ui, code)).is_some()
    }
}

/// Always black on white, in any theme, or some cameras do not read it.
fn draw(ui: &mut Ui, code: &Code) {
    // Whole pixels, and one mesh, so that there are no lines in between.
    let pixels = ui.pixels_per_point();
    let module = (4.0 * pixels).round().max(1.0) / pixels;
    let width = (code.size + 2 * BORDER) as f32 * module;
    let (rect, _) = ui.allocate_exact_size(Vec2::splat(width), Sense::hover());
    let corner = pos2((rect.min.x * pixels).round() / pixels, (rect.min.y * pixels).round() / pixels);
    let mut mesh = Mesh::default();
    mesh.add_colored_rect(Rect::from_min_size(corner, Vec2::splat(width)), Color32::WHITE);
    for (y, row) in code.dark.chunks(code.size).enumerate() {
        let mut x = 0;
        for run in row.chunk_by(|a, b| a == b) {
            if run[0] {
                let from = corner + vec2((x + BORDER) as f32, (y + BORDER) as f32) * module;
                mesh.add_colored_rect(Rect::from_min_size(from, vec2(run.len() as f32, 1.0) * module), Color32::BLACK);
            }
            x += run.len();
        }
    }
    ui.painter().add(Shape::mesh(mesh));
}

/// Codes for the tests of what reads them.
#[cfg(test)]
pub mod testing {
    use super::*;

    /// The dots on each side, and row by row whether each is dark.
    pub type Dots = (usize, Vec<bool>);

    pub fn modules(text: &str) -> Dots {
        let code = encode(text).expect("it is short enough");
        (code.size, code.dark)
    }

    /// A code of version 4, or 5 if it is longer, whose capitals and digits
    /// are not written as bytes.
    pub fn capitals(text: &str) -> Dots {
        const ALL: &[u8] = b"0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:";
        let value = |byte: &u8| ALL.iter().position(|known| known == byte).expect("it is one of them");
        let mut bits = Vec::new();
        push(&mut bits, 0b0010, 4);
        push(&mut bits, text.len(), 9);
        for pair in text.as_bytes().chunks(2) {
            match pair {
                [a, b] => push(&mut bits, 45 * value(a) + value(b), 11),
                _ => push(&mut bits, value(&pair[0]), 6),
            }
        }
        push(&mut bits, 0, 4);
        let version = if bits.len() <= 8 * room(4) { 4 } else { 5 };
        bits.resize(8 * room(version), false);
        let data: Vec<u8> =
            bits.chunks(8).map(|byte| byte.iter().fold(0, |out, bit| out << 1 | u8::from(*bit))).collect();
        let code = symbol(version, &data, 3);
        (code.size, code.dark)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn rows(code: &Code) -> String {
        let row = |row: &[bool]| row.iter().map(|dark| if *dark { '#' } else { '.' }).collect::<String>();
        code.dark.chunks(code.size).map(row).collect::<Vec<_>>().join("\n")
    }

    /// The example in annex I of ISO/IEC 18004: "01234567" as digits.
    #[test]
    fn the_example_of_the_standard() {
        let data = [0x10, 0x20, 0x0C, 0x56, 0x61, 0x80, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11, 0xEC, 0x11];
        assert_eq!(parity(&data, 10), [0xA5, 0x24, 0xD4, 0xC1, 0xED, 0x36, 0xC7, 0x87, 0x2C, 0x55]);
        let want = [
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
        assert_eq!(rows(&symbol(1, &data, 2)), want.join("\n"));
    }

    /// Every version, with the mask, is the same as what Apple's generator
    /// (CIQRCodeGenerator of macOS) makes. These are the FNV-1a sums of its
    /// rows, as `rows` writes them.
    #[test]
    fn the_same_as_another_generator() {
        let text = "https://login.example.com/".to_owned() + &"the-quick-brown-fox-jumps-over-the-lazy-dog/".repeat(5);
        for (version, length, want) in [
            (1, 14, 0x2f58_a737_fed1_a6d7),
            (2, 20, 0x233c_437c_0131_6bbf),
            (3, 40, 0x82b0_b8e9_0b97_29e4),
            (4, 60, 0xf488_95a8_efb3_7c94),
            (5, 80, 0x4b98_8cc9_3411_6da3),
            (6, 100, 0x0b23_9d5f_82a9_aab9),
            (7, 110, 0xeb3b_836d_1c8d_0803),
            (8, 140, 0x7808_6415_685e_0a2b),
            (9, 170, 0xd70a_b8b3_b3ac_d5e8),
            (10, 213, 0x5e25_168e_8257_c025_u64),
        ] {
            let code = encode(&text[..length]).unwrap();
            assert_eq!(code.size, 17 + 4 * version);
            let sum = rows(&code)
                .bytes()
                .fold(0xcbf2_9ce4_8422_2325, |sum: u64, b| (sum ^ u64::from(b)).wrapping_mul(0x0100_0000_01b3));
            assert_eq!(sum, want, "version {version}");
        }
    }

    #[test]
    fn takes_the_smallest_version() {
        for (version, most) in (1..).zip([14, 26, 42, 62, 84, 106, 122, 152, 180, 213]) {
            assert_eq!(words(&vec![b'a'; most]).unwrap().0, version);
            assert_eq!(words(&vec![b'a'; most + 1]).map(|w| w.0), (version < 10).then_some(version + 1));
        }
        assert!(encode(&"a".repeat(214)).is_none());
    }
}
