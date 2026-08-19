package handlers

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/auth"
	"github.com/danielkrainas/gearswaplab/backend/internal/projects"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// ListProjects returns a page of projects the caller can see.
func (h *Handler) ListProjects(ctx context.Context, request api.ListProjectsRequestObject) (api.ListProjectsResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	in := projects.ListInput{}
	if request.Params.Limit != nil {
		in.Limit = *request.Params.Limit
	}
	if request.Params.Cursor != nil {
		in.Cursor = *request.Params.Cursor
	}
	if request.Params.Visibility != nil {
		visibility := store.Visibility(*request.Params.Visibility)
		in.Visibility = &visibility
	}
	if request.Params.Tag != nil {
		in.Tag = *request.Params.Tag
	}
	if request.Params.Sort != nil {
		in.Sort = store.ProjectSort(*request.Params.Sort)
	}
	// The spec allows one value here, so its presence is the whole meaning.
	in.StarredOnly = request.Params.Starred != nil
	if request.Params.Owner != nil {
		owner, err := parseOwner(*request.Params.Owner, principal.UserID)
		if err != nil {
			return api.ListProjects400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
		}
		in.Owner = owner
	}

	page, err := h.projects.List(ctx, principal.UserID, in)
	if err != nil {
		if response, handled := projectErrorForList(err); handled {
			return response, nil
		}
		return nil, err
	}

	items := make([]api.Project, 0, len(page.Items))
	for i := range page.Items {
		items = append(items, apiProject(&page.Items[i]))
	}

	body := api.ProjectPage{Items: items}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	return api.ListProjects200JSONResponse(body), nil
}

// CreateProject makes a new project owned by the caller.
func (h *Handler) CreateProject(ctx context.Context, request api.CreateProjectRequestObject) (api.CreateProjectResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	in := projects.CreateInput{
		Name:        request.Body.Name,
		Description: request.Body.Description,
		Job:         request.Body.Job,
		Framework:   storeFrameworkRef(request.Body.Framework),
	}
	if request.Body.Tags != nil {
		in.Tags = *request.Body.Tags
	}
	if request.Body.Visibility != nil {
		visibility := store.Visibility(*request.Body.Visibility)
		in.Visibility = &visibility
	}

	project, err := h.projects.Create(ctx, principal.UserID, in)
	if err != nil {
		if isProjectInputError(err) {
			return api.CreateProject400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
		}
		return nil, err
	}
	return api.CreateProject201JSONResponse(apiProject(project)), nil
}

// GetProject returns one project, composition tree included.
func (h *Handler) GetProject(ctx context.Context, request api.GetProjectRequestObject) (api.GetProjectResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	project, err := h.projects.Get(ctx, principal.UserID, request.ProjectId)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.GetProject404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case err != nil:
		return nil, err
	}
	return api.GetProject200JSONResponse(apiProjectWithTree(project)), nil
}

// UpdateProject changes a project the caller owns.
func (h *Handler) UpdateProject(ctx context.Context, request api.UpdateProjectRequestObject) (api.UpdateProjectResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	in := projects.UpdateInput{
		Name:        request.Body.Name,
		Description: request.Body.Description,
		Job:         request.Body.Job,
	}
	if request.Body.Tags != nil {
		// A list sent is the list wanted, empty included: tags are edited as a
		// list rather than one at a time.
		tags := []string(*request.Body.Tags)
		in.Tags = &tags
	}
	if request.Body.Visibility != nil {
		visibility := store.Visibility(*request.Body.Visibility)
		in.Visibility = &visibility
	}
	if request.Body.Framework != nil {
		framework := storeFrameworkRef(*request.Body.Framework)
		in.Framework = &framework
	}
	if request.Body.Tree != nil {
		in.Tree = map[string]any(*request.Body.Tree)
	}

	project, err := h.projects.Update(ctx, principal.UserID, request.ProjectId, in)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.UpdateProject404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case errors.Is(err, projects.ErrForbidden):
		return api.UpdateProject403JSONResponse{ForbiddenJSONResponse: notOwner()}, nil
	case isProjectInputError(err):
		return api.UpdateProject400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return api.UpdateProject200JSONResponse(apiProjectWithTree(project)), nil
}

