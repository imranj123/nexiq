#!/usr/bin/env bash
# Build, sign and verify a RAUC update bundle from a finished image build.
#
#   mkbundle.sh --images DIR --target DIR (--out FILE.raucb | --out-dir DIR)
#               [--version V] [--rootfs FILE] [--boot FILE | --no-boot]
#               [--rauc BIN] [--from-os0]
#
#   --images   Buildroot output/images (rootfs.squashfs, boot.vfat)
#   --target   Buildroot output/target: compatible comes from its
#              etc/rauc/system.conf and the version from its os-release
#   --out-dir  write <compatible>-<version>.raucb into DIR
#   --version  override the bundle version (tests build newer and older ones)
#   --rootfs   use this squashfs instead of the image's (test bundles)
#   --boot     use this boot region image instead of the image's boot.vfat
#   --no-boot  leave the boot region out: the update writes a rootfs slot only
#   --from-os0 sign a full OS 1 build for the same board's OS 0 installer
#
# Signing (docs/adr/0009-ota-signing-pki.md), chosen by NEXIQ_SIGNING:
#   dev     (default) the committed development signer, os/rauc/dev-keys.
#           Only development images trust it.
#   pkcs11  the release signer, whose key never leaves the KMS/HSM:
#             NEXIQ_PKCS11_URI    pkcs11:... URI of the signing key
#             RAUC_PKCS11_MODULE  the PKCS#11 module (read by RAUC/OpenSSL)
#             NEXIQ_SIGNING_CERT  its certificate: a file, or a pkcs11: URI
#                                 (os/rauc/release/signing.cert.pem)
#             NEXIQ_KEYRING       the release keyring (os/rauc/release/keyring.pem)
#
# The bundle is verified the way a unit will check it (CRL, codeSigning
# purpose, compatible) before this script succeeds.
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
IMAGES="" TARGET="" OUT="" OUT_DIR="" VERSION="" ROOTFS="" BOOT="" NO_BOOT=0 RAUC=rauc
FROM_OS0=0
while [ $# -gt 0 ]; do
	case "$1" in
		--images) IMAGES="$2"; shift 2 ;;
		--target) TARGET="$2"; shift 2 ;;
		--out) OUT="$2"; shift 2 ;;
		--out-dir) OUT_DIR="$2"; shift 2 ;;
		--version) VERSION="$2"; shift 2 ;;
		--rootfs) ROOTFS="$2"; shift 2 ;;
		--boot) BOOT="$2"; shift 2 ;;
		--no-boot) NO_BOOT=1; shift ;;
		--from-os0) FROM_OS0=1; shift ;;
		--rauc) RAUC="$2"; shift 2 ;;
		*) echo "mkbundle: unknown argument $1" >&2; exit 2 ;;
	esac
done
[ -n "$IMAGES" ] && [ -n "$TARGET" ] && { [ -n "$OUT" ] || [ -n "$OUT_DIR" ]; } || {
	sed -n '2,17p' "$0" >&2; exit 2; }

