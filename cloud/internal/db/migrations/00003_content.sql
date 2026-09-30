-- +goose Up
-- Org-scoped content. The body is the document the admin and phone already
-- speak; the primary key keeps one tenant from reading another's rows.
CREATE TABLE records (
    org_id     TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    id         TEXT NOT NULL,
    body       JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, kind, id)
);

-- +goose Down
DROP TABLE records;
