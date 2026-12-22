package system

import (
	"context"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
	"zelior/internal/settings"
)

func newSettingsCache(ctx context.Context, db *gorm.DB, backend cache.Backend) *cache.Cache[string, settings.Runtime] {
	return cache.MustNew(ctx, backend, cache.Config[string, settings.Runtime]{
		Namespace: "settings", Key: func(key string) string { return key }, Immutable: true, Jitter: businessCacheJitter,
		Load: func(ctx context.Context, key string) (settings.Runtime, error) {
			return settings.In(db.WithContext(ctx)).Runtime(key)
		},
		Validate: func(key string, v settings.Runtime) bool {
			switch key {
			case settings.Basic:
				return validateParameter(UIAppNameKey, "STRING", v.AppName) == nil && validateParameter(UIDefaultPageSizeKey, "INTEGER", strconv.Itoa(v.PageSize)) == nil
			case settings.Verification:
				return validateParameter(CodeTTL, "INTEGER", strconv.FormatInt(v.TTL, 10)) == nil && validateParameter(CodeInterval, "INTEGER", strconv.FormatInt(v.Interval, 10)) == nil
			}
			return false
		},
	})
}

type SettingChange struct {
	Key     string  `json:"key" binding:"required"`
	Value   *string `json:"value" binding:"required"`
	Version int64   `json:"version" binding:"required,min=1"`
}

func (p SettingsService) Builtins(ctx context.Context, a auth.Account) ([]Parameter, error) {
	var rows []Parameter
	err := readAuthorized(p.db, ctx, a, ParameterList, func(tx *gorm.DB) error {
		if err := protectAdministrator(tx, a.ID, a.ID, false); err != nil {
			return err
		}
		return settings.In(tx).Builtins(nil, &rows)
	})
	return rows, err
}

// Both the legacy single-parameter API and section saves use the same
// document update. Keep independent field revisions for outstanding SMS codes.
func writeBuiltin(tx *gorm.DB, row Parameter, patch ParameterPatch) error {
	var typed any
	value := row.Value
	if patch.Value != nil {
		value = *patch.Value
	}
	if err := validateParameter(row.Key, row.ValueType, value); err != nil {
		return err
	}
	switch {
	case row.Key == ReservedNames:
		typed = strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '，' || r == '\n' })
	case row.ValueType == "INTEGER":
		typed, _ = strconv.ParseInt(value, 10, 64)
	case row.ValueType == "BOOLEAN":
		typed = value == "true"
	default:
		typed = value
	}
	if patch.Description != nil {
		row.Description = *patch.Description
	}
	return settings.In(tx).SaveField(row.Key, row.ID, row.Version, row.Description, typed)
}

func (p SettingsService) SaveBuiltins(ctx context.Context, a auth.Account, req string, changes []SettingChange) ([]Parameter, error) {
	start := time.Now()
	var rows []Parameter
	var section string
	changed := false
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, a, ParameterUpdate); err != nil {
			return err
		}
		if err := protectAdministrator(tx, a.ID, a.ID, false); err != nil {
			return err
		}
		pending := make(map[string]SettingChange, len(changes))
		keys := make([]string, 0, len(changes))
		for _, change := range changes {
			group := settings.Section(change.Key)
			if _, duplicate := pending[change.Key]; duplicate || group == "" || change.Value == nil || section != "" && group != section {
				return ErrParameterFields
			}
			section = group
			pending[change.Key] = change
			keys = append(keys, change.Key)
		}
		if len(keys) == 0 {
			return ErrParameterFields
		}
		// Match SMSOptions lock order: auth/sms_login, auth/sms_recovery, user/registration.
		if err := settings.In(tx).LockFields(keys); err != nil {
			return err
		}
		read := func() error {
			return settings.In(tx).Builtins(keys, &rows)
		}
		if err := read(); err != nil {
			return err
		}
		if len(rows) != len(changes) {
			return ErrParameterNotFound
		}
		for _, row := range rows {
			change := pending[row.Key]
			if row.Version != change.Version {
				return ErrParameterVersion
			}
			if row.Value == *change.Value {
				continue
			}
			if err := writeBuiltin(tx, row, ParameterPatch{Value: change.Value}); err != nil {
				return err
			}
			changed = true
			if err := auditWrite(tx, req, a.ID, ParameterUpdate, "PARAMETER", row.ID, start); err != nil {
				return err
			}
		}
		if !changed {
			return nil
		}
		return read()
	})
	if err == nil && changed {
		p.invalidateSettings(ctx, section)
	}
	return rows, err
}

// builtinValue projects typed settings for legacy scalar readers. Registration
// and authentication switches must never use the custom parameter cache.
func (p SettingsService) builtinValue(ctx context.Context, section, key string) (string, string, error) {
	switch section {
	case settings.Basic, settings.Verification:
		v, err := p.runtime.Get(ctx, section)
		if err != nil {
			return "", "", err
		}
		switch key {
		case UIAppNameKey:
			return v.AppName, "STRING", nil
		case UIDefaultPageSizeKey:
			return strconv.Itoa(v.PageSize), "INTEGER", nil
		case CodeTTL:
			return strconv.FormatInt(v.TTL, 10), "INTEGER", nil
		case CodeInterval:
			return strconv.FormatInt(v.Interval, 10), "INTEGER", nil
		}
	case "registration":
		result, err := readParameterValue(p.db.WithContext(ctx), key)
		return result.Value, result.Type, err
	}
	return "", "", ErrParameterFields
}
