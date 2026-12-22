package settings

import (
	"encoding/json"
	"errors"
)

// Registration and SMS switches are never cached. Use the field revision,
// not the whole document's revision, for an outstanding SMS challenge.
type Registration struct {
	Enabled       bool     `json:"enabled"`
	EmailEnabled  bool     `json:"email_enabled"`
	SMSEnabled    bool     `json:"sms_enabled"`
	DefaultRole   string   `json:"default_role"`
	ReservedNames []string `json:"reserved_names"`
	SMSVersion    int64    `json:"-"`
}

func (s Store) Registration() (Registration, error) {
	var policy Registration
	var raw []byte
	err := s.tx.Raw(`SELECT value,COALESCE((parameter_meta->?::text->>'version')::bigint,0)
 FROM sys_config WHERE type='user' AND key='registration' FOR SHARE`, SMSRegisterEnabled).Row().Scan(&raw, &policy.SMSVersion)
	if err != nil {
		return policy, err
	}
	err = json.Unmarshal(raw, &policy)
	return policy, err
}

func (s Store) SMSVersion(key string) (int64, error) {
	var section string
	switch key {
	case SMSLoginEnabled:
		section = "sms_login"
	case SMSRecoverEnabled:
		section = "sms_recovery"
	default:
		return 0, errors.New("unknown SMS switch")
	}
	var v int64
	err := s.tx.Raw(`SELECT (parameter_meta->?::text->>'version')::bigint FROM sys_config
 WHERE type='auth' AND key=? AND value->'enabled'='true'::jsonb FOR SHARE`, key, section).Scan(&v).Error
	return v, err
}
