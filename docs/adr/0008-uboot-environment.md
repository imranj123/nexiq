# 0008 — U-Boot environment stored raw and redundant on the boot medium

Status: Accepted — frozen before the first unit ships · Date: 2026-09-25

## Context

A/B boot counting writes the U-Boot environment on every boot. It was stored in
`uboot.env` on the FAT boot partition: a FAT write on every boot of a device whose
power is pulled daily risks corrupting the only partition that boots it.

## Decision

- The environment lives raw on the boot medium in the gap before the boot region,
  in two redundant copies (`CONFIG_ENV_IS_IN_MMC`, `CONFIG_SYS_REDUNDAND_ENVIRONMENT`):
  16 KiB each at 1 MiB and 1.25 MiB. U-Boot always writes the older copy, so a
  torn write leaves the other valid.
- Linux reads and writes it with libubootenv through a matching
  `/etc/fw_env.config`, which RAUC uses to set `BOOT_ORDER` and `BOOT_x_LEFT`.
- `boot.cmd` decrements the chosen slot's counter and saves before booting it;
  after the attempts are exhausted in both slots it boots `recovery.cpio`.

## Consequences

The FAT boot partition is never written during a normal boot. Offsets are shared
by U-Boot's config fragment and `fw_env.config`; a test asserts they agree.

## Implementation notes (P7, 2026-09-27)

- **U-Boot 2026.01 renamed the symbols:** `CONFIG_ENV_REDUNDANT`, `CONFIG_ENV_MMC_DEVICE_INDEX=0`
  and `CONFIG_ENV_MMC_EMMC_HW_PARTITION=0`, with `CONFIG_ENV_IS_IN_FAT` off
  (`board/nexiq/common/uboot.fragment`).
- **The image writes no initial environment.** On a fresh card U-Boot finds none and uses its
  defaults, `boot.cmd` sets `BOOT_ORDER=A B` and both counters to 3, and the first `saveenv` writes
  both copies. `os/tests/uboot.sh` asserts that `boot.cmd` is written this way.
- **`boot.cmd` runs `env default -k -a` before `saveenv`.** A saved environment would otherwise pin
  the defaults (load addresses, `bootcmd`) of whichever U-Boot first saved it, across boot-region
  updates. `-k` keeps what the defaults don't define: the slot state and the board code's
  `fdt_addr`.
- **A slot whose kernel won't load** gets `reset`: the attempt was already counted and saved.
- **Recovery** boots `recovery/Image` with `recovery/initramfs.cpio.gz` and
  `rauc.external nexiq.recovery=1`, and leaves the counters at 0 until an install marks a slot.
- **The counters come back only through mark-good.** On every boot `nexiqd system boot` marks a slot
  that is not on trial good. A slot on trial confirms through the health gate, or is rebooted at its
  deadline by nexiqd, or by `nexiq-trial-failsafe` when nexiqd itself is what broke.
