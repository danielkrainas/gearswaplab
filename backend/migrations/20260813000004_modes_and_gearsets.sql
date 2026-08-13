-- +goose Up
-- +goose StatementBegin

-- A mode is a value the player cycles in game, which the composition tree
-- branches on by name. Modes are edited and written as one list per project,
-- so `position` carries the order the editor showed them in; ids are not
-- expected to survive a rewrite, since the tree refers to modes by name.
CREATE TABLE project_modes (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id    uuid        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    position      integer     NOT NULL,
    name          text        NOT NULL,
    description   text,
    kind          text        NOT NULL,

    -- `values` is a reserved word, so the column carries the prefix rather
    -- than a pair of quotes in every statement that touches it.
    mode_values   text[]      NOT NULL,
    initial_value text,

    created_at    timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT project_modes_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT project_modes_kind_known CHECK (kind IN ('toggle', 'enum')),
    CONSTRAINT project_modes_have_values CHECK (cardinality(mode_values) > 0),
    -- A toggle is the two-state case: off/on, or whatever pair the player
    -- names. More than two values is an enum by another name.
    CONSTRAINT project_modes_toggle_has_two_values
        CHECK (kind <> 'toggle' OR cardinality(mode_values) = 2),
    -- Starting at a value the mode does not have would leave the generated
    -- Lua asking for something that can never match.
    CONSTRAINT project_modes_initial_is_a_value
        CHECK (initial_value IS NULL OR initial_value = ANY (mode_values))
);

-- The tree refers to a mode by name, so a project cannot hold two that differ
-- only in case: which one a branch meant would be anyone's guess.
CREATE UNIQUE INDEX project_modes_project_name_key
    ON project_modes (project_id, lower(name));

CREATE INDEX project_modes_project_position_idx
    ON project_modes (project_id, position);

-- A named gearset in either scope: job-scoped when project_id is set,
-- account library when it is null. One table because the two differ only in
-- what they hang off — the same record, the same editor, the same reference
-- from the tree, which records the scope alongside the name.
CREATE TABLE gearsets (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    project_id  uuid REFERENCES projects (id) ON DELETE CASCADE,
    name        text        NOT NULL,
    description text,
    tags        text[]      NOT NULL DEFAULT '{}',
    slots       jsonb       NOT NULL DEFAULT '{}'::jsonb,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT gearsets_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT gearsets_slots_is_object CHECK (jsonb_typeof(slots) = 'object')
);

-- Names are how the tree refers to a set, so they are unique within their
-- scope: within the project for a job-scoped set, within the account for a
-- library one.
CREATE UNIQUE INDEX gearsets_project_name_key
    ON gearsets (project_id, lower(name))
    WHERE project_id IS NOT NULL;

CREATE UNIQUE INDEX gearsets_library_name_key
    ON gearsets (owner_id, lower(name))
    WHERE project_id IS NULL;

-- The library is keyset paginated on (updated_at, id) like projects are.
CREATE INDEX gearsets_library_updated_idx
    ON gearsets (owner_id, updated_at DESC, id DESC)
    WHERE project_id IS NULL;

CREATE INDEX gearsets_tags_idx ON gearsets USING gin (tags);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE gearsets;
DROP TABLE project_modes;
-- +goose StatementEnd
