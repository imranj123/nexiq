# 0021 — Use a factory-registered secure-element signing key on CM5

Status: Accepted design; implementation and bench acceptance pending · Date: 2026-09-30

## Context

ADR 0006 already uses P-256, compatible with an ATECC608-class signer. A software key copied with
DATA can impersonate a device. Hardware identity must also survive DATA recreation. Library and
board variants differ; an unlocked or exportable slot is not acceptable production identity.

## Decision

Keep the wire format and device id derived from DER public key. On the hardware profile, obtain
only the public key and P-256 SHA-256 signatures through a fixed helper using CryptoAuthLib. The
runtime helper cannot generate, overwrite or lock keys. Factory setup configures a non-exportable
private-key slot, locks configuration/data zones and records public key, slot policy, serial and
proof-of-possession. Runtime checks the locked state and verifies returned signatures locally.
Missing hardware or signing failure is fatal; never fall back to identity.key.

Normal boot, recovery and the identity inventory command select the same backend. DATA-loss BLE
network setup may use a temporary local-code identity where no retained identity is available;
it cannot authorize an organization claim. CM5 should use its retained hardware key when available.

Production cloud enrollment uses the existing public-key inventory allowlist. Board/model strings
in hello are untrusted: allowing unknown legacy keys on the same unrestricted enrollment endpoint
would bypass hardware-only enrollment. Provision and test the production allowlist before rollout;
retired/revoked devices remain refused. Legacy developer TOFU is retained in development.

## Consequences

Hardware identity proves possession of a registered key. It does not prevent copying source or UI,
and it does not prove uncompromised execution without boot trust. A stolen genuine device still
holds a genuine key. An unlocked chip, exportable policy or authenticated signing oracle remains a
risk; zone-lock checks alone do not validate slot policy. The factory record must attest the policy.
CryptoAuthLib's Microchip-product license is retained with the pinned source.

## Alternatives

Disk keys cannot survive intentional DATA loss and are cloneable. Secret public identifiers are
not authentication. Silently creating a software fallback makes hardware protection optional.

## Acceptance

Challenge/host binding, BLE handshake, concurrent sign operations, absent/unlocked/wrong chip,
malformed/wrong-key signatures, DATA recreation, cloned storage and cloud revocation; prove key
non-exportability and policy on the selected part, not only a software signer fixture.

## References

- [Official CryptoAuthLib](https://github.com/MicrochipTech/cryptoauthlib)
