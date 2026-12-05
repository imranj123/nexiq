-- +goose Up
-- Rescue approval is independent from rollout readiness. No backfill approval.
ALTER TABLE os_releases ADD COLUMN rescue_approved_at TIMESTAMPTZ;
ALTER TABLE os_releases ADD COLUMN rescue_approved_by TEXT REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE ota_attempts ADD COLUMN rescue BOOLEAN NOT NULL DEFAULT false;
-- +goose Down
ALTER TABLE ota_attempts DROP COLUMN rescue;
ALTER TABLE os_releases DROP COLUMN rescue_approved_by;
ALTER TABLE os_releases DROP COLUMN rescue_approved_at;
