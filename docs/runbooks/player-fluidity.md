# Player and mobile acceptance on devices

Host baseline after this implementation: player analysis is clean and 91 amd64 tests pass; mobile
has 88 tests plus types/palette checks. The connected Pixel development build loaded the current
Metro bundle on 2026-09-30 and reached an authenticated editor. This establishes source delivery,
not gesture/accessibility acceptance. Pi 3 latency/frame measurements and iOS device runs remain open.

## Mobile runs

On Android/iOS, verify Fleet → Screen → Remote, Add Screen, assignment and updates. Cover native
push/pop and cancelled interactive back, rapid navigation, native sheets, keyboard appearance,
duplicate actions, empty/error/loading states, network loss/retry, large text and screen readers.
Change theme while editing and scrolling: route, position and draft must remain. Android should
use native stack defaults/predictive back with no extra page transform; iOS should use its native
remote sheet and interactive back. Native configuration changes need a rebuilt development binary;
JavaScript screen changes need the current Metro bundle or an approved app update.

For remote controls, disconnect the device and repeatedly press D-pad keys. Nothing may replay
when it reconnects. Repeat while replacing a live socket session and delaying API responses beyond
two seconds. UI feedback must distinguish accepted delivery from completed execution. First input
while the player is asleep wakes it; verify subsequent input navigates normally.

## Pi 3 measurement

Use the same release/profile build, 720p media, screen, power supply and workload before/after.
Check undervoltage/throttling first; save board/OS/player version, resolution, media hashes, temperature
and power evidence with measurements. Debug builds and amd64 goldens cannot establish Pi frame rates.

Measure at least 100 local/phone inputs in playback, setup, settings and display sleep. Record input
arrival to first visible feedback with synchronized tracing or high-frame-rate camera. The gate is
local feedback within 100 ms. Record separate network delivery latency for phone inputs.

Capture Flutter profile frame timings after warm-up for image/video transitions, repeated input,
settings saving/retry/restart/install, single unavailable video and reconnects. Report sample count,
p50/p90/p99 build and raster durations and missed frames; p90 for each must be <=33.3 ms on Pi 3.
The CM5 target is 60 fps; establish its concrete 16.7 ms frame gate during official-board bring-up.
Do not average build and raster together to hide a slow stage.

The player already logs ten-second windows through `logFrameStats()` in `player/lib/main.dart`.
Capture `journalctl -u nexiq-player` (or extract the journal from the card following `os/AGENTS.md`)
and retain the `frame stats:` lines: they include sample counts, separate build/raster p50/p90 and
frames over the existing 60 Hz budget. Do not interpret that jank count as the Pi 3 33.3 ms gate;
compare the recorded p90 durations directly. p99 and input-to-visible latency need an additional
trace/camera capture and must not be inferred from the ten-second summary.

Also verify no overlapping hardware decoder allocation during rapid changes, no silent settings
failures, retained subsection selection and no duplicated/deleted proof-of-play batch during concurrent
uploads. Save traces/logs and videos with the exact artifact hash; keep acceptance boxes open when a
run cannot be performed. Re-run only when a new change or unresolved failure affects that scenario.
