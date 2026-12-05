# Plan: NEXIQ Flasher v1 (Raspberry Pi SD cards)

Spec: `docs/superpowers/specs/2026-11-09-nexiq-flasher.md` · ADR 0033

Each task ends with its checks passing and one commit.

- [x] **1. Scaffold** `apps/flasher`: Tauri 2 + React 19 + Vite + TS, Tailwind v4, Lime theme from
  design.how, strict CSP, macOS overlay title bar. *Check:* `tauri build --debug` produces an app;
  `tsc`, `eslint`, `cargo clippy` clean.
  *Done:* debug `.app` builds (32 MB). Deviation: TypeScript 5.9, not 7 (typescript-eslint, which the Lime lint needs, does not support 7 yet); Hanken Grotesk bundled from @fontsource instead of Lime's Google Fonts import, so the app works offline under its CSP.
- [x] **2. Image checks (Rust):** parse `SHA256SUMS`; board and version from
  `nexiq-os-<v>-<board>-<channel>.img.xz`; streaming SHA-256 of a file. *Check:* unit tests.
  *Done:* 7 tests.
- [x] **3. Library (Rust):** import an image (copy into app data, record checksum state), list,
  remove. *Check:* unit tests with a temp folder.
  *Done:* 6 tests, including a multi-block file made by the `xz` command. Deviation: pure-Rust `lzma-rust2` instead of liblzma bindings, so Windows builds need no C toolchain.
- [x] **4. Drive listing (Rust):** macOS `diskutil -plist`, Windows `Get-Disk` JSON; one filter that
  keeps only external, removable, physical, non-system disks ≤ 512 GB. *Check:* tests on recorded
  output, including an internal disk, the boot disk and a disk image that must be dropped.
  *Done:* 15 tests on recorded `diskutil` and `Get-Disk` output.
- [x] **5. Write and verify (Rust):** xz/plain stream → disk with SHA-256 on the fly → read back →
  compare; progress events; cancel; refuse when the image does not fit. *Check:* tests against a
  temp file target, corrupt read-back, cancel mid-write.
  *Done:* 7 tests; on a macOS RAM disk 64 MB wrote and verified in 0.9 s, and `dd` read back the same SHA-256.
- [~] **6. Opening the disk:** macOS `diskutil unmountDisk` + `authopen` fd passing; identity
  re-check before open; Windows `\\.\PhysicalDriveN` with volume lock/dismount (compile-checked
  only). Eject after success. *Check:* RAM-disk run on macOS with the developer flag.
  *Done on macOS:* real `diskutil` listing, unmount and raw write proven on a RAM disk (`examples/ramdisk.rs`). On 2026-11-09 a real 16 GB SD card was written through the `authopen` prompt and verified by read-back (Pi 3 image, 597 s). Still open: booting a Pi from it, and the Windows path, which only CI compiles.
- [x] **7. UI shell:** window, sidebar (Screens, Library, Activity), toolbar, status bar, empty state
  with the scanning animation; NEXIQ Screen shown as Coming soon. *Check:* Vitest, visual check in
  `tauri dev`.
  *Done:* Lime lint clean; checked in a browser preview.
- [x] **8. Restore flow UI:** card selected → model + software → confirm sheet → progress with log
  drawer → done/eject; failure and cable-out states. *Check:* Vitest on the flow state machine,
  end-to-end on a RAM disk.
  *Done:* flow reducer tests plus App tests on the preview back end.
- [x] **9. Saved software and Activity screens.** *Check:* Vitest.
  *Done.*
- [~] **10. Windows build check:** `cargo check --target x86_64-pc-windows-msvc`; elevation manifest.
  Real-card test on a Windows PC is a manual gate.
  *Partial:* `.github/workflows/flasher.yml` builds and tests on macOS and Windows runners; not run yet. A Mac cannot cross-check Windows (Tauri's build script needs the Windows resource compiler).
- [ ] **11. Follow-ups (not v1):** signed image manifest, downloads from the release feed, Update
  (keep DATA) for SD cards, NEXIQ Screen over rpiboot, notarisation and Authenticode, auto-update.
