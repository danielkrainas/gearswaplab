// Package postgres implements store.Store on PostgreSQL with pgx.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/danielkrainas/gearswaplab/backend/internal/store"
)

// Store is a PostgreSQL-backed store.Store.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a Store over the given pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

var _ store.Store = (*Store)(nil)

const userColumns = `id, username, email, password_hash, display_name, avatar_url, roles, created_at, updated_at`

// CreateUser inserts the user and its optional identity in one transaction, so
// an account never exists without the credential that created it.
func (s *Store) CreateUser(ctx context.Context, in store.NewUser) (*store.User, error) {
	if in.PasswordHash == nil && in.Identity == nil {
		return nil, errors.New("postgres: user needs a password or an identity")
	}
	if in.PasswordHash != nil && in.Email == nil {
		return nil, errors.New("postgres: password account needs an email")
	}

	roles := in.Roles
	if len(roles) == 0 {
		roles = []string{"user"}
	}
	id := uuid.New()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
		INSERT INTO users (id, username, email, password_hash, display_name, avatar_url, roles)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+userColumns,
		id, in.Username, in.Email, in.PasswordHash, in.DisplayName, in.AvatarURL, roles)

	user, err := scanUser(row)
	if err != nil {
		if isUniqueViolation(err, "users_email_lower_key") {
			return nil, store.ErrEmailTaken
		}
		if isUniqueViolation(err, "users_username_lower_key") {
			return nil, store.ErrUsernameTaken
		}
		return nil, fmt.Errorf("postgres: insert user: %w", err)
	}

	if in.Identity != nil {
		_, err := tx.Exec(ctx, `
			INSERT INTO user_identities (user_id, provider, provider_user_id)
			VALUES ($1, $2, $3)`,
			user.ID, in.Identity.Provider, in.Identity.ProviderUserID)
		if err != nil {
			if isUniqueViolation(err, "") {
				return nil, store.ErrIdentityTaken
			}
			return nil, fmt.Errorf("postgres: insert identity: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("postgres: commit: %w", err)
	}
	return user, nil
}

// UserByID implements store.Store.
func (s *Store) UserByID(ctx context.Context, id uuid.UUID) (*store.User, error) {
	return s.queryUser(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id)
}

// UserByEmail implements store.Store.
func (s *Store) UserByEmail(ctx context.Context, email string) (*store.User, error) {
	return s.queryUser(ctx, `SELECT `+userColumns+` FROM users WHERE lower(email) = lower($1)`, email)
}

// UserByIdentity implements store.Store.
func (s *Store) UserByIdentity(ctx context.Context, provider store.Provider, providerUserID string) (*store.User, error) {
	return s.queryUser(ctx, `
		SELECT `+prefixColumns("u")+`
		FROM users u
		JOIN user_identities i ON i.user_id = u.id
		WHERE i.provider = $1 AND i.provider_user_id = $2`,
		provider, providerUserID)
}

// UpdateUser implements store.Store.
func (s *Store) UpdateUser(ctx context.Context, id uuid.UUID, upd store.UserUpdate) (*store.User, error) {
	user, err := s.queryUser(ctx, `
		UPDATE users SET
			username     = COALESCE($2, username),
			display_name = COALESCE($3, display_name),
			avatar_url   = COALESCE($4, avatar_url),
			updated_at   = now()
		WHERE id = $1
		RETURNING `+userColumns,
		id, upd.Username, upd.DisplayName, upd.AvatarURL)
	if isUniqueViolation(err, "users_username_lower_key") {
		return nil, store.ErrUsernameTaken
	}
	return user, err
}

// UsersByID implements store.Store.
func (s *Store) UsersByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]store.User, error) {
	found := make(map[uuid.UUID]store.User, len(ids))
	if len(ids) == 0 {
		return found, nil
	}

	rows, err := s.pool.Query(ctx, `SELECT `+userColumns+` FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("postgres: query users: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("postgres: scan user: %w", err)
		}
		found[user.ID] = *user
	}
	return found, rows.Err()
}

// LinkIdentity implements store.Store.
func (s *Store) LinkIdentity(ctx context.Context, identity store.Identity) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO user_identities (user_id, provider, provider_user_id)
		VALUES ($1, $2, $3)`,
		identity.UserID, identity.Provider, identity.ProviderUserID)
	if err != nil {
		if isUniqueViolation(err, "") {
			return store.ErrIdentityTaken
		}
		return fmt.Errorf("postgres: link identity: %w", err)
	}
	return nil
}

