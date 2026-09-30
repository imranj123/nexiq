#!/usr/bin/env bash
# Buildroot post-build: fix up the target rootfs for read-only operation.
# $1 is TARGET_DIR. BINARIES_DIR is exported by Buildroot.
set -euo pipefail

TARGET_DIR="$1"

# --- enable systemd units --------------------------------------------------
# The units themselves come from the rootfs overlay. They are enabled HERE
# rather than by shipping .wants symlinks in the overlay, for two reasons:
# `systemctl enable` cannot run against a read-only image rootfs, and this repo
# is developed on Windows where git and the shell cannot reliably create
# symlinks at all (ln -sf silently produces a file copy).
# Fails loudly on a missing unit: a dangling .wants symlink would otherwise
# leave a service silently disabled, which is exactly the class of bug that
# only shows up on hardware.
enable_unit() { # unit target
	local unit="$1" target="${2:-multi-user.target}"
	if [ ! -f "${TARGET_DIR}/usr/lib/systemd/system/${unit}" ]; then
		echo "post-build: ERROR unit ${unit} not installed; cannot enable it" >&2
		exit 1
	fi
	install -d -m 0755 "${TARGET_DIR}/usr/lib/systemd/system/${target}.wants"
	ln -sf "../${unit}" "${TARGET_DIR}/usr/lib/systemd/system/${target}.wants/${unit}"
}

enable_unit nexiqd.service
enable_unit nexiq-reboot.path
enable_unit nexiq-poweroff.path
# The A/B health gate (os/rauc/README.md): settle the update state at boot,
# confirm when nexiqd asks, and reboot a slot on trial that never does.
enable_unit nexiq-ota-boot.service sysinit.target
enable_unit nexiq-confirm.path
enable_unit nexiq-install.path
enable_unit nexiq-trial-deadline.timer timers.target

# The player unit ships in the rootfs overlay regardless, but enabling it without
# flutter-pi installed would just crash-loop on a boot-only image. Enable it only
# when the binary is actually present.
if [ -x "${TARGET_DIR}/usr/bin/flutter-pi" ]; then
	enable_unit nexiq-player.service
else
	echo "post-build: flutter-pi not installed - leaving nexiq-player.service disabled (boot-only image)"
	rm -f "${TARGET_DIR}/usr/lib/systemd/system/nexiq-player.service"
fi
# The boot screen's Linux stage: early in sysinit (plus udev, for a
# framebuffer that appears later), and its completion unit for displays with
# no player.
if [ -x "${TARGET_DIR}/usr/bin/nexiq-splash" ]; then
	enable_unit nexiq-splash.service sysinit.target
	enable_unit nexiq-splash-done.service
	# And while it restarts: the boot screen with its bar (not at power-off,
	# where it read as starting again).
	enable_unit nexiq-splash-shutdown.service reboot.target
fi
# The target tree is reused between builds: drop links an earlier build made
# for power-off and halt, which kept the boot screen there.
for down in poweroff halt; do
	rm -f "${TARGET_DIR}/usr/lib/systemd/system/${down}.target.wants/nexiq-splash-shutdown.service"
done
# nexiqd is useless without nmcli, which needs the NetworkManager daemon.
enable_unit NetworkManager.service
# Bluetooth setup (ADR 0018) needs bluetoothd; a board without an adapter
# just has it idle. An image built without BlueZ sets up over the setup
# network instead.
if [ -f "${TARGET_DIR}/usr/lib/systemd/system/bluetooth.service" ]; then
	enable_unit bluetooth.service bluetooth.target
	install -d -m 0755 "${TARGET_DIR}/usr/lib/systemd/system/multi-user.target.wants"
	ln -sf ../bluetooth.target "${TARGET_DIR}/usr/lib/systemd/system/multi-user.target.wants/bluetooth.target"
else
	echo "post-build: BlueZ not installed - screens set up over the setup network only"
fi

# --- read-only root plumbing ----------------------------------------------
# systemd recreates these on a writable /var; on a read-only root with a tmpfs
# /var they must exist as empty dirs in the image so the tmpfs mounts cleanly.
install -d -m 0755 "${TARGET_DIR}/var" "${TARGET_DIR}/data" "${TARGET_DIR}/run"

# NetworkManager stores connection profiles here instead of the read-only
# /etc/NetworkManager/system-connections (see etc/NetworkManager/conf.d/10-nexiq.conf).
install -d -m 0700 "${TARGET_DIR}/data/nexiq/network-connections"

# Journal storage lives on the data partition because /var is a tmpfs; see
# usr/lib/tmpfiles.d/nexiq-journal.conf and etc/systemd/journald.conf.d.
install -d -m 0755 "${TARGET_DIR}/data/nexiq/journal"

# machine-id must be generated per device, not baked into the image, or every
# unit would share an identity. systemd treats an empty file as "generate at
# boot"; with a read-only root it lands on tmpfs and is re-derived each boot.
# nexiqd's identity is its own key, under /data/nexiq/daemon.
: > "${TARGET_DIR}/etc/machine-id"

