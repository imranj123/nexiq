//! Writes an image to a disk and proves it: the stream is hashed while it is written, then the same
//! length is read back from the disk and hashed again. Both must equal the image's known digest.
//!
//! The target is any `Read + Write + Seek`, so tests use a temporary file where the app uses a disk.

use std::io::{self, Read, Seek, SeekFrom, Write};
use std::sync::atomic::{AtomicBool, Ordering};

use serde::Serialize;
use sha2::{Digest, Sha256};

/// Disks take whole sectors; a short final chunk is padded with zeros.
const SECTOR: usize = 512;
const CHUNK: usize = 4 << 20;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "kebab-case")]
pub enum Phase {
    Writing,
    Verifying,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Progress {
    pub phase: Phase,
    pub done: u64,
    pub total: u64,
}

/// What the image is expected to be once decompressed. Measured when it was added to the library.
#[derive(Debug, Clone)]
pub struct Expected {
    pub len: u64,
    pub sha256: String,
}

#[derive(Debug, thiserror::Error)]
pub enum WriteError {
    #[error("the image ({image} bytes) is larger than the card ({target} bytes)")]
    TooBig { image: u64, target: u64 },
    #[error("cancelled")]
    Cancelled,
    #[error("the image ended after {got} bytes, but {want} were expected")]
    ShortImage { got: u64, want: u64 },
    #[error("the image's contents are not what the library recorded")]
    SourceChanged,
    #[error("what was read back from the card does not match the image")]
    VerifyFailed,
    #[error("{0}")]
    Io(#[from] io::Error),
}

/// Writes `source` (already decompressed) to `target`, then reads it back and compares.
/// `target_len` is the card's size in bytes. Progress is reported after every chunk.
pub fn write_and_verify<S: Read, T: Read + Write + Seek>(
    mut source: S,
    expected: &Expected,
    target: &mut T,
    target_len: u64,
    cancel: &AtomicBool,
    mut on_progress: impl FnMut(Progress),
) -> Result<(), WriteError> {
    if expected.len > target_len {
        return Err(WriteError::TooBig {
            image: expected.len,
            target: target_len,
        });
    }
    target.seek(SeekFrom::Start(0))?;

    let mut buf = vec![0u8; CHUNK];
    let mut written = 0u64;
    let mut hasher = Sha256::new();
    while written < expected.len {
        if cancel.load(Ordering::Relaxed) {
            return Err(WriteError::Cancelled);
        }
        let want = CHUNK.min((expected.len - written) as usize);
        let n = read_full(&mut source, &mut buf[..want])?;
        if n == 0 {
            return Err(WriteError::ShortImage {
                got: written,
                want: expected.len,
            });
        }
        hasher.update(&buf[..n]);
        let padded = n.div_ceil(SECTOR) * SECTOR;
        buf[n..padded].fill(0);
        target.write_all(&buf[..padded])?;
        written += n as u64;
        on_progress(Progress {
            phase: Phase::Writing,
            done: written,
            total: expected.len,
        });
    }
    target.flush()?;
    if hex::encode(hasher.finalize()) != expected.sha256 {
        return Err(WriteError::SourceChanged);
    }

    target.seek(SeekFrom::Start(0))?;
    let mut read = 0u64;
    let mut hasher = Sha256::new();
    while read < expected.len {
        if cancel.load(Ordering::Relaxed) {
            return Err(WriteError::Cancelled);
        }
        let want = CHUNK.min((expected.len - read) as usize);
        let padded = want.div_ceil(SECTOR) * SECTOR;
        let n = read_full(target, &mut buf[..padded])?;
        if n < want {
            return Err(WriteError::VerifyFailed);
        }
        hasher.update(&buf[..want]);
        read += want as u64;
        on_progress(Progress {
            phase: Phase::Verifying,
            done: read,
            total: expected.len,
        });
    }
    if hex::encode(hasher.finalize()) != expected.sha256 {
        return Err(WriteError::VerifyFailed);
    }
    Ok(())
}

/// Reads until `buf` is full or the stream ends; returns how much was read.
fn read_full(r: &mut impl Read, buf: &mut [u8]) -> io::Result<usize> {
    let mut filled = 0;
    while filled < buf.len() {
        match r.read(&mut buf[filled..]) {
            Ok(0) => break,
            Ok(n) => filled += n,
            Err(e) if e.kind() == io::ErrorKind::Interrupted => {}
            Err(e) => return Err(e),
        }
    }
    Ok(filled)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::image::sha256_reader;
    use std::io::Cursor;

    fn image(len: usize) -> (Vec<u8>, Expected) {
        let data: Vec<u8> = (0..len).map(|i| (i * 31 % 251) as u8).collect();
        let sha256 = sha256_reader(&data[..]).unwrap();
        (
            data,
            Expected {
                len: len as u64,
                sha256,
            },
        )
    }

    fn no_cancel() -> AtomicBool {
        AtomicBool::new(false)
    }

    #[test]
    fn writes_and_verifies() {
        let (data, expected) = image(CHUNK * 2 + 4096);
        let mut card = tempfile::tempfile().unwrap();
        let mut events = Vec::new();
        write_and_verify(&data[..], &expected, &mut card, 64 << 20, &no_cancel(), |p| {
            events.push(p)
        })
        .unwrap();

        card.seek(SeekFrom::Start(0)).unwrap();
        let mut back = vec![0u8; data.len()];
        card.read_exact(&mut back).unwrap();
        assert_eq!(back, data);
        assert_eq!(events.first().unwrap().phase, Phase::Writing);
        assert_eq!(
            *events.last().unwrap(),
            Progress {
                phase: Phase::Verifying,
                done: expected.len,
                total: expected.len
            }
        );
    }

    #[test]
    fn pads_a_short_last_sector() {
        let (data, expected) = image(1000);
        let mut card = Cursor::new(Vec::new());
        write_and_verify(&data[..], &expected, &mut card, 1 << 20, &no_cancel(), |_| {}).unwrap();
        let card = card.into_inner();
        assert_eq!(card.len(), 1024);
        assert_eq!(&card[..1000], &data[..]);
        assert!(card[1000..].iter().all(|&b| b == 0));
    }

    #[test]
    fn refuses_an_image_larger_than_the_card() {
        let (data, expected) = image(4096);
        let mut card = Cursor::new(Vec::new());
        let err = write_and_verify(&data[..], &expected, &mut card, 2048, &no_cancel(), |_| {}).unwrap_err();
        assert!(matches!(
            err,
            WriteError::TooBig {
                image: 4096,
                target: 2048
            }
        ));
        assert!(card.into_inner().is_empty(), "nothing may be written");
    }

    #[test]
    fn stops_when_cancelled() {
        let (data, expected) = image(CHUNK * 3);
        let cancel = AtomicBool::new(false);
        let mut card = Cursor::new(Vec::new());
        let err = write_and_verify(&data[..], &expected, &mut card, 64 << 20, &cancel, |p| {
            if p.done >= CHUNK as u64 {
                cancel.store(true, Ordering::Relaxed);
            }
        })
        .unwrap_err();
        assert!(matches!(err, WriteError::Cancelled));
        assert_eq!(card.into_inner().len(), CHUNK);
    }

    #[test]
    fn notices_a_source_that_changed() {
        let (mut data, expected) = image(8192);
        data[100] ^= 1;
        let mut card = Cursor::new(Vec::new());
        let err = write_and_verify(&data[..], &expected, &mut card, 1 << 20, &no_cancel(), |_| {}).unwrap_err();
        assert!(matches!(err, WriteError::SourceChanged));
    }

    #[test]
    fn notices_a_truncated_source() {
        let (data, expected) = image(8192);
        let mut card = Cursor::new(Vec::new());
        let err = write_and_verify(&data[..4096], &expected, &mut card, 1 << 20, &no_cancel(), |_| {}).unwrap_err();
        assert!(matches!(err, WriteError::ShortImage { got: 4096, want: 8192 }));
    }

    /// A card that silently changes one byte of what it stores.
    struct FlakyCard(Cursor<Vec<u8>>);
    impl Read for FlakyCard {
        fn read(&mut self, buf: &mut [u8]) -> io::Result<usize> {
            let n = self.0.read(buf)?;
            if n > 10 {
                buf[10] ^= 0xff;
            }
            Ok(n)
        }
    }
    impl Write for FlakyCard {
        fn write(&mut self, buf: &[u8]) -> io::Result<usize> {
            self.0.write(buf)
        }
        fn flush(&mut self) -> io::Result<()> {
            Ok(())
        }
    }
    impl Seek for FlakyCard {
        fn seek(&mut self, pos: SeekFrom) -> io::Result<u64> {
            self.0.seek(pos)
        }
    }

    #[test]
    fn fails_when_the_card_reads_back_differently() {
        let (data, expected) = image(8192);
        let mut card = FlakyCard(Cursor::new(Vec::new()));
        let err = write_and_verify(&data[..], &expected, &mut card, 1 << 20, &no_cancel(), |_| {}).unwrap_err();
        assert!(matches!(err, WriteError::VerifyFailed));
    }
}
