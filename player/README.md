# nexiq_player

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Flutter TV player for **NEXIQ Digital Signage OS**, targeting [flutter-pi](https://github.com/ardera/flutter-pi) on Raspberry Pi.

## Overview

On boot the app shows a black NEXIQ splash, then talks to `nexiqd` on `http://127.0.0.1:8090`:

| Endpoint | Method | Purpose |
|----------|--------|---------|
| `/v1/player/state` | GET | Device state, pairing info, playlist |
| `/v1/player/setup` | POST | Persist region, language, name, `done` |

If `setup_complete` is false the macOS-style Setup Assistant runs; otherwise the signage player cycles playlist items.

## Building (off-device)

```bash
cd player
flutter pub get
# Cross-compile for Pi with flutter-pi toolchain, e.g.:
# flutter build linux --release   # then copy to Pi
```

The Pi itself does **not** need the Flutter SDK — only the pre-built `app.so` bundle produced by flutter-pi.

## Low-memory notes (Raspberry Pi)

- **No Impeller** — flutter-pi uses the legacy software renderer (OpenGL ES / KMS). Do not enable Impeller flags; they are unsupported on flutter-pi.
- **Minimal dependencies** — only `http` is used; system sans-serif fonts avoid bundling font files.
- **Image caching** — `PlaylistSlide` uses `Image.network` with `gaplessPlayback` to reduce flicker; consider pre-caching assets via `nexiqd` local paths in a future revision.
- **Polling intervals** — setup polls state every 2 s; the player refreshes the playlist every 30 s to keep memory and CPU low.
- **Release builds** — always ship `--release` / optimised flutter-pi bundles; debug mode is far too heavy for Pi 3/4 class hardware.

## Project layout

```
lib/
  main.dart              # Bootstrap: splash → setup or player
  models/                # PlayerState, Playlist
  services/daemon.dart   # nexiqd HTTP client
  screens/               # Splash, Setup, Player
  widgets/               # Splash branding, setup shell, slide renderer
```

## Setup flow

1. Country / region
2. Language (English UK default)
3. Pair phone — shows `NEXIQ-XXXX` SSID and 6-digit pairing code
4. Waiting for Wi-Fi — spinner until `wifi_ssid` is set
5. Name this display
6. Sign in to NEXIQ — "Sign in Later" supported
7. Welcome — "Get Started" marks setup complete
