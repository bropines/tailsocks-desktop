//! Decodes a picture and finds its code. Only [`super::child`] runs this: it
//! can take long, and need much memory.
//!
//! It follows Android's `core/QrDecoder.kt` (commit `c2224f4b`): the size of
//! what is searched, transparent parts as white, light codes on dark, and a
//! second look at half the size for photos of a screen.

use std::io::Cursor;

use image::{
    DynamicImage, GenericImageView, ImageDecoder, ImageError, ImageFormat, ImageReader, Limits, Rgba, guess_format,
};
use rqrr::PreparedImage;

use super::{MAX_PIXELS, Origin, Problem};

/// Of a decoded picture. Most have up to four bytes for each pixel.
const MAX_MEMORY: u64 = 4 * MAX_PIXELS;
/// The longer side of what is searched is not longer.
const MAX_SIDE: usize = 2560;
/// With a shorter side than this, there is no second look.
const LEAST_HALF: usize = 400;
/// The smallest QR code has so many dots on each side.
const LEAST: usize = 21;

pub fn read(bytes: &[u8], origin: Origin) -> Result<String, Problem> {
    if bytes.len() > origin.most() {
        return Err(Problem::TooBig);
    }
    let gray = Gray::of(&decode(bytes, origin)?);
    let mut codes = gray.codes();
    if codes.is_empty() && gray.width.min(gray.height) >= LEAST_HALF {
        codes = gray.smaller(2).codes();
    }
    let Some(code) = codes.pop() else { return Err(Problem::NoCode) };
    if !codes.is_empty() {
        return Err(Problem::Several);
    }
    String::from_utf8(code).map_err(|_| Problem::NotText)
}

fn limits() -> Limits {
    let mut limits = Limits::default();
    limits.max_alloc = Some(MAX_MEMORY);
    limits
}

fn problem(e: ImageError) -> Problem {
    if matches!(e, ImageError::Limits(_)) { Problem::TooManyPixels } else { Problem::Broken }
}

fn decode(bytes: &[u8], origin: Origin) -> Result<DynamicImage, Problem> {
    let clipboard = origin == Origin::Clipboard;
    #[cfg(any(windows, test))]
    if clipboard && is_dib(bytes) {
        use image::codecs::bmp::BmpDecoder;
        return decode_limited(BmpDecoder::new_without_file_header(Cursor::new(bytes)).map_err(problem)?);
    }
    let format = match guess_format(bytes) {
        Ok(format @ (ImageFormat::Png | ImageFormat::Jpeg)) => format,
        Ok(ImageFormat::Tiff) if clipboard && cfg!(target_os = "macos") => ImageFormat::Tiff,
        _ => return Err(Problem::WrongType),
    };
    let mut reader = ImageReader::with_format(Cursor::new(bytes), format);
    reader.limits(limits());
    decode_limited(reader.into_decoder().map_err(problem)?)
}

/// What the clipboard of Windows calls a DIB: a BMP without the header of its
/// file, which begins with the size of the next one.
#[cfg(any(windows, test))]
fn is_dib(bytes: &[u8]) -> bool {
    const SIZES: [u8; 3] = [40, 108, 124];
    matches!(bytes, [size, 0, 0, 0, ..] if SIZES.contains(size))
}

/// Until here only the headers were read.
fn decode_limited(mut decoder: impl ImageDecoder) -> Result<DynamicImage, Problem> {
    let (width, height) = decoder.dimensions();
    if u64::from(width) * u64::from(height) > MAX_PIXELS || decoder.total_bytes() > MAX_MEMORY {
        return Err(Problem::TooManyPixels);
    }
    decoder.set_limits(limits()).map_err(problem)?;
    DynamicImage::from_decoder(decoder).map_err(problem)
}

/// As it looks on white. Otherwise a code on nothing, whose transparent dots
/// are often black, would be one dark square.
fn lightness(Rgba([r, g, b, a]): Rgba<u8>) -> u8 {
    let light = (u32::from(r) * 77 + u32::from(g) * 150 + u32::from(b) * 29) >> 8;
    let alpha = u32::from(a);
    ((light * alpha + 255 * (255 - alpha)) / 255) as u8
}

