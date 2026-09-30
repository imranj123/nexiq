-- +goose Up
-- Identity v2 (ADR 0001, 0002). An account is global: it belongs to
-- organizations through memberships, or it is platform staff, never both.
-- Sessions are bound to a host and an organization; MFA, the email flows,
-- support sessions and an append-only audit log arrive with it.
--
-- Not N-1 compatible: the previous release reads users.org_id and users.role.
-- This runs once, before launch; later migrations are expand/contract again.

-- ── Organizations ───────────────────────────────────────────────────────────
ALTER TABLE organizations
    ADD COLUMN plan              TEXT NOT NULL DEFAULT 'standard',
    ADD COLUMN mfa_required      BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN suspension_reason TEXT,
    ADD COLUMN deleted_at        TIMESTAMPTZ,
    ADD COLUMN updated_at        TIMESTAMPTZ NOT NULL DEFAULT now();

-- A slug is a DNS label, and a slug an organization gave up keeps pointing
-- at it (301) rather than being handed to someone else.
CREATE TABLE slug_history (
    slug       TEXT PRIMARY KEY,
    org_id     TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX slug_history_org ON slug_history (org_id);

-- +goose StatementBegin
CREATE FUNCTION organizations_slug_free() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM slug_history WHERE slug = NEW.slug AND org_id <> NEW.id) THEN
        RAISE EXCEPTION 'slug % belonged to another organization', NEW.slug USING ERRCODE = '23505';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER organizations_slug_free BEFORE INSERT OR UPDATE OF slug ON organizations
    FOR EACH ROW EXECUTE FUNCTION organizations_slug_free();

-- ── Accounts ────────────────────────────────────────────────────────────────
ALTER TABLE users
    ADD COLUMN platform_role       TEXT CHECK (platform_role IN ('platform_admin', 'platform_support')),
    ADD COLUMN email_verified_at   TIMESTAMPTZ,
    -- The TOTP secret, sealed with NEXIQ_DATA_KEY; MFA is on when enabled_at is set.
    ADD COLUMN mfa_secret          TEXT,
    ADD COLUMN mfa_enabled_at      TIMESTAMPTZ,
    -- The last TOTP time step accepted: a code works once.
    ADD COLUMN mfa_last_step       BIGINT,
    ADD COLUMN password_changed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN last_login_at       TIMESTAMPTZ,
    ADD COLUMN updated_at          TIMESTAMPTZ NOT NULL DEFAULT now();

CREATE TABLE memberships (
    org_id        TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id       TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role          TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'publisher', 'editor', 'viewer')),
    -- NULL: every workspace. Otherwise the workspaces this member may touch.
    workspace_ids TEXT[],
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, user_id)
);
CREATE INDEX memberships_user ON memberships (user_id);

-- Fold the old one-org accounts into memberships and platform roles. Every
-- existing account was created by an operator, so its address counts as
-- verified.
INSERT INTO memberships (org_id, user_id, role)
SELECT org_id, id, CASE role WHEN 'org_owner' THEN 'owner' ELSE 'editor' END
FROM users WHERE org_id IS NOT NULL;
UPDATE users SET platform_role = 'platform_admin' WHERE role = 'master_admin';
UPDATE users SET email_verified_at = created_at;
ALTER TABLE users DROP CONSTRAINT users_master_admin_has_no_org;
DROP INDEX users_org_id_idx;
ALTER TABLE users DROP COLUMN org_id, DROP COLUMN role;
-- Invitations have their own table now.
UPDATE users SET status = 'disabled' WHERE status = 'invited';
ALTER TABLE users DROP CONSTRAINT users_status_check;
ALTER TABLE users ADD CONSTRAINT users_status_check CHECK (status IN ('active', 'disabled'));

-- Staff and members are disjoint: a staff credential can never carry tenant
-- access, which only a support session grants.
-- +goose StatementBegin
CREATE FUNCTION memberships_not_staff() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM users WHERE id = NEW.user_id AND platform_role IS NOT NULL) THEN
        RAISE EXCEPTION 'platform staff cannot be members of an organization' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END $$;
