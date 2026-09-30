-- name: ListLayouts :many
SELECT * FROM layouts
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: CountLayouts :one
SELECT count(*) FROM layouts WHERE org_id = @org_id;

-- name: ListLayoutZones :many
SELECT * FROM layout_zones
WHERE org_id = @org_id AND layout_id = ANY(@layout_ids::text[])
ORDER BY layout_id, position;

-- name: LockLayout :one
SELECT * FROM layouts WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GetLayout :one
SELECT * FROM layouts WHERE org_id = @org_id AND id = @id;

-- name: InsertLayout :one
INSERT INTO layouts (org_id, id, name, template, is_template)
VALUES (@org_id, @id, @name, @template, @is_template)
RETURNING *;

-- name: UpdateLayout :one
UPDATE layouts SET name = @name, template = @template, version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: PublishLayout :one
UPDATE layouts SET status = 'published', published = @published, published_version = version,
    published_at = now(), updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: DeleteLayoutZones :exec
DELETE FROM layout_zones WHERE org_id = @org_id AND layout_id = @layout_id;

-- name: InsertLayoutZones :exec
INSERT INTO layout_zones (org_id, layout_id, id, position, name, x, y, w, h, zone_type, fit_mode,
                          playlist_id, media_id, widget_id, background_color, z_index)
SELECT @org_id, @layout_id, z.id, z.position, z.name, z.x, z.y, z.w, z.h, z.zone_type, z.fit_mode,
       NULLIF(z.playlist_id, ''), NULLIF(z.media_id, ''), NULLIF(z.widget_id, ''), z.background_color, z.z_index
FROM (SELECT unnest(@ids::text[]) AS id, unnest(@positions::int[]) AS position, unnest(@names::text[]) AS name,
             unnest(@xs::float8[]) AS x, unnest(@ys::float8[]) AS y, unnest(@ws::float8[]) AS w,
             unnest(@hs::float8[]) AS h, unnest(@zone_types::text[]) AS zone_type,
             unnest(@fit_modes::text[]) AS fit_mode, unnest(@playlist_ids::text[]) AS playlist_id,
             unnest(@media_ids::text[]) AS media_id, unnest(@widget_ids::text[]) AS widget_id,
             unnest(@background_colors::text[]) AS background_color, unnest(@z_indexes::int[]) AS z_index) AS z;

-- name: DeleteLayout :execrows
DELETE FROM layouts WHERE org_id = @org_id AND id = @id;

-- name: PublishedLayout :one
SELECT id, name, published FROM layouts WHERE org_id = @org_id AND id = @id AND published IS NOT NULL;

-- The published layouts whose zones show id as field (playlist_id,
-- media_id or widget_id): the ones to push again when it changes.
-- name: PublishedLayoutsShowing :many
SELECT id FROM layouts
 WHERE org_id = @org_id AND published->'zones' @> jsonb_build_array(jsonb_build_object(@field::text, @ref::text));
