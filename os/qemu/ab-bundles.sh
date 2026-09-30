#!/usr/bin/env bash
# The part of ab-prepare.sh that runs in the build container, as root, against
# a finished Buildroot output: the test bundles, the SD copy with them on its
# DATA partition, and USB sticks with them for real units. Paths are overridable for os/tests/ab-test.sh.
#
#   NEXIQ_BR_OUTPUT   Buildroot output directory (/work/buildroot/output)
#   NEXIQ_AB_OUT      where to write (/out)
#   NEXIQ_REPO        the repository (/repo)
#   GOOD, BROKEN      the bundle versions; BOARD; OWNER (uid:gid for the files)
set -euo pipefail

O="${NEXIQ_BR_OUTPUT:-/work/buildroot/output}"
OUT="${NEXIQ_AB_OUT:-/out}"
REPO="${NEXIQ_REPO:-/repo}"
I="$O/images"
export PATH="$O/host/bin:$O/host/sbin:$PATH"

cp "$I/sdcard.img" "$OUT/sd.img"
truncate -s 4G "$OUT/sd.img"
# What QEMU needs to play the Pi 3 firmware (other boards: bundles and sticks
# only, for the hardware checklist).
for f in u-boot.bin bcm2710-rpi-3-b.dtb rpi-firmware/overlays/miniuart-bt.dtbo; do
	[ ! -f "$I/$f" ] || cp "$I/$f" "$OUT/"
done

t="$(mktemp -d)"
trap 'rm -rf "$t"' EXIT
unsquashfs -no-progress -d "$t/root" "$I/rootfs.squashfs" >/dev/null
comp="$(unsquashfs -s "$I/rootfs.squashfs" | sed -n 's/^Compression //p')"

bundle() { # version name
	sed -i "s/^VERSION_ID=.*/VERSION_ID=$1/" "$t/root/usr/lib/os-release"
	mksquashfs "$t/root" "$t/$2.squashfs" -noappend -no-progress -comp "$comp" >/dev/null
	"$REPO/os/rauc/mkbundle.sh" --rauc "$(command -v rauc)" --images "$I" --target "$O/target" \
		--rootfs "$t/$2.squashfs" --version "$1" --out "$OUT/$2.raucb"
	rm -f "$t/$2.squashfs"
}
bundle "$GOOD" good
# The worst update: the one that breaks the updater. Nothing of nexiqd runs on
# this slot, not even its own deadline check.
printf '#!/bin/sh\necho "nexiqd: broken on purpose (A/B test)" >&2\nexit 1\n' >"$t/root/usr/bin/nexiqd"
bundle "$BROKEN" broken

# The bundles reach the emulated unit on its DATA partition: USB does not
# enumerate under the Pi kernel in QEMU, so there is no stick there. p4 becomes
# 1 GiB with an ext4 holding /ab/*.raucb; the first boot still grows both to
# the end of the 4 GiB card, as on a real one.
p4_start="$(partx -g -o START -n 4 "$OUT/sd.img" | tr -d ' ')"
echo ",$((1024 * 2048))" | sfdisk -q --no-reread --no-tell-kernel -N 4 "$OUT/sd.img"
mkdir -p "$t/data/ab"
cp "$OUT/good.raucb" "$OUT/broken.raucb" "$t/data/ab/"
mkfs.ext4 -F -q -m 0 -L nexiq-data -E "offset=$((p4_start * 512)),nodiscard" -d "$t/data" "$OUT/sd.img" 1024M

# For real units (the hardware checklist): the same bundles on USB sticks.
stick() { # name files...
	local name="$1" mb
	shift
	mb=$(($(du -cm "$@" | tail -1 | cut -f1) + 64))
	rm -f "$OUT/$name.img"
	mkfs.vfat -C -n NEXIQ "$OUT/$name.img" $((mb * 1024)) >/dev/null
	mcopy -i "$OUT/$name.img" "$@" ::/
}
stick updates "$OUT/good.raucb" "$OUT/broken.raucb"
stick rescue "$OUT/good.raucb"

image_version="$(sed -n 's/^VERSION_ID="\{0,1\}\([^"]*\)"\{0,1\}$/\1/p' "$O/target/usr/lib/os-release")"
printf '{"board":"%s","image_version":"%s","good":"%s","broken":"%s"}\n' \
	"${BOARD:-}" "$image_version" "$GOOD" "$BROKEN" >"$OUT/ab.json"
[ -z "${OWNER:-}" ] || chown -R "$OWNER" "$OUT"
