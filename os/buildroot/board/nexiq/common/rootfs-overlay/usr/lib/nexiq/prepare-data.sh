#!/bin/sh
# Before /data is checked and mounted: grow the DATA partition to the end of
# the card, and give it a filesystem if it has none. Run by
# nexiq-data-format.service.
#
# The image carries a 64 MiB DATA partition so it flashes quickly onto any
# card of 8 GiB or more (docs/adr/0007-appliance-partition-layout.md); the
# media cache needs the rest. p4 is the last partition, so growing it means
# rewriting only its MBR entry: p1 (possibly switched by RAUC's
# boot-mbr-switch), p2, p3 and the disk signature are untouched.
#
# Formatting replaces fstab's x-systemd.makefs, whose systemd-makefs always
# discards the device first: pointless on a freshly flashed card, and on slow
# media (QEMU's SD model: 38 s) it stalls every other read of the card, the
# boot screen's included. Only a device with NO filesystem is ever formatted.
set -u
dev=/dev/disk/by-partuuid/0e5f1c2a-04

[ -b "$dev" ] || { echo "no data partition at $dev" >&2; exit 1; }
part="$(readlink -f "$dev")"
disk="/dev/$(lsblk -ndo PKNAME "$part")"
[ -b "$disk" ] || { echo "no disk for $part" >&2; exit 1; }

# ---- grow ------------------------------------------------------------------
# In 512-byte sectors. More than 1 MiB unused after p4 means the card is
# bigger than the partition (a first boot, or an image moved to a bigger card).
disk_sectors="$(blockdev --getsz "$disk")"
p4_end="$(partx -g -o END -n 4 "$disk" | tr -d " ")"
grew=no
if [ $((disk_sectors - 1 - p4_end)) -gt 2048 ]; then
	echo "growing $part to the end of $disk"
	# Keep p4's start, take all the space after it. --no-reread: the root
	# slot on this disk is mounted, so the kernel can't re-read the whole
	# table; partx tells it about p4 alone, which is not in use yet.
	if echo ', +' | sfdisk --no-reread --no-tell-kernel -q -N 4 "$disk" &&
		partx -u -n 4 "$disk"; then
		grew=yes
		udevadm settle 2>/dev/null || true
	else
		echo "could not grow $part; keeping its current size" >&2
	fi
fi

# ---- format ----------------------------------------------------------------
# Decide on the filesystem TYPE, not blkid's exit status: on a partition,
# blkid -p also reports the partition-table entry (PART_ENTRY_*) and exits 0
# even when no filesystem exists at all.
fstype="$(blkid -p -o value -s TYPE "$dev" 2>/dev/null)"
if [ -z "$fstype" ]; then
	echo "formatting empty data partition $dev"
	exec mkfs.ext4 -q -F -m 0 -E nodiscard -L nexiq-data "$dev"
fi

# An existing filesystem on a grown partition: check it, then grow it too.
if [ "$grew" = yes ] && [ "$fstype" = ext4 ]; then
	e2fsck -f -p "$dev" && resize2fs "$dev"
fi
exit 0
