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
				return validateBuiltinSetting(UIAppNameKey, "STRING", v.AppName) == nil && validateBuiltinSetting(UIDefaultPageSizeKey, "INTEGER", strconv.Itoa(v.PageSize)) == nil
			case settings.Verification:
				return validateBuiltinSetting(CodeTTL, "INTEGER", strconv.FormatInt(v.TTL, 10)) == nil && validateBuiltinSetting(CodeInterval, "INTEGER", strconv.FormatInt(v.Interval, 10)) == nil
			}
			return false
		},
	})
}

type BuiltinSetting struct {
	ID          int64     `json:"id,string"`
	Key         string    `json:"key"`
	ValueType   string    `json:"value_type"`
	Value       string    `json:"value"`
	Description string    `json:"description"`
	Version     int64     `json:"version"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type SettingChange struct {
	Key     string  `json:"key" binding:"required"`
	Value   *string `json:"value" binding:"required"`
	Version int64   `json:"version" binding:"required,min=1"`
}

func (p SettingsService) Builtins(ctx context.Context, a auth.Account) ([]BuiltinSetting, error) {
	var rows []BuiltinSetting
	err := readAuthorized(p.db, ctx, a, SettingsRead, func(tx *gorm.DB) error {
		if err := protectAdministrator(tx, a.ID, a.ID, false); err != nil {
			return err
		}
		return settings.In(tx).Builtins(nil, &rows)
	})
	return rows, err
}

func writeBuiltin(tx *gorm.DB, row BuiltinSetting, value string) error {
	var typed any
	if err := validateBuiltinSetting(row.Key, row.ValueType, value); err != nil {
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
	return settings.In(tx).SaveField(row.Key, row.ID, row.Version, typed)
}

func (p SettingsService) SaveBuiltins(ctx context.Context, a auth.Account, req string, changes []SettingChange) ([]BuiltinSetting, error) {
	start := time.Now()
	var rows []BuiltinSetting
	var section string
	changed := false
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, a, SettingsUpdate); err != nil {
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
				return ErrSettingFields
			}
			section = group
			pending[change.Key] = change
			keys = append(keys, change.Key)
		}
		if len(keys) == 0 {
			return ErrSettingFields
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
			return ErrSettingNotFound
		}
		for _, row := range rows {
			change := pending[row.Key]
			if row.Version != change.Version {
				return ErrSettingVersion
			}
			if row.Value == *change.Value {
				continue
			}
			if err := writeBuiltin(tx, row, *change.Value); err != nil {
				return err
			}
			changed = true
			if err := auditWrite(tx, req, a.ID, SettingsUpdate, "CONFIG", row.ID, start); err != nil {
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
