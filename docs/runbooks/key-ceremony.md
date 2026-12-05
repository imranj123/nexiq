# Key ceremony

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

The once-only making of the keys every NEXIQ screen will trust for its whole life. Release builds
stop until it is done (`os/rauc/release/README.md`), deliberately. Do it once, carefully, with a
witness, and keep the record.

| Key | What it signs | Where it lives | Made by |
|---|---|---|---|
| **Update root** (ECDSA P-256, 20 years) | The bundle signer's certificate, and CRLs | Offline only, encrypted, on two media in two places | `os/rauc/release/ceremony/root.sh` |
| **Bundle signer** (ECDSA P-256, 2 years) | Every release bundle | The KMS/HSM, non-exportable; used through PKCS#11 by the release runner | The KMS; its certificate by `issue-signer.sh` |
| **FIT key** (RSA 2048) | The CM5 slot: kernel, initramfs, device tree (ADR 0019) | Offline with the root, until the HSM can sign FITs | `openssl`, below |
| **Customer boot key** (RSA 2048) | The Pi boot image, through the EEPROM; its hash goes into OTP | Offline with the root | `openssl`, below |

The last two only matter once verified boot is switched on (plan phase D). Make them at the same
ceremony to save holding another one. **No OTP is programmed today**: that happens on
sacrificial units first (ADR 0019, plan F2).

## Before the day

- **People.** A ceremony lead, who types, and a witness, who reads each step aloud, checks the
  output against this page and signs the record. Neither may hold both media afterwards.
- **The machine.** A laptop that has never been used for anything else, or any machine booted from
  a fresh Debian live USB. Remove or disable its Wi-Fi and Bluetooth, and never plug in a network
  cable. The scripts refuse to run while any interface is up.
- **Media.** Two new USB sticks, encrypted (LUKS), each with its own passphrase. A third stick,
  unencrypted, carries public files out. Also tamper-evident bags, and the paper record below.
- **The repository** at the commit being used, copied onto the third stick, and its commit hash
  written on the record.
- **Rehearse first:** `NEXIQ_CEREMONY_REHEARSAL=1 bash os/tests/key-ceremony.sh` runs the whole
  thing with throwaway keys marked REHEARSAL.
- **The signer's CSR.** On the release runner, create the KMS key (ECDSA P-256, non-exportable,
  sign only, usable only by the runner's identity). Make a CSR through its PKCS#11 module:

  ```sh
  openssl req -new -provider pkcs11 -key "$NEXIQ_PKCS11_URI" -subj "/CN=NEXIQ Bundle Signer" -out signer.csr
  ```

  Put `signer.csr` on the third stick. It is public.

## On the day

Write every fingerprint the scripts print into the record as you go. The transcript file gets
them too.

1. Boot the machine offline. Unlock the first encrypted stick at `/media/root-1`.
2. Make the root. Choose a long passphrase for the root key. It is split between the lead and the
   witness, half each, and written only in the sealed record:

   ```sh
   bash os/rauc/release/ceremony/root.sh /media/root-1/nexiq-root
   ```

3. Issue the signer's certificate from the KMS's CSR:

   ```sh
   bash os/rauc/release/ceremony/issue-signer.sh /media/root-1/nexiq-root /media/public/signer.csr \
     /media/public/signing.cert.pem
   ```

4. If verified boot keys are being made today, make them on the same stick:

   ```sh
   openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -aes-256-cbc -out /media/root-1/nexiq-root/fit.key
   openssl req -new -x509 -key /media/root-1/nexiq-root/fit.key -subj "/CN=NEXIQ FIT" -days 7305 \
     -out /media/public/fit.crt
   openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -aes-256-cbc -out /media/root-1/nexiq-root/boot.key
   openssl rsa -in /media/root-1/nexiq-root/boot.key -pubout -out /media/public/boot.pub.pem
   sha256sum /media/public/fit.crt /media/public/boot.pub.pem
   ```

5. Copy the public files out: `cp /media/root-1/nexiq-root/keyring.pem /media/public/`.
6. Copy the whole root directory to the second encrypted stick, and compare:
   `diff -r /media/root-1/nexiq-root /media/root-2/nexiq-root`.
7. Check what will ship:

   ```sh
   bash os/rauc/release/ceremony/verify.sh /media/public/keyring.pem /media/public/signing.cert.pem
   ```

8. Shut the machine down and wipe it (`blkdiscard`, or destroy the live USB). Seal each encrypted
   stick in its own tamper-evident bag. Write the bag numbers on the record, and both sign.

## After

- On a normal machine, commit `os/rauc/release/keyring.pem` and `signing.cert.pem` from the public
  stick, citing the record's root fingerprint in the commit message.
  `bash os/tests/key-ceremony.sh` verifies them from then on, and fails six months before the CRL
  or the signer lapses.
- Store the two bags in two places that can't both be lost at once, such as a safe and a bank
  box. Write down who can open each.
- Put the CRL's renewal in the calendar: 18 months from today. The signer's renewal is a ceremony
  of its own: steps 1, 3, 5, 7 and 8.
- Release builds now work. Build `device-v*` from a tag and check that the first bundle installs on
  a release image.

## The record

On paper, kept with the bags' locations:

- the date, the place, the lead, the witness, and the repository commit;
- the root certificate's SHA-256, the signer's serial and SHA-256, and `keyring.pem`'s SHA-256;
- the FIT and boot key hashes, if made;
- the bag numbers and where each went;
- both signatures.

## When something goes wrong

- **The signer is compromised.** Make a new KMS key and CSR, then hold the short ceremony: issue a
  new signer, and revoke the old one with
  `renew-crl.sh ROOT_DIR old-signing.cert.pem`. Ship the new keyring in an update signed by the
  new signer, and freeze OS updates fleet-wide while you do (the Rollouts page).
- **A root medium is lost.** The other one still works, and the key is encrypted. Copy it to a new
  stick at a short ceremony, and record the loss.
- **Both are lost.** No new signer can ever be issued. Before the current signer lapses, ship a
  bundle that installs a new root's keyring, signed by the current signer. Treat this as an
  incident.
- **An expired CRL** stops every update on every screen. `verify.sh` in the OS tests is there so
  this never happens; if it does, renew at once and ship the keyring through a USB recovery stick.
