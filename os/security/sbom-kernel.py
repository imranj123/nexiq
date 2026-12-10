#!/usr/bin/env python3
"""Give the SBOM's custom kernel its real version: sbom-kernel.py SBOM LINUX_MAKEFILE

The Raspberry Pi kernel is built from a git tree, so Buildroot records its
version as "custom" and a scanner would match it against every kernel CVE
ever filed. The built tree's top Makefile says what it is (VERSION,
PATCHLEVEL, SUBLEVEL); the component gets that version and the matching
CPE. Without a built kernel (a configured-only tree) the SBOM is left alone
and cve-scan.py says the kernel was not scanned.
"""

import json
import re
import sys


def kernel_version(makefile_text):
    fields = {}
    for key in ("VERSION", "PATCHLEVEL", "SUBLEVEL"):
        m = re.search(rf"^{key}\s*=\s*(\d+)\s*$", makefile_text, re.MULTILINE)
        if not m:
            return None
        fields[key] = m.group(1)
    return f"{fields['VERSION']}.{fields['PATCHLEVEL']}.{fields['SUBLEVEL']}"


def stamp(sbom, version):
    for c in sbom.get("components", []):
        if c.get("bom-ref") == "linux" and c.get("version") == "custom":
            c["version"] = version
            c["cpe"] = f"cpe:2.3:o:linux:linux_kernel:{version}:*:*:*:*:*:*:*"
            return True
    return False


def main(argv):
    if len(argv) != 3:
        print(__doc__.splitlines()[0], file=sys.stderr)
        return 2
    try:
        with open(argv[2], encoding="utf-8") as f:
            version = kernel_version(f.read())
    except FileNotFoundError:
        return 0
    if not version:
        print(f"sbom-kernel: no version in {argv[2]}", file=sys.stderr)
        return 1
    with open(argv[1], encoding="utf-8") as f:
        sbom = json.load(f)
    if stamp(sbom, version):
        with open(argv[1], "w", encoding="utf-8") as f:
            json.dump(sbom, f, indent=2)
            f.write("\n")
        print(f"sbom-kernel: linux {version}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