CONF="$TARGET/etc/rauc/system.conf"
[ -f "$CONF" ] || { echo "mkbundle: no $CONF (is this a NEXIQ build?)" >&2; exit 1; }
COMPATIBLE="$(sed -n 's/^compatible=//p' "$CONF" | head -1)"
[ -n "$COMPATIBLE" ] || { echo "mkbundle: no compatible in $CONF" >&2; exit 1; }
if [ -z "$VERSION" ]; then
	VERSION="$(sed -n 's/^VERSION_ID="\{0,1\}\([^"]*\)"\{0,1\}$/\1/p' "$TARGET/usr/lib/os-release")"
fi
[ -n "$VERSION" ] || { echo "mkbundle: no version (os-release VERSION_ID or --version)" >&2; exit 1; }
if [ "$FROM_OS0" = 1 ]; then
	# Compatibility describes the system that installs this bundle. The
	# installed root retains its OS 1 compatibility for subsequent updates.
	case "$COMPATIBLE" in
		nexiq-signage-rpi3_64_os1|nexiq-signage-rpizero2w_64_os1|nexiq-signage-rpi4_64_os1|nexiq-signage-rpi5_os1) ;;
		*) echo "mkbundle: no OS 0 migration for $COMPATIBLE" >&2; exit 1 ;;
	esac
	if ! [[ "$VERSION" =~ ^1\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] ||
	   ! grep -Fxq 'NEXIQ_OS_MAJOR=1' "$TARGET/usr/lib/os-release" ||
	   ! grep -Fxq "VERSION_ID=\"$VERSION\"" "$TARGET/usr/lib/os-release" ||
	   [ "$NO_BOOT" != 0 ] || [ -n "$ROOTFS" ] || [ -n "$BOOT" ] ||
	   [ -e "$TARGET/usr/lib/nexiq/developer.enabled" ]; then
		echo 'mkbundle: migration requires the unmodified boot and root images from an unattended OS 1 build' >&2
		exit 1
	fi
	COMPATIBLE="${COMPATIBLE%_os1}"
fi
[ -n "$OUT" ] || OUT="$OUT_DIR/$COMPATIBLE-$VERSION.raucb"

ROOTFS="${ROOTFS:-$IMAGES/rootfs.squashfs}"
BOOT="${BOOT:-$IMAGES/boot.vfat}"
[ -f "$ROOTFS" ] || { echo "mkbundle: no rootfs image $ROOTFS" >&2; exit 1; }
if [ "$NO_BOOT" = 0 ] && [ ! -f "$BOOT" ]; then
	echo "mkbundle: no boot image $BOOT" >&2; exit 1
fi

case "${NEXIQ_SIGNING:-dev}" in
	dev)
		CERT="$HERE/dev-keys/signing.cert.pem"
		KEY="$HERE/dev-keys/signing.key.pem"
		KEYRING="$HERE/dev-keys/keyring.pem"
		;;
	pkcs11)
		KEY="${NEXIQ_PKCS11_URI:?NEXIQ_PKCS11_URI (pkcs11:...) is required for release signing}"
		case "$KEY" in pkcs11:*) ;; *) echo "mkbundle: NEXIQ_PKCS11_URI must be a pkcs11: URI" >&2; exit 1 ;; esac
		: "${RAUC_PKCS11_MODULE:?RAUC_PKCS11_MODULE (the PKCS#11 module path) is required}"
		CERT="${NEXIQ_SIGNING_CERT:-$HERE/release/signing.cert.pem}"
		KEYRING="${NEXIQ_KEYRING:-$HERE/release/keyring.pem}"
		;;
	*) echo "mkbundle: NEXIQ_SIGNING must be dev or pkcs11" >&2; exit 1 ;;
esac
for f in "$CERT" "$KEYRING"; do
	case "$f" in pkcs11:*) continue ;; esac
	[ -f "$f" ] || { echo "mkbundle: missing $f" >&2; exit 1; }
done

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
mkdir "$STAGE/bundle"
cp "$ROOTFS" "$STAGE/bundle/rootfs.squashfs"
{
	echo "[update]"
	echo "compatible=$COMPATIBLE"
	echo "version=$VERSION"
	echo
	echo "[bundle]"
	echo "format=verity"
	echo
	echo "[image.rootfs]"
	echo "filename=rootfs.squashfs"
} > "$STAGE/bundle/manifest.raucm"
if [ "$NO_BOOT" = 0 ]; then
	cp "$BOOT" "$STAGE/bundle/boot.vfat"
	printf '\n[image.bootloader]\nfilename=boot.vfat\n' >> "$STAGE/bundle/manifest.raucm"
fi

# Verified the way a unit checks it: the same compatible, the CRL, and the
# codeSigning purpose. (Without the purpose, OpenSSL's default S/MIME check
# would refuse a signer issued only for code signing.)
cat > "$STAGE/system.conf" <<CONF
[system]
compatible=$COMPATIBLE
bootloader=noop
bundle-formats=-plain

[keyring]
path=$KEYRING
check-crl=true
check-purpose=codesign
CONF

mkdir -p "$(dirname "$OUT")"
rm -f "$OUT"
"$RAUC" --conf="$STAGE/system.conf" bundle --cert="$CERT" --key="$KEY" "$STAGE/bundle" "$OUT"
"$RAUC" --conf="$STAGE/system.conf" info "$OUT" >/dev/null
echo "mkbundle: $OUT ($COMPATIBLE $VERSION, signed: ${NEXIQ_SIGNING:-dev})"
