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

// Visibility controls who can read a project.
type Visibility string

// Visibility values.
const (
	VisibilityPrivate Visibility = "private"
	VisibilityPublic  Visibility = "public"
)

// Valid reports whether v is a known visibility.
func (v Visibility) Valid() bool {
	return v == VisibilityPrivate || v == VisibilityPublic
}

// FrameworkRef pins a project to a code generation target.
type FrameworkRef struct {
	ID      string
	Version string
}

// Project is one complete GearSwap configuration — one generated Lua file.
// Tree is the composition tree, stored and returned as an opaque JSON
// document; its shape belongs to the framework target, not to this layer.
type Project struct {
	ID           uuid.UUID
	OwnerID      uuid.UUID
	Name         string
	Description  *string
	Job          *string
	Visibility   Visibility
	Framework    FrameworkRef
	ForkedFromID *uuid.UUID
	// StarCount is how many users have starred the project. It is derived
	// from the stars themselves, so it is read-only here: change it by
	// setting a star, not by writing the project.
	StarCount int
	Tree      map[string]any
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewProject describes a project to create.
type NewProject struct {
	OwnerID      uuid.UUID
	Name         string
	Description  *string
	Job          *string
	Visibility   Visibility
	Framework    FrameworkRef
	ForkedFromID *uuid.UUID
	Tree         map[string]any
}

// ProjectUpdate carries the fields a caller asked to change. Nil fields are
// left alone.
type ProjectUpdate struct {
	Name        *string
	Description *string
	Job         *string
	Visibility  *Visibility
	Framework   *FrameworkRef
	Tree        map[string]any
}

// ProjectCursor is the position of a keyset page, taken from the last row of
// the previous page.
type ProjectCursor struct {
	UpdatedAt time.Time
	ID        uuid.UUID
}

// ProjectQuery selects a page of projects.
type ProjectQuery struct {
	// ViewerID is the caller. Their own projects are always visible to them.
	ViewerID uuid.UUID
	// OwnerID restricts to one owner. Combined with ViewerID this still only
	// returns rows the viewer may see.
	OwnerID *uuid.UUID
	// StarredBy restricts to projects this user has starred. Like OwnerID it
	// narrows what ViewerID already allows, rather than widening it.
	StarredBy *uuid.UUID
	// Visibility narrows to one visibility.
	Visibility *Visibility
	// Limit is the maximum number of rows to return.
	Limit int
	// Cursor continues a previous page.
	Cursor *ProjectCursor
	// IncludeTree loads the composition tree. List views leave it off.
	IncludeTree bool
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

	// CreateProject inserts a project.
	CreateProject(ctx context.Context, in NewProject) (*Project, error)
	// ProjectByID returns a project including its tree, or ErrNotFound. It
	// applies no visibility rules; the caller decides who may see it.
	ProjectByID(ctx context.Context, id uuid.UUID) (*Project, error)
	// ListProjects returns a page of projects the viewer may see, most
	// recently updated first.
	ListProjects(ctx context.Context, query ProjectQuery) ([]Project, error)
	// UpdateProject applies the non-nil fields of upd and returns the result,
	// or ErrNotFound.
	UpdateProject(ctx context.Context, id uuid.UUID, upd ProjectUpdate) (*Project, error)
	// DeleteProject removes a project, or returns ErrNotFound.
	DeleteProject(ctx context.Context, id uuid.UUID) error

	// SetProjectStar adds or removes one user's star on a project and returns
	// the project's resulting star count. A user's star counts at most once,
	// so setting a star that is already set — or clearing one that was never
	// there — is not an error and leaves the count alone. It returns
	// ErrNotFound if the project does not exist.
	SetProjectStar(ctx context.Context, projectID, userID uuid.UUID, starred bool) (int, error)
	// StarredProjects reports which of the given projects the user has
	// starred. Ids the user has not starred are absent from the result rather
	// than present and false.
	StarredProjects(ctx context.Context, userID uuid.UUID, projectIDs []uuid.UUID) (map[uuid.UUID]bool, error)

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
