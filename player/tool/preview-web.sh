#!/usr/bin/env bash
# Preview the NEXIQ player on a desktop, with a real nexiqd behind it.
#
# Usage: player/tool/preview-web.sh [--no-open]
#        player/tool/preview-web.sh stop
#
# The player cannot run in the QEMU image: flutter-pi needs the Pi's GPU (KMS +
# GLES), which QEMU's raspi3b does not emulate. This runs the same Dart code as
# a Flutter web app instead — same widgets, same Skia rendering — in the
# browser, talking to a real nexiqd:
#
#   1. builds the player for the web with the Flutter SDK Buildroot installed
#      in the OS build volume (no Flutter needed on this machine), with
#      CanvasKit bundled so it works offline
#   2. builds nexiqd with the Go toolchain from the same volume and runs it in
#      a container. Its cloud URL points at a dead local port, so a preview
#      never contacts the real NEXIQ cloud; Wi-Fi and SoftAP report unavailable.
#   3. serves both from http://127.0.0.1:8090 — the address the player calls —
#      and opens it
#
# Needs a finished image build (os/docker/build.sh rpi3_64_prebuilt) for the
# SDKs. What differs from the device: no hand-off from nexiq-splash (the bar
# starts at U-Boot's 20%), and the browser window is the "screen".
set -euo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
PLAYER="$(cd "$HERE/.." && pwd)"
REPO="$(cd "$PLAYER/.." && pwd)"
VOLUME="${NEXIQ_PREVIEW_VOLUME:-nexiq-br-rpi3_64_prebuilt}"
OUT="$PLAYER/build/preview"
DAEMON_NAME=nexiq-preview-daemon
DAEMON_PORT=18090
IMAGE_TAG=nexiq-os-build:bookworm

if [ "${1:-}" = stop ]; then
  docker rm -f "$DAEMON_NAME" >/dev/null 2>&1 || true
  pkill -f "preview_server.py $OUT/web" 2>/dev/null || true
  echo "preview stopped"
  exit 0
fi

docker volume inspect "$VOLUME" >/dev/null 2>&1 || {
  echo "no build volume $VOLUME — run os/docker/build.sh rpi3_64_prebuilt first" >&2; exit 1; }
mkdir -p "$OUT"

echo "==> building the player for the web"
docker run --rm --platform linux/amd64 -v "$VOLUME:/work:ro" -v "$PLAYER:/src:ro" \
  -v "$OUT:/out" "$IMAGE_TAG" bash -euc '
  cp -r /work/buildroot/output/host/share/flutter/sdk /tmp/sdk
  export HOME=/tmp/home PUB_CACHE=/tmp/pub PATH=/tmp/sdk/bin:$PATH
  mkdir -p $HOME; cp -r /src /tmp/p; cd /tmp/p; rm -rf .dart_tool build
  flutter config --no-analytics >/dev/null 2>&1 || true
  # The project targets flutter-pi only; add the web scaffold to this
  # throwaway copy, never to the repo.
  flutter create --platforms=web --project-name nexiq_player . >/dev/null
  flutter pub get >/dev/null
  flutter build web --release --no-web-resources-cdn 2>&1 | grep -vE "^\s*$" | tail -3
  rm -rf /out/web; cp -r build/web /out/web
'

echo "==> building nexiqd"
docker run --rm --platform linux/amd64 -v "$VOLUME:/work:ro" -v "$REPO/daemon:/src:ro" \
  -v "$OUT:/out" "$IMAGE_TAG" bash -euc '
  export GOROOT=/work/buildroot/output/host/lib/go PATH=/work/buildroot/output/host/lib/go/bin:$PATH
  export GOCACHE=/tmp/gocache GOPATH=/tmp/gopath GOFLAGS=-mod=vendor CGO_ENABLED=0 GOTOOLCHAIN=local
  cp -r /src /tmp/d; cd /tmp/d; go build -o /out/nexiqd ./cmd/nexiqd
'

echo "==> starting nexiqd"
docker rm -f "$DAEMON_NAME" >/dev/null 2>&1 || true
docker run -d --name "$DAEMON_NAME" --platform linux/amd64 \
  -p "127.0.0.1:${DAEMON_PORT}:8090" -v "$OUT:/opt/preview:ro" \
  -e NEXIQ_DATA=/tmp/nexiq -e NEXIQ_PLAYER_API=0.0.0.0:8090 -e NEXIQ_LOCAL_API=0.0.0.0:8080 \
  -e NEXIQ_CLOUD_URL=ws://127.0.0.1:9/v1/device/ws \
  debian:bookworm-slim /opt/preview/nexiqd >/dev/null
for _ in $(seq 1 50); do
  curl -fs "http://127.0.0.1:${DAEMON_PORT}/v1/player/state" >/dev/null 2>&1 && break
  sleep 0.2
done

echo "==> serving on http://127.0.0.1:8090/  (stop: player/tool/preview-web.sh stop)"
pkill -f "preview_server.py $OUT/web" 2>/dev/null || true
nohup python3 "$HERE/preview_server.py" "$OUT/web" "http://127.0.0.1:${DAEMON_PORT}" 8090 \
  > "$OUT/server.log" 2>&1 &
sleep 1
if [ "${1:-}" != --no-open ] && command -v open >/dev/null 2>&1; then
  open -a Safari "http://127.0.0.1:8090/"
fi
