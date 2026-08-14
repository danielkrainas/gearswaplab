package memory

import (
	"context"
	"maps"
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

	// Names and shortcuts are compared folded, matching the unique indexes on
	// lower(name) and lower(shortcut).
	names := map[string]bool{}
	shortcuts := map[string]bool{}
	for _, mode := range modes {
		folded := strings.ToLower(mode.Name)
		if names[folded] {
			return nil, store.ErrNameTaken
		}
		names[folded] = true

		if mode.Shortcut == nil {
			continue
		}
		key := strings.ToLower(*mode.Shortcut)
		if shortcuts[key] {
			return nil, store.ErrNameTaken
		}
		shortcuts[key] = true
	}

	stored := make([]*store.Mode, 0, len(modes))
	for _, mode := range modes {
		stored = append(stored, &store.Mode{
			ID:              uuid.New(),
			ProjectID:       projectID,
			Name:            mode.Name,
			Description:     clone(mode.Description),
			Kind:            mode.Kind,
			Values:          append([]string{}, mode.Values...),
			InitialValue:    clone(mode.InitialValue),
			Shortcut:        clone(mode.Shortcut),
			GearsetMappings: maps.Clone(orEmptyStrings(mode.GearsetMappings)),
			CreatedAt:       s.tick(),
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
	copied.Shortcut = clone(m.Shortcut)
	copied.Values = append([]string{}, m.Values...)
	copied.GearsetMappings = maps.Clone(orEmptyStrings(m.GearsetMappings))
	return &copied
}

func orEmptyStrings(mappings map[string]string) map[string]string {
	if mappings == nil {
		return map[string]string{}
	}
	return mappings
}
