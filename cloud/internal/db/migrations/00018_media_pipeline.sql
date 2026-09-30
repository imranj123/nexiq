-- P8: media lives in object storage, content-addressed, processed by the
-- media worker (docs/superpowers/plans/2026-09-27-p8-media-and-playback.md).
--
-- A media item's files are its renditions: `original` (what was uploaded or
-- imported), `image` (what screens show of a picture), `h264` and `hevc`
-- (what screens play of a video, by board). Each is an object at
-- media/<org>/<sha256>, so the manifest can name it by checksum and a
-- screen can verify what it downloaded.
--
-- Rows from before P8 keep their `url` (a web link, or the file inline as a
-- data: URL) and status `ready` with no sha256: screens go on showing them
-- from that URL until the worker's one-shot import has stored them, so
-- nothing blanks while the migration runs.

-- +goose Up
ALTER TABLE media_assets
    ADD COLUMN status TEXT NOT NULL DEFAULT 'ready'
        CHECK (status IN ('uploading', 'importing', 'processing', 'ready', 'failed')),
    -- Why a failed item failed: a code the clients translate.
    ADD COLUMN error TEXT,
    -- The original's checksum; null until stored (or for a row from before P8).
    ADD COLUMN sha256 TEXT CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    ADD COLUMN content_type TEXT,
    ADD COLUMN width INTEGER CHECK (width > 0),
    ADD COLUMN height INTEGER CHECK (height > 0),
    ADD COLUMN duration_ms BIGINT CHECK (duration_ms >= 0),
    -- A JPEG preview for the consoles: thumbs/<org>/<thumb_sha256>.jpg.
    ADD COLUMN thumb_sha256 TEXT CHECK (thumb_sha256 ~ '^[0-9a-f]{64}$'),
    ADD COLUMN created_by TEXT;
ALTER TABLE media_assets ALTER COLUMN url SET DEFAULT '';

CREATE TABLE media_renditions (
    org_id       TEXT NOT NULL,
    media_id     TEXT NOT NULL,
    profile      TEXT NOT NULL CHECK (profile IN ('original', 'image', 'h264', 'hevc')),
    sha256       TEXT NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    size         BIGINT NOT NULL CHECK (size >= 0),
    content_type TEXT NOT NULL,
    width        INTEGER CHECK (width > 0),
    height       INTEGER CHECK (height > 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, media_id, profile),
    FOREIGN KEY (org_id, media_id) REFERENCES media_assets (org_id, id) ON DELETE CASCADE
);
-- The device asset endpoint finds an object by checksum within the org.
CREATE INDEX media_renditions_sha256 ON media_renditions (org_id, sha256);

-- A browser or phone uploading straight to storage, in parts.
CREATE TABLE media_uploads (
    org_id       TEXT NOT NULL,
    id           TEXT NOT NULL,
    media_id     TEXT NOT NULL,
    s3_upload_id TEXT NOT NULL,
    object_key   TEXT NOT NULL,
    size         BIGINT NOT NULL CHECK (size > 0),
    part_size    BIGINT NOT NULL CHECK (part_size > 0),
    content_type TEXT NOT NULL,
    created_by   TEXT,
    expires_at   TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, media_id) REFERENCES media_assets (org_id, id) ON DELETE CASCADE
);
CREATE INDEX media_uploads_expiry ON media_uploads (expires_at);

-- +goose StatementBegin
DO $$
DECLARE t TEXT;
BEGIN
    FOREACH t IN ARRAY ARRAY['media_renditions', 'media_uploads'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id))', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- A platform override of the plan's storage allowance; null means the plan's.
ALTER TABLE organizations ADD COLUMN storage_quota_bytes BIGINT CHECK (storage_quota_bytes >= 0);

-- +goose Down
ALTER TABLE organizations DROP COLUMN storage_quota_bytes;
DROP TABLE media_uploads;
DROP TABLE media_renditions;
ALTER TABLE media_assets ALTER COLUMN url DROP DEFAULT;
ALTER TABLE media_assets
    DROP COLUMN created_by,
    DROP COLUMN thumb_sha256,
    DROP COLUMN duration_ms,
    DROP COLUMN height,
    DROP COLUMN width,
    DROP COLUMN content_type,
    DROP COLUMN sha256,
    DROP COLUMN error,
    DROP COLUMN status;
