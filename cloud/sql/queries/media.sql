-- name: ListMedia :many
SELECT * FROM media_assets
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: LockMedia :one
SELECT * FROM media_assets WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GetMedia :one
SELECT * FROM media_assets WHERE org_id = @org_id AND id = @id;

-- name: MediaByIDs :many
SELECT * FROM media_assets WHERE org_id = @org_id AND id = ANY(@ids::text[]);

-- name: InsertMedia :one
INSERT INTO media_assets (org_id, id, name, kind, url, size, tags, folder_id, status, content_type, created_by)
VALUES (@org_id, @id, @name, @kind, @url, @size, @tags, sqlc.narg(folder_id), @status,
        sqlc.narg(content_type), sqlc.narg(created_by))
RETURNING *;

-- name: SetMediaStatus :one
UPDATE media_assets SET status = @status, error = sqlc.narg(error), version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: UpdateMedia :one
UPDATE media_assets SET name = @name, tags = @tags, folder_id = sqlc.narg(folder_id),
    version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: DeleteMedia :execrows
DELETE FROM media_assets WHERE org_id = @org_id AND id = @id;

-- The published playlists and layouts that show an asset: deleting it
-- would blank them on screens, though no working copy names it any more.
-- name: PublishedPlaylistsUsingMedia :many
SELECT name FROM playlists
 WHERE org_id = @org_id AND published->'items' @> jsonb_build_array(jsonb_build_object('asset_id', @media_id::text));

-- name: PublishedLayoutsUsingMedia :many
SELECT name FROM layouts
 WHERE org_id = @org_id AND published->'zones' @> jsonb_build_array(jsonb_build_object('media_id', @media_id::text));

-- ── Renditions and storage ─────────────────────────────────────────────

-- name: RenditionsForMedia :many
SELECT * FROM media_renditions
WHERE org_id = @org_id AND media_id = ANY(@media_ids::text[])
ORDER BY media_id, profile;

-- What an organization keeps in storage, and what it is uploading now.
-- name: OrgStorageBytes :one
SELECT ((SELECT COALESCE(SUM(size), 0) FROM media_renditions r WHERE r.org_id = @org_id)
      + (SELECT COALESCE(SUM(size), 0) FROM media_uploads u WHERE u.org_id = @org_id))::bigint AS bytes;

-- ── Uploads ─────────────────────────────────────────────────────────────

-- name: InsertMediaUpload :one
INSERT INTO media_uploads (org_id, id, media_id, s3_upload_id, object_key, size, part_size, content_type, created_by, expires_at)
VALUES (@org_id, @id, @media_id, @s3_upload_id, @object_key, @size, @part_size, @content_type, sqlc.narg(created_by), @expires_at)
RETURNING *;

-- name: GetMediaUpload :one
SELECT * FROM media_uploads WHERE org_id = @org_id AND id = @id;

-- name: LockMediaUpload :one
SELECT * FROM media_uploads WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: DeleteMediaUpload :execrows
DELETE FROM media_uploads WHERE org_id = @org_id AND id = @id;

-- name: UploadsForMedia :many
SELECT * FROM media_uploads WHERE org_id = @org_id AND media_id = @media_id;

-- ── The media worker ────────────────────────────────────────────────────

-- name: DeleteRenditions :exec
DELETE FROM media_renditions WHERE org_id = @org_id AND media_id = @media_id;

-- name: InsertRendition :exec
INSERT INTO media_renditions (org_id, media_id, profile, sha256, size, content_type, width, height)
VALUES (@org_id, @media_id, @profile, @sha256, @size, @content_type, sqlc.narg(width), sqlc.narg(height));

-- name: MarkMediaReady :one
UPDATE media_assets
   SET status = 'ready', error = NULL, kind = @kind, sha256 = @sha256, content_type = @content_type,
       size = @size, width = @width, height = @height, duration_ms = sqlc.narg(duration_ms),
       thumb_sha256 = sqlc.narg(thumb_sha256), version = version + 1, updated_at = now()
 WHERE org_id = @org_id AND id = @id
RETURNING *;

-- A failure is recorded; a row from before P8 keeps its status (screens
-- still show it from its URL) and only notes why its import failed.
-- name: MarkMediaFailed :exec
UPDATE media_assets
   SET status = CASE WHEN sha256 IS NULL AND url <> '' AND status = 'ready' THEN status ELSE 'failed' END,
       error = @error, version = version + 1, updated_at = now()
 WHERE org_id = @org_id AND id = @id;

-- Rows from before P8 still served from their URL, oldest first.
-- name: LegacyMedia :many
SELECT org_id, id FROM media_assets
 WHERE sha256 IS NULL AND url <> '' AND status = 'ready' AND error IS NULL
 ORDER BY created_at
 LIMIT @lim;

-- name: ExpiredUploads :many
SELECT * FROM media_uploads WHERE expires_at < now() ORDER BY expires_at LIMIT @lim;

-- Every stored file an organization's rows name.
-- name: ReferencedMedia :many
SELECT r.sha256::text AS sha256 FROM media_renditions r WHERE r.org_id = @org_id
UNION
SELECT m.thumb_sha256::text FROM media_assets m WHERE m.org_id = @org_id AND m.thumb_sha256 IS NOT NULL;

-- ── Delivery ────────────────────────────────────────────────────────────

-- A stored file of the organization, by checksum: what a screen may fetch.
-- name: RenditionBySHA :one
SELECT * FROM media_renditions WHERE org_id = @org_id AND sha256 = @sha256 LIMIT 1;
