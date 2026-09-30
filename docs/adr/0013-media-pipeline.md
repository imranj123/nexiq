# 0013 — Media pipeline: direct uploads, a worker that converts for each board, delivery by checksum

Status: Accepted · Date: 2026-09-27

## Context

Before P8 a media item was a URL:

- **Uploads.** The admin sent files inline as `data:` URLs, capped at 12 MB. The phone sent images the
  same way and videos as a local `file://` path the cloud could never fetch.
- **Links.** Media added by link stayed on its origin, so screens depended on someone else's server
  forever.
- **Checks.** Nothing looked at what a file was, so a screen could be sent anything.
- **Video.** No screen could play video: the player had no video engine, and a phone's 4K HEVC or
  60 fps H.264 is more than a Pi 3 or 4 can decode in hardware.

The product promise is that a 1 GB video uploaded from a phone plays offline on a Pi 4.

## Decision

**Storage.** An S3-compatible bucket (`internal/storage`, aws-sdk-go-v2) holds everything, under
content-addressed keys:

| Key | What |
|---|---|
| `uploads/<org>/<upload>` | an upload in progress, deleted once processed |
| `media/<org>/<sha256>` | originals and renditions, named by checksum |
| `thumbs/<org>/<sha256>.jpg` | thumbnails |

The SDK computes checksums only when S3 requires them, because S3-compatible servers disagree about
the rest and a browser can't compute them for a presigned URL.

**Uploads go straight to the bucket.** `POST /v1/media/uploads` checks the organization's storage
quota and opens a multipart upload.

- **Parts.** Parts are 8 MiB (doubled until a file fits in 10,000 parts; at most 4 GiB). Signed part
  URLs are handed out 100 at a time and last an hour.
- **Clients.** The browser (XHR, for progress) and the phone (reading parts from disk with
  `expo-file-system`) send four parts at a time, retry each, and sign again when a URL expires.
- **Completing.** `complete` compares each part's size and ETag with what the client reports before
  S3 assembles the file, then queues the worker.
- **Abandoned uploads** expire after 24 hours; the hourly sweep aborts them.

**Links are imported once.** `POST /v1/media` with a URL queues `import_media`.

- **SSRF.** The fetcher dials only public addresses, checked on the address actually dialed, for
  every redirect, and never through an environment proxy.
- **Legacy media.** Rows from before P8 (links and `data:` URLs) are imported by the same job,
  queued by the sweep.

**The media worker** (`nexiq-cloud media-worker`, image `nexiq-media-worker` with ffmpeg) runs the
`media` River queue, in its own Deployment so ffmpeg never starves the API. For each file it:

1. **Stores the original.** It streams the original through sha256.
2. **Scans.** Optionally, with ClamAV (`NEXIQ_CLAMAV_ADDR`, clamd `INSTREAM`).
3. **Identifies.** `http.DetectContentType`, then ffprobe, with demuxers limited to PNG, JPEG, WebP,
   GIF, MOV/MP4 and Matroska/WebM and the file protocol only. Work files have no extension, so no
   other demuxer can be chosen by name.
4. **Enforces limits.** At most 16K × 16K pixels and 4 hours.
5. **Makes renditions** for screens:

   | Profile | For | Output |
   |---|---|---|
   | `image` | every board | the image, or a ≤3840×2160 JPEG/PNG when larger |
   | `h264` | Pi 3, Zero 2 W, Pi 4 | H.264 High 4.1, ≤1080p30 |
   | `hevc` | Pi 5 | HEVC Main (`hvc1`), ≤2160p60 |

   Portrait videos keep their orientation within the same pixel budget. Every video also gets a
   480 px thumbnail at 1 s.

A file the pipeline refuses fails with a reason: `unsupported_type`, `too_large`, `unreadable`,
`infected`, `fetch_failed`. Anything else is retried (5 attempts), then fails as `internal`. The
status goes `uploading`/`importing` → `processing` → `ready` | `failed`.

**Delivery is by checksum.** A manifest asset carries `sha256`, `size` and a relative URL,
`/v1/device/assets/<sha256>`, for the rendition the board plays (`rpi5*` gets `hevc`, other boards
`h264`).

- **Serving.** The gateway checks that the device's organization owns that rendition, then answers
  302 to a 10-minute presigned GET. The bucket or CDN serves the bytes, with `Range`.
- **The daemon's cache** is named by checksum and verified before a file is kept. Downloads resume
  from a `.part` file. Files the manifest names are pinned; others are evicted least recently used
  within a budget.
- **Tokens.** The device's token goes only to the cloud origin: a redirect elsewhere drops it.

**Playback.** The OS carries GStreamer (V4L2 stateful and stateless decoders, libav as the fallback)
and flutter-pi's video plugin. The player plays the cached file. When the manifest has video its
board has no hardware decoder for, nexiqd reports `playback.software_decode` once a boot.

**The content domain.** Presigned URLs point at `NEXIQ_S3_PUBLIC_ENDPOINT`:

- **Its own domain.** It is a separate registrable domain behind a CDN (production:
  `content.nexiq-usercontent.net`), never a host under the console's domain. A hostile upload served
  from there can't read the console's cookies or run as its origin.
- **The console's policy.** `img-src`, `media-src` and `connect-src` allow that origin and nothing
  else outside `'self'`. The origin is taken from a presigned URL, so path-style, virtual-host and
  AWS addressing all come out right.
- **Links expire.** The console's viewing and thumbnail links are signed for an hour and screens'
  for 10 minutes, so a leaked link stops working on its own.

**Quotas.** Each plan has a storage allowance (standard 20 GiB, pro 200 GiB, enterprise 2 TiB).
`organizations.storage_quota_bytes` overrides it per organization. Stored renditions plus
in-progress uploads count against it, and an upload that would pass it is refused with 413
`quota_exceeded`.

## Consequences

- **Storage cost.** Every video is stored three times (original, H.264, HEVC). The original is kept
  so renditions can be remade when profiles change.
- **Processing time and CPU.** A long 4K video takes minutes of CPU per rendition.
  `NEXIQ_MEDIA_CONCURRENCY` and the media worker's replicas bound it, and jobs time out after
  6 hours.
- **Infrastructure the chart doesn't create** (`deploy/README.md`):
  - the bucket, CORS for browser uploads, and a lifecycle rule for incomplete multipart uploads;
  - the CDN and the content domain.
- **Frozen legacy links.** Legacy media shows its original link until the sweep imports it. A link
  that has since died fails as `fetch_failed` and must be uploaded again.
- **Deduplication and deletes.** Content addressing deduplicates within an organization, never
  across organizations. A file is deleted only when no row names it and it is a day old, because
  the worker writes files before the rows that name them.
- **Still to verify on hardware** (`os/tests/hardware-checklist.md`, checks 21–24): decoders per
  board, a 1 GB video offline, and a 24-hour soak.
