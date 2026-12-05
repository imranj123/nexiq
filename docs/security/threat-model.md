# Threat model

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

What NEXIQ protects, where trust changes hands, what can go wrong at each boundary (STRIDE), what
answers it, and what risk is left. Review it whenever a phase adds a boundary or an asset. Last
reviewed 2026-09-30 (live remote, cloud rescue, DATA consent, CM5 signing/encryption and offline verified payloads).

## Assets

| Asset | Why it matters |
|---|---|
| **What screens show** | A hijacked screen shows anything to the public, under the customer's brand. This is the worst outcome: it's visible, it hurts the customer, and it's newsworthy |
| Organization data | Media, playlists, schedules, members; confidential to the organization |
| Accounts | Sign-in, second factors, sessions; staff accounts reach every organization |
| Device identity | Each screen's P-256 key; with it, a clone can take the screen's place |
| Bluetooth keys | The grant signing key (Ed25519, in the secret manager) lets a phone into a screen without the code; each organization's beacon key recognizes its screens (sealed with the data key) |
| Venue Wi-Fi passwords | Sent to a screen during setup; a leak opens the venue's network |
| Signing keys | Image signing (cosign keyless), the OTA root and intermediate (ADR 0009), the store signing keys (in EAS) |
| Rollback floor | The secure element's monotonic counter 1 (ADR 0027): an attacker who could lower it could boot an old, vulnerable release. Only root raises it, after a confirmed boot |
| CM5 boot and storage secrets | Future customer boot/FIT signing keys authenticate executable images; the board-unique OTP secret unlocks encrypted DATA. These differ from the OTA PKI and public serial number |
| Billing | Customers and subscriptions at the provider (payments.lk, or Stripe); a screen lent without a card, or a wrong charge, costs us or the customer |
| Availability | Screens keep playing offline; the consoles, the API and the gateway need to be up |
| Personal data | Members' names, emails, IPs in the audit log (GDPR) |

## Trust boundaries

```
 browser ─┐                          ┌─ Postgres (RLS)
 phone ───┼─ CDN/WAF ─ Gateway ─ api ┼─ bucket ─ CDN (content domain) ─ screens, browsers
          │                    gw ───┼─ Stripe, Turnstile, SMTP
 screen ──┘ (wss, device key)        └─ River jobs (worker, media worker)
 phone ─── screen's setup Wi-Fi (PIN) ─ nexiqd ─ root units (flag files) ─ RAUC
 phone ─── Bluetooth LE (signed handshake, code or grant) ─ nexiqd ─ BlueZ (D-Bus)
 CI ─ GHCR (signed images) ─ deploy (OIDC) ─ cluster        CI ─ EAS ─ stores
 staff ─ admin. console ─ support sessions ─ an organization
 screen (nexiq-content) ─ HTTPS ─ Open-Meteo (weather widgets only)
 developer ─ LAN, token ─ nexiq-shell's preview (development images only)
```

## Threats and controls

### 1. Browser / phone ↔ API

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| S | Password guessing, credential stuffing | argon2id (64 MiB); 12-character minimum; sign-in throttling per address, and per account and address; Turnstile on signup; second factor (TOTP) required of owners, staff, and wherever an organization asks | Phishing of a user without a second factor |
| S | Stolen session | Only a SHA-256 of the token is stored. Cookies are `Secure; HttpOnly; SameSite=Lax`, scoped to the organization's host. Sessions are revoked on password change, and can be listed and revoked. Idle and absolute expiry | An XSS in the console could still act within its session (see the CSP) |
| T | Cross-site requests | The unsafe-method CSRF check (`X-Requested-With`, `authn.CheckCSRF`) and SameSite cookies. The consoles and the API share an origin, so no cross-origin access is granted at all | — |
| T/E | One tenant reaching another | Row-level security on every org-owned table. The tenant pool sees one organization per transaction (ADR 0011). The login may not bypass RLS (the cloud refuses to start). The authz policy is golden-tested per operation | A bug in a platform-scoped query (the platform pool sees all rows) |
| E | Role escalation inside an organization | Every operation's minimum role is in `authz.Policy` (golden file). A member can't remove the last owner (`last_owner`), approve their own content (`self_approval`) or change their own role | — |
| I | Enumerating accounts | Sign-in failures and password resets look the same whether or not the address exists | Timing differences, which are small (hashing runs either way) |
| D | Resource exhaustion | Argon2 concurrency is bounded (`auth.limit`). Bodies are capped, and each request has a deadline. The HPA; WAF rate limits (runbook) | Distributed floods beyond the WAF |
| R | "I didn't do that" | An append-only audit log, with request ids; staff actions are marked, support sessions too | Erasure removes a deleted account's email, IP and user agent (P11) |

