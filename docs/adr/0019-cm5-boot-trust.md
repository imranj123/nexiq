# 0019 — Authenticate the CM5 boot chain through the installed root

Status: Accepted design; implementation and bench acceptance pending · Date: 2026-09-30

Implementation checkpoint: offline [verified payload tooling](../../os/verified-boot/README.md)
and corruption/signature/failure-path regressions exist. Trusted U-Boot/EEPROM policy, target
execution and physical acceptance are still pending; current CM5 development images are unsigned.

## Context

Legacy images chainload U-Boot, load an unsigned kernel from squashfs and mount that root directly.
A RAUC verity bundle authenticates installation media, not each later read of the installed root.
An attacker with storage access can replace nexiqd today. The current CM5 development target keeps
that format and must not be sold as verified boot. This amends ADR 0007 for a future CM5 format;
legacy compatibility identifiers and update formats remain intact.

## Decision

Use the official CM5 IO Board before a carrier. The production chain is OTP-bound customer boot
key → signed Pi boot image → signature-enforcing U-Boot → signed FIT kernel/initramfs and root
metadata → dm-verity mapping → read-only squashfs. Every executable, boot configuration, device
tree and root hash influencing this chain must be covered by a signature. A signed root hash in
mutable U-Boot environment or an unsigned boot script is insufficient.

The future format has a new identifier, `nexiq-signage-cm5-verified-v1`. Its signed slot metadata
contains root hash, salt, block sizes, data/hash offsets, board and format version. A signed
initramfs establishes verity and mounts only the mapper device. U-Boot's trusted key is in its
signed control DTB; command/environment paths cannot select an unsigned alternative. Mutable
counters may choose only between authenticated slots and authenticated recovery.

The offline candidate slot reserves 128 MiB for a configuration-signed FIT, followed by 4096-byte
aligned squashfs 4.0/zstd data and its SHA-256 verity tree. The initramfs's authenticated metadata
contains the root hash, salt, data/payload geometry, format and OS version; it maps past that FIT
region and mounts only the read-only verity device. Signature tests use pinned U-Boot 2026.01
host tools; a future verified RAUC layout must size its raw slots for the complete payload.
This candidate layout is not enabled in the current target. Authenticated OS version alone is not
a monotonic rollback policy.

Recovery is independently versioned and signed, kept outside ordinary root-slot updates. EEPROM
wired rescue is independently approved and must enforce the same signing trust. USB factory
restore is a restricted signed artifact. Production OTP is programmed only after sacrificial-unit
positive and negative tests, including every fallback boot path.

## Consequences

CM5 production builds remain disabled until implemented and verified. Existing boards still have
physical storage-tampering risk. Pi 3 cannot provide this EEPROM/OTP chain. No current static test
proves secure boot. Boot image signing is distinct from RAUC release signing; key custody, rotation,
anti-rollback and disaster recovery must be rehearsed before shipping. dm-verity protects root
integrity, not confidentiality, and cannot restore permanently failed storage.

## Alternatives

RAUC signatures alone leave boot-time storage substitution open. A public root hash has no trust
without authenticated delivery. A mutable signature-verification toggle defeats the chain.

## Acceptance

Wrong customer key, modified boot config/kernel/DTB/initramfs/root block, unsigned alternate boot,
old/revoked release and both-slot failure must fail safely on official CM5 hardware. Record built
U-Boot configuration and signed artifact hashes; test rescue before OTP.

## References

- [Pi security architecture](https://www.raspberrypi.com/documentation/security/security-architecture.html)
- [RAUC full-system verification](https://rauc.readthedocs.io/en/latest/advanced.html#full-system-verification)
