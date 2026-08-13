// Package handlers implements the generated api.StrictServerInterface.
//
// Every operation in api/openapi.yaml has a method here. Operations that are
// specified but not built yet live in stubs.go and return
// api.ErrNotImplemented, so the contract and the code stay in step: adding an
// operation to the spec breaks the build until it is answered here.
package handlers

import (
	"context"
	"log/slog"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/auth"
	"github.com/danielkrainas/gearswaplab/backend/internal/config"
	"github.com/danielkrainas/gearswaplab/backend/internal/frameworks"
	"github.com/danielkrainas/gearswaplab/backend/internal/gearsets"
	"github.com/danielkrainas/gearswaplab/backend/internal/projects"
)

// Check is a readiness probe for one dependency.
type Check struct {
	Name  string
	Probe func(ctx context.Context) error
}

// Handler answers API requests. Dependencies (project store, LLM client) are
// added as fields as they land.
type Handler struct {
	cfg      config.Config
	logger   *slog.Logger
	auth     *auth.Service
	projects *projects.Service
	gearsets *gearsets.Service
	catalog  *frameworks.Catalog
	checks   []Check
}

// Options are the Handler's dependencies.
type Options struct {
	Config config.Config
	Logger *slog.Logger
	// Auth backs the authentication endpoints.
	Auth *auth.Service
	// Projects backs the project endpoints.
	Projects *projects.Service
	// Gearsets backs the named gearset endpoints, in both scopes.
	Gearsets *gearsets.Service
	// Checks are run by the readiness probe.
	Checks []Check
}

// New builds a Handler.
func New(opts Options) *Handler {
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Handler{
		cfg:      opts.Config,
		logger:   opts.Logger,
		auth:     opts.Auth,
		projects: opts.Projects,
		gearsets: opts.Gearsets,
		catalog:  frameworks.Default(),
		checks:   opts.Checks,
	}
}

var _ api.StrictServerInterface = (*Handler)(nil)

// GetHealth reports that the process is up. It deliberately touches nothing
// else, so a struggling dependency does not get the container killed.
func (h *Handler) GetHealth(_ context.Context, _ api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{
		Status:  api.Ok,
		Version: &h.cfg.Version,
	}, nil
}

// GetReadiness reports whether the service can serve traffic, probing each
// registered dependency.
func (h *Handler) GetReadiness(ctx context.Context, _ api.GetReadinessRequestObject) (api.GetReadinessResponseObject, error) {
	results := make(map[string]string, len(h.checks))
	status := api.Ok

	for _, check := range h.checks {
		if err := check.Probe(ctx); err != nil {
			h.logger.WarnContext(ctx, "readiness check failed", "check", check.Name, "error", err)
			results[check.Name] = "unavailable: " + err.Error()
			status = api.Unavailable
			continue
		}
		results[check.Name] = "ok"
	}

	body := api.HealthStatus{
		Status:  status,
		Version: &h.cfg.Version,
		Checks:  &results,
	}
	if status != api.Ok {
		return api.GetReadiness503JSONResponse(body), nil
	}
	return api.GetReadiness200JSONResponse(body), nil
}

// ListFrameworks returns the catalog of supported code generation targets.
func (h *Handler) ListFrameworks(_ context.Context, _ api.ListFrameworksRequestObject) (api.ListFrameworksResponseObject, error) {
	return api.ListFrameworks200JSONResponse(h.catalog.All()), nil
}
