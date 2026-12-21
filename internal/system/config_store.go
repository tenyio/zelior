package system

import (
	"encoding/json"
	"strconv"

	"gorm.io/gorm"
)

// Store only ciphertext produced by the channel or S3 vault. Callers hold
// the owner lock and change its reference in the same transaction.
func putSecret(tx *gorm.DB, name, ciphertext string) error {
	if ciphertext == "" {
		return nil
	}
	return tx.Exec(`INSERT INTO sys_secret(name,ciphertext) VALUES(?,?)
        ON CONFLICT(name) DO UPDATE SET ciphertext=excluded.ciphertext,
         version=sys_secret.version+1,updated_at=now()
        WHERE sys_secret.ciphertext IS DISTINCT FROM excluded.ciphertext`, name, ciphertext).Error
}

func dropSecret(tx *gorm.DB, name string) error {
	return tx.Exec("DELETE FROM sys_secret WHERE name=?", name).Error
}

func policySecret(id int64) string { return "storage.policy." + strconv.FormatInt(id, 10) }

// The version check, secret replacement and success audit share the caller's
// transaction. Unset references never create an empty secret.
func saveConfig(tx *gorm.DB, kind, key string, version int64, value any, secret string) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var ref string
	if secret != "" {
		ref = kind + "." + key
		if err := putSecret(tx, ref, secret); err != nil {
			return err
		}
	}
	if err := affected(tx.Exec(`UPDATE sys_config SET value=?::jsonb,secret_ref=NULLIF(?,''),version=version+1,updated_at=now()
        WHERE type=? AND key=? AND version=?`, string(data), ref, kind, key, version)); err != nil {
		return err
	}
	if kind == "notification" && ref == "" {
		return dropSecret(tx, kind+"."+key)
	}
	return nil
}