### 2. Screen ↔ device gateway

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| S | Impersonating a screen | Per-device P-256 key, generated on the device; a signed challenge in the handshake, bound to the host. Enrollment is TOFU or an allow-list (production: an allow-list from the factory, `device-enrollment.md`) | Key theft from an unencrypted SD card; clone detection flags two units using one key (`device-clone-suspected.md`) |
| S | Claiming someone else's screen | Short-lived pairing codes, issued by the cloud and shown only on the TV; phone claim intents are single-use; attempts are rate-limited | Someone standing at the TV |
| T | Tampering with content in transit | TLS. Assets are addressed by sha256 and checked before use. Manifests come from an authenticated fetch | — |
| T/E | Malicious update | RAUC verity bundles signed under the OTA PKI with anti-rollback. Only offered bundles can be fetched, with the device's token; staged rollouts halt themselves (ADR 0015) | A compromised release key: an offline root, and the intermediate in an HSM/KMS (ADR 0009) |
| D | Reconnect storms | Jittered backoff; `goaway` with spread delays; load tested (`deploy/load`) | — |
| I | A screen reading another's data | Device access tokens name one device. Asset and bundle URLs are presigned per request, and valid for minutes to an hour | A presigned URL copied within its lifetime |

### 3. Phone ↔ screen setup network

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| S | A neighbour on the setup Wi-Fi | WPA2 with a per-screen passphrase shown on the TV; the setup API needs a session opened with the TV's PIN, and locks after wrong PINs; the network runs only during setup or when asked for at the TV | Plain HTTP inside that WPA2 network (by design; only `192.168.4.1` is allowed, ADR 0016) |
| T | A sideloaded bundle | RAUC verifies the signature; the phone is only a courier | — |
| S | The phone joins the wrong screen | The app checks the setup API's device id before sending an update | — |

### 4. Phone ↔ screen over Bluetooth

The protocol is `protocol/ble-setup.md`, and the design is ADR 0018. OS pairing is not used: the
application-layer channel carries the trust.

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| S | A fake screen collects the venue's Wi-Fi password | The phone checks that Info's device id derives from its key. The screen signs its ephemeral key with that identity key. Nothing is sent before the person matches the code on the TV, or the cloud grants the phone for that very id | A fake screen with a copied identity key (see device identity, section 2) |
| S/T | A relay or man in the middle | Commit-then-reveal: the screen commits to its nonce before it sees the phone's. So an attacker trying to make the two codes match gets one guess in 10,000 per attempt. Three failed or rejected attempts lock the setup service for 5 minutes | Someone who can also see the TV |
| S | A stranger sets up someone else's new screen | The code is shown only on the TV. Grants are issued only for a screen in the caller's inventory (shipped to that organization), to an admin, and are bound to the screen's current setup nonce, so each works once. They expire in 10 minutes. The claim intent names the caller's organization | Someone at the TV with an account of their own can claim an unassigned screen, as with pairing codes today |
| T | Replayed or reordered records | AES-256-GCM with a counter per direction. Any record out of order, or that doesn't open, drops the connection. Grants rotate the setup nonce | — |
| I | Wi-Fi passwords read over the air | Only ever inside the sealed channel; never logged, on either side | — |
| I | Tracking a claimed screen | A claimed screen stops advertising setup. The owner beacon is an HMAC token under the organization's key, rotating every 15 minutes, with no name. Only that organization's phones can tell what it is | Radio fingerprinting of the board itself |
| E | A member reaching a screen's owner service | An owner grant from the cloud, for that organization, bound to the nonce. Organizations can turn the service off. Grants carry scopes (P14): `remote` (publisher and up) runs only the remote's commands (keys, display power, identify, refresh, reboot), the same ones the cloud's `command-device` lets a publisher send; `wifi` is for admins only. `clear_cache`, `factory_reset` and anything else are refused over Bluetooth | A publisher nearby can reboot or blank a screen, as they can through the cloud. Grants from a cloud before P14 carry no scopes and allow everything the screen offers |
| D | A Wi-Fi change strands a screen | The new network comes up beside the saved one, and is kept only once the cloud answers on it (45 s); otherwise the screen goes back, and raises the setup network if the old network is gone too | A network that reaches the cloud but breaks the content (a filtering proxy) |
| D | Jamming, or holding the connection | One phone at a time; idle and handshake timeouts; lockout. The setup network (PIN) is the fallback, from the TV | Radio jamming |
| S | A leaked grant key | The key is in the secret manager, never in the image. Screens trust the key ids in `/etc/nexiq/setup-grant-keys`; a new key ships in an update, and the old one is removed after rotation. Development keys ship only in development images | A leaked key can skip the code until updates replace it; the claim intent still limits the claim to the attacker's own organization |

