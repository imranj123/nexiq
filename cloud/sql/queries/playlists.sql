-- name: ListPlaylists :many
SELECT * FROM playlists
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: ListPlaylistItems :many
SELECT * FROM playlist_items
WHERE org_id = @org_id AND playlist_id = ANY(@playlist_ids::text[])
ORDER BY playlist_id, position;

-- name: LockPlaylist :one
SELECT * FROM playlists WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GetPlaylist :one
SELECT * FROM playlists WHERE org_id = @org_id AND id = @id;

-- name: InsertPlaylist :one
INSERT INTO playlists (org_id, id, name) VALUES (@org_id, @id, @name) RETURNING *;

-- name: UpdatePlaylist :one
UPDATE playlists SET name = @name, version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- Publishing snapshots the working copy; it changes what screens show, not
-- the playlist, so the version stays.
-- name: PublishPlaylist :one
UPDATE playlists SET status = 'published', published = @published, published_version = version,
    published_at = now(), updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: DeletePlaylistItems :exec
DELETE FROM playlist_items WHERE org_id = @org_id AND playlist_id = @playlist_id;

-- name: InsertPlaylistItems :exec
INSERT INTO playlist_items (org_id, playlist_id, position, item_id, asset_id, duration_sec, kind, layout)
SELECT @org_id, @playlist_id, i.position, i.item_id, NULLIF(i.asset_id, ''), i.duration_sec, i.kind,
       NULLIF(i.layout, 'null'::jsonb)
FROM (SELECT unnest(@positions::int[]) AS position, unnest(@item_ids::text[]) AS item_id,
             unnest(@asset_ids::text[]) AS asset_id, unnest(@durations::float8[]) AS duration_sec,
             unnest(@kinds::text[]) AS kind, unnest(@layouts::jsonb[]) AS layout) AS i;

-- name: DeletePlaylist :execrows
DELETE FROM playlists WHERE org_id = @org_id AND id = @id;

-- name: PublishedPlaylist :one
SELECT published FROM playlists WHERE org_id = @org_id AND id = @id AND published IS NOT NULL;

-- The published layouts whose zones show a playlist.
-- name: PublishedLayoutsUsingPlaylist :many
SELECT name::text FROM layouts
 WHERE org_id = @org_id AND published->'zones' @> jsonb_build_array(jsonb_build_object('playlist_id', @playlist_id::text));
