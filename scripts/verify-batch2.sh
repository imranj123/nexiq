#!/usr/bin/env bash
# NEXIQ Batch 2 authoritative stack verification runner (WSL/Linux).
# Usage: bash scripts/verify-batch2.sh [phase]
# Does not fix failures; logs under scripts/verify-batch2-logs/
set -uo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT" || exit 1
LOGDIR="$ROOT/scripts/verify-batch2-logs"
mkdir -p "$LOGDIR"
GOBIN_DIR="$(mise exec -- go env GOPATH 2>/dev/null)/bin"
export PATH="$HOME/.local/bin:$PATH:$GOBIN_DIR"

log() { echo "[$(date -Iseconds)] $*" | tee -a "$LOGDIR/run.log"; }

install_mise() {
  if command -v mise >/dev/null 2>&1; then return 0; fi
  log "Installing mise..."
  curl -fsSL https://mise.run | sh
  export PATH="$HOME/.local/bin:$PATH"
}

install_mise
export PATH="$HOME/.local/bin:$PATH"
mise trust -y 2>/dev/null || true
mise install

if ! command -v sqlc >/dev/null 2>&1; then
  log "Installing sqlc v1.31.1..."
  mise exec -- go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
fi
GOBIN_DIR="$(mise exec -- go env GOPATH)/bin"
export PATH="$GOBIN_DIR:$PATH"

PHASE="${1:-all}"
GO_TEST_FLAGS="-race -count=1"
if ! gcc --version >/dev/null 2>&1; then
  GO_TEST_FLAGS="-count=1"
  log "WARN: gcc missing; running go test without -race (CI uses -race)"
fi
run_env() {
  mise exec -- bash -lc "$1" 2>&1 | tee -a "$LOGDIR/env.txt"
}

if [[ "$PHASE" == "env" || "$PHASE" == "all" ]]; then
  log "=== Phase 1: Environment ==="
  {
    mise exec -- go version
    mise exec -- node --version
    mise exec -- npm --version
    docker --version || true
    docker compose version 2>/dev/null || docker-compose version 2>/dev/null || echo "docker compose: MISSING"
    mise exec -- task --version
    mise exec -- flutter --version 2>&1 | head -3 || true
    mise exec -- dart --version 2>/dev/null || true
    sqlc version
    psql --version 2>/dev/null || echo "psql: MISSING"
    ffmpeg -version 2>/dev/null | head -1 || echo "ffmpeg: MISSING"
  } | tee "$LOGDIR/phase1-env.txt"
fi

if [[ "$PHASE" == "deps" || "$PHASE" == "all" ]]; then
  log "=== Phase 2: dev:deps ==="
  if docker compose version >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
    mise exec -- task dev:deps 2>&1 | tee "$LOGDIR/phase2-deps.txt"
    pg_isready -h 127.0.0.1 -p 5433 -U nexiq -d nexiq 2>&1 | tee -a "$LOGDIR/phase2-deps.txt" || true
  else
    echo "BLOCKED: docker compose or docker daemon unavailable" | tee "$LOGDIR/phase2-deps.txt"
  fi
fi

if [[ "$PHASE" == "migrate" || "$PHASE" == "all" ]]; then
  log "=== Phase 3: migrate ==="
  if pg_isready -h 127.0.0.1 -p 5433 -U nexiq -d nexiq >/dev/null 2>&1; then
    mise exec -- task dev:migrate 2>&1 | tee "$LOGDIR/phase3-migrate.txt"
    psql "postgres://nexiq:nexiq@127.0.0.1:5433/nexiq?sslmode=disable" -v ON_ERROR_STOP=1 -c \
      "SELECT version_id, is_applied FROM goose_db_version ORDER BY version_id DESC LIMIT 5;" 2>&1 | tee -a "$LOGDIR/phase3-migrate.txt"
    psql "postgres://nexiq:nexiq@127.0.0.1:5433/nexiq?sslmode=disable" -c "\d schedules" 2>&1 | tee -a "$LOGDIR/phase3-migrate.txt"
  else
    echo "BLOCKED: postgres not ready on 5433" | tee "$LOGDIR/phase3-migrate.txt"
  fi
fi

if [[ "$PHASE" == "sqlc" || "$PHASE" == "all" ]]; then
  log "=== Phase 4: sqlc ==="
  (cd cloud && mise exec -- bash -lc 'export PATH="$(go env GOPATH)/bin:$PATH" && sqlc generate && sqlc diff && sqlc vet') 2>&1 | tee "$LOGDIR/phase4-sqlc.txt"
  git -C "$ROOT" diff --stat cloud/internal/store/contentdb 2>&1 | tee -a "$LOGDIR/phase4-sqlc.txt" || true
fi

if [[ "$PHASE" == "protocol" || "$PHASE" == "all" ]]; then
  log "=== Phase 5: protocol ==="
  (cd protocol/devicewire && mise exec -- go test $GO_TEST_FLAGS ./...) 2>&1 | tee "$LOGDIR/phase5-protocol.txt"
  (cd cloud && mise exec -- go test $GO_TEST_FLAGS -run TestCommittedSpecMatchesTheCode ./internal/api/) 2>&1 | tee "$LOGDIR/phase5-openapi.txt"
fi

if [[ "$PHASE" == "cloud" || "$PHASE" == "all" ]]; then
  log "=== Phase 6: cloud ==="
  if pg_isready -h 127.0.0.1 -p 5433 -U nexiq -d nexiq >/dev/null 2>&1; then
    mise exec -- task test:cloud 2>&1 | tee "$LOGDIR/phase6-cloud.txt"
  else
    echo "BLOCKED: postgres required for test:cloud" | tee "$LOGDIR/phase6-cloud.txt"
  fi
fi

if [[ "$PHASE" == "daemon" || "$PHASE" == "all" ]]; then
  log "=== Phase 7: daemon ==="
  (cd daemon && mise exec -- go test $GO_TEST_FLAGS ./...) 2>&1 | tee "$LOGDIR/phase7-daemon.txt"
fi

if [[ "$PHASE" == "player" || "$PHASE" == "all" ]]; then
  log "=== Phase 8: player ==="
  (cd player && mise exec -- flutter analyze; cd .. && mise exec -- task test:player) 2>&1 | tee "$LOGDIR/phase8-player.txt"
fi

if [[ "$PHASE" == "os" || "$PHASE" == "all" ]]; then
  log "=== Phase 9: os ==="
  mise exec -- task test:os 2>&1 | tee "$LOGDIR/phase9-os.txt"
fi

if [[ "$PHASE" == "admin-mobile" || "$PHASE" == "all" ]]; then
  log "=== Phase 11: admin/mobile typecheck ==="
  (cd apps/admin && mise exec -- npm run typecheck) 2>&1 | tee "$LOGDIR/phase11-admin-tsc.txt"
  (cd apps/mobile && mise exec -- npm run typecheck) 2>&1 | tee "$LOGDIR/phase11-mobile-tsc.txt"
fi

log "Done phase(s): $PHASE"