### 4a. Wi-Fi passwords relayed by the cloud (P14)

The protocol is `protocol/wifi-seal.md`. The asset is the venue's Wi-Fi password. Each screen has a
P-256 sealing key, used only for this (never the identity key), and it reports the public half in
hello.

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| I | The cloud, its database, logs or backups read the password | The phone seals `{ssid, psk}` to the screen's key (ECDH, HKDF, AES-256-GCM). The cloud stores and relays only the sealed string, never logs it, leaves it out of API answers, and clears it once the command is final | Someone controlling the cloud can hand the phone a key of their own as `sealing_key`, and read what is sealed to it afterwards. The gateway accepts only a P-256 key from a hello signed by the device's identity |
| T/S | A sealed string replayed to another screen | The AAD carries the device id, so it opens only on its own screen. Commands are single-use (`command_id`) and expire in 5 minutes | Replay to the same screen re-applies the same network |
| E | A member changes a screen's network | `POST /v1/devices/{id}/wifi` and the `wifi` grant scope are admin-only, and both are audited (`device.wifi_change_requested`, `device.ble_owner_granted` with its scopes) | — |

### 5. Staff ↔ the platform console

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| S/E | A staff account compromised | A second factor is mandatory. The console lives on its own host (`admin.`). Support access to an organization is a time-limited support session, audited and visible | An insider |
| R | Unattributed staff actions | Staff and support-session actions are marked in the audit log | — |

