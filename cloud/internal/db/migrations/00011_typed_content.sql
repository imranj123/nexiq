-- +goose Up
-- Typed tables for the content that lived as JSON documents in `records`.
-- Every one is keyed (org_id, id), and every reference between them carries
-- org_id (composite foreign keys), so no row can point into another tenant
-- or at something that is gone. `version` counts content changes: it is the
-- resource's ETag, and what a publish or an approval pins.
--
-- Playlists and layouts have a working copy (their columns and child rows)
-- and a published snapshot (`published`), which is what screens show:
-- editing never changes a screen until someone who may publish does.
SELECT set_config('app.scope', 'platform', true);

CREATE TABLE folders (
    org_id     TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    name       TEXT NOT NULL,
    version    BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id)
);

CREATE TABLE media_assets (
    org_id     TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    name       TEXT NOT NULL,
    kind       TEXT NOT NULL DEFAULT 'image' CHECK (kind IN ('image', 'video')),
    url        TEXT NOT NULL,
    size       BIGINT NOT NULL DEFAULT 0 CHECK (size >= 0),
    tags       TEXT[] NOT NULL DEFAULT '{}',
    -- Deleting a folder moves what was in it to the top level.
    folder_id  TEXT,
    version    BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, folder_id) REFERENCES folders (org_id, id) ON DELETE SET NULL (folder_id)
);

CREATE TABLE playlists (
    org_id            TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id                TEXT NOT NULL,
    name              TEXT NOT NULL,
    -- draft: never published. published: screens show `published`.
    status            TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    published         JSONB,
    published_version BIGINT,
    published_at      TIMESTAMPTZ,
    version           BIGINT NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id),
    CHECK ((status = 'published') = (published IS NOT NULL AND published_version IS NOT NULL))
);

CREATE TABLE playlist_items (
    org_id       TEXT NOT NULL,
    playlist_id  TEXT NOT NULL,
    position     INT NOT NULL CHECK (position >= 0),
    item_id      TEXT NOT NULL DEFAULT '',
    -- A media item names its asset; a deleted asset must first leave the
    -- playlists that show it.
    asset_id     TEXT,
    duration_sec DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (duration_sec >= 0 AND duration_sec <= 86400),
    kind         TEXT NOT NULL DEFAULT '' CHECK (kind IN ('', 'image', 'video', 'layout')),
    layout       JSONB,
    PRIMARY KEY (org_id, playlist_id, position),
    FOREIGN KEY (org_id, playlist_id) REFERENCES playlists (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, asset_id) REFERENCES media_assets (org_id, id)
);
CREATE INDEX playlist_items_asset ON playlist_items (org_id, asset_id) WHERE asset_id IS NOT NULL;

CREATE TABLE widgets (
    org_id     TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    name       TEXT NOT NULL,
    type       TEXT NOT NULL CHECK (type IN ('clock', 'weather', 'rss', 'text', 'webpage')),
    config     JSONB NOT NULL DEFAULT '{}',
    version    BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id)
);

CREATE TABLE layouts (
    org_id            TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id                TEXT NOT NULL,
    name              TEXT NOT NULL,
    template          TEXT NOT NULL DEFAULT 'custom'
                      CHECK (template IN ('fullscreen', 'split', 'lbar', 'pip', 'grid', 'custom')),
    -- A built-in starting point: read-only; duplicate it to edit.
    is_template       BOOLEAN NOT NULL DEFAULT false,
    status            TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    published         JSONB,
    published_version BIGINT,
    published_at      TIMESTAMPTZ,
    version           BIGINT NOT NULL DEFAULT 1,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id),
    CHECK ((status = 'published') = (published IS NOT NULL AND published_version IS NOT NULL))
);

