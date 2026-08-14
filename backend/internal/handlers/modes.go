package handlers

import (
	"context"
	"errors"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/auth"
	"github.com/danielkrainas/gearswaplab/backend/internal/projects"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// ListProjectModes returns a project's modes.
func (h *Handler) ListProjectModes(ctx context.Context, request api.ListProjectModesRequestObject) (api.ListProjectModesResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	modes, err := h.projects.Modes(ctx, principal.UserID, request.ProjectId)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.ListProjectModes404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case err != nil:
		return nil, err
	}
	return api.ListProjectModes200JSONResponse(apiModes(modes)), nil
}

// ReplaceProjectModes writes the whole mode list of a project the caller owns.
func (h *Handler) ReplaceProjectModes(ctx context.Context, request api.ReplaceProjectModesRequestObject) (api.ReplaceProjectModesResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	in := make([]projects.ModeInput, 0, len(*request.Body))
	for _, mode := range *request.Body {
		input := projects.ModeInput{
			Name:         mode.Name,
			Description:  mode.Description,
			Kind:         store.ModeKind(mode.Kind),
			InitialValue: mode.InitialValue,
			Shortcut:     mode.Shortcut,
		}
		// A boolean mode sends no values at all; a cycle sends the ones it
		// steps through.
		if mode.Values != nil {
			input.Values = *mode.Values
		}
		if mode.GearsetMappings != nil {
			input.GearsetMappings = *mode.GearsetMappings
		}
		in = append(in, input)
	}

	modes, err := h.projects.ReplaceModes(ctx, principal.UserID, request.ProjectId, in)
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return api.ReplaceProjectModes404JSONResponse{NotFoundJSONResponse: notFound()}, nil
	case errors.Is(err, projects.ErrForbidden):
		return api.ReplaceProjectModes403JSONResponse{ForbiddenJSONResponse: notOwner()}, nil
	case isModeInputError(err):
		return api.ReplaceProjectModes400JSONResponse{BadRequestJSONResponse: badRequest(err.Error())}, nil
	case err != nil:
		return nil, err
	}
	return api.ReplaceProjectModes200JSONResponse(apiModes(modes)), nil
}

// isModeInputError reports whether err is the caller's fault rather than the
// service's.
func isModeInputError(err error) bool {
	return errors.Is(err, projects.ErrInvalidMode) || errors.Is(err, projects.ErrDuplicateMode)
}

func apiModes(modes []store.Mode) []api.Mode {
	out := make([]api.Mode, 0, len(modes))
	for i := range modes {
		out = append(out, apiMode(&modes[i]))
	}
	return out
}

func apiMode(mode *store.Mode) api.Mode {
	// Values are always sent, empty for a boolean mode, so a client never has
	// to tell "no values" from "the field was left out".
	values := mode.Values
	if values == nil {
		values = []string{}
	}

	mappings := mode.GearsetMappings
	if mappings == nil {
		mappings = map[string]string{}
	}

	return api.Mode{
		Id:              mode.ID,
		Name:            mode.Name,
		Description:     mode.Description,
		Kind:            api.ModeKind(mode.Kind),
		Values:          &values,
		InitialValue:    mode.InitialValue,
		Shortcut:        mode.Shortcut,
		GearsetMappings: &mappings,
	}
}
