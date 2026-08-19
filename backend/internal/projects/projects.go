// Package projects implements the project lifecycle: creation, reading,
// editing, forking, and deletion, along with the rules about who may do which.
//
// A project is one complete GearSwap configuration — one generated Lua file.
// Its composition tree travels as a whole document, so there is no partial
// update of the tree here: a client sends the tree it wants stored.
package projects

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/frameworks"
	"github.com/danielkrainas/gearswaplab/backend/internal/paging"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// Errors the service reports. Handlers map these onto HTTP responses.
var (
	// ErrNotFound means the project does not exist, or the caller cannot see
	// it. The two are deliberately the same answer: distinguishing them would
	// let anyone probe for the existence of private projects.
	ErrNotFound = errors.New("projects: not found")
	// ErrForbidden means the caller can see the project but may not change it.
	ErrForbidden = errors.New("projects: not the owner")
	// ErrUnknownFramework means the requested target is not in the catalog.
	ErrUnknownFramework = errors.New("projects: unknown framework target")
	// ErrInvalidName means the name is empty or too long.
	ErrInvalidName = errors.New("projects: invalid name")
	// ErrInvalidVisibility means the visibility is not one this API knows.
	ErrInvalidVisibility = errors.New("projects: invalid visibility")
	// ErrInvalidTags means there are too many tags, or one of them is too long.
	ErrInvalidTags = errors.New("projects: invalid tags")
	// ErrInvalidSort means the ordering is not one this API knows.
	ErrInvalidSort = errors.New("projects: invalid sort")
	// ErrInvalidCursor means the paging cursor was not one we issued.
	ErrInvalidCursor = paging.ErrInvalidCursor
)

// Name length bounds, mirroring the OpenAPI schema.
const (
	MinNameLength = 1
	MaxNameLength = 120
)

// Tag bounds, mirroring the OpenAPI schema. A handful of short labels is what
// tags are for; a list long enough to need scrolling is a description.
const (
	MaxTagLength = 32
	MaxTags      = 10
)

// Page size bounds, mirroring the OpenAPI schema.
const (
	DefaultPageSize = 25
	MaxPageSize     = 100
)

// Service is the project API's business layer.
type Service struct {
	store   store.Store
	catalog *frameworks.Catalog
}

// NewService returns a Service.
func NewService(st store.Store, catalog *frameworks.Catalog) (*Service, error) {
	if st == nil {
		return nil, errors.New("projects: store is required")
	}
	if catalog == nil {
		catalog = frameworks.Default()
	}
	return &Service{store: st, catalog: catalog}, nil
}

// CreateInput describes a project to create.
type CreateInput struct {
	Name        string
	Description *string
	Job         *string
	Tags        []string
	Visibility  *store.Visibility
	Framework   store.FrameworkRef
}

// UpdateInput carries the fields a caller asked to change. Nil fields are left
// alone.
type UpdateInput struct {
	Name        *string
	Description *string
	Job         *string
	// Tags replaces the whole list; an empty one clears it, and nil leaves it
	// alone, since a list is edited as a list rather than a tag at a time.
	Tags       *[]string
	Visibility *store.Visibility
	Framework  *store.FrameworkRef
	Tree       map[string]any
}

// View is a project as one viewer sees it: the stored record, who wrote it,
// and the facts that depend on who is asking.
type View struct {
	store.Project
	// Owner is the account the project belongs to. A project is someone's
	// work and a page that shows it says whose, so the owner travels with the
	// project rather than being looked up again by whoever displays it.
	Owner store.User
	// Source is the project this was forked from, when it was forked and the
	// source is still there. It carries enough to name it — whose it is, what
	// it is called, and which version was taken — because "forked from" is
	// attribution, and an id attributes nothing to anyone reading it.
	Source *Source
	// ViewerHasStarred reports whether the viewer's own star is among the
	// project's StarCount.
	ViewerHasStarred bool
}

// Source is the project a fork came from, as much of it as saying so needs.
type Source struct {
	ID   uuid.UUID
	Name string
	// Version is the version that was copied, which is a fact about the fork
	// rather than about the source: the source has moved on since, and this
	// still says what was taken.
	Version int
	Owner   store.User
}

// Stars is the star state of one project for one viewer.
type Stars struct {
	// Starred reports whether the viewer has starred the project.
	Starred bool
	// Count is how many users have starred it, the viewer included.
	Count int
}