CREATE TABLE layout_zones (
    org_id           TEXT NOT NULL,
    layout_id        TEXT NOT NULL,
    id               TEXT NOT NULL,
    position         INT NOT NULL CHECK (position >= 0),
    name             TEXT NOT NULL DEFAULT '',
    x                DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (x BETWEEN 0 AND 100),
    y                DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (y BETWEEN 0 AND 100),
    w                DOUBLE PRECISION NOT NULL DEFAULT 100 CHECK (w BETWEEN 0 AND 100),
    h                DOUBLE PRECISION NOT NULL DEFAULT 100 CHECK (h BETWEEN 0 AND 100),
    zone_type        TEXT NOT NULL DEFAULT 'content' CHECK (zone_type IN ('content', 'widget')),
    fit_mode         TEXT NOT NULL DEFAULT 'contain' CHECK (fit_mode IN ('contain', 'cover', 'fill')),
    playlist_id      TEXT,
    media_id         TEXT,
    widget_id        TEXT,
    background_color TEXT NOT NULL DEFAULT '',
    z_index          INT NOT NULL DEFAULT 0 CHECK (z_index BETWEEN 0 AND 1000),
    PRIMARY KEY (org_id, layout_id, id),
    UNIQUE (org_id, layout_id, position),
    FOREIGN KEY (org_id, layout_id) REFERENCES layouts (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, playlist_id) REFERENCES playlists (org_id, id),
    FOREIGN KEY (org_id, media_id) REFERENCES media_assets (org_id, id),
    FOREIGN KEY (org_id, widget_id) REFERENCES widgets (org_id, id)
);
CREATE INDEX layout_zones_playlist ON layout_zones (org_id, playlist_id) WHERE playlist_id IS NOT NULL;
CREATE INDEX layout_zones_media ON layout_zones (org_id, media_id) WHERE media_id IS NOT NULL;
CREATE INDEX layout_zones_widget ON layout_zones (org_id, widget_id) WHERE widget_id IS NOT NULL;

-- Screens belong to a group through devices.group_id (one group each).
CREATE TABLE device_groups (
    org_id     TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    name       TEXT NOT NULL,
    version    BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id)
);

CREATE TABLE schedules (
    org_id      TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id          TEXT NOT NULL,
    name        TEXT NOT NULL,
    playlist_id TEXT NOT NULL,
    days        SMALLINT[] NOT NULL CHECK (cardinality(days) BETWEEN 1 AND 7 AND days <@ '{0,1,2,3,4,5,6}'),
    start_time  TEXT NOT NULL CHECK (start_time ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    end_time    TEXT NOT NULL CHECK (end_time ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    timezone    TEXT NOT NULL DEFAULT '',
    version     BIGINT NOT NULL DEFAULT 1,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, playlist_id) REFERENCES playlists (org_id, id)
);
CREATE INDEX schedules_playlist ON schedules (org_id, playlist_id);

CREATE TABLE schedule_devices (
    org_id      TEXT NOT NULL,
    schedule_id TEXT NOT NULL,
    device_id   TEXT NOT NULL,
    PRIMARY KEY (org_id, schedule_id, device_id),
    FOREIGN KEY (org_id, schedule_id) REFERENCES schedules (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, device_id) REFERENCES devices (org_id, id) ON DELETE CASCADE
);
CREATE INDEX schedule_devices_device ON schedule_devices (org_id, device_id);

CREATE TABLE schedule_groups (
    org_id      TEXT NOT NULL,
    schedule_id TEXT NOT NULL,
    group_id    TEXT NOT NULL,
    PRIMARY KEY (org_id, schedule_id, group_id),
    FOREIGN KEY (org_id, schedule_id) REFERENCES schedules (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, group_id) REFERENCES device_groups (org_id, id) ON DELETE CASCADE
);
CREATE INDEX schedule_groups_group ON schedule_groups (org_id, group_id);

CREATE TABLE approvals (
    org_id           TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id               TEXT NOT NULL,
    resource_type    TEXT NOT NULL CHECK (resource_type IN ('playlist', 'layout')),
    playlist_id      TEXT,
    layout_id        TEXT,
    -- The version the requester asked to publish; approving a later one
    -- would publish what nobody reviewed.
    resource_version BIGINT NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    requester_id     TEXT REFERENCES users (id) ON DELETE SET NULL,
    requester        TEXT NOT NULL DEFAULT '',
    reviewer         TEXT NOT NULL DEFAULT '',
    note             TEXT NOT NULL DEFAULT '',
    review_note      TEXT NOT NULL DEFAULT '',
    decided_at       TIMESTAMPTZ,
    version          BIGINT NOT NULL DEFAULT 1,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id),
    CHECK ((resource_type = 'playlist') = (playlist_id IS NOT NULL)),
    CHECK ((resource_type = 'layout') = (layout_id IS NOT NULL)),
    CHECK ((status = 'pending') = (decided_at IS NULL)),
    FOREIGN KEY (org_id, playlist_id) REFERENCES playlists (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, layout_id) REFERENCES layouts (org_id, id) ON DELETE CASCADE
);
-- One open request per playlist or layout.
CREATE UNIQUE INDEX approvals_one_pending ON approvals (org_id, resource_type, COALESCE(playlist_id, layout_id))
    WHERE status = 'pending';

