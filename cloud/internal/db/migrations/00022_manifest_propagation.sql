-- +goose Up
-- Manifest propagation (P12): when each device's manifest last changed, so
-- the gateway can measure how long the change took to be applied (the
-- nexiq_manifest_propagation_seconds histogram behind the 30 s SLO). For a
-- device that was offline, the clock restarts when it reconnects and is told.
ALTER TABLE devices ADD COLUMN manifest_changed_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE devices DROP COLUMN manifest_changed_at;
