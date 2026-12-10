# Hardware bring-up checklist

Manual procedure. Every check needs pasted evidence — a serial log excerpt or a
command's real output. Do not mark a check done from expectation.

## Setup

- **Pi 3 / Zero 2 W / Pi 4:** 3.3 V USB-UART on GPIO14 (pin 8, TXD), GPIO15
  (pin 10, RXD), GND (pin 6). Console device `ttyAMA0`.
- **Pi 5:** use the dedicated 3-pin **debug connector**, not the GPIO header.
  Its console device is `ttyAMA10`; `ttyAMA0` on a Pi 5 is the GPIO 14/15 UART
  and shows no bootrom or kernel console output.
- Capture to a file: `screen -L -Logfile boot-rpi4.log /dev/ttyUSB0 115200`
  (or `picocom -b 115200 /dev/ttyUSB0`)
- Flash: `sudo dd if=sdcard-rpi4_64.img of=/dev/sdX bs=4M conv=fsync status=progress`
- Save logs under `os/tests/logs/`.

## Check 1 — U-Boot starts

Power on. Expect U-Boot on serial within ~2 s.

Expected: a `U-Boot 20xx.xx` banner, then `Booting NEXIQ slot A from mmc 0:2`.

Failure — nothing at all: the firmware did not chainload U-Boot. Verify
`kernel=u-boot.bin` and `arm_64bit=1` reached the card:

```bash
mdir -i /dev/sdX1 ::/            # or mdir -i boot.vfat ::/ on the image
```

Failure — U-Boot runs but no serial output: `enable_uart=1` missing, or on a
Bluetooth-capable board (Pi 3, Zero 2 W, Pi 4) `dtoverlay=miniuart-bt` missing,
so the console never got UART0. **On a Pi 5, check you are on the debug
connector and that `nexiq-env.txt` on the boot partition says
`console=ttyAMA10,115200`** — the GPIO header UART will stay silent during boot.

## Check 2 — sqfsload works (the design's week-one risk)

This is the single assumption the whole boot design rests on: the kernel lives
inside the squashfs slot.

`CONFIG_BOOTDELAY=0` makes interrupting U-Boot impossible, so temporarily
rebuild with `CONFIG_BOOTDELAY=2` in `os/buildroot/board/nexiq/common/uboot.fragment`,
then at the prompt:

```
U-Boot> sqfsls mmc 0:2 /boot
U-Boot> sqfsload mmc 0:2 ${kernel_addr_r} /boot/Image
```

Expected: `sqfsls` lists `Image`; `sqfsload` reports a byte count matching the
kernel size.

Failure — `Unknown command 'sqfsload'`: the U-Boot fragment did not apply. Check
`output/build/uboot-*/.config` for `CONFIG_CMD_SQUASHFS=y`.

Failure — `Synchronous Abort` or a hang: this is the known `sqfsload` bug class
the design spec flags. **Stop and report it rather than working around it on
hardware.** The documented fallback is kernel-on-FAT with `A/`/`B/`
subdirectories, which is a spec change and must go back through the design.

## Check 3 — kernel boots and the root mounts read-only

Expected on serial: mostly systemd output (kernel messages are suppressed by
`quiet`), then a login prompt on `ttyAMA0`.

```sh
mount | grep ' / '          # expect: squashfs ... (ro,...)
mount | grep /data          # expect: ext4 ... (rw,...)
cat /proc/cmdline           # expect: root=PARTUUID=0e5f1c2a-02 ... ro ... rauc.slot=A
touch /test-write           # expect: Read-only file system
cat /etc/os-release         # expect: PRETTY_NAME="NEXIQ Signage OS"
```

Failure — `Waiting for root device`: the PARTUUID in bootargs does not match the
image's MBR signature. Compare `boot.cmd`'s `nexiq_partuuid_prefix`,
`genimage.cfg.in`'s `disk-signature`, and the real `sfdisk -l` output.

