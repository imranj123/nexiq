# Device protocol v1 (`devicewire`)

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

This is how a NEXIQ screen and the cloud talk. The JSON Schemas in
[`schemas/`](schemas) are the contract. Everything else is checked against them:

- the Go types in this module, which the cloud and the daemon both import;
- the example frames in [`fixtures/`](fixtures);
- every frame the cloud's and the daemon's tests send, through [`wiretest`](wiretest).

[`asyncapi.yaml`](asyncapi.yaml) lists every message and its direction.

## Connection

A screen keeps one WebSocket open to `wss://devices.<domain>/v1/connect`, with the
subprotocol `nexiq.v1`. Every frame is an envelope:

```json
{"v": 1, "id": "<ULID>", "type": "hello", "ts": "2026-09-26T10:00:00.000Z", "re": "<ULID>?", "payload": {}}
```

- **Limits.** A frame is at most 256 KiB. The cloud pings every 25 s and gives up after 60 s of
  silence.
- **Handshake.** It must finish within 10 s of the upgrade:
  1. **challenge** (cloud → device): a 32-byte `nonce`.
  2. **hello** (device → cloud): the device id, its public key (DER SPKI, base64), and an ECDSA
     signature over `sha256("nexiq-hello-v1\0" ‖ nonce ‖ 0 ‖ device_id ‖ 0 ‖ host)`. Host is the
     lowercase host the device dialed. Hello also carries what the device runs and how far it has got
     (`manifest_version`, `pop_acked_seq`). When a phone set it up, it also carries the
     `claim_intent`.
  3. **welcome** (cloud → device): `unclaimed` or `claimed`, the organization, and an `access_token`
     for HTTPS calls. The cloud sends a fresh token (`access_token`) before the last one expires.
- **Close codes:**

  | Code | Meaning |
  |---|---|
  | 4401 | the device could not prove its identity |
  | 4403 | the unit is retired |
  | 4409 | a newer session replaced this one |
  | 4426 | the protocol is no longer served |
  | 1012 | the replica is restarting; reconnect after `goaway`'s delay |

## Identity

- **Key.** A device makes an ECDSA P-256 key once and keeps it.
- **Id.** The first 20 characters of the lowercase base32 of the SHA-256 of its public key
  (`DeviceID`). Nobody can use an id without holding the matching private key.

## Pairing

An unclaimed screen receives a `pairing_code`: 8 Crockford base32 characters shown as `XXXX-XXXX`,
valid for 15 minutes. It comes with a `claim_url` for a QR code.

- **Reading codes.** `NormalizeCode` forgives case, dashes, spaces, I/L for 1, and O for 0.
- **Expiry.** When the code expires the screen asks for another with `pairing_code_request`.
- **Outcome.** A claim arrives as `claimed`; being returned to inventory arrives as `released`.

## Content

The cloud never pushes content.

1. It sends `manifest_available{version, etag}`.
2. The device fetches `GET /v1/device/manifest`, with `Authorization: Bearer <access_token>` and
   `If-None-Match: <etag>`.
3. The device answers with `manifest_applied`.

The manifest ([`schemas/manifest.schema.json`](schemas/manifest.schema.json)) holds:

- the default target and the schedules that override it (days 0–6 with 0 = Sunday, `HH:MM`, an end
  before the start runs past midnight, and the schedule's timezone else the device's);
- the published playlists and layouts, and the widgets and assets they use.

## Commands, telemetry, proof of play

- **Commands.** `command` carries one of reboot, display_power, identify, screenshot, refresh,
  clear_cache, upload_logs or factory_reset. The device answers with `command_result`: `succeeded`,
  `failed` or `unsupported`.
- **Telemetry.**
  - `status`: sent when it changes.
  - `metrics`: every `config.metrics_interval_s`.
  - `event`: notable things, such as a full journal.
- **Proof of play.** `pop_batch` carries play events in sequence order. `pop_ack{up_to_seq}` confirms
  they are stored, so the device can drop them. Batches are idempotent: resending is safe.

## Changing the protocol

1. Edit the schema first.
2. Then the Go type, and a valid and an invalid fixture.
3. Run `go test ./...` here. The tests fail when a message type has no schema, no fixtures or no Go
   type, when a fixture disagrees with its schema, or when a Go type drops or adds a field.
