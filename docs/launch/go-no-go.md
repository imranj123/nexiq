# Go / no-go

Author: Arshad Aiyoob · GitHub: [arshadaiyoob](https://github.com/arshadaiyoob)

Launch happens when every item is checked. **Blocker** items can't be waived. Others can be waived
with a written reason and a date. Items marked ✅ were checked in the repository on 2026-09-28. The
rest need people, accounts or environments that the repository doesn't have.

## Security

| | Item | How to check | Signs | Blocker |
|---|---|---|---|---|
| ✅ | Threat model current | `docs/security/threat-model.md` reviewed this quarter | Security | Yes |
| ✅ | ASVS L2 pass with gaps owned | `docs/security/asvs-l2.md`; every gap has an owner | Security | Yes |
| ☐ | **External pen test done, criticals and highs closed** | The report, and a retest of each critical and high | Security | **Yes** |
| ☐ | **Database TLS verified** in every environment | `sslmode=verify-full` with the provider's CA in each database URL (ASVS gap 2) | Operations | **Yes** |
| ✅ | Disclosure policy and `security.txt` live | `curl https://app.nexiq.app/.well-known/security.txt` | Security | Yes |
| ☐ | HSTS preload | Set `security.hstsPreload: true` in production values, deploy, then submit `nexiq.app` at hstspreload.org. Every subdomain must serve HTTPS first | Operations | No |
| ☐ | WAF on | Managed rules, and rate limits for `/v1/auth/*` and `/v1/signup*`; the device WebSocket path exempt from body inspection | Operations | Yes |
| ☐ | Device enrollment on the allow-list | `NEXIQ_DEVICE_ENROLL=allowlist` in production once factory registration works (`device-enrollment.md`) | Devices | Yes |
| ☐ | A named owner for dependency findings | Renovate and osv-scanner triaged weekly (ASVS gap 5) | Engineering | No |

## Reliability

| | Item | How to check | Signs | Blocker |
|---|---|---|---|---|
| ✅ | SLOs and burn-rate alerts | `promtool test rules` in chart-check | Operations | Yes |
| ☐ | Alerts reach the on-call | Fire a test alert through Alertmanager to the pager | Operations | **Yes** |
| ☐ | Status page live, fed by critical alerts | Test incident opened and closed | Operations | Yes |
| ☐ | **API load: 500 rps for 10 min** at production size | `deploy/load/k6-api.js` against staging: thresholds pass | Engineering | **Yes** |
| ☐ | **20k sockets and a reconnect storm** | `deploy/load/k6-devices.js` at 20k with `STORM_AT` (the README's profile) | Engineering | **Yes** |
| ☐ | **Restore drill beats the RTO** | `dr-drill.yml` run in production: every check passes, and the total is under 1 h. Record the time here | Operations | **Yes** |
| ☐ | Backups: PITR retention ≥ 7 days (35 preferred); bucket versioning; exports under object lock | The provider's console | Operations | Yes |
| ☐ | Runbooks walked through by the on-call | `docs/runbooks/alerts.md`, `disaster-recovery.md` | Operations | No |
| ✅ | OTA staged rollouts halt on a broken release | `devicegw/ota_e2e_test.go` | Devices | Yes |
| ☐ | An OTA dry run on the production channel | A no-op release to the `dev` channel's screens through a full rollout. A Pi 3 B+ has installed cloud updates on the local bench (through 0.0.12); that is not this check | Devices | Yes |

## Legal and data

| | Item | How to check | Signs | Blocker |
|---|---|---|---|---|
| ☐ | **Terms, privacy notice, DPA, subprocessors, acceptable use reviewed by counsel** | Counsel's sign-off on `docs/legal/*` | Legal | **Yes** |
| ☐ | Published at `/terms`, `/privacy`, `/acceptable-use`, `/subprocessors`; `termsVersion` bumped | Visit the pages; sign up and check `terms_acceptances` | Legal | **Yes** |
| ☐ | **Licensing decided** (ADR 0017 accepted); root LICENSE added; `apps/mobile/LICENSE` replaced | ADR status | Owner | **Yes** |
| ☐ | OS images' open-source obligations met | Buildroot `legal-info` attached to the `device-v*` release | Devices | Yes |
| ☐ | **Radio and safety approvals** for the product as sold: CE (RED, including EN 18031), UKCA, FCC Part 15B SDoC with the module's grant | `docs/compliance/README.md`, every row ☑ with a lab report | Owner | **Yes** |
| ☐ | **No unwaived critical vulnerability in the release's OS** | The `device-v*` run's "Known vulnerabilities" summary (`os/security/cve-scan.py`) | Devices | **Yes** |
| ☐ | Security owner's deputy named; support period decided and published | `docs/security/vulnerability-handling.md`; the website | Owner | Yes |
| ✅ | Retention enforced: plays 13 months, audit 2 years | `store.PlayRetention`, `jobs.AuditRetention` | Engineering | Yes |
| ✅ | Account export and deletion | `GET /v1/account/export`, `POST /v1/account/delete`; in the app and on the web | Engineering | Yes |
| ☐ | abuse@, privacy@, security@, legal@ mailboxes monitored | Send a test mail to each | Operations | Yes |

## Mobile

| | Item | How to check | Signs | Blocker |
|---|---|---|---|---|
| ☐ | **Expo SDK 58 final** | `npm run check:prerelease` passes | Engineering | **Yes** |
| ☐ | EAS project and store credentials set up | `docs/runbooks/mobile-release.md`, "Setting up" | Engineering | Yes |
| ☐ | **First `mobile-v*` tag reaches TestFlight and Play internal** | The Mobile workflow's run | Engineering | **Yes** |
| ☐ | An update published to preview and promoted with approval | The Mobile workflow's publish and promote runs | Engineering | Yes |
| ☐ | Reviewer account on production, with simulated screens | `nexiqctl seed-review`; sign in with it | Engineering | Yes |
| ☐ | Store review approved | App Store Connect and Play Console | Owner | **Yes** |
| ☐ | Nightly Maestro smoke green for a week | Mobile e2e runs | Engineering | No |

## Business

| | Item | How to check | Signs | Blocker |
|---|---|---|---|---|
| ☐ | payments.lk live: keys, webhook, portal, Advanced plan (card saving), plans priced in the platform console | `docs/runbooks/billing.md` | Owner | Yes |
| ☐ | The payments.lk sandbox drill passes on staging | `docs/runbooks/billing.md`, "The sandbox drill" | Engineering | Yes |
| ☐ | Store review: App Store accepts the iOS app without purchasing (mobile checkout off) | Plans → Trials and the mobile app | Owner | Yes |
| ☐ | Turnstile on for signup | Sign up from a fresh browser | Operations | Yes |
| ☐ | **GitHub Actions billing** fixed, and CI green on the release commit | The last CI run on `main` passes | Engineering | **Yes** |

## Decision

| Date | Decision | Waivers | Signed |
|---|---|---|---|
| | | | |
