# Factory artifact review and unit records

`plan.py` is a dry-run tool. It verifies RSA2048 customer signatures in Raspberry Pi `.sig` format,
checks the unit's P-256 public key/device id, and writes an immutable draft record. It performs no
flashing, cloud registration, secure-element provisioning or OTP writes. A cryptographic signature
on an opaque file does not prove its contents form a secure boot chain. Bench evidence is an
operator attestation bound to the serial and manifest, not an automated hardware measurement.

```sh
python3 os/factory/plan.py --manifest /path/to/release/manifest.json \
  --trusted-key /path/to/offline-reviewed/customer-public.pem \
  --unit /path/to/unit-public.json --out /path/to/records/UNIT001-draft.json
```

The unit file has exactly `serial`, `device_id` and `public_key` (base64 DER P-256 SPKI), combining
the factory serial with `NEXIQ_IDENTITY=secure-element nexiqd identity --json`. No private key,
OTP encryption secret, Wi-Fi password or token belongs in a record.

The manifest has exactly these fields; replace the illustrative hashes with actual SHA-256 values:

```json
{
  "schema": 1,
  "board": "cm5",
  "compatible": "nexiq-signage-cm5-verified-v1",
  "channel": "dev",
  "os_version": "1.2.3",
  "recovery_version": "2.0.1-rescue.1",
  "artifacts": {
    "os": {"image": "os/boot.img", "signature": "os/boot.sig", "sha256": "64 lowercase hex digits"},
    "rescue": {"image": "rescue/boot.img", "signature": "rescue/boot.sig", "sha256": "64 lowercase hex digits"}
  }
}
```

Artifacts must be files inside the manifest directory; escaping symlinks/paths are refused. The
trusted public key is supplied independently of the artifact manifest. OS and rescue versions are
explicit independent fields. This format is for signed boot images, not raw EEPROM flash images:
EEPROM signing also covers its boot configuration, and CM5 needs customer counter-signatures.
Those are separate acceptance gates. Ordinary OS rollout approval does not approve EEPROM rescue.
The current `nexiq-signage-cm5` development image is deliberately refused by this factory tool.

Optional `--evidence evidence.json` has `serial`, `manifest_sha256` and `checks`. Each check is an
object `{ "passed": true, "file": "bench/report.json", "sha256": "…" }`; evidence paths are relative
to its file and must remain inside that directory. Required checks are listed in `plan.py`'s `GATES`.
Missing or failed checks keep `otp_review_ready` false. An existing output record cannot be replaced.
Even with every check, `dry_run` stays true and `provisioned`/`shipped` stay false: this tool cannot
certify that later irreversible operations happened.

Use [the provisioning runbook](../../docs/runbooks/cm5-provisioning.md) for the actual sequence.
Official Secure Boot Provisioner performs OTP operations only after a separate review of the unit,
customer key hash, signed rescue, sacrificial-unit tests and recorded image evidence. Never publish
signed USB mass-storage restore artifacts; they grant raw storage access.

Verification: `python3 -m unittest discover -s os/factory -p '*_test.py'`. Tests generate temporary
keys and artifact fixtures; they are not factory or bench evidence.
