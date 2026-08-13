package auth

import (
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var tokenSecret = []byte("token-test-secret-at-least-32-bytes")

func newTestIssuer(t *testing.T, now func() time.Time) *TokenIssuer {
	t.Helper()

	issuer, err := NewTokenIssuer(TokenIssuerConfig{
		Secret:     tokenSecret,
		Issuer:     "gearswaplab-test",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: time.Hour,
		Now:        now,
	})
	if err != nil {
		t.Fatalf("new issuer: %v", err)
	}
	return issuer
}

func TestNewTokenIssuerRejectsWeakConfig(t *testing.T) {
	cases := map[string]TokenIssuerConfig{
		"short secret": {Secret: []byte("too-short"), AccessTTL: time.Minute, RefreshTTL: time.Hour},
		"no secret":    {AccessTTL: time.Minute, RefreshTTL: time.Hour},
		"zero ttl":     {Secret: tokenSecret, AccessTTL: 0, RefreshTTL: time.Hour},
	}

	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := NewTokenIssuer(cfg); err == nil {
				t.Fatal("accepted a configuration it should have refused")
			}
		})
	}
}

func TestSignAndParseAccessToken(t *testing.T) {
	issuer := newTestIssuer(t, time.Now)
	userID := uuid.New()

	token, expiresAt, err := issuer.SignAccessToken(userID, []string{"user", "beta"})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if !expiresAt.After(time.Now()) {
		t.Errorf("expires_at = %v, want a future time", expiresAt)
	}

	claims, err := issuer.ParseAccessToken(token)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if claims.Subject != userID.String() {
		t.Errorf("subject = %q, want %q", claims.Subject, userID)
	}
	if len(claims.Roles) != 2 || claims.Roles[0] != "user" {
		t.Errorf("roles = %v, want [user beta]", claims.Roles)
	}
}

func TestParseAccessTokenRejectsExpiredToken(t *testing.T) {
	base := time.Now()
	issuer := newTestIssuer(t, func() time.Time { return base })

	token, _, err := issuer.SignAccessToken(uuid.New(), []string{"user"})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	later := newTestIssuer(t, func() time.Time { return base.Add(16 * time.Minute) })
	if _, err := later.ParseAccessToken(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrInvalidToken", err)
	}
}

func TestParseAccessTokenRejectsForeignSignature(t *testing.T) {
	issuer := newTestIssuer(t, time.Now)
	token, _, err := issuer.SignAccessToken(uuid.New(), []string{"user"})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	other, err := NewTokenIssuer(TokenIssuerConfig{
		Secret:     []byte("a-completely-different-secret-32b!"),
		Issuer:     "gearswaplab-test",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: time.Hour,
	})
	if err != nil {
		t.Fatalf("new issuer: %v", err)
	}
	if _, err := other.ParseAccessToken(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrInvalidToken", err)
	}
}

// The classic JWT attack: hand the parser a token that claims to need no
// signature. Pinning the signing method is what stops it.
func TestParseAccessTokenRejectsAlgNone(t *testing.T) {
	issuer := newTestIssuer(t, time.Now)

	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   uuid.NewString(),
			Issuer:    "gearswaplab-test",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		Roles: []string{"admin"},
	}
	unsigned, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).
		SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("build unsigned token: %v", err)
	}

	if _, err := issuer.ParseAccessToken(unsigned); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrInvalidToken", err)
	}
}

func TestParseAccessTokenRejectsForeignIssuer(t *testing.T) {
	other, err := NewTokenIssuer(TokenIssuerConfig{
		Secret:     tokenSecret,
		Issuer:     "somebody-else",
		AccessTTL:  15 * time.Minute,
		RefreshTTL: time.Hour,
	})
	if err != nil {
		t.Fatalf("new issuer: %v", err)
	}
	token, _, err := other.SignAccessToken(uuid.New(), []string{"user"})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	issuer := newTestIssuer(t, time.Now)
	if _, err := issuer.ParseAccessToken(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrInvalidToken", err)
	}
}

func TestNewRefreshTokenIsUniqueAndHashed(t *testing.T) {
	first, firstHash, err := NewRefreshToken()
	if err != nil {
		t.Fatalf("new refresh token: %v", err)
	}
	second, _, err := NewRefreshToken()
	if err != nil {
		t.Fatalf("new refresh token: %v", err)
	}

	if first == second {
		t.Fatal("two refresh tokens are identical")
	}
	if len(firstHash) != 32 {
		t.Errorf("hash length = %d, want 32", len(firstHash))
	}
	if string(firstHash) == first {
		t.Error("stored hash equals the token value")
	}
	if got := HashRefreshToken(first); string(got) != string(firstHash) {
		t.Error("hashing the same value twice gave different results")
	}
}
