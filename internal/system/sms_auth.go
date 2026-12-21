package system

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"

	"zelior/internal/auth"
	"zelior/internal/verification"
)

const (
	SMSRecoverEnabled  = "sys.user.recover.sms.enabled"
	SMSLoginEnabled    = "sys.user.login.sms.enabled"
	SMSRegisterEnabled = "sys.user.register.sms.enabled"
	SMSRecover         = "recover"
	SMSLogin           = "login"
	SMSRegister        = "register"
)

var (
	ErrPhoneFormat   = errors.New("invalid phone number")
	ErrSMSClosed     = errors.New("SMS authentication is disabled")
	ErrPhoneConflict = errors.New("account or verified phone already used")
)

func phoneConflict(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && (pg.ConstraintName == "sys_user_verified_phone_idx" || pg.ConstraintName == "sys_user_username_key") {
		return ErrPhoneConflict
	}
	return err
}

type SMSOptions struct {
	Recovery      bool `json:"recovery"`
	Login         bool `json:"login"`
	Registration  bool `json:"registration"`
	Length        int  `json:"length"`
	International bool `json:"international"`
}

// Keep the notifier stable through the verification and account write.
func (u Users) smsChannel(tx *gorm.DB) (Notifier, string, error) {
	if err := tx.Exec("SELECT 1 FROM sys_config WHERE type='notification' AND key='sms' FOR SHARE").Error; err != nil {
		return Notifier{}, "", err
	}
	return u.channel(tx, "sms", false)
}

func smsSwitch(tx *gorm.DB, key string) (int64, error) {
	var version int64
	kind, section, field := "auth", "sms_login", "enabled"
	switch key {
	case SMSLoginEnabled:
	case SMSRecoverEnabled:
		section = "sms_recovery"
	case SMSRegisterEnabled:
		kind, section, field = "user", "registration", "sms_enabled"
	default:
		return 0, ErrSMSClosed
	}
	err := tx.Raw(`SELECT (parameter_meta->?::text->>'version')::bigint FROM sys_config
        WHERE type=? AND key=? AND value->?::text='true'::jsonb FOR SHARE`, key, kind, section, field).Scan(&version).Error
	return version, err
}

func (u Users) SMSOptions(ctx context.Context) (SMSOptions, error) {
	var out SMSOptions
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		n, secret, err := u.smsChannel(tx)
		if err != nil || !n.Enabled {
			return err
		}
		creds, err := u.openCredentials("sms", secret)
		if err != nil || !n.validSMS(creds) {
			return nil
		}
		version, err := smsSwitch(tx, SMSLoginEnabled)
		if err != nil {
			return err
		}
		out.Login = version > 0
		version, err = smsSwitch(tx, SMSRecoverEnabled)
		if err != nil {
			return err
		}
		out.Recovery = version > 0
		_, err = registrationRoleFor(tx, SMSRegisterEnabled)
		if err != nil && !errors.Is(err, ErrRegistrationClosed) {
			return err
		}
		out.Registration = err == nil
		if out.Login || out.Registration || out.Recovery {
			out.Length = n.Length
			out.International = n.International
		}
		return nil
	})
	return out, err
}

// The challenge includes policy generations. A disabled and re-enabled channel
// or switch must not revive previously issued verification codes.
type smsFlow struct {
	channel     Notifier
	credentials channelKeys
	challenge   verification.Challenge
	account     auth.Account
	roleID      int64
}

func (u Users) smsFlow(tx *gorm.DB, purpose, raw string) (smsFlow, error) {
	var flow smsFlow
	if err := lockPolicyShared(tx); err != nil {
		return flow, err
	}
	var key string
	switch purpose {
	case SMSLogin:
		key = SMSLoginEnabled
	case SMSRegister:
		key = SMSRegisterEnabled
	case SMSRecover:
		key = SMSRecoverEnabled
	default:
		return flow, ErrSMSClosed
	}
	n, secret, err := u.smsChannel(tx)
	if err != nil {
		return flow, err
	}
	if !n.Enabled {
		return flow, ErrSMSClosed
	}
	version, err := smsSwitch(tx, key)
	if err != nil {
		return flow, err
	}
	if version == 0 {
		return flow, ErrSMSClosed
	}
	creds, err := u.openCredentials("sms", secret)
	if err != nil || !n.validSMS(creds) {
		return flow, ErrSMSClosed
	}
	number, err := NormalizePhone(raw, n.International)
	if err != nil {
		return flow, ErrPhoneFormat
	}
	flow.channel = n
	flow.credentials = creds
	if purpose == SMSRegister {
		flow.roleID, err = registrationRoleFor(tx, key)
	} else {
		lock := " FOR SHARE"
		if purpose == SMSRecover {
			lock = " FOR UPDATE"
		}
		err = tx.Raw(`SELECT id,username,status,version,session_version FROM sys_user
 WHERE verified_phone=? AND status='ENABLED' AND activation_code_hash IS NULL`+lock, number).Scan(&flow.account).Error
	}
	if err != nil {
		return flow, err
	}
	flow.challenge = challenge("sms-"+purpose, number, flow.account)
	flow.challenge.Subject += fmt.Sprintf(":%d:%d:%d", n.Version, version, flow.roleID)
	return flow, nil
}

