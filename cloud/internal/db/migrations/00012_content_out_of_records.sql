-- +goose Up
-- Moves every content document out of `records` into the typed tables of
-- 00011, then drops `records`. Documents were validated only by the API of
-- the day, so each value is checked on the way: unreadable timestamps fall
-- back to the row's, out-of-range numbers are clamped, unknown enum values
-- take the default, and references to anything missing — or belonging to
-- another organization — are dropped. What screens show does not change:
-- published playlists and every layout (layouts had no drafts) get a
-- published snapshot of their content.
--
-- This drops a table the previous release reads. That breaks the
-- expand/contract rule, and is allowed once, because no environment runs a
-- previous release yet (P5 precedes the first deploy).
SELECT set_config('app.scope', 'platform', true);

-- +goose StatementBegin
CREATE FUNCTION nexiq_try_timestamptz(t text) RETURNS timestamptz LANGUAGE plpgsql IMMUTABLE AS $$
BEGIN
    RETURN t::timestamptz;
EXCEPTION WHEN others THEN
    RETURN NULL;
END $$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION nexiq_json_number(v jsonb, lo double precision, hi double precision, fallback double precision)
    RETURNS double precision LANGUAGE sql IMMUTABLE AS $$
    SELECT CASE WHEN jsonb_typeof(v) = 'number' THEN least(greatest((v #>> '{}')::double precision, lo), hi)
                ELSE fallback END
$$;
-- +goose StatementEnd

-- ── Folders and media ───────────────────────────────────────────────
INSERT INTO folders (org_id, id, name, created_at, updated_at)
SELECT r.org_id, r.id, left(coalesce(nullif(btrim(r.body ->> 'name'), ''), 'Folder'), 120),
       coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at), r.updated_at
  FROM records r WHERE r.kind = 'folder';

INSERT INTO media_assets (org_id, id, name, kind, url, size, tags, folder_id, created_at, updated_at)
SELECT r.org_id, r.id, left(coalesce(nullif(btrim(r.body ->> 'name'), ''), 'Untitled'), 200),
       CASE WHEN r.body ->> 'kind' IN ('image', 'video') THEN r.body ->> 'kind'
            WHEN coalesce(r.body ->> 'url', '') ~* '(\.(mp4|webm|mov|m4v)([?#]|$))|^data:video/' THEN 'video'
            ELSE 'image' END,
       coalesce(r.body ->> 'url', ''),
       nexiq_json_number(r.body -> 'size', 0, 9.0e18, 0)::bigint,
       CASE WHEN jsonb_typeof(r.body -> 'tags') = 'array'
            THEN ARRAY(SELECT t FROM jsonb_array_elements_text(r.body -> 'tags') AS t WHERE t <> '' LIMIT 32)
            ELSE '{}' END,
       f.id,
       coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at), r.updated_at
  FROM records r
  LEFT JOIN folders f ON f.org_id = r.org_id AND f.id = r.body ->> 'folder_id'
 WHERE r.kind = 'media';

-- ── Widgets ─────────────────────────────────────────────────────────
INSERT INTO widgets (org_id, id, name, type, config, created_at, updated_at)
SELECT r.org_id, r.id, left(coalesce(nullif(btrim(r.body ->> 'name'), ''), 'Widget'), 200),
       CASE WHEN r.body ->> 'type' IN ('clock', 'weather', 'rss', 'text', 'webpage') THEN r.body ->> 'type'
            ELSE 'text' END,
       CASE WHEN jsonb_typeof(r.body -> 'config') = 'object' THEN r.body -> 'config' ELSE '{}' END,
       coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at), r.updated_at
  FROM records r WHERE r.kind = 'widget';

-- ── Playlists ───────────────────────────────────────────────────────
INSERT INTO playlists (org_id, id, name, created_at, updated_at)
SELECT r.org_id, r.id, left(coalesce(nullif(btrim(r.body ->> 'name'), ''), 'Playlist'), 200),
       coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at), r.updated_at
  FROM records r WHERE r.kind = 'playlist';

