package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/api"
	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// Errors the service reports. Handlers map these onto HTTP responses.
var (
	// ErrInvalidCredentials covers every failed sign-in: unknown email, wrong
	// password, and an account that has no password. They are deliberately
	// indistinguishable to the caller.
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	// ErrEmailTaken means the email is already registered.
	ErrEmailTaken = errors.New("auth: email already registered")
	// ErrInvalidEmail means the address is not a usable email address.
	ErrInvalidEmail = errors.New("auth: invalid email address")
	// ErrWeakPassword means the password does not meet the minimum length.
	ErrWeakPassword = errors.New("auth: password is too short")
	// ErrProviderUnavailable means an identity provider is not configured.
	ErrProviderUnavailable = errors.New("auth: identity provider is not configured")
	// ErrIdentityClaimed means the provider account belongs to another user.
	ErrIdentityClaimed = errors.New("auth: identity is linked to another account")
	// ErrUsernameTaken means the username belongs to another account.
	ErrUsernameTaken = errors.New("auth: username is already taken")
	// ErrInvalidUsername means the username is not one this service accepts.
	ErrInvalidUsername = errors.New("auth: username must be 3 to 32 characters, using letters, digits, hyphens, and underscores")
)

// Password length bounds. The lower bound mirrors the OpenAPI schema; the
// upper bound stops a multi-megabyte password from turning a login into a
// denial of service.
const (
	MinPasswordLength = 12
	MaxPasswordLength = 1024
)

// Username bounds, mirroring the OpenAPI schema.
const (
	MinUsernameLength = 3
	MaxUsernameLength = 32
)

// What a username may be made of. Names are how people refer to each other, so
// they stay to characters that survive being read aloud, typed from memory,
// and put in a URL.
var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// Service implements registration, sign-in, token rotation, and sign-out.
type Service struct {
	store   store.Store
	issuer  *TokenIssuer
	params  PasswordParams
	discord *DiscordProvider
	logger  *slog.Logger
}

// ServiceConfig configures a Service.
type ServiceConfig struct {
	Store  store.Store
	Issuer *TokenIssuer
	Logger *slog.Logger
	// Params overrides the password hashing cost. Zero value uses the default.
	Params PasswordParams
	// Discord is optional; when nil, the Discord endpoints report that the
	// provider is unavailable.
	Discord *DiscordProvider
}

// NewService returns a Service.
func NewService(cfg ServiceConfig) (*Service, error) {
	if cfg.Store == nil {
		return nil, errors.New("auth: store is required")
	}
	if cfg.Issuer == nil {
		return nil, errors.New("auth: token issuer is required")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Params.KeyLength == 0 {
		cfg.Params = DefaultPasswordParams()
	}
	return &Service{
		store:   cfg.Store,
		issuer:  cfg.Issuer,
		params:  cfg.Params,
		discord: cfg.Discord,
		logger:  cfg.Logger,
	}, nil
}

var _ Verifier = (*Service)(nil)

// TokenPair is what a successful authentication hands back.
type TokenPair struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	ExpiresAt    time.Time
}

// RegisterInput describes a new password account.
type RegisterInput struct {
	Email       string
	Password    string
	Username    string
	DisplayName string
	UserAgent   *string
}

// Register creates a password account and signs it in.
func (s *Service) Register(ctx context.Context, in RegisterInput) (*store.User, *TokenPair, error) {
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return nil, nil, err
	}
	if err := checkPasswordLength(in.Password); err != nil {
		return nil, nil, err
	}

	username, err := normalizeUsername(in.Username)
	if err != nil {
		return nil, nil, err
	}

	hash, err := HashPassword(in.Password, s.params)
	if err != nil {
		return nil, nil, err
	}

	displayName := strings.TrimSpace(in.DisplayName)
	if displayName == "" {
		// The name someone chose to be known by is a better greeting than the
		// front of their email address.
		displayName = username
	}

	user, err := s.store.CreateUser(ctx, store.NewUser{
		Username:     &username,
		Email:        &email,
		PasswordHash: &hash,
		DisplayName:  displayName,
	})
	if errors.Is(err, store.ErrEmailTaken) {
		return nil, nil, ErrEmailTaken
	}
	if errors.Is(err, store.ErrUsernameTaken) {
		return nil, nil, ErrUsernameTaken
	}
	if err != nil {
		return nil, nil, err
	}

	tokens, err := s.issueTokens(ctx, user, in.UserAgent)
	if err != nil {
		return nil, nil, err
	}
	return user, tokens, nil
}

