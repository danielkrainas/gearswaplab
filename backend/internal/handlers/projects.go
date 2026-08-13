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
func apiProject(project *store.Project) api.Project {
	return api.Project{
		Id:          project.ID,
		OwnerId:     project.OwnerID,
		Name:        project.Name,
		Description: project.Description,
		Job:         project.Job,
		Visibility:  api.Visibility(project.Visibility),
		Framework: api.FrameworkRef{
			Id:      project.Framework.ID,
			Version: project.Framework.Version,
		},
		ForkedFromId: project.ForkedFromID,
		CreatedAt:    project.CreatedAt,
		UpdatedAt:    project.UpdatedAt,
	}
}

// apiProjectWithTree renders a project including its composition tree.
func apiProjectWithTree(project *store.Project) api.Project {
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