-- Items that name media another organization owns, or that is gone, are
-- dropped; the rest keep their order.
INSERT INTO playlist_items (org_id, playlist_id, position, item_id, asset_id, duration_sec, kind, layout)
SELECT org_id, playlist_id, (row_number() OVER (PARTITION BY org_id, playlist_id ORDER BY ord) - 1)::int,
       item_id, asset_id, duration_sec, kind, layout
  FROM (
    SELECT r.org_id, r.id AS playlist_id, e.ord,
           left(coalesce(e.item ->> 'id', ''), 64) AS item_id,
           m.id AS asset_id,
           nexiq_json_number(e.item -> 'duration_sec', 0, 86400, 0) AS duration_sec,
           CASE WHEN e.item ->> 'kind' IN ('image', 'video', 'layout') THEN e.item ->> 'kind' ELSE '' END AS kind,
           CASE WHEN jsonb_typeof(e.item -> 'layout') = 'object' THEN e.item -> 'layout' END AS layout,
           coalesce(e.item ->> 'asset_id', '') <> '' AS names_asset
      FROM records r
      CROSS JOIN LATERAL jsonb_array_elements(
          CASE WHEN jsonb_typeof(r.body -> 'items') = 'array' THEN r.body -> 'items' ELSE '[]' END
      ) WITH ORDINALITY AS e(item, ord)
      LEFT JOIN media_assets m ON m.org_id = r.org_id AND m.id = e.item ->> 'asset_id'
     WHERE r.kind = 'playlist' AND jsonb_typeof(e.item) = 'object'
  ) items
 WHERE asset_id IS NOT NULL OR NOT names_asset;

-- What a published playlist shows: the snapshot a screen plays, with each
-- item's media resolved (store: publishedPlaylist builds the same shape).
UPDATE playlists p
   SET status = 'published', published_version = p.version, published_at = p.updated_at,
       published = jsonb_build_object('id', p.id, 'name', p.name, 'items', coalesce((
           SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
                      'id', nullif(i.item_id, ''),
                      'asset_id', i.asset_id,
                      'duration_sec', CASE WHEN i.duration_sec > 0 THEN greatest(round(i.duration_sec), 1)::int ELSE 10 END,
                      'kind', CASE WHEN i.kind <> '' THEN i.kind ELSE coalesce(m.kind, 'layout') END,
                      'url', m.url,
                      'layout', i.layout)) ORDER BY i.position)
             FROM playlist_items i
             LEFT JOIN media_assets m ON m.org_id = i.org_id AND m.id = i.asset_id
            WHERE i.org_id = p.org_id AND i.playlist_id = p.id), '[]'::jsonb))
  FROM records r
 WHERE r.kind = 'playlist' AND r.org_id = p.org_id AND r.id = p.id AND r.body ->> 'status' = 'published';

-- ── Layouts ─────────────────────────────────────────────────────────
INSERT INTO layouts (org_id, id, name, template, is_template, created_at, updated_at)
SELECT r.org_id, r.id, left(coalesce(nullif(btrim(r.body ->> 'name'), ''), 'Layout'), 200),
       CASE WHEN r.body ->> 'template' IN ('fullscreen', 'split', 'lbar', 'pip', 'grid', 'custom')
            THEN r.body ->> 'template' ELSE 'custom' END,
       coalesce(r.body -> 'is_template' = 'true'::jsonb, false),
       coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at), r.updated_at
  FROM records r WHERE r.kind = 'layout';

INSERT INTO layout_zones (org_id, layout_id, id, position, name, x, y, w, h, zone_type, fit_mode,
                          playlist_id, media_id, widget_id, background_color, z_index)
