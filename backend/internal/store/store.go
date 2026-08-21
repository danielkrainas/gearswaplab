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
	// ErrNameTaken is returned when a name is already used by another record
	// in the same scope.
	ErrNameTaken = errors.New("store: name already used")
	// ErrUsernameTaken is returned when a username belongs to another account.
	ErrUsernameTaken = errors.New("store: username already taken")
)

// Provider names an identity provider.
type Provider string

// ProviderDiscord is the only provider today.
const ProviderDiscord Provider = "discord"

// User is an account. Email and PasswordHash are optional because an account
// created through an identity provider may have neither.
type User struct {
	ID uuid.UUID
	// Username is what other people see this account called, and belongs to
	// one account across the whole service. It is optional because accounts
	// made before it existed, and accounts that arrive through an identity
	// provider, have not chosen one yet.
	Username     *string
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
	Username     *string
	Email        *string
	PasswordHash *string
	DisplayName  string
	AvatarURL    *string
	Roles        []string
	Identity     *Identity
}

// UserUpdate carries the profile fields that can be written after an account
// exists: the two an identity provider refreshes on sign-in, and the username
// its owner chooses. Nil fields are left alone.
type UserUpdate struct {
	Username    *string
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
	ID          uuid.UUID
	OwnerID     uuid.UUID
	Name        string
	Description *string
	Job         *string
	// Tags are what the project is about, in the author's words. Order is the
	// author's too, and is kept.
	Tags         []string
	Visibility   Visibility
	Framework    FrameworkRef
	ForkedFromID *uuid.UUID
	// ForkedFromVersion is which version of the source was copied, on a
	// project that is a fork. It stays true after the source moves on, or is
	// deleted: it says what was taken, not what exists now.
	ForkedFromVersion *int
	// Version is what number save the project is on. It starts at one and is
	// moved by RecordProjectVersion rather than by writing the project, since
	// a save is a thing that happened rather than a field someone sets.
	Version int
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
	OwnerID     uuid.UUID
	Name        string
	Description *string
	Job         *string
	Tags        []string
	Visibility  Visibility
	Framework   FrameworkRef
	// ForkedFromID and ForkedFromVersion are set together, on a fork: which
	// project it was taken from, and which of its versions.
	ForkedFromID      *uuid.UUID
	ForkedFromVersion *int
	Tree              map[string]any
}

// ProjectVersion is one save of a project: which number it was, what the
// author said about it, and when it happened.
type ProjectVersion struct {
	Version   int
	Reason    *string
	CreatedAt time.Time
}

// ProjectUpdate carries the fields a caller asked to change. Nil fields are
// left alone.
type ProjectUpdate struct {
	Name        *string
	Description *string
	Job         *string
	// Tags replaces the whole list when it is set, since a list is edited as
	// a list: an empty one clears them, and nil leaves them alone.
	Tags       *[]string
	Visibility *Visibility
	Framework  *FrameworkRef
	Tree       map[string]any
}

// ProjectCursor is the position of a keyset page, taken from the last row of
// the previous page. Stars is set only on a page ranked by them.
type ProjectCursor struct {
	UpdatedAt time.Time
	ID        uuid.UUID
	Stars     *int
}

// ProjectSort is the order a listing walks in.
type ProjectSort string

// Project orderings.
const (
	// SortRecent is most recently updated first, which is what a list of
	// things being worked on wants.
	SortRecent ProjectSort = "recent"
	// SortStars is most starred first, which is what browsing for something
	// worth reading wants. Projects on the same number of stars fall back to
	// the recent order, so the ranking is total and pages cannot repeat a row.
	SortStars ProjectSort = "stars"
)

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
	// Tag narrows to projects carrying this tag, matched the way people
	// remember tags rather than the way they typed them: folded.
	Tag *string
	// Sort is the order to walk in. The zero value is SortRecent.
	Sort ProjectSort
	// Limit is the maximum number of rows to return.
	Limit int
	// Cursor continues a previous page.
	Cursor *ProjectCursor
	// IncludeTree loads the composition tree. List views leave it off.
	IncludeTree bool
}

// ModeKind distinguishes the framework's two kinds of mode: one flipped
// between true and false, and one that steps through values of its own.
type ModeKind string

// Mode kinds.
const (
	// ModeKindBoolean is the two-state mode. Its values are true and false,
	// which belong to the framework rather than to the project, so it carries
	// none of its own.
	ModeKindBoolean ModeKind = "boolean"
	// ModeKindCycle steps through the values the project gave it, in order.
	ModeKindCycle ModeKind = "cycle"
)

// Valid reports whether k is a known kind.
func (k ModeKind) Valid() bool {
	return k == ModeKindBoolean || k == ModeKindCycle
}

// Mode is one runtime value a player cycles in game, which the composition
// tree branches on by name. Values is empty for a boolean mode; InitialValue
// is one of Values for a cycle, or "true"/"false" for a boolean.
type Mode struct {
	ID          uuid.UUID
	ProjectID   uuid.UUID
	Name        string
	Description *string
	Kind        ModeKind
	Values      []string
	// InitialValue is where the mode starts.
	InitialValue *string
	// Shortcut is the key the framework binds to toggling this mode.
	Shortcut *string
	// GearsetMappings is the gear each value wears, keyed by the value.
	GearsetMappings map[string]string
	CreatedAt       time.Time
}

// NewMode describes a mode to store. Modes are written as a whole list, so
// there is no update form: the list sent becomes the list stored.
type NewMode struct {
	Name            string
	Description     *string
	Kind            ModeKind
	Values          []string
	InitialValue    *string
	Shortcut        *string
	GearsetMappings map[string]string
}

