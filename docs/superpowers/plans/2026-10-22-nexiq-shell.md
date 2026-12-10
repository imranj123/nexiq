# NEXIQ OS 1: the shell — implementation plan

Status: **native implementation in progress; hardware and release checkpoints open.**
The design was owner-approved on 2026-10-22. Task evidence and deviations below
distinguish implemented code from hardware validation. The owner-approved Rhea
continuation is [2026-10-31-nexiq-os-experience.md](2026-10-31-nexiq-os-experience.md).
Spec: `../specs/2026-10-22-nexiq-os-1-design.md` (Task 0).
ADRs: `docs/adr/0025-nexiq-shell.md`, `docs/adr/0026-os-major-versions.md` (Task 0).
One Conventional Commit per task (`feat(shell): …`), explicit paths staged.

## Overview

**NEXIQ OS 1** is the first release where the TV's interface is part of the OS. Everything shipped so
far (Buildroot + `nexiq-splash` + flutter-pi + the Flutter player, versions `0.x`) is **NEXIQ OS 0**.
From here, major versions are NEXIQ OS 1, 2, 3, …

In OS 0 the box boots and then *launches an app*: two programs swap the screen, the app takes seconds
to appear, and a crash drops to black. In OS 1 one system process, **`nexiq-shell`**, owns the screen
from early boot, like backboardd + PineBoard on tvOS or SurfaceFlinger + SystemUI on Android. Boot
animation, Setup Assistant, Home, Settings, Software Update and Power are system UI. Content runs in
its own process, **`nexiq-content`**, and the shell shows it under its own overlays.

