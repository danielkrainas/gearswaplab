-- +goose Up
-- +goose StatementBegin

-- What a project is about, in the author's own words: a handful of labels for
-- people to find it by. Empty rather than null, so a project always has a
-- list, even when there is nothing in it.
ALTER TABLE projects ADD COLUMN tags text[] NOT NULL DEFAULT '{}';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE projects DROP COLUMN tags;
-- +goose StatementEnd