// GearsetScope says where a named gearset lives, and so where its name is
// looked up from the composition tree.
type GearsetScope string

// Gearset scopes.
const (
	GearsetScopeProject GearsetScope = "project"
	GearsetScopeLibrary GearsetScope = "library"
)

// Gearset is a named set of equipment, either job-scoped or in the owner's
// account-wide library. Gear is what the set is — a gear expression, stored
// as an opaque JSON document the way a project's tree is, because its shape
// belongs to the framework target rather than to this layer. The plain case
// is a slot map wrapped in the node that means "these slots"; a set that
// carries its own conditions or overlays holds those too.
type Gearset struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	// ProjectID is set for a job-scoped gearset and nil for a library one.
	ProjectID   *uuid.UUID
	Name        string
	Description *string
	Tags        []string
	Gear        map[string]any
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Scope reports which scope the gearset belongs to.
func (g *Gearset) Scope() GearsetScope {
	if g != nil && g.ProjectID != nil {
		return GearsetScopeProject
	}
	return GearsetScopeLibrary
}

// NewGearset describes a gearset to create.
type NewGearset struct {
	OwnerID uuid.UUID
	// ProjectID nil creates a library gearset.
	ProjectID   *uuid.UUID
	Name        string
	Description *string
	Tags        []string
	Gear        map[string]any
}

// GearsetUpdate is a gearset's new state. Unlike the partial updates
// elsewhere, every field is written: a gearset is edited as a whole set, so a
// nil Description clears it rather than leaving it alone. Scope and owner are
// absent because a gearset does not move.
type GearsetUpdate struct {
	Name        string
	Description *string
	Tags        []string
	Gear        map[string]any
}

// GearsetCursor is the position of a keyset page of library gearsets.
type GearsetCursor struct {
	UpdatedAt time.Time
	ID        uuid.UUID
}

// GearsetQuery selects a page of one owner's library gearsets.
type GearsetQuery struct {
	OwnerID uuid.UUID
	// Tag narrows to gearsets carrying this tag.
	Tag    *string
	Limit  int
	Cursor *GearsetCursor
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
	// UsersByID returns the users with the given ids, keyed by id. Ids that
	// match no account are absent rather than present and empty, and asking
	// for none is not an error.
	UsersByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]User, error)
	// UserByEmail matches case-insensitively, or returns ErrNotFound.
	UserByEmail(ctx context.Context, email string) (*User, error)
	// UserByIdentity returns the user linked to a provider account, or
	// ErrNotFound.
	UserByIdentity(ctx context.Context, provider Provider, providerUserID string) (*User, error)
	// UpdateUser applies the non-nil fields of upd. It returns ErrUsernameTaken
	// if the username belongs to another account, and ErrNotFound if the
	// account does not exist.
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
	// ProjectsByID returns the projects with the given ids, keyed by id and
	// without their trees. Ids that match nothing are absent rather than
	// present and empty, and asking for none is not an error. Like
	// ProjectByID it applies no visibility rules.
	ProjectsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Project, error)
	// ListProjects returns a page of projects the viewer may see, most
	// recently updated first.
	ListProjects(ctx context.Context, query ProjectQuery) ([]Project, error)
	// UpdateProject applies the non-nil fields of upd and returns the result,
	// or ErrNotFound.
	UpdateProject(ctx context.Context, id uuid.UUID, upd ProjectUpdate) (*Project, error)
	// DeleteProject removes a project, or returns ErrNotFound.
	DeleteProject(ctx context.Context, id uuid.UUID) error

	// RecordProjectVersion moves a project to its next version and records the
	// save, with whatever the author said about it. The two happen together,
	// so the number on the project and the row that explains it cannot
	// disagree. It returns ErrNotFound if the project does not exist.
	RecordProjectVersion(ctx context.Context, projectID uuid.UUID, reason *string) (*ProjectVersion, error)
	// ProjectVersions returns a project's saves, newest first.
	ProjectVersions(ctx context.Context, projectID uuid.UUID) ([]ProjectVersion, error)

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

	// ProjectModes returns a project's modes in the order they were stored.
	ProjectModes(ctx context.Context, projectID uuid.UUID) ([]Mode, error)
	// ReplaceProjectModes makes modes the project's whole mode list, in the
	// order given, and returns what was stored. It returns ErrNameTaken if two
	// modes in the list share a name or a shortcut.
	ReplaceProjectModes(ctx context.Context, projectID uuid.UUID, modes []NewMode) ([]Mode, error)

	// CreateGearset inserts a gearset, or returns ErrNameTaken if its scope
	// already holds that name.
	CreateGearset(ctx context.Context, in NewGearset) (*Gearset, error)
	// GearsetByID returns a gearset, or ErrNotFound. It applies no visibility
	// rules; the caller decides who may see it.
	GearsetByID(ctx context.Context, id uuid.UUID) (*Gearset, error)
	// ProjectGearsets returns a project's job-scoped gearsets, by name.
	ProjectGearsets(ctx context.Context, projectID uuid.UUID) ([]Gearset, error)
	// ListLibraryGearsets returns a page of one owner's library gearsets, most
	// recently updated first.
	ListLibraryGearsets(ctx context.Context, query GearsetQuery) ([]Gearset, error)
	// UpdateGearset writes a gearset's new state, or returns ErrNotFound. It
	// returns ErrNameTaken if the new name is already used in its scope.
	UpdateGearset(ctx context.Context, id uuid.UUID, upd GearsetUpdate) (*Gearset, error)
	// DeleteGearset removes a gearset, or returns ErrNotFound.
	DeleteGearset(ctx context.Context, id uuid.UUID) error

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