Every screen keeps its design (layout, colours, Inter, the TV's words); motion, focus and boot feel
like tvOS. nexiqd and `protocol/player-openapi.yaml` stay the boundary, so cloud and apps don't
change beyond showing "NEXIQ OS 1".

Three goals sit next to the product:
- **Easy for developers.** Screens are short declarative C++, run in a desktop window on a laptop,
  and need no Pi until hardware checks.
- **Agent-ready preview.** Any screen, in any state, renders headlessly to a PNG plus a
  machine-readable layer tree, through a CLI and a local JSON API that Claude, ChatGPT or any other
  agent can drive. A visual editor will be built on it later; it's out of scope here.
- **A clean version line.** OS 0 is frozen for fixes; OS 1 is a clean OTA from it.

## Decisions taken (owner, 2026-10-22)

1. A set-up box goes **straight to content** after boot; Home is reached with the remote.
2. **Two processes**: `nexiq-shell` (system UI + compositor) and `nexiq-content` (renders the program).
3. **Home** has a top shelf (live content preview) and tiles (Now Playing, Network, Display, Updates,
   About, Settings). **Settings → Home** can hide the top shelf, or hide Home altogether (Menu then
   opens the control strip only).
4. The current OS is **NEXIQ OS 0**; this work ships as **NEXIQ OS 1** (`1.0.0`).
5. **Pi Zero 2 W** moves to OS 1 if it fits its memory budget (spec, Boards); otherwise it stays on OS 0.
6. Home preferences are also set from the **cloud, the NEXIQ app and the admin web** (Task 15b).
7. The preview server also runs on **development images**, on the LAN behind a token (Task 24).

## Power-on to playing

```
power on ─ U-Boot still (mark + bar) ─ kernel (quiet, no fbcon, no logo)
   └─ nexiq-shell, early boot (DefaultDependencies=no, before nexiqd)
        takes the plane over from the firmware framebuffer, no black frame;
        continues the mark and bar as a live animation
   └─ nexiqd up; the shell connects (it never waited for it)
        ├─ not set up → the mark settles into the Setup Assistant
        └─ set up     → nexiq-content starts; its first frame zooms in from the mark
   Menu → control strip over content · Home → Home · content keeps playing under both
reboot / shutdown / update → the shell holds the screen to the end
```

## The interface

| Surface | OS 0 | OS 1 |
|---|---|---|
| Boot animation | `nexiq-splash` + `SplashScreen` | One animation in the shell |
| Setup Assistant | `SetupScreen` | Same steps and words |
| Home | — | Top shelf + tiles; hideable in Settings |
| Control strip | — | Menu slides it in over content: Wi-Fi, name, updates, restart |
| Content | `PlayerScreen`, slides, menu board, layouts, video | `nexiq-content`, composited by the shell |
| Settings / About | `SettingsScreen` | Same, plus Settings → Home; About says "NEXIQ OS 1" |
| Software Update | `OtaScreen` | Shown on the way down and up again |
| Power | `PowerScreen` + `nexiq-splash --shutdown` | One screen, held until the end |
| Notices | identify, low power, "Updating content" | System overlays above every surface |
| Sleep | a black picture | Display off (DPMS); any key wakes it |

## What "like tvOS" means here

1. **The shell owns the display.** DRM master from early boot; nobody else draws.
2. **Layers.** Each piece of UI is a layer with a cached texture; moving, fading or scaling only
   changes what the GPU composites. Fits a Pi 3's VC4 (GLES 2.0).
3. **Focus engine.** Directional focus goes to the nearest item that way, by geometry.
4. **Focus look.** Lift, soft shadow, slight parallax tilt, a moving sheen, on springs. This replaces
   `player/AGENTS.md`'s "focus by fading, not scaling": the blur came from scaling a bitmap drawn at
   1×; a focusable layer here is drawn at its focused size and scaled down. Task 12 proves it on a Pi 3.
5. **Materials.** The control strip and pills blur what's behind them, once per change, at ¼ size.
6. **Isolation.** Content can die without system UI dying; the shell restarts it.

## Architecture

| Decision | Choice | Rejected / why |
|---|---|---|
| Processes | `nexiq-shell` (DRM master, input, system UI) + `nexiq-content` (draws into dmabufs) | One process: no isolation |
| Surface protocol | Private, Unix socket: buffers by `SCM_RIGHTS`, frame done, focus, keys passed down | Wayland/wlroots: two fixed clients don't need it |
| Display | DRM/KMS atomic, GBM, EGL, GLES 2.0 baseline (GLES 3 on Pi 5 / CM5); video on its own plane where there is one | — |
| Renderer | Own thin GLES renderer: SDF rounded rects and shadows, gradients, textured quads, external-OES video | Skia: too heavy for Buildroot. Qt 6 Quick: fallback at Checkpoint 1 |
| Vectors / text / images | ThorVG; FreeType + HarfBuzz with bundled Inter; libjpeg-turbo, libpng, libwebp off-thread | — |
| Video | GStreamer `uridecodebin` → `appsink` dmabuf → EGLImage, zero copy; `v4l2convert` linear RGB on Pi 3, 720p cap, a stalled picture reopened once at 720p | Lessons in `os/AGENTS.md` |
| nexiqd | libcurl HTTP + SSE, nlohmann/json | Same API |
| Input | evdev + xkbcommon, remote commands from nexiqd; system keys never reach content | — |
| Backends | `drm` (device), `window` (SDL3 on macOS/Linux, for developers), `headless` (EGL surfaceless + llvmpipe, for tests and preview) | — |
| Build / test | CMake presets, C++20, GoogleTest, clang-format, clang-tidy, ASan/UBSan in CI; goldens rendered headless on amd64 | — |
| Layout | `shell/` at the repo root with `AGENTS.md`; Buildroot packages `nexiq-shell`, `nexiq-content` | — |

## Animation engine (Task 3b)

Light, but enough for the whole interface. Runs on the render thread, evaluated once per vsync from the
page-flip timestamp, so animations never drift or stutter with load.

- Animatable properties: opacity, position, scale, 3D rotation, corner radius, blur radius, colour.
- Curves: cubic-bezier tweens (`TvMotion`), springs (stiffness, damping, mass; critically damped presets),
  keyframes, groups and sequences with delays.
- Every animation is interruptible: a new target starts from the current value and velocity, so focus
  moves never jump.
- Implicit animation: changing a property inside an animation transaction animates it.
- No heap allocation per frame (pooled, struct-of-arrays). When nothing animates, no frame is drawn.
- Reduced motion swaps curves for fades in one place.
- Budget: 500 animating properties in under 0.5 ms a frame on a Pi 3. Tests use a fake clock: curve
  goldens, retarget continuity of value and velocity, and zero allocations.

## Media engine (Tasks 5, 5b, 5c)

Built for low resources and a clean picture.

- **Video:** hardware decode (H.264 on Pi 3/4, HEVC on Pi 5) through GStreamer, frames kept as dmabufs.
  A full-screen video with nothing over it goes straight to a DRM overlay plane: no GPU work and exact
  pixels. Under glass or animation it is composited as a texture, without copying.
- **Timing:** frames are shown by timestamp against vsync. 24, 25 and 30 fps content keeps an even
  cadence, with an optional HDMI switch to 50 Hz for 25 fps content. UI work never drops a video frame.
- **Seamless playlists:** the next item is prerolled while the current one plays, so cuts are gapless and
  crossfades go slide over slide.
- **Picture:** correct BT.709 colour and limited-to-full range; one scaling step at most (1:1 when content
  matches the panel); a high-quality scaling filter where the GPU allows; dithering against banding on
  8-bit gradients; images colour-managed to sRGB, with EXIF orientation.
- **Images:** decoded off-thread straight to the display size (libjpeg-turbo DCT scaling, PNG, WebP),
  uploaded to the GPU in slices so no frame spikes, kept in an LRU texture cache under a budget per board.
- **Resources:** memory budgets per board (Pi 3: content process 96 MB or less); a stall watchdog that
  reopens a stuck clip once at 720p; decode and frame statistics in the journal.
- **Tests:** fake sources for pipeline logic; colour-bar and gradient goldens for range and banding; a
  24-hour soak.

## Developer experience

The bar: a new developer adds a screen by writing one short file, sees it in a window in seconds, and
an agent can check it without a TV.

- **Declarative UI in plain C++.** Screens are functions that return a view tree, built from
  aggregates with designated initialisers; state is observable values. No macros, no code
  generation. A setup step reads like this:

  ```cpp
  View regionStep(Setup& s) {
    return Stage{
        .title = "Where is this display?",
        .choices = s.regions | to<Choice>([&](auto& r) { return Choice{r.name, [&] { s.pick(r); }}; }),
    };
  }
  ```

- **One screen registry.** Every screen and overlay registers an id (`setup.region`, `home`,
  `content.menu-board`) and its sample states (fixtures). The window, tests and preview all use it, so
  a new screen is previewable and testable as soon as it's registered.
- **One command each:** `cmake --workflow dev` builds and opens the window against a fake nexiqd;
  `cmake --workflow test` runs unit and golden tests; `shell/tools/preview` renders.
- **Comments only for why.** Code says what it does through names and small functions. A comment is
  for a reason that isn't visible in the code; hardware lessons go in `shell/AGENTS.md`, not in code.
  clang-format and clang-tidy are enforced in CI, so style isn't a review topic.
- **Flat module layout:** `core/` (layers, animation, focus), `render/`, `text/`, `media/`,
  `platform/` (drm, window, headless, input), `daemon/` (nexiqd client), `ui/` (kit), `screens/`,
  `content/`, `preview/`. Each module has a single header that describes its public types.

## Agent-ready preview (the editor comes later)

A contract any agent can drive, defined in `protocol/shell-preview/` (schema + fixtures, additive only,
like the rest of `protocol/`):

- **`nexiq-preview render`**: takes a scene (screen id, state fixture or inline JSON, focused item,
  time in ms, size, board profile `pi3 | pi5 | cm5`, light/reduced motion) and writes a PNG plus a
  layer tree in JSON (ids, bounds, text, colours, focus, which layers animate). Deterministic: the
  same input gives the same bytes.
- **`nexiq-preview serve`**: a local HTTP JSON API with the same calls plus a session: list screens
  and fixtures, render, press a key, advance time, read the tree. An agent iterates with `curl`.
- **MCP adapter**: the same calls as MCP tools, so Claude, ChatGPT and other MCP clients can connect.
- **`shell/PREVIEW.md`**: how an agent previews, edits a screen and checks the result; linked from
  `AGENTS.md`. The future editor builds on this API.

## Versions

- **NEXIQ OS 0** = all `0.x` releases. A branch `os-0` is cut from the last 0.x release; it takes
  security and field fixes only, until the fleet has moved.
- **NEXIQ OS 1** = `1.0.0` and later on `main`. Major *N* is "NEXIQ OS *N*"; minor and patch updates
  within a major are ordinary OTAs.
- The version stays semver in `/etc/os-release` and the RAUC manifest (`min-bundle-version` stops an
  OS 1 box going back to 0.x). `os-release` adds `NEXIQ_OS_MAJOR` and `PRETTY_NAME="NEXIQ OS 1"`.
- A 0.x → 1.0.0 update is a normal A/B OTA. If OS 1 fails the health gate, RAUC boots the OS 0
  slot again, so no Flutter fallback is needed inside OS 1 images.

## Dependency graph

```
ADRs + spec (0)
  └─ Display bring-up (1) ── Desktop + headless backends (2)
       ├─ Layers + animation (3) ─┐
       ├─ Text (4) ───────────────┤
       └─ Video zero copy (5) ────┤  ← Checkpoint 1: go / no-go on a Pi 3
  Declarative UI + screen registry (6) ── Preview render CLI (7)
  Boot takeover (8) ── nexiqd client (9) ── Input + focus (10)
                                  ▼  ← Checkpoint 2: boots like an OS, previews on a laptop
  UI kit (11) ── tvOS focus + materials (12)
       ├─ Setup (13, 14)  ├─ Home + strip + Settings → Home (15)  ├─ Settings, Update, Power (19, 20)
  Content process + surfaces (16)
       └─ Playlist (17) ── Layouts + video (18) ── Menu board (21, 22) ── Faces (23)
  Preview serve + MCP (24)
                                  ▼  ← Checkpoint 3: parity
  OS 1 versioning (25) ── Release 1.0.0, remove OS 0 stack from main (26)
```

Tasks 13–15 and 19–23 depend only on 11–12 (and 16 for content); they can run in parallel.

## Tasks

### Phase 0 — Decide

- [x] **Task 0: ADRs and spec.** ADR 0025 (shell, processes, renderer, the focus rule), ADR 0026 (OS
  majors, `os-0` branch, upgrade and rollback), and the spec: screen inventory, Home and control-strip
  mockups, the preview contract, the parity bar (golden tolerance: at most 1% of pixels off by more than
  8/255). *Accept:* both ADRs in `docs/adr/README.md`; owner signs off on the mockups. *Size:* S.

### Phase 1 — Prove the risk, and the dev loop

- [ ] **Task 1: Display bring-up.** `shell/` CMake project; DRM master, atomic modeset, GBM + EGL,
  vsync flips, the canvas gradient, `frame stats` in the journal. *Accept:* Pi 3 holds 60 fps, p90 <
  16.6 ms for 10 min. *Size:* M.
- [ ] **Task 2: Desktop and headless backends.** SDL3 window on macOS/Linux; EGL surfaceless +
  llvmpipe for tests. *Accept:* `cmake --workflow dev` opens the gradient on a Mac; headless golden
  passes in Docker amd64. *Size:* S.
- [x] **Task 3: Layers and animation.** Transform, opacity, radius, shadow, clip; per-layer cache,
  redrawn only when dirty; `TvMotion` curves and springs. *Accept:* animating one layer redraws no
  other (counted in a test); curve tests. *Size:* M.
- [x] **Task 3b: Animation engine.** As described above. *Accept:* the budget and tests named there. *Size:* M.
- [x] **Task 5b: Media engine, images.** Decode to size, sliced upload, LRU cache, colour management.
  *Accept:* no frame over 16.6 ms while a 4K JPEG loads on a Pi 3; colour goldens. *Size:* M.
- [~] **Task 5c: Media engine, playlists.** Preroll, gapless cuts, crossfades, cadence and the optional
  50 Hz switch, overlay-plane scanout. *Accept:* a mixed playlist plays on a Pi 3 with no dropped frames
  at transitions for an hour. *Size:* M.
- [x] **Task 4: Text.** HarfBuzz, Inter, atlas, wrapping, ellipsis. *Accept:* a TvStage title within
  1 px of the Flutter goldens' text bounds. *Size:* M.
- [~] **Task 5: Video, zero copy.** *Accept:* Pi 3: cached 1080p H.264 at 720p for 30 min, no stalls;
  frozen pipeline reopened once at 720p. Pi 5: 1080p HEVC. *Size:* M.

**Checkpoint 1 — go / no-go (human review).** A Pi 3 shows text, an animated layer and video at 60 fps;
the same scene opens in a window on a Mac. If the Pi misses, decide: fix, or Qt 6 Quick.

### Phase 2 — Boot like an OS; write screens like an app

- [x] **Task 6: Declarative UI and screen registry.** Views, observable state, screen ids, fixtures.
  *Accept:* a sample screen is under 30 lines; it opens in the window and renders in a test by id. *Size:* M.
- [x] **Task 7: Preview render CLI.** `nexiq-preview render` and the scene and layer-tree schemas in
  `protocol/shell-preview/` with fixtures. *Accept:* two runs give identical bytes; schema validated in
  a test; `shell/PREVIEW.md` first version. *Size:* M.
- [~] **Task 8: Boot takeover.** Early-boot unit started when the DRM device appears; plane taken over
  from the firmware framebuffer; the U-Boot still regenerated with the mark and the activity
  indicator's first frame (no bar), and the shell turning the indicator from that frame; `quiet`, no
  fbcon, no logo; reboot and shutdown held to the end; `nexiq-splash` left out of OS 1 images.
  *Accept:* a high-speed video of a Pi 3 boot has no black frame or text, and the indicator never jumps;
  `os/tests/run-all.sh` passes. *Size:* M.
- [x] **Task 9: nexiqd client.** HTTP + SSE that starts before nexiqd and reconnects; State, Program,
  Command, OtaStatus, AboutInfo, LinkStatus; `frame`, `setup`, `pop`, `power`, `network-setup`.
  *Accept:* parses the Dart model tests' fixtures and `protocol/`'s; `POST /v1/player/frame` once past
  boot, so the OTA health gate keeps the image. *Size:* M.
- [x] **Task 10: Input and focus engine.** evdev + xkbcommon, remote commands, system keys; geometric
  focus with groups that remember their last item. *Accept:* focus-graph tests (grid, list, row,
  unreachable, memory); a press reaches the UI within a frame. *Size:* M.

**Checkpoint 2.** A Pi 3 OS 1 image boots without a seam into a test screen whose focus moves from the
phone remote, and takes an OTA. The same screen opens on a laptop and renders through `nexiq-preview`.

### Phase 3 — System UI

- [x] **Task 11: UI kit.** Stage, page switching, activity bar, low-power pill, the mark. *Accept:*
  goldens within tolerance of today's. *Size:* M.
- [~] **Task 12: tvOS focus look and materials.** Rows, buttons, fields, tiles; lift, shadow, tilt,
  sheen, springs; backdrop blur; reduced motion falls back to today's fade. *Accept:* Pi 3 at 60 fps;
  focused and unfocused text as sharp as Flutter's (panel photos reviewed by the owner). *Size:* M.
- [x] **Task 13: Setup Assistant, part 1.** Region, language, name, sign in later, welcome; the boot
  mark settles into it. *Accept:* `setup` bodies match the Dart flow's against a fake nexiqd. *Size:* M.
- [~] **Task 14: Setup Assistant, part 2.** Pairing panel, QR, nearby mark, network, `LinkGrace`.
  *Accept:* `pairing` and `setup_network` goldens; BLE setup from the app on a Pi 3. *Size:* M.
- [x] **Task 15: Home, control strip and Settings → Home.** Top shelf, tiles, Menu → strip, Home →
  Home; Settings → Home: show Home, show top shelf. The two preferences are an additive field in
  `protocol/player-openapi.yaml` (fixture, schema, daemon `playerapi`, model test). *Accept:* a set-up box
  goes from power-on to content with no stop on Home; the strip opens within a frame budget while
  content plays; with Home hidden, Home and Menu open the strip. *Size:* M.
- [ ] **Task 15b: Home preferences from the cloud and apps.** An additive display-settings field in
  the devicewire manifest (schema, fixture, Go types), applied by nexiqd over the local value; the
  admin web and the mobile app set it per screen. *Accept:* changing it in the app reaches a Pi 3 within
  one manifest fetch; a screen with no cloud value keeps its local one; all areas' checks pass. *Size:* M.

### Phase 4 — Content

- [~] **Task 16: Content process and surfaces.** `nexiq-content` draws into dmabufs the shell
  composites; restarted by the shell with a quiet "Restarting content" notice. *Accept:* killing it
  mid-video leaves Home, notices and the remote working; content is back within 3 s. *Size:* M.
- [~] **Task 17: Playlist and empty content.** Images decoded to width and preloaded, slide-over-slide
  crossfade, "Updating content", empty content, proof of play. *Accept:* no frame over 33 ms at a slide
  change on a Pi 3; plays to `/v1/player/pop` match the Dart player's. *Size:* M.
- [x] **Task 18: Layouts and video zones.** *Accept:* program fixtures render to goldens. *Size:* M.

### Phase 5 — System screens

- [x] **Task 19: Settings and About.** About shows "NEXIQ OS 1" and the full version. *Accept:*
  `settings_*` cases ported. *Size:* M.
- [x] **Task 20: Software Update, power, notices, sleep.** *Accept:* `ota_screen`, `power_screen`,
  `update_note` cases ported, words unchanged; an update's reboot shows the update screen down and
  the boot animation up; DPMS off and wake on any key. *Size:* M.

### Phase 6 — Menu board and faces

- [x] **Task 21: Menu board, part 1.** Sections, headings, cards, products, cut-outs, frames, prices,
  photos, board art, looks. *Accept:* `menu_board_design.png`, `menu_board_paint.png` parity. *Size:* L,
  split if it passes 5 files.
- [x] **Task 22: Menu board, part 2.** Paged products and enter animations on their own layers. *Size:* M.
- [x] **Task 23: Clock and weather faces.** *Accept:* goldens; one layer redrawn per tick. *Size:* S.

### Phase 7 — Preview for agents

- [x] **Task 24: Preview serve and MCP.** `nexiq-preview serve` (sessions, keys, time, tree) and the
  MCP adapter; on development images the server also runs on the device, on the LAN behind a token
  shown in the journal and on About, rendering the real panel. *Accept:* an agent with only `curl` walks
  the Setup Assistant and gets a PNG for each step; the same walk works from an MCP client and against a
  development Pi 3; a release image has no preview binary; `shell/PREVIEW.md` complete. *Size:* M.

**Checkpoint 3 — parity (human review).** Every Flutter test has a native equivalent or a recorded
reason; every screen is in the registry with fixtures; 24 h soak on a Pi 3 and a Pi 5; memory flat;
power-on to content faster than OS 0 (both measured). Pi Zero 2 W measured against its budget (shell +
content under 160 MB resident): in OS 1 if it fits, recorded as staying on OS 0 if not.

### Phase 8 — Release NEXIQ OS 1

- [ ] **Task 25: Versioning.** `NEXIQ_OS_MAJOR` and `PRETTY_NAME` in `os-release`; build scripts accept
  1.x; the `os-0` branch cut and documented; admin and mobile show "NEXIQ OS *N*" next to the version.
  *Accept:* a Pi 3 on 0.x takes 1.0.0-rc by OTA; a deliberately failing rc rolls back to 0.x; 1.x
  refuses a 0.x bundle. *Size:* M.
- [ ] **Task 26: Release 1.0.0 and remove OS 0's stack from `main`.** Remove `player/`,
  `nexiq-flutter-pi`, `nexiq-flutter-engine-bin`, `host-flutter-sdk-bin` use and `nexiq-splash`
  (they live on in `os-0`). `shell/AGENTS.md` carries the drawing rules, the focus rule and the TV's
  words; update the root `AGENTS.md` (areas, checks table), `os/AGENTS.md`, runbooks, go/no-go and the
  threat model (the shell is a privileged process: DRM master and raw input; the surface socket and
  the preview server are new boundaries, the preview server bound to localhost and never on images).
  *Accept:* `os/tests/run-all.sh` passes; image size and build time drop. *Size:* M.

## Risks and mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| Taking the display from the firmware framebuffer without a black frame | High | Task 8 early; the splash already does it on fbdev |
| Zero-copy video on VC4 outside flutter-pi's patched path | High | Task 5 first; flutter-pi's patches show what VC4 needs; Checkpoint 1 |
| dmabufs shared between processes on VC4 | Med | Task 16 after the in-process path works |
| A renderer and shell is a long road | High | Only what the screens use; screens in parallel after Task 12; Qt fallback |
| The declarative layer grows into a framework | Med | Only what screens need; a sample screen stays under 30 lines (Task 6) |
| Text differs from Flutter's | Med | Hinting off as Skia does; agreed tolerance; panel photos |
| A privileged C++ process parsing input | Med | ASan/UBSan; fuzz SSE, JSON and surface parsers; threat model |
| Fleet split between OS 0 and OS 1 | Med | `os-0` fixes only; OTA 0 → 1 with rollback proven in Task 25 |

## Open questions

None open. Owner answers of 2026-10-22 are decisions 5–7 above.

## Status and deviations

- **Task 0 (2026-10-22): drafted, awaiting owner sign-off.** ADR 0025 and ADR 0026 (Proposed, listed
  in `docs/adr/README.md`); spec `docs/superpowers/specs/2026-10-22-nexiq-os-1-design.md`; mockups
  https://claude.ai/artifact/4fVv8MprvuCZzteE1CmCG9 (Home, control strip, boot sequence,
  Settings → Home, About, focus look, twelve Setup Assistant screens). Owner review moved the system
  UI to frosted glass over full-screen content (Home, strip, Settings, About) and setup to a glass
  sheet on a dark colour field. Owner signed off; ADRs Accepted; committed (`7561654`).
