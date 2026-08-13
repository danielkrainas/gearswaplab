package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
	"github.com/danielkrainas/gearswaplab/backend/internal/store/memory"
)

var stateSecret = []byte("discord-state-secret-at-least-32b")

func newTestProvider(t *testing.T, now func() time.Time, endpoints ...string) *DiscordProvider {
	t.Helper()

	cfg := DiscordConfig{
		ClientID:               "client-id",
		ClientSecret:           "client-secret",
		RedirectURL:            "https://api.example.com/v1/auth/discord/callback",
		StateSecret:            stateSecret,
		AllowedRedirectOrigins: []string{"http://localhost:3000"},
		Now:                    now,
	}
	if len(endpoints) == 2 {
		cfg.TokenURL, cfg.UserURL = endpoints[0], endpoints[1]
	}

	provider, err := NewDiscordProvider(cfg)
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}
	return provider
}

func TestAuthorizeURLCarriesTheExpectedParameters(t *testing.T) {
	provider := newTestProvider(t, time.Now)

	authorizeURL, state, err := provider.AuthorizeURL("http://localhost:3000/auth/done")
	if err != nil {
		t.Fatalf("authorize url: %v", err)
	}

	parsed, err := url.Parse(authorizeURL)
	if err != nil {
		t.Fatalf("parse url: %v", err)
	}
	query := parsed.Query()

	if got := query.Get("client_id"); got != "client-id" {
		t.Errorf("client_id = %q", got)
	}
	if got := query.Get("response_type"); got != "code" {
		t.Errorf("response_type = %q, want code", got)
	}
	if got := query.Get("scope"); got != discordScopes {
		t.Errorf("scope = %q, want %q", got, discordScopes)
	}
	if query.Get("state") != state {
		t.Error("state in the url does not match the returned state")
	}

	redirect, err := provider.VerifyState(state)
	if err != nil {
		t.Fatalf("verify state: %v", err)
	}
	if redirect != "http://localhost:3000/auth/done" {
		t.Errorf("redirect = %q", redirect)
	}
}

// The flow must not be usable as an open redirect.
func TestAuthorizeURLRejectsForeignRedirect(t *testing.T) {
	provider := newTestProvider(t, time.Now)

	for _, redirect := range []string{
		"https://evil.example.com/steal",
		"http://localhost:3001/almost",
		"//evil.example.com",
		"javascript:alert(1)",
	} {
		if _, _, err := provider.AuthorizeURL(redirect); !errors.Is(err, ErrRedirectNotAllowed) {
			t.Errorf("redirect %q: err = %v, want ErrRedirectNotAllowed", redirect, err)
		}
	}
}

func TestVerifyStateRejectsTamperedAndStaleValues(t *testing.T) {
	base := time.Now()
	provider := newTestProvider(t, func() time.Time { return base })

	_, state, err := provider.AuthorizeURL("")
	if err != nil {
		t.Fatalf("authorize url: %v", err)
	}

	t.Run("tampered payload", func(t *testing.T) {
		payload, signature, _ := strings.Cut(state, ".")
		tampered := payload[:len(payload)-1] + "A" + "." + signature
		if _, err := provider.VerifyState(tampered); !errors.Is(err, ErrInvalidState) {
			t.Fatalf("err = %v, want ErrInvalidState", err)
		}
	})

	t.Run("unsigned", func(t *testing.T) {
		payload, _, _ := strings.Cut(state, ".")
		if _, err := provider.VerifyState(payload); !errors.Is(err, ErrInvalidState) {
			t.Fatalf("err = %v, want ErrInvalidState", err)
		}
	})

	t.Run("signed by someone else", func(t *testing.T) {
		other, err := NewDiscordProvider(DiscordConfig{
			ClientID: "client-id", ClientSecret: "client-secret",
			RedirectURL: "https://api.example.com/callback",
			StateSecret: []byte("a-different-state-secret-32-bytes"),
		})
		if err != nil {
			t.Fatalf("new provider: %v", err)
		}
		_, foreign, err := other.AuthorizeURL("")
		if err != nil {
			t.Fatalf("authorize url: %v", err)
		}
		if _, err := provider.VerifyState(foreign); !errors.Is(err, ErrInvalidState) {
			t.Fatalf("err = %v, want ErrInvalidState", err)
		}
	})

	t.Run("expired", func(t *testing.T) {
		later := newTestProvider(t, func() time.Time { return base.Add(stateTTL + time.Minute) })
		if _, err := later.VerifyState(state); !errors.Is(err, ErrInvalidState) {
			t.Fatalf("err = %v, want ErrInvalidState", err)
		}
	})
}