SELECT org_id, layout_id,
       -- Zone ids must be unique within a layout; a repeated one gets a suffix.
       CASE WHEN count(*) OVER (PARTITION BY org_id, layout_id, zid) > 1
            THEN left(zid, 56) || '-' || ord ELSE zid END,
       (row_number() OVER (PARTITION BY org_id, layout_id ORDER BY ord) - 1)::int,
       name, x, y, w, h, zone_type, fit_mode, playlist_id, media_id, widget_id, background_color, z_index
  FROM (
    SELECT r.org_id, r.id AS layout_id, e.ord,
           left(coalesce(nullif(e.z ->> 'id', ''), 'zone-' || e.ord), 64) AS zid,
           left(coalesce(e.z ->> 'name', ''), 120) AS name,
           nexiq_json_number(e.z -> 'x', 0, 100, 0) AS x,
           nexiq_json_number(e.z -> 'y', 0, 100, 0) AS y,
           nexiq_json_number(e.z -> 'w', 0, 100, 100) AS w,
           nexiq_json_number(e.z -> 'h', 0, 100, 100) AS h,
           CASE WHEN e.z ->> 'zone_type' IN ('content', 'widget') THEN e.z ->> 'zone_type' ELSE 'content' END AS zone_type,
           CASE WHEN e.z ->> 'fit_mode' IN ('contain', 'cover', 'fill') THEN e.z ->> 'fit_mode' ELSE 'contain' END AS fit_mode,
           p.id AS playlist_id, m.id AS media_id, w.id AS widget_id,
           left(coalesce(e.z ->> 'background_color', ''), 32) AS background_color,
           nexiq_json_number(e.z -> 'z_index', 0, 1000, 0)::int AS z_index
      FROM records r
      CROSS JOIN LATERAL jsonb_array_elements(
          CASE WHEN jsonb_typeof(r.body -> 'zones') = 'array' THEN r.body -> 'zones' ELSE '[]' END
      ) WITH ORDINALITY AS e(z, ord)
      LEFT JOIN playlists p ON p.org_id = r.org_id AND p.id = e.z ->> 'playlist_id'
      LEFT JOIN media_assets m ON m.org_id = r.org_id AND m.id = e.z ->> 'media_id'
      LEFT JOIN widgets w ON w.org_id = r.org_id AND w.id = e.z ->> 'widget_id'
     WHERE r.kind = 'layout' AND jsonb_typeof(e.z) = 'object'
  ) zones;

-- Layouts went live as soon as they were saved; they start out published
-- as they are (templates excepted: nothing shows a template).
UPDATE layouts l
   SET status = 'published', published_version = l.version, published_at = l.updated_at,
       published = jsonb_build_object('id', l.id, 'name', l.name, 'zones', coalesce((
           SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
                      'id', z.id, 'name', z.name, 'x', z.x, 'y', z.y, 'w', z.w, 'h', z.h,
                      'zone_type', z.zone_type, 'fit_mode', z.fit_mode, 'playlist_id', z.playlist_id,
                      'media_id', z.media_id, 'widget_id', z.widget_id,
                      'background_color', nullif(z.background_color, ''), 'z_index', z.z_index)) ORDER BY z.position)
             FROM layout_zones z WHERE z.org_id = l.org_id AND z.layout_id = l.id), '[]'::jsonb))
 WHERE NOT l.is_template;

-- ── Groups: a screen belongs to one, through devices.group_id ──────
INSERT INTO device_groups (org_id, id, name, created_at, updated_at)
SELECT r.org_id, r.id, left(coalesce(nullif(btrim(r.body ->> 'name'), ''), 'Group'), 200),
       coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at), r.updated_at
  FROM records r WHERE r.kind = 'group';

UPDATE devices d SET group_id = NULL
 WHERE d.group_id IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM device_groups g WHERE g.org_id = d.org_id AND g.id = d.group_id);