- **Tasks 1 and 2 (2026-10-22): code done, Pi 3 check open.** `shell/` CMake project with three displays
  (`drm`, `window` on SDL3, `headless` on EGL surfaceless), the system background in GLES 2 with dither,
  and `frame stats` lines in OS 0's format. Mac window runs and logs stats; Linux headless tests pass
  under ASan/UBSan (GPU output matches the reference within 2 levels); the `device` preset builds the DRM
  backend without warnings. Deviations: (1) legacy KMS (`drmModeSetCrtc` + page flips) for bring-up;
  atomic modesetting arrives with planes in Task 5c. (2) Task 1 draws the approved graphite background,
  not OS 0's light canvas. (3) The headless golden compares against the reference function instead of
  a stored PNG, so it holds on any architecture. Open: Task 1's acceptance on a Pi 3 (60 fps, p90 under
  16.6 ms for 10 minutes), which needs the device preset built in Buildroot (Task 8) or by hand.
  Follow-up fix (`688b1f4`): framebuffers with modifiers (Pi 4 and 5), DRM master check, flip timeout;
  `shell/AGENTS.md` has the steps to try it on Raspberry Pi OS.
- **Task 3 (2026-10-22): done.** `Layer` tree in design pixels (720 high) with frame, opacity, scale,
  3D tilt, radius, fill, shadow, content and clipping; `Compositor` redraws dirty caches deepest first,
  then composites; `Painter` draws SDF rounded rectangles, shadows and textures in premultiplied alpha.
  Headless tests: corners and antialiased edges, opacity and scale, cached content equal to a direct
  fill, clipping, and redraw counts (moving a layer redraws nothing; invalidating redraws only that
  layer; a change inside a clip redraws only the clip). The shell draws only when something changed
  (`--every-frame` to measure). Deviations: (1) curves and springs move to Task 3b with the animation
  engine. (2) Clipping draws the clipped subtree into the clip's cache rather than using the stencil.
  (3) Fragment shaders now default to `mediump`, with `HIGHP` where precision matters.
