package handlers

import (
	"context"
	"errors"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/auth"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// Register creates a password account and signs it in.
func (h *Handler) Register(ctx context.Context, request api.RegisterRequestObject) (api.RegisterResponseObject, error) {
	in := auth.RegisterInput{
		Email:     string(request.Body.Email),
		Password:  request.Body.Password,
		Username:  request.Body.Username,
		UserAgent: auth.UserAgentFrom(ctx),
	}
	if request.Body.DisplayName != nil {
		in.DisplayName = *request.Body.DisplayName
	}

	_, tokens, err := h.auth.Register(ctx, in)
	switch {
	case errors.Is(err, auth.ErrEmailTaken):
		// Registration is unauthenticated, so this does disclose that an
		// address is taken. The alternative — pretending to succeed — makes
		// the form unusable, and the same fact is observable from any
		// sign-up flow.
		return api.Register409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse{
			Code:    api.CodeConflict,
			Message: "that email is already registered",
		}}, nil
	case errors.Is(err, auth.ErrUsernameTaken):
		return api.Register409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse{
			Code:    api.CodeConflict,
			Message: "that username is taken",
		}}, nil
	case errors.Is(err, auth.ErrInvalidEmail), errors.Is(err, auth.ErrWeakPassword),
		errors.Is(err, auth.ErrInvalidUsername):
		return api.Register400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{
			Code:    api.CodeBadRequest,
			Message: err.Error(),
		}}, nil
	case err != nil:
		return nil, err
	}

	return api.Register201JSONResponse(authTokens(tokens)), nil
}

// Login exchanges an email and password for tokens.
func (h *Handler) Login(ctx context.Context, request api.LoginRequestObject) (api.LoginResponseObject, error) {
	_, tokens, err := h.auth.Login(ctx, string(request.Body.Email), request.Body.Password,
		auth.UserAgentFrom(ctx))
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		return api.Login401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse{
			Code:    api.CodeUnauthorized,
			Message: "invalid email or password",
		}}, nil
	case err != nil:
		return nil, err
	}

	return api.Login200JSONResponse(authTokens(tokens)), nil
}

// Logout revokes a session. It answers 204 whether or not the token was live.
func (h *Handler) Logout(ctx context.Context, request api.LogoutRequestObject) (api.LogoutResponseObject, error) {
	allSessions := request.Body.AllSessions != nil && *request.Body.AllSessions

	if err := h.auth.Logout(ctx, request.Body.RefreshToken, allSessions); err != nil {
		return nil, err
	}
	return api.Logout204Response{}, nil
}

// RefreshToken rotates a refresh token.
func (h *Handler) RefreshToken(ctx context.Context, request api.RefreshTokenRequestObject) (api.RefreshTokenResponseObject, error) {
	_, tokens, err := h.auth.Refresh(ctx, request.Body.RefreshToken, auth.UserAgentFrom(ctx))
	switch {
	case errors.Is(err, auth.ErrInvalidToken):
		return api.RefreshToken401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse{
			Code:    api.CodeUnauthorized,
			Message: "the refresh token is expired, revoked, or unknown",
		}}, nil
	case err != nil:
		return nil, err
	}

	return api.RefreshToken200JSONResponse(authTokens(tokens)), nil
}

// StartDiscordOAuth returns the URL to send the browser to.
func (h *Handler) StartDiscordOAuth(_ context.Context, request api.StartDiscordOAuthRequestObject) (api.StartDiscordOAuthResponseObject, error) {
	var redirectURI string
	if request.Params.RedirectUri != nil {
		redirectURI = *request.Params.RedirectUri
	}

	authorizeURL, state, err := h.auth.StartDiscordSignIn(redirectURI)
	switch {
	case errors.Is(err, auth.ErrProviderUnavailable):
		return api.StartDiscordOAuth503JSONResponse{
			ProviderUnavailableJSONResponse: providerUnavailable(),
		}, nil
	case errors.Is(err, auth.ErrRedirectNotAllowed):
		return api.StartDiscordOAuth400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{
			Code:    api.CodeBadRequest,
			Message: "that redirect_uri is not an allowed origin",
		}}, nil
	case err != nil:
		return nil, err
	}

	return api.StartDiscordOAuth200JSONResponse{AuthorizeUrl: authorizeURL, State: state}, nil
}

