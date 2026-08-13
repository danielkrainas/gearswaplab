package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
	"github.com/danielkrainas/gearswaplab/backend/internal/store/memory"
)

func newTestServiceWithStore(t *testing.T, st store.Store) *Service {
	t.Helper()

	issuer := newTestIssuer(t, time.Now)
	service, err := NewService(ServiceConfig{
		Store:  st,
		Issuer: issuer,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Params: testParams,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	return service
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	return newTestServiceWithStore(t, memory.New())
}

func TestRegisterRejectsBadInput(t *testing.T) {
	service := newTestService(t)
	ctx := context.Background()

	cases := map[string]struct {
		in   RegisterInput
		want error
	}{
		"no at sign":     {RegisterInput{Email: "not-an-email", Password: "long-enough-password"}, ErrInvalidEmail},
		"display form":   {RegisterInput{Email: "Player <p@example.com>", Password: "long-enough-password"}, ErrInvalidEmail},
		"empty email":    {RegisterInput{Email: "   ", Password: "long-enough-password"}, ErrInvalidEmail},
		"short password": {RegisterInput{Email: "p@example.com", Password: "short"}, ErrWeakPassword},
		"huge password":  {RegisterInput{Email: "p@example.com", Password: string(make([]byte, MaxPasswordLength+1))}, ErrWeakPassword},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := service.Register(ctx, tc.in); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRegisterUsesEmailLocalPartAsDisplayName(t *testing.T) {
	service := newTestService(t)

	user, _, err := service.Register(context.Background(), RegisterInput{
		Email: "Ganondorf@example.com", Password: "long-enough-password",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if user.DisplayName != "Ganondorf" {
		t.Errorf("display_name = %q, want Ganondorf", user.DisplayName)
	}
}

// An account created through Discord has no password, so a password login
// against it must fail like any other bad credential.
func TestLoginAgainstIdentityOnlyAccountFails(t *testing.T) {
	st := memory.New()
	service := newTestServiceWithStore(t, st)
	ctx := context.Background()

	email := "oauth-only@example.com"
	if _, err := st.CreateUser(ctx, store.NewUser{
		Email:       &email,
		DisplayName: "oauth only",
		Identity:    &store.Identity{Provider: store.ProviderDiscord, ProviderUserID: "1"},
	}); err != nil {
		t.Fatalf("seed user: %v", err)
	}

	if _, _, err := service.Login(ctx, email, "any-password-at-all", nil); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
}

func TestVerifyProducesPrincipalWithRoles(t *testing.T) {
	st := memory.New()
	service := newTestServiceWithStore(t, st)
	ctx := context.Background()

	email := "admin@example.com"
	hash, err := HashPassword("long-enough-password", testParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	user, err := st.CreateUser(ctx, store.NewUser{
		Email:        &email,
		PasswordHash: &hash,
		DisplayName:  "admin",
		Roles:        []string{"user", "admin"},
	})
	if err != nil {
		t.Fatalf("seed user: %v", err)
	}

	_, tokens, err := service.Login(ctx, email, "long-enough-password", nil)
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	principal, err := service.Verify(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if principal.UserID != user.ID {
		t.Errorf("user id = %v, want %v", principal.UserID, user.ID)
	}
	if !principal.HasRole(api.RoleAdmin) {
		t.Error("principal does not hold the admin role")
	}
	// Admin implies every gated role.
	if !principal.HasRole(api.RoleToy) {
		t.Error("admin should satisfy a toy role check")
	}
}

func TestVerifyRejectsGarbage(t *testing.T) {
	service := newTestService(t)

	for _, token := range []string{"", "garbage", "a.b.c"} {
		if _, err := service.Verify(context.Background(), token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("token %q: err = %v, want ErrInvalidToken", token, err)
		}
	}
}

func TestRefreshRejectsExpiredToken(t *testing.T) {
	st := memory.New()
	base := time.Now()
	clock := base

	issuer, err := NewTokenIssuer(TokenIssuerConfig{
		Secret:     tokenSecret,
		Issuer:     "gearswaplab-test",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: time.Hour,
		Now:        func() time.Time { return clock },
	})
	if err != nil {
		t.Fatalf("new issuer: %v", err)
	}
	service, err := NewService(ServiceConfig{
		Store:  st,
		Issuer: issuer,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Params: testParams,
	})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}

	ctx := context.Background()
	_, tokens, err := service.Register(ctx, RegisterInput{
		Email: "expiry@example.com", Password: "long-enough-password",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	clock = base.Add(2 * time.Hour)
	if _, _, err := service.Refresh(ctx, tokens.RefreshToken, nil); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrInvalidToken", err)
	}
}

func TestLogoutIsIdempotent(t *testing.T) {
	service := newTestService(t)
	ctx := context.Background()

	_, tokens, err := service.Register(ctx, RegisterInput{
		Email: "idempotent@example.com", Password: "long-enough-password",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	for i := range 2 {
		if err := service.Logout(ctx, tokens.RefreshToken, false); err != nil {
			t.Fatalf("logout %d: %v", i, err)
		}
	}
}
