# Bluetooth grant keys

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Screens let a phone in over Bluetooth without the code on the TV when it presents a grant signed by
the cloud (ADR 0018). The OS image carries the public keys it trusts, in
`/etc/nexiq/setup-grant-keys`, one `<kid> <base64 Ed25519 public key>` per line.

- **Development images** trust `dev-grant-keys`: the development cloud's fixed key.
- **Release images** trust `release-grant-keys`, or the file `NEXIQ_RELEASE_BLE_GRANT_KEYS` names:
  the staging and production keys. Add a line when a key is rotated in, and remove the old line
  once no cloud signs with it. OS 1 requires a valid, nonempty keyring at build time so an owner
  can approve management on a fresh image. Legacy images can use the TV comparison code when
  a keyring is absent.

A cloud's public key is logged at startup with the development key, or computed from
`NEXIQ_BLE_GRANT_KEY` (`blegrant.Signer.PublicKey`).
