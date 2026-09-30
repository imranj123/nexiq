-- +goose Up
-- Account deletion (P11): the audit log stays append-only, but a deleted
-- account's personal data comes out of it. A transaction that sets
-- nexiq.audit_erase may clear the actor's address, IP and user agent, to
-- NULL and nothing else; every other column must stay as it was.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION audit_log_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- Only the retention purge, which sets this for its own transaction,
    -- may delete.
    IF TG_OP = 'DELETE' AND current_setting('nexiq.audit_purge', true) = 'on' THEN
        RETURN OLD;
    END IF;
    -- Only account deletion may change a row, and only to forget who the
    -- actor was.
    IF TG_OP = 'UPDATE' AND current_setting('nexiq.audit_erase', true) = 'on'
       AND NEW.actor_email IS NULL AND NEW.ip IS NULL AND NEW.user_agent IS NULL
       AND (NEW.id, NEW.at, NEW.org_id, NEW.actor_type, NEW.actor_id, NEW.support_session_id,
            NEW.action, NEW.target_type, NEW.target_id, NEW.request_id, NEW.details)
           IS NOT DISTINCT FROM
           (OLD.id, OLD.at, OLD.org_id, OLD.actor_type, OLD.actor_id, OLD.support_session_id,
            OLD.action, OLD.target_type, OLD.target_id, OLD.request_id, OLD.details) THEN
        RETURN NEW;
    END IF;
    RAISE EXCEPTION 'the audit log is append-only' USING ERRCODE = '42501';
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION audit_log_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('nexiq.audit_purge', true) = 'on' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'the audit log is append-only' USING ERRCODE = '42501';
END $$;
-- +goose StatementEnd
