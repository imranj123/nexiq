#!/usr/bin/env bash
cd "$(dirname "$0")/../.." || exit 1
. os/tests/assert.sh

stage="$PWD/os/buildroot/board/nexiq/common/developer/stage.sh"
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
mkdir -p "$T/usr/bin" "$T/usr/lib/nexiq" "$T/etc/systemd/system/nexiq-shell.service.d"
printf 'root::0:0:99999:7:::\n' >"$T/etc/shadow"
printf 'fixture' >"$T/etc/systemd/system/nexiq-shell.service.d/preview.conf"
touch "$T/usr/bin/nexiq-shell"
chmod +x "$T/usr/bin/nexiq-shell"
hash=$(printf '\$6\$salt\$%086d' 0 | tr -d '\\')
printf '%s\n' "$hash" >"$T/hash"
if NEXIQ_FLAVOR=development NEXIQ_CHANNEL=dev NEXIQ_DEVELOPER_PASSWORD_HASH_FILE="$T/hash" bash "$stage" "$T"; then
  pass 'developer profile accepts a salted SHA-512 login hash'
else
  fail 'developer profile could not be staged'
fi
assert_grep "$T/etc/shadow" '^root:\$6\$salt\$' 'developer console requires password'
for unit in nexiq-shell nexiqd; do
  assert_grep "$T/etc/systemd/system/$unit.service.d/developer.conf" '^ConditionPathExists=/run/nexiq-developer/active$' "$unit waits for developer sign-in"
done
assert_file "$T/usr/bin/nexiq-dev"
assert_grep "$T/usr/bin/nexiq-dev" 'exec /usr/bin/nexiqd system recovery$' 'developer recovery enters the signed recovery path'
assert_file "$T/etc/profile.d/nexiq-developer.sh"
assert_grep "$T/etc/profile.d/nexiq-developer.sh" "PS1=' {9}nexiq-dev # '" 'authenticated prompt has the same left margin as sign-in'
assert_grep "$T/etc/profile.d/nexiq-developer.sh" '/dev/tty1' 'the authenticated prompt is scoped to the local display'
assert_grep "$T/etc/profile.d/nexiq-developer.sh" 'columns - 18' 'interactive listings leave nine columns on each side'
assert_grep "$T/etc/profile.d/nexiq-developer.sh" '11;0' 'the developer VT bell cannot flash the screen'
assert_file "$T/usr/share/nexiq-developer/12x24.psf"
assert_file "$T/usr/share/nexiq-developer/16x32.psf"
assert_grep "$T/etc/issue.d/90-nexiq-developer.issue" 'DEVELOPMENT IMAGE' 'the developer console has the approved banner'
getty="$T/etc/systemd/system/getty@tty1.service.d/developer.conf"
splash="$T/etc/systemd/system/nexiq-developer-splash.service"
assert_grep "$getty" '^After=nexiq-developer-splash.service$' 'developer sign-in follows the Linux splash'
assert_grep "$splash" ' --screen boot .* --hold-on-exit ' 'developer splash leaves the boot frame on the console'
assert_grep "$T/etc/udev/rules.d/71-nexiq-developer-splash.rules" 'nexiq-developer-splash.service' 'DRM coldplug starts the developer splash'
assert_grep "$getty" '^ExecStart=-/usr/bin/nexiq-dev console-login$' 'font setup and agetty run in the same tty invocation'
assert_no_grep "$getty" '^ExecStartPre=' 'systemd does not reset the tty between font setup and login'
assert_grep "$T/usr/bin/nexiq-dev" 'udevadm settle --timeout=2' 'developer console waits briefly for framebuffer discovery'
assert_grep "$T/usr/bin/nexiq-dev" 'issue-file=.*/90-nexiq-developer.issue' 'agetty renders only the developer banner'
assert_grep "$T/usr/bin/nexiq-dev" '^\s*export NEXIQ_DEVELOPER_LOGIN=1$' 'the developer getty opts in to inset password and retry prompts'
patch_file=os/buildroot/patches/busybox/1.37.0/0001-login-inset-the-local-developer-prompts.patch
assert_grep "$patch_file" 'strcmp\(short_tty, "tty1"\)' 'serial and remote login retain the standard prompts'
if LC_ALL=C grep -Fq $'\033[24;10H' "$T/etc/issue.d/90-nexiq-developer.issue"; then
  pass 'agetty starts the username prompt at the tenth column'
else
  fail 'the username prompt is missing its safe margin'
fi
assert_grep "$T/etc/systemd/system/nexiq-shell.service.d/developer.conf" '^ExecStopPost=/usr/bin/nexiq-dev return-console$' 'shell hands the screen back after releasing DRM'
assert_grep "$T/usr/bin/nexiq-dev" 'NEXIQ_DEV_SKIP_SETUP=' 'developer setup skip travels through session options'
[ ! -e "$T/etc/systemd/system/nexiq-shell.service.d/preview.conf" ] && pass 'developer profile removes ordinary LAN preview' || fail 'LAN preview still present'
printf 'invalid\n' >"$T/invalid"
if NEXIQ_FLAVOR=development NEXIQ_CHANNEL=dev NEXIQ_DEVELOPER_PASSWORD_HASH_FILE="$T/invalid" bash "$stage" "$T" >/dev/null 2>&1; then
  fail 'invalid developer login hash accepted'
else
  pass 'invalid developer login hash refused'
fi
if NEXIQ_FLAVOR=release NEXIQ_CHANNEL=stable NEXIQ_DEVELOPER_PASSWORD_HASH_FILE="$T/hash" bash "$stage" "$T" >/dev/null 2>&1; then
  fail 'developer profile allowed on release'
else
  pass 'developer profile refused on release'
fi
NEXIQ_FLAVOR=development bash "$stage" "$T"
[ ! -e "$T/usr/bin/nexiq-dev" ] && [ ! -e "$T/usr/lib/nexiq/developer.enabled" ] &&
  [ ! -e "$splash" ] && [ ! -e "$T/etc/udev/rules.d/71-nexiq-developer-splash.rules" ] &&
  [ ! -e "$T/etc/profile.d/nexiq-developer.sh" ] &&
  [ ! -e "$T/etc/systemd/system/nexiqd.service.d/developer.conf" ] &&
  [ ! -e "$T/etc/systemd/system/getty@tty1.service.d/developer.conf" ] &&
  [ ! -e "$T/usr/share/nexiq-developer/16x32.psf" ] &&
  [ ! -L "$T/etc/systemd/system/getty.target.wants/getty@tty1.service" ] &&
  pass 'ordinary build removes developer tools and activation gate' || fail 'developer profile survived a reused build'
finish
