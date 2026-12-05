#!/usr/bin/env python3
"""Check that an OS 1 image has usable, unambiguous approval trust keys."""
import base64
import binascii
from pathlib import Path
import sys

try:
    keys = {}
    for line in Path(sys.argv[1]).read_text().splitlines():
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        kid, encoded = line.split(" ", 1)
        key = base64.b64decode(encoded.strip(), validate=True)
        if not kid or len(key) != 32 or kid in keys:
            raise ValueError("invalid or duplicate approval key")
        keys[kid] = key
    if not keys:
        raise ValueError("empty approval keyring")
except (OSError, ValueError, binascii.Error, IndexError) as error:
    print(f"OS 1 management requires a valid approval keyring: {error}", file=sys.stderr)
    sys.exit(1)
