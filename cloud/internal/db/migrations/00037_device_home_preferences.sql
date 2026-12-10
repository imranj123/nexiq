-- +goose Up
ALTER TABLE devices ADD COLUMN home_preferences JSONB,
    ADD COLUMN home_preferences_version BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE devices DROP COLUMN home_preferences, DROP COLUMN home_preferences_version;
