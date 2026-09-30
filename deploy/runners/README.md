# The self-hosted Buildroot runner

`os-image.yml` builds appliance images on a dedicated machine. A GitHub-hosted
runner starts empty every time, and a Buildroot build from scratch takes hours.
This machine instead keeps each board's tree and the download cache in Docker
volumes, so a nightly build is incremental.

## Machine

- Linux x86_64. Ubuntu 24.04 LTS is recommended.
- 8+ cores, 16+ GB RAM, and **250 GB+ SSD**:
  - four production boards at roughly 15 GB each;
  - the QEMU tree;
  - a shared download cache of several GB;
  - headroom.
- Software:
  - Docker Engine;
  - `qemu-system-aarch64` (package `qemu-system-arm`) for the boot smoke test
    and the A/B update test;
  - `device-tree-compiler` (`fdtoverlay`) and `python3` for the A/B update test;
  - `jq`, `git` and `xz-utils`.
- Nothing else runs on it. It holds no production credentials: it signs OTA
  bundles over PKCS#11 with a key that never leaves the HSM/KMS (P7).

## Register

1. **Create the runner.** In the repository, go to Settings → Actions → Runners →
   New self-hosted runner.
   - Install the runner as an unprivileged `runner` user in the `docker` group.
   - Add the labels **`self-hosted, linux, buildroot`**. `os-image.yml` targets
     exactly these.
2. **Run it as a service:** `sudo ./svc.sh install runner && sudo ./svc.sh start`.
3. **Trigger a first run:** Actions → OS image → Run workflow → board
   `qemu_aarch64`. The first build of each board takes 1–2 hours.

## Hardening

A self-hosted runner executes whatever a workflow tells it to. These rules keep
that to code already trusted:

- **Keep the repository private, or never let pull requests reach this
  runner.** `os-image.yml` has no `pull_request` trigger; keep it that way.
  Under Settings → Actions → General:
  - require approval for all outside collaborators;
  - disable "Run workflows from fork pull requests".
- **Target the runner only from `os-image.yml`.** No other workflow may use the
  `buildroot` label (review that in PRs, and use CODEOWNERS on `.github/`).
- **Use a dedicated host or VM:**
  - no other services and no SSH keys to other systems;
  - automatic security updates;
  - firewall inbound traffic entirely (the runner only connects out).
- **Rebuild rather than repair.** If the host is suspect, reinstall it. The
  volumes are a cache, and a rebuild only costs time.

## Volumes

| Volume | Contents |
|---|---|
| `nexiq-br-<board>` | That board's Buildroot tree, toolchain and output |
| `nexiq-br-dl` | The shared source download cache |
| `nexiq-br-gen` | The defconfig generation tree (`os/docker/gen-defconfigs.sh`) |

Watch free disk with `docker system df -v`. To reclaim space, remove a board's
volume (`docker volume rm nexiq-br-rpi5_prebuilt`); its next build starts
over. Never prune volumes wholesale on a host that also runs anything else.

## When the runner is down

In Actions, run OS image with runner **hosted**. It builds one board on a
GitHub-hosted runner, from scratch (several hours), for a dev or beta image.
Release builds (`device-v*` tags) always wait for the self-hosted runner.

## The nightly A/B update test

After a fully successful nightly build, the `ab-test` job runs the
`rpi3_64_prebuilt` image under `qemu-system-aarch64 -M raspi3b`
(`os/qemu/ab-prepare.sh`, then `os/qemu/ab-test.py`; see `os/README.md`). It
needs up to about 8 GB of scratch space under the runner's temp directory and
takes on the order of an hour under emulation (the job allows four); console
logs of every boot are uploaded as the `ab-test-console` artifact. To run it by hand on the runner after a build:

```sh
os/qemu/ab-prepare.sh /tmp/ab rpi3_64_prebuilt
python3 os/qemu/ab-test.py /tmp/ab          # --slow 2 on a busy host
```

## OTA signing

Nightly and dispatched bundles are signed with the committed development key
(`os/rauc/dev-keys`); only development images trust it. **Release bundles**
(`device-v*` tags) are signed through PKCS#11 with the signer key in the cloud
KMS/HSM, which never leaves it. GitHub holds no part of it: the workflow only
names the key, and the credential that may use it lives on this machine.

1. **The root ceremony** comes first (`os/rauc/release/README.md`): it creates
   the KMS signing key, issues its certificate, and commits
   `os/rauc/release/keyring.pem` and `signing.cert.pem`. Release builds stop
   until those exist.
2. **Install the provider's PKCS#11 module** on the runner, for example:
   - Google Cloud KMS: `libkmsp11.so`, with a YAML config naming the key ring,
     and credentials for a service account allowed only
     `cloudkms.cryptoKeyVersions.useToSign` on that key;
   - AWS CloudHSM: the CloudHSM PKCS#11 library and its client configuration;
   - a YubiHSM 2 or other local HSM: its vendor module.
3. **Name the key and module**, as repository variables (Settings → Secrets
   and variables → Actions → Variables) or in the runner's `.env` file:

   | Name | Example |
   |---|---|
   | `NEXIQ_PKCS11_URI` | `pkcs11:token=nexiq-ota;object=signer-2026` |
   | `RAUC_PKCS11_MODULE` | `/opt/kmsp11/libkmsp11.so` |

   These are not secrets. A PIN, where the module needs one, goes only in the
   runner's `.env` (`RAUC_PKCS11_PIN`) or a `pin-source=file:` URI attribute.
4. **Let the module reach its configuration** inside the signing container.
   `build-bundle.sh` mounts the module's directory; add the other paths and
   variables it needs in the runner's `.env`:

   ```sh
   NEXIQ_PKCS11_MOUNTS="/etc/nexiq/kmsp11.yaml /etc/nexiq/signer-sa.json"
   NEXIQ_PKCS11_ENV="KMS_PKCS11_CONFIG GOOGLE_APPLICATION_CREDENTIALS"
   KMS_PKCS11_CONFIG=/etc/nexiq/kmsp11.yaml
   GOOGLE_APPLICATION_CREDENTIALS=/etc/nexiq/signer-sa.json
   ```
5. **Rehearse** before the first tag: run OS image by dispatch with flavour
   `release` on one board, then sign its build by hand on the runner and
   confirm it verifies against the release keyring:

   ```sh
   NEXIQ_SIGNING=pkcs11 os/rauc/build-bundle.sh rpi4_64_prebuilt /tmp/rehearsal
   ```

## Hardware in the loop (optional)

The emulated test cannot prove the real SD card, the Pi firmware following the
boot-region switch, or the watchdog (`os/tests/hardware-checklist.md`, checks
12–20). A small rig lets the runner repeat them on real boards:

- an **SDWire** (or SD-MUX) per board, so the runner writes the card and then
  hands it to the Pi;
- a **switchable power outlet** (a smart plug with a local API, or a USB relay)
  for power cycles and power cuts;
- a **USB-UART** per board on the runner, for the serial console the harness
  reads;
- optionally a USB stick on a switchable hub, for the recovery check.

`ab-test.py` drives a console and a power switch; a hardware backend for its
`Machine` class (write the card, switch power, open the UART) is the planned
extension. Until it exists, run checks 12–20 by hand for each release
candidate.
