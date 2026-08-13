package handlers

import (
	"context"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
)

// Operations below are part of the published contract but have no
// implementation yet; they answer 501 with code `not_implemented`. Replace
// each stub as its slice of the backend lands (see DESIGN.md §11) rather than
// deleting it from the spec.

// ------------------------------------------------------------ projects ----

func (h *Handler) ListProjects(context.Context, api.ListProjectsRequestObject) (api.ListProjectsResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) CreateProject(context.Context, api.CreateProjectRequestObject) (api.CreateProjectResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) GetProject(context.Context, api.GetProjectRequestObject) (api.GetProjectResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) UpdateProject(context.Context, api.UpdateProjectRequestObject) (api.UpdateProjectResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) DeleteProject(context.Context, api.DeleteProjectRequestObject) (api.DeleteProjectResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) ForkProject(context.Context, api.ForkProjectRequestObject) (api.ForkProjectResponseObject, error) {
	return nil, api.ErrNotImplemented
}

// --------------------------------------------------------------- modes ----

func (h *Handler) ListProjectModes(context.Context, api.ListProjectModesRequestObject) (api.ListProjectModesResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) ReplaceProjectModes(context.Context, api.ReplaceProjectModesRequestObject) (api.ReplaceProjectModesResponseObject, error) {
	return nil, api.ErrNotImplemented
}

// ------------------------------------------------------------ gearsets ----

func (h *Handler) ListProjectGearsets(context.Context, api.ListProjectGearsetsRequestObject) (api.ListProjectGearsetsResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) CreateProjectGearset(context.Context, api.CreateProjectGearsetRequestObject) (api.CreateProjectGearsetResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) ListLibraryGearsets(context.Context, api.ListLibraryGearsetsRequestObject) (api.ListLibraryGearsetsResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) CreateLibraryGearset(context.Context, api.CreateLibraryGearsetRequestObject) (api.CreateLibraryGearsetResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) GetGearset(context.Context, api.GetGearsetRequestObject) (api.GetGearsetResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) UpdateGearset(context.Context, api.UpdateGearsetRequestObject) (api.UpdateGearsetResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) DeleteGearset(context.Context, api.DeleteGearsetRequestObject) (api.DeleteGearsetResponseObject, error) {
	return nil, api.ErrNotImplemented
}

// ------------------------------------------------------------- recipes ----

func (h *Handler) ListRecipes(context.Context, api.ListRecipesRequestObject) (api.ListRecipesResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) CreateRecipe(context.Context, api.CreateRecipeRequestObject) (api.CreateRecipeResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) GetRecipe(context.Context, api.GetRecipeRequestObject) (api.GetRecipeResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) UpdateRecipe(context.Context, api.UpdateRecipeRequestObject) (api.UpdateRecipeResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) DeleteRecipe(context.Context, api.DeleteRecipeRequestObject) (api.DeleteRecipeResponseObject, error) {
	return nil, api.ErrNotImplemented
}

// --------------------------------------------------------------- tools ----

func (h *Handler) LintProject(context.Context, api.LintProjectRequestObject) (api.LintProjectResponseObject, error) {
	return nil, api.ErrNotImplemented
}

func (h *Handler) ImportLua(context.Context, api.ImportLuaRequestObject) (api.ImportLuaResponseObject, error) {
	return nil, api.ErrNotImplemented
}
