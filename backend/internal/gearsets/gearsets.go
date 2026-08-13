// Package gearsets implements named gearsets in both scopes: job-scoped sets
// belonging to one project, and the account-wide library.
//
// The two scopes are one resource with one difference — what the set hangs
// off — because the composition tree references them the same way, by name
// plus scope, and the editor edits them with the same component.
package gearsets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/paging"
	"github.com/danielkrainas/gearswaplab/backend/internal/projects"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// Errors the service reports. Handlers map these onto HTTP responses.
var (
	// ErrNotFound means the gearset does not exist, or the caller cannot see
	// it — deliberately the same answer, so a refusal never confirms that a
	// private project's gearset exists.
	ErrNotFound = errors.New("gearsets: not found")
	// ErrForbidden means the caller can see the gearset but may not change it.
	ErrForbidden = errors.New("gearsets: not the owner")
	// ErrNameTaken means the scope already holds a gearset with that name.
	ErrNameTaken = errors.New("gearsets: name already used in this scope")
	// ErrInvalid means the gearset is not one this API can store.
	ErrInvalid = errors.New("gearsets: invalid gearset")
	// ErrInvalidCursor means the paging cursor was not one we issued.
	ErrInvalidCursor = paging.ErrInvalidCursor
)

// Bounds, mirroring the OpenAPI schema and leaving room for a full set.
const (
	MaxNameLength     = 120
	MaxSlots          = 32
	MaxItemNameLength = 120
	MaxAugments       = 16
	MaxTags           = 16
	MaxTagLength      = 32

	DefaultPageSize = 25
	MaxPageSize     = 100
)

// Service is the gearset API's business layer.
type Service struct {
	store store.Store
	// projects answers who may read and who may change a project; job-scoped
	// gearsets inherit those answers rather than restating them.
	projects *projects.Service
}

// NewService returns a Service.
func NewService(st store.Store, projectService *projects.Service) (*Service, error) {
	if st == nil {
		return nil, errors.New("gearsets: store is required")
	}
	if projectService == nil {
		return nil, errors.New("gearsets: project service is required")
	}
	return &Service{store: st, projects: projectService}, nil
}

// Input describes a gearset to create or the new state of one.
type Input struct {
	Name        string
	Description *string
	Tags        []string
	Slots       map[string]any
}

// ListInput selects a page of the caller's library.
type ListInput struct {
	Tag    *string
	Limit  int
	Cursor string
}

// Page is one page of library gearsets.
type Page struct {
	Items      []store.Gearset
	NextCursor string
}

// CreateForProject adds a job-scoped gearset to a project the caller owns.
func (s *Service) CreateForProject(ctx context.Context, viewerID, projectID uuid.UUID, in Input) (*store.Gearset, error) {
	if err := s.requireProjectOwner(ctx, viewerID, projectID); err != nil {
		return nil, err
	}

	normalized, err := normalize(in)
	if err != nil {
		return nil, err
	}
	normalized.OwnerID = viewerID
	normalized.ProjectID = &projectID

	return s.create(ctx, *normalized)
}

// CreateInLibrary adds a gearset to the caller's account-wide library.
func (s *Service) CreateInLibrary(ctx context.Context, viewerID uuid.UUID, in Input) (*store.Gearset, error) {
	normalized, err := normalize(in)
	if err != nil {
		return nil, err
	}
	normalized.OwnerID = viewerID

	return s.create(ctx, *normalized)
}

func (s *Service) create(ctx context.Context, in store.NewGearset) (*store.Gearset, error) {
	gearset, err := s.store.CreateGearset(ctx, in)
	switch {
	case errors.Is(err, store.ErrNameTaken):
		return nil, fmt.Errorf("%w: %s", ErrNameTaken, in.Name)
	case errors.Is(err, store.ErrNotFound):
		return nil, ErrNotFound
	case err != nil:
		return nil, err
	}
	return gearset, nil
}

// ForProject lists a project's job-scoped gearsets, for anyone who can read
// the project.
func (s *Service) ForProject(ctx context.Context, viewerID, projectID uuid.UUID) ([]store.Gearset, error) {
	if err := s.projects.RequireVisible(ctx, viewerID, projectID); err != nil {
		return nil, projectError(err)
	}
	return s.store.ProjectGearsets(ctx, projectID)
}

// Library returns a page of the caller's library gearsets.
func (s *Service) Library(ctx context.Context, viewerID uuid.UUID, in ListInput) (*Page, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = DefaultPageSize
	}
	if limit > MaxPageSize {
		limit = MaxPageSize
	}

	position, err := paging.Decode(in.Cursor)
	if err != nil {
		return nil, err
	}

	query := store.GearsetQuery{OwnerID: viewerID, Tag: in.Tag, Limit: limit + 1}
	if position != nil {
		query.Cursor = &store.GearsetCursor{UpdatedAt: position.UpdatedAt, ID: position.ID}
	}

	rows, err := s.store.ListLibraryGearsets(ctx, query)
	if err != nil {
		return nil, err
	}

	page := &Page{Items: rows}
	if len(rows) > limit {
		page.Items = rows[:limit]
		last := page.Items[len(page.Items)-1]
		page.NextCursor = paging.Encode(paging.Position{UpdatedAt: last.UpdatedAt, ID: last.ID})
	}
	return page, nil
}

// Get returns a gearset the viewer may read: their own, or a job-scoped one
// belonging to a project they can see.
func (s *Service) Get(ctx context.Context, viewerID, id uuid.UUID) (*store.Gearset, error) {
	gearset, err := s.store.GearsetByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := s.requireVisible(ctx, viewerID, gearset); err != nil {
		return nil, err
	}
	return gearset, nil
}

