package system

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
)

var ErrThemeConfig = errors.New("invalid theme configuration")

type ThemeConfig struct {
	Version int64           `json:"version"`
	Value   json.RawMessage `json:"value" swaggertype:"object"`
}

func validTheme(scope, value string) bool {
	switch scope {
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
	// Legacy parameters may contain explicit null optional fields. Treat
	// those as absent without rewriting migrated rows or their versions.
	query := tx.Table("sys_config").Select("type, key, jsonb_strip_nulls(value) AS value, version")
	switch scope {
	case "home":
		query = query.Where("(type='site' AND key='home_enabled') OR (type='theme' AND key IN ('appearance','profile','shortcuts','footer','extension'))")
	case "console":
		query = query.Where("type='console' AND key IN ('console','personal','custom')")
	default:
		return result, ErrThemeConfig
	}
	var rows []struct {
		Type, Key, Value string
		Version          int64
	}
	if err := query.Find(&rows).Error; err != nil {
		return result, err
	}
	fields := map[string]json.RawMessage{}
	for _, row := range rows {
		result.Version = max(result.Version, row.Version)
		switch row.Type {
		case "site":
			fields["enabled"] = json.RawMessage(row.Value)
		case "console":
			fields[row.Key] = json.RawMessage(row.Value)
		case "theme":
			if err := json.Unmarshal([]byte(row.Value), &fields); err != nil {
				return result, err
			}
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
		Jitter: businessCacheJitter, NegativeTTL: 3 * time.Second, NotFound: ErrParameterNotFound,
		Load: func(ctx context.Context, scope string) (string, error) {
			config, err := readThemeConfig(db.WithContext(ctx), scope)
			if err == nil && config.Value == nil {
				return "", ErrParameterNotFound
			}
			return string(config.Value), err
		},
		Validate: validTheme,
	})
}

func (p Parameters) ThemeConfig(ctx context.Context, account auth.Account, scope string) (ThemeConfig, error) {
	var config ThemeConfig
	err := readAuthorized(p.DB, ctx, account, ParameterList, func(tx *gorm.DB) error {
		if err := protectAdministrator(tx, account.ID, account.ID, false); err != nil {
			return err
		}
		var err error
		config, err = readThemeConfig(tx, scope)
		return err
	})
	return config, err
}

func (p Parameters) SaveThemeConfig(ctx context.Context, account auth.Account, requestID, scope string, version int64, value json.RawMessage) (ThemeConfig, error) {
	return p.writeTheme(ctx, account, requestID, scope, version, value, nil)
}

func (p Parameters) SetHomeEnabled(ctx context.Context, account auth.Account, requestID string, version int64, enabled bool) (ThemeConfig, error) {
	return p.writeTheme(ctx, account, requestID, "home", version, nil, &enabled)
}

func (p Parameters) writeTheme(ctx context.Context, account auth.Account, requestID, scope string, version int64, value json.RawMessage, enabled *bool) (ThemeConfig, error) {
	var config ThemeConfig
	start := time.Now()
	err := p.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.Authorize(tx, account, ParameterUpdate); err != nil {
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
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "theme-config:"+scope).Error; err != nil {
			return err
		}
		current, err := readThemeConfig(tx, scope)
		if err != nil {
			return err
		}
		if current.Version != version {
			return ErrParameterVersion
		}
		var ids []int64
		if enabled != nil {
			// First save must supply a presentation, too.
			if current.Value == nil {
				return ErrThemeConfig
			}
			err = tx.Raw(`UPDATE sys_config SET value=to_jsonb(?::boolean), version=?, updated_at=now()
				WHERE type='site' AND key='home_enabled' AND value IS DISTINCT FROM to_jsonb(?::boolean)
				RETURNING id`, *enabled, version+1, *enabled).Scan(&ids).Error
		} else {
			err = tx.Raw(`INSERT INTO sys_config(type,key,value,version)
			SELECT type,key,value,? FROM split_theme_config(?, ?::jsonb)
			ON CONFLICT(type,key) DO UPDATE SET value=excluded.value, version=excluded.version, updated_at=now()
			WHERE sys_config.value IS DISTINCT FROM excluded.value RETURNING id`, version+1, scope, string(value)).Scan(&ids).Error
		}
		if err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && (pg.Code == "22P05" || pg.Code == "22P02") {
				return ErrThemeConfig
			}
			return err
		}
		config, err = readThemeConfig(tx, scope)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := auditWrite(tx, requestID, account.ID, ParameterUpdate, "CONFIG", id, start); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		_ = p.themes.Invalidate(ctx, scope)
	}
	return config, err
}
