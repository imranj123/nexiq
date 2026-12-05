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
NEXIQ_ALLOW_REHEARSAL=0 bash $C/verify.sh "$T/root/keyring.pem" "$T/signing.cert.pem" >/dev/null 2>&1 \
	&& fail 'a rehearsal root passed for release' || pass 'a rehearsal root never passes for release'
bash $C/verify.sh "$T/root/keyring.pem" "$T/signing.cert.pem" 800 >/dev/null 2>&1 \
	&& fail 'a CRL lapsing within the margin passed' || pass 'a CRL lapsing soon fails verification'

openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$T/rsa.key" 2>/dev/null
openssl req -new -key "$T/rsa.key" -subj "/CN=rsa" -out "$T/rsa.csr" 2>/dev/null
bash $C/issue-signer.sh "$T/root" "$T/rsa.csr" "$T/rsa.cert.pem" >/dev/null 2>&1 && fail 'an RSA signer was issued' || pass 'only an ECDSA P-256 signer is issued'

if bash $C/renew-crl.sh "$T/root" "$T/signing.cert.pem" >/dev/null 2>&1; then pass 'the CRL is renewed with a revocation'; else fail 'renew-crl.sh'; fi
bash $C/verify.sh "$T/root/keyring.pem" "$T/signing.cert.pem" >/dev/null 2>&1 && fail 'a revoked signer verified' || pass 'a revoked signer fails verification'

# Off rehearsal, a machine with a live interface is refused (when it has one).
if ls /sys/class/net 2>/dev/null | grep -qv '^lo$' && grep -qv down /sys/class/net/*/operstate 2>/dev/null; then
	NEXIQ_CEREMONY_REHEARSAL=0 bash $C/root.sh "$T/online" >/dev/null 2>&1 && fail 'a root made on a networked machine' \
		|| pass 'the root is refused on a networked machine'
fi
[ -e "$T/online" ] && fail 'the refused run left files' || pass 'nothing written when refused'

if [ -f os/rauc/release/keyring.pem ]; then
	if bash $C/verify.sh os/rauc/release/keyring.pem os/rauc/release/signing.cert.pem >/dev/null 2>&1; then
		pass 'the committed release keyring verifies, with six months to go'
	else fail 'the committed release keyring: run verify.sh'; fi
fi
finish
