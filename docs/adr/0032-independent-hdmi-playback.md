# 0032 — Independent HDMI playback

Accepted for development. Physical qualification is open.

## Context

The two-port RK3588 program needs one physical device identity and independent
content per HDMI jack. The shell already owns KMS and can show the primary
worker's frame on a second scanout in mirrored mode.

## Decision

Keep the shell as the sole DRM owner. Start a separate content process and
surface channel for an assigned secondary port. Mirroring continues to use the
primary content frame. Use DRM connector names for assignments, with the
board's jack mapping verified on its pilot hardware.

Include per-port assignments in the existing versioned manifest and deliver
their assets through the same cache. Preserve the default program and schedules
for an unassigned primary. An owner or administrator can set a port to a
published playlist, a published layout, or an explicit idle state. A secondary
assignment activates independent playback and persists across cable changes.

Untargeted live keys follow the primary route. The daemon checks a targeted
secondary key against the applied program and live trusted shell inventory.
Home, Settings and privileged actions continue through the primary shell.

## Consequences

One subscription and one authenticated device connection cover both ports.
There is no new presentation loop. The device can retire a second worker
without waiting for it on the render thread. Secondary connector status and
worker health can be reported separately.

Supported modes, concurrent decoder budgets, primary-disconnect control
handoff and board-specific ports require separate implementation or bench
evidence as listed in the OS 1 plan.
