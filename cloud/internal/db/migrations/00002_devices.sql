-- +goose Up
CREATE TABLE devices (
    id                TEXT PRIMARY KEY,
    org_id            TEXT REFERENCES organizations(id) ON DELETE SET NULL,
    workspace_id      TEXT REFERENCES workspaces(id) ON DELETE SET NULL,
    serial            TEXT NOT NULL DEFAULT '',
    model             TEXT NOT NULL DEFAULT '',
    name              TEXT NOT NULL DEFAULT 'New Display',
    status            TEXT NOT NULL DEFAULT 'unassigned'
                      CHECK (status IN ('unassigned', 'shipped', 'pairing', 'active', 'retired')),
    pairing_code      TEXT,
    device_token_hash TEXT,
    group_id          TEXT,
    playlist_id       TEXT,
    layout_id         TEXT,
    tags              TEXT[] NOT NULL DEFAULT '{}',
    capabilities      TEXT[] NOT NULL DEFAULT '{}',
    telemetry         JSONB NOT NULL DEFAULT '{}'::jsonb,
    online            BOOLEAN NOT NULL DEFAULT false,
    last_seen         TIMESTAMPTZ,
    registered_by     TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX devices_org_id_idx ON devices (org_id);
CREATE INDEX devices_status_idx ON devices (status);
CREATE UNIQUE INDEX devices_pairing_code_idx ON devices (pairing_code) WHERE pairing_code IS NOT NULL;

-- +goose Down
DROP TABLE devices;