// ListInput selects a page of projects.
type ListInput struct {
	// Owner filters by owner. Nil means everything the viewer can see.
	Owner *uuid.UUID
	// StarredOnly restricts the page to projects the viewer has starred.
	StarredOnly bool
	// Visibility narrows to one visibility.
	Visibility *store.Visibility
	// Tag narrows to projects carrying this tag. Empty means every project.
	Tag string
	// Sort is the order to rank the page in. Empty means most recently
	// updated first.
	Sort   store.ProjectSort
	Limit  int
	Cursor string
}

// Page is one page of projects. Items carry no composition tree — a list of
// trees would be large and is never what a list view needs.
type Page struct {
	Items      []View
	NextCursor string
}

// Create makes a new project owned by the caller.
func (s *Service) Create(ctx context.Context, ownerID uuid.UUID, in CreateInput) (*View, error) {
	name, err := normalizeName(in.Name)
	if err != nil {
		return nil, err
	}
	if _, ok := s.catalog.Find(in.Framework.ID, in.Framework.Version); !ok {
		return nil, fmt.Errorf("%w: %s %s", ErrUnknownFramework, in.Framework.ID, in.Framework.Version)
	}

	visibility := store.VisibilityPrivate
	if in.Visibility != nil {
		if !in.Visibility.Valid() {
			return nil, ErrInvalidVisibility
		}
		visibility = *in.Visibility
	}

	tags, err := normalizeTags(in.Tags)
	if err != nil {
		return nil, err
	}

	project, err := s.store.CreateProject(ctx, store.NewProject{
		OwnerID:     ownerID,
		Name:        name,
		Description: in.Description,
		Job:         in.Job,
		Tags:        tags,
		Visibility:  visibility,
		Framework:   in.Framework,
		// A new project starts with an empty tree; the editor fills it in.
		Tree: map[string]any{},
	})
	if err != nil {
		return nil, err
	}
	// Nobody can have starred a project that did not exist a moment ago, so
	// there is nothing to look up but its owner.
	return s.viewFor(ctx, ownerID, project)
}

// Get returns a project the viewer is allowed to read, tree included.
func (s *Service) Get(ctx context.Context, viewerID, id uuid.UUID) (*View, error) {
	project, err := s.get(ctx, viewerID, id)
	if err != nil {
		return nil, err
	}
	return s.viewFor(ctx, viewerID, project)
}

// get resolves a project the viewer may read, without the viewer-dependent
// decoration Get adds.
func (s *Service) get(ctx context.Context, viewerID, id uuid.UUID) (*store.Project, error) {
	project, err := s.store.ProjectByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !visibleTo(project, viewerID) {
		return nil, ErrNotFound
	}
	return project, nil
}

// List returns a page of projects the viewer can see, most recently updated
// first.
func (s *Service) List(ctx context.Context, viewerID uuid.UUID, in ListInput) (*Page, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultPageSize
	}
	if limit > MaxPageSize {
		limit = MaxPageSize
	}

	if in.Visibility != nil && !in.Visibility.Valid() {
		return nil, ErrInvalidVisibility
	}

	sort := in.Sort
	switch sort {
	case "":
		sort = store.SortRecent
	case store.SortRecent, store.SortStars:
	default:
		return nil, ErrInvalidSort
	}

	cursor, err := decodeCursor(in.Cursor)
	if err != nil {
		return nil, err
	}

	// Asking for nothing is asking for everything, rather than for the
	// projects tagged with an empty string.
	var tag *string
	if trimmed := strings.TrimSpace(in.Tag); trimmed != "" {
		tag = &trimmed
	}

	// A viewer can only list their own stars, so the filter needs no subject
	// beyond the viewer themselves.
	var starredBy *uuid.UUID
	if in.StarredOnly {
		starredBy = &viewerID
	}

	// Ask for one more row than the caller wants: if it comes back, there is
	// another page, and the extra row is dropped.
	rows, err := s.store.ListProjects(ctx, store.ProjectQuery{
		ViewerID:   viewerID,
		OwnerID:    in.Owner,
		StarredBy:  starredBy,
		Visibility: in.Visibility,
		Tag:        tag,
		Sort:       sort,
		Limit:      limit + 1,
		Cursor:     cursor,
	})
	if err != nil {
		return nil, err
	}

	nextCursor := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		position := store.ProjectCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
		if sort == store.SortStars {
			// The next page continues from where this row ranked, so it takes
			// the count with it.
			stars := last.StarCount
			position.Stars = &stars
		}
		nextCursor = encodeCursor(position)
	}

	items, err := s.viewsFor(ctx, viewerID, rows)
	if err != nil {
		return nil, err
	}
	return &Page{Items: items, NextCursor: nextCursor}, nil
}

