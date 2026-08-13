package handlers

import (
	"context"
	"errors"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/auth"
	"github.com/danielkrainas/gearswaplab/backend/internal/gearsets"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// ListProjectGearsets returns a project's job-scoped gearsets.
func (h *Handler) ListProjectGearsets(ctx context.Context, request api.ListProjectGearsetsRequestObject) (api.ListProjectGearsetsResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	found, err := h.gearsets.ForProject(ctx, principal.UserID, request.ProjectId)
	switch {
	case errors.Is(err, gearsets.ErrNotFound):
		return api.ListProjectGearsets404JSONResponse{NotFoundJSONResponse: gearsetNotFound()}, nil
	case err != nil:
		return nil, err
	}
	return api.ListProjectGearsets200JSONResponse(apiGearsets(found)), nil
}

// CreateProjectGearset adds a job-scoped gearset to a project the caller owns.
func (h *Handler) CreateProjectGearset(ctx context.Context, request api.CreateProjectGearsetRequestObject) (api.CreateProjectGearsetResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	gearset, err := h.gearsets.CreateForProject(ctx, principal.UserID, request.ProjectId, gearsetInput(*request.Body))
	switch {
	case errors.Is(err, gearsets.ErrNotFound):
		return api.CreateProjectGearset404JSONResponse{NotFoundJSONResponse: gearsetNotFound()}, nil
	case errors.Is(err, gearsets.ErrForbidden):
		return api.CreateProjectGearset403JSONResponse{ForbiddenJSONResponse: notOwner()}, nil
	case errors.Is(err, gearsets.ErrNameTaken):
		return api.CreateProjectGearset409JSONResponse{ConflictJSONResponse: nameTaken(err)}, nil
	case errors.Is(err, gearsets.ErrInvalid):
		return api.CreateProjectGearset400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return api.CreateProjectGearset201JSONResponse(apiGearset(gearset)), nil
}

// ListLibraryGearsets returns a page of the caller's account-wide library.
func (h *Handler) ListLibraryGearsets(ctx context.Context, request api.ListLibraryGearsetsRequestObject) (api.ListLibraryGearsetsResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	in := gearsets.ListInput{Tag: request.Params.Tag}
	if request.Params.Limit != nil {
		in.Limit = *request.Params.Limit
	}
	if request.Params.Cursor != nil {
		in.Cursor = *request.Params.Cursor
	}

	page, err := h.gearsets.Library(ctx, principal.UserID, in)
	if err != nil {
		if errors.Is(err, gearsets.ErrInvalidCursor) {
			return api.ListLibraryGearsets400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
		}
		return nil, err
	}

	body := api.NamedGearsetPage{Items: apiGearsets(page.Items)}
	if page.NextCursor != "" {
		body.NextCursor = &page.NextCursor
	}
	return api.ListLibraryGearsets200JSONResponse(body), nil
}

// CreateLibraryGearset adds a gearset to the caller's library.
func (h *Handler) CreateLibraryGearset(ctx context.Context, request api.CreateLibraryGearsetRequestObject) (api.CreateLibraryGearsetResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	gearset, err := h.gearsets.CreateInLibrary(ctx, principal.UserID, gearsetInput(*request.Body))
	switch {
	case errors.Is(err, gearsets.ErrNameTaken):
		return api.CreateLibraryGearset409JSONResponse{ConflictJSONResponse: nameTaken(err)}, nil
	case errors.Is(err, gearsets.ErrInvalid):
		return api.CreateLibraryGearset400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return api.CreateLibraryGearset201JSONResponse(apiGearset(gearset)), nil
}

// GetGearset returns one gearset the caller may read.
func (h *Handler) GetGearset(ctx context.Context, request api.GetGearsetRequestObject) (api.GetGearsetResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	gearset, err := h.gearsets.Get(ctx, principal.UserID, request.GearsetId)
	switch {
	case errors.Is(err, gearsets.ErrNotFound):
		return api.GetGearset404JSONResponse{NotFoundJSONResponse: gearsetNotFound()}, nil
	case err != nil:
		return nil, err
	}
	return api.GetGearset200JSONResponse(apiGearset(gearset)), nil
}

// UpdateGearset rewrites a gearset the caller owns.
func (h *Handler) UpdateGearset(ctx context.Context, request api.UpdateGearsetRequestObject) (api.UpdateGearsetResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	gearset, err := h.gearsets.Update(ctx, principal.UserID, request.GearsetId, gearsetInput(*request.Body))
	switch {
	case errors.Is(err, gearsets.ErrNotFound):
		return api.UpdateGearset404JSONResponse{NotFoundJSONResponse: gearsetNotFound()}, nil
	case errors.Is(err, gearsets.ErrForbidden):
		return api.UpdateGearset403JSONResponse{ForbiddenJSONResponse: notGearsetOwner()}, nil
	case errors.Is(err, gearsets.ErrNameTaken):
		return api.UpdateGearset409JSONResponse{ConflictJSONResponse: nameTaken(err)}, nil
	case errors.Is(err, gearsets.ErrInvalid):
		return api.UpdateGearset400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return api.UpdateGearset200JSONResponse(apiGearset(gearset)), nil
}

// DeleteGearset removes a gearset the caller owns.
func (h *Handler) DeleteGearset(ctx context.Context, request api.DeleteGearsetRequestObject) (api.DeleteGearsetResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	err = h.gearsets.Delete(ctx, principal.UserID, request.GearsetId)
	switch {
	case errors.Is(err, gearsets.ErrNotFound):
		return api.DeleteGearset404JSONResponse{NotFoundJSONResponse: gearsetNotFound()}, nil
	case errors.Is(err, gearsets.ErrForbidden):
		return api.DeleteGearset403JSONResponse{ForbiddenJSONResponse: notGearsetOwner()}, nil
	case err != nil:
		return nil, err
	}
	return api.DeleteGearset204Response{}, nil
}

func gearsetNotFound() api.NotFoundJSONResponse {
	return api.NotFoundJSONResponse{
		Code:    api.CodeNotFound,
		Message: "no such gearset, or it is not visible to you",
	}
}

func notGearsetOwner() api.ForbiddenJSONResponse {
	return api.ForbiddenJSONResponse{
		Code:    api.CodeForbidden,
		Message: "only the owner can change this gearset",
	}
}

func nameTaken(err error) api.ConflictJSONResponse {
	return api.ConflictJSONResponse{Code: api.CodeConflict, Message: err.Error()}
}

func gearsetInput(body api.NamedGearsetInput) gearsets.Input {
	in := gearsets.Input{
		Name:        body.Name,
		Description: body.Description,
		Slots:       storeSlots(body.Slots),
	}
	if body.Tags != nil {
		in.Tags = *body.Tags
	}
	return in
}

func apiGearsets(found []store.Gearset) []api.NamedGearset {
	out := make([]api.NamedGearset, 0, len(found))
	for i := range found {
		out = append(out, apiGearset(&found[i]))
	}
	return out
}

func apiGearset(gearset *store.Gearset) api.NamedGearset {
	body := api.NamedGearset{
		Id:          gearset.ID,
		OwnerId:     gearset.OwnerID,
		ProjectId:   gearset.ProjectID,
		Scope:       api.NamedGearsetScope(gearset.Scope()),
		Name:        gearset.Name,
		Description: gearset.Description,
		Slots:       apiSlots(gearset.Slots),
		CreatedAt:   gearset.CreatedAt,
		UpdatedAt:   gearset.UpdatedAt,
	}
	if len(gearset.Tags) > 0 {
		tags := gearset.Tags
		body.Tags = &tags
	}
	return body
}

// storeSlots renders the wire form of a gear set as the JSON document the
// store keeps. Slots are stored as a document rather than columns, so this is
// the one place the two representations meet.
func storeSlots(slots api.SlotMap) map[string]any {
	out := make(map[string]any, len(slots))
	for slot, item := range slots {
		entry := map[string]any{"name": item.Name}
		if item.Augments != nil {
			augments := make([]any, 0, len(*item.Augments))
			for _, augment := range *item.Augments {
				augments = append(augments, augment)
			}
			entry["augments"] = augments
		}
		if item.Bag != nil {
			entry["bag"] = *item.Bag
		}
		if item.Priority != nil {
			entry["priority"] = *item.Priority
		}
		out[slot] = entry
	}
	return out
}

func apiSlots(slots map[string]any) api.SlotMap {
	out := api.SlotMap{}
	for slot, raw := range slots {
		item, ok := raw.(map[string]any)
		if !ok {
			continue
		}

		gear := api.GearItem{}
		gear.Name, _ = item["name"].(string)

		if augments, ok := item["augments"].([]any); ok {
			list := make([]string, 0, len(augments))
			for _, augment := range augments {
				if text, ok := augment.(string); ok {
					list = append(list, text)
				}
			}
			gear.Augments = &list
		}
		if bag, ok := item["bag"].(string); ok {
			gear.Bag = &bag
		}
		// JSON numbers come back as float64 whichever way they went in.
		if priority, ok := item["priority"].(float64); ok {
			value := int(priority)
			gear.Priority = &value
		}

		out[slot] = gear
	}
	return out
}