- **Task 3b (2026-10-22): done.** `Animator` with implicit animation (properties set inside
  `animate()` move), cubic-Bézier tweens, closed-form springs (response and damping ratio), keyframes,
  delays for sequences, completion callbacks, reduced motion, and `tv_motion` presets matching OS 0.
  Retargeting starts from the current value and velocity; a destroyed layer cancels its animations.
  `FrameClock` evaluates each frame at the time it will show (learned from page flips). Tests use a fake
  60 Hz clock: curves, spring derivatives, retarget continuity, sequences, keyframes, reduced motion,
  zero allocations per frame with 500 animations, and the budget (42 µs a frame for 500 properties on
  an M-series Mac in Debug; the Pi 3 figure comes with Checkpoint 1). The demo row now moves focus
  every 1.5 s on the focus spring. Deviations: channels are a flat pool of plain structs (array of
  structs, not struct of arrays), which measured well within budget; keyframes hold up to 8 values.
- **Task 4 (2026-10-22): done.** `Fonts` with Inter Regular and Medium bundled in `shell/assets`
  (OFL), HarfBuzz shaping at the font's own units (size-independent, unhinted), FreeType rendering
  without hinting at quarter-pixel positions into a 1024² alpha atlas, wrapping at spaces (long words
  by glyph), newlines, alignment, tracking, and an ellipsis past `max_lines`. Tests: layout rules on
  every platform, and a GPU check that drawn ink falls inside the measured box. The demo tiles carry
  labels drawn at the focused size. Deviation: the acceptance "within 1 px of the Flutter goldens' text
  bounds" moves to Task 11, where the kit's goldens are compared with today's; this task checks ink
  against its own measurement.
