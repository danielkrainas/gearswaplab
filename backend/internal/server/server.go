// Package server assembles the HTTP stack: chi middleware, OpenAPI request
// validation, and the generated routing table.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	nethttpmiddleware "github.com/oapi-codegen/nethttp-middleware"

	apispec "github.com/danielkrainas/gearswaplab/backend/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/auth"
	"github.com/danielkrainas/gearswaplab/backend/internal/config"
)

// basePath is the mount point of the versioned API. It must match the `url` of
// the server entry in openapi.yaml, because the request validator matches the
// incoming path against it.
const basePath = "/v1"

// Options are the dependencies of the HTTP stack.
type Options struct {
	Config   config.Config
	Logger   *slog.Logger
	Handler  api.StrictServerInterface
	Verifier auth.Verifier
}

// New builds the root http.Handler.
func New(opts Options) (http.Handler, error) {
	if opts.Logger == nil {
		return nil, errors.New("server: logger is required")
	}
	if opts.Handler == nil {
		return nil, errors.New("server: handler is required")
	}

	swagger, err := api.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("server: load openapi spec: %w", err)
	}

	r := chi.NewRouter()
	r.Use(
		middleware.RequestID,
		auth.RequestInfoMiddleware,
		requestLogger(opts.Logger),
		recoverer(opts.Logger),
		middleware.Timeout(opts.Config.RequestTimeout),
		cors.Handler(cors.Options{
			AllowedOrigins:   opts.Config.CORSAllowedOrigins,
			AllowedMethods:   []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete, http.MethodOptions},
			AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-Id"},
			ExposedHeaders:   []string{"X-Request-Id"},
			AllowCredentials: false,
			MaxAge:           300,
		}),
	)

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		api.WriteErrorf(w, http.StatusNotFound, api.CodeNotFound, "no route for %s %s", r.Method, r.URL.Path)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		api.WriteErrorf(w, http.StatusMethodNotAllowed, api.CodeBadRequest, "%s is not allowed on %s", r.Method, r.URL.Path)
	})

	// The contract the service was built against, served for client generation.
	r.Get("/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(apispec.YAML)
	})

	validator := nethttpmiddleware.OapiRequestValidatorWithOptions(swagger, &nethttpmiddleware.Options{
		Options: openapi3filter.Options{
			AuthenticationFunc: auth.Authenticator{Verifier: opts.Verifier}.Authenticate,
		},
		// The spec's only server entry is the relative path `/v1`, which the
		// validator uses to match the route prefix, not to check the Host.
		SilenceServersWarning: true,
		ErrorHandlerWithOpts:  validationErrorHandler(opts.Logger),
	})

	strict := api.NewStrictHandlerWithOptions(opts.Handler, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			api.WriteErrorf(w, http.StatusBadRequest, api.CodeBadRequest, "%s", err.Error())
		},
		ResponseErrorHandlerFunc: responseErrorHandler(opts.Logger),
	})

	api.HandlerWithOptions(strict, api.ChiServerOptions{
		BaseURL:     basePath,
		BaseRouter:  r,
		Middlewares: []api.MiddlewareFunc{validator},
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			api.WriteErrorf(w, http.StatusBadRequest, api.CodeBadRequest, "%s", err.Error())
		},
	})

	return r, nil
}

// responseErrorHandler turns an error returned by a handler into a JSON body.
// Errors that are not *api.StatusError are logged and reported as an opaque
// 500 so internal detail stays out of responses.
func responseErrorHandler(logger *slog.Logger) func(http.ResponseWriter, *http.Request, error) {
	return func(w http.ResponseWriter, r *http.Request, err error) {
		var statusErr *api.StatusError
		if !errors.As(err, &statusErr) || statusErr.Status >= http.StatusInternalServerError {
			logger.ErrorContext(r.Context(), "request failed",
				"method", r.Method, "path", r.URL.Path, "error", err)
		}
		api.WriteError(w, err)
	}
}

// validationErrorHandler reports spec violations. The validator suggests a
// status code; we keep it, but map authentication failures to 401 and give
// each class a stable error code.
func validationErrorHandler(logger *slog.Logger) nethttpmiddleware.ErrorHandlerWithOpts {
	return func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, opts nethttpmiddleware.ErrorHandlerOpts) {
		status, code := opts.StatusCode, api.CodeBadRequest

		var secErr *openapi3filter.SecurityRequirementsError
		switch {
		case errors.As(err, &secErr):
			status, code = http.StatusUnauthorized, api.CodeUnauthorized
		case status == http.StatusNotFound:
			code = api.CodeNotFound
		case status >= http.StatusInternalServerError:
			code = api.CodeInternal
			logger.ErrorContext(r.Context(), "request validation failed",
				"method", r.Method, "path", r.URL.Path, "error", err)
		}

		api.WriteErrorf(w, status, code, "%s", err.Error())
	}
}

// requestLogger logs one line per request at completion.
func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()

			defer func() {
				logger.InfoContext(r.Context(), "request",
					"method", r.Method,
					"path", r.URL.Path,
					"status", ww.Status(),
					"bytes", ww.BytesWritten(),
					"duration_ms", time.Since(start).Milliseconds(),
					"request_id", middleware.GetReqID(r.Context()),
				)
			}()

			next.ServeHTTP(ww, r)
		})
	}
}

// recoverer converts a panic into a logged 500 JSON response.
func recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				logger.ErrorContext(r.Context(), "panic recovered",
					"method", r.Method, "path", r.URL.Path, "panic", rec,
					"stack", string(debug.Stack()))
				api.WriteErrorf(w, http.StatusInternalServerError, api.CodeInternal, "an unexpected error occurred")
			}()

			next.ServeHTTP(w, r)
		})
	}
}
