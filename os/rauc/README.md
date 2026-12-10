# Updates (RAUC)

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Units update A/B with [RAUC](https://rauc.io), against the frozen layout, env
and PKI in [ADR 0007](../../docs/adr/0007-appliance-partition-layout.md),
[ADR 0008](../../docs/adr/0008-uboot-environment.md) and
[ADR 0009](../../docs/adr/0009-ota-signing-pki.md).

## On the unit

`post-build.sh` writes `/etc/rauc/system.conf` for each board.

| Setting | Value |
|---|---|
| `compatible` | `nexiq-signage-<board>` (`rpi3_64`, `rpizero2w_64`, `rpi4_64`, `rpi5`). The `_prebuilt` variants install the same system. A bundle for another board is refused, because its kernel and DTBs would not boot. |
| Slots | `rootfs.0` (bootname A, p2) and `rootfs.1` (B, p3), written raw. `bootloader.0` is the 2 × 256 MiB boot region at 4 MiB (`boot-mbr-switch`): RAUC writes the half p1 does not point at, then switches p1's MBR entry to it. |
| Slot switching | U-Boot's `BOOT_ORDER` and `BOOT_<slot>_LEFT`, through `fw_setenv`/`fw_printenv` and `/etc/fw_env.config`. `boot.cmd` takes an attempt on every boot. `rauc status mark-good` (the health gate, P7.3) gives the attempts back. |
| Bundles | Verity format only (`bundle-formats=-plain`). |
| Trust | `/etc/rauc/keyring.pem` with `check-crl=true` and `check-purpose=codesign`. A development image carries `dev-keys/keyring.pem`; a release image carries `release/keyring.pem`, and the build fails without it. |
| Anti-rollback | `min-bundle-version` is the image's own version. Rolling a unit back means shipping the old content in a bundle with a *higher* version, signed like any other. That is the "authorised recovery" of ADR 0009. |
| After an install | `nexiqd rauc post-install` records the new slot as on trial in `/data/nexiq/ota/trial.json`. Until it confirms, a failed boot counts against it and U-Boot falls back. |
| Health gate | nexiqd asks root to mark the slot good (`/run/nexiq/confirm` → `nexiqd system confirm`) once it is healthy. `nexiq-trial-deadline.timer` reboots a slot still on trial after 15 min (`/data/nexiq/ota/confirm-deadline` overrides it, in seconds, 60 or more); when the update broke nexiqd itself, `nexiq-trial-failsafe` applies the same rule without it. The outcome is in `/data/nexiq/ota/result.json` and reported to the cloud once. |
| Recovery | With every slot out of attempts, U-Boot boots `recovery/Image` and `recovery/initramfs.cpio.gz` from the boot region (`board/nexiq/common/recovery`). It installs a bundle from a USB stick or from `/data/nexiq/ota/recovery/` with the same `rauc`, `system.conf` and keyring, then reboots into it. |
| State | RAUC's slot status is in `/data/nexiq/rauc`. |

RAUC is built standalone, without D-Bus, so the same `rauc` works in the
recovery initramfs.

Useful on a development unit:

```bash
rauc status --detailed          # slots, booted slot, what is good or bad
fw_printenv BOOT_ORDER BOOT_A_LEFT BOOT_B_LEFT
rauc install /data/update.raucb # from a file on the unit
cat /data/nexiq/ota/trial.json  # a slot on trial after an install
```

## Building a bundle

Once a board is built:

```bash
os/rauc/build-bundle.sh rpi4_64_prebuilt out/            # signed with the dev key
os/rauc/build-bundle.sh rpi4_64_prebuilt out/ --no-boot  # rootfs only
os/rauc/build-bundle.sh rpi4_64_prebuilt out/ --version 1.4.1
```

It runs `mkbundle.sh` in the build container with that board's host `rauc`.
The bundle carries `rootfs.squashfs` and `boot.vfat`, with its compatible and
version read from the build. Before the script succeeds, the bundle is
verified exactly as a unit checks it: the same compatible, the CRL, and the
codeSigning purpose. Outside the container, `mkbundle.sh --images … --target …`
does the same with any `rauc`.

For a supported Raspberry Pi OS 0 → OS 1 migration, pass `--from-os0` to
`build-bundle.sh` with the matching unattended OS 1 build. The signed bundle
targets the same board's OS 0 installer and contains the OS 1 root and boot
region. Keep the normal OS 1 bundle for later updates. Qualify both the
successful upgrade and rollback from the exact source release before rollout.

### Signing

| `NEXIQ_SIGNING` | Signer | Trusted by |
|---|---|---|
| `dev` (default) | `dev-keys/signing.{cert,key}.pem`, committed on purpose | development images only |
| `pkcs11` | the release signer, whose key never leaves the KMS/HSM | release images |

Release signing needs these variables:

```bash
NEXIQ_SIGNING=pkcs11
NEXIQ_PKCS11_URI='pkcs11:token=…;object=…'     # the signing key in the KMS/HSM
RAUC_PKCS11_MODULE=/usr/lib/…/kms_pkcs11.so     # the provider's PKCS#11 module
RAUC_PKCS11_PIN=…                               # if the module wants one
NEXIQ_SIGNING_CERT=os/rauc/release/signing.cert.pem   # default
NEXIQ_KEYRING=os/rauc/release/keyring.pem             # default
```

- **On CI:** only `device-v*` tags sign this way, on the self-hosted runner.
  The runner's cloud identity may use the key for signing and nothing else
  ([deploy/runners/README.md](../../deploy/runners/README.md)).
- **Local test:** SoftHSM stands in for the KMS (`os/tests/rauc.sh` exercises
  the development path).

### The development PKI

`dev-keys/gen.sh` made it. The certificates and CRL are backdated to 2020,
because a unit's clock may sit at its build time until NTP syncs.
Regenerating it invalidates every development bundle signed before. The
production PKI is made once, offline: see `release/README.md`.
