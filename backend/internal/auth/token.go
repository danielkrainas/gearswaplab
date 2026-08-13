package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// The service issues two kinds of token.
//
// The access token is a short-lived signed JWT carrying the user id and roles,
// so ordinary requests are authorized without touching the database. It cannot
// be revoked before it expires, which is why its lifetime is minutes.
//
// The refresh token is opaque random bytes. Only its SHA-256 hash is stored,
// it is rotated on every use, and it is the thing logout revokes.

// Errors returned by token handling.
var (
	// ErrInvalidToken means the token is malformed, expired, or not ours.
	ErrInvalidToken = errors.New("auth: invalid token")
)

// Claims is the access token payload.
type Claims struct {
	jwt.RegisteredClaims
	Roles []string `json:"roles"`
}

// TokenIssuer signs and verifies access tokens, and mints refresh tokens.
type TokenIssuer struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

// TokenIssuerConfig configures a TokenIssuer.
type TokenIssuerConfig struct {
	// Secret signs access tokens. It must be at least 32 bytes.
	Secret []byte
	// Issuer is the `iss` claim.
	Issuer string
	// AccessTTL is how long an access token stays valid.
	AccessTTL time.Duration
	// RefreshTTL is how long a refresh token stays valid.
	RefreshTTL time.Duration
	// Now overrides the clock in tests.
	Now func() time.Time
}

// NewTokenIssuer validates cfg and returns an issuer.
func NewTokenIssuer(cfg TokenIssuerConfig) (*TokenIssuer, error) {
	if len(cfg.Secret) < 32 {
		return nil, errors.New("auth: token secret must be at least 32 bytes")
	}
	if cfg.AccessTTL <= 0 || cfg.RefreshTTL <= 0 {
		return nil, errors.New("auth: token lifetimes must be positive")
	}
	if cfg.Issuer == "" {
		cfg.Issuer = "gearswaplab"
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &TokenIssuer{
		secret:     cfg.Secret,
		issuer:     cfg.Issuer,
		accessTTL:  cfg.AccessTTL,
		refreshTTL: cfg.RefreshTTL,
		now:        cfg.Now,
	}, nil
}

// AccessTTL reports the access token lifetime.
func (t *TokenIssuer) AccessTTL() time.Duration { return t.accessTTL }

// RefreshTTL reports the refresh token lifetime.
func (t *TokenIssuer) RefreshTTL() time.Duration { return t.refreshTTL }

// Now reports the issuer's current time.
func (t *TokenIssuer) Now() time.Time { return t.now() }

// SignAccessToken returns a signed access token for the user.
func (t *TokenIssuer) SignAccessToken(userID uuid.UUID, roles []string) (string, time.Time, error) {
	now := t.now()
	expiresAt := now.Add(t.accessTTL)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			Issuer:    t.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			ID:        uuid.NewString(),
		},
		Roles: roles,
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("auth: sign access token: %w", err)
	}
	return signed, expiresAt, nil
}

// ParseAccessToken verifies a token's signature and claims. The signing method
// is pinned to HS256 so a token cannot talk the parser into accepting `none` or
// an asymmetric algorithm.
func (t *TokenIssuer) ParseAccessToken(token string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(token, &Claims{},
		func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(t.issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(t.now),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidToken, err)
	}

	claims, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, ErrInvalidToken
	}
	if _, err := uuid.Parse(claims.Subject); err != nil {
		return nil, fmt.Errorf("%w: subject is not a user id", ErrInvalidToken)
	}
	return claims, nil
}

// refreshTokenBytes is the entropy of a refresh token.
const refreshTokenBytes = 32

// NewRefreshToken returns a fresh opaque token value and its storage hash.
func NewRefreshToken() (value string, hash []byte, err error) {
	raw := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("auth: read refresh token: %w", err)
	}
	value = base64.RawURLEncoding.EncodeToString(raw)
	return value, HashRefreshToken(value), nil
}

// HashRefreshToken returns the storage hash of a refresh token value. The
// token is high-entropy random data, so a plain SHA-256 is the right tool
// here: there is nothing to brute force, and lookups stay indexable.
func HashRefreshToken(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}
