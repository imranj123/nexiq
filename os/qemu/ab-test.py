#!/usr/bin/env python3
"""Emulated A/B update test: a real Raspberry Pi 3 image under qemu -M raspi3b.

    ab-test.py DIR [--slow N]

DIR is what ab-prepare.sh wrote: the SD image, whose DATA partition holds the
bundles in /data/ab (USB does not enumerate under the Pi kernel in QEMU).
The whole update path runs as on a unit: U-Boot's boot counting and raw
environment, RAUC with the boot-mbr-switch region and verity bundles, the
health gate, the trial deadline, recovery. QEMU is started once per boot with
-no-reboot, so every reboot the guest asks for ends the process, and killing
it is a power cut. The harness logs in on the serial console as root, which
only development images allow.

Scenarios, in order, each starting where the last one left the unit:
  1. first boot: slot A, marked good; DATA (and its filesystem) grown to the
     end of the card
  2. update: the good bundle installs to B; B boots on trial and confirms;
     the boot region switched halves
  3. power cut in the middle of an install: the unit still boots the slot
     it had
  4. broken update: its nexiqd cannot start; the slot is rebooted at its
     deadline until U-Boot falls back (3 boots); the rollback is recorded
  5. recovery: with both slots out of attempts U-Boot boots recovery, which
     installs the bundle left for it on DATA; the unit boots it and confirms

Console logs of every boot go to DIR/logs/. --slow multiplies every timeout.
"""

from __future__ import annotations

import argparse
import codecs
import json
import os
import re
import subprocess
import sys
import threading
import time

SLOW = 1.0


class Failure(Exception):
    pass


class Timeout(Failure):
    pass


def t(seconds: float) -> float:
    return seconds * SLOW


class Console:
    """A serial console over a process's stdin/stdout. Everything read is kept
    (and logged); expect() looks at what arrived after the last match."""

    def __init__(self, proc: subprocess.Popen, log=None):
        self.proc = proc
        self.log = log
        self.buf = ""
        self.pos = 0
        self.n = 0
        self.closed = False
        self.cond = threading.Condition()
        threading.Thread(target=self._read, daemon=True).start()

    def _read(self) -> None:
        dec = codecs.getincrementaldecoder("utf-8")(errors="replace")
        fd = self.proc.stdout.fileno()
        while True:
            try:
                chunk = os.read(fd, 4096)
            except OSError:
                chunk = b""
            text = dec.decode(chunk, final=not chunk).replace("\r", "")
            with self.cond:
                self.buf += text
                if not chunk:
                    self.closed = True
                self.cond.notify_all()
            if self.log and text:
                self.log.write(text)
                self.log.flush()
            if not chunk:
                return

    def tail(self, n: int = 40) -> str:
        return "\n".join(self.buf.splitlines()[-n:])

    def expect(self, pattern: str, timeout: float) -> re.Match:
        rx = re.compile(pattern, re.S)
        deadline = time.monotonic() + timeout
        with self.cond:
            while True:
                m = rx.search(self.buf, self.pos)
                if m:
                    self.pos = m.end()
                    return m
                left = deadline - time.monotonic()
                if left <= 0 or self.closed:
                    why = "the machine stopped" if self.closed else f"{timeout:.0f}s passed"
                    raise Timeout(f"waiting for {pattern!r}: {why}; last console lines:\n{self.tail()}")
                self.cond.wait(min(left, 1.0))

    def send(self, text: str) -> None:
        self.proc.stdin.write(text.encode())
        self.proc.stdin.flush()

    def sh(self, cmd: str, timeout: float = 120, check: bool = True) -> tuple[int, str]:
        """Run cmd in the logged-in shell: (exit status, output). The markers
        are built so the terminal's echo of the command line never matches."""
        self.n += 1
        n = self.n
        self.send(f"echo @@{n}'<'@@; {cmd}; echo @@{n}:$?@@\n")
        m = self.expect(rf"@@{n}<@@\n(.*?)@@{n}:(\d+)@@", timeout)
        rc, out = int(m.group(2)), m.group(1)
        if check and rc != 0:
            raise Failure(f"`{cmd}` exited {rc}:\n{out}")
        return rc, out

    def value(self, expr: str, timeout: float = 60) -> str:
        """The output of a shell command substitution, on one line."""
        self.n += 1
        n = self.n
        self.send(f"echo \"@@{n}\"\"=$({expr})@@\"\n")
        return self.expect(rf"@@{n}=(.*?)@@", timeout).group(1).strip()

    def login(self, timeout: float) -> None:
        self.expect(r"login: ", timeout)
        time.sleep(1)
        self.send("root\n")
        for _ in range(12):
            try:
                self.sh("stty -echo 2>/dev/null || true", timeout=10)
                return
            except Timeout:
                continue
        raise Failure("no shell after logging in as root (only development images allow it)\n" + self.tail())


