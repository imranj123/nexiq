# CM5 verified-format artifact tooling

These tools build the separate `nexiq-signage-cm5-verified-v1` format. They are not wired into the
current CM5 development image, RAUC slot layout or U-Boot policy. Production CM5 builds remain
blocked. Generating a verity tree alone does not authenticate boot or prevent an unsigned kernel
from mounting the original squashfs directly.

`mk-root.py ROOT.squashfs NEW_OUTPUT_DIR` requires squashfs 4.0/zstd, pads it to 4096-byte blocks, creates
format-1 SHA-256 dm-verity data without a mutable superblock, appends the hash tree, and verifies
the result with real `veritysetup`. It refuses existing output directories. `root.verity` is the
combined data/tree; `root.json` is **unsigned build metadata**, to be embedded in the signed
initramfs rather than loaded from storage as boot-time authority. A new random salt is generated
for each build. No encryption or secrets are involved in this format.

The OS Docker image includes cryptsetup's host verification tools. The regression creates a real
squashfs and rejects modified data blocks, modified hash blocks and a substituted root hash.
This checks artifacts in userspace, not kernel dm-verity behavior on the CM5.

`mk-slot.py` embeds strict metadata (including the OS version) in a small initramfs, signs a FIT
configuration binding kernel/initramfs/device tree, and verifies both its required control-DTB
key and image hashes with the pinned U-Boot 2026.01 host tools. Target helpers and dependencies
must be executable AArch64 ELF. Required kernel features must be built in, including zstd and
dm-verity; `CONFIG_PANIC_TIMEOUT=10` resets a failed PID1 handoff. The initramfs creates a read-only
linear mapping past the fixed 128 MiB FIT region, then a verity mapping with restart-on-corruption,
and mounts only that verified device. It refuses ambiguous slot/device selection, invalid metadata
and direct-root fallback. Root slots need at least 128 MiB plus the combined root/tree size; this
differs from the legacy squashfs partition layout.

```sh
MKIMAGE=/path/to/u-boot-2026.01/tools/mkimage \
FIT_CHECK_SIGN=/path/to/u-boot-2026.01/tools/fit_check_sign \
python3 os/verified-boot/mk-slot.py --root /path/to/root-artifacts \
  --target /path/to/target --kernel /path/to/Image --kernel-config /path/to/linux/.config \
  --dtb /path/to/prepared-cm5.dtb --control /path/to/u-boot-control.dtb \
  --keys /path/to/reviewed-fit-keys --version 1.2.3 --out /path/to/new-slot-artifacts
```

The key directory supplies `nexiq.key`/`nexiq.crt`; no key is generated or committed by the builder.
Use temporary development keys for this bring-up tooling. Production key custody/HSM integration
and rotation remain open. The returned `control.dtb` must be incorporated into the authenticated
U-Boot/Pi boot artifact; putting it beside an unsigned bootloader provides no trust. The input
CM5 DTB must include reviewed display overlays and the necessary firmware fixups. Host fixtures
are minimal ELF/DTB data and do not demonstrate a bootable kernel, display or userspace.

Outputs include `slot.itb`, `slot.img` (FIT region followed by root/tree), `control.dtb`, and a
hash record with `boot_chain_verified: false`. External `root.json`, `root.meta` and `artifacts.json`
are build/review inputs; at boot, the authoritative metadata is only inside the authenticated
initramfs. The OS version is authenticated there, with the security epoch and its floor (`--security-epoch`,
default `os/security/epoch`; `--floor secure-element` on production boards, which puts `nexiq-se` in
the initramfs). The initramfs refuses a root whose epoch is below the secure element's counter, and
fails closed on a chip it can't read (ADR 0027).
Kernel-verified dm-verity, trusted boot policy and independent rescue are still acceptance gates.

Run all payload tests with both pinned tool paths set as above:
`python3 -m unittest discover -s os/verified-boot -p '*_test.py'`. Without `FIT_CHECK_SIGN`, FIT tests
are explicitly skipped as build-gated; root/parser/mapping tests still run in the OS suite. The
CM5 verified kernel fragment is a future-format input, not enabled by the current defconfig.

See [ADR 0019](../../docs/adr/0019-cm5-boot-trust.md). Authenticated U-Boot control DTB, restricted
environment/boot paths, firmware device-tree overlays, signed independent recovery, slot layout
and sacrificial-unit tests are required before enabling this format on hardware.

References: [kernel dm-verity format](https://www.kernel.org/doc/html/latest/admin-guide/device-mapper/verity.html),
[U-Boot signed FIT configurations](https://docs.u-boot.org/en/v2026.01/usage/fit/signature.html#signed-configurations).
