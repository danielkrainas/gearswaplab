-- +goose Up
-- +goose StatementBegin

-- Two things a mode carries in the framework that the first cut left out.
--
-- A shortcut is the key bound to toggling the mode in game, which is most of
-- the point of having one. A key binds to a single command, so two modes in a
-- project cannot claim the same one: the second bind would silently win.
--
-- Mappings are the gear each value wears, so a mode can carry its own switch
-- rather than repeating it at every block that reads the mode. It is a JSONB
-- document because it is a small map of value to set name, read and written
-- whole with the mode.
ALTER TABLE project_modes
    ADD COLUMN shortcut         text,
    ADD COLUMN gearset_mappings jsonb NOT NULL DEFAULT '{}'::jsonb,

    ADD CONSTRAINT project_modes_shortcut_not_blank
        CHECK (shortcut IS NULL OR btrim(shortcut) <> ''),
    ADD CONSTRAINT project_modes_mappings_is_object
        CHECK (jsonb_typeof(gearset_mappings) = 'object');

CREATE UNIQUE INDEX project_modes_project_shortcut_key
    ON project_modes (project_id, lower(shortcut))
    WHERE shortcut IS NOT NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX project_modes_project_shortcut_key;

ALTER TABLE project_modes
    DROP CONSTRAINT project_modes_shortcut_not_blank,
    DROP CONSTRAINT project_modes_mappings_is_object,
    DROP COLUMN shortcut,
    DROP COLUMN gearset_mappings;

-- +goose StatementEnd
