# Load tests

## Device gateway: `k6-devices.js`

Many screens holding protocol v1 sockets on the device gateway, through a
rolling restart. Each simulated screen:

- has its own P-256 key (k6 WebCrypto);
- proves it in the challenge/hello handshake exactly as nexiqd does
  (`protocol/devicewire/identity.go`);
- enrolls (TOFU), receives a pairing code, and then holds its socket and sends
  `metrics`, like an unclaimed screen in the field.

A draining gateway sends `goaway`. The screen then waits the delay it is given
and reconnects to the next URL in `NEXIQ_URLS`. With a single URL behind a
load balancer, that reaches another replica.

A socket that drops without a `goaway` backs off with jittered exponential
delays, as the daemon does.

The P6 "done when" target:

- **Staging:** 10k sockets held through `kubectl rollout restart` of the
  gateway.
- **Sandbox:** a small run against two local replicas, recorded below.

### Run it

```bash
# Against the local stack (task dev:deps + task dev:cloud):
task test:load DEVICES=200 HOLD=2m

# Anywhere, with k6 or its image:
k6 run -e NEXIQ_URLS=wss://devices.nexiq-staging.app/v1/connect \
       -e DEVICES=10000 -e DEVICES_PER_VU=200 -e RAMP=10m -e HOLD=30m \
       deploy/load/k6-devices.js
```

| Variable | Default | |
|---|---|---|
| `NEXIQ_URLS` | `ws://127.0.0.1:8787/v1/connect` | Comma-separated. Screens start spread over the list and move to the next one on every reconnect. Write the host exactly as the gateway sees it: the hello signature covers it, so leave out default ports. |
| `DEVICES` | 100 | Screens. |
| `DEVICES_PER_VU` | 50 | Screens per k6 VU. A VU is a JavaScript runtime, so many sockets per VU keep memory down; 200 is fine for 10k. |
| `RAMP` | `1m` | First connections are spread evenly over this. |
| `HOLD` | `5m` | How long, after the ramp, sockets are held. Restart the gateway during it. |
| `METRICS_EVERY` | `60s` | Each screen's `metrics` interval, as nexiqd's default. |
| `MAX_BACKOFF` | `30s` | Backoff cap after a drop. The daemon's is 5 min, lower here so a test ends. |
| `RUN_ID` | time-based | Goes into `boot_id` and `serial`. |

### Thresholds (the run fails if any is crossed)

| Metric | Threshold | Meaning |
|---|---|---|
| `checks` | 100% | Every screen was welcomed at least once. |
| `nexiq_handshake_ms` | p95 < 2 s | Socket open to `welcome`: signature check, enrollment, session. |
| `nexiq_reconnect_ms` | p95 < 10 s | From a screen's first retry (after the `goaway` delay or a backoff) to its next `welcome`. |
| `nexiq_refused` | 0 | No 4401 (proof refused), 4403 (retired) or 4426 (protocol) closes. |
| `nexiq_dropped` | ≤ 1% of screens | Sockets closed without a `goaway`: a crash or an ingress cut, not a drain. |

Also reported:

- `nexiq_goaway_delay_ms`: the delays the gateway handed out, spread over
  `drainSeconds`.
- `nexiq_goaways`, `nexiq_welcomes`, `nexiq_pairing_codes`.
- `nexiq_server_errors`, tagged with the gateway's error `code`.

On the gateway side, watch:

- `sum(nexiq_gateway_connected_devices)`, which should dip only by the
  replicas draining;
- `nexiq_gateway_connects_total{outcome}`;
- Postgres connections.

### Staging, 10k sockets

1. **Enrollment.** Staging must run with `NEXIQ_DEVICE_ENROLL=tofu`. An
   allow-list refuses the test's unknown keys with 4401.
2. **Load generator.**
   - Size: an estimate, not yet measured. One machine with 4 vCPU and
     8 GB should hold 10k sockets at 200 screens per VU. Watch k6's memory
     during the ramp.
   - File descriptors: raise them to at least `DEVICES` + 1000 (`ulimit -n`).
   - Ports: one source IP to one gateway address has about 28k ephemeral
     ports (`net.ipv4.ip_local_port_range`). Split beyond that across
     generators, with a different `RUN_ID` each.
3. **Ingress.** The chart's device HTTPRoute sets no request timeout on
   `/v1/connect`. Any idle timeout between the generator and the gateway
   (a cloud load balancer, a proxy) must exceed the 25 s ping interval.
4. **Rolling restart.** Once the ramp is done, restart the gateway during
   `HOLD` and wait for the rollout:
   ```bash
   kubectl -n <namespace> rollout restart deploy/<release>-gateway
   kubectl -n <namespace> rollout status deploy/<release>-gateway
   ```
   With the chart's defaults, each pod has `drainSeconds: 60`, so
   `nexiq_goaway_delay_ms` reaches about 60 s and all sockets move within
   the rollout.
