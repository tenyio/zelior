package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"gorm.io/gorm"
)

// PendingPasswordHash makes the initial hash unusable for ordinary login,
// including when rolling back to a binary that predates account activation.
func PendingPasswordHash(initialHash string) string {
	return "activation:" + initialHash
}

var (
	ErrActivation       = errors.New("invalid or expired activation credentials")
	ErrPersonalPassword = errors.New("new password must differ from initial password")
)

func ActivationCodeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func (s *Service) Activate(ctx context.Context, username, code, initial, next string) error {
	hash := ActivationCodeHash(code)
	var user Account
	err := s.DB.WithContext(ctx).Table("sys_user").Select("id", "password_hash").
		Where("username = ? AND activation_code_hash = ? AND activation_expires_at > now() AND status = 'ENABLED'", username, hash).
		Take(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrActivation
	}
	if err != nil {
		return err
	}
	initialHash, pending := strings.CutPrefix(user.PasswordHash, "activation:")
	if !pending || !passwordMatches(initialHash, initial) {
		return ErrActivation
	}
	if initial == next {
		return ErrPersonalPassword
	}
	result := s.DB.WithContext(ctx).Exec(`UPDATE sys_user
		SET password_hash = ?, activation_code_hash = NULL, activation_expires_at = NULL,
			session_version = session_version + 1, version = version + 1, updated_at = now()
		WHERE id = ? AND activation_code_hash = ? AND activation_expires_at > now() AND status = 'ENABLED'`,
		HashPassword(next), user.ID, hash)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrActivation
	}
	return nil
}