struct Gray {
    width: usize,
    height: usize,
    /// Row by row, 0 is black.
    light: Vec<u8>,
}

impl Gray {
    fn of(image: &DynamicImage) -> Gray {
        let (width, height) = (image.width() as usize, image.height() as usize);
        let step = width.max(height).div_ceil(MAX_SIDE);
        Gray::new((width, height), step, |x, y| lightness(image.get_pixel(x as u32, y as u32)))
    }

    /// Each of its pixels is the average of `step` by `step` others, or of
    /// what there is of them.
    fn new((width, height): (usize, usize), step: usize, light: impl Fn(usize, usize) -> u8) -> Gray {
        let step = step.max(1);
        let (new_width, new_height) = ((width / step).max(1), (height / step).max(1));
        let mut out = Vec::with_capacity(new_width * new_height);
        for top in (0..new_height).map(|y| y * step) {
            for left in (0..new_width).map(|x| x * step) {
                let (right, bottom) = ((left + step).min(width), (top + step).min(height));
                let (mut sum, mut count) = (0, 0);
                for y in top..bottom {
                    for x in left..right {
                        sum += usize::from(light(x, y));
                        count += 1;
                    }
                }
                out.push((sum / count.max(1)) as u8);
            }
        }
        Gray { width: new_width, height: new_height, light: out }
    }

    fn smaller(&self, step: usize) -> Gray {
        Gray::new((self.width, self.height), step, |x, y| self.light[y * self.width + x])
    }

    /// Dark codes on light, or else light ones on dark. Each is there once.
    fn codes(&self) -> Vec<Vec<u8>> {
        if self.width.min(self.height) < LEAST {
            return Vec::new();
        }
        let dark = self.search(|light| light);
        if dark.is_empty() { self.search(|light| 255 - light) } else { dark }
    }

    fn search(&self, look: impl Fn(u8) -> u8) -> Vec<Vec<u8>> {
        let light = |x: usize, y: usize| look(self.light[y * self.width + x]);
        let mut image = PreparedImage::prepare_from_greyscale(self.width, self.height, light);
        let mut found = Vec::new();
        for grid in image.detect_grids() {
            let mut code = Vec::new();
            if grid.decode_to(&mut code).is_ok() && !found.contains(&code) {
                found.push(code);
            }
        }
        found
    }
}

#[cfg(test)]
mod tests {
    use image::codecs::bmp::BmpEncoder;
    use image::{ExtendedColorType, GrayImage, ImageEncoder, Luma, RgbaImage};

    use super::*;
    use crate::screens::qr::testing::{Dots, capitals, modules};

    const TEXT: &str = "https://headscale.example:8443";

    /// Four pixels for each dot of the code, and around it as much as around
    /// any code.
    fn draw((size, dark): Dots, dark_color: [u8; 4], light_color: [u8; 4]) -> RgbaImage {
        let side = ((size + 8) * 4) as u32;
        RgbaImage::from_fn(side, side, |x, y| {
            let (x, y) = ((x / 4) as usize, (y / 4) as usize);
            let inside = (4..size + 4).contains(&x) && (4..size + 4).contains(&y);
            Rgba(if inside && dark[(y - 4) * size + x - 4] { dark_color } else { light_color })
        })
    }

    const BLACK: [u8; 4] = [0, 0, 0, 255];
    const WHITE: [u8; 4] = [255, 255, 255, 255];

    fn code(text: &str) -> RgbaImage {
        draw(modules(text), BLACK, WHITE)
    }

    fn save(image: impl Into<DynamicImage>, format: ImageFormat) -> Vec<u8> {
        let mut out = Cursor::new(Vec::new());
        image.into().write_to(&mut out, format).unwrap();
        out.into_inner()
    }

    fn png(image: RgbaImage) -> Vec<u8> {
        save(image, ImageFormat::Png)
    }

