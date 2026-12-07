package identity

import (
	"encoding/base64"
	"fmt"
	"testing"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

func TestVerifyPasswordSupportsLaravelBcrypt(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("valid-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword("valid-password", string(hash), "bcrypt") {
		t.Fatal("valid bcrypt password was rejected")
	}
	if verifyPassword("invalid-password", string(hash), "bcrypt") {
		t.Fatal("invalid bcrypt password was accepted")
	}
}

func TestVerifyPasswordSupportsPHPArgon2ID(t *testing.T) {
	password := "valid-password"
	salt := []byte("0123456789abcdef")
	hash := argon2.IDKey([]byte(password), salt, 2, 32*1024, 1, 32)
	encoded := fmt.Sprintf("$argon2id$v=19$m=32768,t=2,p=1$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash))
	if !verifyPassword(password, encoded, "argon2id") {
		t.Fatal("valid argon2id password was rejected")
	}
	if verifyPassword("invalid-password", encoded, "argon2id") {
		t.Fatal("invalid argon2id password was accepted")
	}
}

func TestParseArgon2IDRejectsUnsafeOrMalformedValues(t *testing.T) {
	for _, value := range []string{"", "$argon2i$v=19$m=1,t=1,p=1$bad$bad", "$argon2id$v=19$m=0,t=0,p=0$bad$bad"} {
		if verifyArgon2ID("password", value) {
			t.Fatalf("malformed hash was accepted: %q", value)
		}
	}
}