-- A screen listed by several groups joins the most recently changed one.
UPDATE devices d SET group_id = pick.group_id
  FROM (
    SELECT DISTINCT ON (r.org_id, e.device_id) r.org_id, e.device_id, r.id AS group_id
      FROM records r
      CROSS JOIN LATERAL jsonb_array_elements_text(
          CASE WHEN jsonb_typeof(r.body -> 'device_ids') = 'array' THEN r.body -> 'device_ids' ELSE '[]' END
      ) AS e(device_id)
     WHERE r.kind = 'group'
     ORDER BY r.org_id, e.device_id, r.updated_at DESC
  ) pick
 WHERE d.org_id = pick.org_id AND d.id = pick.device_id;

-- ── Schedules ───────────────────────────────────────────────────────
-- A schedule needs its playlist and at least one valid day.
INSERT INTO schedules (org_id, id, name, playlist_id, days, start_time, end_time, timezone, created_at, updated_at)
SELECT org_id, id, name, playlist_id, days, start_time, end_time, timezone, created_at, updated_at
  FROM (
    SELECT r.org_id, r.id, left(coalesce(nullif(btrim(r.body ->> 'name'), ''), 'Schedule'), 200) AS name,
           p.id AS playlist_id,
           ARRAY(SELECT DISTINCT d::smallint
                   FROM jsonb_array_elements(CASE WHEN jsonb_typeof(r.body -> 'days') = 'array'
                                                  THEN r.body -> 'days' ELSE '[]' END) AS e(v),
                        LATERAL (SELECT (e.v #>> '{}') AS d) x
                  WHERE jsonb_typeof(e.v) = 'number' AND x.d IN ('0', '1', '2', '3', '4', '5', '6')
                  ORDER BY 1) AS days,
           CASE WHEN r.body ->> 'start' ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$' THEN r.body ->> 'start' ELSE '00:00' END AS start_time,
           CASE WHEN r.body ->> 'end' ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$' THEN r.body ->> 'end' ELSE '23:59' END AS end_time,
           left(coalesce(r.body ->> 'timezone', ''), 64) AS timezone,
           coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at) AS created_at, r.updated_at
      FROM records r
      JOIN playlists p ON p.org_id = r.org_id AND p.id = r.body ->> 'playlist_id'
     WHERE r.kind = 'schedule'
  ) s
 WHERE cardinality(days) > 0;

INSERT INTO schedule_devices (org_id, schedule_id, device_id)
SELECT DISTINCT s.org_id, s.id, d.id
  FROM records r
  JOIN schedules s ON s.org_id = r.org_id AND s.id = r.id
  CROSS JOIN LATERAL jsonb_array_elements_text(
      CASE WHEN jsonb_typeof(r.body -> 'device_ids') = 'array' THEN r.body -> 'device_ids' ELSE '[]' END
  ) AS e(device_id)
  JOIN devices d ON d.org_id = r.org_id AND d.id = e.device_id
 WHERE r.kind = 'schedule';

INSERT INTO schedule_groups (org_id, schedule_id, group_id)
SELECT DISTINCT s.org_id, s.id, g.id
  FROM records r
  JOIN schedules s ON s.org_id = r.org_id AND s.id = r.id
  CROSS JOIN LATERAL jsonb_array_elements_text(
      CASE WHEN jsonb_typeof(r.body -> 'group_ids') = 'array' THEN r.body -> 'group_ids' ELSE '[]' END
  ) AS e(group_id)
  JOIN device_groups g ON g.org_id = r.org_id AND g.id = e.group_id
 WHERE r.kind = 'schedule';

-- ── Approvals ───────────────────────────────────────────────────────
-- For a playlist or layout that still exists; of several open requests for
-- one, the newest stays open and the rest count as superseded.
INSERT INTO approvals (org_id, id, resource_type, playlist_id, layout_id, resource_version, status,
                       requester_id, requester, reviewer, note, review_note, decided_at, created_at, updated_at)
SELECT org_id, id, resource_type, playlist_id, layout_id, 1,
       CASE WHEN status = 'pending' AND open_rank > 1 THEN 'rejected' ELSE status END,
       requester_id, requester, reviewer, note,
       CASE WHEN status = 'pending' AND open_rank > 1 THEN 'Superseded by a newer request.' ELSE review_note END,
       CASE WHEN status = 'pending' AND open_rank = 1 THEN NULL ELSE coalesce(decided_at, updated_at) END,
       created_at, updated_at
  FROM (
    SELECT a.*, row_number() OVER (PARTITION BY a.org_id, a.resource_type, coalesce(a.playlist_id, a.layout_id),
                                                a.status = 'pending'
                                   ORDER BY a.updated_at DESC) AS open_rank
      FROM (
        SELECT r.org_id, r.id, r.body ->> 'resource_type' AS resource_type,
               p.id AS playlist_id, l.id AS layout_id,
               CASE WHEN r.body ->> 'status' IN ('pending', 'approved', 'rejected') THEN r.body ->> 'status'
                    ELSE 'pending' END AS status,
               u.id AS requester_id,
               left(coalesce(r.body ->> 'requester', ''), 254) AS requester,
               left(coalesce(r.body ->> 'reviewer', ''), 254) AS reviewer,
               left(coalesce(r.body ->> 'note', ''), 2000) AS note,
               left(coalesce(r.body ->> 'review_note', ''), 2000) AS review_note,
               nexiq_try_timestamptz(r.body ->> 'decided_at') AS decided_at,
               coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at) AS created_at,
               r.updated_at
          FROM records r
          LEFT JOIN playlists p ON r.body ->> 'resource_type' = 'playlist'
                               AND p.org_id = r.org_id AND p.id = r.body ->> 'resource_id'
          LEFT JOIN layouts l ON r.body ->> 'resource_type' = 'layout'
                             AND l.org_id = r.org_id AND l.id = r.body ->> 'resource_id'
          LEFT JOIN users u ON lower(u.email) = lower(r.body ->> 'requester')
         WHERE r.kind = 'approval'
      ) a
     WHERE a.playlist_id IS NOT NULL OR a.layout_id IS NOT NULL
  ) ranked;