## Check 4 — KMS exists and the player runs

```sh
ls -l /dev/dri/            # expect: card0 (and renderD128)
systemctl status nexiqd nexiq-player
journalctl -u nexiq-player -b --no-pager | tail -40
```

Expected: both units `active (running)`, and the player on the HDMI display —
the NEXIQ splash, then the setup assistant (the device is unprovisioned).

Failure — `ConditionPathExists=/dev/dri/card0 was not met`: `vc4-kms-v3d` is not
applying. Check `config.txt` on p1 and `dmesg | grep -i vc4`.

Failure — flutter-pi exits immediately: read the journal. A missing `libapp.so`
or `icudtl.dat` means the meta-flutter layout is wrong; compare against

```sh
find /usr/share/flutter/nexiq_player -maxdepth 3
```

## Check 5 — boot time under 8 s

The budget is **cold power-on to the first frame of content under 8 s**. Measure it in two
halves, then once end to end.

**The device's own clock** (kernel start onwards). On a NEXIQ OS 1 image:

```sh
nexiqd boot-report            # stages, and the verdict against 8 s
nexiqd boot-report --json     # the same, for the results table
systemd-analyze blame | head -15
systemd-analyze critical-chain nexiq-shell.service
```

The report splits the boot into these stages:

1. The kernel.
2. systemd to the shell.
3. The shell to its first frame.
4. The first frame to content.
5. nexiqd coming up, as a separate line.

The marks come from the shell (`/run/nexiq-shell/first-frame`, `first-content`). They're written
once a boot, so a restarted shell doesn't move them. Content needs a claimed screen with something
published. On an unclaimed screen the report ends at the first frame.

**The stopwatch** (firmware and U-Boot, which no clock on the device sees). Film the power LED and
the panel together at 120 or 240 fps on a phone, and switch on at the wall:

- **Power on:** the first frame where the LED lights.
- **U-Boot's picture:** the first frame where the boot screen appears.
- **Content:** the first frame where content appears.

Pre-kernel time is power-on to the kernel start. Estimate it as the stopwatch's total minus the
report's "kernel start to content".

Record each board in `os/README.md`'s "Measured boot times" table: stopwatch total, pre-kernel,
kernel, systemd to the shell, to content. Repeat three times and record the median.

Also record the **first** boot separately: it formats the empty DATA partition
(`nexiq-data-format.service`) before `/data` mounts. Read
`journalctl -b -o short-monotonic | grep -E "formatting empty|Mounted /data"`.
In QEMU this takes ~9 s; a real card should take a few seconds.

While timing, watch the boot screen: from power-on it must never show text, and the picture must
not change at the hand-over from U-Boot's splash to the shell's first frame (they are the same
image).

If it's over 8 s, `blame` names the culprit. Common ones:

- a DHCP or `network-online.target` wait (`nexiqd.service` deliberately uses `network.target`);
- `systemd-timesyncd` blocking;
- udev settle;
- for content, a program whose pictures are not cached yet.

## Check 6 — power-yank safety

Ten hard power cuts while the player is running. After each power-on:

```sh
mount | grep ' / '
journalctl -b -p err --no-pager | head
dmesg | grep -iE 'ext4.*(error|recovery)'
```

Expected: boots every time. ext4 journal *recovery* on /data is acceptable and
expected; filesystem *errors* are not.

## Check 7 — repeat on every board

Run checks 1–5 on Pi 3, Zero 2 W and Pi 5, and record each board's boot time.

**Pi 5 is the highest-risk board.** U-Boot's BCM2712 support is newer than the
Pi 3/4 paths, and `rpi_arm64_defconfig` defaults `CONFIG_DEFAULT_DEVICE_TREE` to
`bcm2711-rpi-4-b` (the firmware-provided FDT should override it, but that is
exactly the kind of assumption to verify rather than trust). If Pi 5 fails at
U-Boot, report it — do not quietly drop Pi 5 from the supported list.

