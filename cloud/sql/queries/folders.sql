-- Queries run in a transaction that names the organization (store.Content),
-- so row-level security applies; each still filters on org_id itself.
-- Lists page by (updated_at, id), newest first; a nil after_at is the
-- first page. Updates replace the row (the API applies the patch) and bump
-- version; callers lock the row first (Lock*) to compare versions.

-- name: ListFolders :many
SELECT * FROM folders
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: LockFolder :one
SELECT * FROM folders WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GetFolder :one
SELECT * FROM folders WHERE org_id = @org_id AND id = @id;

-- name: InsertFolder :one
INSERT INTO folders (org_id, id, name) VALUES (@org_id, @id, @name) RETURNING *;

-- name: UpdateFolder :one
UPDATE folders SET name = @name, version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: DeleteFolder :execrows
DELETE FROM folders WHERE org_id = @org_id AND id = @id;
