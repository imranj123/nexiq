#!/usr/bin/env bash
# Validates deploy/compose/production.yaml (syntax and required variables).
# Run from the repository root:
#   bash deploy/compose/validate-production.sh
set -euo pipefail

root=$(cd "$(dirname "$0")/../.." && pwd)
compose="$root/deploy/compose/production.yaml"
example="$root/deploy/compose/.env.production.example"

if ! command -v docker >/dev/null 2>&1; then
  echo "docker is required" >&2
  exit 1
fi

tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT

# Substitute placeholders so compose config parsing succeeds (not for production use).
sed -e 's/CHANGE_ME_superuser_only/validate-postgres-super/g' \
    -e 's/CHANGE_ME_app_login/validate-nexiq-app/g' \
    -e 's/CHANGE_ME_base64_32_bytes/validate-data-key-base64-32-bytes-xx/g' \
    -e 's/CHANGE_ME@/validate@/g' \
    -e 's/CHANGE_ME/validate-secret/g' \
    "$example" >"$tmp"

export NEXIQ_ENV_FILE="$tmp"
export NEXIQ_POSTGRES_DATA="${TMPDIR:-/tmp}/nexiq-validate-pg"
export NEXIQ_MEDIA_DATA="${TMPDIR:-/tmp}/nexiq-validate-media"
export NEXIQ_CADDY_DATA="${TMPDIR:-/tmp}/nexiq-validate-caddy-data"
export NEXIQ_CADDY_CONFIG="${TMPDIR:-/tmp}/nexiq-validate-caddy-config"
export NEXIQ_PROXY_CERTS="${TMPDIR:-/tmp}/nexiq-validate-certs"
mkdir -p "$NEXIQ_POSTGRES_DATA" "$NEXIQ_MEDIA_DATA" "$NEXIQ_CADDY_DATA" "$NEXIQ_CADDY_CONFIG" "$NEXIQ_PROXY_CERTS"

docker compose -f "$compose" --env-file "$tmp" config >/dev/null
echo "OK: docker compose config"

if command -v caddy >/dev/null 2>&1; then
  ACME_EMAIL=validate@example.com caddy validate --config "$root/deploy/compose/proxy/Caddyfile"
  echo "OK: caddy validate"
else
  echo "SKIP: caddy CLI not installed (optional; proxy image validates at start)"
fi