5. **Pass.** All thresholds hold, and every gateway pod ends with sockets
   again.

### Reconnect storm

`STORM_AT` (a duration after the ramp) makes every screen drop its socket at
once, as an edge or network outage would, and reconnect at a random moment
within `STORM_SPREAD` (default 30 s). The thresholds above still apply:
everyone is welcomed again, and nobody is refused. The storm's reconnects
are in `nexiq_reconnect_ms`, and `nexiq_storm_drops` counts the drops.

```bash
k6 run -e NEXIQ_URLS=wss://devices.nexiq-staging.app/v1/connect \
       -e DEVICES=20000 -e DEVICES_PER_VU=200 -e RAMP=15m -e HOLD=20m \
       -e STORM_AT=5m -e STORM_SPREAD=60s deploy/load/k6-devices.js
```

### Staging, 20k sockets and a storm

The launch target (P12): 20k screens held, and a storm that brings all of
them back within a minute.

- **Two load machines**, 4 vCPU and 8 GB each, each running half:
  `DEVICES=10000`, with a distinct `RUN_ID` so their boot ids don't collide.
- **The gateway at 4+ replicas**, and database connections budgeted for the
  enrollments the ramp causes (deploy/README.md).
- **Pass:** the thresholds hold on both machines; the gateway's
  `nexiq_gateway_connects_total{outcome="accepted"}` rate peaks and settles
  within `STORM_SPREAD`; no replica restarts; database CPU stays under 80%.

A server-side storm (every gateway replica killed at once) is the same test
with `kubectl delete pod -l app.kubernetes.io/component=gateway` during
`HOLD`. It expects drops, so read the reconnect time, not the drop
threshold.

## API: `k6-api.js`

What organization members' consoles and phones ask for, at a fixed arrival
rate: the fleet, `me`, playlists, media and uptime, and one write in twenty
(renaming yourself). Requests arrive at `RATE` per second whether or not the
server keeps up, so slowness shows as latency and not as a quieter test.

```bash
k6 run -e NEXIQ_API=https://api.nexiq-staging.app -e TOKEN=<bearer> \
       -e RATE=500 -e DURATION=10m deploy/load/k6-api.js
```

`TOKEN` is a session in an organization with screens and content: sign in
through `POST /v1/auth/login` as a member without a second factor (the
reviewer from `nexiqctl seed-review`). Point it at one organization only.
Per-account limits don't apply to reads, but the organization's data shapes
the queries.

| Threshold | Meaning |
|---|---|
| `http_req_failed` < 0.1% | Within the SLO's error budget |
| `http_req_duration` p95 < 300 ms, p99 < 1 s | Consoles feel instant |
| `dropped_iterations` ≤ 1% | The load machine kept up (otherwise the result means nothing) |

The launch target is **500 rps for 10 minutes** against staging at production
size.

### Clean up

Each run enrolls new devices: the keys are random, so no identity is reused.
They are unclaimed, with `board = 'k6-load'`. Deleting them cascades to their
pairing codes and sessions:

```sql
BEGIN;
SET LOCAL app.scope = 'platform';
DELETE FROM devices WHERE org_id IS NULL AND board = 'k6-load';
COMMIT;
```

### Results

**2026-09-28, sandbox (smoke runs of the P12 scripts).** One local cloud, k6 2.3.0 in Docker:

- `k6-api.js` at 20 rps for 20 s: 401 requests, 0 failed, p95 12 ms, p99 19 ms.
- `k6-devices.js` with 50 screens and a storm 10 s after the ramp, spread over 10 s: 50 drops,
  100 welcomes, 0 refused, 0 dropped, reconnect p95 23 ms.


**2026-09-26, sandbox.**

Setup:

- Two `nexiq-cloud gateway` replicas on one Postgres 16, each with
  `NEXIQ_GATEWAY_DRAIN=5s` and 10 connections.
- k6 2.3.0 on the same machine.
- The rollout: SIGTERM replica A and wait for it to exit, start it again,
  then do the same for B.

| Screens | Handshake p95 | Reconnect p95 | Dropped | Refused | Goaways | Welcomes |
|---|---|---|---|---|---|---|
| 500 | 12 ms | n/a (metric added later) | 0 | 0 | 750 | 1250 |
| 1000 | 11 ms | 13 ms | 0 | 0 | 1500 | 2500 |
| 2000 | 23 ms | n/a (metric added later) | 0 | 0 | 3000 | 5000 |

Each replica drains the screens it holds, so B also drains the half that
moved from A: 1.5 goaways per screen.

A control run SIGKILLed replica A instead:

- 100 of 200 sockets dropped, which fails the `nexiq_dropped` threshold as
  intended.
- They were back on B in 8 ms (median) after their backoff.
