-- +goose Up
-- +goose StatementBegin

-- A mode is one of two things in the framework, and the first cut named them
-- wrongly. A `toggle` here meant "exactly two values", which generates a cycle
-- of two strings — but the framework's two-state mode is a boolean: it is
-- flipped between true and false, and conditions test it against a boolean,
-- not against the string "on".
--
-- So the kinds become `boolean` (no values of its own) and `cycle` (steps
-- through its values). Existing rows of either old kind are cycles: that is
-- what they already generate, and calling a stored two-value mode a boolean
-- would change what it means rather than what it is called.
ALTER TABLE project_modes
    DROP CONSTRAINT project_modes_kind_known,
    DROP CONSTRAINT project_modes_have_values,
    DROP CONSTRAINT project_modes_toggle_has_two_values,
    DROP CONSTRAINT project_modes_initial_is_a_value;

UPDATE project_modes SET kind = 'cycle' WHERE kind IN ('toggle', 'enum');

ALTER TABLE project_modes
    ADD CONSTRAINT project_modes_kind_known
        CHECK (kind IN ('boolean', 'cycle')),
    -- A cycle with nothing to cycle through has no meaning; a boolean's two
    -- values are the framework's, not the project's.
    ADD CONSTRAINT project_modes_cycle_has_values
        CHECK (kind <> 'cycle' OR cardinality(mode_values) > 0),
    ADD CONSTRAINT project_modes_boolean_has_no_values
        CHECK (kind <> 'boolean' OR cardinality(mode_values) = 0),
    -- Starting at a value the mode can never hold would leave the generated
    -- Lua comparing against something that never matches.
    ADD CONSTRAINT project_modes_initial_is_a_value
        CHECK (
            initial_value IS NULL
            OR (kind = 'cycle' AND initial_value = ANY (mode_values))
            OR (kind = 'boolean' AND initial_value IN ('true', 'false'))
        );

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE project_modes
    DROP CONSTRAINT project_modes_kind_known,
    DROP CONSTRAINT project_modes_cycle_has_values,
    DROP CONSTRAINT project_modes_boolean_has_no_values,
    DROP CONSTRAINT project_modes_initial_is_a_value;

-- Booleans have no equivalent in the old vocabulary; they become the two-value
-- toggle it used, which is the nearest thing that satisfies its constraints.
UPDATE project_modes
SET mode_values  = ARRAY['false', 'true'],
    initial_value = COALESCE(initial_value, 'true'),
    kind         = 'toggle'
WHERE kind = 'boolean';

UPDATE project_modes SET kind = 'enum' WHERE kind = 'cycle';
UPDATE project_modes SET kind = 'toggle' WHERE kind = 'enum' AND cardinality(mode_values) = 2;

ALTER TABLE project_modes
    ADD CONSTRAINT project_modes_kind_known CHECK (kind IN ('toggle', 'enum')),
    ADD CONSTRAINT project_modes_have_values CHECK (cardinality(mode_values) > 0),
    ADD CONSTRAINT project_modes_toggle_has_two_values
        CHECK (kind <> 'toggle' OR cardinality(mode_values) = 2),
    ADD CONSTRAINT project_modes_initial_is_a_value
        CHECK (initial_value IS NULL OR initial_value = ANY (mode_values));

-- +goose StatementEnd
