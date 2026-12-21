package system

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
)

const (
	basicGroup        = "basic"
	verificationGroup = "email_verification"
)

func settingSection(key string) string {
	switch key {
	case UIAppNameKey, UIDefaultPageSizeKey:
		return basicGroup
	case CodeTTL, CodeInterval:
		return verificationGroup
	case RegistrationOpen, ReservedNames, RegisterEnabled, RegisterRole, SMSRegisterEnabled, SMSLoginEnabled, SMSRecoverEnabled:
		return "registration"
	}
	return ""
}

// Only presentation and verification timings may use the shared cache.
// Admission, role grants and short-lived challenges read the locked rows.
type runtimeConfig struct {
	AppName  string `json:"app_name,omitempty"`
	PageSize int    `json:"default_page_size,omitempty"`
	TTL      int64  `json:"ttl,omitempty"`
	Interval int64  `json:"interval,omitempty"`
}

func newSettingsCache(ctx context.Context, db *gorm.DB, backend cache.Backend) *cache.Cache[string, runtimeConfig] {
	return cache.MustNew(ctx, backend, cache.Config[string, runtimeConfig]{
		Namespace: "settings", Key: func(key string) string { return key }, Immutable: true, Jitter: businessCacheJitter,
		Load: func(ctx context.Context, key string) (runtimeConfig, error) {
			var value runtimeConfig
			var kind string
			switch key {
			case basicGroup:
				kind = "console"
				value = runtimeConfig{AppName: "Zelior", PageSize: 10}
			case verificationGroup:
				kind = "auth"
				value = runtimeConfig{TTL: 300, Interval: 60}
			default:
				return value, ErrParameterFields
			}
			var raw []byte
			if err := db.WithContext(ctx).Raw("SELECT value FROM sys_config WHERE type=? AND key=?", kind, key).Row().Scan(&raw); err != nil {
				return value, err
			}
			err := json.Unmarshal(raw, &value)
			return value, err
		},
		Validate: func(key string, v runtimeConfig) bool {
			switch key {
			case basicGroup:
				return validateParameter(UIAppNameKey, "STRING", v.AppName) == nil && validateParameter(UIDefaultPageSizeKey, "INTEGER", strconv.Itoa(v.PageSize)) == nil
			case verificationGroup:
				return validateParameter(CodeTTL, "INTEGER", strconv.FormatInt(v.TTL, 10)) == nil && validateParameter(CodeInterval, "INTEGER", strconv.FormatInt(v.Interval, 10)) == nil
			}
			return false
		},
	})
}

func (p Parameters) SettingsCacheStats() cache.Stats { return p.settings.Stats() }

func (p Parameters) invalidateSettings(ctx context.Context, section string) {
	if section == basicGroup || section == verificationGroup {
		_ = p.settings.Invalidate(ctx, section)
	}
}

type SettingChange struct {
	Key     string  `json:"key" binding:"required"`
	Value   *string `json:"value" binding:"required"`
	Version int64   `json:"version" binding:"required,min=1"`
}

func (p Parameters) Settings(ctx context.Context, a auth.Account) ([]Parameter, error) {
	var rows []Parameter
	err := readAuthorized(p.DB, ctx, a, ParameterList, func(tx *gorm.DB) error {
		if err := protectAdministrator(tx, a.ID, a.ID, false); err != nil {
			return err
		}
		return tx.Table("parameter_catalog").Where("key IN (SELECT jsonb_object_keys(parameter_meta) FROM sys_config)").Order("id").Find(&rows).Error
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
	data, err := json.Marshal(typed)
	if err != nil {
		return err
	}
	result := tx.Exec(`UPDATE sys_config SET
        value=jsonb_set(value,ARRAY[parameter_meta->?::text->>'field'],?::jsonb),
        parameter_meta=jsonb_set(parameter_meta,ARRAY[?::text],(parameter_meta->?::text) ||
            jsonb_build_object('description',?::text,'version',?::bigint,'updated_at',now())),
        version=version+1,updated_at=now()
        WHERE (parameter_meta->?::text->>'id')::bigint=? AND (parameter_meta->?::text->>'version')::bigint=?`,
		row.Key, string(data), row.Key, row.Key, row.Description, row.Version+1, row.Key, row.ID, row.Key, row.Version)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrParameterVersion
	}
	return nil
}

func (p Parameters) SaveSettings(ctx context.Context, a auth.Account, req string, changes []SettingChange) ([]Parameter, error) {
	start := time.Now()
	var rows []Parameter
	var section string
	err := p.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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
			group := settingSection(change.Key)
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
		if err := tx.Exec(`SELECT id FROM sys_config WHERE EXISTS
            (SELECT FROM jsonb_object_keys(parameter_meta) k WHERE k IN ?) ORDER BY type,key FOR UPDATE`, keys).Error; err != nil {
			return err
		}
		read := func() error {
			return tx.Table("parameter_catalog").Where("key IN ?", keys).Order("id").Find(&rows).Error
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
			if err := auditWrite(tx, req, a.ID, ParameterUpdate, "PARAMETER", row.ID, start); err != nil {
				return err
			}
		}
		return read()
	})
	if err == nil {
		p.invalidateSettings(ctx, section)
	}
	return rows, err
}
