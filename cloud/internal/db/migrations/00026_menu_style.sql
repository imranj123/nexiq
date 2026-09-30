-- +goose Up
-- How a published menu is drawn: preset, colours, and what each item shows.
-- Screens keep the copy inside `published` until the next publish.
SELECT set_config('app.scope', 'platform', true);

ALTER TABLE menus ADD COLUMN style JSONB NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE menus DROP COLUMN style;
