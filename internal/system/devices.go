package system

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/rediskey"
)

const DeviceRevoke = "account:device:revoke"

var ErrDeviceMissing = errors.New("device not found")

type LoginDevice struct {
	ID        int64     `json:"id,string"`
	Platform  string    `json:"platform"`
	Browser   string    `json:"browser"`
	IPAddress string    `json:"ip_address"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen"`
	Current   bool      `json:"current"`
}

func (u Users) Devices(ctx context.Context, s *auth.Service, a auth.Account, current string) ([]LoginDevice, error) {
	out := []LoginDevice{}
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := auth.CheckAccount(tx, a); err != nil {
			return err
		}
		var rows []struct {
			LoginDevice
			SessionID string
		}
		if err := tx.Raw(`SELECT id,session_id,platform,browser,host(ip_address) AS ip_address,created_at FROM sys_login_device
 WHERE user_id=? AND session_version=? AND revoked_at IS NULL AND expires_at>now()
 ORDER BY (session_id=?) DESC, created_at DESC,id DESC`, a.ID, a.SessionVersion, current).Scan(&rows).Error; err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		keys := make([]string, len(rows))
		for i, row := range rows {
			keys[i] = rediskey.Session(s.Prefix, row.SessionID)
		}
		// Reading other devices must not renew them. Redis controls idle expiry.
		values, err := s.Redis.MGet(ctx, keys...).Result()
		if err != nil {
			return err
		}
		for i, v := range values {
			raw, ok := v.(string)
			if !ok {
				continue
			}
			var state struct {
				UserID   int64 `json:"user_id"`
				Version  int64 `json:"version"`
				LastSeen int64 `json:"last_seen"`
			}
			if err := json.Unmarshal([]byte(raw), &state); err != nil {
				return err
			}
			if state.UserID != a.ID || state.Version != a.SessionVersion {
				continue
			}
			device := rows[i].LoginDevice
			device.Current = rows[i].SessionID == current
			device.LastSeen = device.CreatedAt
			if state.LastSeen > 0 {
				device.LastSeen = time.Unix(state.LastSeen, 0).UTC()
			}
			out = append(out, device)
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}

func (u Users) RevokeDevice(ctx context.Context, s *auth.Service, a auth.Account, req, current string, id int64) error {
	start := time.Now()
	var sid, device string
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.CheckAccount(tx, a); err != nil {
			return err
		}
		err := tx.Raw(`UPDATE sys_login_device SET revoked_at=now() WHERE id=? AND user_id=? AND session_version=?
 AND session_id<>? AND revoked_at IS NULL AND expires_at>now() RETURNING session_id,COALESCE(device_hash,'')`, id, a.ID, a.SessionVersion, current).Row().Scan(&sid, &device)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrDeviceMissing
		}
		if err != nil {
			return err
		}
		if device != "" {
			if err := tx.Exec("DELETE FROM sys_known_device WHERE device_hash=? AND user_id=?", device, a.ID).Error; err != nil {
				return err
			}
		}
		return auditWrite(tx, req, a.ID, DeviceRevoke, "LOGIN_DEVICE", id, start)
	})
	if err != nil {
		return err
	}
	// Revocation is durable even if Redis disconnects after commit.
	_ = s.Redis.Del(ctx, rediskey.Session(s.Prefix, sid)).Err()
	return nil
}
