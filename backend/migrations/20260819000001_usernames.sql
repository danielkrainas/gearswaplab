-- +goose Up
-- +goose StatementBegin

-- The name a user is known by to everyone else. It is nullable because it did
-- not exist when the accounts before it were created, and because an account
-- that arrives through an identity provider has not chosen one yet; those
-- accounts are asked for one on their next visit.
ALTER TABLE users ADD COLUMN username text;

-- One username belongs to one account, whatever case it is written in. Stored
-- as chosen and compared folded, the way email already is.
CREATE UNIQUE INDEX users_username_lower_key
    ON users (lower(username)) WHERE username IS NOT NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX users_username_lower_key;
ALTER TABLE users DROP COLUMN username;
-- +goose StatementEnd
