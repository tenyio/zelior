package system

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/mail"
)

var (
	ErrPersonalAdminPassword = errors.New("administrator requires a personal password")
	ErrActivation            = errors.New("invalid or expired activation credentials")
)

const AccountActivate = "account:activate"

func activationCodeHash(code string) string {
	digest := sha256.Sum256([]byte(code))
	return hex.EncodeToString(digest[:])
}

// Check the cheap digest before hashing a password, then claim the same
// unexpired code atomically. Concurrent reset or activation invalidates it.
func (u Users) Activate(ctx context.Context, requestID, username, code, password string) error {
	start := time.Now()
	digest := activationCodeHash(code)
	db := u.DB.WithContext(ctx)
	const eligible = "username = ? AND password_hash = '' AND activation_code_hash = ? AND activation_expires_at > clock_timestamp() AND status = 'ENABLED'"
	var id int64
	r := db.Table("sys_user").Select("id").Where(eligible, username, digest).Scan(&id)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return ErrActivation
	}
	hash := auth.HashPassword(password)
	return db.Transaction(func(tx *gorm.DB) error {
		r := tx.Exec(`UPDATE sys_user SET password_hash=?, activation_code_hash=NULL, activation_expires_at=NULL,
            session_version=session_version+1, version=version+1, updated_at=now() WHERE id=? AND `+eligible, hash, id, username, digest)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return ErrActivation
		}
		return auditWrite(tx, requestID, id, AccountActivate, "USER", id, start)
	})
}

type UserActivation struct {
	Delivery  string    `json:"delivery,omitempty"`
	Code      string    `json:"code,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

type CreatedUser struct {
	User
	Activation UserActivation `json:"activation"`
}

// Delivery follows commit so a transport failure leaves manual activation available.
func (u Users) notifyActivation(ctx context.Context, to string, a *UserActivation) {
	a.Delivery = "failed"
	if u.Mail.Send(ctx, mail.Message{To: to, Subject: "Zelior · 激活账号", Text: "一次性激活码：" + a.Code + "。24 小时内有效。请在登录页选择“激活账号”，输入账号和激活码设置个人密码。请勿转发此邮件。"}) == nil {
		a.Delivery = "sent"
		a.Code = ""
	}
}

func newUserActivation() UserActivation {
	return UserActivation{Code: rand.Text(), ExpiresAt: time.Now().UTC().Add(24 * time.Hour)}
}