- **Task 5b (2026-10-22): done.** `decode_picture` decodes JPEG (libjpeg-turbo, scaled in the DCT,
  accurate IDCT, CMYK), PNG and WebP (scaled in the decoder) to the box it is shown in, cover or contain;
  applies EXIF orientation and embedded ICC profiles to sRGB (lcms2); and finishes with one area
  filter in linear light with premultiplied alpha. `Images` decodes on a worker thread, uploads a slice
  of rows a frame under a byte budget, and keeps an LRU cache under a memory budget that never drops a
  texture still on screen. Layers show a picture with `set_image`. Tests (generated fixtures, no
  binaries): sizes, cover and contain crops, small pictures kept, orientation, Display P3 to sRGB,
  linear-light averaging (a 1 px checkerboard halves to 188, not 128), premultiplied alpha, junk
  rejected, sliced upload and eviction on the GPU, pictures upright. Open: the Pi 3 acceptance (no
  frame over 16.6 ms while a 4K JPEG loads) runs with Checkpoint 1. Deviation: WebP colour profiles
  are not read (they need libwebpdemux); per-board budgets are set when the content process lands (Task 16).
- **Task 5 (2026-10-22): code done, Pi and Linux checks open.** `VideoSource` plays a file through
  `uridecodebin` (video only), then `v4l2convert` dmabufs where the Pi's ISP is present or
  `videoconvert ! videoscale` elsewhere, fitted inside the board's cap with square pixels (720p on a Pi 3
  or Zero 2 W, as OS 0). Frames are pulled without the sink's clock and shown by running time at the
  display time the frame clock predicts (`due_frame`: newest due frame, late ones skipped).
  `VideoTexture` imports a dmabuf frame as an EGLImage once per buffer (no copy) and uploads anything
  else. `Video` reopens a clip whose picture stops for 3 s once, at 720p. `--video` loops a clip under
  the demo. Mac: tests pass (cadence 3:2 for film on 60 Hz, a clip plays to its end at its own shape,
  a missing file fails) and the window plays H.264 under the glass tiles. Open: the Linux and GPU suite
  (Docker stopped working when the Mac's disk filled), and the Pi 3 and Pi 5 acceptance runs.
- **Task 5c (2026-10-22): code done, overlay planes and Pi checks open.** `Playlist` plays items in
  order on a stage layer through a `Media` interface (pictures from `Images`, clips from `Video`). The
  next item is prepared two seconds before the current one ends (a clip paused on its first frame), so a
  cut is gapless and only near the end do two decoders overlap; a crossfade lays the next slide over the
  current one, which stays solid; a failing item is skipped. `matching_refresh` picks 50 Hz for 25 and
  50 fps and 24 Hz for film when the panel offers them, and the DRM display switches mode on the next
  frame (`set_refresh_rate`). `--playlist folder` plays a folder under the demo. Mac: playlist tests
  with fake media (order and loop, gapless cuts, preparing late, skipping, crossfade, safe teardown
  mid-fade) and refresh matching pass; the window plays a 4K JPEG and a clip with 3 janky frames in 900.
  Deviations and open items: overlay-plane scanout needs atomic modesetting and moves to after
  Checkpoint 1, where a Pi can verify it; the refresh switch is in place but not yet wired to content
  (Task 17); the DRM changes are not yet compiled (Docker is down until the disk has space).
- **Owner review of the media engine (2026-10-22):** lag, soft pictures, and the demo row looked like a
  looping menu. Fixed: playing media draws every refresh (the idle sleep showed frames late); clips are
  decoded up to the panel's size (a Pi 3 still at 720p) with a Lanczos scaler off the Pi; pictures are
  decoded for the panel as it is when prepared; content plays full screen with nothing over it, and the
  tile row is only a test pattern behind `--demo`.
- **Linux checks (2026-10-22):** Docker back after a restart; the full suite (69 tests, GPU goldens,
  video decode, ASan/UBSan) passes and the `device` build, DRM refresh switching included, compiles
  without warnings. Owner tested on the Mac and moves on; the Pi runs come once the OS work is done, so
  Checkpoint 1's Pi measurements are folded into Checkpoint 2.
- **Task 6 (2026-10-22): done.** `View` (one aggregate: size as number, `fit` or `fill`; column, row or
  overlay; gap, padding, alignment; fill, corners, shadow, opacity, scale; text; image; children),
  `lay_out`, and `Tree`, which reconciles a view with layers by id or position, animates changes to
  existing layers on the focus spring, places new ones at once, and loads pictures as they arrive.
  `Screens` registry with typed states read from JSON fixtures (nlohmann/json); screens are listed in
  `screens/all.cpp`, no static registration. The sample screen's view is 16 lines. `--screen`,
  `--fixture` and `--screens` in the shell. Tests: layout, layer reuse and order, animated changes,
  every fixture of every screen lays out, the sample rendered by id (headless). Found and fixed on the
  way: a layer kept a pointer to an animator that had gone. Deviation: `-Wmissing-field-initializers`
  is off, since GCC warns on every designated initialiser that leaves fields out.
- **Task 7 (2026-10-22): done.** `protocol/shell-preview/` with the scene and layer-tree schemas and
  fixtures; `nexiq-preview list` and `render` (scene file, stdin or flags; PNG plus tree). It renders
  offscreen into a framebuffer, headless on Linux and in a hidden window on a Mac, waits for pictures,
  and advances a fake clock to `time_ms`. Tests: fixtures and real output validated against the
  schemas (a small checker for the keywords the contract uses), the same scene gives the same bytes
  twice, unknown screens and fixtures are clear errors. `shell/PREVIEW.md` first version. The Linux
  build image now mounts the whole repository. Deviations: `focus` is recorded in the tree, not yet
  drawn (Tasks 10 and 12); `board` is recorded for now and limits video once content previews (Task 18).
  The device preset leaves `nexiq-preview` out; development images get it with Task 24.
- **Task 8 (2026-10-22): built and statically tested; the Pi boot film is open.** OS 1 boards
  (`rpi3_64_os1`, `rpizero2w_64_os1`, `rpi4_64_os1`, `rpi5_os1`) are the common and board fragments plus
  `nexiq_os1.fragment` (no Flutter, player or `nexiq-splash`; `nexiq-shell` instead); defconfigs
  generated and stamped. The `nexiq-shell` package builds `shell/` with the device options; its unit
  starts from udev when a DRM device appears (and from sysinit), runs `--screen boot --hold-on-exit`,
  and restarts. Post-build enables it; post-image gives U-Boot the shell's own first frame as
  `splash.bmp` and no bar steps. In the shell: the `boot` screen from the approved mockup (mark, ring,
  "Powered by"), an arc primitive, repeating animations for the ring, a first frame that waits for its
  pictures, and `--hold-on-exit`. `os/tests/run-all.sh` passes (917 assertions, with `pkg-shell.sh`).
  Deviations: the kernel's quiet command line and deferred fbcon take-over are kept instead of
  removing fbcon (the console framebuffer is what holds the last frame); the splash is 1920x1080
  centred, as OS 0's was. Open: an OS 1 image built end to end and the high-speed boot film on a Pi 3.
- **Task 9 (2026-10-22): done.** `DaemonClient` follows `/v1/player/events` with libcurl on its own
  thread, from before nexiqd is up, and reconnects with backoff when the stream ends or is silent for
  45 s (three keepalives); posts go out on a second thread, `frame` and the user's choices until
  accepted. `SseParser` (chunk-proof, comments, multi-line data, CR LF) and models for State (setup,
  pairing, about, OTA, Bluetooth), Program and Command, which ignore unknown fields. Shared samples in
  `protocol/player-fixtures/`. The shell connects on a panel and posts `frame` after its first frame,
  so the OS health gate can keep an update. Tests: the parser whole and byte by byte, every fixture,
  and the client against a fake nexiqd (follow, reconnect, start before it, retry until accepted).
  Deviation: the Dart tests' samples were inline, so the shared fixtures are new rather than ported;
  the model is `ContentProgram`, since `Program` is the shader class.
- **Task 10 (2026-10-22): done.** Keys from evdev (every keyboard and remote under `/dev/input`, hot
  plug through inotify, auto-repeat), from nexiqd's `key` command (the phone remote) and from the
  window; an idle shell waits on the input devices, so a press is drawn in the next frame. `Focus`
  moves to the nearest item in the pressed direction, weighing distance off the line twice, and a row
  or list it enters gives back its last item. Screens mark `.focusable` nodes and read the focused id
  from their state. Tests: grid, edges, list and row, in-line preference, unreachable items, memory,
  persistence across renders, key names and codes, focusables from a laid-out tree. Deviation: typed
  text through xkbcommon waits for the on-screen keyboard's screen (Task 13); `player-openapi.yaml`
  still lists no `key` command, though nexiqd sends one and both players read it.
- **Tasks 11 and 12 (2026-10-22): kit and materials done; the Pi and panel-photo checks are open.**
  `ui/kit.h` turns the approved mockups into pieces: type styles, the Setup glass sheet, the Settings
  panel, gradient glass tiles, pills, Settings rows, Setup choice rows, the ring, progress dots, the
  status bar, icon tiles, the busy pill (bottom right), the low-power pill, the mark, hints, and
  `stage` for a whole Setup step. `ScreenHost` puts screens up and switches pages (the old one leaves
  left, the new one arrives from the right, as TvPageSwitcher), keeps each page's focus, tilts a tile
  up to 6° toward the press and lets it settle, and sends a sheen across what took focus once.
  Materials: backdrop blur (copied from what is drawn, blurred at a quarter size in two separable
  Gaussian passes, drawn back inside the shape with more saturation), linear gradients at CSS angles,
  and hairline borders; RGB copies, since a panel's framebuffer has no alpha. Focused items are drawn at
  their focused size; reduced motion keeps one size with no tilt or sheen. Inter SemiBold (4.1, OFL)
  for the mockups' weight 600; 22 line icons from the mockups in `assets/icons`, drawn by nanosvg
  (vendored, zlib). Views gained CSS-like absolute offsets in overlays, `fill_to`, `backdrop`,
  `border`, `clips`, `icon` and `raster_scale`. `kit` is a sampler screen. Tests: blur, gradients and
  borders on the GPU; page switches, focus, tilt, sheen, reduced motion and teardown in the host.
  Deviations: the acceptance against Flutter's goldens is replaced by the mockups, which the owner
  approved as the new look; the glass refreshes its blur every frame (the Pi 3's few-times-a-second
  refresh over video comes with content in Task 16); the inner top highlight of the glass is left out.
- **Tasks 13 and 14 (2026-10-22): done in code; BLE setup on a Pi 3 is open.** `Setup` holds OS 0's
  flow (paths, steps, the update step only when offered, Back and Home), words and messages, follows
  nexiqd's state, and saves region, language, name and done; it raises the setup network for device
  setup and records Download or Later. Ten `setup.*` screens draw the twelve mockups: Bring Your Phone
  Close (pulsing ripples), the code in glass tiles, All Set, the chooser, Region and Language (a list
  around the focused item, fading with distance), the setup network with a real QR code (nayuki's
  generator, vendored, MIT), Waiting for and Connected to Wi-Fi, Update Available with its changelog,
  Name with the on-screen keyboard and suggestions, Add This Display with code and QR, and Welcome.
  `LinkGrace` holds "No internet" back for 30 s as OS 0 did. `App` shows boot until nexiqd's first
  state, then setup or content; `content.empty` (from Task 17's list) shows the code or how to assign a
  playlist. `FakeDaemon` and `--fake-daemon` walk it all in a window. The preview now renders through
  `ScreenHost`, so focus and `initial_focus` behave as on a TV. Tests: the Dart flow tests ported,
  nearby, confirm and claimed, every path's saves, the keyboard, the changelog, link messages, and the
  whole manual walk through the app. Deviations: the setup status line no longer shows the link
  message (the mockups show progress there; messages stay in the words); the All Set glow is white
  where the mockup's is green; typing on a physical keyboard is left for later.
- **Task 15 (2026-10-22): done; the frame budget over content on a Pi 3 is open.** The player API's
  state carries `home` (show_home, show_top_shelf), setup can set either, and nexiqd keeps them
  (`hide_home`, `hide_top_shelf`, so older state means shown); fixture, schema and daemon tests updated
  (`198d9a7`). In the shell: `home` (header bar with name, Wi-Fi and time; the Now playing card with
  the program's name and until; the dock with a live thumbnail of what plays and the update badge),
  `strip` (six tiles: Wi-Fi, Name, Updates, Sleep, Restart, Settings), `settings.root`, and
  `settings.home` (Show Home, Show Top Shelf, Tiles, and a live preview of Home) on the shared Settings
  page layout, all from the mockups. `App` keeps content on its own host and puts these over it: Home
  opens Home (the strip when Home is off), Menu the strip, Back steps out, Sleep turns the picture off
  and any key wakes it; a set-up box goes from power-on straight to content. Tests: Home and Menu,
  Home off, Settings → Home saving through nexiqd, sleep and wake. Deviations: the Now playing progress
  bar shows only when the program says how far along it is (it doesn't yet); Network, Updates, About
  and the other Settings rows open Settings until their pages land (Task 19); Tiles (choose and order)
  is shown but not yet editable.
- **Task 16 (2026-10-22): done in code; the 3 s recovery on a Pi 3 is open.** `nexiq-content` draws
  `ContentApp` (what plays; for now empty content) headless into three buffers and presents them over
  a private protocol (`surface/protocol.h`: buffers, present, release, configure, press; strict
  parser, fuzzed with random bytes) on a seqpacket socket with file descriptors passed alongside.
  Buffers are GPU buffers from the render node, imported by the shell as EGLImages without a copy, or
  shared memory where there is no render node (tests). `RemoteContent` spawns it with one end of the
  socket, imports, releases buffers it no longer shows, and restarts a process that stops (500 ms
  later), which the app shows as the "Restarting content" notice; notices (that one, low power) have
  their own layer. Keys reach content only when nothing is over it, and never Home or Menu. The device
  build now has the headless backend for content, without the preview. Video's dmabuf import moved to
  `render/dmabuf.h`. Tests: protocol round trips and rejections, descriptors across the socket, and the
  real content process end to end: first frame, killed, restarting notice, back. Deviation: the shell
  supervises the process itself rather than systemd, so it can say what is happening.
- **Task 17 (2026-10-22): done in code; the Pi 3 slide-change timing is open.** `ContentApp` turns the
  program into slides with OS 0's rules (`content/slides.h`: durations 1 s to 24 h, 10 s by default;
  pictures and clips play from their cached files; a signature so a new manifest with the same playlist
  doesn't start it over; `refresh` starts it over), plays them with the playlist engine (the next
  prepared ahead, crossfades slide over slide, failures skipped), shows "Updating content" for 2.4 s
  over a new program, and the empty-content screen when nothing is assigned. Every slide shown is
  recorded (started, how long, played or error, playlist, item, layout and asset) and reported to
  `/v1/player/pop` every 30 s and on the way out. Tests: slides, playable items, the signature, the
  report's shape, and the app playing a two-picture program and reporting both. Deviations: layout
  slides come with Task 18; a picture that isn't cached yet waits instead of loading over HTTP.
- **Task 18 (2026-10-22): done.** A layout (a layout target, or a layout item in a playlist) is
  expanded as OS 0 did (`content/layout.h`: each zone with its widget, cached picture or clip, or
  cached playlist inlined) and drawn by `LayoutMedia`: zones placed by percentage and stacked by z,
  each with its background colour; a picture, clip or playlist zone runs the playlist engine at the
  zone's own size (so clips play in their zone, decoded to fit it); a widget zone draws a view from the
  widget registry (text, rss and webpage labels now; clock, weather and the menu board in Tasks 21 to
  23), again each second. A lone layout stays up. The playlist engine gained fit: clips keep their
  shape (contain) and pictures fill (cover, cropped through the texture), which also stops a 4:3 clip
  being stretched full screen; slides drop their media before their layer, since a layout's zones
  live inside it. Tests: expansion, and a layout drawn by the content app with a coloured zone, a
  picture zone and a badge on top.
- **Task 19 (2026-10-22): done.** `app/settings.{h,cpp}` holds OS 0's Settings pages and words
  (General with Name, Region, Language and About; Network and Wi-Fi; Account; System with Check for
  Update, Restart and Shut Down; Software Update; Sleep Now) plus Settings › Home. Each page is data
  for one `settings.page` screen (rows in groups, with the page's icon, About's mark and version, or
  the Wi-Fi setup QR on the left); Name is `settings.name` with the Setup keyboard and Save. Back
  lands on the row that opened the page (OS 0's regression case); a region or language saves and
  steps back. About reads "Software · NEXIQ OS 1 (1.0.0)". `ScreenHost::show` takes a page key, so
  pages of one screen still push. Home and strip tiles open their page directly (Network, Updates,
  About, Display, Wi-Fi, Name). Tests port `update_note`, the About rows and the Back-focus,
  save, power and sleep cases.
- **Task 20 (2026-10-22): done.** Restarting, shutting down and every step of an update take the
  whole screen (`App::Over::busy`, no keys) on the boot look: the mark, a ring (or a bar when the step
  says how far it is) and the title, with OS 0's words at the foot (`app/update.{h,cpp}`, screen
  `power`, Boot02 to Boot06). An update takes over from installing on, and an offer or download only
  when nothing plays; while content plays, a download is a pill ("Downloading update · 42%"). An
  update's reboot shows "Restarting" with the update's words, held on the console by
  `--hold-on-exit`, and comes up through the boot screen. Sleep turns the panel off through DPMS
  (`Display::set_awake`) and draws nothing until a key (which asks nexiqd to wake) or nexiqd wakes it;
  waking sets the mode again. Tests port `otaTakesOver`, `otaDownloadLabel`, the OTA and power
  screens' cases, and the takeovers in the app.
- **Task 21 (2026-10-23): done.** `content/menu_board.{h,cpp}` ports OS 0's `menu_board.dart` as a
  view the size of its zone: designed boards (text, badge, bar, shapes, lines, pictures, a product
  card with its parts, products lists) and listed boards in sections, with every preset (list,
  deals, columns, cards), look (photo, price, name style, card, radius, density, section, alignment,
  nutrition), cut-outs, frames, offers, compare-at and sold-out prices. OS 0's sizes are in 1080-line
  pixels and convert to the 720-line design. Menu pictures are the program's cached assets
  (`media_id` to `image_path` in `expand_layout`), never fetched. The board is a menu widget; widgets
  now give a redraw key (`Widget{view, key}`), so a board draws again only when a page turns.
  Layout gained text that shrinks to its box (`TextStyle::shrink`, Flutter's FittedBox), coloured
  borders, rotation, contain-fit pictures, and half a pixel of slack when measuring text (a box built
  from its words' width wrapped the last letter: "NEW" showed "NE"). Parity: the goldens use Ahem
  blocks, so `tests/menu_board_test.cpp` checks the golden's boxes (bar, card, title) and paints
  `menu_board_paint.png`'s shape on the GPU; `nexiq-preview render --screen menu --fixture
  default|paint|list|cards|deals|columns|paged` shows each. Deviations: a card part's polygon outline
  draws as its rectangle, shadows are black with no x offset, and bold weights draw semibold (Inter
  Bold is not shipped). Paging is there (by time); its page and enter animations are Task 22.
- **Task 22 (2026-10-23): done.** A board's pieces arrive as designed (OS 0's `_Enter`: fade, rise
  28 px, pop from 0.86; delay, duration and ease clamped as there): a view's `enter`, which `Tree`
  plays on the node's own layer the first time it appears and never again on a redraw. Paged
  products turn pages with time; for 450 ms after a turn the board holds both pages, the old fading
  out and the new arriving (fade, or slide from 12% across), then draws once more without the old
  one: OS 0's AnimatedSwitcher with no frame-by-frame redraws. The first page is simply there, as in
  OS 0. Tests: the enter values, `Tree` playing an entrance once, and a page turn.
- **Task 23 (2026-10-23): done.** `content/faces.{h,cpp}` ports OS 0's clock and weather cards:
  sizes, words and layout as there, and Material 3 colours from a table of `ColorScheme.fromSeed`
  roles for each seed the cards use (computed with the Material colour utilities at the version
  Flutter 3.29 pins, 0.11.1, rather than porting HCT). The clock's analog face is one painted layer;
  the card's blobs are cut to its corners on a layer of their own, so a tick redraws the hands only
  (a GPU test checks that nothing else is dirty). `content/weather.{h,cpp}` asks Open-Meteo as OS 0
  did, on its own thread, every ten minutes, keeping the last answer when a refresh fails; widgets
  redraw on a new answer. New filled weather glyphs (`assets/icons/weather-*.svg`), and `breathe` on
  views for the glyph's slow swell. Previews: `--screen clock|weather` with fixtures for times of day,
  skies, updating and errors; they never touch the network. Deviations: the glyph sits inside the
  card (OS 0 let it run off the edge, which here would mean clipping a breathing layer and redrawing
  the card every frame), and the blobs don't drift. The weather service is in the threat model (6b).
  Check on the device that the image's libcurl has TLS (Buildroot's default backend is OpenSSL).
- **Task 24 (2026-10-23): done, but for the run on a development Pi 3.** `preview/session.h` keeps a screen, or the whole
  TV (the real `App` and `ContentApp` on a `FakeDaemon`), between calls; `render` is a one-call
  session, so scenes still give the same bytes. `preview/http.h` is a small one-client HTTP server run
  from the loop that owns GL; `preview/api.h` maps the calls to sessions (eight at most), with an
  optional bearer token; `preview/mcp.h` offers the same as MCP tools over stdio, answered in process
  or sent to a server (`--remote`). `nexiq-preview serve` listens on 127.0.0.1, and needs a token
  elsewhere. A session's tree carries the page on screen as its scene, so it renders on its own.
  On a development image the shell runs with `--preview-port 8091` (post-build's drop-in; release
  images lose it and `nexiq-preview`, both tested): the same API with one session, `panel`, that is
  the screen, served between frames from the frame just drawn; the token is new each start, in the
  journal and on Settings › About. The device preset and package now build `nexiq-preview`. Checked:
  a `curl`-only walk through the Setup Assistant (a PNG a step) on the Mac, the same walk in a test,
  and MCP `--remote` driving a headless `nexiq-shell` in the Linux image. Threat model 6c. Open: the
  same against a development Pi 3. Found on the way: a range-for over a temporary JSON (ASan), and a
  race in `Images.UploadsInSlicesThenEvictsTheOldest` (it checked a failed decode before that thread
  had answered).
