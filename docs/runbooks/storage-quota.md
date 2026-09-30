# Storage quota

Each organization may keep so much media: `organizations.storage_quota_bytes`, copied from its
plan when the plan was assigned (standard 20 GiB, pro 200 GiB, enterprise 2 TiB by default; see
[Billing](billing.md)) and overridable per organization. `NULL` is unlimited. Stored originals and the renditions screens get count
(thumbnails are too small to), and so does the full size of each upload in progress. An upload that would pass
the allowance is refused with 413 `quota_exceeded`, which both apps show as "Your library is full".

## How much an organization uses

```sql
SET app.scope = 'platform';
SELECT o.slug,
       pg_size_pretty(COALESCE((SELECT SUM(size) FROM media_renditions r WHERE r.org_id = o.id), 0)) AS stored,
       pg_size_pretty(COALESCE((SELECT SUM(size) FROM media_uploads u WHERE u.org_id = o.id), 0)) AS uploading,
       o.plan,
       pg_size_pretty(o.storage_quota_bytes) AS allowance
FROM organizations o
WHERE o.slug = 'acme';
```

A video is stored about three times (original, H.264, HEVC), so a 1 GB upload uses roughly 2 GB.

## Freeing space

Deleting media in either app deletes its files within a day: the hourly media sweep removes files
no item names once they are 24 hours old. Uploads nobody finished free their space when the sweep
aborts them, 24 hours after they started.

## Raising the allowance

In the platform console, the organization's **Billing** tab, **Limits → Storage (GiB)**; blank is
unlimited. It is audited and takes effect on the next upload. Re-applying the organization's plan
returns it to the plan's allowance. Self-serve organizations can also move to a larger plan in the
billing portal. Lowering an allowance below what an organization already uses deletes nothing; it
only refuses new uploads.
