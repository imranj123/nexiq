-- +goose Up
-- The contract step of device protocol v1 (00015 expanded). What only the
-- legacy wire used goes:
--   device_token_hash  the long-lived bearer token the old gateway issued;
--   pairing_code       the code the old daemon made up (codes now live
--                      hashed in device_pairing, issued by the cloud);
--   online             a flag a crashed gateway could leave set (presence is
--                      device_online(id), from device_sessions).
-- And so do the rows the old daemon created under an id it chose itself:
-- protocol v1 ids derive from a key, so those devices can never connect
-- again (the unit re-enrolls under its key once it runs the new daemon).
-- Keyless inventory records (dev_…) stay: they are hardware registered by
-- serial and not yet enrolled.
--
-- Expand and contract ship in one release only because no environment ran
-- the legacy wire's release with the v1 code; from the first deployment on,
-- a contract migration waits one release (the N-1 rule).
SELECT set_config('app.scope', 'platform', true);

DELETE FROM devices WHERE public_key IS NULL AND id NOT LIKE 'dev\_%';

DROP INDEX devices_pairing_code_idx;
ALTER TABLE devices
    DROP COLUMN device_token_hash,
    DROP COLUMN pairing_code,
    DROP COLUMN online;

-- +goose Down
SELECT set_config('app.scope', 'platform', true);
ALTER TABLE devices
    ADD COLUMN pairing_code TEXT,
    ADD COLUMN device_token_hash TEXT,
    ADD COLUMN online BOOLEAN NOT NULL DEFAULT false;
CREATE UNIQUE INDEX devices_pairing_code_idx ON devices (pairing_code) WHERE pairing_code IS NOT NULL;
