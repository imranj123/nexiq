# Screen setup

How a screen gets onto a venue's Wi-Fi and into an organization, and what to check when it doesn't.
The contracts are [`protocol/ble-setup.md`](../../protocol/ble-setup.md) (Bluetooth, the default),
[`protocol/local-openapi.yaml`](../../protocol/local-openapi.yaml) (the setup network, the fallback),
[ADR 0018](../adr/0018-ble-setup.md) and [ADR 0012](../adr/0012-device-protocol-v1.md).

## Over Bluetooth (the default)

1. **The screen advertises.** A never-set-up screen with a radio advertises the setup service
   (`NEXIQ-XXXX`), and the TV shows "Bring your phone close". It does not raise its setup network.
2. **The phone finds it.** The Add Screen sheet lists screens close by, nearest first. The system's
   card also shows it: AccessorySetupKit on iOS 18, the device dialog on Android. With **Screens
   nearby** on (More → Settings, owners and admins), the phone posts "A NEXIQ screen is nearby"
   even when the app is closed. This needs the screen within about a metre or two (-70 dBm), and
   fires at most once an hour per screen.
3. **Trust.** The phone checks the screen's identity and runs the handshake.
   - A screen shipped to the organization (Inventory) is trusted with a grant from the cloud: no code.
   - Any other screen shows a 4-digit code on the TV, and the person checks the phone shows the same.
4. **Wi-Fi.** The phone lists the networks the screen sees and sends the chosen one with a claim
   intent. The phone stays on its own network throughout, and a wrong password comes back to the
   network list on the same connection.
5. **Claimed.** The screen joins, the cloud claims it, and the phone follows the intent to `claimed`.
   The screen then stops advertising setup. It keeps only its organization's private beacon.

"Set Up Another Way" on the TV or in the app is the setup network below. So is a board without a
radio, or `NEXIQ_BLE=off`.

A Pi 3 B+ has been set up this way. On that board Wi-Fi and Bluetooth share the mini-UART, so the
image keeps `core_freq=250`, and the advert is only the service UUID and the name (legacy
advertising is 31 bytes). The phone stays on the venue's Wi-Fi the whole time.

## Over the setup network (the fallback)

1. **The screen opens its setup network.** This happens when someone picks **Set Up Another Way**
   (then "Set Up with Device") or **Set Up Wi-Fi Again** in the TV's settings. A never-provisioned
   screen *without* Bluetooth also opens it once it can't reach the cloud for 20 s.
   - The network is `NEXIQ-XXXX`, the last four characters of the device id.
   - It is WPA2, with the screen's own passphrase.
   - The TV shows the network name, the passphrase, a 6-digit PIN, and a QR code
     (`nexiq://setup?...`) that carries all three.
2. **The phone prepares and joins.**
   1. It mints a claim intent while it still has internet. The intent is valid for 30 minutes.
   2. It joins the network: by itself on Android and iOS, or in Settings.
   3. It opens a session at `192.168.4.1:8080` with the PIN.
3. **The phone provisions the screen.** It picks the venue's Wi-Fi and sends it with the intent.
   The screen drops its setup network, joins the venue's, and connects to the cloud with the
   intent, which claims it.
4. **The phone confirms.** Back on its own network, it follows the intent until it reads
   `claimed`.

A screen that is already online (Ethernet, or Wi-Fi from before) skips all this. It shows a pairing
code (`XXXX-XXXX`, renewed every 15 minutes) and a claim-link QR code, for the phone or the console.

## Troubleshooting

### Bluetooth

| Symptom | Cause | Fix |
|---|---|---|
| The phone lists no screens | Bluetooth is off or not allowed (the sheet says so), the phone is too far, or the screen isn't advertising | Allow Bluetooth for NEXIQ (Android: Nearby devices). Stand next to the TV. On the unit, `bluetoothctl show` must say `Powered: yes` |
| The screen says "In use" | Another phone is connected to it | Close the sheet on the other phone, or wait: an idle connection ends after 10 minutes |
| "The codes didn't match" | Pressed by mistake, or another screen's phone | Start again next to the right screen. Three misses lock Bluetooth setup for 5 minutes |
| A code was asked for, though the screen is in Inventory | The grant was refused: the screen isn't `shipped` to this organization, the person isn't an admin, or the server has no grant key (`NEXIQ_BLE_GRANT_KEY`) | Compare the code instead; check Inventory in the platform console |
| "The screen's identity doesn't check out" | Info's id doesn't match its key, or the signature failed | Treat as suspicious: note the id, and check `device-clone-suspected.md` |
| "The connection to the screen was lost" | Out of range, or the screen restarted | Bring the phone closer and start again |
| No "screen nearby" notification | The setting is off, notifications are off, the phone was force-quit (iOS stops background scans then), or the same screen already notified within the hour | Turn **Screens nearby** on in More, open the app once |

On the unit, `journalctl -u nexiqd -u bluetooth` shows the service starting, each phone, and why a
connection ended. `no Bluetooth here: setup uses the setup network` means the board has no usable
radio.

### The setup network

| Symptom | Cause | Fix |
|---|---|---|
| The phone can't reach the screen after joining | It joined another network, or the OS moved it back to one with internet | Join `NEXIQ-XXXX` again. On Android, allow "stay connected" when asked |
| "That PIN doesn't match" | The PIN changes each time the setup network comes up | Use the PIN on the TV now |
| "Too many wrong PINs" | 5 wrong PINs lock setup for 30 s, doubling up to 1 hour | Wait for the time shown, or restart setup from the TV |
| The screen comes back to its setup screen after choosing Wi-Fi | It couldn't join, or had no welcome from the cloud within 2 minutes (wrong password, captive portal, blocked port 443) | The setup network returns with the same PIN; the phone can pick again. The unit's journal shows `provisioning failed` with a code |
| "This screen belongs to another organization" (`wrong_org`) | It is inventory shipped to someone else | Check Inventory in the platform console |
| "This setup was already used" / "expired" | The claim intent was used, or took longer than 30 minutes | Claim with the code the screen shows |
| The screen is online but not claimed | The phone had no internet to mint an intent, or the claim was rejected | Claim with the code the screen shows |
| The screen shows no code | It can't reach the cloud, or it has asked for more than 20 codes this hour | Check its network (the TV shows the SSID); wait for the hour to pass |

On the unit, `journalctl -u nexiqd` logs `setup network up`, `setup API listening`,
`provisioning failed` and `claimed`, each with its reason.
