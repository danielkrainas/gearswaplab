package memory

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// CreateProject implements store.Store.
func (s *Store) CreateProject(_ context.Context, in store.NewProject) (*store.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	visibility := in.Visibility
	if visibility == "" {
		visibility = store.VisibilityPrivate
	}
	tree := in.Tree
	if tree == nil {
		tree = map[string]any{}
	}

	now := s.tick()
	project := &store.Project{
		ID:                uuid.New(),
		OwnerID:           in.OwnerID,
		Name:              in.Name,
		Description:       clone(in.Description),
		Job:               clone(in.Job),
		Tags:              append([]string{}, in.Tags...),
		Visibility:        visibility,
		Framework:         in.Framework,
		ForkedFromID:      cloneUUID(in.ForkedFromID),
		ForkedFromVersion: cloneInt(in.ForkedFromVersion),
		Version:           1,
		Tree:              maps.Clone(tree),
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	s.projects[project.ID] = project
	// A project exists at version one, and its history says so from the start.
	s.versions[project.ID] = []store.ProjectVersion{{Version: 1, CreatedAt: now}}
	return s.copyProject(project, true), nil
}

// RecordProjectVersion implements store.Store.
func (s *Store) RecordProjectVersion(_ context.Context, projectID uuid.UUID, reason *string) (*store.ProjectVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	project, ok := s.projects[projectID]
	if !ok {
		return nil, store.ErrNotFound
	}

	project.Version++
	project.UpdatedAt = s.tick()

	recorded := store.ProjectVersion{
		Version:   project.Version,
		Reason:    clone(reason),
		CreatedAt: project.UpdatedAt,
	}
	s.versions[projectID] = append(s.versions[projectID], recorded)

	copied := recorded
	copied.Reason = clone(recorded.Reason)
	return &copied, nil
}

// ProjectVersions implements store.Store.
func (s *Store) ProjectVersions(_ context.Context, projectID uuid.UUID) ([]store.ProjectVersion, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stored := s.versions[projectID]
	versions := make([]store.ProjectVersion, 0, len(stored))
	// Newest first, the way the SQL implementation orders them.
	for i := len(stored) - 1; i >= 0; i-- {
		version := stored[i]
		version.Reason = clone(stored[i].Reason)
		versions = append(versions, version)
	}
	return versions, nil
}

// ProjectByID implements store.Store.
func (s *Store) ProjectByID(_ context.Context, id uuid.UUID) (*store.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	project, ok := s.projects[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return s.copyProject(project, true), nil
}

// ProjectsByID implements store.Store.
func (s *Store) ProjectsByID(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]store.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	found := make(map[uuid.UUID]store.Project, len(ids))
	for _, id := range ids {
		if project, ok := s.projects[id]; ok {
			found[id] = *s.copyProject(project, false)
		}
	}
	return found, nil
}

// ListProjects implements store.Store.
func (s *Store) ListProjects(_ context.Context, query store.ProjectQuery) ([]store.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	matches := make([]*store.Project, 0, len(s.projects))
	for _, project := range s.projects {
		if !visibleTo(project, query.ViewerID) {
			continue
		}
		if query.OwnerID != nil && project.OwnerID != *query.OwnerID {
			continue
		}
		if query.StarredBy != nil {
			if _, ok := s.stars[starKey{projectID: project.ID, userID: *query.StarredBy}]; !ok {
				continue
			}
		}
		if query.Visibility != nil && project.Visibility != *query.Visibility {
			continue
		}
		if query.Tag != nil && !hasTag(project.Tags, *query.Tag) {
			continue
		}
		matches = append(matches, project)
	}

	// Most recently updated first, or most starred first when that is what
	// was asked for; ties break by id so paging is stable either way.
	byStars := query.Sort == store.SortStars
	slices.SortFunc(matches, func(a, b *store.Project) int {
		if byStars {
			if count := s.countStarsLocked(b.ID) - s.countStarsLocked(a.ID); count != 0 {
				return count
			}
		}
		if !a.UpdatedAt.Equal(b.UpdatedAt) {
			return b.UpdatedAt.Compare(a.UpdatedAt)
		}
		return strings.Compare(b.ID.String(), a.ID.String())
	})

	if query.Cursor != nil {
		matches = slices.DeleteFunc(matches, func(p *store.Project) bool {
			stars := 0
			if byStars {
				stars = s.countStarsLocked(p.ID)
			}
			return !afterCursor(p, stars, byStars, *query.Cursor)
		})
	}
	if query.Limit > 0 && len(matches) > query.Limit {
		matches = matches[:query.Limit]
	}

	page := make([]store.Project, 0, len(matches))
	for _, project := range matches {
		page = append(page, *s.copyProject(project, query.IncludeTree))
	}
	return page, nil
}

// UpdateProject implements store.Store.
func (s *Store) UpdateProject(_ context.Context, id uuid.UUID, upd store.ProjectUpdate) (*store.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	project, ok := s.projects[id]
	if !ok {
		return nil, store.ErrNotFound
	}

	if upd.Name != nil {
		project.Name = *upd.Name
	}
	if upd.Description != nil {
		project.Description = clone(upd.Description)
	}
	if upd.Job != nil {
		project.Job = clone(upd.Job)
	}
	if upd.Tags != nil {
		project.Tags = append([]string{}, *upd.Tags...)
	}
	if upd.Visibility != nil {
		project.Visibility = *upd.Visibility
	}
	if upd.Framework != nil {
		project.Framework = *upd.Framework
	}
	if upd.Tree != nil {
		project.Tree = maps.Clone(upd.Tree)
	}
	project.UpdatedAt = s.tick()

	return s.copyProject(project, true), nil
}

// DeleteProject implements store.Store.
func (s *Store) DeleteProject(_ context.Context, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.projects[id]; !ok {
		return store.ErrNotFound
	}
	delete(s.projects, id)

	// A deleted project takes its stars, modes, versions, and job-scoped
	// gearsets with it, as the schema's ON DELETE CASCADE does.
	for key := range s.stars {
		if key.projectID == id {
			delete(s.stars, key)
		}
	}
	delete(s.modes, id)
	delete(s.versions, id)
	for gearsetID, gearset := range s.gearsets {
		if gearset.ProjectID != nil && *gearset.ProjectID == id {
			delete(s.gearsets, gearsetID)
		}
	}

	// A deleted project leaves its forks in place; they just lose the link,
	// which is what the schema's ON DELETE SET NULL does.
	for _, project := range s.projects {
		if project.ForkedFromID != nil && *project.ForkedFromID == id {
			project.ForkedFromID = nil
		}
	}
	return nil
}

// SetProjectStar implements store.Store.
func (s *Store) SetProjectStar(_ context.Context, projectID, userID uuid.UUID, starred bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.projects[projectID]; !ok {
		return 0, store.ErrNotFound
	}

	key := starKey{projectID: projectID, userID: userID}
	if starred {
		// Re-starring keeps the first star's timestamp: the map key is the
		// whole record, so writing it twice is writing it once.
		if _, ok := s.stars[key]; !ok {
			s.stars[key] = s.tick()
		}
	} else {
		delete(s.stars, key)
	}
	return s.countStarsLocked(projectID), nil
}

// StarredProjects implements store.Store.
func (s *Store) StarredProjects(_ context.Context, userID uuid.UUID, projectIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	starred := map[uuid.UUID]bool{}
	for _, id := range projectIDs {
		if _, ok := s.stars[starKey{projectID: id, userID: userID}]; ok {
			starred[id] = true
		}
	}
	return starred, nil
}

func (s *Store) countStarsLocked(projectID uuid.UUID) int {
	count := 0
	for key := range s.stars {
		if key.projectID == projectID {
			count++
		}
	}
	return count
}

// tick returns a timestamp that is always strictly greater than the last one
// handed out. Real time is too coarse here: a test that writes several
// projects in the same microsecond would otherwise get an unstable order,
// where PostgreSQL's now() advances between statements.
func (s *Store) tick() time.Time {
	now := time.Now().UTC()
	if !now.After(s.lastTick) {
		now = s.lastTick.Add(time.Microsecond)
	}
	s.lastTick = now
	return now
}

func visibleTo(project *store.Project, viewer uuid.UUID) bool {
	return project.OwnerID == viewer || project.Visibility == store.VisibilityPublic
}

// afterCursor reports whether the project sorts strictly after the cursor
// position, matching the tuple comparison the SQL implementation uses.
// afterCursor reports whether a project falls after the last row of the
// previous page, in the order that page was walking: the star count comes
// first when the listing is ranked by it, and the rest of the key breaks the
// ties it leaves.
func afterCursor(project *store.Project, stars int, byStars bool, cursor store.ProjectCursor) bool {
	if byStars && cursor.Stars != nil && stars != *cursor.Stars {
		return stars < *cursor.Stars
	}
	if !project.UpdatedAt.Equal(cursor.UpdatedAt) {
		return project.UpdatedAt.Before(cursor.UpdatedAt)
	}
	return strings.Compare(project.ID.String(), cursor.ID.String()) < 0
}

// copyProject renders a stored project for a caller. The star count is counted
// from the stars themselves rather than kept on the record, mirroring the SQL
// implementation, where it is a subquery rather than a column.
func (s *Store) copyProject(p *store.Project, withTree bool) *store.Project {
	copied := *p
	copied.Description = clone(p.Description)
	copied.Job = clone(p.Job)
	copied.Tags = append([]string{}, p.Tags...)
	copied.ForkedFromID = cloneUUID(p.ForkedFromID)
	copied.ForkedFromVersion = cloneInt(p.ForkedFromVersion)
	copied.StarCount = s.countStarsLocked(p.ID)
	copied.Tree = nil
	if withTree {
		copied.Tree = maps.Clone(p.Tree)
	}
	return &copied
}

// hasTag matches the way the database does: folded, so a project tagged
// "Cure" is found by someone who typed "cure".
func hasTag(tags []string, wanted string) bool {
	for _, tag := range tags {
		if strings.EqualFold(tag, wanted) {
			return true
		}
	}
	return false
}

func cloneInt(n *int) *int {
	if n == nil {
		return nil
	}
	v := *n
	return &v
}

func cloneUUID(id *uuid.UUID) *uuid.UUID {
	if id == nil {
		return nil
	}
	v := *id
	return &v
}
