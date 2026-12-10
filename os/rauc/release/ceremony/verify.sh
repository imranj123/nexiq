#!/usr/bin/env bash
# Check a keyring and signer before they ship: verify.sh KEYRING.pem SIGNER.cert.pem [MIN_DAYS]
#
# Safe on any machine (public files only). Fails when the signer doesn't
# chain to the root for code signing, is revoked, the CRL isn't the root's,
# or the CRL or the signer lapses within MIN_DAYS (180 by default).
set -euo pipefail
[ $# -ge 2 ] || { echo "usage: verify.sh KEYRING.pem SIGNER.cert.pem [MIN_DAYS]" >&2; exit 2; }
KEYRING="$1" SIGNER="$2" DAYS="${3:-180}"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
sed -n '/-----BEGIN CERTIFICATE-----/,/-----END CERTIFICATE-----/p' "$KEYRING" >"$work/root.pem"
sed -n '/-----BEGIN X509 CRL-----/,/-----END X509 CRL-----/p' "$KEYRING" >"$work/crl.pem"
[ -s "$work/root.pem" ] || { echo "verify: no root certificate in $KEYRING" >&2; exit 1; }
[ -s "$work/crl.pem" ] || { echo "verify: no CRL in $KEYRING: units check one (check-crl=true)" >&2; exit 1; }
openssl x509 -in "$work/root.pem" -noout -text | grep -q 'CA:TRUE' || { echo "verify: the keyring's certificate isn't a CA" >&2; exit 1; }
openssl crl -in "$work/crl.pem" -CAfile "$work/root.pem" -noout 2>&1 | grep -q 'verify OK' \
	|| { echo "verify: the CRL isn't signed by the root" >&2; exit 1; }
if ! chain="$(openssl verify -CAfile "$work/root.pem" -CRLfile "$work/crl.pem" -crl_check "$SIGNER" 2>&1)"; then
	if grep -q 'certificate revoked' <<<"$chain"; then echo "verify: the signer is revoked" >&2
	else echo "verify: the signer doesn't chain to the root: $chain" >&2; fi
	exit 1
fi
# Code signing, as units check it (check-purpose=codesign): an extended key
# usage of Code Signing and a key usage of Digital Signature. Checked here
# rather than with -purpose codesign, which OpenSSL only has from 3.2 (Ubuntu
# 24.04, where CI runs, has 3.0).
usage="$(openssl x509 -in "$SIGNER" -noout -ext extendedKeyUsage,keyUsage 2>/dev/null || true)"
if ! grep -q 'Code Signing' <<<"$usage" || ! grep -q 'Digital Signature' <<<"$usage"; then
	echo "verify: the signer isn't issued for code signing" >&2
	exit 1
fi
secs=$((DAYS * 86400))
openssl x509 -in "$SIGNER" -noout -checkend "$secs" >/dev/null || { echo "verify: the signer lapses within $DAYS days" >&2; exit 1; }
openssl x509 -in "$work/root.pem" -noout -checkend "$secs" >/dev/null || { echo "verify: the root lapses within $DAYS days" >&2; exit 1; }
next="$(openssl crl -in "$work/crl.pem" -noout -nextupdate | cut -d= -f2)"
next_s="$(date -u -d "$next" +%s 2>/dev/null || date -u -j -f '%b %e %T %Y %Z' "$next" +%s)"
if [ "$next_s" -lt "$(( $(date -u +%s) + secs ))" ]; then
	echo "verify: the CRL lapses on $next, within $DAYS days: renew it (renew-crl.sh)" >&2
	exit 1
fi
if [ "${NEXIQ_ALLOW_REHEARSAL:-0}" != 1 ] && openssl x509 -in "$work/root.pem" -noout -subject | grep -q REHEARSAL; then
	echo "verify: this is a REHEARSAL root, never for release" >&2
	exit 1
fi
echo "keyring and signer OK: CRL good until $next"