## Check 8 — clock synchronises without an RTC

The Pi has no battery-backed clock. Until NTP succeeds the system time is before
every TLS certificate's validity window, so the `wss://` cloud connection fails
with a certificate error that looks nothing like a clock problem.

```sh
timedatectl                       # expect: "System clock synchronized: yes"
systemctl status systemd-timesyncd
date -u
journalctl -u nexiqd -b --no-pager | grep -i "certificate\|x509\|tls"
```

Expected: clock synchronised within ~30 s of getting network, and no TLS errors
in the daemon log.

Failure — `System clock synchronized: no`: check the device has DNS and outbound
UDP 123. If the venue blocks NTP, the cloud URL will never connect; that is a
deployment constraint to record, not a device bug.

## Check 9 — the journal survives a reboot

`/var` is a tmpfs, so persistence depends on the journal being redirected to the
data partition.

```sh
ls -ld /var/log/journal           # expect: symlink -> /data/nexiq/journal
journalctl --disk-usage
logger "nexiq persistence probe $(date -u +%s)"
sudo reboot
# after it comes back:
journalctl --list-boots           # expect: more than one boot listed
journalctl -b -1 | grep "nexiq persistence probe"
```

Expected: `--list-boots` shows previous boots and the probe line is still there.

Failure — only the current boot listed: the tmpfiles symlink did not apply
before `systemd-journal-flush`. Check
`systemctl status systemd-tmpfiles-setup` and that `/data` mounted before it.

## Check 10 — a joined Wi-Fi network survives a reboot

NetworkManager's default profile store is inside the read-only squashfs, so this
verifies the keyfile relocation actually works.

```sh
nmcli -t -f ACTIVE,SSID dev wifi   # note the joined SSID
ls -l /data/nexiq/network-connections/
sudo reboot
# after it comes back:
nmcli -t -f ACTIVE,SSID dev wifi   # expect: same SSID rejoined automatically
```

Expected: the profile file exists under `/data/nexiq/network-connections/` and
the device rejoins unattended.

Failure — profile missing or empty directory: NetworkManager did not pick up
`etc/NetworkManager/conf.d/10-nexiq.conf`. Check `nmcli general` and
`journalctl -u NetworkManager -b | grep -i keyfile`.

## Check 11 — the setup network, run by an unprivileged nexiqd

nexiqd runs as `nexiq` and drives NetworkManager through the polkit rule in
`usr/share/polkit-1/rules.d/50-nexiq-networkmanager.rules`. On a unit that has
never been set up (fresh `/data`), with no Ethernet:

```sh
ps -o user,cmd -C nexiqd                     # expect: nexiq /usr/bin/nexiqd
systemctl show nexiqd -p Type -p WatchdogUSec # expect: notify, 30s
ls -ld /data/nexiq/daemon                    # expect: drwxr-x--- nexiq nexiq
nmcli -t -f NAME,DEVICE con show --active    # expect: nexiq-ap on wlan0 (~20 s after boot)
ip -4 addr show wlan0                        # expect: 192.168.4.1/24
ss -ltn                                      # expect: 192.168.4.1:8080 and 127.0.0.1:8090, nothing on 0.0.0.0
```

Then, from a phone: join `NEXIQ-XXXX` with the passphrase on the TV, and
`curl http://192.168.4.1:8080/v1/info`. Open a session with the PIN on the TV
(`POST /v1/session`), provision a real network with a claim intent, and check
that the setup network goes down, the unit joins, and the screen is claimed.
Provision a wrong passphrase once: the setup network must come back within a
minute, with the same PIN.

Failure — `nmcli` errors with "Not authorized": polkit is missing or the rule
did not load. Check `journalctl -u polkit -b` and `pkcheck --action-id
org.freedesktop.NetworkManager.network-control --process $(pidof nexiqd)`.

