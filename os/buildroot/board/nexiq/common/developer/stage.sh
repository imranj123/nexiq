#!/usr/bin/env bash
# Password-protected developer images. Reset this profile on reused trees.
set -euo pipefail
target=${1:?target root}
src=$(cd "$(dirname "$0")" && pwd)
system="$target/etc/systemd/system"
shell_dropin="$system/nexiq-shell.service.d"
daemon_dropin="$system/nexiqd.service.d"
getty_dropin="$system/getty@tty1.service.d"
console_assets="$target/usr/share/nexiq-developer"
rm -f "$console_assets/12x24.psf" "$console_assets/16x32.psf" "$console_assets/LICENSE"
rm -f "$shell_dropin/developer.conf" "$daemon_dropin/developer.conf" \
	"$target/usr/lib/nexiq/developer.enabled" "$target/usr/bin/nexiq-dev" \
	"$system/nexiq-developer-splash.service" "$target/etc/udev/rules.d/71-nexiq-developer-splash.rules" \
	"$target/etc/profile.d/nexiq-developer.sh" \
	"$target/etc/issue.d/90-nexiq-developer.issue" "$getty_dropin/developer.conf"
tty1="$system/getty.target.wants/getty@tty1.service"
tty1_unit=/usr/lib/systemd/system/getty@.service
if [ "$(readlink "$tty1" || true)" = "$tty1_unit" ]; then rm "$tty1"; fi

hash_file=${NEXIQ_DEVELOPER_PASSWORD_HASH_FILE:-}
[ -n "$hash_file" ] || exit 0
if [ "${NEXIQ_FLAVOR:-}" != development ] || [ "${NEXIQ_CHANNEL:-}" != dev ] ||
   [ ! -x "$target/usr/bin/nexiq-shell" ]; then
	echo 'developer access requires a development OS 1 image on the dev channel' >&2
	exit 1
fi

hash=$(<"$hash_file")
if ! [[ "$hash" =~ ^\$6\$[./A-Za-z0-9]{1,16}\$[./A-Za-z0-9]{86}$ ]]; then
	echo 'invalid developer password hash, use openssl passwd -6' >&2
	exit 1
fi
# The normal development policy allows console login with no password. This
# profile replaces it before enabling the developer console or tools.
(umask 077; sed "s|^root:[^:]*:|root:${hash}:|" "$target/etc/shadow" >"$target/etc/shadow.developer")
mv "$target/etc/shadow.developer" "$target/etc/shadow"
[ "$(sed -n 's/^root:\([^:]*\):.*/\1/p' "$target/etc/shadow")" = "$hash" ]

install -d -m 0755 "$shell_dropin" "$daemon_dropin" "$target/etc/issue.d" "$system/getty.target.wants"
install -m 0755 "$src/nexiq-dev" "$target/usr/bin/nexiq-dev"
install -d -m 0755 "$target/etc/profile.d"
install -m 0644 "$src/console-profile.sh" "$target/etc/profile.d/nexiq-developer.sh"
ln -sfn "$tty1_unit" "$tty1"
install -d -m 0755 "$getty_dropin"
repo=$(cd "$src/../../../../../.." && pwd)
install -d -m 0755 "$console_assets"
font_dir="$repo/shell/third_party/rhea/third_party/roboto-mono"
python3 "$src/console-font.py" "$font_dir/RobotoMono-Regular-subset.ttf" "$console_assets"
install -m 0644 "$font_dir/LICENSE" "$console_assets/LICENSE"
bash "$src/console-issue.sh" "$repo/shell/assets/theme.json" >"$target/etc/issue.d/90-nexiq-developer.issue"
cat >"$getty_dropin/developer.conf" <<'GETTY'
[Unit]
After=nexiq-developer-splash.service

[Service]
ExecStart=
ExecStart=-/usr/bin/nexiq-dev console-login
GETTY
cat >"$system/nexiq-developer-splash.service" <<'SPLASH'
[Unit]
Description=NEXIQ developer sign-in boot artwork
DefaultDependencies=no
Before=getty@tty1.service
ConditionPathExists=/usr/lib/nexiq/developer.enabled
ConditionPathExists=!/run/nexiq-developer/active
ConditionPathExists=!/run/nexiq-developer/console-ready

[Service]
Type=oneshot
RemainAfterExit=yes
TimeoutStartSec=4
ExecStart=/usr/bin/nexiq-shell --screen boot --frames 1 --every-frame --hold-on-exit --daemon none
SPLASH
install -d -m 0755 "$target/etc/udev/rules.d"
printf '%s\n' 'SUBSYSTEM=="drm", KERNEL=="card[0-9]", TAG+="systemd", ENV{SYSTEMD_WANTS}+="nexiq-developer-splash.service"' \
	>"$target/etc/udev/rules.d/71-nexiq-developer-splash.rules"
printf '1\n' >"$target/usr/lib/nexiq/developer.enabled"

# Dev consoles are local. The ordinary LAN preview can show its token on
# About and would expose debugging to another person at the TV.
rm -f "$shell_dropin/preview.conf"
for dropin in "$shell_dropin" "$daemon_dropin"; do
	printf '[Unit]\nConditionPathExists=/run/nexiq-developer/active\n' >"$dropin/developer.conf"
done
printf '[Service]\nEnvironmentFile=-/run/nexiq-developer/options.env\n' >>"$shell_dropin/developer.conf"
cat >>"$shell_dropin/developer.conf" <<'SHELL'
ExecStartPre=/usr/bin/nexiq-dev hide-console
Restart=no
SuccessExitStatus=77
ExecStopPost=/usr/bin/nexiq-dev return-console
SHELL