-- ── Walls ───────────────────────────────────────────────────────────
INSERT INTO walls (org_id, id, name, rows, cols, bezel_mm, created_at, updated_at)
SELECT r.org_id, r.id, left(coalesce(nullif(btrim(r.body ->> 'name'), ''), 'Wall'), 200),
       nexiq_json_number(r.body -> 'rows', 1, 32, 1)::int, nexiq_json_number(r.body -> 'cols', 1, 32, 1)::int,
       nexiq_json_number(r.body -> 'bezel_mm', 0, 100, 0),
       coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at), r.updated_at
  FROM records r WHERE r.kind = 'wall';

-- Every panel of the grid, with the screen the document placed there (from
-- its panels, else its device_ids in reading order) when it is this
-- organization's.
INSERT INTO wall_panels (org_id, wall_id, row, col, device_id)
SELECT w.org_id, w.id, g.row, g.col, d.id
  FROM walls w
  JOIN records r ON r.kind = 'wall' AND r.org_id = w.org_id AND r.id = w.id
  CROSS JOIN LATERAL (SELECT rr AS row, cc AS col, rr * w.cols + cc AS idx
                        FROM generate_series(0, w.rows - 1) rr, generate_series(0, w.cols - 1) cc) g
  LEFT JOIN LATERAL (
      SELECT coalesce(
          (SELECT p ->> 'device_id'
             FROM jsonb_array_elements(CASE WHEN jsonb_typeof(r.body -> 'panels') = 'array'
                                            THEN r.body -> 'panels' ELSE '[]' END) AS p
            WHERE jsonb_typeof(p) = 'object' AND p ->> 'row' = g.row::text AND p ->> 'col' = g.col::text
            LIMIT 1),
          CASE WHEN jsonb_typeof(r.body -> 'panels') = 'array' AND jsonb_array_length(r.body -> 'panels') > 0 THEN NULL
               WHEN jsonb_typeof(r.body -> 'device_ids') = 'array' THEN r.body -> 'device_ids' ->> g.idx END
      ) AS device_id
  ) placed ON true
  LEFT JOIN devices d ON d.org_id = w.org_id AND d.id = placed.device_id;