// IdentitiesForUser implements store.Store.
func (s *Store) IdentitiesForUser(ctx context.Context, userID uuid.UUID) ([]store.Identity, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT user_id, provider, provider_user_id, created_at
		FROM user_identities
		WHERE user_id = $1
		ORDER BY created_at`, userID)
	if err != nil {
		return nil, fmt.Errorf("postgres: query identities: %w", err)
	}
	defer rows.Close()

	var out []store.Identity
	for rows.Next() {
		var i store.Identity
		if err := rows.Scan(&i.UserID, &i.Provider, &i.ProviderUserID, &i.CreatedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan identity: %w", err)
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// CreateRefreshToken implements store.Store.
func (s *Store) CreateRefreshToken(ctx context.Context, token store.RefreshToken) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at, user_agent)
		VALUES ($1, $2, $3, $4, $5)`,
		token.ID, token.UserID, token.TokenHash, token.ExpiresAt, token.UserAgent)
	if err != nil {
		return fmt.Errorf("postgres: insert refresh token: %w", err)
	}
	return nil
}

// RefreshTokenByHash implements store.Store.
func (s *Store) RefreshTokenByHash(ctx context.Context, hash []byte) (*store.RefreshToken, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, user_id, token_hash, expires_at, revoked_at, replaced_by, user_agent, created_at
		FROM refresh_tokens
		WHERE token_hash = $1`, hash)

	var t store.RefreshToken
	err := row.Scan(&t.ID, &t.UserID, &t.TokenHash, &t.ExpiresAt, &t.RevokedAt,
		&t.ReplacedBy, &t.UserAgent, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: scan refresh token: %w", err)
	}
	return &t, nil
}

// RevokeRefreshToken implements store.Store.
func (s *Store) RevokeRefreshToken(ctx context.Context, id uuid.UUID, replacedBy *uuid.UUID, at time.Time) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = COALESCE(revoked_at, $2), replaced_by = COALESCE($3, replaced_by)
		WHERE id = $1`, id, at, replacedBy)
	if err != nil {
		return fmt.Errorf("postgres: revoke refresh token: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

// RevokeUserRefreshTokens implements store.Store.
func (s *Store) RevokeUserRefreshTokens(ctx context.Context, userID uuid.UUID, at time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE refresh_tokens SET revoked_at = $2
		WHERE user_id = $1 AND revoked_at IS NULL`, userID, at)
	if err != nil {
		return 0, fmt.Errorf("postgres: revoke user refresh tokens: %w", err)
	}
	return tag.RowsAffected(), nil
}

// DeleteExpiredRefreshTokens implements store.Store.
func (s *Store) DeleteExpiredRefreshTokens(ctx context.Context, before time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM refresh_tokens WHERE expires_at < $1`, before)
	if err != nil {
		return 0, fmt.Errorf("postgres: delete expired refresh tokens: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (s *Store) queryUser(ctx context.Context, sql string, args ...any) (*store.User, error) {
	user, err := scanUser(s.pool.QueryRow(ctx, sql, args...))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: scan user: %w", err)
	}
	return user, nil
}

func scanUser(row pgx.Row) (*store.User, error) {
	var u store.User
	err := row.Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.DisplayName, &u.AvatarURL,
		&u.Roles, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// prefixColumns qualifies userColumns with a table alias.
func prefixColumns(alias string) string {
	return alias + ".id, " + alias + ".username, " + alias + ".email, " +
		alias + ".password_hash, " + alias + ".display_name, " + alias + ".avatar_url, " +
		alias + ".roles, " + alias + ".created_at, " + alias + ".updated_at"
}

// isUniqueViolation reports whether err is a unique constraint violation,
// optionally on a specific constraint.
func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return false
	}
	return constraint == "" || pgErr.ConstraintName == constraint
}

// isForeignKeyViolation reports whether err is a row referring to something
// that is not there — for a write keyed on an id, that the id does not exist.
func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}
