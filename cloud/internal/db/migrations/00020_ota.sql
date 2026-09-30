-- +goose Up
-- OTA end to end (P10, ADR 0015).
--
-- A release is one signed RAUC bundle for one `compatible` (the board
-- family), on a channel. A rollout offers a release to that channel's
-- screens in stages (device-hash cohorts), watching failures and rollbacks
-- and halting on its own. An attempt is one screen's run through an offer,
-- as the screen reports it. Expand only: the previous release ignores all
-- of it.

-- ── Releases (platform-owned) ───────────────────────────────────────────────
CREATE TABLE os_releases (
    id          TEXT PRIMARY KEY,
    version     TEXT NOT NULL CHECK (version ~ '^[0-9A-Za-z][0-9A-Za-z.+~-]{0,63}$'),
    compatible  TEXT NOT NULL CHECK (compatible ~ '^[a-z0-9][a-z0-9_-]{1,63}$'),
    channel     TEXT NOT NULL CHECK (channel IN ('dev', 'beta', 'stable')),
    -- uploading → verifying → ready | failed; yanked withdraws a ready one.
    status      TEXT NOT NULL DEFAULT 'uploading'
        CHECK (status IN ('uploading', 'verifying', 'ready', 'failed', 'yanked')),
    -- The bundle's storage key and its multipart upload while uploading.
    bundle_key  TEXT NOT NULL,
    upload_id   TEXT,
    -- Set by the worker once it has read the stored bundle.
    sha256      TEXT CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    size        BIGINT CHECK (size > 0),
    declared_size BIGINT NOT NULL CHECK (declared_size > 0),
    notes       TEXT NOT NULL DEFAULT '',
    error       TEXT,
    created_by  TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    ready_at    TIMESTAMPTZ,
    yanked_at   TIMESTAMPTZ,
    UNIQUE (compatible, version)
);

-- ── Rollouts (platform-owned) ───────────────────────────────────────────────
CREATE TABLE ota_rollouts (
    id                TEXT PRIMARY KEY,
    release_id        TEXT NOT NULL REFERENCES os_releases (id),
    -- Copied from the release, for the one-active-rollout rule.
    compatible        TEXT NOT NULL,
    channel           TEXT NOT NULL CHECK (channel IN ('dev', 'beta', 'stable')),
    status            TEXT NOT NULL DEFAULT 'running'
        CHECK (status IN ('running', 'paused', 'halted', 'completed', 'cancelled')),
    -- Percent of the eligible fleet at each stage, rising to 100.
    stages            INT[] NOT NULL DEFAULT '{1,10,50,100}',
    stage             INT NOT NULL DEFAULT 0 CHECK (stage >= 0),
    stage_started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- How long each stage runs before the next, if it stays healthy.
    soak_seconds      INT NOT NULL DEFAULT 86400 CHECK (soak_seconds >= 0),
    -- Auto-halt: over these shares of finished attempts (once min_sample
    -- have finished), the rollout stops and pending offers are withdrawn.
    max_failure_rate  REAL NOT NULL DEFAULT 0.05 CHECK (max_failure_rate BETWEEN 0 AND 1),
    max_rollback_rate REAL NOT NULL DEFAULT 0.02 CHECK (max_rollback_rate BETWEEN 0 AND 1),
    min_sample        INT NOT NULL DEFAULT 5 CHECK (min_sample >= 1),
    -- Mandatory also reaches organizations that turned automatic updates off.
    mandatory         BOOLEAN NOT NULL DEFAULT false,
    -- When screens install, in their local time, unless their organization
    -- set its own window.
    window_start      TEXT CHECK (window_start ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    window_end        TEXT CHECK (window_end ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    halted_reason     TEXT,
    created_by        TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at       TIMESTAMPTZ,
    CHECK ((window_start IS NULL) = (window_end IS NULL))
);
-- One rollout at a time per board family and channel.
CREATE UNIQUE INDEX ota_rollouts_active ON ota_rollouts (compatible, channel)
    WHERE status IN ('running', 'paused');

-- ── Attempts (one screen, one offer) ────────────────────────────────────────
-- org_id is the screen's organization when offered (NULL in inventory), so
-- a tenant sees its own screens' history; there is no key to devices, which
-- change organization (as in device_outbox).
CREATE TABLE ota_attempts (
    offer_id     TEXT PRIMARY KEY,
    rollout_id   TEXT REFERENCES ota_rollouts (id) ON DELETE CASCADE,
    release_id   TEXT NOT NULL REFERENCES os_releases (id),
    device_id    TEXT NOT NULL,
    org_id       TEXT REFERENCES organizations (id) ON DELETE SET NULL,
    from_version TEXT NOT NULL DEFAULT '',
    phase        TEXT NOT NULL DEFAULT 'offered' CHECK (phase IN ('offered', 'downloading', 'verifying',
        'installing', 'reboot_pending', 'confirming', 'succeeded', 'failed', 'rolled_back', 'deferred', 'cancelled')),
    progress     REAL CHECK (progress BETWEEN 0 AND 1),
    slot         TEXT,
    error_code   TEXT,
    -- Who asked: a rollout, or someone pressing "update now".
    requested_by TEXT REFERENCES users (id) ON DELETE SET NULL,
    offered_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at  TIMESTAMPTZ
);
CREATE UNIQUE INDEX ota_attempts_rollout_device ON ota_attempts (rollout_id, device_id) WHERE rollout_id IS NOT NULL;
CREATE INDEX ota_attempts_device ON ota_attempts (device_id, offered_at DESC);
CREATE INDEX ota_attempts_open ON ota_attempts (rollout_id) WHERE finished_at IS NULL;
ALTER TABLE ota_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE ota_attempts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ota_attempts USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id));

-- What a screen can install: RAUC's compatible string, from its hello
-- (with the capabilities it declares, which it now also keeps current).
ALTER TABLE devices ADD COLUMN compatible TEXT NOT NULL DEFAULT '';
CREATE INDEX devices_compatible ON devices (compatible) WHERE compatible <> '';

-- ── An organization's update policy ─────────────────────────────────────────
ALTER TABLE organizations
    -- dev is for NEXIQ's own organizations; customers choose beta or stable.
    ADD COLUMN update_channel      TEXT NOT NULL DEFAULT 'stable' CHECK (update_channel IN ('dev', 'beta', 'stable')),
    ADD COLUMN auto_update         BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN update_window_start TEXT CHECK (update_window_start ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    ADD COLUMN update_window_end   TEXT CHECK (update_window_end ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    ADD CONSTRAINT organizations_update_window CHECK ((update_window_start IS NULL) = (update_window_end IS NULL));

-- +goose Down
ALTER TABLE organizations
    DROP CONSTRAINT organizations_update_window,
    DROP COLUMN update_channel,
    DROP COLUMN auto_update,
    DROP COLUMN update_window_start,
    DROP COLUMN update_window_end;
DROP INDEX devices_compatible;
ALTER TABLE devices DROP COLUMN compatible;
DROP TABLE ota_attempts;
DROP TABLE ota_rollouts;
DROP TABLE os_releases;
