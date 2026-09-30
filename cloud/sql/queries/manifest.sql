-- What a device's manifest is built from (internal/manifest).

-- The schedules that reach a device: those naming it, and those naming its
-- group. direct is true for the first kind (it wins over a group's).
-- name: DeviceSchedules :many
SELECT s.id, s.playlist_id, s.layout_id, s.days, s.start_time, s.end_time, s.timezone,
       EXISTS (SELECT 1 FROM schedule_devices sd
                WHERE sd.org_id = s.org_id AND sd.schedule_id = s.id AND sd.device_id = @device_id::text) AS direct
  FROM schedules s
 WHERE s.org_id = @org_id
   AND (EXISTS (SELECT 1 FROM schedule_devices sd
                 WHERE sd.org_id = s.org_id AND sd.schedule_id = s.id AND sd.device_id = @device_id::text)
        OR EXISTS (SELECT 1 FROM schedule_groups sg
                    WHERE sg.org_id = s.org_id AND sg.schedule_id = s.id AND sg.group_id = sqlc.narg(group_id)::text))
 ORDER BY s.id;

-- name: PublishedPlaylistsByIDs :many
SELECT id, name, published, published_version::bigint AS published_version FROM playlists
 WHERE org_id = @org_id AND id = ANY(@ids::text[]) AND published IS NOT NULL;

-- name: PublishedLayoutsByIDs :many
SELECT id, name, template, published, published_version::bigint AS published_version FROM layouts
 WHERE org_id = @org_id AND id = ANY(@ids::text[]) AND published IS NOT NULL;
