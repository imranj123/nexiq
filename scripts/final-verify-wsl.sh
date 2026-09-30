#!/usr/bin/env bash
set -euo pipefail
export PATH="$HOME/.local/bin:$PATH"
if command -v mise >/dev/null 2>&1; then eval "$(mise activate bash)"; fi
ROOT="/mnt/c/Users/D E L L/brother-nexiq"
cd "$ROOT/cloud"
echo "=== OpenAPI regen ==="
go test -count=1 ./internal/api/ -run TestCommittedSpecMatchesTheCode -update
go test -count=1 ./internal/api/ -run TestCommittedSpecMatchesTheCode
echo "=== gen api clients ==="
cd "$ROOT/apps/admin"
npm run gen:api
cd "$ROOT/cloud"
cd "$ROOT/cloud"
echo "=== focused api tests (via task test:cloud only) ==="
cd "$ROOT"
mise exec -- task test:cloud
echo "=== task test:daemon ==="
mise exec -- task test:daemon
echo "=== protocol ==="
cd "$ROOT/protocol/devicewire"
go test -count=1 ./...
echo "=== admin ==="
cd "$ROOT/apps/admin"
npm run typecheck
npm test
echo "=== mobile ==="
cd "$ROOT/apps/mobile"
npm run typecheck
npm test
echo "=== flutter ==="
cd "$ROOT/player"
flutter pub get
flutter analyze
flutter test
