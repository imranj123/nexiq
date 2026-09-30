# P8 — Media & playback

Master plan: phase P8. Goal: a 1 GB video uploaded from the phone plays offline on a Pi 4.

## Context (what exists after P7)

- **Media records.** Media is a row in `media_assets` with a `url`: a web link, or the whole file as a
  base64 `data:` URL. The admin caps those at 12 MB; mobile reads files as base64. There is no object
  storage client, although compose already runs an S3 server (RustFS).
- **Manifest.** The manifest sends each asset's URL as stored, with `sha256: null`. `nexiqd`'s cache
  (`internal/assets`) keys files by URL and checksum. It downloads without resume, keeps only what
  the current manifest names, and can't authenticate to the cloud.
- **Player.** It shows images with `Image.network` from the daemon's loopback asset route, and has no
  video. flutter-pi is built without its GStreamer plugin, and the OS has no GStreamer.
- **CSP.** The admin allows `img-src https:` and `media-src https:` everywhere. No content domain is
  set up yet.

## Decisions

| Topic | Decision |
|---|---|
| Web links | **Imported once**, answered by the user. The worker downloads the URL (SSRF-guarded, size-capped) and stores it like an upload. Screens only fetch our own content-addressed copies. Existing `data:` and URL media are migrated the same way |
| Renditions | **H.264 + HEVC**, answered by the user. H.264 High (≤1080p30, AAC, `+faststart`) for Pi 3, Zero 2 W and Pi 4, which have hardware H.264 decode. HEVC Main (up to 2160p, source resolution capped) for Pi 5, which has no H.264 decoder. The cloud picks the rendition per device from its board |
| Scanning | **Optional ClamAV**, answered by the user. The worker streams the original to `clamd` (INSTREAM) when `NEXIQ_CLAMAV_ADDR` is set; off by default. MIME sniffing against an allow-list, and re-encoding, always run |
| S3 client | `aws-sdk-go-v2` (`service/s3` plus its presign client): S3-compatible (RustFS, MinIO, R2, GCS interop), with presigned `UploadPart`/`GetObject`. `gofakes3` stands in for S3 in Go tests |
| Object keys | Uploads are staged at `uploads/<org>/<upload>`. Stored objects are content-addressed at `media/<org>/<sha256>` (original, image derivative, renditions); thumbnails at `thumbs/<org>/<sha256>.jpg`. Keys are org-scoped: identical bytes in two orgs are two objects, so nothing is shared across tenants |
| Uploads | Presigned multipart from the client straight to storage. Parts are 8–64 MiB (at most 10,000). The API creates the upload and signs part URLs in batches; complete checks the parts' sizes against the declared size. An upload expires after 24 h (a maintenance job aborts it). The cap is 4 GiB a file, the daemon's `MaxBytes` |
| Quota | Storage bytes per plan (`features` gains limits), with `organizations.storage_quota_bytes` as the platform override. The check happens when an upload or import starts (413 `quota_exceeded`) and counts originals plus renditions. P9 wires this to billing |
| Processing | River queue `media`, in a separate process (`nexiq-cloud media-worker`, image `nexiq-media-worker` with ffmpeg), so ffmpeg never starves the API. Steps: stream the original while computing sha256 and size; sniff with `http.DetectContentType` then ffprobe; allow-list (JPEG, PNG, WebP, GIF as a still; MP4, MOV, WebM, MKV). Images get a ≤3840×2160 JPEG/PNG display derivative when larger, or stay as-is. Videos get both renditions plus a thumbnail at 1 s. Status goes `uploading` → `processing` → `ready` \| `failed` (with an error code) |
| Delivery | Manifest assets carry `sha256` and `size`, and a stable `url` of `https://devices.<d>/v1/device/assets/<sha256>`, so the etag doesn't churn. Only `ready` media appear, and a media item turning `ready` notifies the screens showing it. The device endpoint takes the access token, checks the device's org holds that object, and answers 302 to a presigned GET (10 min) on the **public storage endpoint**, the content domain or CDN. S3 honours Range, so downloads resume |
| Content domain | `NEXIQ_S3_PUBLIC_ENDPOINT` is what presigned URLs point at: a separate registrable domain, fronted by a CDN in production, never `*.nexiq.app`. The admin CSP narrows `img-src`/`media-src` to `'self'`, that origin, `data:` and `blob:` |
| Daemon cache | Content-addressed: files named by sha256, verified on write. Resumable (`.part` plus Range). The bearer token goes only to the cloud's own origin; Go drops it on cross-host redirects. Everything the manifest names is pinned; the rest is kept LRU within a budget (default 70% of `/data`'s free space at start, `NEXIQ_CACHE_MAX_BYTES`). Leftovers and corrupt files are removed at start |
| Player video | flutter-pi's GStreamer video plugin (`BUILD_GSTREAMER_VIDEO_PLAYER_PLUGIN=ON`), used through `video_player` with `flutterpi_gstreamer_video_player`. The OS gains GStreamer core, base and good (v4l2 stateful decoders), plus libav for the software fallback. A video item plays to its end (or its duration if one is set), and the next item preloads. nexiqd reports whether the board has a hardware decoder for the rendition's codec (`metrics.decoder`), and sends a `playback.software_decode` event if not |

