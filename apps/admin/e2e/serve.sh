#!/usr/bin/env bash
# Runs the cloud the way production does — one Go binary serving the
# embedded consoles — on a fresh database, for the Playwright suite.
#
#   E2E_DATABASE_URL  Postgres to wipe and use (default: nexiq_e2e on localhost)
#   E2E_PORT          HTTP port (default 8787); consoles on <host>.nexiq.localhost:<port>
#   E2E_BUILD=0       reuse the binaries in E2E_BIN instead of building the
#                     consoles and the cloud first
#   NEXIQ_SMTP_URL    defaults to Mailpit on localhost:1025
#
# Media goes to an in-memory S3 on E2E_PORT+2 (fakes3), and the media worker
# runs inside `all` when ffmpeg is installed.
set -euo pipefail

root=$(cd "$(dirname "$0")/../../.." && pwd)
bin=${E2E_BIN:-${RUNNER_TEMP:-/tmp}/nexiq-e2e}
db=${E2E_DATABASE_URL:-postgres://nexiq:nexiq@localhost:5432/nexiq_e2e?sslmode=disable}
port=${E2E_PORT:-8787}
mkdir -p "$bin"

if [ "${E2E_BUILD:-1}" != 0 ]; then
  (cd "$root/apps/admin" && npm run build --silent)
  find "$root/cloud/internal/web/dist" -mindepth 1 ! -name .gitkeep -delete
  cp -R "$root/apps/admin/dist/." "$root/cloud/internal/web/dist/"
  (cd "$root/cloud" && go build -o "$bin/" ./cmd/nexiq-cloud ./cmd/nexiqctl ./internal/storage/storagetest/fakes3)
fi

s3="127.0.0.1:$((port + 2))"
# In the web server's process group, so it stops with the suite.
"$bin/fakes3" -addr "$s3" &

# Every run starts from nothing: the suite creates its own staff account
# and learns its authenticator secret while enrolling it.
psql -q "$db" -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;' >/dev/null

export NEXIQ_ENV=development NEXIQ_DATABASE_URL="$db" NEXIQ_BASE_DOMAIN=nexiq.localhost \
  NEXIQ_PUBLIC_PORT="$port" NEXIQ_HTTP_ADDR=":$port" NEXIQ_ADMIN_ADDR=":$((port + 1000))" \
  NEXIQ_SMTP_URL="${NEXIQ_SMTP_URL:-smtp://localhost:1025}" NEXIQ_LOG_FORMAT=text \
  NEXIQ_S3_ENDPOINT="http://$s3" NEXIQ_S3_BUCKET=nexiq-e2e
"$bin/nexiq-cloud" migrate
printf 'nexiq-e2e-staff-password\n' | "$bin/nexiqctl" create-platform-admin -email staff@nexiq.test -name "E2E Staff"
"$bin/nexiqctl" seed-demo
exec "$bin/nexiq-cloud" all
