# NEXIQ OS — agent guide

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The appliance OS: Buildroot 2026.02 images for Raspberry Pi (Pi 3 B+, Zero 2 W, Pi 4, Pi 5).
QEMU is CI-only and cannot show the player (no GPU). Local testing is a Pi.
A/B updates with RAUC, a read-only root. `os/README.md` is the reference. This file is what bit us on
real hardware, so it isn't learned twice.

## Build, test, ship

- **Build:** `NEXIQ_PLATFORM=linux/amd64 os/docker/build.sh <board> [targets]` (for example
  `rpi3_64_prebuilt nexiqd-rebuild nexiq-player-reconfigure all`). The Dart VM under emulation
  sometimes dies with "Unexpected EINTR": retry the build, up to three times. It isn't your change.
- **After a fragment or defconfig change,** regenerate the defconfigs
  (`NEXIQ_PLATFORM=linux/amd64 os/docker/gen-defconfigs.sh`) and re-apply one to an existing build:
  `build.sh <board> nexiq_<board>_defconfig`, as its own run. `build.sh` configures only when there's
  no `.config`, so a reused build keeps the old options silently. Then `<package>-dirclean` the
  packages whose options changed.
- **The target tree is reused between builds.** Post-build must undo what it no longer wants (a
  unit link it stopped making), not only add. A stale power-off link kept the boot screen at
  shutdown.
- **NEXIQ OS 1 images** are the `*_os1` boards (`rpi3_64_os1` and so on): the common and board
  fragments, then `nexiq_os1.fragment`, which swaps Flutter, the player and `nexiq-splash` for
  `nexiq-shell` (`shell/`). The shell starts from udev when the DRM device appears, and U-Boot's
  splash is the shell's own first frame (`shell/assets/boot`, rendered by `nexiq-preview`).
- **A development OS 1 image previews itself:** the shell runs with `--preview-port 8091` (a drop-in
  that only development post-build writes), and the token is in the journal and on About. Drive it with
  `nexiq-preview mcp --remote http://<pi>:8091 --token <t>` (`shell/PREVIEW.md`). Release images drop
  both the drop-in and `nexiq-preview`.
- **Verify:** `bash os/tests/verify-image.sh <board>`.
- **Static tests:** `os/tests/run-all.sh`, in a Debian container with `git` and `python3`. Every
  change here comes with a test in `os/tests/`. `assert_grep` patterns are regular expressions, so
  escape `.`, `(` and `$`. `finish` must be a suite's last line: checks after it never run.
- **Versions:** an update must be newer than what the screen runs (`NEXIQ_OS_VERSION=0.0.9`). A
  `0.0.0-*` image sets no RAUC floor.
- **Update bundle:** `os/rauc/build-bundle.sh <board> <out>`, signed with the development key. Publish
  it to a local cloud with `nexiqctl os-release import` (see `docs/runbooks/ota.md`). Its `-notes` are
  what the phone shows as "What's new": write them for people.
- **A Pi on the LAN against the local cloud:** `NEXIQ_CHANNEL=local
  NEXIQ_LOCAL_CLOUD_URL=ws://<lan-ip>:8787/v1/connect`, plus S3 published on the LAN (the README's
  "A real screen on the LAN"). Release builds refuse the local channel.

## Reading a Pi's log

A Pi has no network console in development images. Read its journal from its SD card:

```bash
sudo rm -rf /tmp/nexiq-sd && mkdir -p /tmp/nexiq-sd && sudo /opt/homebrew/opt/e2fsprogs/sbin/debugfs \
  -R "rdump /nexiq/journal /tmp/nexiq-sd" /dev/disk6s4 && sudo chown -R $(whoami) /tmp/nexiq-sd
docker run --rm -v /tmp/nexiq-sd/journal:/j:ro debian:trixie-slim bash -c \
  "apt-get -qq update; apt-get -qq install -y systemd >/dev/null; journalctl -D /j --list-boots; journalctl -D /j -b 0 -o short-iso"
```

