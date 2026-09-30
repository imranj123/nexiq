-- +goose Up
-- Emails compare case-insensitively: sign-in lower-cases them, and two
-- accounts may not differ only in case.
UPDATE users SET email = lower(email) WHERE email <> lower(email);
CREATE UNIQUE INDEX users_email_lower_idx ON users (lower(email));

-- +goose Down
DROP INDEX users_email_lower_idx;
