# P14 — Change a screen's Wi-Fi from the app, and the remote over Bluetooth

## Context

P13 gave every claimed screen an **owner service** over Bluetooth LE (`protocol/ble-setup.md`,
ADR 0018). It advertises a private beacon only an org member's phone can resolve, and once the
cloud signs an owner grant, it accepts two operations: `wifi {ssid, psk}` and `identify`. The
daemon implements both (`daemon/internal/blesetup/service.go:556-572`, `agent/ble.go:167-184`).
The cloud already serves `POST /v1/devices/{id}/owner-grants` and `GET /v1/org/ble`.

**The app uses none of this.** `use-ble-setup.ts:201-204` turns away owner connections, and
`getOrgBle()` and `resolveOwner()` are never called. So today:

- **Wi-Fi.** After setup, the only way to change a screen's network is at the TV: "Network setup"
  re-raises the access point (`POST /v1/player/network-setup`), and then the SoftAP flow runs again.
  The app has no Wi-Fi control. The screen page only shows the SSID and signal from telemetry
  (`deviceHealth()`).
- **Remote.** The remote on the screen page posts `POST /v1/devices/{id}/commands`
  (`commandDevice`, `api/index.ts:544`). The cloud relays the command over the device link. It
  doesn't work when the screen is offline (the command is queued), and every key press makes a
  round trip through the cloud.

**Goal:**

1. From a screen's page, **Change Wi-Fi**: pick a network the *screen* can see, type the password,
   and the screen moves to it. If the new network doesn't work, the screen goes back to the old one.
   This works whether the screen is online or not, as long as the phone is close enough for
   Bluetooth. When the phone isn't close, it still works through the cloud while the screen is
   online.
2. **Remote over Bluetooth first, cloud as the fallback.** While the remote sheet is open, the phone
   uses the screen's owner service if the screen is nearby, so key presses are instant and work
   offline. Otherwise it uses today's cloud commands. Switching between the two is invisible, apart
   from a small "Nearby" or "Via internet" label.

## What exists vs. what's missing

| Piece | Today | Missing |
|---|---|---|
| Owner beacon and grant | Protocol, daemon and cloud done | App: `createOwnerGrant` wrapper, owner scan, `resolveOwner` wiring |
| `wifi` op | Daemon: blocks until `nmcli up` ends. **Deletes the old profile first, so a failure leaves no saved Wi-Fi** | Rollback to the old network, async progress, and a check that the cloud is reachable before committing |
| Op timeout | 30 s op context against a 60 s nmcli `ConnectTimeout` | An async op makes this go away |
| Remote ops over BLE | Only `identify` | `key`, `display_power`, `refresh`, `reboot` |
| Wi-Fi through the cloud | Nothing | A `wifi` device command, with the password sealed to the screen |
| Native radio | Scans already report `service: "owner"` and its service data, on both platforms | Nothing |
| Fake screen (jest) | Setup service only | An owner mode |

## Design

### 1. Protocol (additive, `protocol/ble-setup.md`)

- **`wifi` becomes asynchronous.** It replies `{accepted: true}` straight away. Progress then comes
  as `status` events, with a new `wifi` field so they don't mix with provisioning:
  `{event:"status", body:{wifi:"joining"|"checking"|"joined"|"failed", error?, ssid}}`.
  - The screen and the phone share one radio on a Pi 3 / Zero 2 W, so the BLE link may drop while
    Wi-Fi joins. If it does, the phone confirms the result through the cloud (below).
  - A screen that predates this replies synchronously. The phone treats a reply with no `accepted`
    field as the old behaviour.
- **New owner ops, all mapped one-to-one to devicewire commands:**
  `command {name, args}`, where `name` is one of `key`, `display_power`, `refresh`, `reboot` or
  `identify`, and `args` are exactly the devicewire `Command.args`. One generic op instead of four
  means the daemon runs it through the **same** `a.run` path as cloud commands, with the same
  validation (`cloud.go:223-336`). Adding a command later needs no protocol change.
  - The allowlist stays **explicit** on the BLE side: `clear_cache`, `factory_reset` and anything
    not listed answer `forbidden`, not `unknown_op`.
  - An older screen answers `unknown_op`, and that is the phone's signal to fall back to the cloud.
