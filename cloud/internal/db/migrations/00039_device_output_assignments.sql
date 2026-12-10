-- +goose Up
ALTER TABLE devices
    ADD COLUMN output_assignments JSONB
        CHECK (output_assignments IS NULL OR jsonb_typeof(output_assignments) = 'object'),
    ADD COLUMN output_assignments_version BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE devices DROP COLUMN output_assignments_version, DROP COLUMN output_assignments;
