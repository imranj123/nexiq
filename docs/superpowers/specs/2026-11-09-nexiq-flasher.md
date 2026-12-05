# NEXIQ Flasher, v1: restore Raspberry Pi SD cards from a desktop app

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Status: Draft · Date: 2026-11-09 · Brief: `concepts_brief.md` · Design: the approved
[NEXIQ Flasher canvas](https://claude.ai/artifact/3BJhJe3SiYgieRTbHtGTjc) · Framework: ADR 0033

## Objective

A desktop app for macOS and Windows that writes a NEXIQ OS image to a Raspberry Pi's SD card, then
checks what it wrote, without internet at the time of writing. Factory staff, technicians and owners
use it. NEXIQ's own hardware (CM5 screen, RK boards) is not ready; the app shows it as **Coming
soon** and has no code path that writes to it.

## Scope of v1

- **Boards:** Raspberry Pi 3, Zero 2 W, 4 and 5, which all boot from SD (`os/README.md`).
- **Images:** the release assets `os-image.yml` publishes: `nexiq-os-<version>-<board>-<channel>.img.xz`
  with a `SHA256SUMS` file beside them. Also a plain `.img`.
- **Flow (from the design):** no card connected → card appears in the sidebar → pick the Pi model and
  the software → confirm erase → write → read back and compare → eject.
- **Library:** images the person adds from disk are copied into the app's data folder and listed in
  Saved software, with their checksum state. Downloading from a release feed is v2.
- **Activity:** each write leaves a local log entry (card, image, SHA-256, result, step reached).

## Not in v1

- NEXIQ Screen (CM5) and RK boards: shown as Coming soon. No rpiboot or MaskROM code.
- **Update (keep data) for SD cards.** A whole-image write replaces DATA, so a Pi card always comes
  back factory-fresh and must be claimed again (brief, open decision 2). The Update option is shown
  disabled with that reason.
- Linux hosts. Downloading images. Auto-update of the app. The ownership lock.

## Safety requirements (these are the acceptance gates)

1. **Only removable, external, physical disks are ever offered.** Internal disks, the disk holding
   the running system, disk images and network volumes are never listed. A disk larger than 512 GB
   is hidden unless "Show large drives" is on.
2. **A disk is identified by more than its number.** The confirm sheet names its model, size and
   bus; the write re-reads the disk's identity just before opening it and stops if it changed.
3. **Integrity before writing.** An `.img.xz` with a `SHA256SUMS` next to it must match, or the write is
   refused. A file without a checksum is labelled "Not verified" and needs a second confirmation.
4. **Verify after writing.** The decompressed stream's SHA-256 is computed while writing; the same
   length is read back from the disk and must match. A mismatch is a failed restore.
5. **The image must fit.** Write is refused when the image is larger than the card.
6. **Least privilege.** The app runs as the user. macOS gets write access to one disk through
   `authopen` (system password prompt, the same route Raspberry Pi Imager uses). On Windows the
   write needs administrator rights (v1: the app asks for elevation at launch).
7. **Cancel is safe.** Cancel during write stops, reports the card as unusable until written again,
   and never leaves the app believing the card is good.

Known gap: `SHA256SUMS` is not signed today, so it proves integrity, not authenticity. A signed
manifest is a follow-up (plan, task 11).

## Tech stack

Tauri 2 (Rust back end, system web view), React 19, TypeScript, Vite, Tailwind v4 with the Lime
design system (design.how) through shadcn. See ADR 0033.

## Commands

From `apps/flasher/`: `npm run tauri dev`, `npm run tauri build`, `npm test` (Vitest),
`npx tsc --noEmit`, `npx eslint .`, and in `src-tauri/`: `cargo test`, `cargo clippy -- -D warnings`,
`cargo fmt --check`.

## Structure

```
apps/flasher/
  src/                 React UI (Lime)
  src-tauri/src/
    drives/            listing removable disks (macos.rs, windows.rs, filter.rs)
    image/             SHA256SUMS, board names from file names, library folder
    write/             decompress → write → read back → compare, with progress and cancel
    commands.rs        the Tauri commands the UI calls
```

## Testing

- Rust unit tests: drive filtering from recorded `diskutil`/PowerShell output, checksum parsing,
  board detection, the write-and-verify pipeline against a temporary file standing in for a disk,
  cancel, too-small target, corrupted read-back.
- Vitest for the UI state machine.
- Manual: a macOS RAM disk (`hdiutil attach -nomount ram://…`) with a developer flag that allows
  disk images, then a real SD card, then a Pi that boots from it. Windows: a real card on a
  Windows PC (not available on the build machine).

## Success

A person with no terminal knowledge goes from a blank or broken card to a booting NEXIQ OS card in
under 10 minutes, and the app never writes to a disk it did not list and the person did not confirm.
