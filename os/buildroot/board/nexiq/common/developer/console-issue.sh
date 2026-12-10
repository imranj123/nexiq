#!/bin/bash
# Build the local agetty banner using the Ember roles and the approved artwork.
set -euo pipefail
palette=${1:?theme file}
accent=$(sed -nE 's/^[[:space:]]*"accent":[[:space:]]*"#([0-9A-Fa-f]{6})".*/\1/p' "$palette")
warn=$(sed -nE 's/^[[:space:]]*"warn":[[:space:]]*"#([0-9A-Fa-f]{6})".*/\1/p' "$palette")
muted=$(sed -nE 's/^[[:space:]]*"muted":[[:space:]]*"#([0-9A-Fa-f]{6})".*/\1/p' "$palette")
printf '\033[0m\033]P0070908\033]P3%s\033]P6%s\033]P7%s\033[37;40m\033[2J' "$warn" "$accent" "$muted"
printf '\033[3;10H\033[33m[ DEVELOPMENT IMAGE ]\033[36m'
case "${NEXIQ_BOARD:-}" in
	rpi3_64_os1) board="Raspberry Pi 3" ;;
	rpizero2w_64_os1) board="Raspberry Pi Zero 2 W" ;;
	rpi4_64_os1) board="Raspberry Pi 4" ;;
	rpi5_os1) board="Raspberry Pi 5" ;;
	*) board="NEXIQ Display" ;;
esac
row=7
# agetty consumes the backslash in each issue-file escape.
while IFS= read -r line; do
	printf '\033[%d;10H%s' "$row" "${line//\\/\\\\}"
	row=$((row + 1))
done <<'BANNER'
 _   _  _____ __  __ ___   ___       ___   ____      _
| \ | || ____|\ \/ /|_ _| / _ \     / _ \ / ___|    / |
|  \| ||  _|   \  /  | | | | | |   | | | |\___ \    | |
| |\  || |___  /  \  | | | |_| |   | |_| | ___) |   | |
|_| \_||_____|/_/\_\|___| \__\_\    \___/ |____/    |_|
BANNER
printf '%s%s%s' $'\033[15;10H\033[37mNEXIQ OS \\S{VERSION_ID}  (\\m)\033[17;10H' "$board" \
	$'  /  \\n\033[19;10HLocal console. Sign in to start a test or collect logs.\033[21;10HF12 returns here from a running test.\033[24;10H\033[36m\033[?25h'