// Login exchanges an email and password for tokens.
func (s *Service) Login(ctx context.Context, email, password string, userAgent *string) (*store.User, *TokenPair, error) {
	user, err := s.store.UserByEmail(ctx, strings.TrimSpace(email))
	switch {
	case errors.Is(err, store.ErrNotFound):
		// Spend the same time as a real verification so a missing account is
		// not detectable by how quickly the request fails.
		BurnPasswordTime(password)
		return nil, nil, ErrInvalidCredentials
	case err != nil:
		return nil, nil, err
	}

	if !user.HasPassword() {
		// An identity-provider-only account. Same treatment.
		BurnPasswordTime(password)
		return nil, nil, ErrInvalidCredentials
	}

	if err := VerifyPassword(password, *user.PasswordHash); err != nil {
		if errors.Is(err, ErrPasswordMismatch) {
			return nil, nil, ErrInvalidCredentials
		}
		s.logger.ErrorContext(ctx, "stored password hash is unreadable", "user_id", user.ID, "error", err)
		return nil, nil, ErrInvalidCredentials
	}

	tokens, err := s.issueTokens(ctx, user, userAgent)
	if err != nil {
		return nil, nil, err
	}
	return user, tokens, nil
}

// Refresh rotates a refresh token: the presented token is revoked and a new
// pair issued. Presenting an already-revoked token is treated as theft — the
// whole family is revoked, forcing every session for that user to sign in
// again.
func (s *Service) Refresh(ctx context.Context, refreshToken string, userAgent *string) (*store.User, *TokenPair, error) {
	now := s.issuer.Now()

	stored, err := s.store.RefreshTokenByHash(ctx, HashRefreshToken(refreshToken))
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, ErrInvalidToken
	}
	if err != nil {
		return nil, nil, err
	}

	if stored.RevokedAt != nil {
		s.logger.WarnContext(ctx, "revoked refresh token replayed, revoking all sessions",
			"user_id", stored.UserID, "token_id", stored.ID)
		if _, err := s.store.RevokeUserRefreshTokens(ctx, stored.UserID, now); err != nil {
			s.logger.ErrorContext(ctx, "revoking sessions after token replay failed",
				"user_id", stored.UserID, "error", err)
		}
		return nil, nil, ErrInvalidToken
	}
	if !stored.Active(now) {
		return nil, nil, ErrInvalidToken
	}

	user, err := s.store.UserByID(ctx, stored.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil, ErrInvalidToken
	}
	if err != nil {
		return nil, nil, err
	}

	tokens, newID, err := s.issueTokensWithID(ctx, user, userAgent)
	if err != nil {
		return nil, nil, err
	}
	if err := s.store.RevokeRefreshToken(ctx, stored.ID, &newID, now); err != nil {
		return nil, nil, fmt.Errorf("auth: revoke rotated token: %w", err)
	}
	return user, tokens, nil
}

// Logout revokes the presented refresh token, or every session belonging to
// its owner. An unknown token is not an error: the caller's session is gone
// either way, and reporting the difference would let anyone probe for live
// tokens.
func (s *Service) Logout(ctx context.Context, refreshToken string, allSessions bool) error {
	now := s.issuer.Now()

	stored, err := s.store.RefreshTokenByHash(ctx, HashRefreshToken(refreshToken))
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	if allSessions {
		n, err := s.store.RevokeUserRefreshTokens(ctx, stored.UserID, now)
		if err != nil {
			return err
		}
		s.logger.InfoContext(ctx, "revoked all sessions", "user_id", stored.UserID, "count", n)
		return nil
	}

	if err := s.store.RevokeRefreshToken(ctx, stored.ID, nil, now); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil
}

