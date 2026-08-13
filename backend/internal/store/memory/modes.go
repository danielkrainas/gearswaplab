package memory

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// ProjectModes implements store.Store.
func (s *Store) ProjectModes(_ context.Context, projectID uuid.UUID) ([]store.Mode, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stored := s.modes[projectID]
	modes := make([]store.Mode, 0, len(stored))
	for _, mode := range stored {
		modes = append(modes, *copyMode(mode))
	}
	return modes, nil
}

// ReplaceProjectModes implements store.Store.
func (s *Store) ReplaceProjectModes(_ context.Context, projectID uuid.UUID, modes []store.NewMode) ([]store.Mode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.projects[projectID]; !ok {
		return nil, store.ErrNotFound
	}

	// Names are compared folded, matching the unique index on lower(name).
	seen := map[string]bool{}
	for _, mode := range modes {
		folded := strings.ToLower(mode.Name)
		if seen[folded] {
			return nil, store.ErrNameTaken
		}
		seen[folded] = true
	}

	stored := make([]*store.Mode, 0, len(modes))
	for _, mode := range modes {
		stored = append(stored, &store.Mode{
			ID:           uuid.New(),
			ProjectID:    projectID,
			Name:         mode.Name,
			Description:  clone(mode.Description),
			Kind:         mode.Kind,
			Values:       append([]string(nil), mode.Values...),
			InitialValue: clone(mode.InitialValue),
			CreatedAt:    s.tick(),
		})
	}
	s.modes[projectID] = stored

	out := make([]store.Mode, 0, len(stored))
	for _, mode := range stored {
		out = append(out, *copyMode(mode))
	}
	return out, nil
}

func copyMode(m *store.Mode) *store.Mode {
	copied := *m
	copied.Description = clone(m.Description)
	copied.InitialValue = clone(m.InitialValue)
	copied.Values = append([]string(nil), m.Values...)
	return &copied
}