    fn file(bytes: &[u8]) -> Result<String, Problem> {
        read(bytes, Origin::File)
    }

    #[test]
    fn reads_what_this_app_draws() {
        for text in ["a", TEXT, "ключ и 電視 📺", &"x".repeat(213)] {
            assert_eq!(file(&png(code(text))).as_deref(), Ok(text));
        }
        let rgb = DynamicImage::from(code(TEXT)).into_rgb8();
        assert_eq!(file(&save(rgb, ImageFormat::Jpeg)).as_deref(), Ok(TEXT));
    }

    /// A TV draws its codes with capitals and digits, which are written in
    /// another way. They have up to 101 characters.
    #[test]
    fn reads_a_code_of_capitals() {
        let text = format!("TSP2:{}", "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ".repeat(3));
        for length in [83, 89, 95, 101] {
            let image = draw(capitals(&text[..length]), BLACK, WHITE);
            assert_eq!(file(&png(image)).as_deref(), Ok(&text[..length]));
        }
    }

    #[test]
    fn reads_other_colours_and_what_is_transparent() {
        let light_on_dark = draw(modules(TEXT), [230, 230, 250, 255], [20, 25, 40, 255]);
        assert_eq!(file(&png(light_on_dark)).as_deref(), Ok(TEXT));
        let on_nothing = draw(modules(TEXT), BLACK, [0, 0, 0, 0]);
        assert_eq!(file(&png(on_nothing)).as_deref(), Ok(TEXT));
    }

    /// The other way around, and turned: photos are like that.
    #[test]
    fn reads_a_code_from_any_side() {
        let image = DynamicImage::from(code(TEXT));
        for turned in [image.rotate90(), image.rotate180(), image.fliph()] {
            assert_eq!(file(&save(turned, ImageFormat::Png)).as_deref(), Ok(TEXT));
        }
    }

    /// It is made smaller first. The code is in one of its corners.
    #[test]
    fn reads_a_large_picture() {
        let mut screen = GrayImage::from_pixel(5000, 3000, Luma([255]));
        let code = DynamicImage::from(code(TEXT)).resize_exact(800, 800, image::imageops::Nearest);
        image::imageops::overlay(&mut screen, &code.into_luma8(), 4100, 2100);
        assert_eq!(file(&save(screen, ImageFormat::Png)).as_deref(), Ok(TEXT));
    }

    #[test]
    fn says_that_it_is_not_clear_which_code_is_meant() {
        let two = |left: RgbaImage, right: RgbaImage| {
            let (width, height) = (left.width() + right.width(), left.height().max(right.height()));
            let mut both = RgbaImage::from_pixel(width, height, Rgba(WHITE));
            image::imageops::overlay(&mut both, &left, 0, 0);
            image::imageops::overlay(&mut both, &right, left.width().into(), 0);
            png(both)
        };
        assert_eq!(file(&two(code(TEXT), code("other"))), Err(Problem::Several));
        assert_eq!(file(&two(code(TEXT), code(TEXT))).as_deref(), Ok(TEXT), "it is the same one twice");
    }

    #[test]
    fn a_picture_without_a_code_has_none() {
        for (width, height) in [(1, 1), (20, 4000), (4000, 20), (500, 500)] {
            let empty = GrayImage::from_fn(width, height, |x, y| Luma([((x * 7 + y * 13) % 256) as u8]));
            assert_eq!(file(&save(empty, ImageFormat::Png)), Err(Problem::NoCode), "{width}x{height}");
        }
    }

    /// A PNG whose header has these sides. It has the pixels of a small one.
    fn header(width: u32, height: u32) -> Vec<u8> {
        let mut out = save(GrayImage::new(1, 1), ImageFormat::Png);
        out[16..20].copy_from_slice(&width.to_be_bytes());
        out[20..24].copy_from_slice(&height.to_be_bytes());
        let sum = crc(&out[12..29]);
        out[29..33].copy_from_slice(&sum.to_be_bytes());
        out
    }

