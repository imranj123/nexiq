#!/usr/bin/env bash
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh
if PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s os/verified-boot -p '*_test.py'; then
  pass 'verified-root artifacts and initramfs reject corruption, invalid metadata and unsafe boot selection'
else fail 'verified-root artifact regression suite'; fi
finish
