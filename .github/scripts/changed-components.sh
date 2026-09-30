#!/usr/bin/env bash
# Decide which components a push or pull request touches, so ci.yml runs only
# the jobs that matter. Any doubt (new branch, force-push, manual run) means
# every component is checked.
#
# Inputs (env): EVENT_NAME, BASE_SHA (pull_request/merge_group), BEFORE_SHA (push)
# Output: <component>=true|false lines appended to $GITHUB_OUTPUT
set -euo pipefail
: "${GITHUB_OUTPUT:?GITHUB_OUTPUT is not set}"

components=(cloud daemon admin mobile player os deploy workflows)

everything() {
  for c in "${components[@]}"; do echo "${c}=true"; done >>"$GITHUB_OUTPUT"
  echo "checking every component: $1"
  exit 0
}

case "${EVENT_NAME:-}" in
  pull_request | merge_group) base="${BASE_SHA:-}" ;;
  push) base="${BEFORE_SHA:-}" ;;
  *) everything "event ${EVENT_NAME:-unknown}" ;;
esac

if [[ -z "$base" || "$base" =~ ^0+$ ]] || ! git cat-file -e "${base}^{commit}" 2>/dev/null; then
  everything "no usable base commit"
fi

changed="$(git diff --name-only "$base" HEAD)"
printf 'changed files:\n%s\n' "$changed"

# Files every component's checks depend on.
shared='^(\.github/workflows/ci\.yml|\.github/scripts/)'

touches() {
  if grep -qE "$1|$shared" <<<"$changed"; then echo true; else echo false; fi
}

{
  echo "cloud=$(touches '^(cloud/|protocol/|\.golangci\.yml)')"
  echo "daemon=$(touches '^(daemon/|protocol/|\.golangci\.yml)')"
  echo "admin=$(touches '^(apps/admin/|apps/mobile/src/lib/api/schema\.gen\.ts|protocol/)')"
  echo "mobile=$(touches '^(apps/mobile/|protocol/)')"
  echo "player=$(touches '^player/')"
  echo "os=$(touches '^(os/|daemon/go\.mod|player/|assets/brand/|\.gitattributes|\.gitleaks\.toml|.*\.sh$)')"
  echo "deploy=$(touches '^deploy/')"
  echo "workflows=$(touches '^\.github/')"
} >>"$GITHUB_OUTPUT"
