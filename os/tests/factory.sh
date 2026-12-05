#!/usr/bin/env bash
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh
if PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s os/factory -p '*_test.py'; then
  pass 'factory dry run verifies signed artifacts, evidence binding and record preservation'
else fail 'factory dry-run regression suite'; fi
finish
