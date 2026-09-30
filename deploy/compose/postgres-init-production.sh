#!/bin/bash
# Runs once when the Postgres data directory is first created. Creates an
# ordinary application login (no BYPASSRLS, no CREATEDB). Requires
# NEXIQ_DB_PASSWORD in the postgres container environment.
set -euo pipefail

if [ -z "${NEXIQ_DB_PASSWORD:-}" ]; then
  echo "postgres-init-production: NEXIQ_DB_PASSWORD is required" >&2
  exit 1
fi

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<-EOSQL
	CREATE ROLE nexiq LOGIN PASSWORD '${NEXIQ_DB_PASSWORD}';
	CREATE DATABASE nexiq OWNER nexiq;
EOSQL