// Update rewrites a gearset the caller owns. The input is the gearset's new
// state, not a patch: the editor edits a whole set.
func (s *Service) Update(ctx context.Context, viewerID, id uuid.UUID, in Input) (*store.Gearset, error) {
	gearset, err := s.requireOwner(ctx, viewerID, id)
	if err != nil {
		return nil, err
	}

	normalized, err := normalize(in)
	if err != nil {
		return nil, err
	}

	updated, err := s.store.UpdateGearset(ctx, gearset.ID, store.GearsetUpdate{
		Name:        normalized.Name,
		Description: normalized.Description,
		Tags:        normalized.Tags,
		Slots:       normalized.Slots,
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, ErrNotFound
	case errors.Is(err, store.ErrNameTaken):
		return nil, fmt.Errorf("%w: %s", ErrNameTaken, normalized.Name)
	case err != nil:
		return nil, err
	}
	return updated, nil
}

// Delete removes a gearset the caller owns.
func (s *Service) Delete(ctx context.Context, viewerID, id uuid.UUID) error {
	gearset, err := s.requireOwner(ctx, viewerID, id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteGearset(ctx, gearset.ID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// requireVisible applies the read rule: your own gearsets, plus the job-scoped
// gearsets of any project you can see.
func (s *Service) requireVisible(ctx context.Context, viewerID uuid.UUID, gearset *store.Gearset) error {
	if gearset.OwnerID == viewerID {
		return nil
	}
	if gearset.ProjectID == nil {
		// A library gearset is private to its owner.
		return ErrNotFound
	}
	if err := s.projects.RequireVisible(ctx, viewerID, *gearset.ProjectID); err != nil {
		return projectError(err)
	}
	return nil
}

// requireOwner resolves a gearset and checks the caller may change it. One the
// caller cannot see reports ErrNotFound rather than ErrForbidden.
func (s *Service) requireOwner(ctx context.Context, viewerID, id uuid.UUID) (*store.Gearset, error) {
	gearset, err := s.Get(ctx, viewerID, id)
	if err != nil {
		return nil, err
	}
	if gearset.OwnerID != viewerID {
		return nil, ErrForbidden
	}
	return gearset, nil
}

// requireProjectOwner maps the project service's answers onto this service's
// errors, so a caller sees one vocabulary.
func (s *Service) requireProjectOwner(ctx context.Context, viewerID, projectID uuid.UUID) error {
	return projectError(s.projects.RequireOwner(ctx, viewerID, projectID))
}

func projectError(err error) error {
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, projects.ErrForbidden):
		return ErrForbidden
	default:
		return err
	}
}

// normalize validates a gearset and returns it in the form the store takes.
func normalize(in Input) (*store.NewGearset, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > MaxNameLength {
		return nil, fmt.Errorf("%w: a name is 1 to %d characters", ErrInvalid, MaxNameLength)
	}

	tags, err := normalizeTags(in.Tags)
	if err != nil {
		return nil, err
	}
	slots, err := normalizeSlots(in.Slots)
	if err != nil {
		return nil, err
	}

	gearset := &store.NewGearset{Name: name, Tags: tags, Slots: slots}
	if description := in.Description; description != nil {
		if trimmed := strings.TrimSpace(*description); trimmed != "" {
			gearset.Description = &trimmed
		}
	}
	return gearset, nil
}

func normalizeTags(raw []string) ([]string, error) {
	if len(raw) > MaxTags {
		return nil, fmt.Errorf("%w: a gearset carries at most %d tags", ErrInvalid, MaxTags)
	}

	tags := []string{}
	for _, tag := range raw {
		trimmed := strings.TrimSpace(tag)
		if trimmed == "" {
			continue
		}
		if len(trimmed) > MaxTagLength {
			return nil, fmt.Errorf("%w: the tag %q is longer than %d characters", ErrInvalid, trimmed, MaxTagLength)
		}
		if !containsFold(tags, trimmed) {
			tags = append(tags, trimmed)
		}
	}
	return tags, nil
}

// normalizeSlots checks the slot map is what the API describes: slot names
// mapped to items that at least have a name. The document is stored as it
// arrives otherwise — extra fields belong to the framework target, not here.
func normalizeSlots(raw map[string]any) (map[string]any, error) {
	if len(raw) > MaxSlots {
		return nil, fmt.Errorf("%w: a gearset fills at most %d slots", ErrInvalid, MaxSlots)
	}

	slots := map[string]any{}
	for slot, value := range raw {
		name := strings.TrimSpace(slot)
		if name == "" {
			return nil, fmt.Errorf("%w: a slot name cannot be blank", ErrInvalid)
		}

		item, err := normalizeItem(name, value)
		if err != nil {
			return nil, err
		}
		slots[name] = item
	}
	return slots, nil
}

func normalizeItem(slot string, value any) (map[string]any, error) {
	item, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: %s must be an item object", ErrInvalid, slot)
	}

	name, _ := item["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" || len(name) > MaxItemNameLength {
		return nil, fmt.Errorf("%w: %s needs an item name of 1 to %d characters",
			ErrInvalid, slot, MaxItemNameLength)
	}

	normalized := map[string]any{}
	for key, field := range item {
		normalized[key] = field
	}
	normalized["name"] = name

	if augments, present := item["augments"]; present {
		list, ok := augments.([]any)
		if !ok || len(list) > MaxAugments {
			return nil, fmt.Errorf("%w: %s has at most %d augments, as a list of strings",
				ErrInvalid, slot, MaxAugments)
		}
		for _, augment := range list {
			if _, ok := augment.(string); !ok {
				return nil, fmt.Errorf("%w: an augment of %s is not text", ErrInvalid, slot)
			}
		}
	}
	return normalized, nil
}

func containsFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}
