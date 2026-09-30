-- +goose NO TRANSACTION
-- Keyset pagination orders (internal/store/page.go). Built concurrently so a
-- live database keeps taking writes while they build.

-- +goose Up
CREATE INDEX CONCURRENTLY IF NOT EXISTS records_page ON records (org_id, kind, updated_at DESC, id DESC);
CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_by_name ON devices (org_id, name, id);
CREATE INDEX CONCURRENTLY IF NOT EXISTS devices_by_created ON devices (created_at DESC, id DESC);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS devices_by_created;
DROP INDEX CONCURRENTLY IF EXISTS devices_by_name;
DROP INDEX CONCURRENTLY IF EXISTS records_page;
