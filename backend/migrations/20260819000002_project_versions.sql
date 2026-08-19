-- +goose Up
-- +goose StatementBegin

-- What number save a project is on. Every project that already exists is on
-- its first, whatever has happened to it before now: the count starts where
-- the counting started.
ALTER TABLE projects ADD COLUMN version integer NOT NULL DEFAULT 1;

-- The version of the project a fork was taken from, so a fork says not only
-- whose work it started as but which state of it. Null on a project that is
-- nobody's fork, and left alone when the source is deleted — the number is
-- what was copied, and stays true whatever becomes of the original.
ALTER TABLE projects ADD COLUMN forked_from_version integer;

-- One row per save, with whatever the author said about it. The version is
-- the project's own count rather than a global one, so the pair is the key.
CREATE TABLE project_versions (
    project_id uuid        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    version    integer     NOT NULL,
    reason     text,
    created_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (project_id, version)
);

-- Every project that already exists has been saved once, as far as this table
-- is concerned: the first version is the project as it stands.
INSERT INTO project_versions (project_id, version, created_at)
SELECT id, 1, created_at FROM projects;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE project_versions;
ALTER TABLE projects DROP COLUMN forked_from_version;
ALTER TABLE projects DROP COLUMN version;
-- +goose StatementEnd
