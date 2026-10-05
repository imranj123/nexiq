# Contracts

Every interface between NEXIQ's parts is written down here. Each is checked
against the code in CI, so none can silently drift.

| Contract | Between | Source of truth | Checked by |
|---|---|---|---|
| [`cloud-openapi.yaml`](cloud-openapi.yaml) | the consoles, the mobile app, API clients ↔ the cloud | the cloud's Huma operations (code first, [ADR 0004](../docs/adr/0004-code-first-openapi.md)) | `nexiq-cloud openapi` must reproduce it byte for byte (`cloud/internal/api/spec_test.go`, and the image job); `apps/admin` and `apps/mobile` compile against clients generated from it (`npm run gen:api`) |
| [`devicewire/`](devicewire) | a screen (nexiqd) ↔ the cloud's device gateway | the JSON Schemas in [`devicewire/schemas`](devicewire/schemas); [`asyncapi.yaml`](devicewire/asyncapi.yaml) lists the messages ([ADR 0012](../docs/adr/0012-device-protocol-v1.md)) | the module's tests validate every fixture; the cloud's and the daemon's tests validate every frame they send (`devicewire/wiretest`) |
| [`local-openapi.yaml`](local-openapi.yaml) | the phone ↔ a screen in setup mode (`192.168.4.1:8080`, on its own Wi-Fi) | nexiqd's `internal/setup` | the daemon's setup tests, and the mobile app's client tests |
| [`player-openapi.yaml`](player-openapi.yaml) | nexiqd ↔ the TV player (`127.0.0.1:8090`, SSE) | nexiqd's `internal/playerapi` | the daemon's player API tests, and the player's fake-daemon tests |
| [`wifi-seal.md`](wifi-seal.md) | the phone → a screen, through the cloud: Wi-Fi credentials the cloud relays but can't read | the spec, and the vectors in `wifi-seal/vectors.json` | the daemon's `internal/wifiseal` tests generate them, `wifi-seal/check.mjs` re-checks them with Node's crypto, and the mobile app's sealer must reproduce them |
| [`ble-setup.md`](ble-setup.md) | the phone ↔ a screen over Bluetooth LE (setting it up; reaching one it owns) | the spec, and the vectors in `ble-setup/vectors.json` | Go, Swift, Kotlin and TS tests all check the vectors ([ADR 0018](../docs/adr/0018-ble-setup.md)) |

## Media delivery

A manifest names each media file by the checksum of the rendition made for the screen's board:

- H.264 for Pi 3, Zero 2 W and Pi 4;
- HEVC for Pi 5;
- the display image for pictures.

Its `url` is relative, `/v1/device/assets/<sha256>`, resolved against the cloud the screen
connects to.

1. The screen sends the access token from `welcome` with the request. It must never send it to any
   other origin.
2. The gateway answers `302` to a download link on the content domain, valid for ten minutes. The
   link honours `Range`, so an interrupted download resumes with a fresh link.
3. The screen checks the file against the checksum before it keeps it.

Media from before P8 keeps an absolute `url` and `sha256: null` until the cloud has imported it.

## OS updates

See [ADR 0015](../docs/adr/0015-ota-updates.md).

- **Declaring.** A screen that can update sends `compatible` (its RAUC board family,
  e.g. `nexiq-signage-rpi4_64`) in `hello` and lists `ota` in its capabilities. The cloud offers
  updates only to screens that declare both.
- **Offering.** The cloud sends `ota_offer`, which carries the version, the channel, the bundle's
  sha256 and size, whether the update is mandatory, and the install window. The screen answers
  with `ota_state` reports against the offer's id:
  - `downloading` (with progress), `verifying`, `deferred`, `installing`, `reboot_pending`,
    `confirming`;
  - then one of `succeeded`, `failed` (with an `error_code`), `rolled_back` or `cancelled`.

  A report about an offer the cloud has withdrawn is answered with `ota_cancel`.
- **Downloading.** The screen fetches `GET /v1/device/ota/<offer>/bundle` with its access token.
  The gateway answers `302` to a presigned bundle link that lasts an hour, or `410` once the offer is
  withdrawn. The screen resumes with `Range` and checks the sha256 before installing.
- **Sideloading** is the setup API's `/v1/ota/uploads` (`local-openapi.yaml`): 4 MiB chunks in order.
  `GET` on an upload says what has arrived, so the phone resumes from there. `POST …/install`
  verifies the whole file and installs it.

## Changing a contract

- **Cloud API.** Change the Huma operation, then regenerate:
  `go test ./internal/api -run TestCommittedSpecMatchesTheCode -update` in `cloud/`, and
  `npm run gen:api` in `apps/admin` (which writes both apps' clients). A breaking change needs both
  apps changed in the same commit.
- **Device protocol.** Additive changes only within `nexiq.v1`:
  - Optional new fields and new message types are fine. Both ends ignore unknown fields. The
    cloud answers a message type it doesn't know with `error` (`unexpected_type`), and the daemon
    logs one and ignores it, so a new cloud → device message needs no device update to be safe.
  - Anything else is `nexiq.v2`, served beside v1 until the fleet has moved. Devices on a
    protocol the cloud no longer serves are closed with 4426.
  - Change the schema, the Go type and a fixture together.
  - After changing the module, the daemon vendors it again: `go mod vendor` in `daemon/`.
- **Local and player APIs.** They ship in the same image as both ends (the OS image carries nexiqd
  and the player), so they change freely within a release. The phone app talks to screens of many
  versions, so setup API changes stay additive.

The legacy device wire (`/v1/device/ws`, `protocol/device-gateway.yaml`) was removed in P6. See
ADR 0012.
