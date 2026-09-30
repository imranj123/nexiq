-- +goose Up
-- Features a platform administrator turned on for one organization, beyond
-- what its plan includes (internal/features): pilots of unfinished ones such
-- as video walls.
ALTER TABLE organizations ADD COLUMN features TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE organizations DROP COLUMN features;