class Machine:
    def __init__(self, d: str):
        self.d = d
        self.logs = os.path.join(d, "logs")
        os.makedirs(self.logs, exist_ok=True)
        self.boots = 0
        self.proc: subprocess.Popen | None = None
        self.console: Console | None = None
        self.logfile = None

    def start(self) -> Console:
        self.stop()
        self.boots += 1
        self.logfile = open(os.path.join(self.logs, f"boot-{self.boots:02d}.log"), "w", encoding="utf-8")  # noqa: SIM115
        cmd = [
            "qemu-system-aarch64", "-M", "raspi3b",
            "-kernel", os.path.join(self.d, "u-boot.bin"),
            "-dtb", os.path.join(self.d, "qemu.dtb"),
            "-drive", f"file={os.path.join(self.d, 'sd.img')},if=sd,format=raw",
            "-serial", "stdio", "-serial", "null", "-monitor", "none", "-display", "none",
            # No network device: the unit reaches no cloud, and the gate
            # passes on the player API serving, as on a unit that is offline.
            "-nic", "none",
            "-no-reboot",
        ]
        print(f"--- boot {self.boots}", flush=True)
        self.proc = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
        self.console = Console(self.proc, self.logfile)
        return self.console

    def wait_exit(self, timeout: float) -> None:
        """The guest rebooted (or powered off): QEMU exits under -no-reboot."""
        assert self.proc
        try:
            self.proc.wait(timeout)
        except subprocess.TimeoutExpired:
            raise Timeout(f"the unit did not reboot within {timeout:.0f}s; last console lines:\n{self.console.tail()}") from None

    def power_cut(self) -> None:
        assert self.proc
        self.proc.kill()
        self.proc.wait()

    def stop(self) -> None:
        if self.proc and self.proc.poll() is None:
            self.proc.kill()
            self.proc.wait()
        if self.logfile:
            self.logfile.close()
            self.logfile = None


# ---- what the unit says about itself ----------------------------------------------

def booted_slot(c: Console) -> str:
    return c.value(r"sed -n 's/.*rauc\.slot=\([AB]\).*/\1/p' /proc/cmdline")


def env(c: Console, name: str) -> str:
    return c.value(f"fw_printenv -n {name} 2>/dev/null")


def version(c: Console) -> str:
    return c.value(". /usr/lib/os-release; echo $VERSION_ID")


def boot_region_start(c: Console) -> int:
    return int(c.value("cat /sys/class/block/mmcblk0p1/start"))


def result(c: Console) -> dict:
    raw = c.value("cat /data/nexiq/ota/result.json 2>/dev/null")
    try:
        return json.loads(raw) if raw else {}
    except json.JSONDecodeError:
        return {}


def wait_result(c: Console, want: dict, timeout: float) -> dict:
    deadline = time.monotonic() + timeout
    got: dict = {}
    while time.monotonic() < deadline:
        got = result(c)
        if all(got.get(k) == v for k, v in want.items()):
            return got
        time.sleep(5)
    raise Failure(f"update result {got or 'missing'}, want {want}")


def check(cond: bool, what: str) -> None:
    if not cond:
        raise Failure(what)
    print(f"ok: {what}", flush=True)


def install(c: Console, bundle: str) -> None:
    c.sh(f"rauc install /data/ab/{bundle}", timeout=t(1800))


def reboot(m: Machine, c: Console) -> None:
    c.send("sync; systemctl reboot\n")
    m.wait_exit(t(300))


# ---- the scenarios ----------------------------------------------------------------

def first_boot(m: Machine, v: dict, st: dict) -> None:
    c = m.start()
    c.login(t(900))
    check(booted_slot(c) == "A", "a fresh card boots slot A")
    check(version(c) == v["image_version"], f"running the image's release ({v['image_version']})")
    # U-Boot took one of A's attempts; the boot check gave it back.
    check(env(c, "BOOT_A_LEFT") == "3", "slot A marked good at boot (BOOT_A_LEFT=3)")
    card = int(c.value("cat /sys/class/block/mmcblk0/size"))
    start = int(c.value("cat /sys/class/block/mmcblk0p4/start"))
    size = int(c.value("cat /sys/class/block/mmcblk0p4/size"))
    check(card - (start + size) < 2048, f"DATA grown to the end of the card ({size >> 11} MiB)")
    fs = int(c.value("df -k /data | awk 'NR==2 {print $2}'"))
    check(fs > (1 << 20) + (256 << 10), f"and its filesystem with it ({fs >> 10} MiB)")
    st["p1"] = boot_region_start(c)


