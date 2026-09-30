# 0012 — Device protocol v1: keyed sessions, cloud-issued pairing, pulled manifests, local setup lockdown

Status: Accepted · Date: 2026-09-26 · Implements [0006](0006-device-identity.md), completes [0005](0005-jobs-and-device-delivery.md) for devices

## Context

The first device wire worked in a demo, but it could not be trusted or operated.

Trust:

- **Self-chosen identity.** A screen connected to `/v1/device/ws` under an id it chose.
- **Weak credentials.** It proved nothing while unclaimed (`bootstrap:<id>`), and then held a bearer
  token that never expired.
- **Device-made pairing codes.** It made up its own 6-digit code.

Content:

- **Pushed content.** The cloud pushed playlists and layouts with no version, so a screen that
  missed a push stayed stale until the next one.
- **No schedules.** There was no schedule on the device.
- **No proof of play.** Nothing reported what played.

The daemon:

- **Local API.** It ran as root with an unauthenticated local API on `0.0.0.0:8080`, open for the
  life of the unit.
- **SoftAP.** Its setup network had a random passphrase nobody could see, at the wrong address.

The decision to replace the wire outright, rather than run both, was taken while no unit had shipped.

## Decision

**Session.** The endpoint is `wss://devices.<domain>/v1/connect`, with subprotocol `nexiq.v1`. A JSON
envelope `{v, id, type, ts, re, payload}` wraps every frame.

- **Handshake.** The cloud sends a 32-byte challenge. The device answers with `hello`, signing
  `sha256("nexiq-hello-v1\0" ‖ nonce ‖ 0 ‖ device_id ‖ 0 ‖ host)` with its P-256 key.
- **Binding.** The signature binds the session, the id and the cloud it dialed. The id is derived from
  the key ([0006](0006-device-identity.md)), so an id can't be squatted.
- **Welcome.** `welcome` carries the device's state and a one-hour HMAC `access_token`. The token is
  stateless and verifies on any replica, and is only good for the device's own HTTPS calls.
- **Close codes:** 4401 proof refused, 4403 retired, 4409 replaced, 4426 protocol not served, and
  1012 with `goaway` for a draining replica.

**Enrollment.** `NEXIQ_DEVICE_ENROLL=tofu` (the default) records a new key on first contact.
`allowlist` admits only units registered in inventory by public key (`nexiqd identity --json` at the
factory). A shipped unit can only be claimed by the organization it was shipped to, and a retired
one never.

**Pairing is issued by the cloud:**

- **Codes.** 8 Crockford characters, stored hashed, valid for 15 minutes, at most 20 an hour per
  device.
- **Claim links.** A 128-bit token, shown as a QR code.
- **Claim intents.** For phone setup, the phone mints one (30 minutes) while it still has internet.
  It hands the intent to the screen over the setup network, and the screen presents it in `hello`.
  The cloud binds it in the same transaction as the welcome. A claim is a database state change: it
  needs no online device.

**Content is pulled.** The cloud sends `manifest_available {version, etag}` when the device's
manifest changes. The device fetches `GET /v1/device/manifest` with `If-None-Match`, stores it
atomically, fetches assets, and reports `manifest_applied`.

- **Manifest contents.** The device's published playlists, layouts, widgets and schedules, from
  published snapshots only.
- **Schedules** resolve on the device: the device beats its group, the later start wins,
  wall-clock time in the schedule's zone with DST handled. A screen keeps playing offline.
- **Reconnects.** A device whose `hello` reports another version is notified again on connect.

**Commands** are queued in `device_commands` even while the device is offline, carry an expiry, and
are answered with `command_result`.

**Proof of play:**

- **Delivery.** The device journals plays and sends them in `pop_batch`es (at most 500) until they
  are acknowledged (`pop_ack`).
- **Storage.** `play_events` is partitioned by month and idempotent on
  `(device_id, seq, started_at)`, with row-level security on every partition. It keeps 13 months
  ([runbook](../runbooks/play-event-partitions.md)).
- **Clock skew.** Events outside a 35-day-back, 1-day-ahead window are acknowledged but not stored.

**Presence and clones.** `device_sessions` carries an epoch and a boot id.

- A new session that takes over a live one from a different boot is a strike.
- Three strikes within an hour set `clone_suspected_at`, which is audited and counted in a metric
  ([runbook](../runbooks/device-clone-suspected.md)).

**Local setup lockdown** (nexiqd `internal/setup`, `protocol/local-openapi.yaml`):

- **When it is up.** The setup API exists only in setup mode, bound to `192.168.4.1:8080` on the
  screen's own WPA2 network `NEXIQ-XXXX`.
- **Credentials.** The per-device passphrase and a fresh 6-digit PIN are shown on the TV and in a
  `nexiq://setup` QR code.
- **PIN attempts.** Five wrong PINs, then a lockout that starts at 30 s and doubles up to an hour.
- **Provisioning** takes the Wi-Fi network, a claim intent and a timezone, and refuses unknown
  fields, so there is no cloud-URL override.
- **Failure.** A failed join brings the setup network back with the same PIN.
- **The daemon** runs as the unprivileged `nexiq` user, with a polkit rule for NetworkManager and a
  systemd watchdog.

**The contract is enforced by schemas.** JSON Schema 2020-12 files in `protocol/devicewire` are the
source of truth for the Go types, the fixtures, and every frame the cloud and daemon tests send.
The daemon vendors the module, so the OS build needs no network.

## Consequences

- **Legacy wire removed.** Units running the legacy daemon can't connect. Their rows, created under
  self-chosen ids, were removed with the legacy columns (migration 00017). A unit re-enrolls under
  its key once it runs the new daemon. Keyless inventory records stay.
- **Identity.** Copying a data partition copies an identity. Clone detection flags it, but only
  hardware-backed keys prevent it.
- **Allow-list mode** needs every unit's public key read at the factory.
- **Manifest delivery costs.** Pulled manifests cost one HTTPS request per change per device, and
  gain idempotent recovery after any outage.
- **Proof-of-play loss.** Plays older than 35 days when they arrive are dropped. A screen offline for
  longer loses them.
- **The setup network** is only as private as the TV screen showing its passphrase. A PIN, rotated
  per session, is required on top.
- **Still to verify on hardware** (carried to P7 and P11): the native Wi-Fi join on phones, and
  nmcli, polkit and the watchdog on a Pi.
