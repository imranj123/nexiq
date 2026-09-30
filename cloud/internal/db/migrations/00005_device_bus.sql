-- +goose Up
-- Presence and message delivery for devices, now that the API and the device
-- gateway run as separate processes (cloud/internal/devicebus).

-- Each gateway replica refreshes its row every 30 seconds. A replica that
-- stops (a crash, a lost network) goes stale, and so do its sessions: presence
-- never depends on a clean shutdown, and it costs one write per replica.
CREATE TABLE gateway_instances (
    instance_id TEXT PRIMARY KEY,
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    seen_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- The socket a device holds, and on which replica. A newer connection
-- replaces the row, which tells the replica holding the older one to close it.
CREATE TABLE device_sessions (
    device_id    TEXT PRIMARY KEY REFERENCES devices(id) ON DELETE CASCADE,
    session_id   TEXT NOT NULL,
    instance_id  TEXT NOT NULL REFERENCES gateway_instances(instance_id) ON DELETE CASCADE,
    connected_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX device_sessions_instance ON device_sessions (instance_id);

-- +goose StatementBegin
-- device_online is the one definition of "online": the device holds a socket
-- on a replica that is still alive. 90 seconds is three missed heartbeats.
CREATE FUNCTION device_online(p_device_id TEXT) RETURNS BOOLEAN
LANGUAGE sql STABLE AS $$
    SELECT EXISTS (
        SELECT 1
        FROM device_sessions s
        JOIN gateway_instances g ON g.instance_id = s.instance_id
        WHERE s.device_id = p_device_id
          AND g.seen_at > now() - interval '90 seconds')
$$;
-- +goose StatementEnd

-- Messages for devices. NOTIFY carries only "<device_id> <id>" (payloads are
-- capped at 8 KB); the replica holding the socket claims the row, writes the
-- message and records the outcome, which a waiting sender reads. Rows are
-- never queued for an offline device, and expire after a few seconds.
CREATE TABLE device_outbox (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    device_id    TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    body         JSONB NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    claimed_at   TIMESTAMPTZ,
    claimed_by   TEXT,
    delivered_at TIMESTAMPTZ,
    failed_at    TIMESTAMPTZ
);
CREATE INDEX device_outbox_pending ON device_outbox (device_id, id) WHERE claimed_at IS NULL;
CREATE INDEX device_outbox_created ON device_outbox (created_at);

-- +goose StatementBegin
-- device_outbox_send queues a message for an online device and rings the
-- doorbell (delivered when the calling transaction commits). It returns NULL,
-- queueing nothing, when the device is offline.
CREATE FUNCTION device_outbox_send(p_device_id TEXT, p_body JSONB, p_ttl INTERVAL) RETURNS BIGINT
LANGUAGE plpgsql AS $$
DECLARE
    v_id BIGINT;
BEGIN
    IF NOT device_online(p_device_id) THEN
        RETURN NULL;
    END IF;
    INSERT INTO device_outbox (device_id, body, expires_at)
    VALUES (p_device_id, p_body, now() + p_ttl)
    RETURNING id INTO v_id;
    PERFORM pg_notify('nexiq_device_outbox', p_device_id || ' ' || v_id);
    RETURN v_id;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION device_outbox_send(TEXT, JSONB, INTERVAL);
DROP TABLE device_outbox;
DROP FUNCTION device_online(TEXT);
DROP TABLE device_sessions;
DROP TABLE gateway_instances;
