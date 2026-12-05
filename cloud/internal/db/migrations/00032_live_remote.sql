-- +goose Up
ALTER TABLE device_outbox ADD COLUMN session_id TEXT;
ALTER TABLE device_commands DROP CONSTRAINT device_commands_status_check;
ALTER TABLE device_commands ADD CONSTRAINT device_commands_status_check
CHECK (status IN ('queued','sent','accepted','succeeded','failed','unsupported','expired'));
-- Historical queued navigation input must never replay on reconnect.
UPDATE device_commands SET status = 'expired', completed_at = now()
WHERE name = 'key' AND status = 'queued';
-- +goose StatementBegin
CREATE FUNCTION device_outbox_send_live(p_device_id TEXT, p_body JSONB, p_expires TIMESTAMPTZ) RETURNS BIGINT
LANGUAGE plpgsql AS $$
DECLARE v_id BIGINT;
BEGIN
    INSERT INTO device_outbox (device_id, body, expires_at, session_id)
    SELECT s.device_id, p_body, LEAST(p_expires, now() + interval '2 seconds'), s.session_id
    FROM device_sessions s JOIN gateway_instances g USING (instance_id)
    WHERE s.device_id = p_device_id AND g.seen_at > now() - interval '90 seconds'
      AND p_expires > now()
    RETURNING id INTO v_id;
    IF v_id IS NOT NULL THEN
        PERFORM pg_notify('nexiq_device_outbox', p_device_id || ' ' || v_id);
    END IF;
    RETURN v_id;
END
$$;
-- +goose StatementEnd
-- +goose Down
-- Acceptance did not prove player execution. Keep the uncertainty on rollback.
UPDATE device_commands SET status = 'expired', completed_at = COALESCE(completed_at, now())
WHERE status = 'accepted';
ALTER TABLE device_commands DROP CONSTRAINT device_commands_status_check;
ALTER TABLE device_commands ADD CONSTRAINT device_commands_status_check
CHECK (status IN ('queued','sent','succeeded','failed','unsupported','expired'));
DROP FUNCTION device_outbox_send_live(TEXT, JSONB, TIMESTAMPTZ);
ALTER TABLE device_outbox DROP COLUMN session_id;
