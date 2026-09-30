-- name: ListApprovals :many
SELECT sqlc.embed(a), COALESCE(p.name, l.name, '')::text AS resource_name
FROM approvals a
LEFT JOIN playlists p ON p.org_id = a.org_id AND p.id = a.playlist_id
LEFT JOIN layouts l ON l.org_id = a.org_id AND l.id = a.layout_id
WHERE a.org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (a.updated_at, a.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY a.updated_at DESC, a.id DESC
LIMIT @lim;

-- name: GetApproval :one
SELECT sqlc.embed(a), COALESCE(p.name, l.name, '')::text AS resource_name
FROM approvals a
LEFT JOIN playlists p ON p.org_id = a.org_id AND p.id = a.playlist_id
LEFT JOIN layouts l ON l.org_id = a.org_id AND l.id = a.layout_id
WHERE a.org_id = @org_id AND a.id = @id;

-- name: LockApproval :one
SELECT * FROM approvals WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: InsertApproval :one
INSERT INTO approvals (org_id, id, resource_type, playlist_id, layout_id, resource_version,
                       requester_id, requester, note)
VALUES (@org_id, @id, @resource_type, sqlc.narg(playlist_id), sqlc.narg(layout_id), @resource_version,
        sqlc.narg(requester_id), @requester, @note)
RETURNING *;

-- name: DecideApproval :one
UPDATE approvals SET status = @status, reviewer = @reviewer, review_note = @review_note,
    decided_at = now(), version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id AND status = 'pending'
RETURNING *;
