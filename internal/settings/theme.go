package settings

import (
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

var ErrThemeConfig = errors.New("invalid theme configuration")

type ThemePart struct {
	Type, Key, Value string
	Version          int64
}

// Public site details and console branding are independent single-row editors.
func siteEditorKey(scope string) string {
	switch scope {
	case "site":
		return "basic"
	case "brand":
		return "brand"
	}
	return ""
}

func (s Store) Theme(scope string) ([]ThemePart, error) {
	// Legacy parameters may contain explicit null optional fields. Treat
	// those as absent without rewriting migrated rows or their versions.
	query := s.tx.Table("sys_config").Select("type, key, jsonb_strip_nulls(value) AS value, version")
	switch scope {
	case "home":
		query = query.Where("(type='site' AND key='home_enabled') OR (type='theme' AND key IN ('appearance','profile','shortcuts','footer','extension'))")
	case "brand", "site":
		query = query.Where("type='site' AND key=?", siteEditorKey(scope))
	case "console":
		query = query.Where("type='console' AND key IN ('console','personal','custom')")
	default:
		return nil, ErrThemeConfig
	}
	var rows []ThemePart
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}

// The first save has no rows to lock. Serialize writers by editor scope.
func (s Store) LockTheme(scope string) error {
	return s.tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "theme-config:"+scope).Error
}

func (s Store) SaveTheme(scope string, version int64, value json.RawMessage, enabled *bool) ([]int64, error) {
	var err error
	var ids []int64
	if key := siteEditorKey(scope); key != "" {
		err = s.tx.Raw(`INSERT INTO sys_config(type,key,value,version) VALUES ('site',?,?::jsonb,?)
   ON CONFLICT(type,key) DO UPDATE SET value=excluded.value,version=excluded.version,updated_at=now()
   WHERE sys_config.value IS DISTINCT FROM excluded.value RETURNING id`, key, string(value), version+1).Scan(&ids).Error
	} else if enabled != nil {
		err = s.tx.Raw(`UPDATE sys_config SET value=to_jsonb(?::boolean), version=?, updated_at=now()
				WHERE type='site' AND key='home_enabled' AND value IS DISTINCT FROM to_jsonb(?::boolean)
				RETURNING id`, *enabled, version+1, *enabled).Scan(&ids).Error
	} else {
		err = s.tx.Raw(`INSERT INTO sys_config(type,key,value,version)
			SELECT type,key,value,? FROM split_theme_config(?, ?::jsonb)
			ON CONFLICT(type,key) DO UPDATE SET value=excluded.value, version=excluded.version, updated_at=now()
			WHERE sys_config.value IS DISTINCT FROM excluded.value RETURNING id`, version+1, scope, string(value)).Scan(&ids).Error
	}
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && (pg.Code == "22P05" || pg.Code == "22P02") {
			return nil, ErrThemeConfig
		}
		return nil, err
	}

	return ids, nil
}
