-- +goose Up
-- +goose StatementBegin

-- One row per user who has starred a project. The composite primary key is the
-- rule "every user may star a project once": a second star from the same user
-- cannot be stored, whatever the application layer does.
--
-- The count is derived from these rows rather than kept as a column on
-- projects. A counter would have to be corrected whenever a starring account
-- is deleted, which happens here through ON DELETE CASCADE without the
-- application ever seeing it.
CREATE TABLE project_stars (
    project_id uuid        NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),

    PRIMARY KEY (project_id, user_id)
);

-- Counting a project's stars, and checking whether one viewer starred it, both
-- read the primary key. The second index serves the other direction: the
-- projects one user has starred, most recent first.
CREATE INDEX project_stars_user_idx ON project_stars (user_id, created_at DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE project_stars;
-- +goose StatementEnd
