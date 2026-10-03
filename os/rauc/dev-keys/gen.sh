#!/usr/bin/env bash
# Generate the DEVELOPMENT update-signing PKI (docs/adr/0009-ota-signing-pki.md).
#
# Development images trust this root; release images never do (they carry
# os/rauc/release/keyring.pem, the offline production root). The private keys
# here are committed on purpose, so anyone can build and sign a development
# bundle; nothing signed with them installs on a release unit.
#
#   root-ca.cert.pem   development root CA (ECDSA P-256)
#   signing.cert.pem   bundle signer issued by the root (codeSigning, the role
#   signing.key.pem    the KMS-held intermediate plays for release bundles)
#   crl.pem            the root's revocation list (empty)
#   keyring.pem        what a development image trusts: root + CRL
#
# Dates are backdated to 2020-01-01. A Pi has no RTC: until NTP syncs, its
# clock sits at the build's epoch, and RAUC checks certificates and the CRL
# (check-crl=true) against it. A notBefore or CRL lastUpdate later than that
# would refuse every bundle on an offline unit.
#
# Re-running replaces everything, which invalidates bundles signed before;
# only do it when these expire (2045).
set -euo pipefail
cd "$(dirname "$0")"
command -v openssl >/dev/null || { echo "openssl not found" >&2; exit 1; }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
touch "$work/index.txt"
echo 1000 > "$work/serial"
echo 1000 > "$work/crlnumber"
cat > "$work/ca.cnf" <<CNF
[ca]
default_ca = dev
[dev]
dir = $work
database = \$dir/index.txt
serial = \$dir/serial
crlnumber = \$dir/crlnumber
new_certs_dir = \$dir
certificate = $PWD/root-ca.cert.pem
private_key = $PWD/root-ca.key.pem
default_md = sha256
policy = anything
unique_subject = no
copy_extensions = none
[anything]
commonName = supplied
organizationName = optional
[root]
basicConstraints = critical, CA:true
keyUsage = critical, keyCertSign, cRLSign
subjectKeyIdentifier = hash
[signer]
basicConstraints = critical, CA:false
keyUsage = critical, digitalSignature
extendedKeyUsage = critical, codeSigning
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid
[crl]
authorityKeyIdentifier = keyid
CNF

key() { openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -out "$1" 2>/dev/null; chmod 0600 "$1"; }

key root-ca.key.pem
openssl req -new -key root-ca.key.pem -subj "/O=NEXIQ/CN=NEXIQ Development Update Root" -out "$work/root.csr"
openssl ca -batch -config "$work/ca.cnf" -selfsign -keyfile root-ca.key.pem -in "$work/root.csr" \
  -extensions root -startdate 20200101000000Z -enddate 20450101000000Z -out root-ca.cert.pem 2>/dev/null

key signing.key.pem
openssl req -new -key signing.key.pem -subj "/O=NEXIQ/CN=NEXIQ Development Bundle Signer" -out "$work/signing.csr"
openssl ca -batch -config "$work/ca.cnf" -in "$work/signing.csr" \
  -extensions signer -startdate 20200101000000Z -enddate 20450101000000Z -out signing.cert.pem 2>/dev/null

openssl ca -batch -config "$work/ca.cnf" -gencrl -crlexts crl \
  -crl_lastupdate 20200101000000Z -crl_nextupdate 20450101000000Z -out crl.pem 2>/dev/null

# openssl ca writes the text dump above the PEM; keep the PEM only.
for f in root-ca.cert.pem signing.cert.pem; do
  sed -n '/-----BEGIN CERTIFICATE-----/,/-----END CERTIFICATE-----/p' "$f" > "$work/x" && mv "$work/x" "$f"
done
cat root-ca.cert.pem crl.pem > keyring.pem
openssl verify -CAfile root-ca.cert.pem -purpose any signing.cert.pem
echo "wrote the development PKI in $PWD"