Failure — nexiqd restarts every 30 s: the watchdog is not being fed. Check
`journalctl -u nexiqd -b | grep -i watchdog`.

## Updates, rollback and recovery (checks 12–20)

These prove P7 on real hardware: the raw U-Boot environment, RAUC's A/B slots,
the boot-region switch, the health gate, the watchdog and recovery. The nightly
emulated test (`os/qemu/ab-test.py`, Pi 3 under QEMU) runs the same scenarios,
but it cannot prove the real SD card, the Pi firmware's reading of the MBR, or
the hardware watchdog. **P7 is signed off on hardware when checks 12–20 pass on
a Pi 3 and a Zero 2 W**; Pi 4 and Pi 5 follow when boards arrive.

Use a **development** image (it trusts the development signing key and allows
root on the console). The test bundles and USB sticks come from the same
build:

```sh
os/docker/build.sh rpi3_64_prebuilt
os/qemu/ab-prepare.sh out/ab rpi3_64_prebuilt   # any board: rpizero2w_64_prebuilt, ...
# out/ab: good.raucb (99.0.1), broken.raucb (99.0.2, nexiqd cannot start),
#         updates.img (a FAT stick with both), rescue.img (only good.raucb)
sudo dd if=out/ab/updates.img of=/dev/sdX bs=4M conv=fsync   # a real USB stick
```

On the unit, the stick mounts with `mkdir -p /run/stick && mount -o ro /dev/sda /run/stick`.

## Check 12 — the raw U-Boot environment and boot counting

```sh
fw_printenv BOOT_ORDER BOOT_A_LEFT BOOT_B_LEFT   # expect: A B, 3, 3
grep -c . /etc/fw_env.config                     # both copies: 0x100000 and 0x140000
rauc status --detailed                           # expect: booted from rootfs.0 (A), marked good
mkdir -p /run/bootfat && mount -o ro /dev/mmcblk0p1 /run/bootfat && ls /run/bootfat; umount /run/bootfat
                                                 # expect: no uboot.env on the FAT
```

Reboot three times and read `BOOT_A_LEFT` after each: it must read 3 every
time (U-Boot takes one attempt and saves; the boot check gives it back).

Failure — `fw_printenv` says "Bad CRC, using default environment" after a
boot: U-Boot and libubootenv disagree on the offsets. Compare
`uboot.fragment` with `/etc/fw_env.config` (`os/tests/uboot.sh` asserts it).

## Check 13 — DATA fills the card

```sh
lsblk -b -o NAME,START,SIZE /dev/mmcblk0   # expect: p4 ends at the end of the card
df -h /data
journalctl -u nexiq-data-format -b 0 --no-pager
```

Reflash, then fill a 32 GB and a 16 GB card: DATA must be the card less
2.5 GiB. On the first boot the journal says "growing … to the end of" and
"formatting empty data partition"; a second boot must do neither.

## Check 14 — an update installs to the other slot and confirms

```sh
cat /sys/class/block/mmcblk0p1/start       # note it (8192 on a fresh card)
rauc install /run/stick/good.raucb
fw_printenv BOOT_ORDER                     # expect: B A
reboot
# after it comes back:
sed -n 's/.*rauc\.slot=\(.\).*/\1/p' /proc/cmdline   # expect: B
. /usr/lib/os-release; echo $VERSION_ID              # expect: 99.0.1
cat /data/nexiq/ota/trial.json             # during the first ~30 s: on trial
cat /data/nexiq/ota/result.json            # then: "outcome":"succeeded"
fw_printenv BOOT_B_LEFT                    # expect: 3
```

Expected: the screen comes back with the player (the gate waits for the first
frame on a unit that has painted before) and the result is `succeeded` within
a minute.

## Check 15 — the boot region switched, and the firmware followed it

