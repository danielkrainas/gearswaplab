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
//
// The star count is not a column: it is counted from project_stars on every
// read, over that table's primary key, so it cannot drift out of step with the
// stars it reports. The alias `p` is the projects row the count belongs to,
// which is why every statement below names the table `p`.
const projectColumns = `p.id, p.owner_id, p.name, p.description, p.job, p.tags, p.visibility,
	p.framework_id, p.framework_version, p.forked_from_id, p.forked_from_version, p.version,
	` + starCountColumn + `, p.tree, p.created_at, p.updated_at`

const projectListColumns = `p.id, p.owner_id, p.name, p.description, p.job, p.tags, p.visibility,
	p.framework_id, p.framework_version, p.forked_from_id, p.forked_from_version, p.version,
	` + starCountColumn + `, p.created_at, p.updated_at`

const starCountColumn = `(SELECT count(*) FROM project_stars s WHERE s.project_id = p.id)`

// CreateProject implements store.Store.
func (s *Store) CreateProject(ctx context.Context, in store.NewProject) (*store.Project, error) {
	tree := in.Tree
	if tree == nil {
		tree = map[string]any{}
	}
	// A project always has a list of tags, even when there is nothing in it.
	tags := in.Tags
	if tags == nil {
		tags = []string{}
	}
	visibility := in.Visibility
	if visibility == "" {
		visibility = store.VisibilityPrivate
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
		INSERT INTO projects AS p (
			id, owner_id, name, description, job, tags, visibility,
			framework_id, framework_version, forked_from_id, forked_from_version, tree
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING `+projectColumns,
		uuid.New(), in.OwnerID, in.Name, in.Description, in.Job, tags, visibility,
		in.Framework.ID, in.Framework.Version, in.ForkedFromID, in.ForkedFromVersion, tree)

	project, err := scanProject(row)
	if err != nil {
		return nil, fmt.Errorf("postgres: insert project: %w", err)
	}

	// A project exists at version one, and its history says so from the start
	// rather than beginning at whatever save happens next.
	if _, err := tx.Exec(ctx, `
		INSERT INTO project_versions (project_id, version, created_at)
		VALUES ($1, $2, $3)`, project.ID, project.Version, project.CreatedAt); err != nil {
		return nil, fmt.Errorf("postgres: insert first version: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("postgres: commit: %w", err)
	}
	return project, nil
}

// RecordProjectVersion implements store.Store.
func (s *Store) RecordProjectVersion(ctx context.Context, projectID uuid.UUID, reason *string) (*store.ProjectVersion, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var version int
	err = tx.QueryRow(ctx, `
		UPDATE projects SET version = version + 1, updated_at = now()
		WHERE id = $1
		RETURNING version`, projectID).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: bump version: %w", err)
	}

	var recorded store.ProjectVersion
	err = tx.QueryRow(ctx, `
		INSERT INTO project_versions (project_id, version, reason)
		VALUES ($1, $2, $3)
		RETURNING version, reason, created_at`, projectID, version, reason).
		Scan(&recorded.Version, &recorded.Reason, &recorded.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("postgres: insert version: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("postgres: commit: %w", err)
	}
	return &recorded, nil
}

// ProjectVersions implements store.Store.
func (s *Store) ProjectVersions(ctx context.Context, projectID uuid.UUID) ([]store.ProjectVersion, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT version, reason, created_at
		FROM project_versions
		WHERE project_id = $1
		ORDER BY version DESC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("postgres: query versions: %w", err)
	}
	defer rows.Close()

	versions := []store.ProjectVersion{}
	for rows.Next() {
		var v store.ProjectVersion
		if err := rows.Scan(&v.Version, &v.Reason, &v.CreatedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan version: %w", err)
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

// ProjectByID implements store.Store.
func (s *Store) ProjectByID(ctx context.Context, id uuid.UUID) (*store.Project, error) {
	project, err := scanProject(s.pool.QueryRow(ctx,
		`SELECT `+projectColumns+` FROM projects p WHERE p.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: scan project: %w", err)
	}
	return project, nil
}

// ProjectsByID implements store.Store.
func (s *Store) ProjectsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]store.Project, error) {
	found := make(map[uuid.UUID]store.Project, len(ids))
	if len(ids) == 0 {
		return found, nil
	}

	rows, err := s.pool.Query(ctx,
		`SELECT `+projectListColumns+` FROM projects p WHERE p.id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("postgres: query projects: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		project, err := scanProjectRow(rows, false)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan project: %w", err)
		}
		found[project.ID] = *project
	}
	return found, rows.Err()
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
	if query.StarredBy != nil {
		args = append(args, *query.StarredBy)
		where = append(where, fmt.Sprintf(
			`EXISTS (SELECT 1 FROM project_stars s2 WHERE s2.project_id = p.id AND s2.user_id = $%d)`,
			len(args)))
	}
	if query.Visibility != nil {
		args = append(args, *query.Visibility)
		where = append(where, fmt.Sprintf(`p.visibility = $%d`, len(args)))
	}
	if query.Tag != nil {
		// Folded on both sides, so a project tagged "Cure" is found by
		// someone who typed "cure".
		args = append(args, *query.Tag)
		where = append(where, fmt.Sprintf(
			`EXISTS (SELECT 1 FROM unnest(p.tags) AS t WHERE lower(t) = lower($%d))`, len(args)))
	}
	// Ranking by stars counts them per row, here and in the cursor comparison,
	// the same way selecting them does: the count is derived rather than kept,
	// so it cannot drift, and a listing pays for that in the count.
	order := `p.updated_at DESC, p.id DESC`
	if query.Sort == store.SortStars {
		order = starCountColumn + ` DESC, ` + order
	}

	if query.Cursor != nil {
		// Keyset paging: strictly after the last row of the previous page, in
		// whatever order the page is walking. Comparing the whole key as a
		// tuple is what makes rows sharing a timestamp — or a star count —
		// page correctly.
		if query.Sort == store.SortStars && query.Cursor.Stars != nil {
			args = append(args, *query.Cursor.Stars, query.Cursor.UpdatedAt, query.Cursor.ID)
			where = append(where, fmt.Sprintf(`(%s, p.updated_at, p.id) < ($%d, $%d, $%d)`,
				starCountColumn, len(args)-2, len(args)-1, len(args)))
		} else {
			args = append(args, query.Cursor.UpdatedAt, query.Cursor.ID)
			where = append(where, fmt.Sprintf(`(p.updated_at, p.id) < ($%d, $%d)`, len(args)-1, len(args)))
		}
	}

	args = append(args, query.Limit)
	sql := fmt.Sprintf(`
		SELECT %s FROM projects p
		WHERE %s
		ORDER BY %s
		LIMIT $%d`,
		strings.ReplaceAll(columns, "\n\t", " "), strings.Join(where, " AND "), order, len(args))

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
		UPDATE projects AS p SET
			name              = COALESCE($2, name),
			description       = COALESCE($3, description),
			job               = COALESCE($4, job),
			tags              = COALESCE($5, tags),
			visibility        = COALESCE($6, visibility),
			framework_id      = COALESCE($7, framework_id),
			framework_version = COALESCE($8, framework_version),
			tree              = COALESCE($9, tree),
			updated_at        = now()
		WHERE p.id = $1
		RETURNING `+projectColumns,
		id, upd.Name, upd.Description, upd.Job, upd.Tags, upd.Visibility,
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

// SetProjectStar implements store.Store.
func (s *Store) SetProjectStar(ctx context.Context, projectID, userID uuid.UUID, starred bool) (int, error) {
	// The write and the count run in one transaction so the count returned is
	// the one this call produced, rather than one a concurrent star could have
	// moved on in between.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if starred {
		// The primary key is what enforces one star per user; the conflict
		// clause turns a repeat star into the no-op it should be.
		_, err = tx.Exec(ctx, `
			INSERT INTO project_stars (project_id, user_id)
			VALUES ($1, $2)
			ON CONFLICT (project_id, user_id) DO NOTHING`,
			projectID, userID)
		if isForeignKeyViolation(err) {
			return 0, store.ErrNotFound
		}
	} else {
		_, err = tx.Exec(ctx, `
			DELETE FROM project_stars WHERE project_id = $1 AND user_id = $2`,
			projectID, userID)
	}
	if err != nil {
		return 0, fmt.Errorf("postgres: set project star: %w", err)
	}

	var count int
	err = tx.QueryRow(ctx, `
		SELECT count(*) FROM project_stars WHERE project_id = $1`, projectID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("postgres: count project stars: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("postgres: commit: %w", err)
	}
	return count, nil
}

// StarredProjects implements store.Store.
func (s *Store) StarredProjects(ctx context.Context, userID uuid.UUID, projectIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	starred := map[uuid.UUID]bool{}
	if len(projectIDs) == 0 {
		return starred, nil
	}

	rows, err := s.pool.Query(ctx, `
		SELECT project_id FROM project_stars
		WHERE user_id = $1 AND project_id = ANY($2)`, userID, projectIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: query project stars: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("postgres: scan project star: %w", err)
		}
		starred[id] = true
	}
	return starred, rows.Err()
}

func scanProject(row pgx.Row) (*store.Project, error) {
	var p store.Project
	err := row.Scan(&p.ID, &p.OwnerID, &p.Name, &p.Description, &p.Job, &p.Tags, &p.Visibility,
		&p.Framework.ID, &p.Framework.Version, &p.ForkedFromID, &p.ForkedFromVersion, &p.Version,
		&p.StarCount, &p.Tree, &p.CreatedAt, &p.UpdatedAt)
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
	err := row.Scan(&p.ID, &p.OwnerID, &p.Name, &p.Description, &p.Job, &p.Tags, &p.Visibility,
		&p.Framework.ID, &p.Framework.Version, &p.ForkedFromID, &p.ForkedFromVersion, &p.Version,
		&p.StarCount, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}
