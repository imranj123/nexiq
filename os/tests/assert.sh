#!/usr/bin/env bash
# Shared assertion helpers for NEXIQ OS tests.
set -uo pipefail

_fails=0

fail() { printf 'FAIL: %s\n' "$1" >&2; _fails=$((_fails+1)); }
pass() { printf 'ok: %s\n' "$1"; }

assert_absent() {
  if [ -e "$1" ]; then fail "$1 should not exist"; else pass "$1 absent"; fi
}

assert_file() {
  if [ -f "$1" ]; then pass "$1 exists"; else fail "$1 missing"; fi
}

assert_grep() { # file pattern description
  if grep -qE "$2" "$1" 2>/dev/null; then pass "$3"; else fail "$3 (pattern '$2' not in $1)"; fi
}

assert_no_grep() { # file-or-dir pattern description
  if grep -rqE "$2" "$1" 2>/dev/null; then fail "$3 (pattern '$2' still present in $1)"; else pass "$3"; fi
}

finish() {
  if [ "$_fails" -gt 0 ]; then printf '\n%d assertion(s) failed\n' "$_fails" >&2; exit 1; fi
  printf '\nall assertions passed\n'; exit 0
}