// DeleteProject removes a project the caller owns.
func (h *Handler) DeleteProject(ctx context.Context, request api.DeleteProjectRequestObject) (api.DeleteProjectResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	err = h.projects.Delete(ctx, principal.UserID, request.ProjectId)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.DeleteProject404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case errors.Is(err, projects.ErrForbidden):
		return api.DeleteProject403JSONResponse{ForbiddenJSONResponse: notOwner()}, nil
	case err != nil:
		return nil, err
	}
	return api.DeleteProject204Response{}, nil
}

// ListProjectVersions returns a project's saves, newest first.
func (h *Handler) ListProjectVersions(ctx context.Context, request api.ListProjectVersionsRequestObject) (api.ListProjectVersionsResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	versions, err := h.projects.History(ctx, principal.UserID, request.ProjectId)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.ListProjectVersions404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case err != nil:
		return nil, err
	}

	out := make([]api.ProjectVersion, 0, len(versions))
	for _, version := range versions {
		out = append(out, api.ProjectVersion{
			Version:   version.Version,
			Reason:    version.Reason,
			CreatedAt: version.CreatedAt,
		})
	}
	return api.ListProjectVersions200JSONResponse(out), nil
}

// RecordProjectSave moves a project to its next version.
func (h *Handler) RecordProjectSave(ctx context.Context, request api.RecordProjectSaveRequestObject) (api.RecordProjectSaveResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	var reason *string
	if request.Body != nil {
		reason = request.Body.Reason
	}

	version, err := h.projects.RecordSave(ctx, principal.UserID, request.ProjectId, reason)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.RecordProjectSave404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case errors.Is(err, projects.ErrForbidden):
		return api.RecordProjectSave403JSONResponse{ForbiddenJSONResponse: notOwner()}, nil
	case errors.Is(err, projects.ErrInvalidChangeReason):
		return api.RecordProjectSave400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
	case err != nil:
		return nil, err
	}

	return api.RecordProjectSave201JSONResponse{
		Version:   version.Version,
		Reason:    version.Reason,
		CreatedAt: version.CreatedAt,
	}, nil
}

// ForkProject copies a visible project into the caller's account.
func (h *Handler) ForkProject(ctx context.Context, request api.ForkProjectRequestObject) (api.ForkProjectResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	var name *string
	if request.Body != nil {
		name = request.Body.Name
	}

	project, err := h.projects.Fork(ctx, principal.UserID, request.ProjectId, name)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.ForkProject404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case isProjectInputError(err):
		return api.ForkProject400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return api.ForkProject201JSONResponse(apiProjectWithTree(project)), nil
}

// StarProject adds the caller's star to a project they can see.
func (h *Handler) StarProject(ctx context.Context, request api.StarProjectRequestObject) (api.StarProjectResponseObject, error) {
	stars, err := h.setStar(ctx, request.ProjectId, true)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.StarProject404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case err != nil:
		return nil, err
	}
	return api.StarProject200JSONResponse(*stars), nil
}

// UnstarProject removes the caller's star from a project.
func (h *Handler) UnstarProject(ctx context.Context, request api.UnstarProjectRequestObject) (api.UnstarProjectResponseObject, error) {
	stars, err := h.setStar(ctx, request.ProjectId, false)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.UnstarProject404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case err != nil:
		return nil, err
	}
	return api.UnstarProject200JSONResponse(*stars), nil
}