The Pi's boot ROM and `start.elf` read the MBR to find the boot FAT;
boot-mbr-switch moves partition 1 between the two halves of the 512 MiB
region. This is the one boot assumption QEMU cannot prove (it loads U-Boot
itself).

```sh
cat /sys/class/block/mmcblk0p1/start       # expect: changed since check 14 (8192 <-> 532480)
sfdisk -d /dev/mmcblk0 | head -8
```

Install `good.raucb` again (it goes to A this time) and reboot: p1 must move
back, and the unit must boot. Do this at least five times in a row.

## Check 16 — a broken update rolls back

```sh
rauc install /run/stick/broken.raucb
echo 180 > /data/nexiq/ota/confirm-deadline     # 3 min instead of 15, for the test
reboot
```

Expected on serial: the broken slot boots three times, each time rebooted
about 3 minutes after boot by `nexiq-trial-failsafe` (nexiqd itself cannot
start, so nothing else would). The fourth boot is the previous slot:

```sh
cat /data/nexiq/ota/result.json      # expect: "outcome":"rolled_back", "version":"99.0.2"
journalctl -b -1 -u nexiq-trial-failsafe --no-pager    # the reboot, on a broken boot
rm /data/nexiq/ota/confirm-deadline
```

## Check 17 — power yank during an install

Start `rauc install /run/stick/good.raucb` and pull the power while it prints
`Copying image to rootfs.N`. Power on. Expected: the slot it had boots,
`rauc status` shows the other slot not bootable, and a second install
completes and confirms. Repeat with the cut during `Copying image to
bootloader` (the boot-region copy): the unit must still boot.

Then let the harness do it 200 times, with the cut at random points from the install's start to
well after it ends (`docs/runbooks/hardware-acceptance.md`, "Power cuts"):

```sh
python3 os/tests/hil/power_cut.py --console /dev/ttyUSB0 \
  --relay 'usbrelay HURTM_1=0' 'usbrelay HURTM_1=1' \
  --bundle /run/stick/good.raucb --cycles 200 --log power-cut-<board>.csv
```

Pass means 200 cycles with no "bad" row. Every boot comes back to a good slot, or to recovery,
which is counted apart. Keep the CSV with the board's results.

## NEXIQ OS 1 display and service checks

Record the image version, board revision, HDMI ports, monitor models, negotiated
modes and starting device ID. Use a disposable SD card for destructive checks.

1. Boot the Pi with its HDMI display attached. Check that the default mode
   follows the display's EDID. Open **Settings › Display** and check the active
   mode against the monitor's input information. Test an alternate mode.
   Leave the remote untouched and time the return to the original mode. Repeat
   with **Restore previous mode**, then with **Keep mode**. Reboot to verify
   automatic selection again.
2. On a two-port test board, select **Settings › Display › Output playback ›
   Mirrored** after owner approval. Use monitors with different advertised
   modes. Open Settings while content plays and confirm the second display
   keeps showing signage. Unplug and reconnect the secondary during video.
   Record frame timing on the primary and verify that the second resumes.
   Open each port in Display Settings and choose **Identify this output**.
   Repeat through the cloud Identify command with its `output` argument.
   Verify the other display keeps its program and an unplugged target is
   rejected.
3. Enter **Restore signed software** on an enrolled device. Try a corrupt
   package, then a valid signed USB package. Record the live percentage,
   failure, and success states. After reboot, verify the same device ID, Wi-Fi
   and cached program. Repeat through cloud recovery with an approved rescue.
4. Enter **Factory reset** after owner approval. Enter an incorrect phrase
   and then `CANCEL`. Verify identity, network and cache remain. Enter the
   flow again and type `ERASE NEXIQ DATA`. Verify that the Setup Assistant
   returns and the old local identity, profiles and content are gone.
5. Starting from the exact supported OS 0 release, record identity, Wi-Fi
   and cached content, then install the same-board signed migration bundle.
   Check the new slot confirms and still has that data with the network
   disconnected. Repeat from OS 0 with an unconfirmed trial to verify
   rollback and data preservation.
