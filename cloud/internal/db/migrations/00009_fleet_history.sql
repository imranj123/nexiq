-- +goose Up
-- When a screen last went into service with an organization, for the
-- activations chart. Existing active screens count from when they were
-- registered.
ALTER TABLE devices ADD COLUMN activated_at TIMESTAMPTZ;
UPDATE devices SET activated_at = created_at WHERE org_id IS NOT NULL AND status = 'active';
CREATE INDEX devices_activated_at ON devices (activated_at) WHERE activated_at IS NOT NULL;

-- Hourly counts of the fleet, for trends: one row per organization with
-- screens, and one for the whole platform (org_id NULL). Kept 90 days.
CREATE TABLE fleet_snapshots (
    at      TIMESTAMPTZ NOT NULL,
    org_id  TEXT REFERENCES organizations(id) ON DELETE CASCADE,
    claimed INT NOT NULL,
    online  INT NOT NULL
);
CREATE UNIQUE INDEX fleet_snapshots_at_org ON fleet_snapshots (at, COALESCE(org_id, ''));
CREATE INDEX fleet_snapshots_org_at ON fleet_snapshots (org_id, at);

-- +goose Down
DROP TABLE fleet_snapshots;
DROP INDEX devices_activated_at;
ALTER TABLE devices DROP COLUMN activated_at;
