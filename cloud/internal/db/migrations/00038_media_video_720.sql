-- +goose Up
ALTER TABLE media_renditions DROP CONSTRAINT media_renditions_profile_check;
ALTER TABLE media_renditions ADD CONSTRAINT media_renditions_profile_check
  CHECK (profile IN ('original', 'image', 'h264', 'h264-720', 'hevc'));

-- +goose Down
DELETE FROM media_renditions WHERE profile = 'h264-720';
ALTER TABLE media_renditions DROP CONSTRAINT media_renditions_profile_check;
ALTER TABLE media_renditions ADD CONSTRAINT media_renditions_profile_check
  CHECK (profile IN ('original', 'image', 'h264', 'hevc'));