6. On the RK3588 pilot, record the physical jack for each DRM port by
   connecting one cable at a time. Assign different published programs to both
   outputs in the cloud console. Reboot offline and verify each port still
   plays its cached assignment. Change a single assignment from the phone,
   reconnect the device and verify the other port keeps its program.
7. Open the phone remote for the assigned secondary port. Send arrows, OK and
   Back. Record the command results and confirm the primary selection stays put.
   Open TV Home on the primary and verify the secondary keeps playing. Remove
   the secondary assignment, unplug and replug the cable, and verify the
   old targeted keys fail when the port is inactive or mirrored.
8. With distinct programs on both displays, restart only the second
   `nexiq-content` process on the development image. Record which process
   served which port, restart timing, and whether the primary skipped frames.
   Repeat a secondary cable disconnect under video load. Record which display
   shows the controls when the primary is removed. Record any failure before
   advertising the profile.
9. Repeat Bluetooth setup and owner approval on physical iOS and Android
   phones. Include an expired challenge and the setup-network fallback.
   Record the app build, OS version, shell state and daemon result for each
   transition.

### Rockchip image qualification

- **RK3588, two HDMI.** Use a frozen revision and its licensed boot inputs.
  The [engineering CAD](../../hardware/CURRENT-ENGINEERING/README.md) names
  HDMI0 on the right edge and HDMI1 on the lower edge. Match those jacks to
  the DRM connector IDs from the actual device tree and pilot logs. Record
  the DDR loader, eMMC geometry and readback, watchdog, media stack, signed
  normal and recovery boot, and power-cut outcomes for both slots.
- **RK3566, one HDMI.** Freeze the independently designed schematic and
  memory, storage, power and recovery paths before implementing the device
  tree or boot image. Run the same single-display, update, security and soak
  checks on this board. The [RK3566 option](../../hardware/consumer-product/RK3566-option.md)
  records which inputs are pending.
- Keep each board's boot-chain evidence and update compatibility separate.
  Reject an image for the other board and retain the exact release candidate
  digests with the test logs. Signed OTA verification and authenticated
  normal/recovery boot each need their own evidence.
- Run a 24-hour media test before the seven-day mixed pilot. Repeat on every
  advertised board/output profile with video and images, network loss,
  disconnect/reconnect, program changes, recovery and thermal load. Record
  restart counts, memory and GPU/decoder behavior and frame timing per port.

On the OS 1 pilot, capture the connector mapping and service evidence from the
local development console. Run this once with each cable configuration.

```sh
for port in /sys/class/drm/card*-HDMI-A-*; do
  [ -r "$port/status" ] || continue
  printf '%s ' "${port##*/}"
  cat "$port/status"
  [ -s "$port/edid" ] && sha256sum "$port/edid"
done
systemctl show -p NRestarts nexiq-shell nexiqd
journalctl -b -u nexiq-shell -u nexiqd --no-pager
```

## Check 18 — recovery

```sh
fw_setenv BOOT_A_LEFT 0; fw_setenv BOOT_B_LEFT 0
reboot
```

Expected: "NEXIQ recovery: every slot failed to boot" on the screen and on
serial; the unit reconnects to the cloud as itself, with slot `recovery`, and
reports a `recovery.entered` event. Insert the rescue stick (`rescue.img`): it
installs `good.raucb`, reboots into it, and that slot confirms. Repeat with the
bundle left on DATA instead (`mkdir -p /data/nexiq/ota/recovery` and copy it
there before zeroing the counters): recovery installs it and removes it. With
Ethernet unplugged, recovery must join the Wi-Fi the unit last used.

## Check 19 — the hardware watchdog

