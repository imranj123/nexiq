-- +goose Up
-- The fleet-wide stop for OS updates: while this one row exists, no rollout
-- advances or offers, none starts or resumes, and no screen is offered an
-- update by hand. Platform staff set and clear it (api/ota_freeze.go).
CREATE TABLE ota_freeze (
    singleton  BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (singleton),
    reason     TEXT NOT NULL CHECK (length(reason) BETWEEN 1 AND 500),
    frozen_by  TEXT NOT NULL,
    frozen_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- +goose Down
DROP TABLE ota_freeze;
