#!/usr/bin/env python3
"""Audit an extracted release root and its compiled U-Boot configuration.

This verifies shipped configuration, not physical debug access or watchdog
reset behavior. Those require the bench records in the appliance runbook.
"""
import argparse
import pathlib
import re
import sys


def audit(root, uboot):
    errors = []
    def read(path):
        file = root / path
        return file.read_text() if file.is_file() else ""
    if "VARIANT_ID=release" not in read("usr/lib/os-release"):
        errors.append("not a release root")
    shadow = read("etc/shadow")
    if not re.search(r"^root:[!*]:", shadow, re.M):
        errors.append("root password is not locked")
    for name in ("getty@", "serial-getty@", "console-getty", "emergency", "rescue"):
        file = root / f"etc/systemd/system/{name}.service"
        if not file.is_symlink() or str(file.readlink()) != "/dev/null":
            errors.append(f"{name}.service is not masked")
    forbidden = {"sshd", "dropbear", "telnetd", "gdbserver"}
    for file in root.rglob("*"):
        if file.name in forbidden and (file.is_file() or file.is_symlink()):
            errors.append(f"debug/login server shipped: {file.relative_to(root)}")
    for path in (
        "usr/bin/nexiq-dev", "usr/lib/nexiq/developer.enabled",
        "etc/systemd/system/nexiq-shell.service.d/developer.conf",
        "etc/systemd/system/nexiqd.service.d/developer.conf",
    ):
        if (root / path).exists():
            errors.append(f"developer access shipped: {path}")
    watchdog = read("etc/systemd/system.conf.d/10-nexiq-watchdog.conf")
    if not re.search(r"^RuntimeWatchdogSec=(?!0(?:s)?$)\S+", watchdog, re.M):
        errors.append("hardware watchdog not configured")
    if not read("etc/rauc/keyring.pem"):
        errors.append("RAUC trust keyring missing")
    if uboot is not None:
        config = uboot.read_text()
        if "CONFIG_BOOTDELAY=-2" not in config:
            errors.append("compiled bootloader allows autoboot interruption")
    return errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=pathlib.Path)
    parser.add_argument("--uboot-config", type=pathlib.Path, required=True)
    args = parser.parse_args()
    errors = audit(args.root, args.uboot_config)
    for error in errors:
        print(f"FAIL: {error}", file=sys.stderr)
    if errors:
        return 1
    print("Release configuration audit passed; physical/debug/watchdog gates remain open.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
