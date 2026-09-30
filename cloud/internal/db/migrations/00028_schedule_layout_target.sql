-- +goose Up
-- Schedules may target a published playlist or a published layout (exactly one).

ALTER TABLE schedules
    ALTER COLUMN playlist_id DROP NOT NULL,
    ADD COLUMN layout_id TEXT;

ALTER TABLE schedules
    ADD CONSTRAINT schedules_playlist_or_layout CHECK (
        (playlist_id IS NOT NULL AND layout_id IS NULL)
        OR (playlist_id IS NULL AND layout_id IS NOT NULL)
    );

ALTER TABLE schedules
    ADD CONSTRAINT schedules_layout_fkey
    FOREIGN KEY (org_id, layout_id) REFERENCES layouts (org_id, id);

CREATE INDEX schedules_layout ON schedules (org_id, layout_id) WHERE layout_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS schedules_layout;

ALTER TABLE schedules DROP CONSTRAINT IF EXISTS schedules_layout_fkey;
ALTER TABLE schedules DROP CONSTRAINT IF EXISTS schedules_playlist_or_layout;

ALTER TABLE schedules DROP COLUMN IF EXISTS layout_id;

ALTER TABLE schedules ALTER COLUMN playlist_id SET NOT NULL;
