# Hardware acceptance

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

What has to be shown on real boards before NEXIQ screens are sold. So far only a Pi 3 B+ has booted
the OS. Each section ends in a pass criterion and a record. A result counts only once the record is
in `os/README.md` ("Measured boot times") or attached to the plan task
(`docs/superpowers/plans/2026-10-23-os-sellable.md`, phase F).

**Sacrificial units.** OTP is permanent: a wrong key hash bricks the board for good. Anything that
programs OTP, or locks the secure element's configuration, runs first on boards marked
**SACRIFICIAL** with a paint pen, and they never ship. Keep at least three: one to break, one to
confirm the fix, one spare.

## The bench

- The board, a known-good supply (5.1 V, 5 A for CM5), and a USB-UART on the console pins.
- A relay on the supply's mains or DC side, driven from the host (a USB HID relay with `usbrelay`,
  or a smart plug with a CLI).
- A phone that films at 120 or 240 fps, for boot timing.
- USB sticks: a good bundle, a bad bundle (boots, then fails its health check), and a recovery stick.

## 1. Boot time

`os/tests/hardware-checklist.md` check 5: `nexiqd boot-report`, plus the stopwatch. Three runs per
board; record the median.

**Pass:** under 8 s from power-on to content.

## 2. Power cuts

`os/tests/hil/power_cut.py`, 200 cycles per board, with the cut anywhere from the install's start
to after its end (checklist check 17). Run it once with a bundle that has a boot region, and once
`--no-boot`.

**Pass:** no "bad" row. A boot that comes back in recovery is allowed but counted. Above 2 in 200,
look at why before going on.

## 3. Watchdogs

| Hang | How | Expected |
|---|---|---|
| The kernel | `echo c > /proc/sysrq-trigger` (needs `CONFIG_MAGIC_SYSRQ`) or a busy loop at RT priority | Reset within 15 s (`RuntimeWatchdogSec=15s`), then the same slot boots |
| PID 1 | `kill -STOP 1` | Reset within 15 s: systemd stops petting the hardware watchdog |
| nexiqd | `kill -STOP $(pidof nexiqd)` | systemd restarts it within 30 s (`WatchdogSec=30s`); the screen keeps playing |
| The shell | `kill -STOP $(pidof nexiq-shell)` | The picture freezes. Record what happens. Today nothing restarts a stopped (not dead) shell, so decide whether it needs `WatchdogSec` |
| A reboot that hangs | Hold a unit's stop job (a test unit with `ExecStop=sleep 600`), then `reboot` | Reset within 2 min (`RebootWatchdogSec=2min`) |
| Recovery | Boot recovery, then `kill -STOP 1` | Reset within 30 s (`watchdog -t 10 -T 30` in recovery's init) |

**Pass:** every row as expected, timed from the console's timestamps.

## 4. The secure element (ATECC608)

On a SACRIFICIAL unit first, then on one production-configured unit.

1. Before provisioning: `nexiq-se public-key` and `nexiq-se counter` refuse (the chip isn't locked).
2. Provision with the factory tool (`os/factory`), which locks the configuration, data and slot 0.
3. `nexiq-se public-key` returns 64 bytes and `nexiq-se sign` a 64-byte signature that verifies
   against it. Check this with `nexiqd identity --json`.
4. No command reads slot 0's private key: try `atcab_read_zone` on slot 0 from a test build, and
   expect a refusal.
5. The floor counter (ADR 0027):
   - `nexiq-se counter` gives 0.
   - `raise-counter 1` gives 1; `raise-counter 0` still gives 1.
   - `raise-counter 30` is refused.
   - Pull the power during a raise to 5, and the counter reads 4 or 5, never less.
6. Install a release whose epoch is higher, and let it confirm: the counter rises after
   `mark-good`, not before. A release that fails its trial leaves the counter alone.

**Pass:** every step as written. Record the chip's serial and the counter before and after.

## 5. Verified boot and OTP (CM5, after plan phase D)

ADR 0019's acceptance, on SACRIFICIAL units only until every row passes:

| Case | Expected |
|---|---|
| A signed slot from the current release | Boots |
| Its kernel, initramfs, device tree, `config.txt` or root changed by one byte | Doesn't boot that slot; falls back |
| A slot signed with the wrong key | Doesn't boot; falls back |
| An unsigned boot path (a USB stick, the network, the EEPROM's rescue) | Refused, unless signed with the same key |
| A correctly signed slot older than the floor (counter above its epoch) | Doesn't boot; falls back |
| Both slots bad | Recovery boots, signed and independently versioned |
| The secure element missing or unlocked | Fails closed |

Only then, on one SACRIFICIAL unit, program the customer key's hash into OTP. Repeat the whole
table on it, then on a second unit. Production units are programmed at the factory with the same
key, from `os/factory`'s signed plan.

**Pass:** every row, on two units. Record the U-Boot configuration and the hashes of the signed
artifacts (`artifacts.json`).

## 6. Long run

Seven days on a production-configured unit, playing a real menu with video, through nightly
updates on the dev channel. Watch the frame stats (`journalctl -u nexiq-shell | grep "frame stats"`):

- `jank 0`;
- no undervoltage lines;
- no growth in memory (`nexiqd`'s metrics);
- every update confirmed.

**Pass:** all of that, for seven days.
