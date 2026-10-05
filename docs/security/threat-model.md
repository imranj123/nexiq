# Threat model

What NEXIQ protects, where trust changes hands, what can go wrong at each boundary (STRIDE), what
answers it, and what risk is left. Review it whenever a phase adds a boundary or an asset. Last
reviewed 2026-09-28 (P13: Bluetooth setup).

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

### 7. Build and release

| STRIDE | Threat | Control | Residual |
|---|---|---|---|
| T | Tampered images | Built once, signed keyless by `images.yml` on `main`. The deploy verifies the signature and promotes by digest; production takes only the digest staging verified | GitHub or Sigstore compromise |
| E | CI to production | OIDC to the cluster, no stored credentials. Production deploys only from release tags, by listed maintainers | — |
| T | Poisoned dependencies or workflows | Lockfiles; Renovate; osv-scanner, Trivy, Semgrep, gitleaks. zizmor checks the workflows: pinned third-party actions, no caches in release workflows | A malicious release of a direct dependency |
| T | Mobile builds | Store credentials only in EAS. Production builds refuse prerelease dependencies. Updates reach production only after approval | — |

## Out of scope, and why

- **Physical attacks on a screen** beyond key theft (for example, replacing the SD card with our
  image). Secure boot is hardware-dependent and is on the device roadmap.
- **Customer-side content decisions.** What an organization chooses to show is theirs; the acceptable
  use policy and takedown process cover abuse.
