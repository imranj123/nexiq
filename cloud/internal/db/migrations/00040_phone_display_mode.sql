-- +goose Up
ALTER TABLE device_commands DROP CONSTRAINT device_commands_name_check;
ALTER TABLE device_commands ADD CONSTRAINT device_commands_name_check
 CHECK (name IN ('reboot','boot_recovery','display_power','identify','screenshot',
                 'refresh','clear_cache','upload_logs','factory_reset','key','wifi','management_approve','display_mode'));

-- +goose Down
DELETE FROM device_commands WHERE name = 'display_mode';
ALTER TABLE device_commands DROP CONSTRAINT device_commands_name_check;
ALTER TABLE device_commands ADD CONSTRAINT device_commands_name_check
 CHECK (name IN ('reboot','boot_recovery','display_power','identify','screenshot',
                 'refresh','clear_cache','upload_logs','factory_reset','key','wifi','management_approve'));
