# NEXIQ TV player — agent guide

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The Flutter app on the TV, run by flutter-pi on the Pi (no Impeller: Skia on GLES, VC4 on a Pi 3). It
talks only to nexiqd, over `protocol/player-openapi.yaml`.

## Checks

- `flutter analyze` and `flutter test`, in `ghcr.io/cirruslabs/flutter:3.29.2`:
  `docker run --rm -v "$PWD":/p -w /p ghcr.io/cirruslabs/flutter:3.29.2 bash -c "flutter pub get && flutter test"`.
- Goldens render on amd64. On an arm64 Mac, `pairing.png` and `setup_network.png` differ by 2–3 px:
  known, not your change. Delete `test/failures/` before committing.
- `dart format` what you touch.
- A contract change is additive, in `protocol/player-openapi.yaml`, with the daemon's `playerapi`
  and a model test here.

## Drawing on a Pi 3

A Pi 3 draws a 1080p page at 30–60 fps at best. Each frame logs `frame stats` (raster p50/p90) to
the journal: read them before and after a change.

- **Keep repaints local.** A running animation gets its own `RepaintBoundary`, and the page around
  it must not repaint. Check with `debugSymmetricPaintCount` in a test (`test/nearby_mark_test.dart`).
- **No full-screen `Opacity` or fades** during work, and no spinner inside one. Whole-page crossfades
  flickered and stuttered. A new playlist crossfades slide over slide; a small pill says it changed.
- **Something always moves while the box works** (updates, restart, shutdown): `TvActivityBar`, a
  running bar on its own layer. A still screen reads as hung.
- **Images:** from the cached file, decoded at the screen's width (`slideImage`), and the next slide's
  preloaded. First display otherwise costs 60–150 ms a frame.
- **Video:** see `os/AGENTS.md`. `openVideo` plays the cached file through the Pi's decoder and ISP
  (`hardwareVideoPipeline`: linear RGB, no per-frame copy, fitted inside the panel with its own
  shape: at most 720p on a Pi 3 or Zero 2 W, which dropped frames at 1080p, and 1080p elsewhere).
  A clip plays only from its cached file: flutter-pi's GStreamer has no HTTP source. A video that
  fails before it plays is tried once as a plain file. A clip whose picture stops moving is opened
  once more, at 720p. Settings stops what plays under it.
- **Vector over bitmap** for marks (`NexiqBadge`): a cached, scaled bitmap goes jagged.
- **Focus moves by fading, not scaling.** A choice keeps one size focused or not, on its own layer;
  its pill and shadow fade in and its text colour eases. Scaling blurred text and redrew the page.

## Words

The TV speaks to someone across a room: short, plain and certain. It says what's happening and how
long it takes ("Checking that everything works: about a minute"), never internal steps ("Confirming
the update started correctly"). It never claims what it can't know: it only learns of an update when
the cloud offers one, so it says updates come from the NEXIQ app, not "up to date". Don't show
"No internet" for the seconds a start takes to connect (`LinkGrace`).
