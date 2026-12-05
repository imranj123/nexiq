# Release update keys

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Release images trust **only** the production update root
([ADR 0009](../../../docs/adr/0009-ota-signing-pki.md)). Its files belong
here, and nothing secret ever does:

| File | What it is | Committed? |
|---|---|---|
| `keyring.pem` | The production root CA certificate, followed by its current CRL. Every release image carries it as `/etc/rauc/keyring.pem`. | Yes, after the root ceremony |
| `signing.cert.pem` | The certificate of the bundle signer, whose private key lives in the KMS/HSM. `mkbundle.sh` passes it to RAUC. | Yes |
| any private key | — | **Never.** The root's key stays offline, and the signer's never leaves the KMS/HSM |

Until `keyring.pem` exists, release builds stop with an error pointing here.
That is deliberate: a release image never falls back to the development root,
and no unit ships before this is done.

## Root ceremony (once, offline)

On an air-gapped machine, with two people present:

1. Generate the root key: ECDSA P-256. Keep it only on encrypted offline media,
   with two copies in separate places.
2. Self-sign the root certificate:
   - valid for 20 years;
   - `basicConstraints=critical,CA:true`;
   - `keyUsage=critical,keyCertSign,cRLSign`;
   - notBefore backdated to 2020-01-01. A Pi has no RTC, and until NTP syncs
     its clock only sits at the image's build time.
3. Create the signing key in the cloud KMS/HSM: ECDSA P-256, non-exportable,
   usable only by the runner's workload identity, and for signing only.
4. Take a CSR for that key through its PKCS#11 module, and issue the signing
   certificate from the root:
   - valid for 2 years;
   - `basicConstraints=critical,CA:false`;
   - `keyUsage=critical,digitalSignature`;
   - `extendedKeyUsage=critical,codeSigning`, which units require through
     `check-purpose=codesign`;
   - notBefore backdated as for the root.
5. Issue the root's first CRL (empty):
   - `-crl_lastupdate` backdated as above;
   - `-crl_nextupdate` at least 2 years out.

   Units check the CRL (`check-crl=true`), and an expired one blocks every
   update, so renew it well before it expires.
6. Commit `keyring.pem` (the root certificate followed by the CRL) and
   `signing.cert.pem`, and record the ceremony in the security log.

The scripts in `ceremony/` carry out these steps (`root.sh`, `issue-signer.sh`, `renew-crl.sh`,
`verify.sh`), and [the ceremony runbook](../../../docs/runbooks/key-ceremony.md) says who does what on
the day. `os/tests/key-ceremony.sh` rehearses them with throwaway keys, and verifies the committed
keyring once it exists. `os/rauc/dev-keys/gen.sh` does the same for the development root.

## Rotation and revocation

- **Signer rotation** is routine:
  1. Create a new KMS key and certificate.
  2. Ship bundles signed with it.
  3. Revoke the old certificate in the next CRL.
- **A compromised signer:**
  1. Revoke it in a new CRL.
  2. Ship that keyring in an update signed by the replacement signer.
- **The root** changes only through a bundle signed under the old root that
  installs the new keyring.
