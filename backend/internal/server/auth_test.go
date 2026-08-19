package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
)

const testPassword = "correct-horse-battery-staple"

// registerTestUser signs a fresh account up and returns the server it lives on
// along with its tokens.
func registerTestUser(t *testing.T, email string) (http.Handler, api.AuthTokens) {
	t.Helper()

	h := newTestServer(t)
	return h, registerUser(t, h, email)
}

// registerUser signs an account up on an existing server, so a test can have
// more than one user in the same world.
func registerUser(t *testing.T, h http.Handler, email string) api.AuthTokens {
	t.Helper()

	rec := do(t, h, http.MethodPost, "/v1/auth/register",
		fmt.Sprintf(`{"email":%q,"password":%q,"username":%q}`, email, testPassword, usernameFor(email)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s: status = %d, want 201 (body %q)", email, rec.Code, rec.Body.String())
	}
	return decodeTokens(t, rec)
}

// usernameFor makes a username out of a test address, so a test that only
// cares about having an account does not have to invent one.
func usernameFor(email string) string {
	local, _, _ := strings.Cut(email, "@")
	return strings.NewReplacer(".", "-", "+", "-", "_", "-").Replace(local)
}

func decodeTokens(t *testing.T, rec *httptest.ResponseRecorder) api.AuthTokens {
	t.Helper()

	var tokens api.AuthTokens
	if err := json.Unmarshal(rec.Body.Bytes(), &tokens); err != nil {
		t.Fatalf("decode tokens from %q: %v", rec.Body.String(), err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == nil || *tokens.RefreshToken == "" {
		t.Fatalf("incomplete token pair: %+v", tokens)
	}
	if tokens.TokenType != api.Bearer {
		t.Errorf("token_type = %q, want Bearer", tokens.TokenType)
	}
	return tokens
}

func TestRegisterThenAccessProtectedEndpoint(t *testing.T) {
	h, tokens := registerTestUser(t, "player@example.com")

	rec := doAuthed(t, h, http.MethodGet, "/v1/me", "", tokens.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("me: status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}

	var user api.User
	if err := json.Unmarshal(rec.Body.Bytes(), &user); err != nil {
		t.Fatalf("decode user: %v", err)
	}
	if user.Email == nil || string(*user.Email) != "player@example.com" {
		t.Errorf("email = %v, want player@example.com", user.Email)
	}
	if !user.HasPassword {
		t.Error("has_password = false, want true for a registered account")
	}
	if user.Username == nil || *user.Username != "player" {
		t.Errorf("username = %v, want the one it registered with", user.Username)
	}
	if user.DisplayName != "player" {
		t.Errorf("display_name = %q, want the username", user.DisplayName)
	}
	if len(user.Roles) != 1 || user.Roles[0] != api.RoleUser {
		t.Errorf("roles = %v, want [user]", user.Roles)
	}
	if len(user.Identities) != 0 {
		t.Errorf("identities = %v, want none", user.Identities)
	}
}

// A username belongs to one account, so the second person to want it is told
// so rather than quietly given a second one.
func TestRegisterRejectsATakenUsername(t *testing.T) {
	h, _ := registerTestUser(t, "first@example.com")

	rec := do(t, h, http.MethodPost, "/v1/auth/register",
		fmt.Sprintf(`{"email":"second@example.com","password":%q,"username":"FIRST"}`, testPassword))
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != api.CodeConflict {
		t.Errorf("code = %q, want %q", got, api.CodeConflict)
	}
}

// An account with no username — one made through Discord, or before usernames
// existed — is how the onboarding screen exists at all, and this is what it
// posts when someone fills it in.
func TestSetUsernameOnAnAccountWithoutOne(t *testing.T) {
	h, tokens := registerTestUser(t, "holder@example.com")
	other := registerUser(t, h, "other@example.com")

	// Taken, by the account that registered with it.
	rec := doAuthed(t, h, http.MethodPatch, "/v1/me", `{"username":"HOLDER"}`, other.AccessToken)
	if rec.Code != http.StatusConflict {
		t.Fatalf("taken: status = %d, want 409 (body %q)", rec.Code, rec.Body.String())
	}

	rec = doAuthed(t, h, http.MethodPatch, "/v1/me", `{"username":"two words"}`, other.AccessToken)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid: status = %d, want 400 (body %q)", rec.Code, rec.Body.String())
	}

	rec = doAuthed(t, h, http.MethodPatch, "/v1/me", `{"username":"wanderer"}`, other.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("set: status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}

	var user api.User
	if err := json.Unmarshal(rec.Body.Bytes(), &user); err != nil {
		t.Fatalf("decode user: %v", err)
	}
	if user.Username == nil || *user.Username != "wanderer" {
		t.Errorf("username = %v, want wanderer", user.Username)
	}

	// It sticks, and the account that already had one is untouched.
	rec = doAuthed(t, h, http.MethodGet, "/v1/me", "", other.AccessToken)
	if err := json.Unmarshal(rec.Body.Bytes(), &user); err != nil {
		t.Fatalf("decode user: %v", err)
	}
	if user.Username == nil || *user.Username != "wanderer" {
		t.Errorf("username after reading it back = %v, want wanderer", user.Username)
	}

	rec = doAuthed(t, h, http.MethodGet, "/v1/me", "", tokens.AccessToken)
	if err := json.Unmarshal(rec.Body.Bytes(), &user); err != nil {
		t.Fatalf("decode user: %v", err)
	}
	if user.Username == nil || *user.Username != "holder" {
		t.Errorf("the other account's username = %v, want holder", user.Username)
	}
}

func TestRegisterRejectsDuplicateEmail(t *testing.T) {
	h, _ := registerTestUser(t, "taken@example.com")

	rec := do(t, h, http.MethodPost, "/v1/auth/register",
		fmt.Sprintf(`{"email":"TAKEN@example.com","password":%q,"username":"someone-else"}`, testPassword))
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != api.CodeConflict {
		t.Errorf("code = %q, want %q", got, api.CodeConflict)
	}
}

func TestLogin(t *testing.T) {
	h, _ := registerTestUser(t, "login@example.com")

	t.Run("correct password", func(t *testing.T) {
		rec := do(t, h, http.MethodPost, "/v1/auth/login",
			fmt.Sprintf(`{"email":"login@example.com","password":%q}`, testPassword))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
		decodeTokens(t, rec)
	})

	t.Run("email is case insensitive", func(t *testing.T) {
		rec := do(t, h, http.MethodPost, "/v1/auth/login",
			fmt.Sprintf(`{"email":"Login@Example.com","password":%q}`, testPassword))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		rec := do(t, h, http.MethodPost, "/v1/auth/login",
			`{"email":"login@example.com","password":"wrong-but-long-enough"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401 (body %q)", rec.Code, rec.Body.String())
		}
	})

	// An unknown account and a wrong password must be indistinguishable.
	t.Run("unknown account looks the same", func(t *testing.T) {
		rec := do(t, h, http.MethodPost, "/v1/auth/login",
			`{"email":"nobody@example.com","password":"wrong-but-long-enough"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if got := decodeError(t, rec).Message; got != "invalid email or password" {
			t.Errorf("message = %q, want the same message as a wrong password", got)
		}
	})
}

func TestRefreshRotatesTokens(t *testing.T) {
	h, tokens := registerTestUser(t, "refresh@example.com")

	rec := do(t, h, http.MethodPost, "/v1/auth/refresh",
		fmt.Sprintf(`{"refresh_token":%q}`, *tokens.RefreshToken))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %q)", rec.Code, rec.Body.String())
	}
	rotated := decodeTokens(t, rec)

	if *rotated.RefreshToken == *tokens.RefreshToken {
		t.Error("refresh token was not rotated")
	}

	// The rotated-away token must not work a second time.
	rec = do(t, h, http.MethodPost, "/v1/auth/refresh",
		fmt.Sprintf(`{"refresh_token":%q}`, *tokens.RefreshToken))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("replayed token: status = %d, want 401 (body %q)", rec.Code, rec.Body.String())
	}

	// Replaying a spent token is treated as theft, so the token that replaced
	// it is revoked too.
	rec = do(t, h, http.MethodPost, "/v1/auth/refresh",
		fmt.Sprintf(`{"refresh_token":%q}`, *rotated.RefreshToken))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token family after replay: status = %d, want 401", rec.Code)
	}
}

func TestLogout(t *testing.T) {
	h, tokens := registerTestUser(t, "logout@example.com")

	rec := do(t, h, http.MethodPost, "/v1/auth/logout",
		fmt.Sprintf(`{"refresh_token":%q}`, *tokens.RefreshToken))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body %q)", rec.Code, rec.Body.String())
	}

	rec = do(t, h, http.MethodPost, "/v1/auth/refresh",
		fmt.Sprintf(`{"refresh_token":%q}`, *tokens.RefreshToken))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout: status = %d, want 401", rec.Code)
	}
}

// Logging out with a token that was never issued must look identical to
// logging out with a real one.
func TestLogoutOfUnknownTokenIsSilent(t *testing.T) {
	rec := do(t, newTestServer(t), http.MethodPost, "/v1/auth/logout",
		`{"refresh_token":"this-token-never-existed"}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204 (body %q)", rec.Code, rec.Body.String())
	}
}

func TestLogoutAllSessions(t *testing.T) {
	h, first := registerTestUser(t, "sessions@example.com")

	rec := do(t, h, http.MethodPost, "/v1/auth/login",
		fmt.Sprintf(`{"email":"sessions@example.com","password":%q}`, testPassword))
	if rec.Code != http.StatusOK {
		t.Fatalf("second login: status = %d, want 200", rec.Code)
	}
	second := decodeTokens(t, rec)

	rec = do(t, h, http.MethodPost, "/v1/auth/logout",
		fmt.Sprintf(`{"refresh_token":%q,"all_sessions":true}`, *second.RefreshToken))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: status = %d, want 204 (body %q)", rec.Code, rec.Body.String())
	}

	for name, token := range map[string]string{"first": *first.RefreshToken, "second": *second.RefreshToken} {
		rec := do(t, h, http.MethodPost, "/v1/auth/refresh",
			fmt.Sprintf(`{"refresh_token":%q}`, token))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s session: status = %d, want 401", name, rec.Code)
		}
	}
}

// Access tokens are stateless, so they outlive a logout by design. The test
// pins that behavior so nobody mistakes it for a revocation bug later.
func TestAccessTokenSurvivesLogoutUntilExpiry(t *testing.T) {
	h, tokens := registerTestUser(t, "stateless@example.com")

	rec := do(t, h, http.MethodPost, "/v1/auth/logout",
		fmt.Sprintf(`{"refresh_token":%q}`, *tokens.RefreshToken))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: status = %d, want 204", rec.Code)
	}

	rec = doAuthed(t, h, http.MethodGet, "/v1/me", "", tokens.AccessToken)
	if rec.Code != http.StatusOK {
		t.Fatalf("me after logout: status = %d, want 200 — access tokens are valid until they expire", rec.Code)
	}
}

// A token signed by a different deployment must not be accepted.
func TestAccessTokenFromAnotherServerIsRejected(t *testing.T) {
	_, foreign := registerTestUser(t, "foreign@example.com")
	other := newTestServer(t)

	rec := doAuthed(t, other, http.MethodGet, "/v1/me", "", foreign.AccessToken)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body %q)", rec.Code, rec.Body.String())
	}
}

func TestDiscordEndpointsReportUnconfiguredProvider(t *testing.T) {
	h := newTestServer(t)

	rec := do(t, h, http.MethodGet, "/v1/auth/discord/start", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("start: status = %d, want 503 (body %q)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Code; got != api.CodeProviderUnavailable {
		t.Errorf("code = %q, want %q", got, api.CodeProviderUnavailable)
	}

	rec = do(t, h, http.MethodGet, "/v1/auth/discord/callback?code=x&state=y", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("callback: status = %d, want 503 (body %q)", rec.Code, rec.Body.String())
	}
}
