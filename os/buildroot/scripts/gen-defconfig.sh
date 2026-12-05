#!/usr/bin/env bash
# Regenerate a NEXIQ board defconfig from an upstream Raspberry Pi defconfig,
# the common fragment, and an optional per-board fragment.
#
# Runs INSIDE the build container, from the Buildroot source directory.
#
# Board-to-upstream mapping (note Pi 5 has no _64 suffix upstream — it is
# 64-bit only):
#   rpi3_64        -> raspberrypi3_64
#   rpizero2w_64   -> raspberrypizero2w_64
#   rpi4_64        -> raspberrypi4_64
#   rpi5           -> raspberrypi5
set -euo pipefail

BOARD="${1:?usage: gen-defconfig.sh <nexiq-board> <upstream-board>}"
UPSTREAM="${2:?usage: gen-defconfig.sh <nexiq-board> <upstream-board>}"

EXT="${BR2_EXTERNAL:-/repo/os/buildroot}"
BASE="configs/${UPSTREAM}_defconfig"
FRAG="${EXT}/configs/nexiq_common.fragment"
BOARD_FRAG="${EXT}/configs/nexiq_${BOARD}.fragment"
OUT="${EXT}/configs/nexiq_${BOARD}_defconfig"
# NEXIQ OS 1 boards (<board>_os1) take the board's own fragment, then the
# OS 1 one, which swaps the Flutter player for the shell.
OS1_FRAG=""
case "$BOARD" in
	*_os1)
		OS1_FRAG="${EXT}/configs/nexiq_os1.fragment"
		BOARD_FRAG="${EXT}/configs/nexiq_${BOARD%_os1}.fragment"
		;;
esac

# The QEMU image is not a Pi image. Its fragment is the whole config; the
# common fragment's firmware, U-Boot and VC4 drivers do not belong on virt.
if [ "$BOARD" = "qemu_aarch64" ]; then
	FRAG="$BOARD_FRAG"
	BOARD_FRAG=""
fi

[ -f "$BASE" ] || { echo "missing upstream defconfig: $BASE" >&2; exit 1; }
[ -f "$FRAG" ] || { echo "missing fragment: $FRAG" >&2; exit 1; }

MERGED="$(mktemp)"
trap 'rm -f "$MERGED"' EXIT

# Later assignments win: upstream base, then the common fragment, then any
# per-board fragment. Per-board exists because a few settings genuinely differ —
# the Pi 5's console is the RP1 debug UART ttyAMA10, not ttyAMA0.
cat "$BASE" "$FRAG" > "$MERGED"
if [ -f "$BOARD_FRAG" ]; then
	cat "$BOARD_FRAG" >> "$MERGED"
	echo "applying per-board fragment: $(basename "$BOARD_FRAG")"
fi
if [ -n "$OS1_FRAG" ]; then
	cat "$OS1_FRAG" >> "$MERGED"
	echo "applying the NEXIQ OS 1 fragment"
fi

make BR2_EXTERNAL="$EXT" BR2_DEFCONFIG="$MERGED" defconfig >/dev/null
make BR2_EXTERNAL="$EXT" olddefconfig >/dev/null
make BR2_EXTERNAL="$EXT" savedefconfig BR2_DEFCONFIG="$OUT" >/dev/null

echo "wrote $OUT"

# Verify every fragment symbol survived dependency resolution.
#
# This checks the resolved .config, NOT the saved defconfig. savedefconfig writes
# a MINIMAL file that omits every symbol already at its default or implied by
# another symbol's select, so comparing against it reports dozens of false
# positives. A symbol absent from .config, or present with a different value, is
# a real unmet dependency that would otherwise surface much later as a confusing
# build failure.
unmet=0

# Symbols the per-board fragment redefines. Those are deliberate overrides, so
# the common fragment's value for them must NOT be checked against .config —
# it is expected to have been replaced.
OVERRIDDEN=""
if [ -f "$BOARD_FRAG" ]; then
	# Also count "# BR2_X is not set" as an override: a variant fragment disables
	# symbols the common fragment enables, and that is deliberate, not unmet.
	OVERRIDDEN="$(grep -oE '^(# )?BR2_[A-Za-z0-9_]+' "$BOARD_FRAG" | sed 's/^# //' || true)"
fi
if [ -n "$OS1_FRAG" ]; then
	OVERRIDDEN="$OVERRIDDEN $(grep -oE '^(# )?BR2_[A-Za-z0-9_]+' "$OS1_FRAG" | sed 's/^# //' || true)"
fi

is_overridden() {
	case " $(echo $OVERRIDDEN) " in *" $1 "*) return 0 ;; esac
	return 1
}

check_fragment() {
	local frag="$1" is_common="${2:-no}"
	[ -f "$frag" ] || return 0
	while IFS= read -r line; do
		case "$line" in
			''|\#*) continue ;;
		esac
		local sym want got
		sym="${line%%=*}"
		want="${line#*=}"
		case "$sym" in BR2_*) ;; *) continue ;; esac
		if [ "$is_common" = "yes" ] && is_overridden "$sym"; then
			echo "  (overridden by nexiq_${BOARD}.fragment: $sym)"
			continue
		fi
		got="$(sed -n "s|^${sym}=||p" .config 2>/dev/null | head -1)"
		if [ -z "$got" ]; then
			[ "$unmet" -eq 0 ] && echo "--- fragment symbols missing from the resolved .config ---" >&2
			echo "  $sym  wanted=$want  absent  ($(basename "$frag"))" >&2
			unmet=$((unmet+1))
		elif [ "$got" != "$want" ]; then
			[ "$unmet" -eq 0 ] && echo "--- fragment symbols missing from the resolved .config ---" >&2
			echo "  $sym  wanted=$want  got=$got  ($(basename "$frag"))" >&2
			unmet=$((unmet+1))
		fi
	done < "$frag"
}

check_fragment "$FRAG" yes
check_fragment "$BOARD_FRAG" "$([ -n "$OS1_FRAG" ] && echo yes || echo no)"
[ -n "$OS1_FRAG" ] && check_fragment "$OS1_FRAG"

if [ "$unmet" -gt 0 ]; then
	echo "($unmet unmet — read the Config.in 'comment' lines for the missing deps)" >&2
	exit 1
fi
echo "all fragment symbols present in the resolved .config"

# Record which fragments produced this defconfig. os/tests/defconfigs.sh compares
# the stamp against the current fragments, so editing one without regenerating is
# caught by the test suite rather than by a surprising build. A symbol-presence
# check cannot do this job: savedefconfig omits anything implied by a select, so
# a legitimately-resolved symbol may simply be absent.
STAMPED=("$FRAG")
[ -f "$BOARD_FRAG" ] && STAMPED+=("$BOARD_FRAG")
[ -n "$OS1_FRAG" ] && STAMPED+=("$OS1_FRAG")
cat "${STAMPED[@]}" | sha256sum | cut -d' ' -f1 > "${EXT}/configs/.nexiq_${BOARD}.fragment-sha256"
echo "stamped ${EXT}/configs/.nexiq_${BOARD}.fragment-sha256"
