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

// Unprefixed records always use the dedicated key, including legacy credentials.
// A configured key takes precedence for writes but does not replace derived keys on reads.
const derivedPrefix = "derived-v1:"

type credentialVault struct {
	configured, derived cipher.AEAD
}

func newCipher(raw []byte) (cipher.AEAD, error) {
	if len(raw) != 32 {
		return nil, ErrStorageKey
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (s *ObjectStore) ConfigurePolicies(key string, applicationSecret []byte) error {
	var configured cipher.AEAD
	if key != "" {
		raw, err := base64.StdEncoding.DecodeString(key)
		if err != nil {
			return ErrStorageKey
		}
		configured, err = newCipher(raw)
		if err != nil {
			return err
		}
	}
	policies, notifications := credentialVault{configured: configured}, credentialVault{configured: configured}
	if len(applicationSecret) >= 32 {
		for _, item := range []struct {
			vault *credentialVault
			info  string
		}{{&policies, "zelior/s3-credentials/v1"}, {&notifications, "zelior/notifier-credentials/v1"}} {
			raw, err := hkdf.Key(sha256.New, applicationSecret, nil, item.info, 32)
			if err != nil {
				return err
			}
			item.vault.derived, err = newCipher(raw)
			if err != nil {
				return err
			}
		}
	}
	s.policies, s.notifications = policies, notifications
	return nil
}

func (v credentialVault) available() bool { return v.configured != nil || v.derived != nil }

func (v credentialVault) seal(context string, value any) (string, error) {
	vault, prefix := v.configured, ""
	if vault == nil {
		vault, prefix = v.derived, derivedPrefix
	}
	if vault == nil {
		return "", ErrStorageKey
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sealed := vault.Seal(nil, nil, data, []byte(context))
	return prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func (v credentialVault) open(context, raw string, target any) error {
	if raw == "" {
		return nil
	}
	vault := v.configured
	if encoded, ok := strings.CutPrefix(raw, derivedPrefix); ok {
		vault, raw = v.derived, encoded
	}
	if vault == nil {
		return ErrStorageKey
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return ErrStorageKey
	}
	plain, err := vault.Open(nil, nil, data, []byte(context))
	if err != nil || json.Unmarshal(plain, target) != nil {
		return ErrStorageKey
	}
	return nil
}