def update(m: Machine, v: dict, st: dict) -> None:
    c = m.console
    install(c, "good.raucb")
    check(env(c, "BOOT_ORDER").startswith("B"), "the install puts B first")
    reboot(m, c)
    c = m.start()
    c.login(t(900))
    check(booted_slot(c) == "B", "the updated slot B boots")
    check(version(c) == v["good"], f"running the update ({v['good']})")
    wait_result(c, {"slot": "B", "version": v["good"], "outcome": "succeeded"}, t(300))
    check(True, "B passed the health gate and confirmed (result: succeeded)")
    check(env(c, "BOOT_B_LEFT") == "3", "B marked good (BOOT_B_LEFT=3)")
    p1 = boot_region_start(c)
    check(p1 != st["p1"], f"the boot region switched halves (p1 at sector {st['p1']} -> {p1})")
    st["p1"] = p1


def power_cut(m: Machine, v: dict, _: dict) -> None:
    c = m.console
    c.send("rauc install /data/ab/good.raucb\n")
    c.expect(r"Copying image to rootfs\.\d", t(900))
    time.sleep(3)
    m.power_cut()
    print("power cut during the copy", flush=True)
    c = m.start()
    c.login(t(900))
    check(booted_slot(c) == "B", "after the power cut the unit boots the slot it had (B)")
    check(version(c) == v["good"], "and the release it had")


def broken_update(m: Machine, v: dict, _: dict) -> None:
    c = m.console
    install(c, "broken.raucb")
    c.sh("echo 180 > /data/nexiq/ota/confirm-deadline")
    reboot(m, c)
    tries = 0
    while True:
        c = m.start()
        c.login(t(900))
        slot = booted_slot(c)
        if slot == "B":
            break
        check(slot == "A", f"boot {m.boots}: the broken update boots (slot {slot})")
        tries += 1
        if tries > 3:
            raise Failure("the broken slot booted more than 3 times")
        # Nothing of nexiqd runs; the failsafe reboots it at the deadline.
        m.wait_exit(t(900))
    check(tries == 3, f"U-Boot gave the broken slot its 3 attempts, then fell back ({tries})")
    check(version(c) == v["good"], "back on the release that worked")
    wait_result(c, {"slot": "A", "version": v["broken"], "outcome": "rolled_back"}, t(120))
    check(True, "the rollback is recorded (result: rolled_back)")
    c.sh("rm -f /data/nexiq/ota/confirm-deadline")


def recovery(m: Machine, v: dict, _: dict) -> None:
    c = m.console
    # Left for recovery (a hard link: the same filesystem, nothing copied).
    c.sh("mkdir -p /data/nexiq/ota/recovery && ln -f /data/ab/good.raucb /data/nexiq/ota/recovery/good.raucb")
    c.sh("fw_setenv BOOT_A_LEFT 0 && fw_setenv BOOT_B_LEFT 0")
    reboot(m, c)
    c = m.start()
    c.expect(r"NEXIQ recovery: every slot failed to boot", t(900))
    check(True, "with both slots out of attempts U-Boot boots recovery")
    c.expect(r"NEXIQ recovery: DATA mounted", t(120))
    c.expect(r"NEXIQ recovery: installing /data/nexiq/ota/recovery/good\.raucb", t(600))
    check(True, "recovery finds the bundle left for it on DATA")
    c.expect(r"NEXIQ recovery: installed; rebooting into it", t(1800))
    m.wait_exit(t(300))
    c = m.start()
    c.login(t(900))
    slot = booted_slot(c)
    check(slot in ("A", "B"), f"the unit boots the slot recovery installed ({slot})")
    check(version(c) == v["good"], f"running {v['good']}")
    check(c.value("ls /data/nexiq/ota/recovery/ 2>/dev/null") == "", "recovery removed the bundle it installed")
    wait_result(c, {"slot": slot, "version": v["good"], "outcome": "succeeded"}, t(300))
    check(True, "and it confirms")


SCENARIOS = [
    ("first boot", first_boot),
    ("update", update),
    ("power cut during an install", power_cut),
    ("broken update rolls back", broken_update),
    ("recovery installs what it finds", recovery),
]


def main() -> int:
    global SLOW
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("dir")
    ap.add_argument("--slow", type=float, default=float(os.environ.get("NEXIQ_AB_SLOW", "1")))
    args = ap.parse_args()
    SLOW = args.slow
    with open(os.path.join(args.dir, "ab.json"), encoding="utf-8") as f:
        v = json.load(f)
    m = Machine(args.dir)
    st: dict = {}
    passed = []
    try:
        for i, (name, fn) in enumerate(SCENARIOS, 1):
            print(f"=== {i}. {name}", flush=True)
            start = time.monotonic()
            fn(m, v, st)
            passed.append(name)
            print(f"=== {i}. {name}: passed ({time.monotonic() - start:.0f}s)", flush=True)
    except Failure as e:
        print(f"FAIL ({len(passed) + 1}. {SCENARIOS[len(passed)][0]}): {e}", file=sys.stderr, flush=True)
        return 1
    finally:
        m.stop()
    print(f"all {len(passed)} scenarios passed in {m.boots} boots")
    return 0


if __name__ == "__main__":
    sys.exit(main())
