#!/usr/bin/env python3
"""Cut a screen's power at random moments during an update, and check every boot comes back.

    power_cut.py --console /dev/ttyUSB0 --relay 'usbrelay HURTM_1=0' 'usbrelay HURTM_1=1'
                 --bundle /run/stick/nexiq-signage-rpi4_64-9.9.9.raucb [--cycles 200]
                 [--window 120] [--boot-timeout 180] [--log power-cut.csv] [--seed N]

Bench setup (os/tests/hardware-checklist.md, "power cut during an install"):
- a development image (root login on the serial console);
- a USB-UART on the console pins (115200 8N1);
- a relay switching the screen's power, driven by two shell commands, one
  for off and one for on (usbrelay, a smart plug's CLI, a GPIO);
- an update bundle on a USB stick plugged into the screen. Its version must
  be newer than both slots', so RAUC installs it every time.

Each cycle logs in, starts `rauc install`, cuts the power after a random
delay within the window (so the cut lands before, during and after the
write), restores it, and waits for the boot. It passes when the screen comes
back to a login and RAUC reports a booted slot that is good, or when it
comes back in recovery, which is the designed fallback (counted apart).
It fails when no login appears within the boot timeout: a screen that
doesn't come back is a brick in the field.
"""

import argparse
import csv
import json
import os
import random
import re
import subprocess
import sys
import termios
import time

PROMPT = re.compile(rb"[#$] $")
LOGIN = re.compile(rb"login: ?$")


class Console:
    """The screen's serial console, raw, at 115200 8N1."""

    def __init__(self, path):
        self.fd = os.open(path, os.O_RDWR | os.O_NOCTTY | os.O_NONBLOCK)
        attrs = termios.tcgetattr(self.fd)
        attrs[0] = attrs[1] = attrs[3] = 0
        attrs[2] = termios.CS8 | termios.CREAD | termios.CLOCAL
        attrs[4] = attrs[5] = termios.B115200
        termios.tcsetattr(self.fd, termios.TCSANOW, attrs)
        self.buffer = b""

    def write(self, text):
        os.write(self.fd, text.encode() + b"\n")

    def wait(self, pattern, timeout):
        """Reads until pattern matches the end of the output; returns what was read, or None."""
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            try:
                chunk = os.read(self.fd, 4096)
            except BlockingIOError:
                chunk = b""
            if chunk:
                self.buffer += chunk
                if pattern.search(self.buffer.rstrip(b"\r\n") + b" ") or pattern.search(self.buffer):
                    out, self.buffer = self.buffer, b""
                    return out
            else:
                time.sleep(0.05)
        return None

    def run(self, command, timeout=30):
        """Runs a shell command, returning its output (between the echo and the prompt)."""
        self.buffer = b""
        self.write(command)
        out = self.wait(PROMPT, timeout)
        if out is None:
            return None
        lines = out.decode(errors="replace").replace("\r", "").split("\n")
        return "\n".join(lines[1:-1])


class Relay:
    """Two shell commands: power off, power on."""

    def __init__(self, off, on):
        self.off_cmd, self.on_cmd = off, on

    def off(self):
        subprocess.run(self.off_cmd, shell=True, check=True)  # noqa: S602 - the operator's own command

    def on(self):
        subprocess.run(self.on_cmd, shell=True, check=True)  # noqa: S602


def login(console, timeout):
    """Waits for the login prompt (or a shell already open) and logs in as root."""
    console.write("")
    if console.wait(LOGIN, timeout) is None:
        return False
    console.write("root")
    return console.wait(PROMPT, 15) is not None


def judge(status_json, system_state, cmdline):
    """What a boot came back as: good, recovery or bad (with why)."""
    if "rauc.slot=recovery" in cmdline or "nexiq.recovery" in cmdline:
        return "recovery", "came back in recovery"
    try:
        status = json.loads(status_json)
    except (TypeError, ValueError):
        return "bad", "rauc status unreadable"
    booted = status.get("booted")
    for group in status.get("slots", []):
        for _, slot in group.items():
            if slot.get("state") == "booted":
                good = slot.get("boot_status") == "good"
                if not good:
                    return "bad", f"booted slot {booted} is {slot.get('boot_status')}"
                if system_state.strip() not in ("running", "starting"):
                    return "bad", f"systemd is {system_state.strip()}"
                return "good", f"slot {booted}"
    return "bad", "no booted slot"


def cycle(n, console, relay, bundle, window, boot_timeout, rng, sleep=time.sleep):
    """One cycle; returns a row for the log."""
    delay = round(rng.uniform(0, window), 1)
    console.run(f"(rauc install {bundle} >/dev/null 2>&1 &)", timeout=10)
    sleep(delay)
    relay.off()
    sleep(3)
    started = time.monotonic()
    relay.on()
    if not login(console, boot_timeout):
        return {"cycle": n, "cut_after_s": delay, "outcome": "bad", "detail": "no login: did not come back",
                "boot_s": ""}
    boot_s = round(time.monotonic() - started, 1)
    status = console.run("rauc status --output-format=json 2>/dev/null")
    state = console.run("systemctl is-system-running") or ""
    cmdline = console.run("cat /proc/cmdline") or ""
    outcome, detail = judge(status, state, cmdline)
    return {"cycle": n, "cut_after_s": delay, "outcome": outcome, "detail": detail, "boot_s": boot_s}


def main(argv=None):
    p = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    p.add_argument("--console", required=True)
    p.add_argument("--relay", nargs=2, required=True, metavar=("OFF", "ON"))
    p.add_argument("--bundle", required=True, help="the bundle's path on the screen")
    p.add_argument("--cycles", type=int, default=200)
    p.add_argument("--window", type=float, default=120, help="seconds after starting the install to cut within")
    p.add_argument("--boot-timeout", type=float, default=180)
    p.add_argument("--log", default="power-cut.csv")
    p.add_argument("--seed", type=int, default=int(time.time()))
    a = p.parse_args(argv)
    rng = random.Random(a.seed)
    console, relay = Console(a.console), Relay(*a.relay)
    relay.on()
    if not login(console, a.boot_timeout):
        print("power-cut: no login prompt on the console to start from", file=sys.stderr)
        return 2
    counts = {"good": 0, "recovery": 0, "bad": 0}
    with open(a.log, "w", newline="", encoding="utf-8") as f:
        out = csv.DictWriter(f, ["cycle", "cut_after_s", "outcome", "detail", "boot_s"])
        out.writeheader()
        print(f"power-cut: seed {a.seed}, {a.cycles} cycles, cutting within {a.window} s")
        for n in range(1, a.cycles + 1):
            row = cycle(n, console, relay, a.bundle, a.window, a.boot_timeout, rng)
            out.writerow(row)
            f.flush()
            counts[row["outcome"]] += 1
            print(f"{n:4d}  cut at {row['cut_after_s']:6.1f} s  {row['outcome']:8s} {row['detail']}")
            if row["outcome"] == "bad" and row["detail"].startswith("no login"):
                break  # a screen that didn't come back needs a person, not more cycles
    print(f"\n{counts['good']} good, {counts['recovery']} in recovery, {counts['bad']} bad; log: {a.log}")
    return 1 if counts["bad"] else 0


if __name__ == "__main__":
    sys.exit(main())