### 6. Cloud ↔ its services

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| S | Forged Stripe or payments.lk webhooks | Signatures are verified by hand (five-minute tolerance), with each provider's own secret, on its own route. Only the installation's provider is listened to. The payload is never trusted: the subscription is re-fetched | — |
| T | A checkout that sends the customer somewhere else | Success, cancel and portal return URLs come from a fixed list (the org's billing page, or `<app scheme>://billing/return`), never from the request | Another app on the phone claiming the `nexiq` scheme only learns that a checkout ended: the app re-reads `/v1/billing` itself |
| E | Screens lent without a card | A new self-serve organization is `pending` until the provider reports a subscription with a card (`cardId`). A trial reported without one stays `pending` | — |
| R | Lost webhooks | The reconcile reads the provider's event log every 15 minutes (payments.lk) | Events older than the cursor's overlap if the provider was down longer than a day |
| I | SSRF from media import | The dial is checked against public addresses on every redirect hop (`media/fetch.go`) | — |
| I/T | Uploaded files running as the console | Media is served from a separate registrable domain (`nexiq-usercontent.net`). The console's CSP | — |
| I | Secrets at rest | TOTP secrets are sealed with AES-GCM under the data key (rotation supported). Secrets come from a secret manager through External Secrets; the chart holds none | Database backups contain sealed secrets (the key isn't in them) |

### 6b. Screen ↔ the public weather service

A weather widget's card looks its place up at Open-Meteo, from the screen, as OS 0's player did
(`shell/src/content/weather.cpp`).

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| T | False weather on a screen | HTTPS only (`CURLOPT_PROTOCOLS_STR`), certificates verified against the image's CA bundle. Only numbers, a WMO code and a city name are read, and the name is drawn as plain text | A compromised Open-Meteo could show a wrong temperature or city name |
| D | A slow or unreachable service | Lookups run off the drawing thread with an 8-second timeout and a 1 MiB cap; a failed refresh keeps the last answer, otherwise the card says it can't reach weather | — |
| I | What the lookup reveals | The widget's place name and the screen's public address go to Open-Meteo, every ten minutes while it shows | Inherent to the widget; organizations that mind don't use it |

### 6c. Developer ↔ a development screen's preview

A development image starts the shell with its preview on port 8091 (`shell/PREVIEW.md`): what the
panel shows, and keys as from the remote.

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| S/E | Someone on the LAN drives the screen | Every call needs the token: 128 random bits made at each start, shown only in the journal and on Settings › About, compared in constant time | Anyone at the TV or with the journal can read it (as they can press its keys) |
| I | Someone on the LAN sees the screen | The same token | — |
| D | A client holds the shell's loop | One client at a time, 1 MiB bodies, a 5-second limit on a slow client; served between frames | A determined client can slow the preview, not playback's decoders |
| E | The preview on a release image | Release post-build removes `nexiq-preview` and the drop-in (tested); the shell listens only when started with `--preview-port`. The code is in the binary, dormant | A changed unit on a compromised root, which is outside this boundary |

`nexiq-preview serve` on a developer's machine listens on 127.0.0.1, and needs a token on any other
address.

### 6d. Hosted Rhea system UI (development proof, 2026-10-31)

The opt-in Settings prototype links an immutable Rhea source subset inside the
shell (ADR 0029). NEXIQ creates its widget tree from existing controller data;
remote XML, scripts and executable UI definitions are not accepted. The web and
Vulkan components and host XML compiler are disabled. Text uses the existing
FreeType/HarfBuzz service. Rhea is an in-process native dependency: a memory bug
can still crash or compromise the shell; this is not a new isolation boundary.

The host copies frame packets, bounds-checks instance ranges and texture writes,
and rejects unsupported drawing commands. Native and Linux sanitizer/pixel tests
cover lifecycle and composition. The normal build is unchanged, and OS assembly
rejects an installed proof marker in release flavour, including reused targets.
Pi 3 performance, supported-language coverage and production migration remain
explicit open gates. This prototype adds no management authorization; the
approved daemon session/socket work is still required before claiming that control.

### 7. Build and release

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| T | Tampered images | Built once, signed keyless by `images.yml` on `main`. The deploy verifies the signature and promotes by digest; production takes only the digest staging verified | GitHub or Sigstore compromise |
| E | CI to production | OIDC to the cluster, no stored credentials. Production deploys only from release tags, by listed maintainers | — |
| T | Poisoned dependencies or workflows | Lockfiles; Renovate; osv-scanner, Trivy, Semgrep, gitleaks. zizmor checks the workflows: pinned third-party actions, no caches in release workflows | A malicious release of a direct dependency |
| T | Mobile builds | Store credentials only in EAS. Production builds refuse prerelease dependencies. Updates reach production only after approval | — |

## Appliance hardening: implemented boundaries and open gates

| Boundary / asset | Implemented control | Remaining risk / gate |
|---|---|---|
| Phone navigation keys → live socket | Ordered mobile queue, fixed two-second server expiry, captured session and write-time expiry; no reconnect replay. Accepted is distinct from executed | Physical reconnect/latency validation; acceptance cannot prove a player handled the key |
| Staff → rescue approval | Staff-only audited approval separate from normal rollout; exact board/channel, withdrawn/halted releases excluded, download authorization rechecked | Presigned URLs already issued remain valid until expiry; signing-key compromise |
| Anonymous firmware rescue → signed installer | Firmware-only metadata, no organization/device credentials or attempt records; HTTPS and existing checksum/RAUC verification | Anonymous discovery proves no genuine hardware; RAUC verifies bundles, not installed root blocks |
| Local owner → DATA recreation | Explicit local erase phrase; BLE backend offers only network setup and cannot claim/format; remote recovery is admin-only | Physical consent/BLE/network/watchdog failure-path testing remains open |
| Root units → recovery / release image | Persistent recovery flag before reboot, install lock and counter restoration after success; built-root audit for shells/SSH/keyring/watchdog/U-Boot interruption | Built image and GPIO/watchdog bench evidence remains required; unsigned legacy storage can bypass these controls |
| DATA identity → hardware signer | Explicit backend, fixed public-key/sign helper, locked config/data/slot checks, locally verified and serialized signatures; no hardware-to-software fallback | Opt-in component, target/I²C/slot-policy bench validation pending. Normal legacy boot now refuses damaged keys rather than silently replacing them |
| CM5 board secret → encrypted DATA | Opt-in `cm5-luks2` profile: root-only read-only OTP adapter, LUKS2 unlock, temporary secret cleanup and explicit consent recreation; shared by normal boot/recovery, no plaintext fallback | Default legacy/development profile remains plaintext. Target/OTP/factory and cloned-storage tests are open. Pi OTP is readable by privileged software, not an isolated keystore; unsigned boot can extract the secret on the original board |
| Signed FIT metadata → installed root | Separate offline payload tooling authenticates kernel/initramfs/CM5 DTB together; strict signed metadata drives read-only dm-verity root with restart-on-corruption. Host corruption, signature, parser and boot-selection tests pass | **No production boot chain yet.** Current images still boot unsigned squashfs. Required trusted U-Boot control DTB/boot policy, Pi boot signature/counter-signature, RAUC layout, display fixups and actual target/CM5 tests remain open (the rollback floor is in the metadata and initramfs: ADR 0027); release builds are blocked |
| Storage access → an old, vulnerable release | Installs are floored by RAUC's `min-bundle-version`; nexiqd refuses an older offer. Each release has a security epoch (ADR 0027); root raises the ATECC608's monotonic counter to it after a confirmed boot, and the verified initramfs refuses a lower epoch, failing closed on an unreadable chip | Protects nothing until the verified boot chain runs on hardware (phase D). Boards without the chip have the install floor only. Bench acceptance pending |
| Factory → irrevocable key commitment | Dry-run tool verifies signed artifact bytes, unit identity/evidence binding and exclusive draft records; sacrificial-unit acceptance remains required before OTP | An opaque signature and operator evidence do not prove a boot chain. No flashing/OTP/shipped record is executed or certified by the tool; secure-element non-exportability and EEPROM rescue remain bench gates; source/UI copying remains possible |

[Boot trust](../adr/0019-cm5-boot-trust.md), [DATA encryption](../adr/0020-board-bound-data.md),
[hardware identity](../adr/0021-hardware-device-identity.md) and
[independent recovery](../adr/0022-independent-appliance-recovery.md) record the intended trust chain.
No hardware guarantee is inferred from host tests.

### Independent RK3588 consumer revision — proposed boundary

The owner selected an independent proprietary Nexiq Board redesign
([ADR 0028](../adr/0028-nexiq-consumer-hardware-and-boot-trust.md)). This adds a
future RK3588 ROM-root signing key, signed DDR/initial firmware, factory/service
USB path and device rollback state to the assets under review. No RK3588 BSP,
ROM-root trust integration or fused-unit evidence is implemented by that decision.
The existing GPL-derived CAD is preserved separately and remains unreleased.

The additional RK3566 single-HDMI option has the same intended consumer security
boundary but needs independent SoC/ROM-specific mechanisms and evidence. Its key
formats, provisioning, fallback and rollback policy cannot inherit RK3588 claims.

Before freezing the schematic, select recovery entry/storage, debug restrictions
and protected rollback state. Then authenticate all executable/configuration
stages through the installed root. Treat MaskROM/RockUSB, any DFU transport,
mutable environment, removable/alternate media and internal debug pads as bypass
candidates. Recovery must verify compatible signed packages before activation;
generic DFU raw/script/OTP targets are not an acceptable customer restore policy.
OTA signatures and existing CM5 host tests do not establish this chain. Positive
unfused tests precede separately authorized sacrificial-unit provisioning; fused
rejection/recovery tests precede any production provisioning authorization. Review
the final software licences against the owner-only signing requirement before
locking devices; source delivery and applicable installation-information duties
remain obligations, not vulnerabilities to bypass.

### OS 1 local management (ADR 0030)

Entering signed recovery from the TV requires a valid owner session on the
private management socket, even on builds that allow legacy power requests.
The request can only enter the existing root-owned recovery service. Package
verification, rollback policy and any separately confirmed DATA recreation
stay in the recovery environment.

Factory reset is restricted to supported software-identity Pi images and the
owner-authorized local management socket. The request only sets boot intent.
Before starting networking or mounting DATA, recovery requires the physical
operator to enter the erase phrase. Cancel clears the intent without formatting
storage. Secure-element and encrypted DATA profiles require separate qualification.

Assets added: service PIN hash/failure budget, signed approval challenge, and
memory-only bearer. The daemon, rather than a hidden TV control, checks authority.
The private socket checks kernel peer identity; loopback content cannot perform
protected writes. Phone grants must have the distinct management purpose, correct
owner binding, current challenge and admin/owner role. Sessions are time bounded
and invalidated on lock/reboot/ownership change. Credentials never enter public
state, previews or logs. Failed credential persistence locks management closed.

Home edits from the TV require the owner session on the private socket. The
gateway trusts the authenticated daemon for this device-scoped edit. The write
is restricted to the current organization, connection epoch and existing
managed policy revision. The daemon keeps the confirmed value until a reply
matches its request. A stale manifest cannot replace a newer confirmed policy.

The OS 1 image runs `nexiq-content` with a dedicated uid, read access to completed
media and access to the render and video devices. The public stream omits pairing
and setup secrets. Only the private socket can report UI boot health. The shell
checks content buffer dimensions, bounds and file descriptors before importing
or mapping them. Shared memory must be sealed against growth and shrinkage. The
shell retains the last usable frame if a replacement buffer set fails.

HDMI assignments are tenant-scoped and editable by organization admins and
owners. The cloud validates published references before including them in the
device's authenticated manifest. Each independent worker gets a separate
surface channel. Worker status comes from the trusted shell socket. A live
secondary key must name a connected output with an assigned, presenting worker.
System actions still use the primary shell and its existing authorization.

Phone setup and owner BLE grants authorize their own transport. A fresh signed
management grant or an owner service PIN separately upgrades an individual setup
session. Locking or changing ownership revokes it. Manual update requests require
management. A signed update delegated by fleet rollout policy can run unattended.
Legacy storage permits offline PIN hash attacks. Custom-board protected storage
and authenticated boot require independent evidence. A compromised content process
can still falsify playback telemetry or wake the display.

### Restricted OS 1 developer image (ADR 0031)

A separate dev-channel build requires password-protected local root sign-in.
The shell and daemon wait for the root-owned activation file. The image does not
run the LAN preview. Developer fixtures run without a device daemon and cannot
change setup or owner state. Build credentials stay outside the repository and
release builds reject the profile. Physical replacement of a legacy Pi SD card
is outside the console gate.

## Out of scope, and why

- **Invasive physical attacks and compromised signed runtime software.** Storage substitution and
  cloning are now explicit CM5 acceptance goals, with controls still pending; legacy boards retain
  this risk. Hardware identity authenticates a key, not the source/UI or runtime integrity.
- **Customer-side content decisions.** What an organization chooses to show is theirs; the acceptable
  use policy and takedown process cover abuse.

### Phone system controls (15 November 2026)

Display mode commands require an organization owner/admin, live gateway delivery with a two-second expiry, and an independently unlocked daemon management session. Only the trusted shell changes KMS. Keep/revert binds to the original trial ID; the device restores automatically after fifteen seconds even if the phone, cloud or network fails. Content cannot publish trusted output receipts. Reset requests retain explicit phone consent and separate physical recovery confirmation. Telemetry exposes safe state only, never management bearers or PIN material. See ADR 0034.