-- A screen shows on one panel of a wall at most.
UPDATE wall_panels wp SET device_id = NULL
  FROM (SELECT org_id, wall_id, row, col,
               row_number() OVER (PARTITION BY org_id, wall_id, device_id ORDER BY row, col) AS n
          FROM wall_panels WHERE device_id IS NOT NULL) dup
 WHERE dup.n > 1 AND wp.org_id = dup.org_id AND wp.wall_id = dup.wall_id AND wp.row = dup.row AND wp.col = dup.col;

-- ── Mesh servers ────────────────────────────────────────────────────
INSERT INTO mesh_servers (org_id, id, name, role, url, status, consent, created_at, updated_at)
SELECT r.org_id, r.id, left(coalesce(nullif(btrim(r.body ->> 'name'), ''), 'Server'), 200),
       CASE WHEN r.body ->> 'role' IN ('hub', 'site') THEN r.body ->> 'role' ELSE 'site' END,
       left(coalesce(r.body ->> 'url', ''), 2048),
       CASE WHEN r.body ->> 'status' IN ('online', 'offline', 'pending') THEN r.body ->> 'status' ELSE 'pending' END,
       coalesce(r.body -> 'consent' = 'true'::jsonb, false),
       coalesce(nexiq_try_timestamptz(r.body ->> 'created_at'), r.updated_at), r.updated_at
  FROM records r WHERE r.kind = 'mesh_server';

-- ── Screens point at typed content, by composite key ───────────────
UPDATE devices d SET playlist_id = NULL
 WHERE d.playlist_id IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM playlists p WHERE p.org_id = d.org_id AND p.id = d.playlist_id);
UPDATE devices d SET layout_id = NULL
 WHERE d.layout_id IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM layouts l WHERE l.org_id = d.org_id AND l.id = d.layout_id);
-- What screens show cannot be deleted from under them; a deleted group
-- just lets its screens go.
ALTER TABLE devices ADD CONSTRAINT devices_playlist_fkey
    FOREIGN KEY (org_id, playlist_id) REFERENCES playlists (org_id, id);
ALTER TABLE devices ADD CONSTRAINT devices_layout_fkey
    FOREIGN KEY (org_id, layout_id) REFERENCES layouts (org_id, id);
ALTER TABLE devices ADD CONSTRAINT devices_group_fkey
    FOREIGN KEY (org_id, group_id) REFERENCES device_groups (org_id, id) ON DELETE SET NULL (group_id);
CREATE INDEX devices_playlist ON devices (org_id, playlist_id) WHERE playlist_id IS NOT NULL;
CREATE INDEX devices_layout ON devices (org_id, layout_id) WHERE layout_id IS NOT NULL;
CREATE INDEX devices_group ON devices (org_id, group_id) WHERE group_id IS NOT NULL;

DROP FUNCTION nexiq_json_number(jsonb, double precision, double precision, double precision);
DROP FUNCTION nexiq_try_timestamptz(text);
DROP TABLE records;

-- +goose Down
-- The documents are not rebuilt: going back leaves the content tables as
-- they are and an empty `records` for the older code.
CREATE TABLE records (
    org_id     TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    id         TEXT NOT NULL,
    body       JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, kind, id)
);
CREATE INDEX records_page ON records (org_id, kind, updated_at DESC, id DESC);
ALTER TABLE records ENABLE ROW LEVEL SECURITY;
ALTER TABLE records FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON records USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id));
DROP INDEX devices_group;
DROP INDEX devices_layout;
DROP INDEX devices_playlist;
ALTER TABLE devices DROP CONSTRAINT devices_group_fkey;
ALTER TABLE devices DROP CONSTRAINT devices_layout_fkey;
ALTER TABLE devices DROP CONSTRAINT devices_playlist_fkey;
