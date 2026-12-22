package settings

import (
	"encoding/json"
	"errors"
)

var ErrFieldVersion = errors.New("setting version conflict")

// Only presentation and verification timings may use the shared cache.
// Admission, role grants and short-lived challenges read the locked rows.
type Runtime struct {
	AppName  string `json:"app_name,omitempty"`
	PageSize int    `json:"default_page_size,omitempty"`
	TTL      int64  `json:"ttl,omitempty"`
	Interval int64  `json:"interval,omitempty"`
}

// Decode only the fields for this group. Unknown document fields cannot enter Redis.
func (s Store) Runtime(key string) (Runtime, error) {
	var kind string
	switch key {
	case Basic:
		kind = "console"
	case Verification:
		kind = "auth"
	default:
		return Runtime{}, errors.New("unknown runtime settings")
	}
	var raw []byte
	if err := s.tx.Raw("SELECT value FROM sys_config WHERE type=? AND key=?", kind, key).Row().Scan(&raw); err != nil {
		return Runtime{}, err
	}
	if key == Basic {
		v := struct {
			AppName  string `json:"app_name"`
			PageSize int    `json:"default_page_size"`
		}{"Zelior", 10}
		err := json.Unmarshal(raw, &v)
		return Runtime{AppName: v.AppName, PageSize: v.PageSize}, err
	}
	v := struct {
		TTL      int64 `json:"ttl"`
		Interval int64 `json:"interval"`
	}{300, 60}
	err := json.Unmarshal(raw, &v)
	return Runtime{TTL: v.TTL, Interval: v.Interval}, err
}

func (s Store) Builtins(keys []string, rows any) error {
	// Project only the field metadata owned by settings. No custom records are joined.
	q := s.tx.Table("sys_config AS c").Joins("CROSS JOIN LATERAL jsonb_each(c.parameter_meta) AS m").
		Select(`(m.value->>'id')::bigint AS id, m.key, m.value->>'value_type' AS value_type,
 CASE WHEN m.value->>'field'='reserved_names'
 THEN array_to_string(ARRAY(SELECT jsonb_array_elements_text(c.value->'reserved_names')),',')
 ELSE c.value->>(m.value->>'field') END AS value,
 m.value->>'description' AS description, (m.value->>'version')::bigint AS version,
 (m.value->>'created_at')::timestamptz AS created_at, (m.value->>'updated_at')::timestamptz AS updated_at`)
	if keys != nil {
		q = q.Where("m.key IN ?", keys)
	}
	return q.Order("id").Scan(rows).Error
}

func (s Store) LockFields(keys []string) error {
	return s.tx.Exec(`SELECT id FROM sys_config WHERE EXISTS
            (SELECT FROM jsonb_object_keys(parameter_meta) k WHERE k IN ?) ORDER BY type,key FOR UPDATE`, keys).Error
}

// Keep independent revisions for outstanding SMS challenges.
func (s Store) SaveField(key string, id, version int64, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	result := s.tx.Exec(`UPDATE sys_config SET
        value=jsonb_set(value,ARRAY[parameter_meta->?::text->>'field'],?::jsonb),
        parameter_meta=jsonb_set(parameter_meta,ARRAY[?::text],(parameter_meta->?::text) ||
            jsonb_build_object('version',?::bigint,'updated_at',now())),
        version=version+1,updated_at=now()
        WHERE (parameter_meta->?::text->>'id')::bigint=? AND (parameter_meta->?::text->>'version')::bigint=?`,
		key, string(data), key, key, version+1, key, id, key, version)

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrFieldVersion
	}
	return nil
}