CREATE TABLE walls (
    org_id     TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    name       TEXT NOT NULL,
    rows       INT NOT NULL CHECK (rows BETWEEN 1 AND 32),
    cols       INT NOT NULL CHECK (cols BETWEEN 1 AND 32),
    bezel_mm   DOUBLE PRECISION NOT NULL DEFAULT 0 CHECK (bezel_mm BETWEEN 0 AND 100),
    version    BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id)
);

CREATE TABLE wall_panels (
    org_id    TEXT NOT NULL,
    wall_id   TEXT NOT NULL,
    row       INT NOT NULL CHECK (row BETWEEN 0 AND 31),
    col       INT NOT NULL CHECK (col BETWEEN 0 AND 31),
    device_id TEXT,
    PRIMARY KEY (org_id, wall_id, row, col),
    FOREIGN KEY (org_id, wall_id) REFERENCES walls (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, device_id) REFERENCES devices (org_id, id) ON DELETE SET NULL (device_id)
);
CREATE INDEX wall_panels_device ON wall_panels (org_id, device_id) WHERE device_id IS NOT NULL;

CREATE TABLE mesh_servers (
    org_id     TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    name       TEXT NOT NULL,
    role       TEXT NOT NULL CHECK (role IN ('hub', 'site')),
    url        TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('online', 'offline', 'pending')),
    -- Whether an owner allowed content to flow to it.
    consent    BOOLEAN NOT NULL DEFAULT false,
    version    BIGINT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id)
);

-- Lists page newest-changed first.
CREATE INDEX folders_page ON folders (org_id, updated_at DESC, id DESC);
CREATE INDEX media_assets_page ON media_assets (org_id, updated_at DESC, id DESC);
CREATE INDEX playlists_page ON playlists (org_id, updated_at DESC, id DESC);
CREATE INDEX widgets_page ON widgets (org_id, updated_at DESC, id DESC);
CREATE INDEX layouts_page ON layouts (org_id, updated_at DESC, id DESC);
CREATE INDEX device_groups_page ON device_groups (org_id, updated_at DESC, id DESC);
CREATE INDEX schedules_page ON schedules (org_id, updated_at DESC, id DESC);
CREATE INDEX approvals_page ON approvals (org_id, updated_at DESC, id DESC);
CREATE INDEX walls_page ON walls (org_id, updated_at DESC, id DESC);
CREATE INDEX mesh_servers_page ON mesh_servers (org_id, updated_at DESC, id DESC);

-- A screen leaving its organization leaves that organization's schedules
-- and walls with it, whichever path moves it (release, return to
-- inventory, reassignment, purge).
-- +goose StatementBegin
CREATE FUNCTION devices_leave_org() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.org_id IS NOT NULL AND OLD.org_id IS DISTINCT FROM NEW.org_id THEN
        DELETE FROM schedule_devices WHERE org_id = OLD.org_id AND device_id = OLD.id;
        UPDATE wall_panels SET device_id = NULL WHERE org_id = OLD.org_id AND device_id = OLD.id;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER devices_leave_org BEFORE UPDATE OF org_id ON devices
    FOR EACH ROW EXECUTE FUNCTION devices_leave_org();

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['folders', 'media_assets', 'playlists', 'playlist_items', 'widgets', 'layouts',
                             'layout_zones', 'device_groups', 'schedules', 'schedule_devices', 'schedule_groups',
                             'approvals', 'walls', 'wall_panels', 'mesh_servers'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id))', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER devices_leave_org ON devices;
DROP FUNCTION devices_leave_org();
DROP TABLE mesh_servers, wall_panels, walls, approvals, schedule_groups, schedule_devices, schedules,
    device_groups, layout_zones, layouts, widgets, playlist_items, playlists, media_assets, folders;
