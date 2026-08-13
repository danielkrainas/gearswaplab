// Package auth carries the authenticated caller through a request and plugs
// token verification into the OpenAPI request validator.
package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
)

// Principal is the authenticated caller.
type Principal struct {
	UserID uuid.UUID
	Roles  []api.Role
}

// HasRole reports whether the principal holds the given role. Admins hold
// every role implicitly.
func (p *Principal) HasRole(role api.Role) bool {
	if p == nil {
		return false
	}
	return slices.Contains(p.Roles, role) || slices.Contains(p.Roles, api.RoleAdmin)
}

type contextKey struct{}

// WithPrincipal returns a context carrying p.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, contextKey{}, p)
}

// PrincipalFrom returns the principal stored on ctx, if any.
func PrincipalFrom(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(contextKey{}).(*Principal)
	return p, ok && p != nil
}

// Require returns the principal on ctx, or a 401 error. Handlers for secured
// operations use this instead of asserting the context value themselves.
func Require(ctx context.Context) (*Principal, error) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return nil, api.NewUnauthorized("authentication required")
	}
	return p, nil
}

// RequireRole returns the principal on ctx if it holds role, or a 401/403
// error. Role-gated features (linter, smart import) call this.
func RequireRole(ctx context.Context, role api.Role) (*Principal, error) {
	p, err := Require(ctx)
	if err != nil {
		return nil, err
	}
	if !p.HasRole(role) {
		return nil, api.NewForbidden("this feature requires the " + string(role) + " role")
	}
	return p, nil
}

// Verifier turns a bearer token into a principal.
type Verifier interface {
	Verify(ctx context.Context, token string) (*Principal, error)
}

// ErrTokenVerificationUnavailable is reported by NoVerifier.
var ErrTokenVerificationUnavailable = errors.New("token verification is not implemented")

// NoVerifier rejects every token. It is the default until real token issuance
// and verification land, so secured endpoints fail closed rather than
// accepting any string that looks like a token.
type NoVerifier struct{}

// Verify implements Verifier.
func (NoVerifier) Verify(context.Context, string) (*Principal, error) {
	return nil, ErrTokenVerificationUnavailable
}

// Authenticator adapts a Verifier to the OpenAPI request validator, which
// calls it for every operation carrying a security requirement.
type Authenticator struct {
	Verifier Verifier
}

// Authenticate satisfies openapi3filter.AuthenticationFunc.
func (a Authenticator) Authenticate(ctx context.Context, input *openapi3filter.AuthenticationInput) error {
	scheme := input.SecurityScheme
	if scheme == nil || scheme.Type != "http" || !strings.EqualFold(scheme.Scheme, "bearer") {
		return errors.New("unsupported security scheme: " + input.SecuritySchemeName)
	}

	req := input.RequestValidationInput.Request
	token, ok := bearerToken(req)
	if !ok {
		return errors.New("missing bearer token")
	}

	verifier := a.Verifier
	if verifier == nil {
		verifier = NoVerifier{}
	}
	principal, err := verifier.Verify(ctx, token)
	if err != nil {
		return err
	}

	// The validator middleware passes this same *http.Request on to the
	// handler chain, so mutating it in place is how the principal reaches
	// the handlers.
	*req = *req.WithContext(WithPrincipal(req.Context(), principal))
	return nil
}

func bearerToken(r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	if header == "" {
		return "", false
	}
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}
