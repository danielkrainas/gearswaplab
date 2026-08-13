package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// projectColumns is the full row. listing uses projectListColumns instead,
// which leaves out the tree.
const projectColumns = `id, owner_id, name, description, job, visibility,
	framework_id, framework_version, forked_from_id, tree, created_at, updated_at`

const projectListColumns = `id, owner_id, name, description, job, visibility,
	framework_id, framework_version, forked_from_id, created_at, updated_at`

// CreateProject implements store.Store.
func (s *Store) CreateProject(ctx context.Context, in store.NewProject) (*store.Project, error) {
	tree := in.Tree
	if tree == nil {
		tree = map[string]any{}
	}
	visibility := in.Visibility
	if visibility == "" {
		visibility = store.VisibilityPrivate
	}

	row := s.pool.QueryRow(ctx, `
		INSERT INTO projects (
			id, owner_id, name, description, job, visibility,
			framework_id, framework_version, forked_from_id, tree
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING `+projectColumns,
		uuid.New(), in.OwnerID, in.Name, in.Description, in.Job, visibility,
		in.Framework.ID, in.Framework.Version, in.ForkedFromID, tree)

	project, err := scanProject(row)
	if err != nil {
		return nil, fmt.Errorf("postgres: insert project: %w", err)
	}
	return project, nil
}

// ProjectByID implements store.Store.
func (s *Store) ProjectByID(ctx context.Context, id uuid.UUID) (*store.Project, error) {
	project, err := scanProject(s.pool.QueryRow(ctx,
		`SELECT `+projectColumns+` FROM projects WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: scan project: %w", err)
	}
	return project, nil
}

// ListProjects implements store.Store.
func (s *Store) ListProjects(ctx context.Context, query store.ProjectQuery) ([]store.Project, error) {
	columns := projectListColumns
	if query.IncludeTree {
		columns = projectColumns
	}

	// $1 is always the viewer: a project is visible if they own it or it is
	// public. Every other clause narrows that set further.
	args := []any{query.ViewerID}
	where := []string{`(p.owner_id = $1 OR p.visibility = 'public')`}

	if query.OwnerID != nil {
		args = append(args, *query.OwnerID)
		where = append(where, fmt.Sprintf(`p.owner_id = $%d`, len(args)))
	}
	if query.Visibility != nil {
		args = append(args, *query.Visibility)
		where = append(where, fmt.Sprintf(`p.visibility = $%d`, len(args)))
	}
	if query.Cursor != nil {
		// Keyset paging: strictly after the last row of the previous page in
		// (updated_at, id) descending order. Comparing the pair as a tuple is
		// what makes rows sharing a timestamp page correctly.
		args = append(args, query.Cursor.UpdatedAt, query.Cursor.ID)
		where = append(where, fmt.Sprintf(`(p.updated_at, p.id) < ($%d, $%d)`, len(args)-1, len(args)))
	}

	args = append(args, query.Limit)
	sql := fmt.Sprintf(`
		SELECT %s FROM projects p
		WHERE %s
		ORDER BY p.updated_at DESC, p.id DESC
		LIMIT $%d`,
		strings.ReplaceAll(columns, "\n\t", " "), strings.Join(where, " AND "), len(args))

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: query projects: %w", err)
	}
	defer rows.Close()

	projects := []store.Project{}
	for rows.Next() {
		project, err := scanProjectRow(rows, query.IncludeTree)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan project: %w", err)
		}
		projects = append(projects, *project)
	}
	return projects, rows.Err()
}

// UpdateProject implements store.Store.
func (s *Store) UpdateProject(ctx context.Context, id uuid.UUID, upd store.ProjectUpdate) (*store.Project, error) {
	var frameworkID, frameworkVersion *string
	if upd.Framework != nil {
		frameworkID = &upd.Framework.ID
		frameworkVersion = &upd.Framework.Version
	}

	// COALESCE leaves a column alone when its parameter is NULL, so one
	// statement covers every combination of supplied fields.
	row := s.pool.QueryRow(ctx, `
		UPDATE projects SET
			name              = COALESCE($2, name),
			description       = COALESCE($3, description),
			job               = COALESCE($4, job),
			visibility        = COALESCE($5, visibility),
			framework_id      = COALESCE($6, framework_id),
			framework_version = COALESCE($7, framework_version),
			tree              = COALESCE($8, tree),
			updated_at        = now()
		WHERE id = $1
		RETURNING `+projectColumns,
		id, upd.Name, upd.Description, upd.Job, upd.Visibility,
		frameworkID, frameworkVersion, upd.Tree)

	project, err := scanProject(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: update project: %w", err)
	}
	return project, nil
}

// DeleteProject implements store.Store.
func (s *Store) DeleteProject(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("postgres: delete project: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func scanProject(row pgx.Row) (*store.Project, error) {
	var p store.Project
	err := row.Scan(&p.ID, &p.OwnerID, &p.Name, &p.Description, &p.Job, &p.Visibility,
		&p.Framework.ID, &p.Framework.Version, &p.ForkedFromID, &p.Tree,
		&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// scanProjectRow reads a listing row, which carries the tree only when it was
// selected.
func scanProjectRow(row pgx.Row, withTree bool) (*store.Project, error) {
	if withTree {
		return scanProject(row)
	}

	var p store.Project
	err := row.Scan(&p.ID, &p.OwnerID, &p.Name, &p.Description, &p.Job, &p.Visibility,
		&p.Framework.ID, &p.Framework.Version, &p.ForkedFromID,
		&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}
