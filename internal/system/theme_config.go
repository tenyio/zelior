package system

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
	"zelior/internal/settings"
)

var ErrThemeConfig = settings.ErrThemeConfig

type ThemeConfig struct {
	Version int64           `json:"version"`
	Value   json.RawMessage `json:"value" swaggertype:"object"`
}

func validTheme(scope, value string) bool {
	switch scope {
	case "site":
		return parseSiteInfo(value) != nil
	case "brand":
		return parseBrand(value) != nil
	case "home":
		return parseHomeTheme(value) != nil
	case "console":
		return parseThemeSettings(value) != nil
	}
	return false
}

// The typed decoder accepts null for slices, pointers and strings. The
// editor expects omitted optional fields or concrete values, including
// inside extensions and link arrays. JSONB also uses case-sensitive keys.
func validThemeInput(scope string, value json.RawMessage) bool {
	var fields map[string]any
	return validTheme(scope, string(value)) && json.Unmarshal(value, &fields) == nil && validThemeFields(fields)
}

func validThemeFields(value any) bool {
	switch fields := value.(type) {
	case nil:
		return false
	case map[string]any:
		for key, field := range fields {
			if strings.ToLower(key) != key || !validThemeFields(field) {
				return false
			}
		}
	case []any:
		for _, field := range fields {
			if !validThemeFields(field) {
				return false
			}
		}
	}
	return true
}

// Load each projection in a single statement. Only the declared groups take
// part in the editor revision or the public response.
func readThemeConfig(tx *gorm.DB, scope string) (ThemeConfig, error) {
	var result ThemeConfig
	rows, err := settings.In(tx).Theme(scope)
	if err != nil {
		return result, err
	}
	fields := map[string]json.RawMessage{}
	for _, row := range rows {
		result.Version = max(result.Version, row.Version)
		switch row.Type {
		case "site":
			if row.Key == "home_enabled" {
				fields["enabled"] = json.RawMessage(row.Value)
				continue
			}
			fallthrough
		case "theme":
			if err := json.Unmarshal([]byte(row.Value), &fields); err != nil {
				return result, err
			}
		case "console":
			fields[row.Key] = json.RawMessage(row.Value)
		}
	}
	// A new installation has the default switch, but no saved presentation.
	if len(rows) == 0 || (scope == "home" && len(rows) == 1 && rows[0].Type == "site") {
		return result, nil
	}
	value, err := json.Marshal(fields)
	if err != nil || !validTheme(scope, string(value)) {
		return result, ErrThemeConfig
	}
	result.Value = value
	return result, nil
}

func newThemeCache(ctx context.Context, db *gorm.DB, backend cache.Backend) *cache.Cache[string, string] {
	return cache.MustNew(ctx, backend, cache.Config[string, string]{
		Namespace: "theme-config", Key: func(scope string) string { return scope }, Immutable: true,
		Jitter: businessCacheJitter, NegativeTTL: 3 * time.Second, NotFound: ErrSettingNotFound,
		Load: func(ctx context.Context, scope string) (string, error) {
			config, err := readThemeConfig(db.WithContext(ctx), scope)
			if err == nil && config.Value == nil {
				return "", ErrSettingNotFound
			}
			return string(config.Value), err
		},
		Validate: validTheme,
	})
}

func (p SettingsService) ThemeConfig(ctx context.Context, account auth.Account, scope string) (ThemeConfig, error) {
	var config ThemeConfig
	err := readAuthorized(p.db, ctx, account, SettingsRead, func(tx *gorm.DB) error {
		if err := protectAdministrator(tx, account.ID, account.ID, false); err != nil {
			return err
		}
		var err error
		config, err = readThemeConfig(tx, scope)
		return err
	})
	return config, err
}

func (p SettingsService) SaveThemeConfig(ctx context.Context, account auth.Account, requestID, scope string, version int64, value json.RawMessage) (ThemeConfig, error) {
	return p.writeTheme(ctx, account, requestID, scope, version, value, nil)
}

func (p SettingsService) SetHomeEnabled(ctx context.Context, account auth.Account, requestID string, version int64, enabled bool) (ThemeConfig, error) {
	return p.writeTheme(ctx, account, requestID, "home", version, nil, &enabled)
}

func (p SettingsService) writeTheme(ctx context.Context, account auth.Account, requestID, scope string, version int64, value json.RawMessage, enabled *bool) (ThemeConfig, error) {
	var config ThemeConfig
	start := time.Now()
	changed := false
	err := p.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, account, SettingsUpdate); err != nil {
			return err
		}
		if err := protectAdministrator(tx, account.ID, account.ID, false); err != nil {
			return err
		}
		if enabled == nil && !validThemeInput(scope, value) {
			return ErrThemeConfig
		}
		// Serialize first saves too, when no rows exist to lock. Each changed
		// group receives the next editor revision, unchanged rows keep theirs.
		if err := settings.In(tx).LockTheme(scope); err != nil {
			return err
		}
		current, err := readThemeConfig(tx, scope)
		if err != nil {
			return err
		}
		if current.Version != version {
			return ErrSettingVersion
		}
		if enabled != nil && current.Value == nil {
			return ErrThemeConfig
		}
		ids, err := settings.In(tx).SaveTheme(scope, version, value, enabled)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			config = current
			return nil
		}
		changed = true
		config, err = readThemeConfig(tx, scope)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := auditWrite(tx, requestID, account.ID, SettingsUpdate, "CONFIG", id, start); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil && changed {
		_ = p.themes.Invalidate(ctx, scope)
	}
	return config, err
}
