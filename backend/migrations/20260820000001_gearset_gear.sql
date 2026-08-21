-- +goose Up
-- +goose StatementBegin

-- A gear set is a gear expression now, not a slot map.
--
-- The framework lets a set carry its own conditions and lay other sets over
-- itself, and a set that holds those is worth more than one that does not: the
-- logic travels with the set instead of being repeated in every project that
-- references it. So a set holds what a slot in the flow holds — any gear
-- expression — and the plain case is the same slot map it always was, wrapped
-- in the node that means "these slots".
--
-- Like the composition tree, the document's shape belongs to the framework
-- target rather than to this layer, which only insists that it is an object.
ALTER TABLE gearsets ADD COLUMN gear jsonb NOT NULL DEFAULT '{}'::jsonb;

UPDATE gearsets
SET gear = jsonb_build_object(
    'id', gen_random_uuid()::text,
    'kind', 'gearset',
    'slots', slots
);

ALTER TABLE gearsets DROP CONSTRAINT gearsets_slots_is_object;
ALTER TABLE gearsets DROP COLUMN slots;
ALTER TABLE gearsets ADD CONSTRAINT gearsets_gear_is_object CHECK (jsonb_typeof(gear) = 'object');

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gearsets ADD COLUMN slots jsonb NOT NULL DEFAULT '{}'::jsonb;

-- A set that grew conditions loses them going back: the slots it was built on
-- are what the old shape can hold.
UPDATE gearsets
SET slots = COALESCE(gear -> 'slots', '{}'::jsonb)
WHERE jsonb_typeof(gear -> 'slots') = 'object';

ALTER TABLE gearsets DROP CONSTRAINT gearsets_gear_is_object;
ALTER TABLE gearsets DROP COLUMN gear;
ALTER TABLE gearsets ADD CONSTRAINT gearsets_slots_is_object CHECK (jsonb_typeof(slots) = 'object');

-- +goose StatementEnd
