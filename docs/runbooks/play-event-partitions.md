# Play event partitions

Proof of play is stored in `play_events`, partitioned by month on `started_at`. Partitions are
named `play_events_YYYY_MM`. Row-level security is enabled and forced on the parent and on every
partition.

## Upkeep

The worker's maintenance job, every 15 minutes, does the upkeep:

- `play_events_ensure_partitions(0, 3)` creates this month's partition and the next three.
- `play_events_drop_before(now − 13 months)` drops whole partitions older than retention.

Its log line `maintenance done` includes the counts. If the worker is down for more than three
months, inserts for a month with no partition fail. The gateway then answers `pop_batch` with an
error and devices keep the plays in their journals, so nothing is lost once the worker is back.

## Plays missing from reports

| Symptom | Cause | Fix |
|---|---|---|
| A screen's recent plays are missing | It is offline, or its journal hasn't been acknowledged | Plays arrive when it reconnects. The device row's `pop_acked_seq` shows how far the cloud has got |
| Plays from long ago never appear | Events that started more than 35 days before arrival, or more than 1 day in the future, are acknowledged but not stored | Expected. The window protects the partitions from wildly wrong clocks. Check the unit's NTP (the `status` telemetry's `ntp_synced`) |
| All plays stop for everyone | Inserts are failing, most likely because no partition exists | Check the worker is running. Create partitions by hand: `SET app.scope = 'platform'; SELECT play_events_ensure_partitions(0, 3);` |
| Plays marked `clock_unsynced` | The unit's clock wasn't synced when it played | They are stored and flagged. Check NTP on the unit |

## Retention changes

Retention is `PlayRetention` in `cloud/internal/store/plays.go` (13 months, per the data retention
policy). Shortening it drops partitions at the next maintenance run: this can't be undone without a
backup.
