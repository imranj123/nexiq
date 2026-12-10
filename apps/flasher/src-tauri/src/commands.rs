//! What the UI may ask for. The UI names disks and images by id only; every check that protects a
//! disk (spec, safety 1–5) runs here, not in the web view.

use std::fs::OpenOptions;
use std::io::{BufRead, BufReader, Write};
use std::path::PathBuf;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Instant, SystemTime, UNIX_EPOCH};

use serde::{Deserialize, Serialize};
use tauri::{AppHandle, Emitter, State};

use crate::device;
use crate::drives::{self, Drive, Rules};
use crate::image::Board;
use crate::library::{Checksum, Entry, Library};
use crate::write::{self, Expected, WriteError};

pub struct AppState {
    pub library: Arc<Library>,
    pub activity: PathBuf,
    pub job: Mutex<Option<Arc<AtomicBool>>>,
}

/// Developer builds can let a RAM disk stand in for an SD card: `NEXIQ_FLASHER_DEV_DISKS=1`.
fn rules(show_large: bool) -> Rules {
    let dev = cfg!(debug_assertions) && std::env::var("NEXIQ_FLASHER_DEV_DISKS").as_deref() == Ok("1");
    Rules {
        show_large,
        allow_disk_images: dev,
    }
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct AppInfo {
    version: &'static str,
    platform: &'static str,
    dev_disks: bool,
}

#[tauri::command]
pub fn app_info() -> AppInfo {
    AppInfo {
        version: env!("CARGO_PKG_VERSION"),
        platform: std::env::consts::OS,
        dev_disks: rules(false).allow_disk_images,
    }
}

#[tauri::command]
pub async fn list_drives(show_large: bool) -> Result<Vec<Drive>, String> {
    tauri::async_runtime::spawn_blocking(move || drives::list(rules(show_large)))
        .await
        .map_err(|e| e.to_string())?
}

#[tauri::command]
pub fn library_list(state: State<'_, AppState>) -> Result<Vec<Entry>, String> {
    state.library.list().map_err(|e| e.to_string())
}

#[tauri::command]
pub async fn library_import(state: State<'_, AppState>, path: String) -> Result<Entry, String> {
    let library = state.library.clone();
    tauri::async_runtime::spawn_blocking(move || library.import(std::path::Path::new(&path)))
        .await
        .map_err(|e| e.to_string())?
        .map_err(|e| e.to_string())
}

#[tauri::command]
pub fn library_remove(state: State<'_, AppState>, id: String) -> Result<(), String> {
    state.library.remove(&id).map_err(|e| e.to_string())
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct FlashRequest {
    pub drive_id: String,
    /// What the person saw and confirmed; the disk must still match it.
    pub drive_model: String,
    pub drive_size: u64,
    pub image_id: String,
    pub board: Board,
    #[serde(default)]
    pub allow_unverified: bool,
}

/// Everything that must hold before a single byte is written.
pub fn check_request(req: &FlashRequest, entry: &Entry, offered: &[Drive]) -> Result<Drive, String> {
    if !req.board.writable() {
        return Err("NEXIQ Screen is coming soon. Only Raspberry Pi cards can be written now.".into());
    }
    if let Some(name) = &entry.name
        && name.board != req.board
    {
        return Err("This software is for a different Raspberry Pi model.".into());
    }
    if entry.checksum == Checksum::Missing && !req.allow_unverified {
        return Err("This software has no checksum to check it against. Confirm to write it anyway.".into());
    }
    let drive = offered
        .iter()
        .find(|d| d.id == req.drive_id)
        .ok_or("The card is no longer connected.")?;
    if drive.model != req.drive_model || drive.size != req.drive_size {
        return Err("The card changed since you confirmed. Check it and try again.".into());
    }
    if entry.image_len > drive.size {
        return Err("This software does not fit on the card. Use a card of at least 8 GB.".into());
    }
    Ok(drive.clone())
}

#[derive(Clone, Serialize)]
#[serde(rename_all = "camelCase")]
struct Finished {
    ok: bool,
    cancelled: bool,
    error: Option<String>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct Activity {
    pub at: u64,
    pub drive_model: String,
    pub drive_size: u64,
    pub image_id: String,
    pub board: Board,
    pub result: String,
    pub error: Option<String>,
    pub image_sha256: String,
    pub seconds: u64,
}

#[tauri::command]
pub async fn start_flash(app: AppHandle, state: State<'_, AppState>, req: FlashRequest) -> Result<(), String> {
    let cancel = {
        let mut job = state.job.lock().map_err(|e| e.to_string())?;
        if job.is_some() {
            return Err("A card is already being written.".into());
        }
        let cancel = Arc::new(AtomicBool::new(false));
        *job = Some(cancel.clone());
        cancel
    };
    let library = state.library.clone();
    let activity = state.activity.clone();

    let checked = (|| {
        let entry = library.get(&req.image_id).map_err(|e| e.to_string())?;
        let offered = drives::list(rules(true))?;
        let drive = check_request(&req, &entry, &offered)?;
        Ok::<_, String>((entry, drive))
    })();
    let (entry, drive) = match checked {
        Ok(v) => v,
        Err(e) => {
            clear_job(&app);
            return Err(e);
        }
    };

    std::thread::spawn(move || {
        let started = Instant::now();
        let log = |line: String| {
            let _ = app.emit("flash-log", line);
        };
        log(format!(
            "card     {} · {} bytes · {}",
            drive.model, drive.size, drive.device
        ));
        log(format!("software {} · sha256 {}", entry.id, entry.image_sha256));
        let result = (|| -> Result<(), WriteError> {
            log("open     asking for permission to write the card".into());
            let mut disk = device::open(&drive).map_err(|e| WriteError::Io(std::io::Error::other(e)))?;
            let source = library
                .open_image(&entry)
                .map_err(|e| WriteError::Io(std::io::Error::other(e.to_string())))?;
            log("write    started".into());
            let expected = Expected {
                len: entry.image_len,
                sha256: entry.image_sha256.clone(),
            };
            let mut last = None;
            write::write_and_verify(source, &expected, &mut disk.file, drive.size, &cancel, |p| {
                if last != Some(p.phase) {
                    log(format!(
                        "{:<8} started",
                        if p.phase == write::Phase::Writing {
                            "write"
                        } else {
                            "verify"
                        }
                    ));
                    last = Some(p.phase);
                }
                let _ = app.emit("flash-progress", p);
            })?;
            log("verify   read back matches the software".into());
            Ok(())
        })();

        let (ok, cancelled, error) = match &result {
            Ok(()) => (true, false, None),
            Err(WriteError::Cancelled) => (false, true, None),
            Err(e) => (false, false, Some(e.to_string())),
        };
        if let Some(e) = &error {
            log(format!("failed   {e}"));
        }
        record(
            &activity,
            &Activity {
                at: SystemTime::now()
                    .duration_since(UNIX_EPOCH)
                    .map(|d| d.as_secs())
                    .unwrap_or(0),
                drive_model: drive.model.clone(),
                drive_size: drive.size,
                image_id: entry.id.clone(),
                board: req.board,
                result: if ok {
                    "ok"
                } else if cancelled {
                    "cancelled"
                } else {
                    "failed"
                }
                .into(),
                error: error.clone(),
                image_sha256: entry.image_sha256.clone(),
                seconds: started.elapsed().as_secs(),
            },
        );
        clear_job(&app);
        let _ = app.emit("flash-finished", Finished { ok, cancelled, error });
    });
    Ok(())
}

fn clear_job(app: &AppHandle) {
    use tauri::Manager;
    if let Ok(mut job) = app.state::<AppState>().job.lock() {
        *job = None;
    }
}

#[tauri::command]
pub fn cancel_flash(state: State<'_, AppState>) {
    if let Ok(job) = state.job.lock()
        && let Some(cancel) = job.as_ref()
    {
        cancel.store(true, Ordering::Relaxed);
    }
}

#[tauri::command]
pub async fn eject_drive(drive_id: String) -> Result<(), String> {
    tauri::async_runtime::spawn_blocking(move || device::eject(&drive_id))
        .await
        .map_err(|e| e.to_string())?
}

fn record(path: &PathBuf, entry: &Activity) {
    let line = match serde_json::to_string(entry) {
        Ok(l) => l,
        Err(_) => return,
    };
    if let Ok(mut f) = OpenOptions::new().create(true).append(true).open(path) {
        let _ = writeln!(f, "{line}");
    }
}

#[tauri::command]
pub fn activity_list(state: State<'_, AppState>) -> Vec<Activity> {
    let Ok(file) = std::fs::File::open(&state.activity) else {
        return Vec::new();
    };
    let mut items: Vec<Activity> = BufReader::new(file)
        .lines()
        .map_while(Result::ok)
        .filter_map(|l| serde_json::from_str(&l).ok())
        .collect();
    items.reverse();
    items
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::drives::sd_card;
    use crate::image::parse_name;

    fn entry() -> Entry {
        Entry {
            id: "nexiq-os-1.0.0-rpi4_64_os1-stable.img.xz".into(),
            name: parse_name("nexiq-os-1.0.0-rpi4_64_os1-stable.img.xz"),
            file_size: 600_000_000,
            file_sha256: "a".repeat(64),
            checksum: Checksum::Verified,
            image_len: 2_755_000_000,
            image_sha256: "b".repeat(64),
            added_at: 0,
        }
    }

    fn req() -> FlashRequest {
        let card = sd_card();
        FlashRequest {
            drive_id: card.id,
            drive_model: card.model,
            drive_size: card.size,
            image_id: entry().id,
            board: Board::Pi4,
            allow_unverified: false,
        }
    }

    #[test]
    fn accepts_a_matching_request() {
        assert_eq!(check_request(&req(), &entry(), &[sd_card()]).unwrap().id, "disk4");
    }

    #[test]
    fn refuses_nexiq_screen() {
        let r = FlashRequest {
            board: Board::NexiqScreen,
            ..req()
        };
        assert!(
            check_request(&r, &entry(), &[sd_card()])
                .unwrap_err()
                .contains("coming soon")
        );
    }

    #[test]
    fn refuses_the_wrong_model() {
        let r = FlashRequest {
            board: Board::Pi5,
            ..req()
        };
        assert!(check_request(&r, &entry(), &[sd_card()]).is_err());
    }

    #[test]
    fn refuses_a_disk_that_is_gone_or_changed() {
        assert!(
            check_request(&req(), &entry(), &[])
                .unwrap_err()
                .contains("no longer connected")
        );
        let swapped = Drive {
            size: 63_864_569_856,
            ..sd_card()
        };
        assert!(
            check_request(&req(), &entry(), &[swapped])
                .unwrap_err()
                .contains("changed")
        );
    }

    #[test]
    fn needs_confirmation_for_unverified_software() {
        let e = Entry {
            checksum: Checksum::Missing,
            name: None,
            ..entry()
        };
        assert!(check_request(&req(), &e, &[sd_card()]).is_err());
        let r = FlashRequest {
            allow_unverified: true,
            ..req()
        };
        assert!(check_request(&r, &e, &[sd_card()]).is_ok());
    }

    #[test]
    fn refuses_software_that_does_not_fit() {
        let small = Drive {
            size: 2_000_000_000,
            ..sd_card()
        };
        let r = FlashRequest {
            drive_size: small.size,
            ..req()
        };
        assert!(
            check_request(&r, &entry(), &[small])
                .unwrap_err()
                .contains("does not fit")
        );
    }
}
