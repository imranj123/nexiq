-- name: ListWalls :many
SELECT * FROM walls
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: ListWallPanels :many
SELECT * FROM wall_panels
WHERE org_id = @org_id AND wall_id = ANY(@wall_ids::text[])
ORDER BY wall_id, row, col;

-- name: LockWall :one
SELECT * FROM walls WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GetWall :one
SELECT * FROM walls WHERE org_id = @org_id AND id = @id;

-- name: InsertWall :one
INSERT INTO walls (org_id, id, name, rows, cols, bezel_mm)
VALUES (@org_id, @id, @name, @rows, @cols, @bezel_mm)
RETURNING *;

-- name: UpdateWall :one
UPDATE walls SET name = @name, rows = @rows, cols = @cols, bezel_mm = @bezel_mm,
    version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: DeleteWallPanels :exec
DELETE FROM wall_panels WHERE org_id = @org_id AND wall_id = @wall_id;

-- name: InsertWallPanels :exec
INSERT INTO wall_panels (org_id, wall_id, row, col, device_id)
SELECT @org_id, @wall_id, p.row, p.col, NULLIF(p.device_id, '')
FROM (SELECT unnest(@rows::int[]) AS row, unnest(@cols::int[]) AS col,
             unnest(@device_ids::text[]) AS device_id) AS p;

-- name: DeleteWall :execrows
DELETE FROM walls WHERE org_id = @org_id AND id = @id;
