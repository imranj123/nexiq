-- +goose Up
-- Fixed-window counters for abuse controls (login, pairing guesses). Kept in
-- Postgres so every API replica enforces the same limit. The worker purges
-- expired windows.
CREATE TABLE rate_limits (
    key          TEXT PRIMARY KEY,
    window_start TIMESTAMPTZ NOT NULL DEFAULT now(),
    hits         INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX rate_limits_window ON rate_limits (window_start);

-- +goose Down
DROP TABLE rate_limits;