// Update changes a project the caller owns.
func (s *Service) Update(ctx context.Context, viewerID, id uuid.UUID, in UpdateInput) (*View, error) {
	if err := s.RequireOwner(ctx, viewerID, id); err != nil {
		return nil, err
	}

	upd := store.ProjectUpdate{
		Description: in.Description,
		Job:         in.Job,
		Tree:        in.Tree,
	}

	if in.Name != nil {
		name, err := normalizeName(*in.Name)
		if err != nil {
			return nil, err
		}
		upd.Name = &name
	}
	if in.Tags != nil {
		tags, err := normalizeTags(*in.Tags)
		if err != nil {
			return nil, err
		}
		upd.Tags = &tags
	}
	if in.Visibility != nil {
		if !in.Visibility.Valid() {
			return nil, ErrInvalidVisibility
		}
		upd.Visibility = in.Visibility
	}
	if in.Framework != nil {
		if _, ok := s.catalog.Find(in.Framework.ID, in.Framework.Version); !ok {
			return nil, fmt.Errorf("%w: %s %s", ErrUnknownFramework, in.Framework.ID, in.Framework.Version)
		}
		upd.Framework = in.Framework
	}

	project, err := s.store.UpdateProject(ctx, id, upd)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.viewFor(ctx, viewerID, project)
}

