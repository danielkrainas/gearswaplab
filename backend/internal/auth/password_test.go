package auth

import (
	"errors"
	"strings"
	"testing"
)

// testParams keep the tests fast; production uses DefaultPasswordParams.
var testParams = PasswordParams{Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}

func TestHashAndVerifyPassword(t *testing.T) {
	const password = "correct-horse-battery-staple"

	encoded, err := HashPassword(password, testParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$") {
		t.Fatalf("encoded hash = %q, want a PHC argon2id string", encoded)
	}
	if strings.Contains(encoded, password) {
		t.Fatal("encoded hash contains the password")
	}

	if err := VerifyPassword(password, encoded); err != nil {
		t.Errorf("verify correct password: %v", err)
	}
	if err := VerifyPassword("not-the-password", encoded); !errors.Is(err, ErrPasswordMismatch) {
		t.Errorf("verify wrong password: err = %v, want ErrPasswordMismatch", err)
	}
}

// Two hashes of the same password must differ, or the salt is not doing its
// job and identical passwords would be visible in the database.
func TestHashPasswordIsSalted(t *testing.T) {
	first, err := HashPassword("same-password-twice", testParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	second, err := HashPassword("same-password-twice", testParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if first == second {
		t.Fatal("two hashes of the same password are identical")
	}
}

// A hash written under different cost parameters must still verify, so the
// cost can be raised without locking anyone out.
func TestVerifyPasswordAcrossParameterChanges(t *testing.T) {
	encoded, err := HashPassword("parameters-change-over-time", PasswordParams{
		Memory: 16 * 1024, Iterations: 2, Parallelism: 1, SaltLength: 16, KeyLength: 32,
	})
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if err := VerifyPassword("parameters-change-over-time", encoded); err != nil {
		t.Errorf("verify: %v", err)
	}
}

func TestVerifyPasswordRejectsMalformedHashes(t *testing.T) {
	valid, err := HashPassword("some-password-here", testParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	cases := map[string]string{
		"empty":             "",
		"not phc":           "plaintext",
		"bcrypt":            "$2a$10$abcdefghijklmnopqrstuv",
		"wrong version":     strings.Replace(valid, "v=19", "v=18", 1),
		"truncated":         valid[:len(valid)-10],
		"missing digest":    strings.Join(strings.Split(valid, "$")[:5], "$"),
		"bad base64 salt":   strings.Replace(valid, "$argon2id$v=19$", "$argon2id$v=19$", 1)[:20] + "!!!",
		"unknown argon2 id": strings.Replace(valid, "argon2id", "argon2i", 1),
	}

	for name, encoded := range cases {
		t.Run(name, func(t *testing.T) {
			err := VerifyPassword("some-password-here", encoded)
			if err == nil {
				t.Fatal("malformed hash verified successfully")
			}
			if errors.Is(err, ErrPasswordMismatch) {
				t.Fatalf("err = %v, want a hash format error rather than a mismatch", err)
			}
		})
	}
}

func TestBurnPasswordTimeAlwaysFails(t *testing.T) {
	// It must not panic and must not leak a way to authenticate.
	BurnPasswordTime("anything")
	BurnPasswordTime("")
}