- **Capabilities.** Add `ops: [...]` to the Info JSON (additive), so the phone knows what the
  screen supports before it sends anything.
- Vectors: no crypto changes. Add request and reply fixtures for the new ops under
  `protocol/ble-setup/` (Go, TS).

### 2. Daemon

- **Safe Wi-Fi switch** (`hal/netmgr`). Replace "delete, then add" with a staged change:
  1. Add the new network as `nexiq-wifi-next` (autoconnect off) and bring it up.
  2. **Check:** the cloud link reconnects within 45 s (`link` reports connected). A network with
     no internet or a captive portal counts as a failure.
  3. **Commit:** delete the old `StationConnection`, rename `next` to it and turn autoconnect on.
  4. **Roll back** on any failure: delete `next` and bring the old profile up again. The status
     event reports `failed` with `join_failed`, `no_internet` or `timeout`. If the old network can't
     be reached either, fall back to the setup access point, as provisioning does today.
  - The switch runs in the agent's own goroutine, not in the 30 s op context, with one switch at a
    time (a second answers `busy`). It is also available to the cloud path (below).
- **`command` op** in `blesetup/service.go`. The `Owner` interface gets
  `Command(ctx, name string, args json.RawMessage) (json.RawMessage, error)`, and `ownerBackend`
  calls `a.run`. `reboot` replies before it acts, as on the cloud path.
- **Local record.** BLE commands are logged locally, and reported to the cloud as `command_result`
  events with `source: "ble"`, so the cloud's command history and audit trail stay complete.
  `devicewire` change: an optional `source` field, additive.
- Tests: the agent `ble_test.go` (`wifi` rollback with a fake NetMgr, `command` allowlist, grant
  required) and netmgr tests against a fake nmcli.

### 3. Cloud

