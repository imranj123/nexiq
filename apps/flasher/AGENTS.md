# NEXIQ Flasher — agent guide

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The desktop app that writes NEXIQ OS to Raspberry Pi SD cards. Spec:
`docs/superpowers/specs/2026-11-09-nexiq-flasher.md`. Framework: ADR 0033 (Tauri 2, React, Lime).

## Run it

- `npm run dev` opens the UI in a browser with a **preview** back end (one pretend card, a pretend write).
- `npm run tauri dev` runs the real app. `NEXIQ_FLASHER_DEV_DISKS=1 npm run tauri dev` also offers RAM disks
  (debug builds only): `hdiutil attach -nomount ram://8388608` makes a 4 GB one.
- `cargo run --example ramdisk -- <image.img.xz> <library-dir>` (in `src-tauri/`) checks the real listing,
  import and write-and-verify path against an attached RAM disk.

## Checks

From this folder: `npx tsc -b`, `npx vitest run`,
`npx eslint -c lime.eslint.config.mjs src/App.tsx src/main.tsx src/screens src/components/app`.
In `src-tauri/`: `cargo fmt --check`, `cargo clippy --all-targets -- -D warnings`, `cargo test`.
Windows is built and tested by `.github/workflows/flasher.yml`; a Mac cannot cross-check it.

## Rules

- **Every disk safety check lives in Rust** (`drives::offerable`, `commands::check_request`,
  `write::write_and_verify`). The UI passes ids and what the person confirmed; it never chooses a device path.
- **Never widen `offerable`** without a test showing an internal, system or virtual disk is still refused.
- **Lime only** for UI (`.claude/skills/lime/SKILL.md`): its components and tokens, no raw values. The
  "looking for a card" loop in `src/styles/app.css` is the one approved exception to its motion rule.
- **NEXIQ Screen stays Coming soon** until the hardware ships: no rpiboot or MaskROM code paths.
- Images are named `nexiq-os-<version>-<build>-<channel>.img.xz` by `os-image.yml`; keep `image::parse_name`
  in step with it.
