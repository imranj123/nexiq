-- +goose Up
-- Responses to POSTs that carried an Idempotency-Key, so a client that
-- retries after a lost response (a phone dropping off Wi-Fi mid-request)
-- gets the first answer instead of doing the thing twice. Keys belong to
-- the credential that sent them (principal: a hash of the session token),
-- so no one can read another's responses. status is NULL while the first
-- request is still running. Rows older than a day are purged.
CREATE TABLE idempotency_keys (
    principal    TEXT NOT NULL,
    key          TEXT NOT NULL,
    method       TEXT NOT NULL,
    path         TEXT NOT NULL,
    request_hash BYTEA NOT NULL,
    status       INT,
    content_type TEXT NOT NULL DEFAULT '',
    etag         TEXT NOT NULL DEFAULT '',
    body         BYTEA,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (principal, key)
);
CREATE INDEX idempotency_keys_created ON idempotency_keys (created_at);

-- +goose Down
DROP TABLE idempotency_keys;