// setStar is the half of starring and unstarring that does not depend on which
// of the two was asked for.
func (h *Handler) setStar(ctx context.Context, projectID uuid.UUID, starred bool) (*api.ProjectStar, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	stars, err := h.projects.SetStar(ctx, principal.UserID, projectID, starred)
	if err != nil {
		return nil, err
	}
	return &api.ProjectStar{Starred: stars.Starred, StarCount: stars.Count}, nil
}

// parseOwner resolves the `owner` filter, which is either the literal `me` or
// a user id.
func parseOwner(owner string, viewerID uuid.UUID) (*uuid.UUID, error) {
	if owner == "me" {
		return &viewerID, nil
	}
	parsed, err := uuid.Parse(owner)
	if err != nil {
		return nil, errors.New("owner must be `me` or a user id")
	}
	return &parsed, nil
}

// isProjectInputError reports whether err is the caller's fault rather than
// the service's.
func isProjectInputError(err error) bool {
	return errors.Is(err, projects.ErrInvalidName) ||
		errors.Is(err, projects.ErrInvalidVisibility) ||
		errors.Is(err, projects.ErrInvalidSort) ||
		errors.Is(err, projects.ErrInvalidTags) ||
		errors.Is(err, projects.ErrUnknownFramework) ||
		errors.Is(err, projects.ErrInvalidCursor)
}

// projectErrorForList maps a listing failure, which can only ever be bad
// input, onto its response.
func projectErrorForList(err error) (api.ListProjectsResponseObject, bool) {
	if isProjectInputError(err) {
		return api.ListProjects400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, true
	}
	return nil, false
}

func badRequest(message string) api.BadRequestJSONResponse {
	return api.BadRequestJSONResponse{Code: api.CodeBadRequest, Message: message}
}

func notFound() api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{
		Code:    api.CodeNotFound,
		Message: "no such project, or it is not visible to you",
	}
}

func notOwner() api.ForbiddenJSONResponse {
	return api.ForbiddenJSONResponse{
		Code:    api.CodeForbidden,
		Message: "only the owner can change this project",
	}
}

// apiProject renders a project without its composition tree, for list
// responses.
func apiProject(project *projects.View) api.Project {
	return api.Project{
		Id: project.ID,
		Owner: api.ProjectOwner{
			Id:          project.Owner.ID,
			Username:    project.Owner.Username,
			DisplayName: project.Owner.DisplayName,
		},
		Name:        project.Name,
		Description: project.Description,
		Job:         project.Job,
		Visibility:  api.Visibility(project.Visibility),
		Framework: api.FrameworkRef{
			Id:      project.Framework.ID,
			Version: project.Framework.Version,
		},
		Tags:             project.Tags,
		ForkedFrom:       apiSource(project.Source),
		Version:          project.Version,
		StarCount:        project.StarCount,
		ViewerHasStarred: project.ViewerHasStarred,
		CreatedAt:        project.CreatedAt,
		UpdatedAt:        project.UpdatedAt,
	}
}

// apiSource renders where a fork came from, which is nothing at all when the
// project is not a fork or its source has since been deleted.
func apiSource(source *projects.Source) *api.ProjectSource {
	if source == nil {
		return nil
	}
	return &api.ProjectSource{
		Id:      source.ID,
		Name:    source.Name,
		Version: source.Version,
		Owner: api.ProjectOwner{
			Id:          source.Owner.ID,
			Username:    source.Owner.Username,
			DisplayName: source.Owner.DisplayName,
		},
	}
}

// apiProjectWithTree renders a project including its composition tree.
func apiProjectWithTree(project *projects.View) api.Project {
	out := apiProject(project)
	tree := api.CompositionTree(project.Tree)
	if tree == nil {
		tree = api.CompositionTree{}
	}
	out.Tree = &tree
	return out
}

// storeFrameworkRef converts the wire form of a framework reference.
func storeFrameworkRef(ref api.FrameworkRef) store.FrameworkRef {
	return store.FrameworkRef{ID: ref.Id, Version: ref.Version}
}
