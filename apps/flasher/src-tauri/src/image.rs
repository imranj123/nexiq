//! What an image file is: its board and version, read from the release file name
//! (`nexiq-os-<version>-<board>-<channel>.img.xz`, see `.github/workflows/os-image.yml`),
//! and whether it matches the `SHA256SUMS` published beside it.

use std::collections::HashMap;
use std::fs::File;
use std::io::{self, Read};
use std::path::Path;

use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

/// A board family the flasher knows. Only the Raspberry Pi boards can be written in v1.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum Board {
    Pi3,
    PiZero2W,
    Pi4,
    Pi5,
    /// NEXIQ Screen (CM5). Not writable yet: the hardware is not ready.
    NexiqScreen,
}

impl Board {
    /// The board from a build name such as `rpi4_64_os1` or `rpi5_prebuilt`.
    /// Release builds are named `rpi3_64`, `rpi4_64_os1`, `rpizero2w_64`, `rpi5`, `cm5_prebuilt`; local
    /// builds use names such as `pi3bplus`. The model number must not run into another digit (`rpi35`).
    pub fn from_build(build: &str) -> Option<Board> {
        let b = build.strip_prefix('r').unwrap_or(build);
        let model = |m: &str| {
            b.strip_prefix(m)
                .is_some_and(|rest| !rest.starts_with(|c: char| c.is_ascii_digit()))
        };
        if model("pizero2") {
            Some(Board::PiZero2W)
        } else if model("pi3") {
            Some(Board::Pi3)
        } else if model("pi4") {
            Some(Board::Pi4)
        } else if model("pi5") {
            Some(Board::Pi5)
        } else if build == "cm5" || build.starts_with("cm5_") {
            Some(Board::NexiqScreen)
        } else {
            None
        }
    }

    pub fn writable(self) -> bool {
        !matches!(self, Board::NexiqScreen)
    }
}

/// Facts read from a release image's file name.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ImageName {
    pub version: String,
    pub build: String,
    pub board: Board,
    /// 1 for builds whose name ends in `_os1`, else 0 (ADR 0026).
    pub os_major: u8,
    pub channel: String,
    pub compressed: bool,
}

/// Parses `nexiq-os-<version>-<build>-<channel>.img[.xz]`. The version may itself contain
/// hyphens (`1.0.0-rc.1`), so the build and channel are taken from the right.
pub fn parse_name(file_name: &str) -> Option<ImageName> {
    let (stem, compressed) = match file_name.strip_suffix(".img.xz") {
        Some(s) => (s, true),
        None => (file_name.strip_suffix(".img")?, false),
    };
    let rest = stem.strip_prefix("nexiq-os-")?;
    let mut parts = rest.rsplitn(3, '-');
    let channel = parts.next()?;
    let build = parts.next()?;
    let version = parts.next()?;
    if version.is_empty() || channel.is_empty() || !version.starts_with(|c: char| c.is_ascii_digit()) {
        return None;
    }
    let board = Board::from_build(build)?;
    Some(ImageName {
        version: version.to_string(),
        build: build.to_string(),
        board,
        // Release builds mark OS 1 with `_os1`; local builds put the OS number first (`nexiq-os-1-pi3bplus-…`).
        os_major: if build.ends_with("_os1") {
            1
        } else {
            version.parse().unwrap_or(0)
        },
        channel: channel.to_string(),
        compressed,
    })
}

/// Parses `sha256sum` output: `<64 hex>  <name>` or `<64 hex> *<name>`, one per line.
/// Lines that are not a checksum are ignored. Returns file name → lower-case hex digest.
pub fn parse_sums(text: &str) -> HashMap<String, String> {
    text.lines()
        .filter_map(|line| {
            let (digest, name) = line.trim_end().split_once(char::is_whitespace)?;
            let name = name.trim_start().trim_start_matches('*');
            let ok = digest.len() == 64 && digest.bytes().all(|b| b.is_ascii_hexdigit()) && !name.is_empty();
            ok.then(|| (name.to_string(), digest.to_ascii_lowercase()))
        })
        .collect()
}

