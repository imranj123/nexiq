#!/usr/bin/env bash
# Issue the bundle signer's certificate, offline: issue-signer.sh ROOT_DIR SIGNER.csr OUT.cert.pem
#
# The CSR comes from the signing key inside the KMS/HSM (made through its
# PKCS#11 module on the runner; the key never leaves it). Two years, code
# signing only: units require it (check-purpose=codesign).
. "$(dirname "$0")/common.sh"
[ $# = 3 ] || { echo "usage: issue-signer.sh ROOT_DIR SIGNER.csr OUT.cert.pem" >&2; exit 2; }
require_offline
DIR="$1" CSR="$2" OUT="$3"
# shellcheck disable=SC2034  # log() in common.sh writes to it
TRANSCRIPT="$DIR/transcript.txt"
openssl req -in "$CSR" -noout -verify 2>/dev/null || { echo "issue-signer: the CSR's signature doesn't verify" >&2; exit 1; }
if ! openssl req -in "$CSR" -noout -text | grep -q 'ASN1 OID: prime256v1'; then
	echo "issue-signer: the signer must be an ECDSA P-256 key" >&2
	exit 1
fi
passin=()
[ "$REHEARSAL" = 1 ] && passin=(-passin "env:NEXIQ_CEREMONY_PASS")
openssl ca -batch -config "$DIR/ca.cnf" -in "$CSR" -extensions signer "${passin[@]}" \
	-subj "/O=NEXIQ/CN=$NAME_PREFIX Bundle Signer $(date -u +%Y-%m)" \
	-startdate "$START" -enddate "$(days_ahead 730)" -out "$OUT" 2>/dev/null
pem_only "$OUT"
openssl verify -CAfile "$DIR/root-ca.cert.pem" -purpose any "$OUT" >/dev/null
log "signer issued: serial $(openssl x509 -in "$OUT" -noout -serial | cut -d= -f2), SHA-256 $(fingerprint "$OUT"), until $(openssl x509 -in "$OUT" -noout -enddate | cut -d= -f2)"