// Verify implements Verifier: it turns an access token into a principal.
//
// This is a signature and expiry check only — no database read — which is what
// keeps ordinary requests cheap. The cost is that a role change or account
// deletion takes effect only when the current access token expires, so the
// access token lifetime should stay short.
func (s *Service) Verify(_ context.Context, token string) (*Principal, error) {
	claims, err := s.issuer.ParseAccessToken(token)
	if err != nil {
		return nil, err
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, ErrInvalidToken
	}

	roles := make([]api.Role, 0, len(claims.Roles))
	for _, role := range claims.Roles {
		roles = append(roles, api.Role(role))
	}
	return &Principal{UserID: userID, Roles: roles}, nil
}

// PurgeExpiredSessions deletes refresh tokens that expired before now. Expired
// tokens are already unusable; this only keeps the table from growing without
// bound. It returns how many rows were removed.
func (s *Service) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	return s.store.DeleteExpiredRefreshTokens(ctx, s.issuer.Now())
}

// User returns an account and its linked identities.
func (s *Service) User(ctx context.Context, id uuid.UUID) (*store.User, []store.Identity, error) {
	user, err := s.store.UserByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	identities, err := s.store.IdentitiesForUser(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return user, identities, nil
}

// issueTokens signs an access token and records a new refresh token.
func (s *Service) issueTokens(ctx context.Context, user *store.User, userAgent *string) (*TokenPair, error) {
	tokens, _, err := s.issueTokensWithID(ctx, user, userAgent)
	return tokens, err
}

func (s *Service) issueTokensWithID(ctx context.Context, user *store.User, userAgent *string) (*TokenPair, uuid.UUID, error) {
	accessToken, expiresAt, err := s.issuer.SignAccessToken(user.ID, user.Roles)
	if err != nil {
		return nil, uuid.Nil, err
	}

	value, hash, err := NewRefreshToken()
	if err != nil {
		return nil, uuid.Nil, err
	}

	now := s.issuer.Now()
	record := store.RefreshToken{
		ID:        uuid.New(),
		UserID:    user.ID,
		TokenHash: hash,
		ExpiresAt: now.Add(s.issuer.RefreshTTL()),
		UserAgent: userAgent,
		CreatedAt: now,
	}
	if err := s.store.CreateRefreshToken(ctx, record); err != nil {
		return nil, uuid.Nil, err
	}

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: value,
		ExpiresIn:    int(s.issuer.AccessTTL().Seconds()),
		ExpiresAt:    expiresAt,
	}, record.ID, nil
}

// SetUsername gives an account its username, which is how everyone else sees
// it. An account that arrived through an identity provider, or that predates
// usernames, has none until its owner chooses one.
func (s *Service) SetUsername(ctx context.Context, userID uuid.UUID, username string) (*store.User, error) {
	normalized, err := normalizeUsername(username)
	if err != nil {
		return nil, err
	}

	user, err := s.store.UpdateUser(ctx, userID, store.UserUpdate{Username: &normalized})
	if errors.Is(err, store.ErrUsernameTaken) {
		return nil, ErrUsernameTaken
	}
	if err != nil {
		return nil, err
	}
	return user, nil
}

func normalizeUsername(username string) (string, error) {
	username = strings.TrimSpace(username)
	if len(username) < MinUsernameLength || len(username) > MaxUsernameLength {
		return "", ErrInvalidUsername
	}
	if !usernamePattern.MatchString(username) {
		return "", ErrInvalidUsername
	}
	return username, nil
}

func normalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	if email == "" || len(email) > 254 {
		return "", ErrInvalidEmail
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Name != "" || addr.Address != email {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func checkPasswordLength(password string) error {
	if len(password) < MinPasswordLength || len(password) > MaxPasswordLength {
		return ErrWeakPassword
	}
	return nil
}

