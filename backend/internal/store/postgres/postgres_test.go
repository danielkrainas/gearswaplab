package postgres_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
	"github.com/danielkrainas/gearswaplab/backend/internal/store/postgres"
)

// These tests run against a real database, because the things they check —
// the unique indexes, the check constraint, the cascade — live in the schema
// and cannot be exercised by the in-memory store.
//
// Point GSL_TEST_DATABASE_URL at a throwaway database to run them:
//
//	docker run --rm -d -p 55432:5432 -e POSTGRES_PASSWORD=postgres --name gsl-test-db postgres:17
//	GSL_TEST_DATABASE_URL=postgres://postgres:postgres@127.0.0.1:55432/postgres make test-integration
//
// Every test runs in its own schema-scoped transaction-free namespace by
// truncating between runs, so the database is left usable but not pristine.

func newTestStore(t *testing.T) (*postgres.Store, *pgxpool.Pool) {
	t.Helper()

	url := os.Getenv("GSL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("GSL_TEST_DATABASE_URL is not set; skipping database integration tests")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		t.Fatalf("ping: %v", err)
	}

	migrate(t, url)

	// Start from a clean slate; the cascade takes the dependent tables with it.
	if _, err := pool.Exec(ctx, `TRUNCATE users CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return postgres.New(pool), pool
}

// migrate brings the test database up to date, so running the tests is enough
// to prove the migrations apply.
func migrate(t *testing.T, url string) {
	t.Helper()

	cmd := exec.Command("go", "tool", "goose", "-dir", "../../../migrations", "postgres", url, "up")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("goose up: %v\n%s", err, out)
	}
}

func ptr[T any](v T) *T { return &v }

func TestCreateUserWithPassword(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	user, err := st.CreateUser(ctx, store.NewUser{
		Email:        ptr("player@example.com"),
		PasswordHash: ptr("$argon2id$fake"),
		DisplayName:  "player",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if user.ID == uuid.Nil {
		t.Error("no id assigned")
	}
	if len(user.Roles) != 1 || user.Roles[0] != "user" {
		t.Errorf("roles = %v, want [user]", user.Roles)
	}
	if user.CreatedAt.IsZero() {
		t.Error("created_at not set")
	}

	found, err := st.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("by id: %v", err)
	}
	if found.Email == nil || *found.Email != "player@example.com" {
		t.Errorf("email = %v", found.Email)
	}
}

// The unique index is on lower(email), so case must not create a second
// account.
func TestEmailUniquenessIsCaseInsensitive(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	if _, err := st.CreateUser(ctx, store.NewUser{
		Email: ptr("Taken@example.com"), PasswordHash: ptr("hash"), DisplayName: "first",
	}); err != nil {
		t.Fatalf("create: %v", err)
	}

	_, err := st.CreateUser(ctx, store.NewUser{
		Email: ptr("taken@EXAMPLE.com"), PasswordHash: ptr("hash"), DisplayName: "second",
	})
	if !errors.Is(err, store.ErrEmailTaken) {
		t.Fatalf("err = %v, want ErrEmailTaken", err)
	}

	found, err := st.UserByEmail(ctx, "TAKEN@example.com")
	if err != nil {
		t.Fatalf("by email: %v", err)
	}
	if found.DisplayName != "first" {
		t.Errorf("display_name = %q, want first", found.DisplayName)
	}
}

// One username belongs to one account, in whatever case it is written, on the
// way in and afterwards. The index is what enforces it, so this is the only
// place that can say whether it does.
func TestUsernameUniquenessIsCaseInsensitive(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	if _, err := st.CreateUser(ctx, store.NewUser{
		Username: ptr("Kupo"), Email: ptr("first@example.com"),
		PasswordHash: ptr("hash"), DisplayName: "first",
	}); err != nil {
		t.Fatalf("create: %v", err)
	}

	_, err := st.CreateUser(ctx, store.NewUser{
		Username: ptr("kupo"), Email: ptr("second@example.com"),
		PasswordHash: ptr("hash"), DisplayName: "second",
	})
	if !errors.Is(err, store.ErrUsernameTaken) {
		t.Fatalf("create: err = %v, want ErrUsernameTaken", err)
	}

	// An account that has none yet — one from an identity provider, or one
	// made before usernames — claims one afterwards, and cannot claim a name
	// somebody else holds.
	later, err := st.CreateUser(ctx, store.NewUser{
		Email: ptr("later@example.com"), PasswordHash: ptr("hash"), DisplayName: "later",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if later.Username != nil {
		t.Fatalf("username = %v, want none until one is chosen", later.Username)
	}

	if _, err := st.UpdateUser(ctx, later.ID, store.UserUpdate{Username: ptr("KUPO")}); !errors.Is(err, store.ErrUsernameTaken) {
		t.Fatalf("update: err = %v, want ErrUsernameTaken", err)
	}

	updated, err := st.UpdateUser(ctx, later.ID, store.UserUpdate{Username: ptr("moogle")})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Username == nil || *updated.Username != "moogle" {
		t.Errorf("username = %v, want moogle", updated.Username)
	}

	// And the batch lookup the project pages read authors through sees it.
	found, err := st.UsersByID(ctx, []uuid.UUID{later.ID})
	if err != nil {
		t.Fatalf("users by id: %v", err)
	}
	if got := found[later.ID]; got.Username == nil || *got.Username != "moogle" {
		t.Errorf("username from UsersByID = %v, want moogle", got.Username)
	}
}

func TestCreateUserWithIdentity(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	user, err := st.CreateUser(ctx, store.NewUser{
		DisplayName: "oauth only",
		Identity:    &store.Identity{Provider: store.ProviderDiscord, ProviderUserID: "1234"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if user.Email != nil || user.PasswordHash != nil {
		t.Error("an identity-only account should have neither email nor password")
	}

	found, err := st.UserByIdentity(ctx, store.ProviderDiscord, "1234")
	if err != nil {
		t.Fatalf("by identity: %v", err)
	}
	if found.ID != user.ID {
		t.Errorf("id = %v, want %v", found.ID, user.ID)
	}

	identities, err := st.IdentitiesForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("identities: %v", err)
	}
	if len(identities) != 1 {
		t.Fatalf("identities = %+v, want one", identities)
	}
}

// A user with neither a password nor an identity could never sign in.
func TestCreateUserRequiresACredential(t *testing.T) {
	st, _ := newTestStore(t)

	if _, err := st.CreateUser(context.Background(), store.NewUser{
		Email: ptr("nobody@example.com"), DisplayName: "nobody",
	}); err == nil {
		t.Fatal("created an account with no way to sign in")
	}
}

func TestLinkIdentityRejectsASecondOwner(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	first, err := st.CreateUser(ctx, store.NewUser{
		Email: ptr("first@example.com"), PasswordHash: ptr("hash"), DisplayName: "first",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	second, err := st.CreateUser(ctx, store.NewUser{
		Email: ptr("second@example.com"), PasswordHash: ptr("hash"), DisplayName: "second",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	link := store.Identity{UserID: first.ID, Provider: store.ProviderDiscord, ProviderUserID: "shared"}
	if err := st.LinkIdentity(ctx, link); err != nil {
		t.Fatalf("link: %v", err)
	}

	link.UserID = second.ID
	if err := st.LinkIdentity(ctx, link); !errors.Is(err, store.ErrIdentityTaken) {
		t.Fatalf("err = %v, want ErrIdentityTaken", err)
	}
}

func TestUpdateUserLeavesUnsetFieldsAlone(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	user, err := st.CreateUser(ctx, store.NewUser{
		Email:        ptr("update@example.com"),
		PasswordHash: ptr("hash"),
		DisplayName:  "before",
		AvatarURL:    ptr("https://cdn.example.com/a.png"),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	updated, err := st.UpdateUser(ctx, user.ID, store.UserUpdate{DisplayName: ptr("after")})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.DisplayName != "after" {
		t.Errorf("display_name = %q, want after", updated.DisplayName)
	}
	if updated.AvatarURL == nil || *updated.AvatarURL != "https://cdn.example.com/a.png" {
		t.Errorf("avatar_url = %v, want it untouched", updated.AvatarURL)
	}
}

func TestNotFound(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()

	if _, err := st.UserByID(ctx, uuid.New()); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("by id: err = %v, want ErrNotFound", err)
	}
	if _, err := st.UserByEmail(ctx, "nobody@example.com"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("by email: err = %v, want ErrNotFound", err)
	}
	if _, err := st.UserByIdentity(ctx, store.ProviderDiscord, "nope"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("by identity: err = %v, want ErrNotFound", err)
	}
	if _, err := st.RefreshTokenByHash(ctx, []byte("nope")); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("token by hash: err = %v, want ErrNotFound", err)
	}
}

func TestRefreshTokenLifecycle(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Millisecond)

	user, err := st.CreateUser(ctx, store.NewUser{
		Email: ptr("tokens@example.com"), PasswordHash: ptr("hash"), DisplayName: "tokens",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	first := store.RefreshToken{
		ID: uuid.New(), UserID: user.ID, TokenHash: []byte("hash-one"),
		ExpiresAt: now.Add(time.Hour), UserAgent: ptr("test-agent"),
	}
	second := store.RefreshToken{
		ID: uuid.New(), UserID: user.ID, TokenHash: []byte("hash-two"),
		ExpiresAt: now.Add(time.Hour),
	}
	for _, token := range []store.RefreshToken{first, second} {
		if err := st.CreateRefreshToken(ctx, token); err != nil {
			t.Fatalf("create token: %v", err)
		}
	}

	found, err := st.RefreshTokenByHash(ctx, []byte("hash-one"))
	if err != nil {
		t.Fatalf("by hash: %v", err)
	}
	if !found.Active(now) {
		t.Error("a fresh token should be active")
	}
	if found.UserAgent == nil || *found.UserAgent != "test-agent" {
		t.Errorf("user_agent = %v", found.UserAgent)
	}

	// Rotation: the first is revoked and points at its successor.
	if err := st.RevokeRefreshToken(ctx, first.ID, &second.ID, now); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	found, err = st.RefreshTokenByHash(ctx, []byte("hash-one"))
	if err != nil {
		t.Fatalf("by hash: %v", err)
	}
	if found.Active(now) {
		t.Error("a revoked token should not be active")
	}
	if found.ReplacedBy == nil || *found.ReplacedBy != second.ID {
		t.Errorf("replaced_by = %v, want %v", found.ReplacedBy, second.ID)
	}

	revoked, err := st.RevokeUserRefreshTokens(ctx, user.ID, now)
	if err != nil {
		t.Fatalf("revoke all: %v", err)
	}
	if revoked != 1 {
		t.Errorf("revoked = %d, want 1 (the already-revoked token is not counted twice)", revoked)
	}
}

func TestDeleteExpiredRefreshTokens(t *testing.T) {
	st, _ := newTestStore(t)
	ctx := context.Background()
	now := time.Now().UTC()

	user, err := st.CreateUser(ctx, store.NewUser{
		Email: ptr("expiry@example.com"), PasswordHash: ptr("hash"), DisplayName: "expiry",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	for _, token := range []store.RefreshToken{
		{ID: uuid.New(), UserID: user.ID, TokenHash: []byte("expired"), ExpiresAt: now.Add(-time.Hour)},
		{ID: uuid.New(), UserID: user.ID, TokenHash: []byte("live"), ExpiresAt: now.Add(time.Hour)},
	} {
		if err := st.CreateRefreshToken(ctx, token); err != nil {
			t.Fatalf("create token: %v", err)
		}
	}

	deleted, err := st.DeleteExpiredRefreshTokens(ctx, now)
	if err != nil {
		t.Fatalf("delete expired: %v", err)
	}
	if deleted != 1 {
		t.Errorf("deleted = %d, want 1", deleted)
	}
	if _, err := st.RefreshTokenByHash(ctx, []byte("live")); err != nil {
		t.Errorf("live token was removed: %v", err)
	}
}

// Deleting an account must take its sessions and identity links with it.
func TestDeletingAUserCascades(t *testing.T) {
	st, pool := newTestStore(t)
	ctx := context.Background()

	user, err := st.CreateUser(ctx, store.NewUser{
		Email:       ptr("cascade@example.com"),
		DisplayName: "cascade",
		Identity:    &store.Identity{Provider: store.ProviderDiscord, ProviderUserID: "cascade"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := st.CreateRefreshToken(ctx, store.RefreshToken{
		ID: uuid.New(), UserID: user.ID, TokenHash: []byte("cascade"),
		ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatalf("create token: %v", err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, user.ID); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	if _, err := st.RefreshTokenByHash(ctx, []byte("cascade")); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("refresh token survived: err = %v", err)
	}
	identities, err := st.IdentitiesForUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("identities: %v", err)
	}
	if len(identities) != 0 {
		t.Errorf("identities survived: %+v", identities)
	}
}

// The migration must be reversible.
func TestMigrationsRollBackAndForward(t *testing.T) {
	url := os.Getenv("GSL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("GSL_TEST_DATABASE_URL is not set; skipping database integration tests")
	}
	newTestStore(t) // ensure the schema is present first

	for _, direction := range []string{"down", "up"} {
		cmd := exec.Command("go", "tool", "goose", "-dir", "../../../migrations", "postgres", url, direction)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("goose %s: %v\n%s", direction, err, out)
		}
		if strings.Contains(string(out), "ERROR") {
			t.Fatalf("goose %s reported an error:\n%s", direction, out)
		}
	}
}