CREATE FUNCTION users_staff_without_memberships() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.platform_role IS NOT NULL AND EXISTS (SELECT 1 FROM memberships WHERE user_id = NEW.id) THEN
        RAISE EXCEPTION 'an organization member cannot become platform staff' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER memberships_not_staff BEFORE INSERT OR UPDATE OF user_id ON memberships
    FOR EACH ROW EXECUTE FUNCTION memberships_not_staff();
CREATE TRIGGER users_staff_without_memberships BEFORE INSERT OR UPDATE OF platform_role ON users
    FOR EACH ROW EXECUTE FUNCTION users_staff_without_memberships();

-- Single-use MFA recovery codes, stored as hashes.
CREATE TABLE recovery_codes (
    user_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash TEXT NOT NULL,
    used_at   TIMESTAMPTZ,
    PRIMARY KEY (user_id, code_hash)
);

-- ── Support sessions ────────────────────────────────────────────────────────
-- Staff reach a tenant only through one of these: time-boxed, with a reason,
-- audited, and ended early by revoking it.
CREATE TABLE support_sessions (
    id         TEXT PRIMARY KEY,
    org_id     TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    staff_id   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    reason     TEXT NOT NULL,
    access     TEXT NOT NULL CHECK (access IN ('admin', 'viewer')),
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    ended_at   TIMESTAMPTZ
);
CREATE INDEX support_sessions_org ON support_sessions (org_id, started_at DESC);

-- ── Sessions ────────────────────────────────────────────────────────────────
-- Old sessions carry no org or host binding: everyone signs in again.
DELETE FROM sessions;
ALTER TABLE sessions
    -- platform: staff on admin.<domain>. account: signed in, no org yet
    -- (picking one). org: acting in one organization.
    ADD COLUMN scope              TEXT NOT NULL CHECK (scope IN ('platform', 'account', 'org')),
    ADD COLUMN kind               TEXT NOT NULL CHECK (kind IN ('web', 'mobile')),
    ADD COLUMN org_id             TEXT REFERENCES organizations(id) ON DELETE CASCADE,
    -- The host a web session's cookie was issued for; it is valid nowhere else.
    ADD COLUMN host               TEXT,
    ADD COLUMN idle_timeout       INTERVAL NOT NULL,
    ADD COLUMN idle_expires_at    TIMESTAMPTZ NOT NULL,
    ADD COLUMN support_session_id TEXT REFERENCES support_sessions(id) ON DELETE CASCADE,
    -- When the second factor was last proven in this session's sign-in.
    ADD COLUMN mfa_at             TIMESTAMPTZ,
    ADD COLUMN user_agent         TEXT NOT NULL DEFAULT '',
    ADD COLUMN ip                 TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT sessions_org_scope CHECK ((scope = 'org') = (org_id IS NOT NULL)),
    ADD CONSTRAINT sessions_web_host CHECK (kind = 'mobile' OR host IS NOT NULL),
    ADD CONSTRAINT sessions_support_org CHECK (support_session_id IS NULL OR scope = 'org');
CREATE INDEX sessions_org ON sessions (org_id);

-- A password is right but a second factor is still due: the sign-in waits
-- here, holding what the session will be once the code checks out.
CREATE TABLE login_challenges (
    id             TEXT PRIMARY KEY,
    token_hash     TEXT NOT NULL UNIQUE,
    user_id        TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose        TEXT NOT NULL CHECK (purpose IN ('verify', 'enroll')),
    scope          TEXT NOT NULL CHECK (scope IN ('platform', 'account', 'org')),
    kind           TEXT NOT NULL CHECK (kind IN ('web', 'mobile')),
    org_id         TEXT REFERENCES organizations(id) ON DELETE CASCADE,
    host           TEXT,
    -- During enrollment: the sealed secret being confirmed.
    pending_secret TEXT,
    attempts       INT NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at     TIMESTAMPTZ NOT NULL
);
CREATE INDEX login_challenges_expiry ON login_challenges (expires_at);