## Tasks (one commit each, pushed after each; CI green throughout)

- [x] **0. Task plan.** This file.
- [x] **1. Storage foundation.**
  - Status:
    - The storage package is concrete (`storage.Store`, with `storagetest` over gofakes3), not an
      interface: one S3 dialect covers every provider.
    - Readiness does **not** wait for the bucket. An S3 blip must not take the API out of the load
      balancer; uploads fail visibly instead.
    - In development the cloud creates the bucket, with CORS, at start.
    - Columns use `thumb_sha256` rather than `thumb_key`. The source URL stays in `url`. Rows from
      before P8 stay `ready` with no sha256 and keep being served from their URL until the import
      has stored them.
  - `cloud/internal/storage`: an interface plus an S3 implementation: multipart create, presign part,
    complete and abort; head; get as a stream or a range; put; server-side copy; delete; presigned
    GET on the public endpoint.
  - Config `NEXIQ_S3_{ENDPOINT,PUBLIC_ENDPOINT,REGION,BUCKET,ACCESS_KEY,SECRET_KEY(_FILE),PATH_STYLE}`,
    and `/readyz` checks the bucket.
  - Migration `00018_media_pipeline.sql`:
    - `media_assets` gains `status`, `error`, `sha256`, `content_type`, `bytes`, `width`, `height`,
      `duration_ms`, `source_url`, `thumb_key`;
    - new `media_renditions (org, media, profile, codec, sha256, size, width, height)`;
    - new `media_uploads (org, id, media, s3 upload id, key, size, part_size, expires_at, created_by)`;
    - `organizations.storage_quota_bytes`;
    - RLS and composite FKs on all of it.
  - Also: sqlc; the compose bucket init; chart values and ExternalSecret keys.
  - Tests against gofakes3.
- [x] **2. Upload and import API.**
  - Status:
    - Imports are `POST /v1/media {url}` itself, with no separate `/imports` route. Any URL
      (https, http, or an old app build's `data:`) creates an item in `importing` and enqueues
      `import_media`; `ftp:`, `file:` and `javascript:` are refused.
    - Uploads: `create-media-upload` (quota → 413 `quota_exceeded`; 8 MiB parts, 100 URLs a call),
      `sign-media-upload-parts`, `complete-media-upload` and `abort-media-upload`, all editor+.
    - Completing checks each part's size and ETag against storage (400 `upload_incomplete` names
      the part). It sets `processing` and enqueues `process_media` in the same transaction, and
      is idempotent after a completion the database missed.
    - The media DTO gains `status`, `error`, `renditions`, dimensions, `sha256` and a presigned
      `thumbnail_url`. `url` becomes a presigned link once stored. Deleting media aborts any
      upload still in flight.
    - `jobs.Queue` generalises the insert-only client (`media` queue args live in the jobs
      package).
    - Moved to task 3, where the worker has storage: aborting expired uploads, and sweeping
      unreferenced objects.
  - Routes:
    - `POST /v1/media/uploads {name, size, content_type, folder_id?}` returns
      `{upload_id, media, part_size, parts[{n,url}], expires_at}`;
    - `POST /v1/media/uploads/{id}/parts {from,to}` signs more parts;
    - `POST …/complete {parts[{n,etag}]}` and `DELETE …` to abort;
    - `POST /v1/media/imports {url, name?, folder_id?}`.
  - The media DTO gains `status`, `error`, `thumbnail_url` (presigned), `width`/`height`/`duration_ms`
    and `renditions`.
  - `url` is no longer accepted on create; patching a stored item changes only its name, tags and
    folder.
  - Quota, the authz matrix, audit, a regenerated spec and TS clients.
  - Maintenance aborts expired uploads, and a GC job deletes objects no row references.