func (u Users) SendSMSCode(ctx context.Context, purpose, phone, ip string) error {
	var flow smsFlow
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		flow, err = u.smsFlow(tx, purpose, phone)
		return err
	})
	if err != nil {
		return err
	}
	// Unknown, disabled and pending accounts receive the same public response.
	return u.issueSMS(ctx, flow.channel, flow.credentials, flow.challenge, ip, purpose == SMSRegister || flow.account.ID != 0)
}

func (u Users) consumeSMS(ctx context.Context, purpose, phone, code string) (smsFlow, error) {
	var flow smsFlow
	err := u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		flow, err = u.smsFlow(tx, purpose, phone)
		if err != nil {
			return err
		}
		if purpose != SMSRegister && flow.account.ID == 0 {
			return verification.ErrInvalid
		}
		return u.Codes.ConsumeDigits(ctx, flow.challenge, code, flow.channel.Length)
	})
	if err != nil {
		return smsFlow{}, err
	}
	return flow, nil
}

func (u Users) VerifySMSLogin(ctx context.Context, phone, code string) (auth.Account, error) {
	flow, err := u.consumeSMS(ctx, SMSLogin, phone, code)
	return flow.account, err
}

func (u Users) RegisterPhone(ctx context.Context, requestID, username, phone, code, password string) error {
	start := time.Now()
	if username == "" || strings.Contains(username, "@") || strings.ContainsFunc(username, unicode.IsControl) {
		return ErrPhoneConflict
	}
	db := u.DB.WithContext(ctx)
	if err := checkReservedName(u.DB.WithContext(ctx), username); err != nil {
		return err
	}
	verified, err := u.consumeSMS(ctx, SMSRegister, phone, code)
	if err != nil {
		return err
	}
	hash := auth.HashPassword(password)
	return phoneConflict(db.Transaction(func(tx *gorm.DB) error {
		current, err := u.smsFlow(tx, SMSRegister, phone)
		if err != nil {
			return err
		}
		if verified.challenge != current.challenge {
			return verification.ErrInvalid
		}
		if err = checkReservedName(tx, username); err != nil {
			return err
		}
		var id int64
		if err = tx.Raw(`INSERT INTO sys_user(username,display_name,phone_number,verified_phone,password_hash)
 VALUES(?,?,?,?,?) RETURNING id`, username, username, strings.TrimSpace(phone), current.challenge.Destination, hash).Row().Scan(&id); err != nil {
			return err
		}
		if err = tx.Exec("INSERT INTO sys_user_role(user_id,role_id) VALUES(?,?)", id, current.roleID).Error; err != nil {
			return err
		}
		return auditWrite(tx, requestID, id, "account:register", "USER", id, start)
	}))
}

func (u Users) RecoverPasswordBySMS(ctx context.Context, requestID, phone, code, password string) error {
	start := time.Now()
	verified, err := u.consumeSMS(ctx, SMSRecover, phone, code)
	if err != nil {
		return err
	}
	// Compute the password hash outside the transaction. Recheck both the account
	// and the channel/switch generations before replacing the credential.
	hash := auth.HashPassword(password)
	return u.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, err := u.smsFlow(tx, SMSRecover, phone)
		if err != nil {
			return err
		}
		if verified.challenge != current.challenge {
			return verification.ErrInvalid
		}
		user := current.account
		r := tx.Exec(`UPDATE sys_user SET password_hash=?,session_version=session_version+1,version=version+1,updated_at=now()
 WHERE id=? AND version=? AND session_version=? AND verified_phone=? AND status='ENABLED' AND activation_code_hash IS NULL`, hash, user.ID, user.Version, user.SessionVersion, current.challenge.Destination)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return verification.ErrInvalid
		}
		return auditWrite(tx, requestID, user.ID, "account:recover", "USER", user.ID, start)
	})
}
