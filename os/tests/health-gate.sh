#!/usr/bin/env bash
# The A/B health gate (os/rauc/README.md): the units that settle, confirm and
# time out a slot on trial, as post-build enables them.
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

B=os/buildroot/board/nexiq/common
U=$B/rootfs-overlay/usr/lib/systemd/system

assert_grep "$U/nexiq-ota-boot.service" '^ExecStart=/usr/bin/nexiqd system boot$' 'the boot check runs nexiqd as root'
assert_grep "$U/nexiq-ota-boot.service" '^RequiresMountsFor=/data$'              'with the update state mounted'
assert_grep "$U/nexiq-ota-boot.service" '^Before=nexiqd\.service'                'before nexiqd reads it'
assert_grep "$U/nexiq-confirm.path" '^PathExists=/run/nexiq/confirm$'            'nexiqd asks by raising a flag'
assert_grep "$U/nexiq-confirm.service" '^ExecStart=/usr/bin/nexiqd system confirm$' 'root marks the slot good'
assert_grep "$U/nexiq-install.path" '^PathExists=/run/nexiq/install$'            'nexiqd asks for an install by raising a request'
assert_grep "$U/nexiq-install.service" '^ExecStart=/usr/bin/nexiqd system install$' 'root runs rauc install'
assert_grep "$U/nexiq-install.service" '^Environment=NEXIQ_DATA=/data/nexiq/daemon$' 'bundles only from nexiqd''s own directory'
assert_grep "$U/nexiq-install.service" '^TimeoutStartSec=1h$'                       'a large bundle has time to install'
assert_grep "$U/nexiqd.service" '^ReadWritePaths=.*/data/nexiq/daemon'              'where nexiqd keeps the bundles it downloads'
assert_grep "$U/nexiq-trial-deadline.timer" '^OnUnitActiveSec=1min$'             'the deadline is checked every minute'
assert_grep "$U/nexiq-trial-deadline.service" '^ExecStart=/usr/bin/nexiqd system deadline$' 'root reboots a slot that never confirms'
# nexiqd writes the flag in its own runtime directory, which the path unit watches.
assert_grep "$U/nexiqd.service" '^RuntimeDirectory=nexiq$'                      'the flag directory is /run/nexiq'
assert_grep "$U/nexiqd.service" 'Environment=NEXIQ_RUN_DIR=/run/nexiq'           'nexiqd raises flags there'

# A bundle can break nexiqd itself: the deadline then falls back on a script.
assert_grep "$U/nexiq-trial-deadline.service" '^OnFailure=nexiq-trial-failsafe\.service$' 'a failed deadline check hands over to the failsafe'
assert_grep "$U/nexiq-trial-failsafe.service" '^ExecStart=/usr/lib/nexiq/trial-failsafe$' 'which needs no nexiqd'
F="$B/rootfs-overlay/usr/lib/nexiq/trial-failsafe"
[ -x "$F" ] && pass 'trial-failsafe is executable' || fail 'trial-failsafe is not executable'
fs="$(mktemp -d)"
mkdir -p "$fs/proc" "$fs/data/nexiq/ota" "$fs/bin"
printf '#!/bin/sh\necho "$*" >> "%s/rebooted"\n' "$fs" > "$fs/bin/systemctl"
chmod +x "$fs/bin/systemctl"
# failsafe CMDLINE UPTIME TRIAL [DEADLINE] -> "reboot" or "stay"
failsafe() {
  rm -f "$fs/rebooted" "$fs/data/nexiq/ota/confirm-deadline"
  echo "$1" > "$fs/proc/cmdline"; echo "$2.37 1.00" > "$fs/proc/uptime"
  printf '%s' "$3" > "$fs/data/nexiq/ota/trial.json"
  [ -n "${4:-}" ] && echo "$4" > "$fs/data/nexiq/ota/confirm-deadline"
  PATH="$fs/bin:$PATH" NEXIQ_FAILSAFE_ROOT="$fs" sh "$F" 2>/dev/null
  if grep -qx reboot "$fs/rebooted" 2>/dev/null; then echo reboot; else echo stay; fi
}
trial='{"slot":"A","version":"2.0.0","installed_at":"2026-09-27T09:00:00Z"}'
[ "$(failsafe 'root=x rauc.slot=A' 901 "$trial")" = reboot ] && pass 'failsafe: past 15 min on trial, reboots' || fail 'failsafe did not reboot a slot past its deadline'
[ "$(failsafe 'root=x rauc.slot=A' 300 "$trial")" = stay ] && pass 'failsafe: before the deadline, waits' || fail 'failsafe rebooted before the deadline'
[ "$(failsafe 'root=x rauc.slot=A' 200 "$trial" 180)" = reboot ] && pass 'failsafe: honours the deadline override' || fail 'failsafe ignored confirm-deadline'
[ "$(failsafe 'root=x rauc.slot=A' 200 "$trial" 10)" = stay ] && pass 'failsafe: an override under 60 s is ignored' || fail 'failsafe took a deadline under 60 s'
[ "$(failsafe 'root=x rauc.slot=B' 5000 "$trial")" = stay ] && pass "failsafe: another slot's trial is not this slot's" || fail 'failsafe rebooted a slot not on trial'
[ "$(failsafe 'root=x rauc.slot=A' 5000 '')" = stay ] && pass 'failsafe: no trial, no reboot' || fail 'failsafe rebooted without a trial'
[ "$(failsafe 'rauc.external nexiq.recovery=1' 5000 "$trial")" = stay ] && pass 'failsafe: never in recovery' || fail 'failsafe acted in recovery'
rm -rf "$fs"

# post-build enables them.
scratch="$(mktemp -d)"
trap 'rm -rf "$scratch"' EXIT
mkdir -p "$scratch/t/etc" "$scratch/i"
cp -r "$B/rootfs-overlay/." "$scratch/t/"
: > "$scratch/t/usr/lib/systemd/system/NetworkManager.service"
printf 'root:x:0:0:99999:7:::\n' > "$scratch/t/etc/shadow"
: > "$scratch/i/Image"
if BINARIES_DIR="$scratch/i" NEXIQ_BOARD=rpi4_64 bash "$B/post-build.sh" "$scratch/t" >/dev/null 2>"$scratch/err"; then
  S="$scratch/t/usr/lib/systemd/system"
  for w in sysinit.target.wants/nexiq-ota-boot.service multi-user.target.wants/nexiq-confirm.path multi-user.target.wants/nexiq-install.path timers.target.wants/nexiq-trial-deadline.timer; do
    [ -L "$S/$w" ] && pass "enabled: $w" || fail "not enabled: $w"
  done
else
  fail "post-build failed: $(cat "$scratch/err")"
fi

finish