    fn crc(bytes: &[u8]) -> u32 {
        let step = |sum: u32, _| if sum & 1 == 1 { 0xEDB8_8320 ^ (sum >> 1) } else { sum >> 1 };
        !bytes.iter().fold(!0, |sum, byte| (0..8).fold(sum ^ u32::from(*byte), step))
    }

    #[test]
    fn huge_pictures_are_not_decoded() {
        // It says so before it finds out that there are no pixels.
        assert_eq!(file(&header(10_000, 5_001)), Err(Problem::TooManyPixels));
        assert_eq!(file(&header(10_000, 5_000)), Err(Problem::Broken), "CONTROL: so many may be decoded");
        for (width, height) in [(u32::MAX >> 1, 1000), (1 << 20, 1 << 20)] {
            assert_eq!(file(&header(width, height)), Err(Problem::TooManyPixels), "{width}x{height}");
        }
        // JPEG has its sides after the mark FFC0.
        let mut jpeg = save(GrayImage::new(8, 8), ImageFormat::Jpeg);
        let at = jpeg.windows(2).position(|mark| mark == [0xFF, 0xC0]).unwrap() + 5;
        jpeg[at..at + 4].fill(0xFF);
        assert_eq!(file(&jpeg), Err(Problem::TooManyPixels));
        assert_eq!(file(&vec![0; Origin::File.most() + 1]), Err(Problem::TooBig));
    }

    #[test]
    fn other_types_are_refused() {
        let mut bmp = Vec::new();
        let picture = DynamicImage::from(code(TEXT)).into_rgb8();
        let (width, height) = picture.dimensions();
        BmpEncoder::new(&mut bmp).write_image(&picture, width, height, ExtendedColorType::Rgb8).unwrap();
        let svg = b"<svg xmlns='http://www.w3.org/2000/svg'/>";
        let tiff = b"II*\0\x08\0\0\0";
        for bytes in [&b""[..], b"\x89PN", b"GIF89a\x01\0\x01\0", tiff, svg, b"%PDF-1.7", &bmp, &bmp[14..]] {
            assert_eq!(file(bytes), Err(Problem::WrongType), "{:?}", &bytes[..bytes.len().min(8)]);
        }
        // Only the clipboard has a BMP, without the header of its file.
        assert_eq!(read(&bmp[14..], Origin::Clipboard).as_deref(), Ok(TEXT));
        assert_eq!(read(&bmp, Origin::Clipboard), Err(Problem::WrongType));
        let mut huge = bmp[14..].to_vec();
        huge[4..8].copy_from_slice(&60_000_i32.to_le_bytes());
        huge[8..12].copy_from_slice(&60_000_i32.to_le_bytes());
        assert_eq!(read(&huge, Origin::Clipboard), Err(Problem::TooManyPixels));
        assert!(read(&bmp[14..200], Origin::Clipboard).is_err());
    }

    /// Cut off or changed anywhere, it is an error or another answer, and no
    /// panic. A panic would only end the process, but there should be none.
    #[test]
    fn broken_pictures_do_no_harm() {
        let small = DynamicImage::from(code("a"));
        let jpeg = save(small.to_rgb8(), ImageFormat::Jpeg);
        for whole in [save(small, ImageFormat::Png), jpeg] {
            for part in 0..40 {
                let cut = &whole[..whole.len() * part / 40];
                let _ = file(cut);
                let mut changed = whole.clone();
                let at = 8 + (changed.len() - 8) * part / 40;
                changed[at] ^= 0x55;
                let _ = file(&changed);
            }
        }
        assert_eq!(file(&save(GrayImage::new(50, 50), ImageFormat::Png)[..60]), Err(Problem::Broken));
    }

    #[test]
    fn lightness_is_that_on_white() {
        for (color, light) in [(BLACK, 0), (WHITE, 255), ([0; 4], 255), ([0, 0, 0, 128], 127), ([255, 0, 0, 255], 76)] {
            assert_eq!(lightness(Rgba(color)), light, "{color:?}");
        }
    }
}
