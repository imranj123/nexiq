# P12 — Launch readiness

Master plan: phase P12. Goal: the go/no-go checklist passes, a restore drill beats the RTO, and the
external pen test's critical findings are closed.

## Context (what exists after P11)

- **Security.** Every response carries security headers. HSTS is set (two years, subdomains) but not
  `preload`. Row-level security, keyed sessions, signed images and releases, and zizmor, gitleaks,
  Semgrep, osv-scanner and Trivy in CI. There's no threat model, no ASVS pass, no `security.txt`,
  no disclosure policy.
- **Load.** `deploy/load/k6-devices.js` holds device sockets through a rolling restart (the P6
  10k target). Nothing loads the API. There's no reconnect-storm scenario.
- **Operations.** A PrometheusRule has component, API error-rate and latency, pool and device
  alerts, without runbook links. There are no SLOs, and no metric for how long a change takes to
  reach screens. There are runbooks per feature, none per alert.
- **DR.** Staging and production use a managed PostgreSQL 16 with PITR (deploy/README.md). Nothing
  restores it, ever. The media bucket has no versioning requirement written down.
- **Legal.** `/terms` and `/privacy` are placeholders. Retention is already enforced: plays
  13 months (`store.PlayRetention`), audit log 2 years (`jobs.AuditRetention`). Accounts can be
  deleted (P11), but not exported. There's no root LICENSE. `apps/mobile/LICENSE` is the Expo
  template's MIT license, with Expo's copyright.

## Decisions

