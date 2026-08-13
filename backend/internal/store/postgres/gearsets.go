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

const gearsetColumns = `id, owner_id, project_id, name, description, tags, slots,
	created_at, updated_at`

// CreateGearset implements store.Store.
func (s *Store) CreateGearset(ctx context.Context, in store.NewGearset) (*store.Gearset, error) {
	slots := in.Slots
	if slots == nil {
		slots = map[string]any{}
	}
	tags := in.Tags
	if tags == nil {
		tags = []string{}
	}

	row := s.pool.QueryRow(ctx, `
		INSERT INTO gearsets (id, owner_id, project_id, name, description, tags, slots)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+gearsetColumns,
		uuid.New(), in.OwnerID, in.ProjectID, in.Name, in.Description, tags, slots)

	gearset, err := scanGearset(row)
	if err != nil {
		if isUniqueViolation(err, "") {
			return nil, store.ErrNameTaken
		}
		if isForeignKeyViolation(err) {
			return nil, store.ErrNotFound
		}
		return nil, fmt.Errorf("postgres: insert gearset: %w", err)
	}
	return gearset, nil
}

// GearsetByID implements store.Store.
func (s *Store) GearsetByID(ctx context.Context, id uuid.UUID) (*store.Gearset, error) {
	gearset, err := scanGearset(s.pool.QueryRow(ctx,
		`SELECT `+gearsetColumns+` FROM gearsets WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: scan gearset: %w", err)
	}
	return gearset, nil
}

// ProjectGearsets implements store.Store.
func (s *Store) ProjectGearsets(ctx context.Context, projectID uuid.UUID) ([]store.Gearset, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+gearsetColumns+`
		FROM gearsets
		WHERE project_id = $1
		ORDER BY lower(name), id`, projectID)
	if err != nil {
		return nil, fmt.Errorf("postgres: query project gearsets: %w", err)
	}
	defer rows.Close()

	return collectGearsets(rows)
}

// ListLibraryGearsets implements store.Store.
func (s *Store) ListLibraryGearsets(ctx context.Context, query store.GearsetQuery) ([]store.Gearset, error) {
	args := []any{query.OwnerID}
	where := []string{`owner_id = $1`, `project_id IS NULL`}

	if query.Tag != nil {
		args = append(args, *query.Tag)
		where = append(where, fmt.Sprintf(`$%d = ANY (tags)`, len(args)))
	}
	if query.Cursor != nil {
		args = append(args, query.Cursor.UpdatedAt, query.Cursor.ID)
		where = append(where, fmt.Sprintf(`(updated_at, id) < ($%d, $%d)`, len(args)-1, len(args)))
	}

	args = append(args, query.Limit)
	sql := fmt.Sprintf(`
		SELECT %s FROM gearsets
		WHERE %s
		ORDER BY updated_at DESC, id DESC
		LIMIT $%d`,
		strings.ReplaceAll(gearsetColumns, "\n\t", " "), strings.Join(where, " AND "), len(args))

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: query library gearsets: %w", err)
	}
	defer rows.Close()

	return collectGearsets(rows)
}

// UpdateGearset implements store.Store.
func (s *Store) UpdateGearset(ctx context.Context, id uuid.UUID, upd store.GearsetUpdate) (*store.Gearset, error) {
	tags := upd.Tags
	if tags == nil {
		tags = []string{}
	}
	slots := upd.Slots
	if slots == nil {
		slots = map[string]any{}
	}

	// Every column is written: this is the set's new state, not a patch.
	row := s.pool.QueryRow(ctx, `
		UPDATE gearsets SET
			name        = $2,
			description = $3,
			tags        = $4,
			slots       = $5,
			updated_at  = now()
		WHERE id = $1
		RETURNING `+gearsetColumns,
		id, upd.Name, upd.Description, tags, slots)

	gearset, err := scanGearset(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		if isUniqueViolation(err, "") {
			return nil, store.ErrNameTaken
		}
		return nil, fmt.Errorf("postgres: update gearset: %w", err)
	}
	return gearset, nil
}

// DeleteGearset implements store.Store.
func (s *Store) DeleteGearset(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM gearsets WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("postgres: delete gearset: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func collectGearsets(rows pgx.Rows) ([]store.Gearset, error) {
	gearsets := []store.Gearset{}
	for rows.Next() {
		gearset, err := scanGearset(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan gearset: %w", err)
		}
		gearsets = append(gearsets, *gearset)
	}
	return gearsets, rows.Err()
}

func scanGearset(row pgx.Row) (*store.Gearset, error) {
	var g store.Gearset
	err := row.Scan(&g.ID, &g.OwnerID, &g.ProjectID, &g.Name, &g.Description,
		&g.Tags, &g.Slots, &g.CreatedAt, &g.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &g, nil
}
