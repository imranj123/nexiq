# 0033 — Build NEXIQ Flasher with Tauri 2

Status: Accepted · Date: 2026-11-09

## Context

NEXIQ Flasher is a desktop app for macOS and Windows that writes OS images to removable disks. Its UI
is the approved Lime design, which is React and shadcn like the admin app. It needs raw disk access
with elevation, streaming xz decompression, signed installers and, later, signed self-updates.

Options weighed (November 2026):

| Option | For | Against |
|---|---|---|
| **Tauri 2** (Rust + system web view) | Stable since 2024; ~10 MB installers; signed updater and MSI/NSIS/DMG bundling built in; capability-scoped IPC and a CSP like the admin app's; Rust for the code that writes disks; prior art for SD writing in Rust (BeagleBoard Imager's `bb-flasher-sd`) | Adds Rust to the repository; the web view differs per OS (WebKit on macOS, WebView2 on Windows) |
| Wails (Go) | Go is already in `cloud/` and `daemon/` | v2 has no built-in updater; v3 is still beta (v3.0.0-beta.2, August 2026) |
| Electron | Etcher's route; one Chromium everywhere | 100 MB+ per install; a Node main process with full access is a larger attack surface for an app that holds disk-write rights |
| Qt/C++ | Raspberry Pi Imager's route; the shell team writes C++ | Cannot reuse the React/Lime design; slower UI work |

## Decision

Tauri 2 with React 19, TypeScript, Vite and Tailwind v4 (Lime) in `apps/flasher/`. Disk listing,
image checks and writing live in Rust. The web view calls a small set of commands and never sees a
raw device path it could change. macOS elevation goes through `authopen` for one disk at a time;
Windows elevates the app.

## Consequences

- Rust (stable, clippy, rustfmt) becomes a build requirement for `apps/flasher/` only.
- The UI shares the design language of the admin app but not its components: Lime is a separate
  design system installed into this app.
- Windows elevation for the whole app is a v1 shortcut; a narrow elevated helper is a later change.
- Code signing (Apple notarisation, Windows Authenticode) and the updater key are release work, not v1.
