# 0018 — Setting screens up over Bluetooth LE, with the setup network as the fallback

Status: Accepted · Date: 2026-09-28

## Context

Since P5 a phone sets a screen up by joining the screen's own WPA2 network (`NEXIQ-XXXX`) and
opening a PIN session on its setup API (ADR 0012). This works, but:

- The phone loses the internet while it's on the screen's network. Joining is flaky on both
  platforms (a per-app join on iOS; a bound network on Android).
- The person reads an SSID, a password and a PIN off the TV.
- A screen that's already claimed can only change its Wi-Fi if someone asks for the setup network at
  the TV.

What we want instead is setup like pairing AirPods. The screen asks for a phone to come close; a
nearby, signed-in phone offers to set it up, even when the app isn't open; one tap does the rest.

## Decision

**Bluetooth LE is the default way to set a screen up; the setup network stays as the fallback.**
The fallback is "Set up another way" on the TV, and the only way on boards without a Bluetooth radio
(QEMU).

**Security is in the application, not in Bluetooth pairing** (`protocol/ble-setup.md`):

- An ECDH handshake between ephemeral P-256 keys, with the device's ephemeral key signed by its
  identity key (the key its id derives from).
- AES-256-GCM records with strict counters.
- A 4-digit code, derived from the transcript, which the TV shows. A commit-then-reveal step, as in
  BLE Secure Connections' numeric comparison, leaves an attacker in the middle one guess per attempt.

This avoids OS bonding dialogs that differ per platform and linger in Bluetooth settings. It keeps
one implementation per language, all tested against shared vectors.

**Two ways to authorize a phone:**

- **Pre-assigned screens** (in the organization's inventory, `store.AssignDevice`) set up with no
  code. The phone asks the cloud for a *setup grant*, which it issues only to the organization's
  admins. The grant is signed with Ed25519, names the device, and is bound to a nonce the screen
  publishes and rotates. The screen verifies it offline with the environment's public key in the OS
  image.
- **Any other screen:** the person confirms that the code on the phone matches the TV. Three failures
  lock the service for 5 minutes. Needing to see the TV is the same physical-presence proof the PIN
  gives today.

**The same operations as the setup API.** The BLE channel carries the setup API's operations (info,
networks, provision, status, OTA status) over the same `setup.Backend`. The two transports can't
drift, and the phone keeps its own internet for the whole setup: it mints the claim intent, asks for
a grant, and follows the claim while it talks to the screen.

**Claimed screens stop advertising setup.** They advertise an owner beacon: a token rotating every
15 minutes, an HMAC under an organization key that only the organization's devices and phones hold.
Nobody else can recognize or track a screen. Connecting needs an *owner grant* for a member of that
organization, and the owner service offers only Wi-Fi changes, identify and status.

**Nearby notifications:**

- iOS: AccessorySetupKit's system card on iOS 18+, and an in-app card over CoreBluetooth on
  16.4–17. Background scanning for the setup service raises a local notification.
- Android: the CompanionDeviceManager dialog. A PendingIntent scan survives the app being closed.

They're opt-in, shown only to members who can add screens, and throttled per screen. Apple's own
AirPods card isn't available to apps; this is the closest the platforms allow.

## Consequences

- The OS image gains BlueZ, the Broadcom Bluetooth firmware and a D-Bus policy for nexiqd. The P7
  decision to build RAUC without D-Bus stands: it's about RAUC, and the system bus already exists
  for NetworkManager.
- Grant signing keys join the secrets to rotate. Each OS image carries the public keys it trusts:
  development images the dev and staging keys, release images production's.
- Setup no longer needs the phone to join the screen's network, so `modules/nexiq-wifi` and the
  access point are only for the fallback. They stay tested.
- Sideloading an OS update stays on the setup network: BLE is too slow for bundles.
- On the Pi 3 and Zero 2 W, Wi-Fi and Bluetooth share one radio. A Pi 3 B+ has been set up this
  way: the phone stayed on the venue's Wi-Fi, sent the password over Bluetooth, and the screen
  joined and was claimed. `core_freq=250` keeps the mini-UART stable, and the advert is the
  service UUID plus the name (31 bytes).