- **`wifi` device command** (the fallback for Wi-Fi when the phone isn't close):
  - Add `wifi` to the devicewire command enum and schema, with a fixture. The screen advertises the
    `wifi` capability in hello.
  - **The password never reaches the cloud in clear.** The phone seals `{ssid, psk, hidden}` to the
    screen's **sealing key**, a new P-256 key the daemon sends in hello (additive), separate from
    the identity key so the ECDSA key isn't reused for ECDH. The format is ECIES: P-256 ECDH, HKDF
    and AES-256-GCM, with test vectors in `protocol/`.
  - The cloud stores and relays only `{sealed}`, and the API returns the screen's sealing key on
    `GET /v1/devices/{id}`.
  - The screen runs the same staged switch, and the rollback matters most here: the cloud link *is*
    the network being changed.
- **Roles.** The owner grant (publisher and above) and `command-device` must require the same role.
  Check this and align them. Changing Wi-Fi needs **admin**, which is enforced in the grant (a `scp`
  claim, additive in the payload) and on the `wifi` command.
- Regenerate the OpenAPI spec and the mobile client.

### 4. Mobile

- **`src/lib/ble/owner.ts`: `findOwnedScreen(deviceId, {timeout})`.**
  - Calls `getOrgBle()` (cached per session, cleared when the user signs out), scans for
    `service === "owner"` and runs `resolveOwner(beaconKey, token, [deviceId])`.
  - Then: connect, `readInfo`, `createOwnerGrant(id, setup_nonce)`, `Session.start`, and op
    `grant`. It returns an authorized `Session`.
  - It needs the phone to have internet for the grant. Without it, Bluetooth isn't available, and
    the cloud isn't either.
- **`useScreenLink(deviceId)`: one hook for the transport.**
  - `send(command)` sends over BLE when a session is up and the op is supported, and through
    `commandDevice` otherwise. On BLE `unknown_op`, `forbidden` or a disconnect, it retries that one
    command over the cloud and stays on the cloud until the next reconnect.
  - Commands are queued, so key presses arrive in order.
  - `via: "nearby" | "internet" | "connecting"` drives the label.
  - Lifecycle: the session starts when the remote sheet opens and the cloud carries keys meanwhile,
    so the first press never waits. It ends when the sheet closes or after 60 s idle, because the
    screen serves **one phone at a time**.
- **Remote sheet**, Android Compose `RemoteSheet` and iOS: shows the `via` label. Nothing else about
  the pad changes. *Separately (optional):* the iOS remote is the plain RN `remote-sheet.tsx`,
  against the AGENTS.md rule. Move it to `src/components/ios/` while we're in there.
- **Change Wi-Fi sheet** (`sheet` slot, from a new "Wi-Fi" row on the screen page: an M3 row on
  Android, a toolbar menu item on iOS):
  1. *Finding the screen…* (BLE, about 5 s). If the screen is found, the network list comes from
     the **screen's** scan (op `networks`). If not and the screen is online, typing the network
     name or choosing a recent network goes through the cloud. If not and the screen is offline,
     the sheet says "Bring your phone near the screen", with "Change Wi-Fi at the TV" as the last
     resort.
  2. Choose a network and enter its password: reuse `WifiStep` by extracting it from
     `add-screen-view.android.tsx` and `ios/add-screen-view.tsx` into shared step components fed by
     a `SetupFlow`-style adapter.
  3. *Switching…*: follow `status` events over BLE. When BLE drops or the change went through the
     cloud, poll `getDevice` until the device is online with the new SSID (90 s), or reported
     `failed`.
  4. Done: "Connected to <ssid>", or "Couldn't join <ssid>: the screen is back on <old ssid>".
- **Permissions.** Ask for Bluetooth only on an explicit action (Change Wi-Fi, or opening the
  remote the first time, with a one-line reason). If the person says no, use the cloud quietly and
  don't ask again in that session.
- Fake screen: an owner mode (`services:["owner"]`, grant only, `wifi` with async status, the
  `command` op, `unknown_op` for "old screen" tests).

### 5. Docs and security

- Update ADR 0018 (an amendment section) and threat model §4: the owner service now offers
  device commands as well as Wi-Fi, and Wi-Fi changes need the admin scope.
  - New asset: the screen's sealing key.
  - New flow: Wi-Fi passwords relayed by the cloud as sealed blobs only.
  - Risk: a nearby org member with publisher role can reboot or blank a screen. The same holds
    over the cloud today, so this adds no new privilege.
- `protocol/ble-setup.md` (ops table, events, `ops` in info) and `protocol/README.md` (the sealing
  format).
- `apps/mobile/AGENTS.md`: a BLE section (owner sessions are exclusive, so release them; never
  block a key press on BLE).

## Tasks (one commit each; CI green throughout)

Built first in a copy of the repository without git (a 2 October snapshot), then carried onto `main`
(after PR #12) on the branch `feat/p14-wifi-ble-remote`.

- **Deviation:** the Android Wi-Fi step moved to `wifi-step.android.tsx` in its newer form, from the
  mobile polish (connected rows, and "Pair with code" as an option row), so setup and Change Wi-Fi
  share it.
- On the screen's page, Wi-Fi joins the uptime-and-remote card as its last part.
- Not committed yet.

- [x] 0. Plan, ADR 0018 amendment, protocol doc.
  - Status: done. `protocol/ble-setup.md` has a new "Owner operations (P14)" section, `ops` in Info,
    and `scp` on grants. `protocol/wifi-seal.md` is new, with vectors that `check.mjs` re-checks
    with Node's crypto (in CI).
  - **Deviation:** progress comes as `wifi` events, not a `wifi` field on `status`, plus a
    `wifi_status` operation for a phone that reconnects.
  - **Deviation:** Bluetooth commands are recorded as `ble_command` events (except `key` and
    `identify`), not as `command_result` with a `source`, which would need the cloud to accept
    results without a `command_id`.
- [x] 1. Daemon `hal/netmgr`: staged join.
  - Status: done. `StageJoin`, `CommitJoin` and `RollbackJoin` are on `hal.Net` (and the fake), and
    the saved profile is never deleted before the new one is kept.
- [x] 2. Daemon agent: the Wi-Fi switch and the owner operations.
  - Status: done. `agent/wifi.go` handles the switch:
    - It counts a fresh welcomed session after the switch as the cloud check, since the old socket
      can linger.
    - It rolls back, and raises the setup network when the old network is gone too.
    - The outcome shows in `status.net.wifi_change` for 10 minutes.
  - The owner service has async `wifi`, `wifi_status` and `command` (allowlist in
    `blesetup.RemoteCommands`), with scope checks.
  - Tests: agent tests for kept, wrong password, no internet, old network gone, and the cloud
    command; blesetup tests for events and scopes. `GOOS=linux golangci-lint` is clean.
- [x] 3. devicewire and daemon: the `wifi` command, the sealing key, and status telemetry.
  - Status: done. `Hello.sealing_key` and the `wifi` capability, `NetStatus.wifi_change`, and the
    `wifi` command name, each with schemas and fixtures. `daemon/internal/wifiseal` does the
    opening. Re-vendored.
  - **Deviation:** no `source` field on `command_result` (see 0).
- [x] 4. Cloud: the Wi-Fi endpoint, scopes and the sealing key.
  - Status: written; DB tests not run.
    - Migration `00029_device_wifi.sql`.
    - `devices.sealing_key`, kept from hello only if it's P-256.
    - `POST /v1/devices/{id}/wifi`, admin-only; its args are hidden in API answers and cleared
      once final.
    - Owner grant `scopes` (default `remote`; `wifi` admin-only), with the authz golden updated.
    - The OpenAPI spec and both apps' clients regenerated.
  - **Not run here:** the database-backed tests (`device_wifi_test.go`, the store, the migration).
    There's no Postgres on this machine, so they need CI, or `NEXIQ_TEST_DATABASE_URL`.
  - Roles were already aligned: grants and `command-device` are both publisher and up.
- [x] 5. Mobile lib: `createOwnerGrant`, `owner.ts`, `seal.ts`, the fake screen's owner mode,
  `useScreenLink`, `useWifiChange`.
  - Status: done. Jest has 21 suites and 114 tests; `seal.ts` reproduces the vectors.
  - Added after review: a press over Bluetooth waits 3 s, not the session's 35 s, before the cloud
    carries it, and a timed-out link is let go.
- [x] 6. Mobile UI: the remote's label on Android, iOS and web; the iOS remote moved to SwiftUI
  (`ios/remote-sheet.tsx`).
  - Status: written, typechecked. Not run on a device.
- [x] 7. Mobile UI: Change Wi-Fi.
  - Status: written, typechecked. Not run on a device.
    - `WifiStep` is shared by setup and Change Wi-Fi.
    - The route `device-wifi/[id]` has Android and iOS views.
    - The Wi-Fi entry on the screen page is shown to owners and admins.
- [ ] 8. Device bench run on a Pi 3, plus remaining docs.
  - Status: docs done (ADR 0018 amendment, threat model §4 and §4a, contracts table, mobile
    AGENTS.md).
  - **Open:** the bench run itself:
    - the remote over BLE with the screen online and offline;
    - a good network, a bad password, and no internet (rollback);
    - the cloud path;
    - a P13 daemon;
    - two phones.
  - **Open:** the iOS remote may stay on the cloud until something has started the Bluetooth
    manager (`radioReady()` needs `poweredOn`). Check it on a phone.

## Verification

- Bad password over BLE: the screen stays on, or returns to, the old network within about 60 s,
  and the app says so. It never ends up with no saved Wi-Fi.
- A screen that is offline in the cloud but next to the phone: the remote works, and Wi-Fi can be
  changed.
- A screen far away and online: keys and Wi-Fi go through the cloud, and the cloud database holds
  no Wi-Fi password in clear (check the `device_commands` row).
- A screen on the P13 daemon: the remote falls back to the cloud with no visible error.
- Two phones: the second gets the cloud path while the first holds the session.

## Decisions (confirmed 2026-10-05)

1. Wi-Fi through the cloud: built, with the sealing key.
2. Changing Wi-Fi: admins (and owners) only.
3. A network that joins but can't reach the cloud: rolled back.
4. Reboot over Bluetooth: allowed, like the cloud remote.