| Topic | Decision |
|---|---|
| Threat model | `docs/security/threat-model.md`: assets, trust boundaries (browser/phone ↔ API, screen ↔ gateway, phone ↔ setup network, staff ↔ platform console, cloud ↔ bucket/DB/Stripe, CI ↔ registries/stores), STRIDE per boundary with the control that answers each threat and the residual risk. Reviewed at each phase that adds a boundary |
| ASVS | `docs/security/asvs-l2.md`: each OWASP ASVS 4.0.3 L2 chapter, with how NEXIQ meets it (a code or test reference) or the gap and its owner. Gaps become issues; none blocks launch unless marked so |
| Disclosure | `SECURITY.md` (policy: scope, safe harbour, 90-day timeline, no bounty yet) and RFC 9116 `/.well-known/security.txt` on every host, served by the cloud with `Expires` a year ahead of the build's config (`NEXIQ_SECURITY_CONTACT`, `NEXIQ_SECURITY_EXPIRES`) |
| HSTS preload | `NEXIQ_HSTS_PRELOAD` adds `preload`; production values turn it on. Submitting to hstspreload.org is a go/no-go item (it's sticky: every subdomain must serve HTTPS for good) |
| WAF | At the CDN in front of the Gateway (the runbook names Cloudflare as the default): managed rules on, rate limits for sign-in and signup beyond the cloud's own, the device gateway's WebSocket path exempt from body inspection. Documented, not code |
| API load | `deploy/load/k6-api.js`: an organization member's mix (me, devices, playlists, media, reports, one write in twenty), open-model arrival at a target rate (500 rps), thresholds p95 < 300 ms and errors < 0.1% |
| Sockets | `k6-devices.js` gains `STORM`: at a set time every socket drops at once and reconnects within the backoff window, measuring welcome p95 and refusals. 20k is a documented staging profile (two load machines) |
| SLOs | API availability 99.9% (non-5xx over all requests, 30 days) and manifest propagation p95 < 30 s. Recording rules and multi-window, multi-burn-rate alerts (1h/5m at 14.4×, 6h/30m at 6×), tested with `promtool test rules` |
| Propagation metric | `devices.manifest_changed_at` (migration 00022) is set when a device's manifest version bumps. The gateway observes `nexiq_manifest_propagation_seconds` when the device reports that version applied |
| Alert runbooks | Every alert carries `runbook_url` to a section of `docs/runbooks/alerts.md`, which says what it means, what to look at and what to do |
| Status page | A hosted status page (an external provider, off our infrastructure) fed by the same SLO alerts through Alertmanager. Its URL is a chart value that the consoles' footer links. The choice of provider is the operator's |
| Cost | A Grafana dashboard (chart ConfigMap): requests vs usage per component, replicas, database connections, bucket bytes by organization (the storage metric P8 exports), egress |
| DR | RPO 5 min (the provider's PITR), RTO 1 h. `deploy/scripts/restore-drill.sh` checks a restored database: it reaches the newest migration, the login is ordinary (no BYPASSRLS), tenancy holds, and row counts are in range; it prints the time taken. `.github/workflows/dr-drill.yml` runs monthly: restore production to a point 10 minutes ago into a throwaway instance (AWS RDS and GCP Cloud SQL scripts, picked by `DR_PROVIDER`), verify, record the RTO in the summary, delete the instance. Bucket: versioning on, and backups under object lock (compliance mode, 35 days) |
| Legal | Drafts in `docs/legal/` (terms, privacy notice, DPA, subprocessors, acceptable use with the takedown process), marked **draft for counsel**. The public pages render the published text. Retention stays as enforced. `GET /v1/account/export` gives an account its data as JSON (GDPR Art. 15/20), and the admin's account page downloads it |
| License | ADR 0017 sets out the options (proprietary with an EULA for the app and appliance software, versus source-available) and recommends proprietary. It is **Proposed** until the owner decides. The template's MIT file in `apps/mobile` is flagged for removal with that decision |
| Go/no-go | `docs/launch/go-no-go.md`: each item with how to check it and who signs it. Some items are external (pen test, counsel, store approval, preload submission, first restore drill) and are left unchecked |

## Tasks (one commit each; CI green throughout)

- [x] **0. Task plan.** This file.
- [x] **1. Security.**
  - Status:
    - `SecurityHeaders` takes an `HSTS` level. The chart's `security.hstsPreload` sets it, and it
      stays off in production until the preload submission (a go/no-go item).
    - `security.txt` is served by the api and gateway processes on every host. It expires six
      months after the process starts.
    - The ASVS pass found two launch blockers: TLS to the database isn't insisted on (fix: set
      `sslmode=verify-full` in each environment's database URL), and the external pen test. Both
      are go/no-go items. Threat model, ASVS L2 pass, `SECURITY.md`, `security.txt` (tested), the HSTS preload switch (config, chart, test).
- [x] **2. SLOs and alerts.**
  - Status:
    - The propagation clock restarts when a screen reconnects behind (`RestartManifestClock`), so
      the SLO measures delivery to connected screens, not outages.
    - `promtool test rules` covers the fast and slow burns and the propagation alert, including a
      case where nothing should fire. `chart-check.sh` runs the tests.
    - The cost dashboard covers compute and database connections. No per-organization storage
      metric exists, so bucket and egress costs are in the provider's billing.
    - The status page is documented, not code. A footer link wasn't worth a config path. The propagation metric (migration 00022, store, gateway, test). Recording rules and burn-rate alerts with promtool tests. `runbook_url` on every alert, and `docs/runbooks/alerts.md`. The cost dashboard. The status page value.
- [x] **3. Load.**
  - Status:
    - A storm is a client-side mass drop, which is what an edge or network outage looks like. The
      server-side variant (every gateway killed at once) is documented.
    - Both scripts were smoke-run against a local cloud (deploy/load/README.md). The 500 rps and
      20k targets are for staging, at production size, and are on the go/no-go list. `k6-api.js`, the storm mode, the 20k profile, and a local smoke run of each.
- [x] **4. Disaster recovery.**
  - Status:
    - The drill runs on a self-hosted `nexiq-dr` runner inside production's network, since a
      hosted runner can't reach the database. It uses the runner's machine identity, so no cloud
      credentials are stored.
    - Rehearsed locally: a logical dump and restore, then `restore-drill.sh`.
    - That rehearsal found that `pg_dump` as the app role fails under forced RLS. The runbook
      gives the platform-scope dump, and the check script reads in that scope. `restore-drill.sh` (run against a local restore), the provider scripts, `dr-drill.yml`, `docs/runbooks/disaster-recovery.md`.
- [x] **5. Legal and data rights.**
  - Status:
    - The drafts are in `docs/legal/`, but the public pages stay placeholders: publishing terms that
      counsel hasn't reviewed would be worse than none. Publishing them is a go/no-go item.
    - Account export is `GET /v1/account/export`. The web console's Security page gains "Your
      data", with Download my data and Delete account; before this the web had no deletion, only
      the app did.
    - ADR 0017 is Proposed, and flags the Expo template's MIT file and the OS images'
      open-source obligations. `docs/legal/*` drafts, the public pages, account export (API, admin, tests), ADR 0017 (proposed).
- [x] **6. Go/no-go.**
  - Status: the checklist is written, with every repository item checked. Launch is **not yet a
    go**. The done-when still needs the external items: the pen test, counsel, the staging load
    runs, the first production restore drill, the store builds and SDK 58 final. GitHub Actions
    billing must also be fixed: CI stopped starting jobs on 2026-09-28. The checklist; spec and plans marked.
