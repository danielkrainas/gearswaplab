// Package store defines the persistence boundary: the domain records the
// service works with and the operations it needs on them. Implementations live
// in the subpackages (postgres for production, memory for tests).
package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Sentinel errors returned by every implementation.
var (
	// ErrNotFound is returned when a lookup matches no row.
	ErrNotFound = errors.New("store: not found")
	// ErrEmailTaken is returned when an email is already registered.
	ErrEmailTaken = errors.New("store: email already registered")
	// ErrIdentityTaken is returned when a provider account is already linked
	// to a different user.
	ErrIdentityTaken = errors.New("store: identity already linked")
)

// Provider names an identity provider.
type Provider string

// ProviderDiscord is the only provider today.
const ProviderDiscord Provider = "discord"

// User is an account. Email and PasswordHash are optional because an account
// created through an identity provider may have neither.
type User struct {
	ID           uuid.UUID
	Email        *string
	PasswordHash *string
	DisplayName  string
	AvatarURL    *string
	Roles        []string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// HasPassword reports whether the account can sign in with a password.
func (u *User) HasPassword() bool {
	return u != nil && u.PasswordHash != nil && *u.PasswordHash != ""
}

// Identity is a link between a user and an account at an identity provider.
type Identity struct {
	UserID         uuid.UUID
	Provider       Provider
	ProviderUserID string
	CreatedAt      time.Time
}

// NewUser describes an account to create. Identity is set when the account
// originates from an identity provider; PasswordHash is set when it originates
// from registration. Exactly one of the two is required.
type NewUser struct {
	Email        *string
	PasswordHash *string
	DisplayName  string
	AvatarURL    *string
	Roles        []string
	Identity     *Identity
}

// UserUpdate carries the profile fields an identity provider can refresh on
// sign-in. Nil fields are left alone.
type UserUpdate struct {
	DisplayName *string
	AvatarURL   *string
}

// RefreshToken is one issued refresh token. Only the hash of the token value
// is stored.
type RefreshToken struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	TokenHash  []byte
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	ReplacedBy *uuid.UUID
	UserAgent  *string
	CreatedAt  time.Time
}

// Active reports whether the token can still be exchanged.
func (t *RefreshToken) Active(now time.Time) bool {
	return t != nil && t.RevokedAt == nil && now.Before(t.ExpiresAt)
}

// Store is the persistence interface the auth system depends on.
type Store interface {
	// CreateUser inserts a user and, when NewUser.Identity is set, its
	// identity link in the same transaction. It returns ErrEmailTaken or
	// ErrIdentityTaken on conflict.
	CreateUser(ctx context.Context, in NewUser) (*User, error)
	// UserByID returns a user, or ErrNotFound.
	UserByID(ctx context.Context, id uuid.UUID) (*User, error)
	// UserByEmail matches case-insensitively, or returns ErrNotFound.
	UserByEmail(ctx context.Context, email string) (*User, error)
	// UserByIdentity returns the user linked to a provider account, or
	// ErrNotFound.
	UserByIdentity(ctx context.Context, provider Provider, providerUserID string) (*User, error)
	// UpdateUser applies the non-nil fields of upd.
	UpdateUser(ctx context.Context, id uuid.UUID, upd UserUpdate) (*User, error)

	// LinkIdentity attaches a provider account to an existing user. It returns
	// ErrIdentityTaken if the provider account is linked elsewhere.
	LinkIdentity(ctx context.Context, identity Identity) error
	// IdentitiesForUser lists a user's linked providers.
	IdentitiesForUser(ctx context.Context, userID uuid.UUID) ([]Identity, error)

	// CreateRefreshToken records an issued token.
	CreateRefreshToken(ctx context.Context, token RefreshToken) error
	// RefreshTokenByHash returns a token by its hash, or ErrNotFound. Revoked
	// and expired tokens are returned too, so callers can detect reuse.
	RefreshTokenByHash(ctx context.Context, hash []byte) (*RefreshToken, error)
	// RevokeRefreshToken marks a token revoked. replacedBy records the token
	// that superseded it during rotation, and may be nil.
	RevokeRefreshToken(ctx context.Context, id uuid.UUID, replacedBy *uuid.UUID, at time.Time) error
	// RevokeUserRefreshTokens revokes every live token for a user and returns
	// how many were revoked.
	RevokeUserRefreshTokens(ctx context.Context, userID uuid.UUID, at time.Time) (int64, error)
	// DeleteExpiredRefreshTokens removes tokens that expired before the cutoff.
	DeleteExpiredRefreshTokens(ctx context.Context, before time.Time) (int64, error)
}
