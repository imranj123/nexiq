#!/usr/bin/env bash
# The hardware-in-the-loop harnesses' own logic (os/tests/hil), with fakes for
# the console and the relay. Running them on a bench is in
# docs/runbooks/hardware-acceptance.md.
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh
if PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s os/tests/hil -p '*_test.py' >/dev/null 2>&1; then
  pass 'the power-cut harness cuts within the window, restores, and judges good, recovery and bricked boots'
else fail 'power-cut harness tests (python3 -m unittest discover -s os/tests/hil -p "*_test.py")'; fi
finish
