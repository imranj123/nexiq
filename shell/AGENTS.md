# NEXIQ shell — agent guide

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The system interface of NEXIQ OS 1 (ADR 0025): a native C++ process that owns the display from early
boot. Design: `docs/superpowers/specs/2026-10-22-nexiq-os-1-design.md`. Plan:
`docs/superpowers/plans/2026-10-22-nexiq-shell.md`.

## Build and check

- Mac or desktop Linux, in a window: `cmake --workflow dev`, then `build/dev/nexiq-shell`.
- Linux, headless with ASan and UBSan (CI and the GPU golden tests):
  `docker build -t nexiq-shell-build docker && docker run --rm -v "$PWD/..":/repo -w /repo/shell nexiq-shell-build cmake --workflow test`
  (the whole repository is mounted: tests read `protocol/shell-preview`).
  Use the host's own architecture. Under amd64 emulation on Apple Silicon, ASan trips over llvmpipe's
  JIT memory, which is a false alarm.
- The appliance: `cmake --preset device && cmake --build build/device` (DRM/KMS, no tests).
- `clang-format -i` what you touch (`.clang-format`). There are no warnings in a clean build: keep it so.

## Try it on a Pi

Until Buildroot packages the shell (Task 8), run it on Raspberry Pi OS Lite, 64-bit (Debian 13):

1. Build on the Mac for the Pi: `docker run --rm -v "$PWD/..":/repo -w /repo/shell nexiq-shell-build sh -c 'cmake --preset device -B build/device-arm && cmake --build build/device-arm'`.
   On an Apple Silicon Mac the image is Debian 13 arm64, so the binary runs on Raspberry Pi OS of the same release. On the Pi:
   `sudo apt install libdrm2 libgbm1 libegl1 libgles2`.
2. Copy it over: `scp build/device-arm/nexiq-shell pi@<pi>:`.
3. Nothing else may own the display. On Lite that is already so; on the desktop image
   `sudo systemctl stop lightdm` first. Run `sudo ./nexiq-shell` over SSH and read `frame stats` every
   10 s; Ctrl-C hands the console back.
4. Task 1 passes at 60 frames a second, `raster p90` under 16.6 ms and `jank 0` for 10 minutes.

## Writing code

- Names and small functions say what code does. A comment gives a reason the code can't show; hardware
  lessons go in this file, not in code.
- `Display` is the only thing that knows where frames go (`drm`, `window`, `headless`). Rendering code
  never includes a platform header.
- Shaders are GLSL ES 1.00. Desktop GL compiles them behind a prelude (`render/shader.cpp`).
- **Previews:** `nexiq-preview render --screen <id>` writes a PNG and a layer tree; `serve` keeps
  sessions (a screen, or the whole TV on a fake nexiqd) that keys and time move, and `mcp` offers the
  same as MCP tools, here or against a development screen (`--preview-port`). `shell/PREVIEW.md` is
  the guide for agents, `protocol/shell-preview/` the contract.
- **Build screens from the kit** (`ui/kit.h`): `stage` for a Setup step, `glass_sheet` and
  `glass_panel` for materials, `pill`, `list_row`, `choice_row` and `glass_tile` for things that take
  focus (they draw the focused look themselves), and `ring`, `dots`, `status_bar`, `busy_pill`,
  `low_power_pill`, `mark` and `icon`. Values come from the approved mockups; reach for raw colours and
  sizes only where the kit has no piece. `nexiq-preview render --screen kit` shows them all.
  `ScreenHost` (`ui/host.h`) puts screens up, switches pages, and tilts tiles on focus.
- Icons are SVGs in `assets/icons` (24-unit grid, drawn by nanosvg at the size shown). Glass is a
  backdrop blur (`View::backdrop`), computed at a quarter of the size.
- **Content runs in nexiq-content** on a panel (`content/main.cpp`): it draws headless into three
  buffers it shares with the shell (dmabufs from the render node, else shared memory) over the
  surface protocol (`surface/protocol.h`, a seqpacket socket). The shell's `RemoteContent` starts it,
  shows its frames on the content layer, and starts it again when it stops, with "Restarting content"
  as a notice. In a window (`--content inline`) the same `ContentApp` runs inside the shell.
