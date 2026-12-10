//! Saved software: images copied into the app's data folder, each with a record of what it is and
//! what it must decompress to. Recording the decompressed length and digest at import lets a write
//! show real progress and be verified without reading the image twice.

use std::fs::{self, File};
use std::io::{self, BufReader, Read};
use std::path::{Path, PathBuf};
use std::time::{SystemTime, UNIX_EPOCH};

use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};

use crate::image::{self, ImageName};

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum Checksum {
    /// The file matched the `SHA256SUMS` published beside it.
    Verified,
    /// No `SHA256SUMS` named this file. Writing it needs a second confirmation.
    Missing,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Entry {
    /// The file name inside the library folder; also the id the UI uses.
    pub id: String,
    pub name: Option<ImageName>,
    pub file_size: u64,
    pub file_sha256: String,
    pub checksum: Checksum,
    /// Length and digest of the decompressed image, which is what lands on the card.
    pub image_len: u64,
    pub image_sha256: String,
    pub added_at: u64,
}

#[derive(Debug, thiserror::Error)]
pub enum LibraryError {
    #[error("this is not a NEXIQ OS image (.img or .img.xz)")]
    NotAnImage,
    #[error("the file does not match its SHA256SUMS: it is damaged or not the published file")]
    ChecksumMismatch,
    #[error("that image is not in the library")]
    NotFound,
    #[error("{0}")]
    Io(#[from] io::Error),
    #[error("the library record is unreadable: {0}")]
    Record(#[from] serde_json::Error),
}

pub struct Library {
    dir: PathBuf,
}

impl Library {
    pub fn open(dir: impl Into<PathBuf>) -> io::Result<Library> {
        let dir = dir.into();
        fs::create_dir_all(&dir)?;
        Ok(Library { dir })
    }

    /// Copies `source` into the library. A `SHA256SUMS` in the same folder is checked if present.
    pub fn import(&self, source: &Path) -> Result<Entry, LibraryError> {
        let file_name = source
            .file_name()
            .and_then(|n| n.to_str())
            .ok_or(LibraryError::NotAnImage)?;
        let compressed = file_name.ends_with(".img.xz");
        if !compressed && !file_name.ends_with(".img") {
            return Err(LibraryError::NotAnImage);
        }

        let file_sha256 = image::sha256_file(source)?;
        let sums_path = source.with_file_name("SHA256SUMS");
        let checksum = match fs::read_to_string(&sums_path) {
            Ok(text) => match image::parse_sums(&text).get(file_name) {
                Some(want) if *want == file_sha256 => Checksum::Verified,
                Some(_) => return Err(LibraryError::ChecksumMismatch),
                None => Checksum::Missing,
            },
            Err(e) if e.kind() == io::ErrorKind::NotFound => Checksum::Missing,
            Err(e) => return Err(e.into()),
        };

        let (image_len, image_sha256) = measure(open_stream(source, compressed)?)?;

        let dest = self.dir.join(file_name);
        let partial = self.dir.join(format!("{file_name}.partial"));
        fs::copy(source, &partial)?;
        if image::sha256_file(&partial)? != file_sha256 {
            fs::remove_file(&partial)?;
            return Err(LibraryError::ChecksumMismatch);
        }
        fs::rename(&partial, &dest)?;

        let entry = Entry {
            id: file_name.to_string(),
            name: image::parse_name(file_name),
            file_size: fs::metadata(&dest)?.len(),
            file_sha256,
            checksum,
            image_len,
            image_sha256,
            added_at: SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .map(|d| d.as_secs())
                .unwrap_or(0),
        };
        fs::write(self.record_path(&entry.id), serde_json::to_vec_pretty(&entry)?)?;
        Ok(entry)
    }

    pub fn list(&self) -> Result<Vec<Entry>, LibraryError> {
        let mut entries = Vec::new();
        for item in fs::read_dir(&self.dir)? {
            let path = item?.path();
            if path.extension().and_then(|e| e.to_str()) == Some("json") {
                let entry: Entry = serde_json::from_slice(&fs::read(&path)?)?;
                if self.dir.join(&entry.id).is_file() {
                    entries.push(named(entry));
                }
            }
        }
        entries.sort_by(|a, b| b.added_at.cmp(&a.added_at).then(a.id.cmp(&b.id)));
        Ok(entries)
    }

    pub fn get(&self, id: &str) -> Result<Entry, LibraryError> {
        let path = self.record_path(checked_id(id)?);
        let bytes = fs::read(path).map_err(|e| match e.kind() {
            io::ErrorKind::NotFound => LibraryError::NotFound,
            _ => e.into(),
        })?;
        Ok(named(serde_json::from_slice(&bytes)?))
    }

    pub fn remove(&self, id: &str) -> Result<(), LibraryError> {
        let id = checked_id(id)?;
        for path in [self.dir.join(id), self.record_path(id)] {
            match fs::remove_file(path) {
                Ok(()) => {}
                Err(e) if e.kind() == io::ErrorKind::NotFound => {}
                Err(e) => return Err(e.into()),
            }
        }
        Ok(())
    }

    /// The decompressed image, ready to stream onto a card.
    pub fn open_image(&self, entry: &Entry) -> Result<Box<dyn Read + Send>, LibraryError> {
        let path = self.dir.join(checked_id(&entry.id)?);
        Ok(open_stream(&path, entry.id.ends_with(".xz"))?)
    }

    fn record_path(&self, id: &str) -> PathBuf {
        self.dir.join(format!("{id}.json"))
    }
}

/// Ids come from the UI; they must name a file directly inside the library folder.
fn checked_id(id: &str) -> Result<&str, LibraryError> {
    let plain = !id.is_empty() && !id.contains(['/', '\\']) && id != "." && id != "..";
    if plain { Ok(id) } else { Err(LibraryError::NotFound) }
}

fn open_stream(path: &Path, compressed: bool) -> io::Result<Box<dyn Read + Send>> {
    let file = BufReader::with_capacity(1 << 20, File::open(path)?);
    Ok(if compressed {
        // Multiple streams allowed: `xz -T0` (os-image.yml) may write several.
        Box::new(lzma_rust2::XzReader::new(file, true))
    } else {
        Box::new(file)
    })
}

fn measure(mut stream: impl Read) -> io::Result<(u64, String)> {
    let mut hasher = Sha256::new();
    let mut buf = vec![0u8; 1 << 20];
    let mut len = 0u64;
    loop {
        let n = stream.read(&mut buf)?;
        if n == 0 {
            break;
        }
        hasher.update(&buf[..n]);
        len += n as u64;
    }
    Ok((len, hex::encode(hasher.finalize())))
}

/// Reads the model from the file name again, so images saved before the app learnt a name are filed too.
fn named(mut entry: Entry) -> Entry {
    if entry.name.is_none() {
        entry.name = image::parse_name(&entry.id);
    }
    entry
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::io::Write;

    const NAME: &str = "nexiq-os-1.0.0-rpi4_64_os1-stable.img.xz";

    fn disk(len: usize) -> Vec<u8> {
        (0..len).map(|i| (i % 253) as u8).collect()
    }

    fn xz(data: &[u8]) -> Vec<u8> {
        let mut enc = lzma_rust2::XzWriter::new(Vec::new(), lzma_rust2::XzOptions::with_preset(1)).unwrap();
        enc.write_all(data).unwrap();
        enc.finish().unwrap()
    }

    /// Made with the `xz` command (`xz -T0 -6 --block-size=65536`), as CI makes release images:
    /// several blocks, so a decoder that stops after the first would fail here.
    #[test]
    fn decodes_what_the_xz_command_writes() {
        let (tmp, lib) = setup();
        let src = tmp.path().join("fixture.img.xz");
        fs::write(&src, include_bytes!("../tests/fixtures/disk.img.xz")).unwrap();
        let entry = lib.import(&src).unwrap();
        assert_eq!(entry.image_len, 300_000);
        assert_eq!(
            entry.image_sha256,
            "b1cf7538cf80d01efe3e0b8e45dc930048a138c7b6f8c4aff08f478e4695e631"
        );
    }

    fn setup() -> (tempfile::TempDir, Library) {
        let tmp = tempfile::tempdir().unwrap();
        let lib = Library::open(tmp.path().join("library")).unwrap();
        (tmp, lib)
    }

    #[test]
    fn imports_a_checked_compressed_image() {
        let (tmp, lib) = setup();
        let raw = disk(70_000);
        let packed = xz(&raw);
        let src = tmp.path().join(NAME);
        fs::write(&src, &packed).unwrap();
        let sum = image::sha256_reader(&packed[..]).unwrap();
        fs::write(tmp.path().join("SHA256SUMS"), format!("{sum}  {NAME}\n")).unwrap();

        let entry = lib.import(&src).unwrap();
        assert_eq!(entry.checksum, Checksum::Verified);
        assert_eq!(entry.image_len, raw.len() as u64);
        assert_eq!(entry.image_sha256, image::sha256_reader(&raw[..]).unwrap());
        assert_eq!(entry.name.as_ref().unwrap().version, "1.0.0");

        let mut back = Vec::new();
        lib.open_image(&entry).unwrap().read_to_end(&mut back).unwrap();
        assert_eq!(back, raw);
        assert_eq!(lib.list().unwrap(), vec![entry.clone()]);
        assert_eq!(lib.get(NAME).unwrap(), entry);
    }

    #[test]
    fn refuses_a_file_that_does_not_match_its_sums() {
        let (tmp, lib) = setup();
        let src = tmp.path().join(NAME);
        fs::write(&src, xz(&disk(1000))).unwrap();
        fs::write(tmp.path().join("SHA256SUMS"), format!("{}  {NAME}\n", "0".repeat(64))).unwrap();
        assert!(matches!(lib.import(&src), Err(LibraryError::ChecksumMismatch)));
        assert!(lib.list().unwrap().is_empty());
    }

    #[test]
    fn marks_an_image_without_sums_as_not_verified() {
        let (tmp, lib) = setup();
        let src = tmp.path().join("custom-build.img");
        fs::write(&src, disk(4096)).unwrap();
        let entry = lib.import(&src).unwrap();
        assert_eq!(entry.checksum, Checksum::Missing);
        assert_eq!(entry.name, None);
        assert_eq!(entry.image_len, 4096);
    }

    #[test]
    fn refuses_other_files() {
        let (tmp, lib) = setup();
        let src = tmp.path().join("bundle.raucb");
        fs::write(&src, b"x").unwrap();
        assert!(matches!(lib.import(&src), Err(LibraryError::NotAnImage)));
    }

    #[test]
    fn removes_and_rejects_paths_as_ids() {
        let (tmp, lib) = setup();
        let src = tmp.path().join("a.img");
        fs::write(&src, disk(512)).unwrap();
        lib.import(&src).unwrap();
        lib.remove("a.img").unwrap();
        assert!(lib.list().unwrap().is_empty());
        assert!(matches!(lib.get("../a.img"), Err(LibraryError::NotFound)));
        assert!(matches!(lib.remove("../../etc/hosts"), Err(LibraryError::NotFound)));
    }
}