// discordStub stands in for Discord's token and user endpoints.
type discordStub struct {
	server *httptest.Server
	user   DiscordUser
}

func newDiscordStub(t *testing.T, user DiscordUser) *discordStub {
	t.Helper()

	stub := &discordStub{user: user}
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.Form.Get("code") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeJSON(w, map[string]any{"access_token": "provider-token", "token_type": "Bearer"})
	})
	mux.HandleFunc("/users/@me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer provider-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(w, stub.user)
	})

	stub.server = httptest.NewServer(mux)
	t.Cleanup(stub.server.Close)
	return stub
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// newDiscordService wires a service whose Discord provider is pointed at a
// stub of the token and user endpoints.
func newDiscordService(t *testing.T, st store.Store, user DiscordUser) *Service {
	t.Helper()

	stub := newDiscordStub(t, user)
	provider := newTestProvider(t, time.Now, stub.server.URL+"/oauth2/token", stub.server.URL+"/users/@me")
	issuer := newTestIssuer(t, time.Now)

	service, err := NewService(ServiceConfig{
		Store:   st,
		Issuer:  issuer,
		Params:  testParams,
		Discord: provider,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service
}

func startAndComplete(t *testing.T, service *Service, code string) (*store.User, error) {
	t.Helper()

	_, state, err := service.StartDiscordSignIn("")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	user, tokens, err := service.CompleteDiscordSignIn(context.Background(), code, state, nil)
	if err != nil {
		return nil, err
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatal("incomplete token pair")
	}
	return user, nil
}

func TestDiscordSignInCreatesAccount(t *testing.T) {
	st := memory.New()
	globalName := "Prishe"
	avatar := "abc123"
	email := "prishe@example.com"

	service := newDiscordService(t, st, DiscordUser{
		ID: "discord-1", Username: "prishe_", GlobalName: &globalName,
		Avatar: &avatar, Email: &email, EmailVerified: true,
	})

	user, err := startAndComplete(t, service, "auth-code")
	if err != nil {
		t.Fatalf("complete: %v", err)
	}

	if user.DisplayName != "Prishe" {
		t.Errorf("display_name = %q, want the global name", user.DisplayName)
	}
	if user.Email == nil || *user.Email != email {
		t.Errorf("email = %v, want %q", user.Email, email)
	}
	if user.HasPassword() {
		t.Error("an oauth account should have no password")
	}
	if user.AvatarURL == nil || !strings.Contains(*user.AvatarURL, "abc123.png") {
		t.Errorf("avatar_url = %v", user.AvatarURL)
	}

	identities, err := st.IdentitiesForUser(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("identities: %v", err)
	}
	if len(identities) != 1 || identities[0].ProviderUserID != "discord-1" {
		t.Fatalf("identities = %+v", identities)
	}
}

// Signing in again must reuse the account rather than making a second one.
func TestDiscordSignInIsIdempotent(t *testing.T) {
	st := memory.New()
	email := "returning@example.com"
	service := newDiscordService(t, st, DiscordUser{
		ID: "discord-2", Username: "returning", Email: &email, EmailVerified: true,
	})

	first, err := startAndComplete(t, service, "code-1")
	if err != nil {
		t.Fatalf("first sign-in: %v", err)
	}
	second, err := startAndComplete(t, service, "code-2")
	if err != nil {
		t.Fatalf("second sign-in: %v", err)
	}

	if first.ID != second.ID {
		t.Fatalf("second sign-in created a new account: %v then %v", first.ID, second.ID)
	}
}

// A verified provider email that already has a password account links the two
// instead of creating a duplicate.
func TestDiscordSignInLinksVerifiedEmailToExistingAccount(t *testing.T) {
	st := memory.New()
	ctx := context.Background()

	email := "both@example.com"
	hash, err := HashPassword("long-enough-password", testParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	existing, err := st.CreateUser(ctx, store.NewUser{
		Email: &email, PasswordHash: &hash, DisplayName: "both",
	})
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}

	service := newDiscordService(t, st, DiscordUser{
		ID: "discord-3", Username: "both", Email: &email, EmailVerified: true,
	})

	user, err := startAndComplete(t, service, "code")
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if user.ID != existing.ID {
		t.Fatalf("linked to %v, want the existing account %v", user.ID, existing.ID)
	}
	if !user.HasPassword() {
		t.Error("linking must not drop the existing password")
	}
}

// An unverified provider email must never claim an existing account: anyone
// could set it on their own Discord profile.
func TestDiscordSignInIgnoresUnverifiedEmail(t *testing.T) {
	st := memory.New()
	ctx := context.Background()

	email := "victim@example.com"
	hash, err := HashPassword("long-enough-password", testParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	victim, err := st.CreateUser(ctx, store.NewUser{
		Email: &email, PasswordHash: &hash, DisplayName: "victim",
	})
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}

	service := newDiscordService(t, st, DiscordUser{
		ID: "discord-4", Username: "impostor", Email: &email, EmailVerified: false,
	})

	user, err := startAndComplete(t, service, "code")
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if user.ID == victim.ID {
		t.Fatal("an unverified email took over an existing account")
	}
	if user.Email != nil {
		t.Errorf("email = %v, want none stored for an unverified address", user.Email)
	}
}

func TestDiscordSignInRejectsForgedState(t *testing.T) {
	service := newDiscordService(t, memory.New(), DiscordUser{ID: "discord-5", Username: "forged"})

	_, _, err := service.CompleteDiscordSignIn(context.Background(), "code", "forged-state", nil)
	if !errors.Is(err, ErrInvalidState) {
		t.Fatalf("err = %v, want ErrInvalidState", err)
	}
}

func TestDiscordEndpointsReportUnconfiguredProvider(t *testing.T) {
	service := newTestService(t) // no provider

	if _, _, err := service.StartDiscordSignIn(""); !errors.Is(err, ErrProviderUnavailable) {
		t.Errorf("start: err = %v, want ErrProviderUnavailable", err)
	}
	if _, _, err := service.CompleteDiscordSignIn(context.Background(), "c", "s", nil); !errors.Is(err, ErrProviderUnavailable) {
		t.Errorf("complete: err = %v, want ErrProviderUnavailable", err)
	}
}

func TestDiscordUserDisplayNameAndAvatar(t *testing.T) {
	animated := "a_animated"
	plain := "plain"
	global := "Global"

	cases := map[string]struct {
		user     DiscordUser
		wantName string
		wantURL  string
	}{
		"global name wins":     {DiscordUser{ID: "1", Username: "handle", GlobalName: &global}, "Global", ""},
		"falls back to handle": {DiscordUser{ID: "1", Username: "handle"}, "handle", ""},
		"animated avatar":      {DiscordUser{ID: "1", Username: "h", Avatar: &animated}, "h", discordCDNURL + "/avatars/1/a_animated.gif"},
		"static avatar":        {DiscordUser{ID: "1", Username: "h", Avatar: &plain}, "h", discordCDNURL + "/avatars/1/plain.png"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := tc.user.DisplayName(); got != tc.wantName {
				t.Errorf("display name = %q, want %q", got, tc.wantName)
			}
			got := tc.user.AvatarURL()
			switch {
			case tc.wantURL == "" && got != nil:
				t.Errorf("avatar url = %q, want none", *got)
			case tc.wantURL != "" && (got == nil || *got != tc.wantURL):
				t.Errorf("avatar url = %v, want %q", got, tc.wantURL)
			}
		})
	}
}
