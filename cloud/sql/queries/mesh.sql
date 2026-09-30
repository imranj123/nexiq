-- name: ListMeshServers :many
SELECT * FROM mesh_servers
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: LockMeshServer :one
SELECT * FROM mesh_servers WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: InsertMeshServer :one
INSERT INTO mesh_servers (org_id, id, name, role, url, status)
VALUES (@org_id, @id, @name, @role, @url, @status)
RETURNING *;

-- name: SetMeshConsent :one
UPDATE mesh_servers SET consent = @consent, version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: DeleteMeshServer :execrows
DELETE FROM mesh_servers WHERE org_id = @org_id AND id = @id;