# --- kernel into the rootfs ------------------------------------------------
# The kernel Image must live inside the rootfs for sqfsload to find it at
# /boot/Image. Buildroot installs it to output/images, not the target.
install -d -m 0755 "${TARGET_DIR}/boot"
if [ -f "${BINARIES_DIR}/Image" ]; then
	install -m 0644 "${BINARIES_DIR}/Image" "${TARGET_DIR}/boot/Image"
else
	echo "post-build: ERROR ${BINARIES_DIR}/Image not found; sqfsload will fail" >&2
	exit 1
fi

# --- release channel, flavour and version ------------------------------------
# build.sh passes these; a plain `make` in the tree gets development defaults.
NEXIQ_OS_VERSION="${NEXIQ_OS_VERSION:-0.0.0-dev}"
NEXIQ_GIT_SHA="${NEXIQ_GIT_SHA:-unknown}"
NEXIQ_CHANNEL="${NEXIQ_CHANNEL:-dev}"
NEXIQ_FLAVOR="${NEXIQ_FLAVOR:-development}"
CHANNELS="$(dirname "$0")/channels"

install -d -m 0755 "${TARGET_DIR}/usr/lib/nexiq"
if [ "$NEXIQ_CHANNEL" = local ]; then
	# A development image pointed at a cloud on the LAN (task dev:cloud), to
	# test setup end to end before there is a deployed dev cloud.
	if [ "$NEXIQ_FLAVOR" != development ]; then
		echo "post-build: ERROR local images are development flavour" >&2
		exit 1
	fi
	if ! [[ "${NEXIQ_LOCAL_CLOUD_URL:-}" =~ ^wss?://[A-Za-z0-9.:-]+/v1/connect$ ]]; then
		echo "post-build: ERROR local needs NEXIQ_LOCAL_CLOUD_URL (ws://<lan-ip>:8787/v1/connect)" >&2
		exit 1
	fi
	{
		echo "NEXIQ_CHANNEL=local"
		echo "NEXIQ_CLOUD_URL=${NEXIQ_LOCAL_CLOUD_URL}"
		case "$NEXIQ_LOCAL_CLOUD_URL" in ws://*) echo "NEXIQ_ALLOW_INSECURE=1" ;; esac
	} > "${TARGET_DIR}/usr/lib/nexiq/channel.env"
	chmod 0644 "${TARGET_DIR}/usr/lib/nexiq/channel.env"
elif [ -f "${CHANNELS}/${NEXIQ_CHANNEL}.env" ]; then
	install -m 0644 "${CHANNELS}/${NEXIQ_CHANNEL}.env" "${TARGET_DIR}/usr/lib/nexiq/channel.env"
else
	echo "post-build: ERROR unknown channel '${NEXIQ_CHANNEL}': see ${CHANNELS}/" >&2
	exit 1
fi

# A board's build tree is reused across flavours, so each flavour sets its
# state both ways rather than assuming a fresh target directory.
install -d -m 0755 "${TARGET_DIR}/etc/systemd/system"
case "$NEXIQ_FLAVOR" in
	development)
		# Root on the serial console with no password, for bring-up.
		sed -i 's/^root:[^:]*:/root::/' "${TARGET_DIR}/etc/shadow"
		rm -f "${TARGET_DIR}/etc/systemd/system/serial-getty@.service" \
			"${TARGET_DIR}/etc/systemd/system/getty@.service"
		;;
	release)
		# No interactive login at all: root is locked and no getty runs, on
		# the serial console or the display. Devices are managed from the cloud.
		sed -i 's/^root:[^:]*:/root:*:/' "${TARGET_DIR}/etc/shadow"
		ln -sfn /dev/null "${TARGET_DIR}/etc/systemd/system/serial-getty@.service"
		ln -sfn /dev/null "${TARGET_DIR}/etc/systemd/system/getty@.service"
		;;
	*)
		echo "post-build: ERROR NEXIQ_FLAVOR must be development or release, not '${NEXIQ_FLAVOR}'" >&2
		exit 1
		;;
esac

# --- updates (RAUC) ------------------------------------------------------------
# docs/adr/0007 (layout), 0008 (U-Boot env), 0009 (signing PKI).
REPO_ROOT="$(cd "$(dirname "$0")/../../../../.." && pwd)"
BOARD_BASE="${NEXIQ_BOARD:-unknown}"
BOARD_BASE="${BOARD_BASE%%_bootonly}"
BOARD_BASE="${BOARD_BASE%%_prebuilt}"

# The keyring a unit trusts follows its flavour. A development image trusts the
# committed development root; a release image trusts only the offline
# production root, and never falls back to the development one.
case "$NEXIQ_FLAVOR" in
	development) KEYRING="${REPO_ROOT}/os/rauc/dev-keys/keyring.pem" ;;
	release) KEYRING="${NEXIQ_RELEASE_KEYRING:-${REPO_ROOT}/os/rauc/release/keyring.pem}" ;;