/// SHA-256 of everything a reader yields, as lower-case hex.
pub fn sha256_reader(mut reader: impl Read) -> io::Result<String> {
    let mut hasher = Sha256::new();
    let mut buf = vec![0u8; 1 << 20];
    loop {
        let n = reader.read(&mut buf)?;
        if n == 0 {
            break;
        }
        hasher.update(&buf[..n]);
    }
    Ok(hex::encode(hasher.finalize()))
}

pub fn sha256_file(path: &Path) -> io::Result<String> {
    sha256_reader(File::open(path)?)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_release_names() {
        let n = parse_name("nexiq-os-1.0.0-rpi4_64_os1-stable.img.xz").unwrap();
        assert_eq!(n.version, "1.0.0");
        assert_eq!(n.build, "rpi4_64_os1");
        assert_eq!(n.board, Board::Pi4);
        assert_eq!(n.os_major, 1);
        assert_eq!(n.channel, "stable");
        assert!(n.compressed);

        let n = parse_name("nexiq-os-0.0.13-rpi3_64_prebuilt-beta.img").unwrap();
        assert_eq!((n.board, n.os_major, n.compressed), (Board::Pi3, 0, false));
    }

    #[test]
    fn keeps_hyphens_in_the_version() {
        let n = parse_name("nexiq-os-1.0.0-rc.1-rpi5_os1-beta.img.xz").unwrap();
        assert_eq!(n.version, "1.0.0-rc.1");
        assert_eq!(n.board, Board::Pi5);
    }

    #[test]
    fn tells_zero_2w_from_pi_3() {
        assert_eq!(Board::from_build("rpizero2w_64_os1"), Some(Board::PiZero2W));
        assert_eq!(Board::from_build("rpi3_64"), Some(Board::Pi3));
        assert_eq!(Board::from_build("rpi35"), None);
    }

    #[test]
    fn reads_local_build_names() {
        assert_eq!(Board::from_build("pi3bplus"), Some(Board::Pi3));
        assert_eq!(Board::from_build("pi4"), Some(Board::Pi4));
        assert_eq!(Board::from_build("pizero2w"), Some(Board::PiZero2W));
        assert_eq!(Board::from_build("pine64"), None);
        let n = parse_name("nexiq-os-1-pi3bplus-developer.20261109.9.img.xz").unwrap();
        assert_eq!(n.board, Board::Pi3);
        assert_eq!((n.version.as_str(), n.os_major), ("1", 1));
    }

    #[test]
    fn nexiq_screen_is_known_but_not_writable() {
        let n = parse_name("nexiq-os-1.0.0-cm5_prebuilt-dev.img.xz").unwrap();
        assert_eq!(n.board, Board::NexiqScreen);
        assert!(!n.board.writable());
        assert!(Board::Pi4.writable());
    }

    #[test]
    fn rejects_other_files() {
        for name in [
            "nexiq-os-1.0.0-rpi4_64-stable.raucb",
            "raspios.img.xz",
            "nexiq-os-rpi4_64-stable.img",
            "nexiq-os-1.0.0-qemu_aarch64-dev.img.xz",
            "nexiq-os--rpi4_64-stable.img",
        ] {
            assert_eq!(parse_name(name), None, "{name}");
        }
    }

    #[test]
    fn parses_sha256sum_output() {
        let a = "a".repeat(64);
        let b = "B".repeat(64);
        let text = format!("{a}  nexiq-os-1.0.0-rpi4_64_os1-stable.img.xz\n{b} *SBOM.json\nnot a line\n\n");
        let sums = parse_sums(&text);
        assert_eq!(sums.len(), 2);
        assert_eq!(sums["nexiq-os-1.0.0-rpi4_64_os1-stable.img.xz"], a);
        assert_eq!(sums["SBOM.json"], "b".repeat(64));
    }

    #[test]
    fn hashes_a_stream() {
        assert_eq!(
            sha256_reader(&b"abc"[..]).unwrap(),
            "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
        );
    }
}
