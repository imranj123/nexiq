# 0025 — The TV interface is part of the OS: a native shell that owns the display

Status: Accepted · Date: 2026-10-22

## Context

The screen's software today is an OS that boots and then launches an app. U-Boot paints a still,
`nexiq-splash` repaints it on `/dev/fb0`, then flutter-pi loads a Flutter bundle and takes the
display over. The seams show:

- Two programs hand the screen over, and the handover needs a progress file and careful unit ordering
  to avoid a black gap.
- flutter-pi takes seconds to draw its first frame on a Pi 3, while the splash fakes progress.
- If the app crashes, the screen is black until systemd restarts it, and nothing on screen explains it.
- Everything is one process: a bad playlist, a video pipeline stuck in GStreamer, or a slow image
  decode can take Settings, notices and the remote with it.
- Skia redraws pages on a VC4 that can barely fill 1080p at 60 fps. The rules in `player/AGENTS.md`
  (repaint boundaries, no full-screen fades, focus that never scales) are workarounds for that.
- The image carries a Flutter engine, flutter-pi with three local patches, and a host Flutter SDK in
  the build.

tvOS and Android TV don't work this way. One system process owns the display from early boot, the
system interface is drawn by it, and apps are surfaces that it composites under its own overlays.

## Decision

**NEXIQ OS 1 replaces `nexiq-splash`, flutter-pi and the Flutter player with a native C++ shell that
is part of the OS.**

- **`nexiq-shell`** starts in early boot (`DefaultDependencies=no`, when the DRM device appears),
  becomes DRM master, takes the plane over from the firmware framebuffer and continues the boot still
  as a live animation. It draws all system UI: boot, Setup Assistant, Home, control strip, Settings,
  Software Update, Power and notices. It owns input. It holds the screen through reboot and shutdown.
- **`nexiq-content`** renders the program (playlists, layouts, menu boards, video) into dmabufs that
  the shell composites. The shell restarts it if it dies; system UI keeps working meanwhile.
- **The surface protocol** between them is private: a Unix socket, buffers passed with `SCM_RIGHTS`,
  frame-done, focus and the keys the shell passes down. System keys never reach content.
- **Rendering is a layer compositor** (the Core Animation model): every piece of UI is a layer with
  a cached texture; moving, fading and scaling change only what the GPU composites. Our own thin GLES
  2.0 renderer (GLES 3 on Pi 5 and CM5) draws SDF rounded rects and shadows, gradients, textured quads
  and external-OES video. ThorVG rasterises vectors once; FreeType and HarfBuzz set text in the bundled
  Inter; libjpeg-turbo, libpng and libwebp decode images off the render thread.
- **Video stays zero copy**: GStreamer `uridecodebin` to `appsink` dmabufs imported as EGLImages, with
  `v4l2convert` to linear RGB on a Pi 3 and the 720p cap, carrying over what `os/AGENTS.md` records.
- **nexiqd and `protocol/player-openapi.yaml` stay the boundary.** The shell is a client of the same
  API; the daemon, cloud and apps don't change for it.
- **Focus moves like tvOS**: geometric directional focus; the focused item lifts, tilts and catches a
  sheen on springs. This supersedes "focus moves by fading, not scaling": a focusable layer is
  rasterised at its focused size and scaled down when unfocused, so text stays sharp. Reduced motion
  keeps today's fade.
- **Three backends**: `drm` on devices, `window` (SDL3) on developers' Macs and Linux machines,
  `headless` (EGL surfaceless, llvmpipe) for tests and the preview.
- **An agent-neutral preview** renders any registered screen, in any state, to a PNG and a JSON layer
  tree, through a CLI, a local JSON API and an MCP adapter. Its contract lives in
  `protocol/shell-preview/`. It never runs on release images.
- **Code lives in `shell/`**, built with CMake and C++20, and tested with GoogleTest and goldens
  rendered headless on amd64.

## Options considered

- **Keep Flutter, polish it.** No change to the seams, the single process or the cost of Skia on VC4.
- **Skia under our own shell.** Building Skia in Buildroot is Chromium-scale, and it would still
  redraw pages instead of compositing layers.
- **Qt 6 Quick.** A real scene graph, and the fastest route to parity. Rejected as the first choice:
  a larger image, QML instead of C++, and less control over the Pi 3 video path. **It is the fallback**
  if the Pi 3 proof (plan Checkpoint 1) fails.
- **Wayland (wlroots) between shell and content.** It's general, but with two fixed processes it adds
  weight and nothing we need. The private protocol can move to Wayland later if third-party content ever
  needs it.
- **One process.** Simpler, with no dmabuf sharing between processes on VC4. Rejected: isolation is what
  makes the box behave like an OS when content fails.

## Consequences

- One program owns the screen from the kernel to power-off, so there's no handover and no black frame
  to engineer around.
- Content failures become a notice, not a black screen.
- The image loses the Flutter engine, flutter-pi and its patches; the build loses the Flutter SDK.
- We own a renderer, a focus engine and a small UI layer. Scope is held to what the screens use, and a
  sample screen must stay under 30 lines.
- Two players exist until OS 1 ships: OS 0 is frozen for fixes on its own branch (ADR 0026).
- `nexiq-shell` is a privileged process (DRM master, raw input). The surface socket and the preview
  server are new boundaries in the threat model; parsers are fuzzed and CI runs ASan and UBSan.
- Pi Zero 2 W (512 MB) gets OS 1 if its memory budget fits with both processes; this is checked
  before release, and the board stays on OS 0 if it doesn't.
- `player/AGENTS.md`'s drawing rules and words move to `shell/AGENTS.md`, rewritten for layers.
