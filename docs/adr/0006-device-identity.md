# 0006 — Device identity is an ECDSA P-256 key generated on the device

Status: Accepted · Date: 2026-09-25

## Context

A device authenticated with `bootstrap:<device_id>` — derivable by anyone who
knows the id — until claimed, and ids came from `/etc/machine-id`. The P0
hotfix stops a known id from being used to take over a *claimed* device, but an
unclaimed device can still be impersonated, and a stolen token works forever.

## Decision

- nexiqd generates an ECDSA P-256 key pair on first boot, stored on `/data`
  (0600). P-256, not Ed25519, because TPM 2.0 and secure elements (ATECC608)
  support it, which keeps hardware-backed keys open for the custom board.
- `device_id = b32(sha256(DER public key))[:20]`: an id cannot be claimed by
  anyone without the key.
- The socket authenticates by signing a server nonce sent in the first frame
  (no clock needed — the Pi has no RTC). Nothing secret travels in a URL.
- Enrollment is trust-on-first-use, with an optional factory allow-list of
  serials/public keys; shipped inventory is claimable only by its org.
- Concurrent sessions for one id are detected and reported (cloned SD cards).

## Consequences

Devices re-enroll once when they move to protocol v1. Copying a device's data
partition still copies its identity; concurrent-session detection is the
mitigation until hardware-backed keys.

## Implementation (P6)

Built as specified, in protocol v1 ([0012](0012-device-protocol-v1.md)):

- **Key storage.** The key is PKCS#8 in `identity.key` on `/data`, 0600, written atomically.
  `nexiqd identity --json` prints the id and the public key for inventory.
- **Signature binding.** The hello signature covers a domain-separation prefix, the nonce, the id
  and the host the device dialed. A signature made for one cloud can't be replayed to another.
- **Enrollment.** `NEXIQ_DEVICE_ENROLL` is `tofu` (the default) or `allowlist`, and the allow-list is
  inventory registered by public key ([runbook](../runbooks/device-enrollment.md)).
- **Clone detection.** A new session taking over a live one from a different boot is a strike, and
  three strikes within an hour flag the device
  ([runbook](../runbooks/device-clone-suspected.md)).
- **Legacy devices.** The re-enrollment the consequences foresaw happened: devices of the legacy
  wire were removed in migration 00017.
