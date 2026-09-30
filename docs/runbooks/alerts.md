# Alerts

Every alert in the chart's PrometheusRule links here (`runbook_url`). Each section says what the
alert means, what to look at first, and what to do. Dashboards: **NEXIQ cloud** (traffic, errors,
latency, screens) and **NEXIQ cost** (reservations vs usage).

Severity:

- **critical** pages the on-call, and customers are affected now.
- **warning** opens a ticket, to handle in working hours.

## SLOs

| SLO | Objective | Measured by | Budget |
|---|---|---|---|
| API availability | 99.9% of API requests don't fail with a 5xx, over 30 days | `nexiq_http_requests_total` on the api service | 43 minutes of full outage a month |
| Manifest propagation | 95% of changes reach connected screens within 30 s | `nexiq_manifest_propagation_seconds`, from a screen's program changing (or the screen reconnecting behind) to the screen reporting it applied | — |

Burn-rate alerts watch the availability budget. They page when it would run out in about two days,
and ticket when it would run out in about five. The hosted status page follows the critical alerts
through Alertmanager (see [Status page](#status-page)).

## NexiqAPIErrorBudgetBurnFast

The API is failing more than 1.44% of requests over the last hour, and still is.

1. **NEXIQ cloud** → *Requests by status* and *Slowest routes (p95)*: one route, or all of them?
2. One route: the api logs for that route (`kubectl logs -l app.kubernetes.io/component=api -n nexiq`, or the
   same in Loki), filtered to errors. Every 5xx carries a request id to follow.
3. Everything: check the database (connections, CPU, storage), then the last deploy
   (`helm history nexiq -n nexiq`). If it started with a deploy, roll back: `helm rollback`. The
   deploy workflow's pinned digests make that safe.
4. Update the status page if customers notice.

## NexiqAPIErrorBudgetBurnSlow

A lower error rate (0.6%+) that has lasted six hours. It isn't urgent, but at this rate the month's
budget runs out in about five days. Find the route (as above) and fix it in working hours. Look for
a steady stream of one error code rather than an outage.

## NexiqManifestPropagationSlow

Changes are taking more than 30 s (p95) to reach connected screens.

1. **Device bus.** Are notices reaching the gateways? Look at `NexiqDevicesDisconnected` and gateway
   readiness (`device_bus` in `/readyz`).
2. **Gateway.** Is it slow to build manifests? Check its CPU and database pool
   (`NexiqDatabasePoolExhausted`).
3. **Screens.** Slow to download assets means the content domain or CDN is slow or failing (see the
   provider's status page). Screens report `partial` or `failed` when assets are missing
   (`devices.manifest_status`).
4. **Large pushes.** A publish to thousands of screens at once can take longer; it recovers by
   itself.

## NexiqComponentDown

No replica of the component answers Prometheus.

- `kubectl get pods -n nexiq`: CrashLoopBackOff? Read the logs of the last run (`--previous`).
- A config error stops the process at start with a clear message (for example, a missing secret
  after External Secrets failed: `kubectl get externalsecret -n nexiq`).
- Nothing running at all: check the node pool and the PriorityClass.

## NexiqReplicasNotReady

Fewer replicas are ready than desired, for 15 minutes.

- A stuck rollout: `kubectl rollout status deploy/<name> -n nexiq`.
- Pods refuse readiness while the schema is behind. Check that the migrate job ran
  (`NexiqMigrationFailed`).
- The database is unreachable: readiness includes it.

## NexiqPodRestarting

A pod restarted more than 3 times in 30 minutes.

- **OOMKilled** (`kubectl describe pod`): raise the memory limit, or look for the leak on the NEXIQ
  cost dashboard.
- **Liveness failures**: an overloaded process. Look at CPU throttling.
- A panic shows in the logs just before the restart.

## NexiqMigrationFailed

The pre-upgrade migrate job failed, so the release wasn't rolled out and the old version keeps
running. Read the job's logs. Fix the migration and cut a new release: never edit a migration that
has already run anywhere.

## NexiqVersionSkew

Two versions have been running side by side for 30 minutes: a rollout that neither finished nor
rolled back. Check `helm status`, then finish it (fix what blocks it) or roll it back.

## NexiqAPIErrorRate

More than 2% of API requests fail over 10 minutes. This is the blunt counterpart of the fast burn
alert: follow [NexiqAPIErrorBudgetBurnFast](#nexiqapierrorbudgetburnfast).

## NexiqAPILatency

API p99 above 1 s for 15 minutes.

- **NEXIQ cloud** → *Slowest routes (p95)* shows whether it's one route or all of them.
- One route: slow queries. Check `pg_stat_statements` on the database.
- All routes: database CPU or IO, argon2 load (`ErrBusy`, a sign-in flood; check WAF rate limits),
  or CPU throttling.

## NexiqDatabasePoolExhausted

A pod keeps waiting for database connections.

- Raise the component's `databaseMaxConns`, within the database's `max_connections` (see the
  deploy README's budget).
- Or add replicas.
- If a slow query holds connections, fix that first.

## NexiqDevicesDisconnected

Connected screens dropped by more than 30% in 15 minutes.

- A gateway rollout drains sockets on purpose, and the count recovers within minutes.
- Otherwise, check the gateway pods, the edge (Envoy Gateway, the CDN or WAF: WebSocket upgrades
  must pass), DNS and certificates (`scripts/smoke.sh`).
- A regional internet outage shows as screens from one region going quiet.

## NexiqDeviceAuthFailures

Most device connections are refused as unauthorized.

- **After switching to allow-list enrollment:** units not registered at the factory are refused.
  See `device-enrollment.md`.
- **A rotated or lost data key:** device access tokens stop verifying. Check the secret.
- **Probing** from a few addresses: block them at the WAF.

## Status page

Customers read the hosted status page, which runs off our infrastructure so it stays up when we're
down. Alertmanager routes `severity=critical` alerts to it as incidents (the provider's webhook),
and the on-call writes the updates. Set it up with the provider of your choice, and link it from the
consoles' help and the support site.
