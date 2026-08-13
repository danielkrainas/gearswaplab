-- +goose Up
-- +goose StatementBegin

-- An account, created either by registering with a password or by signing in
-- through an identity provider. Both paths produce the same row: email and
-- password_hash are nullable because a Discord-only account has neither
-- guaranteed.
CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text,
    password_hash text,
    display_name  text        NOT NULL,
    avatar_url    text,
    roles         text[]      NOT NULL DEFAULT ARRAY['user'],
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),

    -- An account must be reachable by at least one credential: a password
    -- account needs an email, an identity-provider account needs a row in
    -- user_identities (enforced at the application layer on creation).
    CONSTRAINT users_password_requires_email
        CHECK (password_hash IS NULL OR email IS NOT NULL)
);

-- Email is the login identifier, so uniqueness is case-insensitive. Addresses
-- are stored as given and compared folded.
CREATE UNIQUE INDEX users_email_lower_key ON users (lower(email)) WHERE email IS NOT NULL;

-- A linked identity provider account. One provider account maps to exactly one
-- user, and a user holds at most one account per provider.
CREATE TABLE user_identities (
    user_id          uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider         text        NOT NULL,
    provider_user_id text        NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (provider, provider_user_id)
);

CREATE UNIQUE INDEX user_identities_user_provider_key
    ON user_identities (user_id, provider);

-- One row per issued refresh token. Only the hash is stored, so a database
-- leak does not hand over usable tokens. Rotation records the successor in
-- replaced_by so that reuse of a spent token is detectable.
CREATE TABLE refresh_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  bytea       NOT NULL UNIQUE,
    expires_at  timestamptz NOT NULL,
    revoked_at  timestamptz,
    replaced_by uuid REFERENCES refresh_tokens (id) ON DELETE SET NULL,
    user_agent  text,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX refresh_tokens_user_id_idx ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_expires_at_idx ON refresh_tokens (expires_at);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE refresh_tokens;
DROP TABLE user_identities;
DROP TABLE users;
-- +goose StatementEnd
