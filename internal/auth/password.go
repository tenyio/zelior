package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"strings"

	"golang.org/x/crypto/argon2"
)

const hashPrefix = "$argon2id$v=19$m=65536,t=3,p=2$"

// HashPassword encodes a password using the same Argon2id format used by login.
func HashPassword(password string) string {
	var salt [16]byte
	rand.Read(salt[:])
	key := argon2.IDKey([]byte(password), salt[:], 3, 64*1024, 2, 32)
	return hashPrefix + base64.RawStdEncoding.EncodeToString(salt[:]) + "$" + base64.RawStdEncoding.EncodeToString(key)
}

func (a Account) MatchesPassword(password string) bool {
	return passwordMatches(a.PasswordHash, password)
}

func passwordMatches(encoded, password string) bool {
	value, ok := strings.CutPrefix(encoded, hashPrefix)
	if !ok {
		return false
	}
	saltText, keyText, ok := strings.Cut(value, "$")
	if !ok {
		return false
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(saltText)
	key, keyErr := base64.RawStdEncoding.DecodeString(keyText)
	if saltErr != nil || keyErr != nil || len(salt) != 16 || len(key) != 32 {
		return false
	}
	candidate := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	return subtle.ConstantTimeCompare(key, candidate) == 1
}
