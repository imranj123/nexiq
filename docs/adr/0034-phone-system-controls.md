# 0034 — Phone system controls use live commands and device receipts

Accepted for local testing. Physical qualification remains open.

## Context

The phone needs mode tests and recovery controls while DRM ownership and management enforcement stay on the appliance. A delivered command is not evidence that a display mode was applied.

## Decision

Use an additive `display_mode` command on the existing authenticated gateway. Organization owners/admins may send it only to an online device. Delivery is live-only with a two-second expiry and no reconnect queue. The daemon independently requires an unlocked owner management session and bounds command freshness. The trusted shell alone operates KMS on its existing render thread.

Test receipts name the original command ID. Keep/revert must match that trial, and the hardware's existing 15-second deadline restores the previous mode without depending on the phone. Shell inventory publishes bounded trial state, playback mode and supported modes; content cannot write that inventory. Older firmware exposes no phone mode capability.

Factory reset requires an explicit phone confirmation, daemon authorization and the existing separate physical recovery confirmation. Cloud acceptance does not imply data was erased. Safe management/recovery/Home-version state is telemetry; credentials and session bearers are excluded.

Home delivery uses the applied policy version, with the existing manifest acknowledgment as the older-firmware fallback. OS 0 upgrade guidance links to actual compatible signed offers; the phone never substitutes a cross-board image or claims a migration completed without device evidence.

## Consequences

The new controls require a matching daemon and shell image. The APK can still operate setup, remote, Home and software updates on older devices. Unsupported renderer operations, including orientation, are not offered as functioning controls. Pi and dual-output hardware tests remain release gates.
