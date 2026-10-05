# Sealed Wi-Fi credentials, v1

How the phone changes a screen's Wi-Fi through the cloud without the cloud ever seeing the password.
The phone seals the credentials to the screen, the cloud relays them as an opaque string, and only
the screen can open them. Over Bluetooth, the BLE channel already protects the password, so this is
used only on the cloud path (`POST /v1/devices/{id}/wifi`, then the device command `wifi`).

## The sealing key

Each screen keeps a P-256 key used only for this, `sealing.pem` in its data directory. It is
separate from its identity key, so the identity key is never used for ECDH.

- The screen sends the public half in `hello` as `sealing_key`: base64 (std) DER
  SubjectPublicKeyInfo.
- The cloud keeps it on the device and returns it on `GET /v1/devices/{id}` (`sealing_key`).
- A screen that predates P14 has no sealing key and no `wifi` capability. The phone then offers only
  Bluetooth, or "Change Wi-Fi at the TV".

## Sealing

Inputs:

- `R`, the screen's sealing public key;
- `device_id`;
- the plaintext, the JSON `{"ssid": "…", "psk": "…", "hidden": false}`.

Steps:

1. Make an ephemeral P-256 key `e`, and take `Z = ECDH(e, R)`, the 32-byte x coordinate.
2. Derive `K = HKDF-SHA256(ikm = Z, salt = E ‖ R_raw, info = "nexiq-wifi-seal-v1", 32 bytes)`.
   `E` and `R_raw` are the two public keys as uncompressed points, 65 bytes each.
3. Pick a random 12-byte nonce `n`, and compute
   `C = AES-256-GCM(K, n, plaintext, aad = "nexiq-wifi-seal-v1" ‖ 0x00 ‖ device_id)`.
4. The sealed string is `"v1." ‖ b64u(E) ‖ "." ‖ b64u(n) ‖ "." ‖ b64u(C)`, where `b64u` is
   base64url without padding.

Because the AAD carries the device id, a string sealed for one screen doesn't open on another.

## Relaying

- The phone calls `POST /v1/devices/{id}/wifi` with `{"ssid": "…", "sealed": "v1.…"}`. The plain
  `ssid` is for the audit log and the app only; the screen uses the sealed one. Only admins may call
  it.
- The cloud queues a device command `wifi` with `{"sealed": "v1.…"}`. It never logs the args, and
  deletes them once the command is final.
- The screen opens the string, replies `command_result` `succeeded` with `{"accepted": true}` (or
  `failed`), and then switches as the BLE `wifi` operation does: new network beside the old one, a
  45 s cloud check, and rollback (`ble-setup.md`, Owner operations).
- The outcome appears in the screen's `status` telemetry as `net.wifi_change`:
  `{"state": "joining"|"checking"|"joined"|"failed", "ssid", "error"?, "restored"?, "at"}`.
  It stays there for 10 minutes.

## Vectors

`wifi-seal/vectors.json` fixes `e`, `n`, the recipient's key, the device id and the plaintext, and
gives the sealed string. The Go tests (`daemon/internal/wifiseal`) generate it with `-update`, and
`apps/mobile` checks that its sealer reproduces it and that the daemon's opener accepts it.
