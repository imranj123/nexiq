#!/usr/bin/env bash
# Build a signed update bundle from a board's finished Buildroot build.
#
#   os/rauc/build-bundle.sh <board> <out-dir> [mkbundle.sh options]
#
# Runs mkbundle.sh in the build container against the board's volume
# (nexiq-br-<board>), with the host rauc that build made. The bundle lands in
# <out-dir> as <compatible>-<version>.raucb. Signing follows NEXIQ_SIGNING
# (dev by default; pkcs11 for releases): see mkbundle.sh and os/rauc/README.md.
set -euo pipefail

BOARD="${1:?usage: build-bundle.sh <board> <out-dir> [mkbundle options]}"
OUT_DIR="${2:?usage: build-bundle.sh <board> <out-dir> [mkbundle options]}"
shift 2
REPO_ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
VOLUME="nexiq-br-${BOARD}"
IMAGE_TAG=nexiq-os-build:bookworm

docker volume inspect "$VOLUME" >/dev/null 2>&1 || {
	echo "no such volume: $VOLUME (build the board first)" >&2; exit 2; }
mkdir -p "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd)"

# A PKCS#11 module lives on the runner, often with a configuration file and a
# credential of its own (a cloud KMS module): the container sees the module's
# directory and NEXIQ_PKCS11_MOUNTS (space-separated paths) at the same paths,
# and gets the variables named in NEXIQ_PKCS11_ENV. See deploy/runners.
# Expanded as ${MOUNTS[@]+…}: an empty array under set -u is an error in the
# bash 3.2 macOS ships ("MOUNTS[@]: unbound variable").
MOUNTS=()
for p in ${RAUC_PKCS11_MODULE:+"$(dirname "$RAUC_PKCS11_MODULE")"} ${NEXIQ_PKCS11_MOUNTS:-}; do
	MOUNTS+=(-v "$p:$p:ro")
done
for v in ${NEXIQ_PKCS11_ENV:-}; do
	MOUNTS+=(-e "$v")
done

docker run --rm \
	-v "${VOLUME}:/work:ro" \
	-v "${REPO_ROOT}:/repo:ro" \
	-v "${OUT_DIR}:/out" \
	${MOUNTS[@]+"${MOUNTS[@]}"} \
	-e NEXIQ_SIGNING -e NEXIQ_PKCS11_URI -e RAUC_PKCS11_MODULE -e RAUC_PKCS11_PIN \
	-e NEXIQ_SIGNING_CERT -e NEXIQ_KEYRING \
	"$IMAGE_TAG" bash -euo pipefail -c '
		O=/work/buildroot/output
		export PATH="$O/host/bin:$O/host/sbin:$PATH"
		/repo/os/rauc/mkbundle.sh --rauc "$O/host/bin/rauc" \
			--images "$O/images" --target "$O/target" --out-dir /out "$@"
	' bash "$@"
