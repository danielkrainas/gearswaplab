package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/auth"
	"github.com/danielkrainas/gearswaplab/backend/internal/config"
	"github.com/danielkrainas/gearswaplab/backend/internal/frameworks"
	"github.com/danielkrainas/gearswaplab/backend/internal/gearsets"
	"github.com/danielkrainas/gearswaplab/backend/internal/handlers"
	"github.com/danielkrainas/gearswaplab/backend/internal/projects"
	"github.com/danielkrainas/gearswaplab/backend/internal/server"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
	"github.com/danielkrainas/gearswaplab/backend/internal/store/memory"
)

// testSecret is fixed so tests are deterministic. Production requires
// GSL_JWT_SECRET; see config.loadJWTSecret.
var testSecret = []byte("test-secret-that-is-long-enough-32")

func testConfig() config.Config {
	return config.Config{
		Env:                "development",
		Version:            "test",
		Addr:               ":0",
		RequestTimeout:     5 * time.Second,
		CORSAllowedOrigins: []string{"http://localhost:3000"},
		Auth: config.AuthConfig{
			JWTSecret:       testSecret,
			Issuer:          "gearswaplab-test",
			AccessTokenTTL:  15 * time.Minute,
			RefreshTokenTTL: time.Hour,
		},
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// newTestService builds an auth service over the given store.
func newTestService(t *testing.T, cfg config.Config, st store.Store) *auth.Service {
	t.Helper()

	issuer, err := auth.NewTokenIssuer(auth.TokenIssuerConfig{
		Secret:     cfg.Auth.JWTSecret,
		Issuer:     cfg.Auth.Issuer,
		AccessTTL:  cfg.Auth.AccessTokenTTL,
		RefreshTTL: cfg.Auth.RefreshTokenTTL,
	})
	if err != nil {
		t.Fatalf("token issuer: %v", err)
	}

	service, err := auth.NewService(auth.ServiceConfig{
		Store:  st,
		Issuer: issuer,
		Logger: discardLogger(),
		// Cheap hashing: these tests exercise the flow, not the cost factor.
		Params: auth.PasswordParams{Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32},
	})
	if err != nil {
		t.Fatalf("auth service: %v", err)
	}
	return service
}

func newTestServer(t *testing.T, checks ...handlers.Check) http.Handler {
	t.Helper()

	cfg := testConfig()
	// Both services share one store, the way they share one database.
	dataStore := memory.New()
	service := newTestService(t, cfg, dataStore)

	projectService, err := projects.NewService(dataStore, frameworks.Default())
	if err != nil {
		t.Fatalf("project service: %v", err)
	}

	gearsetService, err := gearsets.NewService(dataStore, projectService)
	if err != nil {
		t.Fatalf("gearset service: %v", err)
	}

	h, err := server.New(server.Options{
		Config: cfg,
		Logger: discardLogger(),
		Handler: handlers.New(handlers.Options{
			Config:   cfg,
			Logger:   discardLogger(),
			Auth:     service,
			Projects: projectService,
			Gearsets: gearsetService,
			Checks:   checks,
		}),
		Verifier: service,
	})
	if err != nil {
		t.Fatalf("build server: %v", err)
	}
	return h
}

func do(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	return doAuthed(t, h, method, target, body, "")
}

func doAuthed(t *testing.T, h http.Handler, method, target, body, accessToken string) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) api.Error {
	t.Helper()

	var body api.Error
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	return body
}

func TestHealthz(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodGet, "/v1/healthz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}

	var body api.HealthStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Status != api.Ok {
		t.Errorf("status = %q, want ok", body.Status)
	}
}

func TestReadyzReportsFailingCheck(t *testing.T) {
	failing := handlers.Check{
		Name:  "database",
		Probe: func(context.Context) error { return errors.New("connection refused") },
	}

	rec := do(t, newTestServer(t, failing), http.MethodGet, "/v1/readyz", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 (body %q)", rec.Code, rec.Body.String())
	}
}

func TestListFrameworks(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodGet, "/v1/frameworks", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}

	var body []api.FrameworkTarget
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body) == 0 || body[0].Id != "snugswap" {
		t.Fatalf("catalog = %+v, want snugswap first", body)
	}
}

// Unimplemented operations must answer with the contract's error shape rather
// than a bare Go error string.
func TestUnimplementedOperationReturns501(t *testing.T) {
	h, tokens := registerTestUser(t, "stub@example.com")
	rec := doAuthed(t, h, http.MethodGet, "/v1/recipes", "", tokens.AccessToken)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want 501 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != api.CodeNotImplemented {
		t.Errorf("code = %q, want %q", got, api.CodeNotImplemented)
	}
}

// The spec is enforced at the edge: a body that violates it never reaches a
// handler.
func TestSpecViolationIsRejected(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodPost, "/v1/auth/register",
		`{"email":"player@example.com","password":"short"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != api.CodeBadRequest {
		t.Errorf("code = %q, want %q", got, api.CodeBadRequest)
	}
}

func TestSecuredOperationRequiresToken(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodGet, "/v1/projects", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != api.CodeUnauthorized {
		t.Errorf("code = %q, want %q", got, api.CodeUnauthorized)
	}
}

func TestSecuredOperationRejectsGarbageToken(t *testing.T) {
	rec := doAuthed(t, newTestServer(t), http.MethodGet, "/v1/projects", "", "not-a-real-token")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", rec.Code, rec.Body.String())
	}
}

func TestServesOpenAPIDocument(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodGet, "/openapi.yaml", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Gearswap Lab API") {
		t.Errorf("served document does not look like the spec")
	}
}

func TestUnknownRouteReturnsJSONError(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodGet, "/v1/nope", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := decodeError(t, rec).Code; got != api.CodeNotFound {
		t.Errorf("code = %q, want %q", got, api.CodeNotFound)
	}
}
