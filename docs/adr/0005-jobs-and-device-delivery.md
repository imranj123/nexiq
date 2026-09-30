# 0005 — River for background jobs; outbox + LISTEN/NOTIFY doorbell for devices

Status: Accepted · Date: 2026-09-25

## Context

Email, media processing, Stripe webhooks, purges and rollouts need durable
background work. Device sockets are spread across gateway replicas, and the
gateway kept an in-process map, so a message sent by one replica never reached
a device connected to another.

## Decision

- Jobs run on River (Postgres-backed, pgx v5): enqueued in the same
  transaction as the change that needs them, retried with backoff, no new
  infrastructure.
- Messages for devices are written to a `device_commands` outbox (the source of
  truth). A `pg_notify` carrying only the device id wakes the gateway replica
  holding that device, which reads and delivers pending rows; a reconnecting
  device receives everything still pending.
- NOTIFY is never sent per telemetry message (it takes a global lock at
  commit), listeners use a direct connection (not a transaction pooler), and
  delivery sits behind an interface so a broker (e.g. NATS) can replace it.

## Consequences

At-least-once delivery: device messages carry ids and are idempotent.
Postgres load grows with command volume, which is small next to telemetry.

## Implementation (P1)

Built in P1 rather than P6, because `api` and `gateway` became separate
processes then (`cloud/internal/devicebus`, migration 00005):

- The outbox is `device_outbox`. `device_outbox_send()` queues a message only
  for a device that is online and rings the doorbell
  (`nexiq_device_outbox`, payload `<device_id> <id>`).
- The replica holding the socket runs one delivery loop per device, claiming
  the oldest pending row (`FOR UPDATE SKIP LOCKED`), so messages keep their
  order. It records `delivered_at` or `failed_at`, which a sender that waits
  (`Deliver`: claims, commands) reads; an undelivered message is withdrawn so
  it never arrives after the sender reported failure.
- Presence is `device_sessions` plus a heartbeat per replica
  (`gateway_instances`, one write per replica every 30 s); `device_online()`
  is the single definition. A newer socket on another replica is announced
  on `nexiq_device_session`, and the older one closes with 4409.
- Nothing is queued for offline devices yet: a device that reconnects is sent
  its current content. Durable per-device queues arrive with protocol v1 (P6).

## Implementation (P6)

Protocol v1 ([0012](0012-device-protocol-v1.md)) finishes the device side:

- **Durable queues.** Commands queue durably per device in `device_commands`, even while the device
  is offline. They expire, move through `queued → sent → succeeded/failed/unsupported`, or `expired`, and are
  delivered on reconnect. `device_outbox` carries only a message for a device online now.
- **Content.** Content is no longer pushed. The outbox carries `manifest_available`, and the device
  pulls the manifest, so a lost message costs at most a delay: the next `hello` reports the
  device's version and a mismatch is announced again.
- **Proof of play** comes back over the socket and is acknowledged in band (`pop_ack`), not
  through jobs. Partition upkeep and command expiry run in the existing 15-minute maintenance job.
