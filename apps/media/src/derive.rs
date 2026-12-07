use std::fs;
use std::io::Cursor;
use std::path::{Path, PathBuf};

use image::imageops::FilterType;
use image::{DynamicImage, ImageEncoder, ImageReader};
use sha2::{Digest, Sha256};

pub const FORMAT: &str = "webp";

#[derive(Debug)]
pub enum DeriveError {
    TooLarge { pixels: u64, budget: u64 },
    Read(String),
    Decode(String),
    Encode(String),
    Write(String),
}

impl std::fmt::Display for DeriveError {
    fn fmt(&self, formatter: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            DeriveError::TooLarge { pixels, budget } => {
                write!(formatter, "source has {pixels} pixels, budget is {budget}")
            }
            DeriveError::Read(detail) => write!(formatter, "read source: {detail}"),
            DeriveError::Decode(detail) => write!(formatter, "decode source: {detail}"),
            DeriveError::Encode(detail) => write!(formatter, "encode derivative: {detail}"),
            DeriveError::Write(detail) => write!(formatter, "write derivative: {detail}"),
        }
    }
}

impl std::error::Error for DeriveError {}

/// One produced derivative, described well enough to be verified from the
/// outside: dimensions, byte size and digest.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Derivative {
    pub width: u32,
    pub height: u32,
    pub byte_size: u64,
    pub sha256: String,
    pub relative_path: String,
}

/// Target size for a requested width, preserving the aspect ratio and never
/// upscaling: a 200px source asked for 320px stays 200px.
pub fn target_size(source_width: u32, source_height: u32, requested_width: u32) -> (u32, u32) {
    if source_width == 0 || source_height == 0 {
        return (0, 0);
    }
    let width = requested_width.min(source_width).max(1);
    if width == source_width {
        return (source_width, source_height);
    }
    let height = ((u64::from(source_height) * u64::from(width)) as f64 / f64::from(source_width))
        .round() as u32;
    (width, height.max(1))
}

/// Decodes one source image, enforcing the pixel budget before any allocation.
pub fn decode(source: &Path, max_pixels: u64) -> Result<DynamicImage, DeriveError> {
    let bytes = fs::read(source).map_err(|error| DeriveError::Read(error.to_string()))?;
    // Les dimensions sont lues sur un premier lecteur, afin de refuser une
    // source hors budget avant d'allouer le moindre pixel. Les deux lecteurs
    // partagent la même tranche d'octets : aucune copie.
    let probe = ImageReader::new(Cursor::new(bytes.as_slice()))
        .with_guessed_format()
        .map_err(|error| DeriveError::Decode(error.to_string()))?;
    let (width, height) = probe
        .into_dimensions()
        .map_err(|error| DeriveError::Decode(error.to_string()))?;
    let pixels = u64::from(width) * u64::from(height);
    if pixels > max_pixels {
        return Err(DeriveError::TooLarge {
            pixels,
            budget: max_pixels,
        });
    }
    ImageReader::new(Cursor::new(bytes.as_slice()))
        .with_guessed_format()
        .map_err(|error| DeriveError::Decode(error.to_string()))?
        .decode()
        .map_err(|error| DeriveError::Decode(error.to_string()))
}

/// Encodes one resized variant as lossless WebP and writes it atomically.
///
/// The bytes land in a sibling temporary file first, then get renamed, so a
/// reader never observes a half-written derivative and a crash leaves no
/// truncated file behind.
pub fn write_variant(
    image: &DynamicImage,
    destination_root: &Path,
    relative_path: &str,
    requested_width: u32,
) -> Result<Derivative, DeriveError> {
    let (width, height) = target_size(image.width(), image.height(), requested_width);
    let resized = if width == image.width() && height == image.height() {
        image.clone()
    } else {
        image.resize_exact(width, height, FilterType::Lanczos3)
    };
    let rgba = resized.to_rgba8();
    let mut encoded: Vec<u8> = Vec::new();
    image::codecs::webp::WebPEncoder::new_lossless(&mut encoded)
        .write_image(
            rgba.as_raw(),
            width,
            height,
            image::ExtendedColorType::Rgba8,
        )
        .map_err(|error| DeriveError::Encode(error.to_string()))?;

    let destination = resolved_destination(destination_root, relative_path);
    if let Some(parent) = destination.parent() {
        fs::create_dir_all(parent).map_err(|error| DeriveError::Write(error.to_string()))?;
    }
    let temporary = destination.with_extension(format!("{FORMAT}.tmp-{}", std::process::id()));
    fs::write(&temporary, &encoded).map_err(|error| DeriveError::Write(error.to_string()))?;
    fs::rename(&temporary, &destination).map_err(|error| {
        let _ = fs::remove_file(&temporary);
        DeriveError::Write(error.to_string())
    })?;

    let mut hasher = Sha256::new();
    hasher.update(&encoded);
    Ok(Derivative {
        width,
        height,
        byte_size: encoded.len() as u64,
        sha256: hex::encode(hasher.finalize()),
        relative_path: relative_path.to_string(),
    })
}

