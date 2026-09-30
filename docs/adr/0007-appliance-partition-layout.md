# 0007 — Appliance partition layout with an updatable boot region

Status: Accepted — frozen before the first unit ships · Date: 2026-09-25

## Context

The image has an immutable 256 MiB FAT boot partition, 512 MiB A/B root slots and
a 1 GiB data partition that never grows. An immutable boot partition means the
Pi firmware, DTBs, overlays and U-Boot can never be patched in the field, and
1 GiB caps the media cache on every card. A layout cannot change once units ship.

## Decision (MBR, all references by PARTUUID)

| Region | Contents | Size |
|---|---|---|
| 0–4 MiB | MBR, then the raw U-Boot environment (ADR 0008) | 4 MiB |
| boot region | RAUC `boot-mbr-switch`: two halves; p1 points at the active one (FAT: firmware, DTBs, overlays, `config.txt`, U-Boot, `recovery.cpio`) | 2 × 256 MiB |
| p2 ROOT_A | squashfs rootfs with the kernel | 1 GiB |
| p3 ROOT_B | squashfs rootfs with the kernel | 1 GiB |
| p4 DATA | ext4: config, identity, media cache, journal, NetworkManager profiles | rest of the card, grown on first boot |

- The boot region is updated atomically by switching p1's MBR entry to the
  freshly written half, so firmware/DTB/U-Boot updates are possible and a
  power cut leaves the old half intact.
- Minimum card 8 GiB; high-endurance cards recommended.

## Consequences

Images get larger (about 2.6 GiB before DATA). OS bundles may carry a boot
image. The layout test in `os/tests` asserts these sizes so they cannot drift.

## Implementation notes (P7, 2026-09-27)

- **Offsets** (`board/nexiq/common/genimage.cfg.in`, asserted by
  `os/tests/image-layout.sh`):

  | Region | Offset |
  |---|---|
  | Raw environment copies | 1 MiB and 1.25 MiB |
  | p1, first half of the boot region | 4 MiB (the second half starts at 260 MiB) |
  | p2 | 516 MiB |
  | p3 | 1540 MiB |
  | p4 | 2564 MiB |

  - The image carries DATA at 64 MiB. On first boot `prepare-data.sh` grows it to the end of the
    card (`sfdisk -N 4`, `partx -u`), then formats it, or runs `resize2fs` on an existing
    filesystem.
  - The disk signature `0e5f1c2a` keeps PARTUUIDs `-01`…`-04` stable.
- **The boot region's recovery system** is `recovery/Image` (its own copy of the kernel) and
  `recovery/initramfs.cpio.gz`, not a single `recovery.cpio`. A slot's kernel is exactly what may be
  broken.
- **RAUC compatible strings are per board**, `nexiq-signage-<board>` (`rpi3_64`, `rpi4_64`, `rpi5`,
  `rpizero2w_64`), not one `nexiq-signage-rpi64`. One arm64 compatible would let a Pi 4 bundle, with
  the Pi 4's firmware files and U-Boot in its boot region, install on a Pi 5.
- **SD boot only.** NVMe or USB boot on the Pi 5 needs `fw_env.config` and `system.conf` pointed at
  that device; this is a later change.
- **Still to prove on hardware:** the Pi firmware must find the boot FAT wherever p1 points after a
  switch. QEMU loads U-Boot itself, so only hardware check 15 proves it.