- **The app** (`app/app.h`) decides what the TV shows from nexiqd's state: boot, then the Setup
  Assistant (`app/setup.h`, OS 0's steps and words, each step a `setup.*` screen), then content. Screen
  logic lives in these controllers, which return a `Page` (screen id and state) and act on OK, Back
  and Home; screens only draw. Walk it in a window with `nexiq-shell --fake-daemon
  ../protocol/player-fixtures/state-unclaimed.json` (arrows, Return, Escape; H for Home).
- **Screens** are functions from a state to a `View` (`ui/view.h`), written with designated
  initialisers in field order; `src/screens/sample.cpp` is the pattern (a state struct, its `from_json`,
  the view, and `screen<State>(id, view, fixtures)`). Add the screen to `src/screens/all.cpp`. Every
  screen has sample states (fixtures); a test lays out every fixture of every screen. Open one with
  `nexiq-shell --screen <id> --fixture <name>` (`--screens` lists them). `Tree` keeps layers in step
  with a view and animates what changed.
- The interface is a tree of `Layer`s (`ui/layer.h`) in design pixels: 720 to the screen's height,
  as in the mockups. Build it with chained setters:
  `row.add("tile").set_frame({0, 0, 200, 124}).set_radius(14).set_fill(Color::white(0.12f))`.
  Moving, scaling, fading and tilting are free; `set_content` paints once into a cache, redrawn only on
  `invalidate()` or a resize. `set_clips(true)` draws children into the cache too, so keep it off
  layers whose children animate.
- Text goes through `Fonts` (`text/text.h`): `layout` shapes and wraps (no GL, so it is cheap to measure),
  `draw` paints the layout inside a layer's content. Give a label layer `set_raster_scale` of the
  focused scale so it stays sharp when its tile grows. Fonts live in `assets/fonts` (Inter, OFL).
- Pictures go through `Images` (`media/images.h`): `get({path, box, fit})` returns null until the picture
  is decoded to that box and uploaded, then `layer.set_image(texture)`. Call `upload(bytes)` once a frame
  on the render thread; it spends at most that much on the GPU, so a 4K photo never costs a frame.
  Ask for the size the picture is shown at, in pixels, so it is shown 1:1.
- Video goes through `Video` (`media/video.h`): `update(display_time)` once a frame, then show
  `texture()` on a layer with `set_image`. `nexiq-shell --video clip.mp4` loops a clip full screen; `--demo` adds the renderer's test row of tiles
  (a test pattern, not a screen).
- **Layouts** (`content/layout.h`) place zones by percentage; a widget zone draws a view from
  `widget_for(type)` (`content/widgets.cpp`) and draws it again only when the widget's key changes
  (a clock's second, a menu board's page), never every frame. The menu board is
  `content/menu_board.cpp`, OS 0's board in OS 1's views; `nexiq-preview render --screen menu` shows
  its fixtures. A view's `enter` is how it arrives the first time it appears (played by `Tree`).
- Playlists go through `Playlist` (`media/playlist.h`) on a stage layer: it prepares the next item two
  seconds before the current one ends, so cuts are gapless. `nexiq-shell --playlist folder` plays a
  folder (pictures 8 s, clips to their end, 600 ms crossfades), full screen with nothing over it.
- **nexiqd** is reached through `DaemonClient` (`daemon/client.h`): `take()` once a frame gives the
  latest `DeviceState` and `ContentProgram` and every command; posts (`frame_shown`, `save_setup`,
  `power`, …) go out on their own thread. Models follow `protocol/player-openapi.yaml`, and the shared
  samples in `protocol/player-fixtures` are parsed in `tests/daemon_test.cpp`. On a panel the shell
  connects to `127.0.0.1:8090` by itself; elsewhere pass `--daemon <url>`.
- **Focus:** mark a node `.focusable = true` with an `id` (and a `.group` for a row or list that
  should remember its item). The shell moves focus with the tvOS rule (`ui/focus.h`) and gives the
  screen the focused id as `focus` in its state, so a screen draws focus from its state like anything
  else, and a preview's `focus` works the same way. Keys come from evdev (keyboards, IR and HDMI
  remotes), the phone (nexiqd's `key` command) and, in the window, the arrows, Return and Escape.
- Motion goes through the one `Animator` (`motion/animator.h`). Set properties inside `animate` and they
  move: `animator.animate(tv_motion::focus, [&] { tile.set_scale(1.08f); });`. Use the `tv_motion`
  presets rather than new numbers. Interrupting is safe: a new target starts from the current value and
  speed. Reduced motion is handled there too, not by screens.

## What the hardware taught us

- **The boot hands over without a seam.** U-Boot paints `assets/boot/splash-1920x1080.png`, which is
  the `boot` screen rendered by `nexiq-preview` (a test fails when they differ: regenerate it with the
  command in the failure). The shell's first frame waits until the mark is decoded, so the picture on
  the panel never changes at the hand-over; then the ring starts to turn. On the way down
  (`--hold-on-exit`) the last frame is copied to the console framebuffer, which the kernel shows once
  the shell closes the display.

- **Don't sleep between frames while media plays.** The loop slept 16 ms when nothing had changed; a
  video frame that came due during the sleep was shown up to two refreshes late, unevenly. Frame stats
  stayed clean (they time drawn frames only) while the picture juddered. Playing media now draws on
  every refresh, so each frame lands on the vsync it is due at.

- **GStreamer's GL on macOS runs on the main thread** when the window pumps events, and leaves its own
  context current: the next frame drew black. The window display makes ours current again after events.

- **A 9:16 clip needs NV12 on a Pi 3.** The decoder (`bcm2835-codec`) pads planar rows to 32 bytes and
  the ISP takes them only in 64, so a 720-wide clip (736 against 768) failed with "cannot import buffers
  from upstream" and never started; 1280 and 1080 wide fit both. In NV12 both use 32. A failed clip is
  opened again in NV12, then converted in software. Frames are asked for in widths of 16: with other
  widths VC4 copies every frame on the CPU, in the render thread.

- **`mediump` can be 16-bit.** Mesa runs it as fp16, where values over 65504 overflow to infinity. A
  dither hash on raw `gl_FragCoord` went black over a third of the screen. Keep shader inputs small
  (`mod` them) or ask for `highp` where it's needed.
  Fragment shaders default to `mediump`; mark positions and texture coordinates `HIGHP`.
- **Frame stats** log `frame stats: …` to the journal every 10 s, and once more on exit, in the same
  format as OS 0's player, so the two compare directly. `raster` includes a `glFinish`. The shell draws
  only when something changed; `--every-frame` draws every vsync for measuring.
