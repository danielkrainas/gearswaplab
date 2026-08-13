// Package projects implements the project lifecycle: creation, reading,
// editing, forking, and deletion, along with the rules about who may do which.
//
// A project is one complete GearSwap configuration — one generated Lua file.
// Its composition tree travels as a whole document, so there is no partial
// update of the tree here: a client sends the tree it wants stored.
package projects

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/frameworks"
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
	// ErrInvalidCursor means the paging cursor was not one we issued.
	ErrInvalidCursor = errors.New("projects: invalid cursor")
)

// Name length bounds, mirroring the OpenAPI schema.
const (
	MinNameLength = 1
	MaxNameLength = 120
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
	Visibility  *store.Visibility
	Framework   store.FrameworkRef
}

// UpdateInput carries the fields a caller asked to change. Nil fields are left
// alone.
type UpdateInput struct {
	Name        *string
	Description *string
	Job         *string
	Visibility  *store.Visibility
	Framework   *store.FrameworkRef
	Tree        map[string]any
}

// ListInput selects a page of projects.
type ListInput struct {
	// Owner filters by owner. Nil means everything the viewer can see.
	Owner *uuid.UUID
	// Visibility narrows to one visibility.
	Visibility *store.Visibility
	Limit      int
	Cursor     string
}

// Page is one page of projects. Items carry no composition tree — a list of
// trees would be large and is never what a list view needs.
type Page struct {
	Items      []store.Project
	NextCursor string
}

// Create makes a new project owned by the caller.
func (s *Service) Create(ctx context.Context, ownerID uuid.UUID, in CreateInput) (*store.Project, error) {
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

	return s.store.CreateProject(ctx, store.NewProject{
		OwnerID:     ownerID,
		Name:        name,
		Description: in.Description,
		Job:         in.Job,
		Visibility:  visibility,
		Framework:   in.Framework,
		// A new project starts with an empty tree; the editor fills it in.
		Tree: map[string]any{},
	})
}

// Get returns a project the viewer is allowed to read, tree included.
func (s *Service) Get(ctx context.Context, viewerID, id uuid.UUID) (*store.Project, error) {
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

	cursor, err := decodeCursor(in.Cursor)
	if err != nil {
		return nil, err
	}

	// Ask for one more row than the caller wants: if it comes back, there is
	// another page, and the extra row is dropped.
	rows, err := s.store.ListProjects(ctx, store.ProjectQuery{
		ViewerID:   viewerID,
		OwnerID:    in.Owner,
		Visibility: in.Visibility,
		Limit:      limit + 1,
		Cursor:     cursor,
	})
	if err != nil {
		return nil, err
	}

	page := &Page{Items: rows}
	if len(rows) > limit {
		page.Items = rows[:limit]
		last := page.Items[len(page.Items)-1]
		page.NextCursor = encodeCursor(store.ProjectCursor{UpdatedAt: last.UpdatedAt, ID: last.ID})
	}
	return page, nil
}

// Update changes a project the caller owns.
func (s *Service) Update(ctx context.Context, viewerID, id uuid.UUID, in UpdateInput) (*store.Project, error) {
	if err := s.requireOwner(ctx, viewerID, id); err != nil {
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
	return project, err
}

// Delete removes a project the caller owns.
func (s *Service) Delete(ctx context.Context, viewerID, id uuid.UUID) error {
	if err := s.requireOwner(ctx, viewerID, id); err != nil {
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
func (s *Service) Fork(ctx context.Context, viewerID, id uuid.UUID, name *string) (*store.Project, error) {
	source, err := s.Get(ctx, viewerID, id)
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

	sourceID := source.ID
	return s.store.CreateProject(ctx, store.NewProject{
		OwnerID:      viewerID,
		Name:         forkName,
		Description:  source.Description,
		Job:          source.Job,
		Visibility:   store.VisibilityPrivate,
		Framework:    source.Framework,
		ForkedFromID: &sourceID,
		Tree:         source.Tree,
	})
}

// requireOwner resolves a project and checks the caller may change it. A
// project the caller cannot even see reports ErrNotFound rather than
// ErrForbidden, so a refusal never confirms that a private project exists.
func (s *Service) requireOwner(ctx context.Context, viewerID, id uuid.UUID) error {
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

func normalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if len(name) < MinNameLength || len(name) > MaxNameLength {
		return "", ErrInvalidName
	}
	return name, nil
}

// Cursors are opaque to clients but need no secrecy: they carry a timestamp
// and an id that the holder could already see. Signing them would buy nothing;
// validating the shape is enough to keep a malformed one from reaching SQL.
func encodeCursor(cursor store.ProjectCursor) string {
	raw := fmt.Sprintf("%d:%s", cursor.UpdatedAt.UTC().UnixNano(), cursor.ID)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(encoded string) (*store.ProjectCursor, error) {
	if encoded == "" {
		return nil, nil
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	nanos, id, found := strings.Cut(string(raw), ":")
	if !found {
		return nil, ErrInvalidCursor
	}

	unixNano, err := strconv.ParseInt(nanos, 10, 64)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	parsedID, err := uuid.Parse(id)
	if err != nil {
		return nil, ErrInvalidCursor
	}
	return &store.ProjectCursor{UpdatedAt: time.Unix(0, unixNano).UTC(), ID: parsedID}, nil
}
