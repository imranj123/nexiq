-- +goose Up
-- The phone remote sends one key at a time: arrows, OK, back, home, settings.
SELECT set_config('app.scope', 'platform', true);

ALTER TABLE device_commands DROP CONSTRAINT device_commands_name_check;
ALTER TABLE device_commands ADD CONSTRAINT device_commands_name_check
    CHECK (name IN ('reboot', 'display_power', 'identify', 'screenshot',
                    'refresh', 'clear_cache', 'upload_logs', 'factory_reset', 'key'));

-- +goose Down
ALTER TABLE device_commands DROP CONSTRAINT device_commands_name_check;
ALTER TABLE device_commands ADD CONSTRAINT device_commands_name_check
    CHECK (name IN ('reboot', 'display_power', 'identify', 'screenshot',
                    'refresh', 'clear_cache', 'upload_logs', 'factory_reset'));
