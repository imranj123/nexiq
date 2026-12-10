#!/usr/bin/env bash
# Make the production update root, once, offline: root.sh NEW_DIR
#
# NEW_DIR is on the ceremony's encrypted media. It receives the root's key
# (encrypted with a passphrase typed at the prompt), its certificate, its
# first CRL, the keyring units trust, the CA's state and a transcript.
# Copy NEW_DIR to the second medium before leaving the room.
. "$(dirname "$0")/common.sh"
[ $# = 1 ] || { echo "usage: root.sh NEW_DIR" >&2; exit 2; }
require_offline
DIR="$1"
[ -e "$DIR" ] && { echo "root.sh: $DIR exists; a root is made once" >&2; exit 1; }
mkdir -p "$DIR/issued" && chmod 0700 "$DIR"
# shellcheck disable=SC2034  # log() in common.sh writes to it
TRANSCRIPT="$DIR/transcript.txt"
touch "$DIR/index.txt" && echo 1000 >"$DIR/serial" && echo 1000 >"$DIR/crlnumber"
ca_config "$DIR" >"$DIR/ca.cnf"
log "root ceremony started on $(hostname); rehearsal=$REHEARSAL"

# The key is encrypted at rest: openssl asks for the passphrase (or takes
# NEXIQ_CEREMONY_PASS in a rehearsal).
pass=()
[ "$REHEARSAL" = 1 ] && pass=(-pass "env:NEXIQ_CEREMONY_PASS")
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -aes-256-cbc "${pass[@]}" \
	-out "$DIR/root-ca.key.pem"
chmod 0400 "$DIR/root-ca.key.pem"
passin=()
[ "$REHEARSAL" = 1 ] && passin=(-passin "env:NEXIQ_CEREMONY_PASS")
openssl req -new -key "$DIR/root-ca.key.pem" "${passin[@]}" -subj "/O=NEXIQ/CN=$NAME_PREFIX Update Root" -out "$DIR/root.csr"
# Twenty years.
openssl ca -batch -config "$DIR/ca.cnf" -selfsign -in "$DIR/root.csr" -extensions rootca "${passin[@]}" \
	-startdate "$START" -enddate "$(days_ahead 7305)" -out "$DIR/root-ca.cert.pem" 2>/dev/null
pem_only "$DIR/root-ca.cert.pem"
log "root certificate SHA-256 $(fingerprint "$DIR/root-ca.cert.pem")"

# The first CRL, empty, good for two years (renew-crl.sh well before).
openssl ca -batch -config "$DIR/ca.cnf" -gencrl -crlexts crl "${passin[@]}" \
	-crl_lastupdate "$START" -crl_nextupdate "$(days_ahead 730)" -out "$DIR/crl.pem" 2>/dev/null
cat "$DIR/root-ca.cert.pem" "$DIR/crl.pem" >"$DIR/keyring.pem"
log "CRL next update $(openssl crl -in "$DIR/crl.pem" -noout -nextupdate | cut -d= -f2)"
log "keyring.pem SHA-256 $(openssl dgst -sha256 -r "$DIR/keyring.pem" | cut -d' ' -f1)"
log "root ceremony done: copy $DIR to the second medium; commit keyring.pem only"
