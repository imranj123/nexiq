-- +goose Up
-- Proof of play: one row per item a screen showed (or failed to), sent in
-- batches over the device socket (pop_batch) and acknowledged once stored.
-- Partitioned by month on started_at, so a month's rows go with one DROP
-- when they age out (retention: 13 months). Row-level security applies to
-- the parent and to every partition, because a partition can be queried
-- on its own.
SELECT set_config('app.scope', 'platform', true);

CREATE TABLE play_events (
    org_id         TEXT NOT NULL REFERENCES organizations (id) ON DELETE CASCADE,
    device_id      TEXT NOT NULL,
    seq            BIGINT NOT NULL,
    started_at     TIMESTAMPTZ NOT NULL,
    duration_ms    BIGINT NOT NULL CHECK (duration_ms >= 0),
    playlist_id    TEXT,
    item_id        TEXT,
    layout_id      TEXT,
    zone_id        TEXT,
    asset_id       TEXT,
    asset_sha256   TEXT,
    outcome        TEXT NOT NULL CHECK (outcome IN ('played', 'skipped', 'error')),
    clock_unsynced BOOLEAN NOT NULL DEFAULT false,
    received_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- A batch sent again (its ack was lost) inserts nothing new.
    PRIMARY KEY (device_id, seq, started_at)
) PARTITION BY RANGE (started_at);
CREATE INDEX play_events_by_org ON play_events (org_id, started_at DESC);
ALTER TABLE play_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE play_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON play_events USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id));

-- Monthly partitions from months_from to months_to months from now; each
-- gets the tenant policy. Returns how many it created.
-- +goose StatementBegin
CREATE FUNCTION play_events_ensure_partitions(months_from int, months_to int) RETURNS int
    LANGUAGE plpgsql AS $$
DECLARE
    m       date;
    name    text;
    created int := 0;
BEGIN
    FOR i IN months_from..months_to LOOP
        m := (date_trunc('month', now() AT TIME ZONE 'UTC') + make_interval(months => i))::date;
        name := 'play_events_' || to_char(m, 'YYYY_MM');
        IF to_regclass(name) IS NULL THEN
            EXECUTE format('CREATE TABLE %I PARTITION OF play_events FOR VALUES FROM (%L) TO (%L)',
                           name, m::timestamp AT TIME ZONE 'UTC', (m + interval '1 month')::timestamp AT TIME ZONE 'UTC');
            EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', name);
            EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', name);
            EXECUTE format('CREATE POLICY tenant_isolation ON %I USING (tenant_visible(org_id)) WITH CHECK (tenant_visible(org_id))', name);
            created := created + 1;
        END IF;
    END LOOP;
    RETURN created;
END $$;
-- +goose StatementEnd

-- Drops the monthly partitions that end on or before `before`. Returns how
-- many it dropped.
-- +goose StatementBegin
CREATE FUNCTION play_events_drop_before(before timestamptz) RETURNS int
    LANGUAGE plpgsql AS $$
DECLARE
    part    record;
    dropped int := 0;
BEGIN
    FOR part IN
        SELECT c.relname FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
         WHERE i.inhparent = 'play_events'::regclass AND c.relname ~ '^play_events_[0-9]{4}_[0-9]{2}$'
    LOOP
        IF (to_date(substr(part.relname, 13), 'YYYY_MM') + interval '1 month')::timestamp AT TIME ZONE 'UTC' <= before THEN
            EXECUTE format('DROP TABLE %I', part.relname);
            dropped := dropped + 1;
        END IF;
    END LOOP;
    RETURN dropped;
END $$;
-- +goose StatementEnd

SELECT play_events_ensure_partitions(-1, 3);

-- +goose Down
SELECT set_config('app.scope', 'platform', true);
DROP TABLE play_events;
DROP FUNCTION play_events_drop_before(timestamptz);
DROP FUNCTION play_events_ensure_partitions(int, int);
