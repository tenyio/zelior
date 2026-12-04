package system

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
	"zelior/internal/auth"
)

const InitialPasswordKey = "sys.init.password"

var (
	ErrInitialPasswordValue  = errors.New("invalid initial password")
	ErrInitialPasswordUnset  = errors.New("initial password is not configured")
	ErrPersonalAdminPassword = errors.New("administrator requires a personal password")
)

func validInitialPassword(value string) bool {
	return validParameterText(value, 128) && utf8.RuneCountInString(value) >= 10 &&
		value == strings.TrimSpace(value) && !strings.ContainsFunc(value, unicode.IsControl)
}

func initialPasswordHash(tx *gorm.DB) (string, error) {
	value, err := readParameterValue(tx, InitialPasswordKey)
	if errors.Is(err, ErrParameterNotFound) {
		return "", ErrInitialPasswordUnset
	}
	if err != nil {
		return "", err
	}
	if value.Type == "STRING" {
		if strings.HasPrefix(value.Value, "$argon2id$") {
			return value.Value, nil
		}
		if validInitialPassword(value.Value) {
			// Honor configurations created before the key became write-only.
			return auth.HashPassword(value.Value), nil
		}
	}
	return "", ErrInitialPasswordUnset
}

func redactParameter(row *Parameter) {
	if row.Key == InitialPasswordKey {
		row.Sensitive = true
		row.Configured = row.ValueType == "STRING" && (strings.HasPrefix(row.Value, "$argon2id$") || validInitialPassword(row.Value))
		row.Value = ""
	}
}