```sh
wdctl                                       # expect: bcm2835_wdt, timeout 15 s, armed by systemd
systemctl show -p RuntimeWatchdogUSec       # expect: 15s
echo 1 > /proc/sys/kernel/sysrq; echo c > /proc/sysrq-trigger
```

Expected: the kernel panics and the board resets on its own within ~15 s,
then boots normally. A board that stays hung has no working watchdog: stop and
report it.

## Check 20 — refused bundles

```sh
# on the build host: the same rootfs, as an older release and for another board
os/rauc/build-bundle.sh rpi3_64_prebuilt out/old --version 0.0.1
rauc install /run/stick/nexiq-signage-rpi3_64-0.0.1.raucb   # expect: refused (min-bundle-version)
rauc install /run/stick/<a bundle built for rpi4_64>         # expect: refused (compatible)
rauc install /run/stick/<a bundle signed by any other key>   # expect: refused (signature)
```

Each must fail before anything is written: `rauc status` is unchanged and the
unit keeps booting the same slot.

## Video (checks 21–24)

The cloud makes two renditions of every video: H.264 High ≤1080p30 for Pi 3,
Zero 2 W and Pi 4, and HEVC Main ≤2160p60 for Pi 5. The screen downloads the
one for its board into `/data/nexiq/daemon/assets` (named by SHA-256), and the player
plays that file through GStreamer. Upload the test videos from the admin, put
each alone in a playlist, and send it to the screen.

## Check 21 — decoders are found

```sh
cat /sys/class/video4linux/*/name   # Pi 3/Zero 2 W/Pi 4: bcm2835-codec-decode; Pi 4/5: rpi-hevc-dec
ls /usr/lib/gstreamer-1.0 | grep v4l2   # expect: libgstvideo4linux2.so and libgstv4l2codecs.so
journalctl -u nexiqd | grep playback.software_decode   # expect: nothing
```

## Check 22 — a video plays in hardware, to its end, and loops

With a 60 s 1080p video playing:

```sh
top -bn1 | grep flutter-pi          # expect: well under one core (software decode pegs every core)
journalctl -u nexiq-player | grep -i 'video'   # expect: no errors
```

Expected: smooth playback, no tearing, and the video starts again when it
ends. A proof-of-play row appears in Reports for each loop, lasting ~60 s.
Put an image after it: the image shows after the video, not in the middle.

## Check 23 — a 1 GB video, offline

Upload a ~1 GB video from the phone. Once it is ready and on the screen,
pull the network cable (or turn off the Wi-Fi) and reboot.

```sh
ls -l /data/nexiq/daemon/assets              # the rendition, named by its SHA-256
sha256sum /data/nexiq/daemon/assets/<name>   # expect: the name
```

Expected: after the reboot it plays with no network. Cut the network midway
through the first download instead: when the network is back the download
resumes from the `.part` file rather than starting over.

## Check 24 — 24-hour soak

Leave a playlist of two videos and an image running for 24 hours.

```sh
journalctl -u nexiq-player -u nexiqd -p warning --since -24h   # expect: nothing new
systemctl show -p NRestarts nexiq-player                      # expect: 0
free -m; vcgencmd measure_temp; vcgencmd get_throttled        # memory steady; throttled=0x0
```

Expected: no restarts, no memory growth, and Reports shows plays for all 24
hours.

## Bluetooth setup (checks 25–30)

These prove P13 (ADR 0018) on real radios. The Go end-to-end test drives a fake radio; only a board
can prove BlueZ, the Broadcom firmware on the UART, and the phones' own stacks. Use a
**development** image: it trusts the development grant key (`os/ble/dev-grant-keys`). Start from a
fresh `/data`, with no Ethernet. You need an iPhone on iOS 18 or later, an iPhone on iOS 17, and an
Android 12+ phone, each with a development build of the app, signed in as an owner of the demo org.

## Check 25 — the radio is up, and the screen advertises

