package system

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/mail"
)

const PreferenceUpdate = "account:notifications:update"

var ErrPreferenceVersion = errors.New("notification preferences changed")

type PreferenceInput struct {
	Version       int64 `json:"version" binding:"min=0"`
	LoginInbox    bool  `json:"login_inbox"`
	LoginEmail    bool  `json:"login_email"`
	PasswordInbox bool  `json:"password_inbox"`
	PasswordEmail bool  `json:"password_email"`
}
type Preferences struct {
	PreferenceInput
	EmailAvailable bool `json:"email_available"`
}

func preferences(tx *gorm.DB, id int64) (PreferenceInput, error) {
	p := PreferenceInput{LoginInbox: true, PasswordInbox: true}
	err := tx.Table("sys_notification_preference").Where("user_id=?", id).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	return p, err
}

func (u Users) Preferences(ctx context.Context, a auth.Account) (Preferences, error) {
	var result Preferences
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := auth.CheckAccount(tx, a); err != nil {
			return err
		}
		p, err := preferences(tx, a.ID)
		result.PreferenceInput = p
		result.EmailAvailable = a.EmailVerified && a.Email != "" && u.sender(tx) != nil
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return result, err
}

func (u Users) SavePreferences(ctx context.Context, a auth.Account, req string, p PreferenceInput) error {
	start := time.Now()
	return u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.CheckAccount(tx, a); err != nil {
			return err
		}
		previous, err := preferences(tx, a.ID)
		if err != nil {
			return err
		}
		if p.Version != previous.Version {
			return ErrPreferenceVersion
		}
		if (p.LoginEmail && !previous.LoginEmail || p.PasswordEmail && !previous.PasswordEmail) && (!a.EmailVerified || a.Email == "" || u.sender(tx) == nil) {
			return ErrMailUnavailable
		}
		var res *gorm.DB
		if p.Version == 0 {
			res = tx.Exec("INSERT INTO sys_notification_preference(user_id,login_inbox,login_email,password_inbox,password_email) VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING", a.ID, p.LoginInbox, p.LoginEmail, p.PasswordInbox, p.PasswordEmail)
		} else {
			res = tx.Exec("UPDATE sys_notification_preference SET login_inbox=?,login_email=?,password_inbox=?,password_email=?,version=version+1 WHERE user_id=? AND version=?", p.LoginInbox, p.LoginEmail, p.PasswordInbox, p.PasswordEmail, a.ID, p.Version)
		}
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrPreferenceVersion
		}
		return auditWrite(tx, req, a.ID, PreferenceUpdate, "USER", a.ID, start)
	})
}

// A browser marker affects notifications only. It never grants access.
func (u Users) NotifyLogin(ctx context.Context, userID, logID int64, agent, device, sid string) error {
	if device == "" {
		return ErrContentInput
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(agent)))
	title := "新设备登录"
	if browser := auth.Browser(agent); browser != "" {
		title += " · " + browser
	}
	var notify bool
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM sys_known_device WHERE expires_at<=now()").Error; err != nil {
			return err
		}
		res := tx.Exec(`INSERT INTO sys_known_device(device_hash,user_id,agent_hash,expires_at) VALUES(?,?,?,now()+interval '100 days')
 ON CONFLICT (device_hash) DO UPDATE SET user_id=excluded.user_id,agent_hash=excluded.agent_hash,expires_at=excluded.expires_at
 WHERE sys_known_device.user_id<>excluded.user_id OR sys_known_device.agent_hash<>excluded.agent_hash OR sys_known_device.expires_at<=now()`, device, userID, digest)
		if res.Error != nil {
			return res.Error
		}
		notify = res.RowsAffected == 1
		if !notify {
			if err := tx.Exec("UPDATE sys_known_device SET expires_at=now()+interval '100 days' WHERE device_hash=?", device).Error; err != nil {
				return err
			}
		}
		if sid != "" {
			if err := tx.Exec("UPDATE sys_login_device SET revoked_at=now() WHERE device_hash=? AND user_id=? AND session_id<>? AND revoked_at IS NULL", device, userID, sid).Error; err != nil {
				return err
			}
			return tx.Exec("UPDATE sys_login_device SET device_hash=? WHERE session_id=? AND user_id=?", device, sid, userID).Error
		}
		return nil
	})
	if err != nil || !notify {
		return err
	}
	return u.deliverNotice(ctx, userID, &logID, title, "你的账号刚刚在新设备上登录。如果是你本人操作，无需处理。否则请立即修改密码并检查登录设备。")
}

func (u Users) NotifyPassword(ctx context.Context, id int64) error {
	return u.deliverNotice(ctx, id, nil, "登录密码已修改", "你的账号已修改登录密码。如果不是你本人操作，请尽快联系管理员。")
}

func (u Users) deliverNotice(ctx context.Context, id int64, logID *int64, title, body string) error {
	var recipient string
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		p, err := preferences(tx, id)
		if err != nil {
			return err
		}
		inbox, email := p.PasswordInbox, p.PasswordEmail
		if logID != nil {
			inbox, email = p.LoginInbox, p.LoginEmail
		}
		if inbox {
			if err := tx.Exec("INSERT INTO sys_message(user_id,login_log_id,title,body) VALUES(?,?,?,?) ON CONFLICT(login_log_id) DO NOTHING", id, logID, title, body).Error; err != nil {
				return err
			}
		}
		if email {
			return tx.Raw("SELECT email FROM sys_user WHERE id=? AND email_verified AND status='ENABLED'", id).Scan(&recipient).Error
		}
		return nil
	})
	if err != nil || recipient == "" {
		return err
	}
	delivery, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
	defer cancel()
	return u.sendMail(delivery, mail.Message{To: recipient, Subject: title, Text: body})
}
