-- +goose Up
-- +goose StatementBegin

-- One project is one generated GearSwap file. The composition tree is stored
-- as a single JSONB document rather than shredded into rows: it is always read
-- and written whole, its shape is owned by the framework target rather than by
-- the database, and codegen emits it as one self-contained Lua file.
CREATE TABLE projects (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id          uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name              text        NOT NULL,
    description       text,
    job               text,
    visibility        text        NOT NULL DEFAULT 'private',
    framework_id      text        NOT NULL,
    framework_version text        NOT NULL,

    -- The project this was forked from, kept for attribution. Deleting the
    -- source does not delete the fork; it only loses the backreference.
    forked_from_id    uuid REFERENCES projects (id) ON DELETE SET NULL,

    tree              jsonb       NOT NULL DEFAULT '{}'::jsonb,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT projects_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT projects_visibility_known CHECK (visibility IN ('private', 'public')),
    CONSTRAINT projects_tree_is_object CHECK (jsonb_typeof(tree) = 'object')
);

-- Listing is keyset paginated on (updated_at, id) descending, in two flavours:
-- one owner's projects, and everybody's public ones.
CREATE INDEX projects_owner_updated_idx
    ON projects (owner_id, updated_at DESC, id DESC);

CREATE INDEX projects_public_updated_idx
    ON projects (updated_at DESC, id DESC)
    WHERE visibility = 'public';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE projects;
-- +goose StatementEnd
