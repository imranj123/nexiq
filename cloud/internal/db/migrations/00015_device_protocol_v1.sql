-- +goose Up
-- Device protocol v1 (expand): a device is its P-256 key, pairing codes and
-- claim links are issued by the cloud, a phone can mint a claim intent
-- before it joins a screen's setup network, and commands queue until the
-- screen takes them. The legacy token and pairing-code columns go in a
-- later migration, once nothing reads them.
SELECT set_config('app.scope', 'platform', true);

ALTER TABLE devices
    ADD COLUMN public_key               BYTEA,
    ADD COLUMN board                    TEXT        NOT NULL DEFAULT '',
    ADD COLUMN enrolled_at              TIMESTAMPTZ,
    ADD COLUMN timezone                 TEXT        NOT NULL DEFAULT '',
    ADD COLUMN versions                 JSONB       NOT NULL DEFAULT '{}',
    ADD COLUMN slot                     TEXT        NOT NULL DEFAULT '',
    ADD COLUMN manifest_etag            TEXT        NOT NULL DEFAULT '',
    ADD COLUMN manifest_version         BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN applied_manifest_version BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN manifest_status          TEXT        NOT NULL DEFAULT '',
    ADD COLUMN pop_acked_seq            BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN session_epoch            BIGINT      NOT NULL DEFAULT 0,
    ADD COLUMN last_boot_id             TEXT        NOT NULL DEFAULT '',
    ADD COLUMN clone_strikes            INT         NOT NULL DEFAULT 0,
    ADD COLUMN clone_strike_at          TIMESTAMPTZ,
    ADD COLUMN clone_suspected_at       TIMESTAMPTZ;
CREATE UNIQUE INDEX devices_public_key ON devices (public_key) WHERE public_key IS NOT NULL;

-- A session is one socket; the epoch orders sessions of the same device, so
-- a late detach from an older socket never removes a newer one.
ALTER TABLE device_sessions
    ADD COLUMN epoch   BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN boot_id TEXT   NOT NULL DEFAULT '';

-- The code and link an unclaimed screen shows. Only hashes are kept; the
-- screen holds the codes. Before a claim a device has no organization, so
-- this is platform data.
CREATE TABLE device_pairing (
    device_id  TEXT PRIMARY KEY REFERENCES devices (id) ON DELETE CASCADE,
    code_hash  TEXT NOT NULL UNIQUE,
    link_hash  TEXT NOT NULL UNIQUE,
    issued_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL
);

-- A phone's promise to claim whichever screen presents this token: minted
-- while the phone is online, handed to the screen over its setup network,
-- and redeemed by the screen's hello.
CREATE TABLE claim_intents (
    org_id          TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id              TEXT NOT NULL,
    token_hash      TEXT NOT NULL UNIQUE,
    workspace_id    TEXT,
    name            TEXT NOT NULL DEFAULT '',
    created_by      TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL,
    used_at         TIMESTAMPTZ,
    -- Which screen redeemed it (a record: the screen may leave the org later).
    device_id       TEXT,
    rejected_reason TEXT CHECK (rejected_reason IN ('used', 'wrong_org', 'invalid')),
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, workspace_id) REFERENCES workspaces (org_id, id) ON DELETE CASCADE
);

-- Commands wait here until the screen takes them, and keep their outcome.
CREATE TABLE device_commands (
    org_id       TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    id           TEXT NOT NULL,
    device_id    TEXT NOT NULL,
    name         TEXT NOT NULL CHECK (name IN ('reboot', 'display_power', 'identify', 'screenshot',
                                               'refresh', 'clear_cache', 'upload_logs', 'factory_reset')),
    args         JSONB NOT NULL DEFAULT '{}',
    status       TEXT NOT NULL DEFAULT 'queued'
                 CHECK (status IN ('queued', 'sent', 'succeeded', 'failed', 'unsupported', 'expired')),
    error        TEXT NOT NULL DEFAULT '',
    result       JSONB,
    created_by   TEXT REFERENCES users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    sent_at      TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    PRIMARY KEY (org_id, id),
    FOREIGN KEY (org_id, device_id) REFERENCES devices (org_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX device_commands_id ON device_commands (id);
CREATE INDEX device_commands_waiting ON device_commands (device_id, created_at) WHERE status = 'queued';
CREATE INDEX device_commands_by_device ON device_commands (org_id, device_id, created_at DESC);

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['claim_intents', 'device_commands'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id))', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- A screen leaving its organization takes nothing of it along: its queued
-- commands and history go too, and its pairing code is withdrawn.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION devices_leave_org() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.org_id IS NOT NULL AND OLD.org_id IS DISTINCT FROM NEW.org_id THEN
        DELETE FROM schedule_devices WHERE org_id = OLD.org_id AND device_id = OLD.id;
        UPDATE wall_panels SET device_id = NULL WHERE org_id = OLD.org_id AND device_id = OLD.id;
        DELETE FROM device_commands WHERE org_id = OLD.org_id AND device_id = OLD.id;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd

-- +goose Down
SELECT set_config('app.scope', 'platform', true);
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION devices_leave_org() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.org_id IS NOT NULL AND OLD.org_id IS DISTINCT FROM NEW.org_id THEN
        DELETE FROM schedule_devices WHERE org_id = OLD.org_id AND device_id = OLD.id;
        UPDATE wall_panels SET device_id = NULL WHERE org_id = OLD.org_id AND device_id = OLD.id;
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
DROP TABLE device_commands, claim_intents, device_pairing;
ALTER TABLE device_sessions DROP COLUMN epoch, DROP COLUMN boot_id;
DROP INDEX devices_public_key;
ALTER TABLE devices
    DROP COLUMN public_key, DROP COLUMN board, DROP COLUMN enrolled_at, DROP COLUMN timezone,
    DROP COLUMN versions, DROP COLUMN slot, DROP COLUMN manifest_etag, DROP COLUMN manifest_version,
    DROP COLUMN applied_manifest_version, DROP COLUMN manifest_status, DROP COLUMN pop_acked_seq,
    DROP COLUMN session_epoch, DROP COLUMN last_boot_id, DROP COLUMN clone_strikes,
    DROP COLUMN clone_strike_at, DROP COLUMN clone_suspected_at;
