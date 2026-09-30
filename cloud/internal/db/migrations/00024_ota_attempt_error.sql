-- +goose Up
-- Why an update failed, in the screen's words (ota_state's error): the phone
-- shows it under a sentence for error_code. At most 300 characters.
ALTER TABLE ota_attempts ADD COLUMN error TEXT CHECK (char_length(error) <= 300);

-- +goose Down
ALTER TABLE ota_attempts DROP COLUMN error;