fn resolved_destination(root: &Path, relative_path: &str) -> PathBuf {
    let mut destination = root.to_path_buf();
    for part in relative_path.split('/').filter(|part| !part.is_empty()) {
        destination.push(part);
    }
    destination
}

#[cfg(test)]
mod tests {
    use super::*;
    use image::{Rgba, RgbaImage};

    #[test]
    fn never_upscales() {
        assert_eq!(target_size(200, 100, 320), (200, 100));
        assert_eq!(target_size(200, 100, 200), (200, 100));
    }

    #[test]
    fn preserves_the_aspect_ratio() {
        assert_eq!(target_size(1000, 500, 320), (320, 160));
        assert_eq!(target_size(800, 600, 400), (400, 300));
        assert_eq!(target_size(1000, 333, 100), (100, 33));
    }

    #[test]
    fn keeps_at_least_one_pixel() {
        assert_eq!(target_size(1000, 1, 10), (10, 1));
        assert_eq!(target_size(1000, 500, 0), (1, 1));
    }

    #[test]
    fn rejects_degenerate_sources() {
        assert_eq!(target_size(0, 100, 320), (0, 0));
        assert_eq!(target_size(100, 0, 320), (0, 0));
    }

    #[test]
    fn writes_a_deterministic_derivative() {
        let directory = std::env::temp_dir().join(format!("lms-media-test-{}", std::process::id()));
        let _ = fs::remove_dir_all(&directory);
        let mut source = RgbaImage::new(40, 20);
        for (x, y, pixel) in source.enumerate_pixels_mut() {
            *pixel = Rgba([(x * 6) as u8, (y * 12) as u8, 128, 255]);
        }
        let image = DynamicImage::ImageRgba8(source);

        let first = write_variant(&image, &directory, "kind/id/20.webp", 20).unwrap();
        assert_eq!((first.width, first.height), (20, 10));
        assert!(first.byte_size > 0);
        assert_eq!(first.sha256.len(), 64);
        assert!(directory.join("kind/id/20.webp").is_file());

        let second = write_variant(&image, &directory, "kind/id/20.webp", 20).unwrap();
        assert_eq!(
            first, second,
            "the same source and width must give the same bytes"
        );

        let leftovers = fs::read_dir(directory.join("kind/id"))
            .unwrap()
            .filter_map(Result::ok)
            .filter(|entry| entry.file_name().to_string_lossy().contains("tmp-"))
            .count();
        assert_eq!(leftovers, 0, "no temporary file may survive");

        let _ = fs::remove_dir_all(&directory);
    }

    #[test]
    fn refuses_an_oversized_source() {
        let directory =
            std::env::temp_dir().join(format!("lms-media-budget-{}", std::process::id()));
        let _ = fs::remove_dir_all(&directory);
        fs::create_dir_all(&directory).unwrap();
        let path = directory.join("source.png");
        let image = DynamicImage::ImageRgba8(RgbaImage::new(64, 64));
        image.save(&path).unwrap();

        let error = decode(&path, 100).expect_err("the budget must be enforced");
        match error {
            DeriveError::TooLarge { pixels, budget } => {
                assert_eq!(pixels, 64 * 64);
                assert_eq!(budget, 100);
            }
            other => panic!("unexpected error: {other}"),
        }
        assert!(decode(&path, 64 * 64).is_ok());

        let _ = fs::remove_dir_all(&directory);
    }
}