- The person runs the `sudo` part; the partition number can change (`diskutil list external`).
- Use `journalctl`, not `grep` on the file: messages over 512 bytes are stored compressed.
- **A Pi has no real-time clock.** Right after a boot the journal shows the time saved at the last
  shutdown. Order boots with `--list-boots`, never by timestamp alone.

## Rules the hardware taught us

- **The root is read-only squashfs.** Anything written at run time goes to `/run` (tmpfs) or `/data`.
  RAUC's default mount prefix `/mnt/rauc` failed every install until `mountprefix=/run/rauc`.
- **RAUC 1.15 gives system handlers no `RAUC_MF_VERSION`** (only bundle hooks get it). The
  post-install reads the version from `$RAUC_BUNDLE_MOUNT_POINT/manifest.raucm`. Check RAUC's source
  (`output/build/rauc-*/src`) before assuming a variable exists.
- **The post-install handler runs from the system being updated, not the new one.** A fix to it helps
  the update after next; a fix on the confirming side (the new system) helps now.
- **Video on a Pi 3:** flutter-pi copies a frame that isn't a dmabuf into a GBM buffer one row as
  wide as the frame is long, past VC4's 2048 limit, and every frame was dropped. Our patch
  (`package/nexiq-flutter-pi/0002-*`) copies into rows of 2048 instead. That copy, one new buffer
  per frame, is what later froze a clip that had been playing: the player asks the ISP
  (`v4l2convert`) for linear RGB dmabufs instead (`hardwareVideoPipeline`), fitted inside the
  panel with square pixels. A Pi 3 is capped at 720p: at 1080p it locked around 20 fps and
  flickered as frames were dropped. A stalled picture is opened once more at 720p. `0003-*` turns
  `capture-io-mode=dmabuf` on for `v4l2h264dec` (the old check only matched `v4l2video*dec`, so the
  Pi's decoder never took it), drops a late frame instead of holding the last one, and samples
  the texture linearly. The player unit ranks the hardware decoder first and FFmpeg's H.264 out
  (`GST_PLUGIN_FEATURE_RANK=v4l2h264dec:MAX,avdec_h264:NONE`). `v4l2h264dec` exists only with
  `BR2_PACKAGE_GST1_PLUGINS_GOOD_PLUGIN_V4L2_PROBE=y`: without it GStreamer says "No decoder
  available for type video/x-h264", and it decoded in software all along. A hand-written pipeline
  (`qtdemux ! h264parse ! v4l2h264dec …`) never linked for that reason; `uridecodebin` does, now
  that the decoder is registered.
- **Undervoltage throttles the Pi and looks like a player bug.** The journal line is
  `hwmon hwmon1: Undervoltage detected!` Check it before chasing frame time. A phone charger or a
  thin cable does it; the supply wants 5.1 V at 2.5 A. The firmware slows the CPU and GPU, and
  video stalls, until the voltage recovers.
- **A Pi 3 B+ has taken cloud updates** (Bluetooth setup first, then OTA on the local channel).
  Rebuild only the packages that changed. The new version must be newer than the card's
  `min-bundle-version`, on the channel the organization follows, and the bundle link must be the
  LAN address of S3, not `localhost`. The offer runs from the cloud's worker, about once a minute,
  and only while the screen is online.
- **Bluetooth on the mini-UART** follows the VPU clock: keep `core_freq=250` on Pi 3 and Zero 2 W.
  Legacy advertising is 31 bytes, flags included.
- **Tools on macOS:** `/bin/bash` is 3.2. Under `set -u` an empty array fails: expand it as
  `${A[@]+"${A[@]}"}`. There is no `timeout` command.
- **A restart** keeps the boot screen up with a moving bar (`nexiq-splash --shutdown`,
  `nexiq-splash-shutdown.service`, on `reboot.target` only: at power-off it read as starting again).
  Anything that takes over the display on the way down orders after the player's stop.