- [x] **3. Media worker.**
  - Status:
    - `internal/media` runs ffprobe and ffmpeg with `-protocol_whitelist file` and a demuxer
      allow-list (png/jpeg/webp pipes, gif, mov, matroska).
      - Work files never carry an extension, so no name can select `image2`, and outputs name
        their muxer.
      - Playlists (HLS, ffconcat) are refused. 16K pixels and 4 h are the ceilings.
    - Renditions:
      - H.264 High 4.1 up to 1080p30, and HEVC Main (`hvc1`) up to 2160p60. A portrait source
        gets the box turned.
      - Images over 3840×2160, and GIFs, become a JPEG (a PNG if transparent); anything else is
        shown as uploaded, from the original's own object.
      - A 480-px JPEG thumbnail for every item.
    - `Fetcher` checks every dialed address, redirects included, and ignores environment
      proxies. It decodes `data:` URLs. `Scanner` speaks clamd INSTREAM.
    - `jobs`: `process_media` (carries the upload's key), `import_media`, and an hourly
      `media_sweep` on the `media` queue.
      - The sweep aborts expired uploads, queues imports of rows from before P8, and deletes
        files unnamed for 24 h.
      - A refusal fails the item at once; other errors retry, and fail it as `internal` on the
        last attempt. A row from before P8 keeps being shown when its import fails.
      - Both River clients declare every periodic job, because the leader may be either.
    - `nexiq-cloud media-worker` (`all` includes it where ffmpeg is installed), with config
      `NEXIQ_MEDIA_{CONCURRENCY,WORK_DIR,IMPORT_PRIVATE}` and `NEXIQ_CLAMAV_ADDR`.
    - Packaging:
      - Dockerfile target `media-worker` (Debian slim with ffmpeg, uid 65532).
      - `images.yml` builds and signs `nexiq-media-worker`, and `release.yml` retags it.
      - `deploy.yml` pins its digest and checks it against staging for production.
      - Chart: a `mediaWorker` Deployment and PDB (10 GiB scratch), off in the kind smoke
        test.
      - A compose service, and ffmpeg in the CI cloud job.
  - `internal/media`: probe, sniff, allow-list, ClamAV client, image derivative, the two video
    renditions, thumbnail, SSRF-safe fetch for imports.
  - A River `media` queue with the jobs `ProcessMedia` and `ImportMedia`, plus `MigrateInlineMedia`
    (a one-shot over existing rows).
  - `nexiq-cloud media-worker`; a `media-worker` Dockerfile target (ffmpeg); `images.yml` builds
    `nexiq-media-worker`; a chart Deployment with its PDB and resources.
  - Tests use fixture media generated by ffmpeg (skipped without it; CI installs ffmpeg).
- [x] **4. Delivery.**
  - Status:
    - The manifest builder chooses by board: `rpi5*` gets HEVC, everything else H.264, and an
      image gets its `image` rendition.
      - Each asset carries `sha256`, the rendition's `size` and a **relative**
        `url` of `/v1/device/assets/<sha256>`, so the etag never depends on a host or a
        signature.
      - Items still uploading, importing or processing, and failed ones, are left out.
      - Rows from before P8 keep their absolute URL until imported.
    - `devicegw.ServeAsset`: bearer token, a checksum of the device's own org (404 otherwise), 302
      to a 10-minute presigned GET on the public endpoint.
    - Media turning ready calls the manifest notifier (`PushOrg`).
    - A cross-process e2e (`internal/app/media_e2e_test.go`) runs the API, gateway and media worker
      against gofakes3: upload → ready → publish → manifest → download via 302 matches the bytes.
    - `protocol/README` documents delivery. The schema already allowed relative URLs, so it is
      unchanged.
  - The manifest builds its assets from ready media, choosing the rendition by board, with sha256,
    size and a device URL.
  - `GET /v1/device/assets/{sha256}` on the gateway role: 401, 404 outside the org, else a 302 to the
    presigned URL.
  - The notifier fires when media turns ready.
  - devicewire: `sha256` becomes required for new manifests (schema, fixtures, `protocol/README`).
  - e2e: upload, then processing, then a manifest with sha256, then a device fetch through the 302.
- [x] **5. Daemon cache v2.**
  - Status:
    - Files are named by SHA-256, or `u-<hash of URL>` for media from before P8.
    - A download is kept only when its checksum matches. It resumes from `<name>.part` with
      `Range`: a corrupt partial is dropped and started over, and a 416 lets the checksum decide.
    - Relative URLs resolve against the cloud origin with the bearer token. A redirect that leaves
      that exact origin strips the token. Go's own rule would keep it for the same host on another
      port, and a test caught that.
    - Everything the manifest names is pinned. The rest is trimmed least recently used first
      within `NEXIQ_CACHE_MAX_BYTES`, by default 70% of the data partition's free space at start
      plus the cache itself.
    - Stray, empty and badly named files are removed at start.
    - `sysinfo.HardwareDecoders` reads V4L2 names (`bcm2835-codec-decode` → h264, `*hevc*` →
      hevc). The agent sends `playback.software_decode` once a boot when the manifest has video
      its board (by the cloud's rule: rpi5 → hevc) has no decoder for.
    - Daemon coverage is 82.0%.
  - Content-addressed, resumable, with bearer only to the cloud origin, LRU with pins, verification,
    start-up cleanup, and traversal-safe.
  - Decoder capability from `/dev/video*` names in metrics, and the software-decode event.
  - Tests: resume, corruption, eviction order, pins, a redirect not leaking the token, traversal.
- [x] **6. OS and player video.**
  - Status:
    - OS: GStreamer (base playback, typefind, app, videoconvertscale and audio; good isomp4,
      v4l2 and autodetect; bad videoparsers and v4l2codecs; libav for software decode) and
      flutter-pi's GStreamer video and audio plugins, built by the prebuilt-engine
      `nexiq-flutter-pi` too. `os/tests/defconfigs.sh` now requires them. The rootfs budget is
      re-checked by the image build on the runner (the 1 GiB slots leave room).
    - nexiqd adds `path` (the cached file) to each program asset, so video plays from the file.
    - Player: `video_player` with `flutterpi_gstreamer_video_player` registered on Linux.
      `VideoSlide` plays the item to its end (the playlist duration only arms a four-hour
      safety timer) and a one-item playlist starts it again. A video that cannot play is
      recorded with outcome `error` in proof of play and skipped.
    - Not done: preloading the next video. Files are local, so start-up is short; revisit if the
      hardware checks show a gap.
    - Tests: a fake `VideoPlayerPlatform` covers the cached file vs the daemon URL, the end, an
      error, a replaying one-item playlist, and a failure skipped with its pop.
    - Hardware checklist: checks 21–24 (decoders, hardware playback, a 1 GB file offline, the
      24 h soak).
  - OS: the GStreamer packages, the flutter-pi plugin enabled, the rootfs budget re-checked.
  - Player:
    - a `VideoSlide` over an injectable controller factory, with playback that runs to the end and
      preloads the next item;
    - pop durations from real playback;
    - an error falls back to the next item and posts an event.
  - Tests with a fake controller.
  - The hardware checklist gains video checks: decode per board, a 1 GB file, and the 24 h soak.
- [x] **7. Clients.**
  - Status:
    - Admin: `upload.ts` sends parts to presigned URLs, four at a time over XHR (for progress),
      retrying each and signing it again on 400/403; a failure or cancel aborts the upload. The
      uploads live in a console-wide store (`upload-store.ts`) with a tray that shows progress,
      cancel, retry and dismiss, and warns before leaving the page. The add dialog takes files
      (a drop zone, several at once) or a link to import once. Cards show state, why an item
      failed, the worker's thumbnail and a video's length; a ready item opens a preview with the
      renditions screens get. The list polls every 3 s while anything is on its way.
    - CSP: `img-src`, `media-src` and `connect-src` allow only `'self'`, `data:`/`blob:` and the
      bucket's origin, which `storage.Store.Origin()` takes from a presigned URL.
    - Mobile: `MediaUpload` reads each part from disk (`expo-file-system` `FileHandle`) and PUTs
      it, four at a time; no base64. A stopped upload is kept and Retry resumes it with only the
      missing parts. The library snackbar shows the percentage, items show their state, videos
      their thumbnail, and the list polls while anything is processing. The layout editor's
      zone upload uses it too.
    - Tests: vitest (the engine, and the page with MSW), jest (the engine: concurrency, retry,
      re-signing, resume, cancel), and Playwright `media.spec.ts`: a PNG goes from the browser to
      an in-memory S3 (`fakes3`, started by `e2e/serve.sh`) and through the real media worker
      under the production CSP. CI's e2e job installs ffmpeg for it.
  - Admin:
    - a multipart uploader (4 parts in flight, per-part retry, progress, cancel) and a drop zone;
    - import from URL;
    - status badges, thumbnails, video preview;
    - the CSP narrowed to the content origin.
  - Mobile: uploads from the picked file's URI in parts with `expo-file-system` (no base64), with
    progress, retry and resume within a session; status and thumbnails.
  - Vitest and MSW, jest, and a Playwright upload spec.
- [x] **8. Docs and wrap-up.**
  - Status: ADR 0013; `deploy/README.md` "Media bucket and content domain" (bucket values,
    credentials and permissions, the content domain and CDN, CORS, the lifecycle rule, the media
    worker's sizing); runbooks `media-processing.md` and `storage-quota.md`; the master plan's
    resume point.
  - ADR 0013 (media pipeline, content domain, renditions).
  - The deploy README: bucket, lifecycle rule for incomplete multipart uploads, CDN, content domain,
    CORS for browser uploads.
  - Runbooks: a stuck processing job, quota.
  - The plan status, and the master plan resume point.

## Verification

- **Here:**
  - cloud: race tests (gofakes3; ffmpeg installed from apt), lint, spec drift;
  - daemon: tests with the 70% gate;
  - player: `flutter analyze` and `flutter test`;
  - admin and mobile: tests;
  - `os/tests/run-all.sh`.
- **CI:** ffmpeg in the cloud job; the media-worker image with Trivy.
- **Runner and hardware:** GStreamer in the image, and video decode on each board (hardware
  checklist), including the 1 GB-video-offline done-criterion and the 24 h soak on a Pi 4.

## Status (2026-09-27)

P8 is complete in code and CI. What remains needs hardware or infrastructure:

- **Hardware.** Checklist checks 21–24 (decoders per board, hardware playback, a 1 GB video
  offline on a Pi 4, the 24-hour soak) need the runner's images and boards. The done-criterion is
  met in software end to end: the Go e2e runs upload → worker → manifest → device fetch through
  the 302, the daemon's cache resumes and verifies, the player plays from the cached file, and
  Playwright uploads through the browser under the production CSP.
- **Infrastructure.** The bucket, CORS, the lifecycle rule, the CDN and the content domain for
  each environment (`deploy/README.md`).
- **Deferred.** Preloading the next video in the player; a platform-console control for the
  storage override (SQL for now, `docs/runbooks/storage-quota.md`); storage usage in the org
  console (P9, with billing).
