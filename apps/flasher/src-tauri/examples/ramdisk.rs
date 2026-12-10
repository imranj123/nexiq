//! Developer check on macOS: the real listing, library, unmount and write-and-verify path against a
//! RAM disk (`hdiutil attach -nomount ram://262144`). A RAM disk the user attached is writable by the
//! user, so this skips only the authopen prompt the app uses for SD cards.
//!
//! cargo run --example ramdisk -- <image.img.xz> <library-dir>

#[cfg(target_os = "macos")]
fn main() {
    use std::sync::atomic::AtomicBool;

    use nexiq_flasher_lib::drives::{self, Bus, Rules};
    use nexiq_flasher_lib::library::Library;
    use nexiq_flasher_lib::write::{Expected, write_and_verify};

    let args: Vec<String> = std::env::args().collect();
    let (image, dir) = (&args[1], &args[2]);

    let offered = drives::list(Rules {
        show_large: false,
        allow_disk_images: true,
    })
    .expect("list");
    let only_cards = drives::list(Rules::default()).expect("list");
    println!(
        "offered with disk images: {:?}",
        offered.iter().map(|d| (&d.id, &d.model, d.size)).collect::<Vec<_>>()
    );
    println!(
        "offered normally:         {:?}",
        only_cards.iter().map(|d| &d.id).collect::<Vec<_>>()
    );
    assert!(
        only_cards.iter().all(|d| d.bus != Bus::DiskImage),
        "a disk image leaked into the normal list"
    );
    let disk = offered
        .iter()
        .find(|d| d.bus == Bus::DiskImage)
        .expect("no RAM disk found");

    let lib = Library::open(dir).unwrap();
    let entry = lib.import(std::path::Path::new(image)).expect("import");
    println!(
        "imported {} checksum={:?} len={}",
        entry.id, entry.checksum, entry.image_len
    );

    nexiq_flasher_lib::drives::macos::unmount(&disk.id).expect("unmount");
    let mut file = std::fs::OpenOptions::new()
        .read(true)
        .write(true)
        .open(&disk.device)
        .expect("open");
    let expected = Expected {
        len: entry.image_len,
        sha256: entry.image_sha256.clone(),
    };
    let started = std::time::Instant::now();
    let mut last = None;
    write_and_verify(
        lib.open_image(&entry).unwrap(),
        &expected,
        &mut file,
        disk.size,
        &AtomicBool::new(false),
        |p| {
            if last != Some(p.phase) {
                println!("phase {:?}", p.phase);
                last = Some(p.phase);
            }
        },
    )
    .expect("write and verify");
    println!(
        "written and verified {} bytes to {} in {:.1?}",
        entry.image_len,
        disk.device,
        started.elapsed()
    );
}

#[cfg(not(target_os = "macos"))]
fn main() {}