esac
if [ ! -f "$KEYRING" ]; then
	echo "post-build: ERROR no update keyring at ${KEYRING}." >&2
	echo "  A release image needs the production root and its CRL: see os/rauc/README.md (root ceremony)." >&2
	exit 1
fi
install -d -m 0755 "${TARGET_DIR}/etc/rauc"
install -m 0644 "$KEYRING" "${TARGET_DIR}/etc/rauc/keyring.pem"

# Bluetooth grant keys (os/ble/README.md) follow the flavour too. A release
# image without them still sets up over Bluetooth, with the code on the TV.
case "$NEXIQ_FLAVOR" in
	development) GRANT_KEYS="${REPO_ROOT}/os/ble/dev-grant-keys" ;;
	release) GRANT_KEYS="${NEXIQ_RELEASE_BLE_GRANT_KEYS:-${REPO_ROOT}/os/ble/release-grant-keys}" ;;
esac
install -d -m 0755 "${TARGET_DIR}/etc/nexiq"
if [ -f "$GRANT_KEYS" ]; then
	install -m 0644 "$GRANT_KEYS" "${TARGET_DIR}/etc/nexiq/setup-grant-keys"
else
	echo "post-build: WARNING no Bluetooth grant keys at ${GRANT_KEYS}: every screen will show its code" >&2
	rm -f "${TARGET_DIR}/etc/nexiq/setup-grant-keys"
fi

# Anti-rollback (ADR 0009): RAUC refuses a bundle older than the running
# system. Rolling a unit back is a new, signed bundle with a higher version.
# Only a semantic version can be compared; a build without one has no floor.
#
# Not for a 0.0.0 pre-release (0.0.0-dev, 0.0.0-nightly.*): RAUC checks the
# value with "0 <= version", and a 0.0.0 pre-release sorts below 0, so RAUC
# rejects the whole system.conf ("Min version format invalid") and every rauc
# call, mark-good included, fails at boot. Such a floor accepts any real bundle
# anyway, so leaving it out loses nothing.
MIN_VERSION=""
if [[ "$NEXIQ_OS_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] \
	&& ! [[ "$NEXIQ_OS_VERSION" =~ ^0\.0\.0- ]]; then
	MIN_VERSION="min-bundle-version=${NEXIQ_OS_VERSION}"
fi

# One compatible per board: a Pi 4 bundle carries a Pi 4 kernel and DTBs and
# would not boot a Pi 5. The _prebuilt variants install the same system.
cat > "${TARGET_DIR}/etc/rauc/system.conf" <<CONF
# Generated by post-build.sh for ${NEXIQ_BOARD:-unknown}; see os/rauc/README.md.
[system]
compatible=nexiq-signage-${BOARD_BASE}
bootloader=uboot
# boot.cmd gives each slot 3 attempts; mark-good and a fresh install restore them.
boot-attempts=3
boot-attempts-primary=3
# Verity bundles only: every block is checked against the signed hash tree
# as it is read.
bundle-formats=-plain
data-directory=/data/nexiq/rauc
# Where RAUC mounts the bundle while installing. Its default, /mnt/rauc, is on
# the read-only root and can't be created ("Failed creating mount path").
mountprefix=/run/rauc
${MIN_VERSION}

[keyring]
path=/etc/rauc/keyring.pem
check-crl=true
check-purpose=codesign

[handlers]
post-install=/usr/lib/nexiq/rauc-post-install

# The 2 x 256 MiB boot region: RAUC writes the half p1 does not point at, then
# switches p1's MBR entry to it in one sector write.
[slot.bootloader.0]
device=/dev/mmcblk0
type=boot-mbr-switch
region-start=4M
region-size=512M

[slot.rootfs.0]
device=/dev/disk/by-partuuid/0e5f1c2a-02
type=raw
bootname=A

[slot.rootfs.1]
device=/dev/disk/by-partuuid/0e5f1c2a-03
type=raw
bootname=B
CONF

# A floor for the clock. The Pi has no RTC: until NTP syncs, systemd starts
# the clock at the newest of its own build epoch and this file's mtime.
# Certificate and CRL checks need a clock that is at least roughly right.
touch "${TARGET_DIR}/usr/lib/clock-epoch"

# --- branding and build identity ---------------------------------------------
{
	echo 'NAME="NEXIQ Signage OS"'
	echo 'ID=nexiq'
	echo "VERSION=\"${NEXIQ_OS_VERSION}\""
	echo "VERSION_ID=\"${NEXIQ_OS_VERSION}\""
	echo "BUILD_ID=\"${NEXIQ_GIT_SHA}\""
	echo "VARIANT_ID=${NEXIQ_FLAVOR}"
	echo "PRETTY_NAME=\"NEXIQ Signage OS ${NEXIQ_OS_VERSION}\""
	echo "NEXIQ_CHANNEL=${NEXIQ_CHANNEL}"
	echo "NEXIQ_BOARD=${NEXIQ_BOARD:-unknown}"
} > "${TARGET_DIR}/usr/lib/os-release"
ln -sf ../usr/lib/os-release "${TARGET_DIR}/etc/os-release"
