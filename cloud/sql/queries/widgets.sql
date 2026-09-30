-- name: ListWidgets :many
SELECT * FROM widgets
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: LockWidget :one
SELECT * FROM widgets WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GetWidget :one
SELECT * FROM widgets WHERE org_id = @org_id AND id = @id;

-- name: WidgetsByIDs :many
SELECT * FROM widgets WHERE org_id = @org_id AND id = ANY(@ids::text[]);

-- name: InsertWidget :one
INSERT INTO widgets (org_id, id, name, type, config) VALUES (@org_id, @id, @name, @type, @config) RETURNING *;

-- name: UpdateWidget :one
UPDATE widgets SET name = @name, type = @type, config = @config, version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: DeleteWidget :execrows
DELETE FROM widgets WHERE org_id = @org_id AND id = @id;

-- name: PublishedLayoutsUsingWidget :many
SELECT name::text FROM layouts
 WHERE org_id = @org_id AND published->'zones' @> jsonb_build_array(jsonb_build_object('widget_id', @widget_id::text));
