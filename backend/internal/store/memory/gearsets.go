package memory

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// CreateGearset implements store.Store.
func (s *Store) CreateGearset(_ context.Context, in store.NewGearset) (*store.Gearset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if in.ProjectID != nil {
		if _, ok := s.projects[*in.ProjectID]; !ok {
			return nil, store.ErrNotFound
		}
	}
	if s.gearsetNameTakenLocked(in.OwnerID, in.ProjectID, in.Name, uuid.Nil) {
		return nil, store.ErrNameTaken
	}

	now := s.tick()
	gearset := &store.Gearset{
		ID:          uuid.New(),
		OwnerID:     in.OwnerID,
		ProjectID:   cloneUUID(in.ProjectID),
		Name:        in.Name,
		Description: clone(in.Description),
		Tags:        append([]string{}, in.Tags...),
		Slots:       maps.Clone(orEmpty(in.Slots)),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	s.gearsets[gearset.ID] = gearset
	return copyGearset(gearset), nil
}

// GearsetByID implements store.Store.
func (s *Store) GearsetByID(_ context.Context, id uuid.UUID) (*store.Gearset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	gearset, ok := s.gearsets[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return copyGearset(gearset), nil
}

// ProjectGearsets implements store.Store.
func (s *Store) ProjectGearsets(_ context.Context, projectID uuid.UUID) ([]store.Gearset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	matches := []*store.Gearset{}
	for _, gearset := range s.gearsets {
		if gearset.ProjectID != nil && *gearset.ProjectID == projectID {
			matches = append(matches, gearset)
		}
	}

	slices.SortFunc(matches, func(a, b *store.Gearset) int {
		if folded := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); folded != 0 {
			return folded
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})

	out := make([]store.Gearset, 0, len(matches))
	for _, gearset := range matches {
		out = append(out, *copyGearset(gearset))
	}
	return out, nil
}

// ListLibraryGearsets implements store.Store.
func (s *Store) ListLibraryGearsets(_ context.Context, query store.GearsetQuery) ([]store.Gearset, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	matches := []*store.Gearset{}
	for _, gearset := range s.gearsets {
		if gearset.ProjectID != nil || gearset.OwnerID != query.OwnerID {
			continue
		}
		if query.Tag != nil && !slices.Contains(gearset.Tags, *query.Tag) {
			continue
		}
		matches = append(matches, gearset)
	}

	slices.SortFunc(matches, func(a, b *store.Gearset) int {
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			return b.UpdatedAt.Compare(a.UpdatedAt)
		}
		return strings.Compare(b.ID.String(), a.ID.String())
	})

	if query.Cursor != nil {
		matches = slices.DeleteFunc(matches, func(g *store.Gearset) bool {
			return !afterGearsetCursor(g, *query.Cursor)
		})
	}
	if query.Limit > 0 && len(matches) > query.Limit {
		matches = matches[:query.Limit]
	}

	out := make([]store.Gearset, 0, len(matches))
	for _, gearset := range matches {
		out = append(out, *copyGearset(gearset))
	}
	return out, nil
}

// UpdateGearset implements store.Store.
func (s *Store) UpdateGearset(_ context.Context, id uuid.UUID, upd store.GearsetUpdate) (*store.Gearset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	gearset, ok := s.gearsets[id]
	if !ok {
		return nil, store.ErrNotFound
	}

	if s.gearsetNameTakenLocked(gearset.OwnerID, gearset.ProjectID, upd.Name, id) {
		return nil, store.ErrNameTaken
	}

	// The whole set is written, so a nil description clears one that was there.
	gearset.Name = upd.Name
	gearset.Description = clone(upd.Description)
	gearset.Tags = append([]string{}, upd.Tags...)
	gearset.Slots = maps.Clone(orEmpty(upd.Slots))
	gearset.UpdatedAt = s.tick()

	return copyGearset(gearset), nil
}

// DeleteGearset implements store.Store.
func (s *Store) DeleteGearset(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.gearsets[id]; !ok {
		return store.ErrNotFound
	}
	delete(s.gearsets, id)
	return nil
}

// gearsetNameTakenLocked mirrors the two partial unique indexes: a name is
// taken within one project, or within one account's library, and the
// comparison is case-insensitive. `except` is the gearset being renamed, which
// cannot collide with itself.
func (s *Store) gearsetNameTakenLocked(ownerID uuid.UUID, projectID *uuid.UUID, name string, except uuid.UUID) bool {
	for id, gearset := range s.gearsets {
		if id == except || !strings.EqualFold(gearset.Name, name) {
			continue
		}
		if projectID != nil {
			if gearset.ProjectID != nil && *gearset.ProjectID == *projectID {
				return true
			}
			continue
		}
		if gearset.ProjectID == nil && gearset.OwnerID == ownerID {
			return true
		}
	}
	return false
}

func afterGearsetCursor(gearset *store.Gearset, cursor store.GearsetCursor) bool {
	if !gearset.UpdatedAt.Equal(cursor.UpdatedAt) {
		return gearset.UpdatedAt.Before(cursor.UpdatedAt)
	}
	return strings.Compare(gearset.ID.String(), cursor.ID.String()) < 0
}

func copyGearset(g *store.Gearset) *store.Gearset {
	copied := *g
	copied.Description = clone(g.Description)
	copied.ProjectID = cloneUUID(g.ProjectID)
	copied.Tags = append([]string{}, g.Tags...)
	copied.Slots = maps.Clone(orEmpty(g.Slots))
	return &copied
}

func orEmpty(slots map[string]any) map[string]any {
	if slots == nil {
		return map[string]any{}
	}
	return slots
}