```sh
systemctl is-active bluetooth                 # expect: active
bluetoothctl show | grep -E "Powered|Name"    # expect: Powered: yes
journalctl -u nexiqd -b | grep -i bluetooth   # expect: no "no Bluetooth here"
nmcli -t -f NAME con show --active            # expect: no nexiq-ap
```

In nRF Connect on a phone, `NEXIQ-XXXX` shows the service `67fb0001-…`, with 9 bytes of service
data starting `01`. The TV shows "Bring your phone close".

Failure — `Powered: no` or no controller: check `dmesg | grep -i -E "hci|brcm"` for the firmware
load, and that `miniuart-bt` is in `config.txt`.

## Check 26 — setup with the code, on each phone

For each phone: open Add Screen. The screen is listed (on iOS 18, also through "Show Nearby
Screens", the system card; on Android, "Show nearby devices"). Tap it. The TV and the phone show the
same 4 digits. Confirm, pick the venue's Wi-Fi, and check the screen is claimed and appears in the
fleet. Time it from the tap to "is ready".

Then, on a fresh `/data` again: provision a wrong password once. The phone must return to the
network list with "couldn't join", and the right password must then work on the same connection.

## Check 27 — setup with no code (pre-assigned)

In the platform console, ship the screen to the demo org (Inventory). Reset it to a fresh `/data`
and set it up from a phone. No code is asked for, and the TV never needs confirming.

## Check 28 — after the claim

```sh
journalctl -u nexiqd -b | grep -i -E "ble|bluetooth"
```

In nRF Connect: no `67fb0001` service any more. There is a `67fb0002` advertisement with no name,
whose 8-byte token changes every 15 minutes. A phone signed in to another organization is refused
by the owner service.

## Check 29 — "Screen nearby" with the app closed

On each phone turn on More → Settings → Screens nearby, then swipe the app away (on iOS, lock the
phone instead: force-quitting stops background scans). Power up a fresh screen within a metre. The
notification must appear within 30 s, and tapping it must open the sheet on that screen.

## Check 30 — Wi-Fi and Bluetooth together, and the fallback

- On a Pi 3 and a Zero 2 W (one chip for both radios), keep a phone connected over Bluetooth while
  the screen joins Wi-Fi. The join must succeed, and the connection must stay up until the claim.
- Pick "Set Up Another Way" on the TV: the setup network (check 11) must come up and work end to
  end. With `systemctl stop bluetooth` on a fresh unit, the setup network must come up by itself.

## Recording results

Add the measured numbers to `os/README.md` under "Measured boot times", and any
board quirks under "Known board caveats".

| Board | Boot to first frame | sqfsload | Notes |
|---|---|---|---|
| Pi 4 | | | |
| Pi 3 | | | |
| Zero 2 W | | | |
| Pi 5 | | | |

Updates (checks 12–20), with the log file for each:

| Board | 12 env | 13 DATA | 14 install | 15 boot region | 16 rollback | 17 power cut | 18 recovery | 19 watchdog | 20 refusals |
|---|---|---|---|---|---|---|---|---|---|
| Pi 3 | | | | | | | | | |
| Zero 2 W | | | | | | | | | |
| Pi 4 | | | | | | | | | |
| Pi 5 | | | | | | | | | |

Video (checks 21–24):

| Board | 21 decoders | 22 hardware playback | 23 1 GB offline | 24 soak |
|---|---|---|---|---|
| Pi 3 | | | | |
| Zero 2 W | | | | |
| Pi 4 | | | | |
| Pi 5 | | | | |

Bluetooth (checks 25–30), with the phone and OS version for each:

| Board | 25 advertises | 26 code (iOS 18 / iOS 17 / Android) | 27 grant | 28 after claim | 29 nearby | 30 coexistence and fallback |
|---|---|---|---|---|---|---|
| Pi 3 | | | | | | |
| Zero 2 W | | | | | | |
| Pi 4 | | | | | | |
| Pi 5 | | | | | | |