// Delete removes a project the caller owns.
func (s *Service) Delete(ctx context.Context, viewerID, id uuid.UUID) error {
	if err := s.RequireOwner(ctx, viewerID, id); err != nil {
		return err
	}
	if err := s.store.DeleteProject(ctx, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// Fork copies a project the caller can see into their own account. The copy is
// always private, whatever the source was: publishing is a decision the new
// owner makes for themselves.
//
// The copy is deep. A project is its tree, its modes, and its job-scoped
// gearsets together — the tree branches on mode names and wears gearsets by
// name — so copying the tree alone would hand the new owner a configuration
// full of references to things they do not have. Because names are what the
// tree refers to, the copies keep them and nothing has to be rewritten.
//
// The owner's account-wide gearset library is deliberately not copied: it
// belongs to the account rather than to the project, and forking someone's
// project is not a reason to duplicate their library into another one.
func (s *Service) Fork(ctx context.Context, viewerID, id uuid.UUID, name *string) (*View, error) {
	source, err := s.get(ctx, viewerID, id)
	if err != nil {
		return nil, err
	}

	forkName := source.Name
	if name != nil {
		forkName, err = normalizeName(*name)
		if err != nil {
			return nil, err
		}
	}

	// Read what hangs off the source before creating anything, so a failure
	// here leaves no half-made project behind.
	modes, err := s.store.ProjectModes(ctx, source.ID)
	if err != nil {
		return nil, err
	}
	gearsets, err := s.store.ProjectGearsets(ctx, source.ID)
	if err != nil {
		return nil, err
	}

	sourceID := source.ID
	sourceVersion := source.Version
	fork, err := s.store.CreateProject(ctx, store.NewProject{
		OwnerID:     viewerID,
		Name:        forkName,
		Description: source.Description,
		Job:         source.Job,
		Tags:        source.Tags,
		Visibility:  store.VisibilityPrivate,
		Framework:   source.Framework,
		// Which version was taken, so the fork says what it started from even
		// after the source has moved on.
		ForkedFromID:      &sourceID,
		ForkedFromVersion: &sourceVersion,
		Tree:              source.Tree,
	})
	if err != nil {
		return nil, err
	}

	if err := s.copyContents(ctx, viewerID, fork.ID, modes, gearsets); err != nil {
		// The pieces are written one at a time, with no transaction spanning
		// them, so a fork that could not be finished is removed rather than
		// left as a copy that is missing half of what it refers to.
		if cleanup := s.store.DeleteProject(ctx, fork.ID); cleanup != nil && !errors.Is(cleanup, store.ErrNotFound) {
			return nil, fmt.Errorf("%w (and the incomplete fork could not be removed: %v)", err, cleanup)
		}
		return nil, err
	}

	// Stars belong to the project that earned them: a fork starts at zero.
	return s.viewFor(ctx, viewerID, fork)
}

// copyContents writes the source's modes and job-scoped gearsets into the
// fork, as new records owned by the new owner.
func (s *Service) copyContents(ctx context.Context, ownerID, forkID uuid.UUID, modes []store.Mode, gearsets []store.Gearset) error {
	if len(modes) > 0 {
		copies := make([]store.NewMode, len(modes))
		for i, mode := range modes {
			copies[i] = store.NewMode{
				Name:            mode.Name,
				Description:     mode.Description,
				Kind:            mode.Kind,
				Values:          mode.Values,
				InitialValue:    mode.InitialValue,
				Shortcut:        mode.Shortcut,
				GearsetMappings: mode.GearsetMappings,
			}
		}
		if _, err := s.store.ReplaceProjectModes(ctx, forkID, copies); err != nil {
			return err
		}
	}

	for _, gearset := range gearsets {
		if _, err := s.store.CreateGearset(ctx, store.NewGearset{
			OwnerID:     ownerID,
			ProjectID:   &forkID,
			Name:        gearset.Name,
			Description: gearset.Description,
			Tags:        gearset.Tags,
			Slots:       gearset.Slots,
		}); err != nil {
			return err
		}
	}
	return nil
}

// Bounds on what an author can say about a save, generous enough for a
// paragraph and short of an essay nobody will read in a list.
const MaxChangeReasonLength = 500

// ErrInvalidChangeReason means the note attached to a save is too long.
var ErrInvalidChangeReason = errors.New("projects: change reason is too long")

// RecordSave moves a project to its next version and records what the author
// said about the change. Saving is the owner's act, so only they can do it.
//
// The version counts saves rather than writes: the editor writes a flow, a
// list of modes, or a handful of gear sets in one go, and the save they make
// is one thing that happened, whichever of those it touched.
func (s *Service) RecordSave(ctx context.Context, viewerID, id uuid.UUID, reason *string) (*store.ProjectVersion, error) {
	if err := s.RequireOwner(ctx, viewerID, id); err != nil {
		return nil, err
	}

	trimmed := reason
	if reason != nil {
		note := strings.TrimSpace(*reason)
		if len(note) > MaxChangeReasonLength {
			return nil, ErrInvalidChangeReason
		}
		// Nothing said is nothing recorded, rather than an empty line in the
		// history where a reason would be.
		trimmed = nil
		if note != "" {
			trimmed = &note
		}
	}

	version, err := s.store.RecordProjectVersion(ctx, id, trimmed)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return version, nil
}

// History returns a project's saves, newest first, for anyone who may read the
// project.
func (s *Service) History(ctx context.Context, viewerID, id uuid.UUID) ([]store.ProjectVersion, error) {
	if err := s.RequireVisible(ctx, viewerID, id); err != nil {
		return nil, err
	}
	return s.store.ProjectVersions(ctx, id)
}

// SetStar adds or removes the caller's star on a project they can see, their
// own included, and returns the resulting state. Starring is idempotent — a
// user's star counts once — so a repeated call is not an error, which is what
// lets a client retry a toggle without inventing a state.
func (s *Service) SetStar(ctx context.Context, viewerID, id uuid.UUID, starred bool) (*Stars, error) {
	// Resolving the project first is what applies the visibility rule: a
	// private project the caller cannot see reports ErrNotFound rather than
	// quietly accepting a star on something they were never shown.
	if _, err := s.get(ctx, viewerID, id); err != nil {
		return nil, err
	}

	count, err := s.store.SetProjectStar(ctx, id, viewerID, starred)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &Stars{Starred: starred, Count: count}, nil
}

// viewFor decorates one project with its owner and the viewer's own star.
func (s *Service) viewFor(ctx context.Context, viewerID uuid.UUID, project *store.Project) (*View, error) {
	views, err := s.viewsFor(ctx, viewerID, []store.Project{*project})
	if err != nil {
		return nil, err
	}
	return &views[0], nil
}

// viewsFor decorates a page of projects with their owners and the viewer's own
// stars, asking for all of each at once rather than once per row.
func (s *Service) viewsFor(ctx context.Context, viewerID uuid.UUID, rows []store.Project) ([]View, error) {
	ids := make([]uuid.UUID, len(rows))
	sourceIDs := make([]uuid.UUID, 0, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
		if rows[i].ForkedFromID != nil {
			sourceIDs = append(sourceIDs, *rows[i].ForkedFromID)
		}
	}

	starred, err := s.store.StarredProjects(ctx, viewerID, ids)
	if err != nil {
		return nil, err
	}
	// The sources come first: naming one means naming its owner too, so both
	// sets of accounts are fetched in the same request rather than in two.
	sources, err := s.store.ProjectsByID(ctx, sourceIDs)
	if err != nil {
		return nil, err
	}

	people := make([]uuid.UUID, 0, len(rows)+len(sources))
	listed := map[uuid.UUID]bool{}
	for i := range rows {
		if !listed[rows[i].OwnerID] {
			listed[rows[i].OwnerID] = true
			people = append(people, rows[i].OwnerID)
		}
	}
	for _, source := range sources {
		if !listed[source.OwnerID] {
			listed[source.OwnerID] = true
			people = append(people, source.OwnerID)
		}
	}

	accounts, err := s.store.UsersByID(ctx, people)
	if err != nil {
		return nil, err
	}

	views := make([]View, len(rows))
	for i := range rows {
		// An owner who is no longer there leaves the id behind, which is
		// still who the project belongs to.
		owner := accounts[rows[i].OwnerID]
		owner.ID = rows[i].OwnerID
		views[i] = View{
			Project:          rows[i],
			Owner:            owner,
			ViewerHasStarred: starred[rows[i].ID],
		}

		if rows[i].ForkedFromID == nil {
			continue
		}
		// A deleted source clears the backreference, so a source that is not
		// there is one that was removed between reading the two.
		source, ok := sources[*rows[i].ForkedFromID]
		if !ok {
			continue
		}
		author := accounts[source.OwnerID]
		author.ID = source.OwnerID

		// The version copied is the fork's own record of what it took. A fork
		// made before versions existed has none, and reads as the source's
		// first.
		version := 1
		if rows[i].ForkedFromVersion != nil {
			version = *rows[i].ForkedFromVersion
		}
		views[i].Source = &Source{
			ID:      source.ID,
			Name:    source.Name,
			Version: version,
			Owner:   author,
		}
	}
	return views, nil
}

// RequireVisible reports whether the viewer may read a project, answering
// ErrNotFound when they may not. Resources that hang off a project — modes,
// job-scoped gearsets — read through this rather than repeating the rule.
func (s *Service) RequireVisible(ctx context.Context, viewerID, id uuid.UUID) error {
	_, err := s.get(ctx, viewerID, id)
	return err
}

// RequireOwner resolves a project and checks the caller may change it. A
// project the caller cannot even see reports ErrNotFound rather than
// ErrForbidden, so a refusal never confirms that a private project exists.
func (s *Service) RequireOwner(ctx context.Context, viewerID, id uuid.UUID) error {
	project, err := s.store.ProjectByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !visibleTo(project, viewerID) {
		return ErrNotFound
	}
	if project.OwnerID != viewerID {
		return ErrForbidden
	}
	return nil
}

func visibleTo(project *store.Project, viewerID uuid.UUID) bool {
	return project.OwnerID == viewerID || project.Visibility == store.VisibilityPublic
}

// normalizeTags tidies a list of tags: each one trimmed, the blank ones
// dropped, and the repeats — however they were capitalized — kept once, in the
// order they were first written.
func normalizeTags(tags []string) ([]string, error) {
	tidied := make([]string, 0, len(tags))
	seen := map[string]bool{}

	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		if len(tag) > MaxTagLength {
			return nil, fmt.Errorf("%w: %q is longer than %d characters", ErrInvalidTags, tag, MaxTagLength)
		}

		folded := strings.ToLower(tag)
		if seen[folded] {
			continue
		}
		seen[folded] = true
		tidied = append(tidied, tag)
	}

	if len(tidied) > MaxTags {
		return nil, fmt.Errorf("%w: a project may carry %d tags", ErrInvalidTags, MaxTags)
	}
	return tidied, nil
}

func normalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if len(name) < MinNameLength || len(name) > MaxNameLength {
		return "", ErrInvalidName
	}
	return name, nil
}

func encodeCursor(cursor store.ProjectCursor) string {
	return paging.Encode(paging.Position{
		UpdatedAt: cursor.UpdatedAt,
		ID:        cursor.ID,
		Stars:     cursor.Stars,
	})
}

func decodeCursor(encoded string) (*store.ProjectCursor, error) {
	position, err := paging.Decode(encoded)
	if err != nil || position == nil {
		return nil, err
	}
	return &store.ProjectCursor{
		UpdatedAt: position.UpdatedAt,
		ID:        position.ID,
		Stars:     position.Stars,
	}, nil
}
