package handlers

import (
	"context"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
)

// Operations below are part of the published contract but have no
// implementation yet; they answer 501 with code `not_implemented`. Replace
// each stub as its slice of the backend lands (see DESIGN.md §11) rather than
// deleting it from the spec.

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
