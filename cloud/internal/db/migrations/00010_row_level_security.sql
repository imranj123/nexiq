-- +goose Up
-- Row-level security on every table that belongs to an organization: the
-- second lock behind the org filter each query already has.
--
-- A row is visible when its organization is the one the transaction named
-- (set_config('app.org_id', $1, true), see store.inOrg), or on a platform
-- connection (the pool opened with app.scope=platform: sign-in, the device
-- gateway, the platform console, jobs). A connection that names neither sees
-- nothing: the policies fail closed. The login owns these tables, so FORCE
-- makes the policies apply to it too; a superuser or BYPASSRLS login skips
-- them entirely, which is why the cloud refuses one outside development.
SELECT set_config('app.scope', 'platform', true);

CREATE FUNCTION tenant_visible(org text) RETURNS boolean
    LANGUAGE sql STABLE PARALLEL SAFE
    AS $$ SELECT org = current_setting('app.org_id', true)
              OR current_setting('app.scope', true) = 'platform' $$;

-- A device outside any organization (in inventory) holds nothing of one.
UPDATE devices SET workspace_id = NULL, group_id = NULL, playlist_id = NULL, layout_id = NULL
 WHERE org_id IS NULL
   AND (workspace_id IS NOT NULL OR group_id IS NOT NULL OR playlist_id IS NOT NULL OR layout_id IS NOT NULL);
ALTER TABLE devices ADD CONSTRAINT devices_refs_need_org CHECK (
    org_id IS NOT NULL
    OR (workspace_id IS NULL AND group_id IS NULL AND playlist_id IS NULL AND layout_id IS NULL));

-- References between an organization's rows carry the organization, so one
-- can never point into another tenant (composite foreign keys).
ALTER TABLE workspaces ADD CONSTRAINT workspaces_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE devices ADD CONSTRAINT devices_org_id_id_key UNIQUE (org_id, id);
UPDATE devices d SET workspace_id = NULL
 WHERE workspace_id IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM workspaces w WHERE w.id = d.workspace_id AND w.org_id = d.org_id);
-- With org_id now part of a key, an UPDATE that moves a device between
-- organizations (a claim) locks its row FOR UPDATE, and a foreign-key check
-- from another connection waits for it. A claim delivers the screen's
-- credential through the outbox inside its own transaction, so the outbox's
-- key would deadlock it. The outbox is a short-lived queue (messages expire
-- and are purged) for devices that are never deleted, so it needs no key.
ALTER TABLE device_outbox DROP CONSTRAINT device_outbox_device_id_fkey;
ALTER TABLE devices DROP CONSTRAINT devices_workspace_id_fkey;
ALTER TABLE devices ADD CONSTRAINT devices_workspace_fkey
    FOREIGN KEY (org_id, workspace_id) REFERENCES workspaces (org_id, id) ON DELETE SET NULL (workspace_id);

-- A support session's sign-in and handoff are in the organization it opens.
ALTER TABLE support_sessions ADD CONSTRAINT support_sessions_org_id_id_key UNIQUE (org_id, id);
ALTER TABLE sessions DROP CONSTRAINT sessions_support_session_id_fkey;
ALTER TABLE sessions ADD CONSTRAINT sessions_support_session_fkey
    FOREIGN KEY (org_id, support_session_id) REFERENCES support_sessions (org_id, id) ON DELETE CASCADE;
ALTER TABLE handoff_codes DROP CONSTRAINT handoff_codes_support_session_id_fkey;
ALTER TABLE handoff_codes ADD CONSTRAINT handoff_codes_support_session_fkey
    FOREIGN KEY (org_id, support_session_id) REFERENCES support_sessions (org_id, id) ON DELETE CASCADE;

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['workspaces', 'devices', 'records', 'memberships', 'invites', 'sessions',
                             'login_challenges', 'handoff_codes', 'support_sessions', 'slug_history',
                             'audit_log', 'fleet_snapshots'] LOOP
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id))', t);
    END LOOP;
END $$;
-- +goose StatementEnd

-- An organization sees its own row and no other.
ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE organizations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON organizations USING (tenant_visible(id)) WITH CHECK (tenant_visible(id));

-- +goose Down
SELECT set_config('app.scope', 'platform', true);
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
    FOREACH t IN ARRAY ARRAY['organizations', 'workspaces', 'devices', 'records', 'memberships', 'invites',
                             'sessions', 'login_challenges', 'handoff_codes', 'support_sessions',
                             'slug_history', 'audit_log', 'fleet_snapshots'] LOOP
        EXECUTE format('DROP POLICY tenant_isolation ON %I', t);
        EXECUTE format('ALTER TABLE %I NO FORCE ROW LEVEL SECURITY', t);
        EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', t);
    END LOOP;
END $$;
-- +goose StatementEnd
ALTER TABLE handoff_codes DROP CONSTRAINT handoff_codes_support_session_fkey;
ALTER TABLE handoff_codes ADD CONSTRAINT handoff_codes_support_session_id_fkey
    FOREIGN KEY (support_session_id) REFERENCES support_sessions (id) ON DELETE CASCADE;
ALTER TABLE sessions DROP CONSTRAINT sessions_support_session_fkey;
ALTER TABLE sessions ADD CONSTRAINT sessions_support_session_id_fkey
    FOREIGN KEY (support_session_id) REFERENCES support_sessions (id) ON DELETE CASCADE;
ALTER TABLE support_sessions DROP CONSTRAINT support_sessions_org_id_id_key;
ALTER TABLE devices DROP CONSTRAINT devices_workspace_fkey;
ALTER TABLE devices ADD CONSTRAINT devices_workspace_id_fkey
    FOREIGN KEY (workspace_id) REFERENCES workspaces (id) ON DELETE SET NULL;
ALTER TABLE devices DROP CONSTRAINT devices_org_id_id_key;
ALTER TABLE device_outbox ADD CONSTRAINT device_outbox_device_id_fkey
    FOREIGN KEY (device_id) REFERENCES devices (id) ON DELETE CASCADE;
ALTER TABLE workspaces DROP CONSTRAINT workspaces_org_id_id_key;
ALTER TABLE devices DROP CONSTRAINT devices_refs_need_org;
DROP FUNCTION tenant_visible(text);