-- One-time codes that carry a sign-in from one host to another: app. to a
-- tenant, the console to a support session.
CREATE TABLE handoff_codes (
    code_hash          TEXT PRIMARY KEY,
    user_id            TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    org_id             TEXT NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    host               TEXT NOT NULL,
    support_session_id TEXT REFERENCES support_sessions(id) ON DELETE CASCADE,
    mfa_at             TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at         TIMESTAMPTZ NOT NULL,
    used_at            TIMESTAMPTZ
);

-- ── Email flows ─────────────────────────────────────────────────────────────
CREATE TABLE email_tokens (
    token_hash TEXT PRIMARY KEY,
    purpose    TEXT NOT NULL CHECK (purpose IN ('verify_email', 'reset_password')),
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    email      TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ
);
CREATE INDEX email_tokens_user ON email_tokens (user_id, purpose);

-- An invitation into an organization (role, optional workspace scope) or onto
-- the platform staff (platform_role).
CREATE TABLE invites (
    id            TEXT PRIMARY KEY,
    token_hash    TEXT NOT NULL UNIQUE,
    email         TEXT NOT NULL,
    org_id        TEXT REFERENCES organizations(id) ON DELETE CASCADE,
    role          TEXT CHECK (role IN ('owner', 'admin', 'publisher', 'editor', 'viewer')),
    workspace_ids TEXT[],
    platform_role TEXT CHECK (platform_role IN ('platform_admin', 'platform_support')),
    invited_by    TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at    TIMESTAMPTZ NOT NULL,
    accepted_at   TIMESTAMPTZ,
    revoked_at    TIMESTAMPTZ,
    CONSTRAINT invites_target CHECK (
        (org_id IS NOT NULL AND role IS NOT NULL AND platform_role IS NULL)
        OR (org_id IS NULL AND role IS NULL AND workspace_ids IS NULL AND platform_role IS NOT NULL))
);
-- One open invitation per address and destination; a new one replaces it.
CREATE UNIQUE INDEX invites_open ON invites (coalesce(org_id, ''), lower(email))
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

-- ── Inventory ───────────────────────────────────────────────────────────────
-- A serial names one unit: imports and linking by serial rely on it. Units
-- that registered themselves without one keep ''.
CREATE UNIQUE INDEX devices_serial_unique ON devices (serial) WHERE serial <> '';

-- ── Audit ───────────────────────────────────────────────────────────────────
-- Append-only. org_id has no foreign key: the trail outlives the organization
-- for its retention period (the purge job opts in to deleting old rows).
CREATE TABLE audit_log (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at                 TIMESTAMPTZ NOT NULL DEFAULT now(),
    org_id             TEXT,
    actor_type         TEXT NOT NULL CHECK (actor_type IN ('user', 'staff', 'system', 'anonymous')),
    actor_id           TEXT,
    actor_email        TEXT,
    support_session_id TEXT,
    action             TEXT NOT NULL,
    target_type        TEXT,
    target_id          TEXT,
    ip                 TEXT,
    user_agent         TEXT,
    request_id         TEXT,
    details            JSONB NOT NULL DEFAULT '{}'
);
CREATE INDEX audit_log_org ON audit_log (org_id, id DESC);
CREATE INDEX audit_log_actor ON audit_log (actor_id, id DESC);
CREATE INDEX audit_log_action ON audit_log (action, id DESC);

-- +goose StatementBegin
CREATE FUNCTION audit_log_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- Only the retention purge, which sets this for its own transaction,
    -- may delete; nothing may change a row.
    IF TG_OP = 'DELETE' AND current_setting('nexiq.audit_purge', true) = 'on' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'the audit log is append-only' USING ERRCODE = '42501';
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_log_append_only BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION audit_log_append_only();
CREATE TRIGGER audit_log_no_truncate BEFORE TRUNCATE ON audit_log
    FOR EACH STATEMENT EXECUTE FUNCTION audit_log_append_only();

-- +goose Down
SELECT 'identity v2 is forward-only';
