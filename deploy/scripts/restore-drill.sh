#!/usr/bin/env bash
# Checks a database restored from backup is one NEXIQ could run on, and how
# long the restore took against the RTO (docs/runbooks/disaster-recovery.md).
#
#   RESTORED_URL=postgres://…  deploy/scripts/restore-drill.sh
#
# RESTORED_URL   the restored database (a throwaway copy; nothing is written)
# STARTED_AT     when the restore began (Unix seconds); default: now, which
#                checks the database but can't measure the RTO
# RTO_SECONDS    the objective, default 3600
# TARGET_TIME    the point in time restored to (RFC 3339), to check the RPO:
#                the newest audit entry must be within RPO_SECONDS before it
# RPO_SECONDS    default 300
# MIN_ORGS       organizations the copy must hold, default 1
#
# Needs psql. Prints a summary (Markdown, for $GITHUB_STEP_SUMMARY) and
# exits non-zero on any failure.
set -euo pipefail
cd "$(dirname "$0")/../.."

: "${RESTORED_URL:?RESTORED_URL is the restored database}"
STARTED_AT="${STARTED_AT:-$(date +%s)}"
RTO_SECONDS="${RTO_SECONDS:-3600}"
RPO_SECONDS="${RPO_SECONDS:-300}"
MIN_ORGS="${MIN_ORGS:-1}"

failures=0
report=()
# As the cloud's platform pool: every organization's rows are visible only
# with app.scope=platform (row-level security is forced, ADR 0011).
q() { PGOPTIONS="-c app.scope=platform" psql "$RESTORED_URL" -X -A -t -v ON_ERROR_STOP=1 -c "$1"; }
ok() { report+=("| ✅ | $1 |"); }
bad() {
  report+=("| ❌ | $1 |")
  failures=$((failures + 1))
}

# 1. The schema is the newest this code knows.
want="$(find cloud/internal/db/migrations -name '[0-9]*.sql' -exec basename {} \; | sort | tail -1 | sed 's/_.*//; s/^0*//')"
have="$(q "SELECT COALESCE(max(version_id), 0) FROM goose_db_version WHERE is_applied")"
if [[ "$have" == "$want" ]]; then ok "schema at migration $have"; else bad "schema at migration $have, the code expects $want"; fi

# 2. The login can't bypass row-level security (the cloud refuses to run otherwise).
role="$(q "SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user")"
if [[ "$role" == "f" ]]; then ok "the login is an ordinary role"; else bad "the login is a superuser or bypasses RLS: restore with the application's role"; fi

# 3. Every table holding an organization's rows is still behind RLS.
unprotected="$(q "SELECT string_agg(c.relname, ', ' ORDER BY c.relname)
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'org_id' AND NOT a.attisdropped
  WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relispartition
    AND NOT (c.relrowsecurity AND c.relforcerowsecurity)")"
if [[ -z "$unprotected" ]]; then ok "row-level security on every tenant table"; else bad "no forced row-level security on: $unprotected"; fi

# 4. It holds the data, not an empty schema.
orgs="$(q "SELECT count(*) FROM organizations")"
devices="$(q "SELECT count(*) FROM devices")"
users="$(q "SELECT count(*) FROM users")"
if ((orgs >= MIN_ORGS)); then ok "$orgs organizations, $users accounts, $devices screens"; else bad "only $orgs organizations (want at least $MIN_ORGS)"; fi

# 5. RPO: how far behind the restore target the newest write is.
if [[ -n "${TARGET_TIME:-}" ]]; then
  lag="$(q "SELECT COALESCE(extract(epoch FROM '$TARGET_TIME'::timestamptz - max(at))::int, -1) FROM audit_log")"
  if ((lag >= 0 && lag <= RPO_SECONDS)); then
    ok "newest audit entry ${lag}s before the target (RPO ${RPO_SECONDS}s)"
  else
    bad "newest audit entry ${lag}s before the target, over the RPO of ${RPO_SECONDS}s (or none at all)"
  fi
fi

# 6. RTO: from starting the restore to a database that passes.
took=$(($(date +%s) - STARTED_AT))
span() { printf '%dm%02ds' $(($1 / 60)) $(($1 % 60)); }
if ((took <= RTO_SECONDS)); then
  ok "restored and checked in $(span "$took") (RTO $(span "$RTO_SECONDS"))"
else
  bad "took $(span "$took"), over the RTO of $(span "$RTO_SECONDS")"
fi

{
  echo "## Restore drill"
  echo
  echo "| | Check |"
  echo "|---|---|"
  printf '%s\n' "${report[@]}"
} | tee -a "${GITHUB_STEP_SUMMARY:-/dev/null}"
exit $((failures > 0))
