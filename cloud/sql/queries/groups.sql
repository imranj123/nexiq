-- A screen is in at most one group: devices.group_id. A group's screens
-- are derived from it.

-- name: ListGroups :many
SELECT sqlc.embed(g),
       array(SELECT d.id FROM devices d WHERE d.org_id = g.org_id AND d.group_id = g.id ORDER BY d.id)::text[] AS device_ids
FROM device_groups g
WHERE g.org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (g.updated_at, g.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY g.updated_at DESC, g.id DESC
LIMIT @lim;

-- name: LockGroup :one
SELECT * FROM device_groups WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: GroupDeviceIDs :many
SELECT id FROM devices WHERE org_id = @org_id::text AND group_id = @group_id::text ORDER BY id;

-- name: InsertGroup :one
INSERT INTO device_groups (org_id, id, name) VALUES (@org_id, @id, @name) RETURNING *;

-- name: UpdateGroup :one
UPDATE device_groups SET name = @name, version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- Makes device_ids exactly the group's screens: they join it (leaving any
-- other group), and the rest leave it.
-- name: SetGroupDevices :exec
UPDATE devices SET group_id = CASE WHEN id = ANY(@device_ids::text[]) THEN @group_id::text END
WHERE org_id = @org_id::text AND (group_id = @group_id::text OR id = ANY(@device_ids::text[]));

-- name: DeleteGroup :execrows
DELETE FROM device_groups WHERE org_id = @org_id AND id = @id;
