# Media processing

Uploads and imported links become screen-ready media in the media worker (`nexiq-cloud
media-worker`, the `nexiq-media-worker` image), on the River queue `media` (ADR 0013). An item's
`status` goes `uploading` or `importing` → `processing` → `ready`, or `failed` with a reason in
`error`.

## Media stuck in "Uploading"

The client is still sending parts, or stopped. Nothing is wrong on the server side:

- A browser upload stops when the tab closes. The phone keeps a stopped upload and its **Retry**
  resumes it.
- Uploads nobody completes are aborted, and their items deleted, by the hourly sweep 24 hours after
  they started. The log line `media sweep done` counts them (`expired_uploads`).
- Every browser upload failing at the first part with "the storage server hid the part's ETag"
  means the bucket's CORS doesn't expose `ETag`. A CSP error in the browser console means the
  content domain doesn't match the URLs the bucket signs. See `deploy/README.md`, "Media bucket
  and content domain".

## Media stuck in "Processing" or "Importing"

1. **Is a media worker running?** `kubectl get deploy -l app.kubernetes.io/component=media-worker`.
   Without one, jobs wait in the queue; they run once it is back.
2. **What is the job doing?** Every item has one `process_media` or `import_media` job:

   ```sql
   SELECT id, kind, state, attempt, max_attempts, attempted_at, scheduled_at,
          errors -> -1 ->> 'error' AS last_error
   FROM river_job
   WHERE queue = 'media' AND args ->> 'media_id' = 'med_…'
   ORDER BY id DESC;
   ```

   | `state` | Meaning |
   |---|---|
   | `available` | Waiting for a worker. Many waiting: add replicas (`mediaWorker.replicas`) |
   | `running` | Converting. A long 4K video takes minutes per rendition; jobs time out after 6 hours |
   | `retryable` | Failed and will run again at `scheduled_at`. `last_error` says why |
   | `discarded` | Gave up after 5 attempts; the item is `failed` with `internal` |

3. **Common `last_error`s:**
   - **Storage errors** (`storage: …`): the worker can't reach the bucket or lacks a permission
     (see the list in `deploy/README.md`).
   - **`no space left on device`**: `mediaWorker.workDirSize` is smaller than the file and its
     renditions need.
   - **OOMKilled pods**: raise `mediaWorker.resources.limits.memory`, or keep
     `mediaWorker.concurrency` at 1.

A job cut short by a rollout or a lost node is picked up again by another pod (River rescues jobs
stuck `running`).

## Media that failed

`error` is the reason, shown to customers in both apps:

| `error` | Meaning | What to tell the customer |
|---|---|---|
| `unsupported_type` | Not a JPEG, PNG, WebP, GIF, MP4/MOV or WebM/MKV, or a codec ffmpeg can't read | Export it as MP4 (H.264) or JPEG and upload again |
| `too_large` | Over 4 GiB, over 16K × 16K pixels, or over 4 hours | Shorten or downscale it |
| `unreadable` | ffprobe couldn't make sense of it: truncated or damaged | Upload it again from the original |
| `infected` | ClamAV flagged it | Don't retry. The file is deleted |
| `fetch_failed` | An imported link answered an error, was too large, or wasn't a public address | Check the link opens in a private window, or upload the file |
| `internal` | Failed 5 times for another reason | Look at the job's errors (above); after fixing the cause, the customer uploads again |

## Screens not showing new media

- **Is the item `ready`?** Only ready media reaches a manifest.
- **The screen's journal:** `journalctl -u nexiqd | grep -i asset`.
- **A 403 or 404 from `/v1/device/assets/<sha256>`** means the rendition isn't in the screen's
  organization, or the item was deleted.
- **A checksum mismatch** is logged and the file downloaded again. If it repeats, the CDN is
  altering the response (compression, image optimisation): turn that off for the content domain.
- **`playback.software_decode` events** mean a screen is decoding video on the CPU, because its
  board has no decoder for the rendition it got. Check the board name the screen reports: `rpi5*`
  gets HEVC, every other board H.264.
