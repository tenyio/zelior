package system

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
)

// Keep the v1 prefix and derivation labels stable across restarts and upgrades.
const derivedPrefix = "derived-v1:"

type credentialVault struct {
	aead cipher.AEAD
}

func deriveVault(applicationSecret []byte, info string) (credentialVault, error) {
	raw, err := hkdf.Key(sha256.New, applicationSecret, nil, info, 32)
	if err != nil {
		return credentialVault{}, err
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return credentialVault{}, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return credentialVault{aead: aead}, err
}

func (s *ObjectStore) ConfigureCredentials(applicationSecret []byte) error {
	if len(applicationSecret) < 32 {
		return ErrStorageKey
	}
	policies, err := deriveVault(applicationSecret, "zelior/s3-credentials/v1")
	if err != nil {
		return err
	}
	notifications, err := deriveVault(applicationSecret, "zelior/notifier-credentials/v1")
	if err != nil {
		return err
	}
	s.policies, s.notifications = policies, notifications
	return nil
}

func (v credentialVault) available() bool { return v.aead != nil }

func (v credentialVault) seal(context string, value any) (string, error) {
	if !v.available() {
		return "", ErrStorageKey
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sealed := v.aead.Seal(nil, nil, data, []byte(context))
	return derivedPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func (v credentialVault) open(context, raw string, target any) error {
	if raw == "" {
		return nil
	}
	encoded, ok := strings.CutPrefix(raw, derivedPrefix)
	if !ok || !v.available() {
		return ErrStorageKey
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return ErrStorageKey
	}
	plain, err := v.aead.Open(nil, nil, data, []byte(context))
	if err != nil || json.Unmarshal(plain, target) != nil {
		return ErrStorageKey
	}
	return nil
}
