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

**Foreground discovery:** eligible signed-in owners/admins on Fleet or More may see the setup
sheet after three close advertisements spanning at least 600 ms. Existing Bluetooth consent is
required; automatic discovery never requests permission or interrupts an editor. A five-minute
per-device cooldown survives route changes. Advertisements are untrusted discovery hints: opening
the sheet grants no claim or provisioning authority, and the authenticated setup flow still applies.
Foreground scanning uses leases so navigation into setup cannot cancel its scan. Background opt-in
survives transient registration failure; delivery cooldown advances only after a notification is
actually posted. Physical proximity and background OS behavior require separate device acceptance.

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

## Amendment, 2026-10-05 (P14): the remote and Wi-Fi changes on claimed screens

The owner service offered only Wi-Fi changes, identify and status, and the app didn't use it. P14
makes it the phone's first path to a screen nearby, with the cloud as the fallback:

- **The remote.** A new `command` operation runs the remote's device commands (keys, display power,
  identify, refresh, reboot) through the same code as the cloud's `command` message. While the
  remote is open, the app looks for the screen in the background. Until it finds it, and whenever
  Bluetooth fails or the screen predates P14 (`unknown_op`), presses go through the cloud. Nothing
  ever waits on Bluetooth.
- **Grant scopes.** Owner grants carry `scp`: `remote` for publishers and up, `wifi` for admins only.
- **Changing Wi-Fi never strands a screen.** `wifi` is now asynchronous. The new network comes up in
  its own NetworkManager profile beside the saved one, and replaces it only once the cloud answers on
  it within 45 s. Otherwise the screen goes back, and raises the setup network if the old one is
  gone too. Progress comes as `wifi` events, and as `net.wifi_change` in telemetry.
- **Wi-Fi through the cloud, sealed.** When the phone isn't near the screen, it seals the
  credentials to a per-screen P-256 sealing key (`protocol/wifi-seal.md`), and the cloud relays a
  string it can't open. The key is separate from the identity key, so that key is never used for
  ECDH.

Consequences: there is one more key on each screen (`sealing.pem`), one more device command
(`wifi`), and a migration (`devices.sealing_key`). Screens from before P14 keep working: the phone
falls back to the cloud remote, and to "Change Wi-Fi at the TV".
