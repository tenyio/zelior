package settings

import (
	"encoding/json"
	"errors"
)

var ErrFieldVersion = errors.New("parameter version conflict")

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
	q := s.tx.Table("parameter_catalog").Where("key IN (SELECT jsonb_object_keys(parameter_meta) FROM sys_config)")
	if keys != nil {
		q = q.Where("key IN ?", keys)
	}
	return q.Order("id").Find(rows).Error
}

func (s Store) LockFields(keys []string) error {
	return s.tx.Exec(`SELECT id FROM sys_config WHERE EXISTS
            (SELECT FROM jsonb_object_keys(parameter_meta) k WHERE k IN ?) ORDER BY type,key FOR UPDATE`, keys).Error
}

func (s Store) LockField(id int64) (bool, error) {
	result := s.tx.Exec(`SELECT id FROM sys_config WHERE EXISTS
          (SELECT FROM jsonb_each(parameter_meta) m WHERE (m.value->>'id')::bigint=?) FOR UPDATE`, id)

	return result.RowsAffected != 0, result.Error
}

// Keep per-field revisions for the parameter API and advance the shared document.
func (s Store) SaveField(key string, id, version int64, description string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	result := s.tx.Exec(`UPDATE sys_config SET
        value=jsonb_set(value,ARRAY[parameter_meta->?::text->>'field'],?::jsonb),
        parameter_meta=jsonb_set(parameter_meta,ARRAY[?::text],(parameter_meta->?::text) ||
            jsonb_build_object('description',?::text,'version',?::bigint,'updated_at',now())),
        version=version+1,updated_at=now()
        WHERE (parameter_meta->?::text->>'id')::bigint=? AND (parameter_meta->?::text->>'version')::bigint=?`,
		key, string(data), key, key, description, version+1, key, id, key, version)

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrFieldVersion
	}
	return nil
}
