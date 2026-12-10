# BLE setup protocol, v1

A phone and a screen talking over Bluetooth LE: to set up a new screen (the **setup service**), and
for an organization's members to reach a screen it owns (the **owner service**). See ADR 0018.

Everything past the handshake is encrypted and authenticated at the application layer. OS-level
Bluetooth pairing and bonding are not used. The operations are the setup API's
(`local-openapi.yaml`, `daemon/internal/setup`), so the screen's behavior is the same whichever
transport the phone uses.

Implementations must pass the shared vectors in `protocol/ble-setup/vectors.json`: Go
(`daemon/internal/blesetup`, and the cloud's grants), and the app's TypeScript
(`apps/mobile/src/lib/ble`), which the phone uses on both platforms. `protocol/ble-setup/check.mjs`
recomputes them independently in Node. The native module (`apps/mobile/modules/nexiq-ble`) moves
bytes only.

## UUIDs

Base: `67fbXXXX-9609-41ce-8011-b56dd681fc4f`.

| | UUID |
|---|---|
| Setup service | `67fb0001-9609-41ce-8011-b56dd681fc4f` |
| Owner service | `67fb0002-9609-41ce-8011-b56dd681fc4f` |
| Info (read) | `67fb0101-…` (setup), `67fb0201-…` (owner) |
| Handshake (write with response, notify) | `67fb0102-…`, `67fb0202-…` |
| Request (write with response) | `67fb0103-…`, `67fb0203-…` |
| Reply (notify) | `67fb0104-…`, `67fb0204-…` |

## Advertising

Every advertisement is a **legacy** one: 31 bytes, 3 of which are the flags BlueZ adds. That's all
a Pi 3's controller supports. A longer one makes BlueZ ask for extended advertising, and such a
controller refuses it ("Invalid Parameters"). A 128-bit UUID list costs 18 bytes, and 128-bit
service data costs 18 plus its payload, so an advertisement carries one or the other, never both.

- **Setup service** (unclaimed screens only):
  - The service UUID in the advertisement (18 bytes). Phones find a new screen by it, including
    iOS background scans and AccessorySetupKit's picker.
  - Local name `NEXIQ-XXXX` in the scan response (the last 4 characters of the device id,
    upper case, as the setup SSID).
  - Nothing else. Whether it has Wi-Fi, is provisioned or has a phone connected, and its key, are
    all in Info (read after connecting).
  - Interval: 100 ms for the 10 minutes after boot or after the TV asks for it, then 1000 ms.
- **Owner service** (claimed screens):
  - Service data only, 28 bytes: the owner service UUID and 10 bytes of `version` = 1, `flags` (bit
    0 has Wi-Fi, bit 1 provisioned, bit 2 busy), then `token`, 8 bytes:
    `HMAC-SHA256(org_beacon_key, "nexiq-ble-owner-v1" ‖ device_id ‖ slot)[0:8]`.
  - `slot` is `floor(unix_seconds / 900)` as an 8-byte big-endian integer. Phones accept the
    previous, current and next slot.
  - No UUID list (it wouldn't fit) and no local name: a stranger can't tell a screen from any
    other device. Phones match on the service data's UUID.

## Fragments

A message (a JSON document, at most 64 KiB) crosses a characteristic as one or more GATT values,
each at most `ATT_MTU − 3` bytes. A screen on BlueZ notifies at most `ATT_MTU − 5`: when the phone
turns Multiple Handle Value Notifications on, BlueZ batches notifications and cuts each value to
fit a 2-byte length beside it. A receiver takes values of any size up to the limit. Every value
starts with a 1-byte header:

- bit 7 set: the last fragment of the message;
- bits 0–6: the fragment's index within the message, mod 128.

Fragments of one message arrive in order (writes with response; notifications are delivered in
order on one ATT bearer, so a screen turns Enhanced ATT off: BlueZ `[GATT] Channels = 1`). A receiver drops a message whose indices don't run 0, 1, 2… or that exceeds 64 KiB.

## Info (read, plaintext)

```json
{"v": 1, "device_id": "…20 chars…", "public_key": "<base64 DER SPKI>", "name": "Lobby",
 "model": "rpi4", "version": "2026.10.0", "claimed": false, "setup_nonce": "<base64 16 bytes>",
 "services": ["setup"], "ops": ["info", "networks", "status", "ota_status", "provision"]}
```

The phone checks `device_id == DeviceID(public_key)`, the id derivation in `protocol/devicewire`.
`setup_nonce` is random: new on each boot, and replaced whenever a grant is accepted. Every grant
binds to it, so a grant is good for one connection to one screen, even on a screen whose clock is
wrong.

`ops` (added in P14; absent on older screens) lists the operations the service answers once the
phone is authorized. A phone that finds `command` there knows `wifi` is asynchronous (below). Without
`ops`, it assumes the P13 owner service: synchronous `wifi`, and `identify`.

## Handshake (Handshake characteristic)

Notation:

- `‖` is concatenation.
- `PKa` and `PKb` are the phone's and the device's ephemeral P-256 public keys, uncompressed (65
  bytes).
- `SPKI` is the device's identity key (DER).
- Every binary field is base64 (standard, padded) in JSON.

1. Phone → device: `{"t": "hello", "pk": PKa, "phone": "Ada's iPhone"}`. `phone` is optional, at most
   40 characters, and shown on the TV.
2. Device → phone: `{"t": "commit", "pk": PKb, "c": Cb, "sig": SIG}`, where:
   - `Nb` is 16 random bytes;
   - `Cb = SHA-256("nexiq-ble-commit-v1" ‖ PKa ‖ PKb ‖ Nb)`;
   - `SIG` = the identity key's ECDSA P-256/SHA-256 signature, ASN.1 DER, over
     `"nexiq-ble-sig-v1" ‖ SPKI ‖ PKa ‖ PKb ‖ Cb`.
3. The phone verifies `SIG` with the Info key. It then sends `{"t": "nonce", "n": Na}`, with `Na` 16
   random bytes.
4. Device → phone: `{"t": "reveal", "n": Nb}`. The phone checks `Cb`.

Keys (both sides):

```
Z      = ECDH(a, PKb) = ECDH(b, PKa)                      32 bytes (x-coordinate)
T      = SHA-256("nexiq-ble-v1" ‖ SPKI ‖ PKa ‖ PKb ‖ Cb ‖ Na ‖ Nb)
PRK    = HKDF-Extract(salt = T, ikm = Z)                  (SHA-256)
K_pd   = HKDF-Expand(PRK, "nexiq-ble phone->device", 32)
K_dp   = HKDF-Expand(PRK, "nexiq-ble device->phone", 32)
code   = uint32_be(HKDF-Expand(PRK, "nexiq-ble code", 4)) mod 10000, as 4 digits with leading zeros
```

The commitment means an attacker in the middle who wants the two sides' codes to match gets one
guess (1 in 10,000) per attempt. It must commit to `Nb` before it sees `Na`. Three failed or
rejected attempts in a row lock the setup service for 5 minutes.

## Records (Request and Reply, after the handshake)

Every message after the handshake is a record:

```
nonce  = direction (4 bytes: 0x00000001 phone->device, 0x00000002 device->phone) ‖ counter (8 bytes, big-endian)
record = counter (8 bytes, big-endian) ‖ AES-256-GCM(K, nonce, plaintext, aad = "nexiq-ble-v1")
```

The counter starts at 0 in each direction and goes up by one per record. A receiver rejects any
counter that isn't the next one, and then drops the connection.

The plaintext is JSON:

- **Requests:** `{"id": 1, "op": "networks", "body": {…}}`
- **Replies:** `{"id": 1, "ok": true, "body": {…}}` or `{"id": 1, "ok": false, "error": {"code": "…", "detail": "…"}}`
- **Events:** `{"ok": true, "event": "status", "body": {…}}`, with no id.

## Authorizing the phone

After the handshake a connection is **unauthorized**. The only operations it may use are `grant`,
`confirm` and `reject`. It becomes authorized by one of:

- `{"op": "grant", "body": {"grant": "<token>"}}`: a cloud-signed grant (below) for this device,
  of the kind the service needs (`setup` or `owner`). The owner service accepts nothing else.
- `{"op": "confirm"}` (setup service only): the person saw the same code on the TV. The screen
  shows the code as soon as the handshake ends (the player's `ble.code`). A `reject`, a disconnect
  or no confirmation within 60 s counts as a failed attempt.

Authorized operations, with the setup API's bodies and replies:

| op | Setup API | Service |
|---|---|---|
| `info` | `GET /v1/setup` | both |
| `networks` | `GET /v1/wifi/networks` | both |
| `provision` | `POST /v1/provision` (`wifi`, `claim_intent`, `timezone`) | setup |
| `status` | `GET /v1/provision` | both |
| `wifi` | change the network: `{ssid, psk}` | owner |
| `management_challenge` | fresh management nonce | protected OS 1 |
| `management_approve` | `{grant}` upgrades the current encrypted connection | protected OS 1 |
| `identify` | flash the screen for 10 s | owner |
| `ota_status` | `GET /v1/ota/status` | both |

A claimed OS 1 screen advertises `management.required` in Info. The owner
transport grant opens the connection and permits status reads. Before `wifi`, the
phone confirms the change with the organization owner or admin, requests a fresh
`management_challenge`, obtains a cloud-signed grant for the nonce, and submits
it with `management_approve` on the same encrypted connection. Closing the
connection discards its authority. Setup grants and four-digit comparison codes
only authorize the setup transport.

The screen sends a `status` event whenever provisioning moves: `joining`, `joined`, `claiming`,
`claimed`, `failed` with an error code. A phone doesn't have to poll. Sideloading stays on the Wi-Fi
setup network, because BLE is too slow for bundles.

## Owner operations (P14)

Additive: a screen without them answers `unknown_op`, and the phone falls back to the cloud.

**`wifi` is asynchronous.** The request is unchanged, `{ssid, psk, hidden?}`. The screen checks it,
replies `{"accepted": true}` at once, and then switches in the background:

1. It brings the new network up beside the old profile; it doesn't replace it.
2. It keeps it only if its cloud link comes back within 45 s. A network that joins but has no
   internet, or holds a captive portal, counts as a failure.
3. Otherwise it brings the old network back. If that fails too, it raises the setup network, as a
   failed setup does.

Progress comes as `wifi` events:

```json
{"ok": true, "event": "wifi", "body": {"state": "joining", "ssid": "Venue-5G"}}
{"ok": true, "event": "wifi", "body": {"state": "checking", "ssid": "Venue-5G"}}
{"ok": true, "event": "wifi", "body": {"state": "joined", "ssid": "Venue-5G"}}
{"ok": true, "event": "wifi", "body": {"state": "failed", "ssid": "Venue-5G", "error": "no_internet", "restored": "Venue-Old"}}
```

- `error` is one of:
  - `join_failed`: the network refused the screen, usually a wrong password;
  - `no_internet`: it joined but couldn't reach the cloud;
  - `timeout`.
- `restored` is the network the screen went back to. It is `""` when the screen fell back to the
  setup network instead.
- On a Pi 3 or Zero 2 W, Wi-Fi and Bluetooth share one radio, so the connection may drop mid-switch.
  A phone that reconnects asks `wifi_status`, which returns the latest event body, or
  `{"state": "idle"}`. Otherwise it follows the screen through the cloud.
- A second `wifi` while a switch runs answers `busy`.
- A screen without `ops` replies `{"ok": true}` only once it has joined, the P13 behaviour.

**`command` `{name, args}`** runs a device command exactly as the cloud's `command` message does
(`protocol/devicewire`), with the same arguments. The allowed names are `key`, `display_power`,
`identify`, `refresh` and `reboot`; any other name answers `forbidden`.

- The reply body is the command result's `result`, or `{}`.
- A failure answers the error code `failed`, with the device's message as its `detail`.
- `reboot` replies first, then acts.

When it is online, the screen records each command other than `key` and `identify` with the cloud
as an `event` (`ble_command`, with `ctx` `{name, user}`, where `user` is the grant's `sub`). That
leaves an audit trail without a record for every key press.

| op | Body | Service |
|---|---|---|
| `wifi_status` | none | owner |
| `command` | `{name, args}` | owner |

**Grant scopes.** Owner grants may carry `"scp"`, a list of scopes:

- `wifi` allows `wifi`;
- `remote` allows `command` and `identify`.

A grant with `scp` that lacks the scope an operation needs answers `forbidden`. A grant without
`scp`, from a cloud older than P14, allows everything, as before.

## Grants

`token = base64url(payload) "." base64url(Ed25519(payload))`, without padding.

The payload is JSON:

```json
{"v": 1, "kid": "prod-2026", "typ": "setup", "dev": "<device id>", "dn": "<setup_nonce>",
 "org": "<org id>", "sub": "<user id>", "exp": 1790000000}
```

Owner grants may add `"scp": ["remote", "wifi"]` (see Owner operations). The cloud grants `wifi`
only to admins.

The device accepts a grant when all of these hold:

- `kid` is a key in `/etc/nexiq/setup-grant-keys`;
- the signature verifies;
- `typ` is the service's kind;
- `dev` is its own id;
- `dn` equals its current `setup_nonce`;
- **owner grants:** `org` equals the organization it belongs to;
- `exp` is in the future, **if its clock is synchronized** (a fresh screen may not know the time
  yet; the nonce provides freshness then).

An accepted grant rotates `setup_nonce`, so it can't be used twice.

## Recovery networking (additive)

Info may include `"recovery": true`. The existing v1 encrypted handshake and
local code confirmation apply. Recovery accepts only Wi-Fi in `provision`;
claim intents, names and time zones are refused. `status.state=online` means
Wi-Fi is joined, not that firmware is repaired. The phone closes with repair
instructions instead of claiming this temporary BLE identity. It must pair
the restored legacy device after reboot. DATA erase is never a BLE operation.
