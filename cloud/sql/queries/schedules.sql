-- name: ListSchedules :many
SELECT * FROM schedules
WHERE org_id = @org_id
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (updated_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::text))
ORDER BY updated_at DESC, id DESC
LIMIT @lim;

-- name: ListScheduleDevices :many
SELECT schedule_id, device_id FROM schedule_devices
WHERE org_id = @org_id AND schedule_id = ANY(@schedule_ids::text[])
ORDER BY schedule_id, device_id;

-- name: ListScheduleGroups :many
SELECT schedule_id, group_id FROM schedule_groups
WHERE org_id = @org_id AND schedule_id = ANY(@schedule_ids::text[])
ORDER BY schedule_id, group_id;

-- name: LockSchedule :one
SELECT * FROM schedules WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: InsertSchedule :one
INSERT INTO schedules (org_id, id, name, playlist_id, layout_id, days, start_time, end_time, timezone)
VALUES (@org_id, @id, @name, @playlist_id, @layout_id, @days, @start_time, @end_time, @timezone)
RETURNING *;

-- name: UpdateSchedule :one
UPDATE schedules SET name = @name, playlist_id = @playlist_id, layout_id = @layout_id, days = @days, start_time = @start_time,
    end_time = @end_time, timezone = @timezone, version = version + 1, updated_at = now()
WHERE org_id = @org_id AND id = @id
RETURNING *;

-- name: SetScheduleDevices :exec
WITH gone AS (
    DELETE FROM schedule_devices sd
     WHERE sd.org_id = @org_id AND sd.schedule_id = @schedule_id AND NOT (sd.device_id = ANY(@device_ids::text[]))
)
INSERT INTO schedule_devices (org_id, schedule_id, device_id)
SELECT @org_id, @schedule_id, d FROM unnest(@device_ids::text[]) AS d
ON CONFLICT DO NOTHING;

-- name: SetScheduleGroups :exec
WITH gone AS (
    DELETE FROM schedule_groups sg
     WHERE sg.org_id = @org_id AND sg.schedule_id = @schedule_id AND NOT (sg.group_id = ANY(@group_ids::text[]))
)
INSERT INTO schedule_groups (org_id, schedule_id, group_id)
SELECT @org_id, @schedule_id, g FROM unnest(@group_ids::text[]) AS g
ON CONFLICT DO NOTHING;

-- name: DeleteSchedule :execrows
DELETE FROM schedules WHERE org_id = @org_id AND id = @id;

-- Devices that would play a schedule targeting layout_id (direct device or group).
-- name: DevicesForLayoutSchedule :many
SELECT DISTINCT d.id
  FROM devices d
 WHERE d.org_id = @org_id
   AND (
        EXISTS (
            SELECT 1 FROM schedules s
              JOIN schedule_devices sd ON sd.org_id = s.org_id AND sd.schedule_id = s.id
             WHERE s.org_id = @org_id AND s.layout_id = @layout_id AND sd.device_id = d.id
        )
        OR EXISTS (
            SELECT 1 FROM schedules s
              JOIN schedule_groups sg ON sg.org_id = s.org_id AND sg.schedule_id = s.id
             WHERE s.org_id = @org_id AND s.layout_id = @layout_id AND d.group_id = sg.group_id
        )
       );