// CompleteDiscordOAuth finishes the Discord flow and signs the user in.
func (h *Handler) CompleteDiscordOAuth(ctx context.Context, request api.CompleteDiscordOAuthRequestObject) (api.CompleteDiscordOAuthResponseObject, error) {
	_, tokens, err := h.auth.CompleteDiscordSignIn(ctx, request.Params.Code, request.Params.State,
		auth.UserAgentFrom(ctx))
	switch {
	case errors.Is(err, auth.ErrProviderUnavailable):
		return api.CompleteDiscordOAuth503JSONResponse{
			ProviderUnavailableJSONResponse: providerUnavailable(),
		}, nil
	case errors.Is(err, auth.ErrInvalidState), errors.Is(err, auth.ErrRedirectNotAllowed):
		return api.CompleteDiscordOAuth400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{
			Code:    api.CodeBadRequest,
			Message: "the sign-in attempt is invalid or has expired; start again",
		}}, nil
	case errors.Is(err, auth.ErrProviderRejected):
		return api.CompleteDiscordOAuth401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse{
			Code:    api.CodeUnauthorized,
			Message: "discord rejected the sign-in",
		}}, nil
	case errors.Is(err, auth.ErrIdentityClaimed), errors.Is(err, auth.ErrEmailTaken):
		return api.CompleteDiscordOAuth401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse{
			Code:    api.CodeUnauthorized,
			Message: "that discord account is linked to a different Gearswap Lab account",
		}}, nil
	case err != nil:
		return nil, err
	}

	return api.CompleteDiscordOAuth200JSONResponse(authTokens(tokens)), nil
}

// GetCurrentUser returns the authenticated account.
func (h *Handler) GetCurrentUser(ctx context.Context, _ api.GetCurrentUserRequestObject) (api.GetCurrentUserResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	user, identities, err := h.auth.User(ctx, principal.UserID)
	if errors.Is(err, store.ErrNotFound) {
		// A valid token for an account that no longer exists.
		return api.GetCurrentUser401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse{
			Code:    api.CodeUnauthorized,
			Message: "this account no longer exists",
		}}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.GetCurrentUser200JSONResponse(apiUser(user, identities)), nil
}

// UpdateCurrentUser sets the authenticated account's username.
func (h *Handler) UpdateCurrentUser(ctx context.Context, request api.UpdateCurrentUserRequestObject) (api.UpdateCurrentUserResponseObject, error) {
	principal, err := auth.Require(ctx)
	if err != nil {
		return nil, err
	}

	user, err := h.auth.SetUsername(ctx, principal.UserID, request.Body.Username)
	switch {
	case errors.Is(err, auth.ErrUsernameTaken):
		return api.UpdateCurrentUser409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse{
			Code:    api.CodeConflict,
			Message: "that username is taken",
		}}, nil
	case errors.Is(err, auth.ErrInvalidUsername):
		return api.UpdateCurrentUser400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{
			Code:    api.CodeBadRequest,
			Message: err.Error(),
		}}, nil
	case errors.Is(err, store.ErrNotFound):
		return api.UpdateCurrentUser401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse{
			Code:    api.CodeUnauthorized,
			Message: "this account no longer exists",
		}}, nil
	case err != nil:
		return nil, err
	}

	// The identities are read again rather than assumed: the response is the
	// whole account, and it is the same shape GET /me answers with.
	_, identities, err := h.auth.User(ctx, principal.UserID)
	if err != nil {
		return nil, err
	}
	return api.UpdateCurrentUser200JSONResponse(apiUser(user, identities)), nil
}

// providerUnavailable is the body returned when Discord is not configured on
// this deployment.
func providerUnavailable() api.ProviderUnavailableJSONResponse {
	return api.ProviderUnavailableJSONResponse{
		Code:    api.CodeProviderUnavailable,
		Message: "discord sign-in is not configured on this deployment",
	}
}

// authTokens renders a token pair as the wire representation.
func authTokens(pair *auth.TokenPair) api.AuthTokens {
	refresh := pair.RefreshToken
	return api.AuthTokens{
		AccessToken:  pair.AccessToken,
		RefreshToken: &refresh,
		TokenType:    api.Bearer,
		ExpiresIn:    pair.ExpiresIn,
	}
}

// apiUser renders an account as the wire representation. The password hash is
// reduced to a boolean and never leaves the service.
func apiUser(user *store.User, identities []store.Identity) api.User {
	out := api.User{
		Id:          user.ID,
		Username:    user.Username,
		DisplayName: user.DisplayName,
		HasPassword: user.HasPassword(),
		AvatarUrl:   user.AvatarURL,
		CreatedAt:   user.CreatedAt,
		Roles:       make([]api.Role, 0, len(user.Roles)),
		Identities:  make([]api.AuthIdentity, 0, len(identities)),
	}
	if user.Email != nil {
		email := openapi_types.Email(*user.Email)
		out.Email = &email
	}
	for _, role := range user.Roles {
		out.Roles = append(out.Roles, api.Role(role))
	}
	for _, identity := range identities {
		out.Identities = append(out.Identities, api.AuthIdentity{
			Provider:       api.AuthProvider(identity.Provider),
			ProviderUserId: identity.ProviderUserID,
			ConnectedAt:    identity.CreatedAt,
		})
	}
	return out
}
