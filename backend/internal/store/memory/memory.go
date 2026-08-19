// Package memory implements store.Store in process. It exists so the auth
// system can be tested without a database; it mirrors the PostgreSQL
// implementation's semantics, including case-insensitive email uniqueness.
package memory

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// Store is an in-memory store.Store.
type Store struct {
	mu         sync.RWMutex
	users      map[uuid.UUID]*store.User
	identities map[identityKey]*store.Identity
	tokens     map[uuid.UUID]*store.RefreshToken
	projects   map[uuid.UUID]*store.Project
	// stars is the set of (project, user) pairs, matching the composite
	// primary key of the project_stars table: a user stars a project once.
	stars map[starKey]time.Time
	// modes are keyed by project and kept in the order they were written, the
	// way the SQL implementation orders them by position.
	modes    map[uuid.UUID][]*store.Mode
	gearsets map[uuid.UUID]*store.Gearset
	// versions are a project's saves, oldest first, the way the SQL
	// implementation keeps a row per save.
	versions map[uuid.UUID][]store.ProjectVersion
	// lastTick keeps generated timestamps strictly increasing; see tick.
	lastTick time.Time
}

type identityKey struct {
	provider       store.Provider
	providerUserID string
}

type starKey struct {
	projectID uuid.UUID
	userID    uuid.UUID
}

// New returns an empty Store.
func New() *Store {
	return &Store{
		users:      map[uuid.UUID]*store.User{},
		identities: map[identityKey]*store.Identity{},
		tokens:     map[uuid.UUID]*store.RefreshToken{},
		projects:   map[uuid.UUID]*store.Project{},
		stars:      map[starKey]time.Time{},
		modes:      map[uuid.UUID][]*store.Mode{},
		gearsets:   map[uuid.UUID]*store.Gearset{},
		versions:   map[uuid.UUID][]store.ProjectVersion{},
	}
}

var _ store.Store = (*Store)(nil)

