package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

const modeColumns = `id, project_id, name, description, kind, mode_values,
	initial_value, shortcut, gearset_mappings, created_at`

// ProjectModes implements store.Store.
func (s *Store) ProjectModes(ctx context.Context, projectID uuid.UUID) ([]store.Mode, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+modeColumns+`
		FROM project_modes
		WHERE project_id = $1
		ORDER BY position, id`, projectID)
	if err != nil {
		return nil, fmt.Errorf("postgres: query modes: %w", err)
	}
	defer rows.Close()

	modes := []store.Mode{}
	for rows.Next() {
		mode, err := scanMode(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan mode: %w", err)
		}
		modes = append(modes, *mode)
	}
	return modes, rows.Err()
}

// ReplaceProjectModes implements store.Store.
//
// The list is written by deleting what is there and inserting what was sent,
// in one transaction: modes are edited as a whole list, and this way a mode
// that was dropped, renamed, and re-added in one edit needs no reconciliation.
func (s *Store) ReplaceProjectModes(ctx context.Context, projectID uuid.UUID, modes []store.NewMode) ([]store.Mode, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `DELETE FROM project_modes WHERE project_id = $1`, projectID); err != nil {
		return nil, fmt.Errorf("postgres: clear modes: %w", err)
	}

	stored := make([]store.Mode, 0, len(modes))
	for position, mode := range modes {
		// A boolean mode has no values of its own, and the column holds an
		// empty array rather than NULL — "no values" is a fact, not a gap.
		values := mode.Values
		if values == nil {
			values = []string{}
		}
		mappings := mode.GearsetMappings
		if mappings == nil {
			mappings = map[string]string{}
		}

		row := tx.QueryRow(ctx, `
			INSERT INTO project_modes (
				project_id, position, name, description, kind, mode_values,
				initial_value, shortcut, gearset_mappings
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING `+modeColumns,
			projectID, position, mode.Name, mode.Description, mode.Kind,
			values, mode.InitialValue, mode.Shortcut, mappings)

		inserted, err := scanMode(row)
		if err != nil {
			// Two modes claiming one name, or one shortcut: either way the
			// list contradicts itself.
			if isUniqueViolation(err, "") {
				return nil, store.ErrNameTaken
			}
			if isForeignKeyViolation(err) {
				return nil, store.ErrNotFound
			}
			return nil, fmt.Errorf("postgres: insert mode: %w", err)
		}
		stored = append(stored, *inserted)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("postgres: commit: %w", err)
	}
	return stored, nil
}

func scanMode(row pgx.Row) (*store.Mode, error) {
	var m store.Mode
	err := row.Scan(&m.ID, &m.ProjectID, &m.Name, &m.Description, &m.Kind,
		&m.Values, &m.InitialValue, &m.Shortcut, &m.GearsetMappings, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &m, nil
}
