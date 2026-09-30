#!/usr/bin/env bash
# Point-in-time restore (a clone) of a Cloud SQL for PostgreSQL instance, for
# the restore drill (dr-drill.yml). Needs gcloud and jq, and uses the
# caller's Google identity; it
# needs cloudsql.instances.clone, .get and .delete on the project.
#
#   gcp.sh restore   prints the copy's private address
#   gcp.sh delete
#
# DR_SOURCE       the production instance's name
# DR_TARGET       the copy's name (deleted afterwards)
# DR_TARGET_TIME  RFC 3339, the moment to restore to
# DR_PROJECT      the Google Cloud project
set -euo pipefail
: "${DR_TARGET:?}" "${DR_PROJECT:?}"

case "${1:-}" in
  restore)
    : "${DR_SOURCE:?}" "${DR_TARGET_TIME:?}"
    # Waits for the clone to finish.
    gcloud sql instances clone "$DR_SOURCE" "$DR_TARGET" --project "$DR_PROJECT" \
      --point-in-time "$DR_TARGET_TIME" --quiet >/dev/null
    gcloud sql instances describe "$DR_TARGET" --project "$DR_PROJECT" --format json |
      jq -r '[.ipAddresses[] | select(.type == "PRIVATE") | .ipAddress][0] // error("the copy has no private address")'
    ;;
  delete)
    gcloud sql instances delete "$DR_TARGET" --project "$DR_PROJECT" --quiet
    ;;
  *)
    echo "usage: $0 restore|delete" >&2
    exit 2
    ;;
esac
