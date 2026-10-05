-- +goose Up
-- P14: changing a screen's Wi-Fi through the cloud. The screen reports a
-- sealing key in hello; the phone seals the credentials to it, and the
-- command only ever carries them sealed (protocol/wifi-seal.md).
SELECT set_config('app.scope', 'platform', true);

ALTER TABLE devices ADD COLUMN sealing_key text NOT NULL DEFAULT '';

ALTER TABLE device_commands DROP CONSTRAINT device_commands_name_check;
ALTER TABLE device_commands ADD CONSTRAINT device_commands_name_check
    CHECK (name IN ('reboot', 'display_power', 'identify', 'screenshot',
                    'refresh', 'clear_cache', 'upload_logs', 'factory_reset', 'key', 'wifi'));

-- +goose Down
DELETE FROM device_commands WHERE name = 'wifi';
ALTER TABLE device_commands DROP CONSTRAINT device_commands_name_check;
ALTER TABLE device_commands ADD CONSTRAINT device_commands_name_check
    CHECK (name IN ('reboot', 'display_power', 'identify', 'screenshot',
                    'refresh', 'clear_cache', 'upload_logs', 'factory_reset', 'key'));
ALTER TABLE devices DROP COLUMN sealing_key;
