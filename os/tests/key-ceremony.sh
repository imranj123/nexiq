#!/usr/bin/env bash
# The production update root's ceremony (docs/runbooks/key-ceremony.md),
# rehearsed end to end: root, signer, verification, revocation, and the
# checks that refuse a bad CSR, a second root, a lapsing CRL and a networked
# machine. Also verifies the committed release keyring, once there is one.
cd "$(dirname "$0")/../.." || exit 1
source os/tests/assert.sh
C=os/rauc/release/ceremony
T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
export NEXIQ_CEREMONY_REHEARSAL=1 NEXIQ_CEREMONY_PASS=rehearsal-passphrase NEXIQ_ALLOW_REHEARSAL=1

if bash $C/root.sh "$T/root" >"$T/out" 2>&1; then pass 'a rehearsal root is made'; else fail "root.sh: $(cat "$T/out")"; fi
assert_grep "$T/root/root-ca.key.pem" 'ENCRYPTED PRIVATE KEY' 'the root key is encrypted at rest'
assert_grep "$T/root/keyring.pem" 'BEGIN X509 CRL' 'the keyring carries the CRL'
assert_grep "$T/root/transcript.txt" 'root certificate SHA-256' 'the transcript records the fingerprint'
bash $C/root.sh "$T/root" >/dev/null 2>&1 && fail 'a second root over the first' || pass 'a root is made once'

# The KMS signer's CSR, played by a local key.
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$T/kms.key" 2>/dev/null
openssl req -new -key "$T/kms.key" -subj "/CN=csr" -out "$T/signer.csr" 2>/dev/null
if bash $C/issue-signer.sh "$T/root" "$T/signer.csr" "$T/signing.cert.pem" >/dev/null 2>&1; then pass 'the signer is issued'; else fail 'issue-signer.sh'; fi
openssl x509 -in "$T/signing.cert.pem" -noout -text | grep -q 'Code Signing' && pass 'for code signing only' || fail 'no codeSigning EKU'
if bash $C/verify.sh "$T/root/keyring.pem" "$T/signing.cert.pem" >/dev/null 2>&1; then pass 'keyring and signer verify'; else fail 'verify.sh on a good pair'; fi
# Each refusal must be for its own reason: a verify.sh that refused everything
# (as an OpenSSL without the codesign purpose did) would otherwise pass these.
refused_for() { # refused_for REASON NAME -- verify.sh ARGS
	local reason="$1" name="$2"; shift 3
	if "$@" >"$T/why" 2>&1; then fail "$name: it passed"
	elif grep -q "$reason" "$T/why"; then pass "$name"
	else fail "$name, but for another reason: $(cat "$T/why")"; fi
}
refused_for 'REHEARSAL root' 'a rehearsal root never passes for release' -- \
	env NEXIQ_ALLOW_REHEARSAL=0 bash $C/verify.sh "$T/root/keyring.pem" "$T/signing.cert.pem"
# A keyring whose CRL lapses in 30 days, inside verify.sh's 180-day margin
# while the signer (two years) is well outside it.
openssl ca -config "$T/root/ca.cnf" -gencrl -crldays 30 -passin env:NEXIQ_CEREMONY_PASS -out "$T/short.crl.pem" 2>/dev/null
cat "$T/root/root-ca.cert.pem" "$T/short.crl.pem" >"$T/short-keyring.pem"
refused_for 'the CRL lapses' 'a CRL lapsing soon fails verification' -- \
	bash $C/verify.sh "$T/short-keyring.pem" "$T/signing.cert.pem"

# A certificate from the same root that isn't for code signing (a TLS server's).
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$T/tls.key" 2>/dev/null
openssl req -new -key "$T/tls.key" -subj "/CN=tls" -out "$T/tls.csr" 2>/dev/null
printf 'basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=serverAuth\n' >"$T/tls.ext"
openssl x509 -req -in "$T/tls.csr" -CA "$T/root/root-ca.cert.pem" -CAkey "$T/root/root-ca.key.pem" \
	-passin env:NEXIQ_CEREMONY_PASS -CAcreateserial -days 365 -extfile "$T/tls.ext" -out "$T/tls.cert.pem" 2>/dev/null
refused_for "isn't issued for code signing" 'a signer not issued for code signing fails verification' -- \
	bash $C/verify.sh "$T/root/keyring.pem" "$T/tls.cert.pem"

openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$T/rsa.key" 2>/dev/null
openssl req -new -key "$T/rsa.key" -subj "/CN=rsa" -out "$T/rsa.csr" 2>/dev/null
bash $C/issue-signer.sh "$T/root" "$T/rsa.csr" "$T/rsa.cert.pem" >/dev/null 2>&1 && fail 'an RSA signer was issued' || pass 'only an ECDSA P-256 signer is issued'

if bash $C/renew-crl.sh "$T/root" "$T/signing.cert.pem" >/dev/null 2>&1; then pass 'the CRL is renewed with a revocation'; else fail 'renew-crl.sh'; fi
refused_for 'the signer is revoked' 'a revoked signer fails verification' -- \
	bash $C/verify.sh "$T/root/keyring.pem" "$T/signing.cert.pem"

# Off rehearsal, a machine with a live interface is refused (when it has one).
online_iface=0
for iface in /sys/class/net/*; do
	[ "${iface##*/}" = lo ] || [ ! -e "$iface/operstate" ] || grep -qx down "$iface/operstate" || online_iface=1
done
if [ "$online_iface" = 1 ]; then
	NEXIQ_CEREMONY_REHEARSAL=0 bash $C/root.sh "$T/online" >/dev/null 2>&1 && fail 'a root made on a networked machine' \
		|| pass 'the root is refused on a networked machine'
fi
[ -e "$T/online" ] && fail 'the refused run left files' || pass 'nothing written when refused'
# With every interface down (docker run --network none), the guard lets the
# ceremony run, even beside the bonding driver's bonding_masters file.
if [ "$online_iface" = 0 ] && [ -d /sys/class/net ]; then
	NEXIQ_CEREMONY_REHEARSAL=0 bash -c "source $C/common.sh && require_offline" >/dev/null 2>&1 \
		&& pass 'an offline machine passes the guard' || fail 'an offline machine was refused'
fi

if [ -f os/rauc/release/keyring.pem ]; then
	if bash $C/verify.sh os/rauc/release/keyring.pem os/rauc/release/signing.cert.pem >/dev/null 2>&1; then
		pass 'the committed release keyring verifies, with six months to go'
	else fail 'the committed release keyring: run verify.sh'; fi
fi
finish
