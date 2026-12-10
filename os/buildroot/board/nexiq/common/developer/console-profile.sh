# shellcheck shell=sh
# Sourced by the authenticated login shell. Count the spaces as real columns
# so BusyBox line editing calculates wrapping and backspace correctly.
if [ "$(id -u)" -eq 0 ] && [ "$(tty 2>/dev/null)" = /dev/tty1 ] &&
	[ -f /usr/lib/nexiq/developer.enabled ]; then
	PS1='         nexiq-dev # '
	PS2='         > '
	# Linux VT maps BEL to a visible flash when no console speaker is present.
	printf '\033[11;0]'
	ls() (
		if [ ! -t 1 ]; then
			command ls "$@"
			exit "$?"
		fi
		# shellcheck disable=SC3040  # BusyBox ash, the login shell, has pipefail
		set -o pipefail
		columns=$(stty size </dev/tty 2>/dev/null)
		columns=${columns##* }
		case "$columns" in ''|*[!0-9]*) columns=80 ;; esac
		width=$((columns - 18))
		[ "$width" -gt 0 ] || width=1
		command ls -1 -q --color=never "$@" | fold -w "$width" | sed 's/^/         /'
	)
fi
