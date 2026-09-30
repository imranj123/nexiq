#!/usr/bin/env bash
# Smoke-test a deployed environment from outside, through DNS, TLS and the
# edge: the web apps, the API contract, the device gateway and, when canary
# credentials are set, a full sign-in.
#
#   deploy/scripts/smoke.sh nexiq-staging.app
#
# Optional env: SMOKE_EMAIL, SMOKE_PASSWORD and SMOKE_ORG (an organization
# slug; empty signs in to the account only). The canary is an ordinary member
# (viewer is enough) of an organization that doesn't require a second factor:
# owners and staff always need one, which a script can't give.
set -euo pipefail
domain="${1:?usage: smoke.sh <domain>}"
failures=0

# expect STATUS URL [curl args…]: retried briefly, since DNS and certificates
# of a fresh environment can lag the rollout.
expect() {
  local want="$1" url="$2" got=""
  shift 2
  for _ in $(seq 1 10); do
    got="$(curl -sS -o /dev/null -w '%{http_code}' --max-time 10 "$@" "$url" || true)"
    [[ "$got" == "$want" ]] && { echo "ok   $want $url"; return 0; }
    sleep 6
  done
  echo "FAIL $url: got $got, want $want"
  failures=$((failures + 1))
}

expect 200 "https://api.${domain}/v1/openapi.json"
expect 200 "https://app.${domain}/"
expect 200 "https://admin.${domain}/"
# Plain HTTP only redirects.
expect 301 "http://app.${domain}/"
# The gateway answers a plain request with 426 (not a 404 or 502 from the
# edge), so the route and the backend are both there.
expect 426 "https://devices.${domain}/v1/connect"

if [[ -n "${SMOKE_EMAIL:-}" && -n "${SMOKE_PASSWORD:-}" ]]; then
  host="api.${domain}"
  body="$(jq -n --arg e "$SMOKE_EMAIL" --arg p "$SMOKE_PASSWORD" '{email: $e, password: $p}')"
  session="$(curl -fsS --max-time 15 -H 'Content-Type: application/json' \
    ${SMOKE_ORG:+-H "X-Org-Slug: $SMOKE_ORG"} -d "$body" "https://${host}/v1/auth/login")" || {
    echo "FAIL canary sign-in"
    exit 1
  }
  token="$(jq -er 'select(.status == "signed_in") | .session.token' <<<"$session")" || {
    echo "FAIL canary sign-in: $(jq -r .status <<<"$session") (the canary must not need a second factor)"
    exit 1
  }
  echo "::add-mask::$token"
  expect 200 "https://${host}/v1/me" -H "Authorization: Bearer $token"
  curl -fsS -o /dev/null --max-time 10 -X POST -H "Authorization: Bearer $token" "https://${host}/v1/auth/logout" ||
    echo "warn: canary sign-out failed"
  echo "ok   canary sign-in and sign-out"
else
  echo "skip canary sign-in (no SMOKE_EMAIL/SMOKE_PASSWORD)"
fi

if ((failures > 0)); then
  echo "$failures smoke check(s) failed"
  exit 1
fi
echo "smoke checks passed for ${domain}"
