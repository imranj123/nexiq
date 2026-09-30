# Disaster recovery

| Objective | Target | How |
|---|---|---|
| RPO (data that may be lost) | 5 minutes | The managed PostgreSQL's point-in-time recovery (continuous WAL archiving) |
| RTO (time to be back) | 1 hour | Restore to a new instance, point the cloud at it; rehearsed every month |

Screens keep playing what they have while the cloud is down (they cache their manifest and media),
so an outage stops changes and reporting, not signage.

## What is backed up

| What | How | Kept |
|---|---|---|
| **Database** | The provider's automated backups with PITR | 35 days (set the retention to the maximum your provider allows, at least 7) |
| **Media bucket** | Versioning on; a lifecycle rule expires noncurrent versions | Noncurrent versions: 30 days |
| **Database exports** (optional, off-provider) | A weekly logical dump (below) to a separate bucket with **object lock in compliance mode** | 35 days, and nobody can delete them sooner, including us |
| **Secrets** | The cloud secret manager, with its version history | The provider's |
| **Configuration** | This repository (chart, environments), and images by digest in GHCR | Forever |

Enable bucket versioning and object lock when creating the buckets: object lock can't be added to an
existing bucket on every provider.

## Scenarios

### A bad change corrupted data

This covers a migration or bug that wrote wrong data.

1. Stop the harm: roll the release back (`helm rollback`). If writes continue, scale the api and
   worker to zero.
2. Find the moment just before the damage, from the audit log or the deploy time.
3. Restore that moment into a **new** instance, as the drill does (`deploy/scripts/dr/<provider>.sh
   restore`, with `DR_TARGET_TIME`). Then check it with `deploy/scripts/restore-drill.sh`.
4. Choose:
   - **Whole database:** point the cloud at the copy. Change the database URL in the secret
     manager, then wait for External Secrets to sync (or `kubectl annotate externalsecret … force-sync=$(date +%s)`)
     and `kubectl rollout restart` the api, gateway and worker.
   - **A few rows:** copy them across from the restored instance by hand. Every change since the
     restore point is kept.
5. Run `deploy/scripts/smoke.sh`, then write the incident up.

### The database instance or its region is lost

Restore the latest point into a new instance (in another zone or region, if the provider allows),
then point the cloud at it as above. The RTO budget: about 30 minutes to restore a database of
NEXIQ's size, then 10 minutes to repoint and restart.

### An organization was deleted by mistake

No restore needed. Within 30 days the platform console's organization page has **Restore**
(`RestoreOrg`). After that it's purged: restore from a backup and copy its rows by hand (see above).

### A media file was deleted or overwritten

Restore the object's previous version in the bucket (the provider's console, or
`aws s3api list-object-versions` / `copy-object` from the version id). Assets are addressed by
checksum, so screens pick it up again.

### The data key is lost

TOTP secrets are sealed with the data key. A lost key means every authenticator must be set up
again (owners and staff are asked to at their next sign-in). Keep the key's versions in the secret
manager, and restore the last one. `NEXIQ_DATA_KEY_PREVIOUS` exists for rotation, not recovery.

## Logical dumps

The application role can't read every row by default: row-level security is **forced**, even for
the table owner (ADR 0011). A plain `pg_dump` fails with "query would be affected by row-level
security policy". Dump in the platform scope instead:

```bash
PGOPTIONS="-c app.scope=platform" pg_dump --enable-row-security -Fc "$DATABASE_URL" >nexiq.dump
pg_restore --no-owner -d "$RESTORED_URL" nexiq.dump
```

Found in the P12 drill rehearsal. PITR, being physical, isn't affected.

## The monthly drill

`.github/workflows/dr-drill.yml` runs on the 3rd of each month, and on demand. It:

1. restores production to ten minutes ago into `nexiq-dr-drill-<run>`;
2. checks it with `deploy/scripts/restore-drill.sh`:
   - the schema is at the newest migration;
   - the login is an ordinary role;
   - every tenant table has forced RLS;
   - the data is there;
   - the newest audit entry is within the RPO of the target;
   - the whole thing took less than the RTO;
3. deletes the copy, even if a step failed.

The job summary is the drill's record. A failed drill is a go/no-go blocker, and afterwards a
priority-one ticket.

**Setting it up**

1. A self-hosted runner labelled `nexiq-dr`, in production's network, whose machine identity can
   only restore, describe, tag and delete database instances (the policy in the provider script's
   header).
2. Repository variables:
   - `DR_PROVIDER`: `aws` or `gcp`;
   - `DR_SOURCE`: the production instance;
   - for AWS, `DR_SUBNET_GROUP` and `DR_SECURITY_GROUPS`;
   - for GCP, `DR_PROJECT`.
3. The secret `DR_DATABASE_URL`: production's URL with `HOST` in place of the host.
4. Run it once by hand (Actions → Restore drill), and record the RTO in the go/no-go checklist.

On another provider (Azure Database for PostgreSQL, or a self-managed Patroni or CloudNativePG),
write `deploy/scripts/dr/<provider>.sh` with the same `restore` and `delete` contract.

## Rehearsal results

| Date | Where | Restore | Checks | Time |
|---|---|---|---|---|
| 2026-09-28 | Sandbox: a logical dump of the development database into a fresh database | `pg_dump`/`pg_restore` in the platform scope | All passed except the schema version (the dev database was one migration behind, correctly flagged) | 26 s |