// CreateUser implements store.Store.
func (s *Store) CreateUser(_ context.Context, in store.NewUser) (*store.User, error) {
	if in.PasswordHash == nil && in.Identity == nil {
		return nil, errors.New("memory: user needs a password or an identity")
	}
	if in.PasswordHash != nil && in.Email == nil {
		return nil, errors.New("memory: password account needs an email")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if in.Email != nil {
		if _, ok := s.findByEmailLocked(*in.Email); ok {
			return nil, store.ErrEmailTaken
		}
	}
	if in.Identity != nil {
		key := identityKey{in.Identity.Provider, in.Identity.ProviderUserID}
		if _, ok := s.identities[key]; ok {
			return nil, store.ErrIdentityTaken
		}
	}
	if in.Username != nil {
		if _, ok := s.findByUsernameLocked(*in.Username); ok {
			return nil, store.ErrUsernameTaken
		}
	}

	roles := in.Roles
	if len(roles) == 0 {
		roles = []string{"user"}
	}
	now := time.Now().UTC()
	user := &store.User{
		ID:           uuid.New(),
		Username:     clone(in.Username),
		Email:        clone(in.Email),
		PasswordHash: clone(in.PasswordHash),
		DisplayName:  in.DisplayName,
		AvatarURL:    clone(in.AvatarURL),
		Roles:        append([]string(nil), roles...),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.users[user.ID] = user

	if in.Identity != nil {
		s.identities[identityKey{in.Identity.Provider, in.Identity.ProviderUserID}] = &store.Identity{
			UserID:         user.ID,
			Provider:       in.Identity.Provider,
			ProviderUserID: in.Identity.ProviderUserID,
			CreatedAt:      now,
		}
	}
	return copyUser(user), nil
}

// UserByID implements store.Store.
func (s *Store) UserByID(_ context.Context, id uuid.UUID) (*store.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, ok := s.users[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	return copyUser(user), nil
}

// UserByEmail implements store.Store.
func (s *Store) UserByEmail(_ context.Context, email string) (*store.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, ok := s.findByEmailLocked(email)
	if !ok {
		return nil, store.ErrNotFound
	}
	return copyUser(user), nil
}

// UserByIdentity implements store.Store.
func (s *Store) UserByIdentity(_ context.Context, provider store.Provider, providerUserID string) (*store.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	identity, ok := s.identities[identityKey{provider, providerUserID}]
	if !ok {
		return nil, store.ErrNotFound
	}
	user, ok := s.users[identity.UserID]
	if !ok {
		return nil, store.ErrNotFound
	}
	return copyUser(user), nil
}

// UpdateUser implements store.Store.
func (s *Store) UpdateUser(_ context.Context, id uuid.UUID, upd store.UserUpdate) (*store.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, ok := s.users[id]
	if !ok {
		return nil, store.ErrNotFound
	}
	if upd.Username != nil {
		if held, taken := s.findByUsernameLocked(*upd.Username); taken && held.ID != id {
			return nil, store.ErrUsernameTaken
		}
		user.Username = clone(upd.Username)
	}
	if upd.DisplayName != nil {
		user.DisplayName = *upd.DisplayName
	}
	if upd.AvatarURL != nil {
		user.AvatarURL = clone(upd.AvatarURL)
	}
	user.UpdatedAt = time.Now().UTC()
	return copyUser(user), nil
}

// LinkIdentity implements store.Store.
func (s *Store) LinkIdentity(_ context.Context, identity store.Identity) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := identityKey{identity.Provider, identity.ProviderUserID}
	if _, ok := s.identities[key]; ok {
		return store.ErrIdentityTaken
	}
	for _, existing := range s.identities {
		if existing.UserID == identity.UserID && existing.Provider == identity.Provider {
			return store.ErrIdentityTaken
		}
	}
	stored := identity
	stored.CreatedAt = time.Now().UTC()
	s.identities[key] = &stored
	return nil
}

// IdentitiesForUser implements store.Store.
func (s *Store) IdentitiesForUser(_ context.Context, userID uuid.UUID) ([]store.Identity, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []store.Identity
	for _, identity := range s.identities {
		if identity.UserID == userID {
			out = append(out, *identity)
		}
	}
	return out, nil
}

// CreateRefreshToken implements store.Store.
func (s *Store) CreateRefreshToken(_ context.Context, token store.RefreshToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	stored := token
	s.tokens[token.ID] = &stored
	return nil
}

// RefreshTokenByHash implements store.Store.
func (s *Store) RefreshTokenByHash(_ context.Context, hash []byte) (*store.RefreshToken, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, token := range s.tokens {
		if string(token.TokenHash) == string(hash) {
			copied := *token
			return &copied, nil
		}
	}
	return nil, store.ErrNotFound
}

// RevokeRefreshToken implements store.Store.
func (s *Store) RevokeRefreshToken(_ context.Context, id uuid.UUID, replacedBy *uuid.UUID, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	token, ok := s.tokens[id]
	if !ok {
		return store.ErrNotFound
	}
	if token.RevokedAt == nil {
		revokedAt := at
		token.RevokedAt = &revokedAt
	}
	if replacedBy != nil {
		token.ReplacedBy = replacedBy
	}
	return nil
}

// RevokeUserRefreshTokens implements store.Store.
func (s *Store) RevokeUserRefreshTokens(_ context.Context, userID uuid.UUID, at time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var n int64
	for _, token := range s.tokens {
		if token.UserID == userID && token.RevokedAt == nil {
			revokedAt := at
			token.RevokedAt = &revokedAt
			n++
		}
	}
	return n, nil
}

// DeleteExpiredRefreshTokens implements store.Store.
func (s *Store) DeleteExpiredRefreshTokens(_ context.Context, before time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var n int64
	for id, token := range s.tokens {
		if token.ExpiresAt.Before(before) {
			delete(s.tokens, id)
			n++
		}
	}
	return n, nil
}

// UsersByID implements store.Store.
func (s *Store) UsersByID(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]store.User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	found := make(map[uuid.UUID]store.User, len(ids))
	for _, id := range ids {
		if user, ok := s.users[id]; ok {
			found[id] = *copyUser(user)
		}
	}
	return found, nil
}

// findByUsernameLocked matches the way the database does: folded, so one name
// belongs to one account however it is capitalized.
func (s *Store) findByUsernameLocked(username string) (*store.User, bool) {
	for _, user := range s.users {
		if user.Username != nil && strings.EqualFold(*user.Username, username) {
			return user, true
		}
	}
	return nil, false
}

func (s *Store) findByEmailLocked(email string) (*store.User, bool) {
	for _, user := range s.users {
		if user.Email != nil && strings.EqualFold(*user.Email, email) {
			return user, true
		}
	}
	return nil, false
}

func copyUser(u *store.User) *store.User {
	copied := *u
	copied.Username = clone(u.Username)
	copied.Email = clone(u.Email)
	copied.PasswordHash = clone(u.PasswordHash)
	copied.AvatarURL = clone(u.AvatarURL)
	copied.Roles = append([]string(nil), u.Roles...)
	return &copied
}

func clone(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}
