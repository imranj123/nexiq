# 0020 — Encrypt CM5 DATA with a device-unique secret

Status: Accepted design; implementation and bench acceptance pending · Date: 2026-09-30

## Context

DATA holds identity, Wi-Fi credentials, tokens and cached media as plain ext4. A serial number is
public and cannot bind encryption. Recovery must open DATA on its own, and cannot depend on a
working root slot. This extends ADR 0007's DATA layout only for the new verified CM5 format.

## Decision

Use LUKS2 with a random, per-board OTP secret provisioned through Raspberry Pi's supported tooling.
Normal boot and signed recovery use the same fixed unlock implementation and mapper. Read the
secret into transient memory, pass it to cryptsetup without command-line/log exposure, and clear
transient files. Never fall back to plaintext or derive a key from serial/MAC/public key.

Formatting is a separate factory operation or locally confirmed recovery operation; an unlock
failure never authorizes reformatting. Preserve initialized-state evidence outside DATA, and fail
closed when that evidence cannot be read. Recreated DATA requires re-pairing. Decide whether an
escrow recovery key is allowed before provisioning; no implicit organization-wide key is added.

## Consequences

Copied storage does not open on another board. OTP secrets accessible to privileged software are
not a hardware-isolated keystore: boot integrity and runtime privilege controls remain necessary.
DMA, invasive attacks and a compromised signed root are outside this protection. Board failure can
make DATA unrecoverable; credentials and media can be provisioned again. Existing legacy images
remain plaintext and are not migrated in place by guessing a key.

## Alternatives

Public serial-derived keys offer no confidentiality. Shipping one fleet-wide secret makes one
extraction compromise every board. Encrypting only identity leaves venue credentials exposed.

## Acceptance

Cold boot, recovery, lost DATA, wrong-board copied storage, interrupted formatting, wrong/unreadable
secret and corrupt LUKS headers on official CM5. Confirm no secrets appear in logs or artifacts.

## References

- [Pi supported provisioning](https://www.raspberrypi.com/documentation/security/secure-boot-provisioner.html)
