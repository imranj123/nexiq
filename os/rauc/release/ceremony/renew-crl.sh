#!/usr/bin/env bash
# Renew the root's CRL, revoking certificates if asked, offline:
#   renew-crl.sh ROOT_DIR [CERT_TO_REVOKE.pem ...]
# Writes ROOT_DIR/crl.pem and ROOT_DIR/keyring.pem. Ship the new keyring in an
# update signed by a signer that isn't revoked. An expired CRL stops every
# update on every unit: renew it at least six months before it lapses.
. "$(dirname "$0")/common.sh"
[ $# -ge 1 ] || { echo "usage: renew-crl.sh ROOT_DIR [CERT_TO_REVOKE.pem ...]" >&2; exit 2; }
require_offline
DIR="$1"; shift
# shellcheck disable=SC2034  # log() in common.sh writes to it
TRANSCRIPT="$DIR/transcript.txt"
passin=()
[ "$REHEARSAL" = 1 ] && passin=(-passin "env:NEXIQ_CEREMONY_PASS")
for cert in "$@"; do
	openssl ca -batch -config "$DIR/ca.cnf" -revoke "$cert" -crl_reason keyCompromise "${passin[@]}" 2>/dev/null
	log "revoked serial $(openssl x509 -in "$cert" -noout -serial | cut -d= -f2) ($(fingerprint "$cert"))"
done
openssl ca -batch -config "$DIR/ca.cnf" -gencrl -crlexts crl "${passin[@]}" \
	-crl_lastupdate "$START" -crl_nextupdate "$(days_ahead 730)" -out "$DIR/crl.pem" 2>/dev/null
cat "$DIR/root-ca.cert.pem" "$DIR/crl.pem" >"$DIR/keyring.pem"
log "CRL renewed, next update $(openssl crl -in "$DIR/crl.pem" -noout -nextupdate | cut -d= -f2)"
