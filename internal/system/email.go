package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"zelior/internal/auth"
	delivery "zelior/internal/mail"
	"zelior/internal/verification"
)

const (
	RegistrationOpen = "sys.user.register.open"
	ReservedNames    = "sys.user.register.reserved"
	RegisterEnabled  = "sys.user.register.enabled"
	RegisterRole     = "sys.user.register.role"
	CodeTTL          = "sys.email.code.ttl"
	CodeInterval     = "sys.email.code.interval"
	Register         = "register"
	Recover          = "recover"
	Bind             = "bind"
	PasswordChange   = "change-password"
	PasswordUpdate   = "account:password:update"
)

var (
	ErrReservedName       = errors.New("reserved account name")
	ErrRegistrationClosed = errors.New("registration unavailable")
	ErrEmailConflict      = errors.New("account or email already used")
	ErrMailUnavailable    = errors.New("email service unavailable")
)

func normalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	a, err := mail.ParseAddress(email)
	local, _, ok := strings.Cut(email, "@")
	if err != nil || a.Address != email || !ok || len(email) > 254 || len(local) > 64 || strings.Count(email, "@") != 1 || strings.ContainsAny(email, "\r\n") {
		return "", ErrProfileEmailDomain
	}
	return email, nil
}

func checkDomain(tx *gorm.DB, email string) error {
	_, domain, _ := strings.Cut(email, "@")
	// Keep the selected type and item enabled through the account write.
	var id int64
	r := tx.Raw(`SELECT i.id FROM sys_dict_item i JOIN sys_dict_type d ON d.id=i.type_id
 WHERE d.code=? AND d.status='ENABLED' AND i.status='ENABLED' AND lower(i.value)=?
 LIMIT 1 FOR SHARE OF d,i`, ProfileEmailDomainDictionary, domain).Scan(&id)
	if r.Error != nil {
		return r.Error
	}
	if id == 0 {
		return ErrProfileEmailDomain
	}
	return nil
}

// Read policy from PostgreSQL even if the display cache has not expired.
// Registration holds the shared policy lock and configuration row locks until commit.
func checkReservedName(tx *gorm.DB, name string) error {
	var raw []byte
	if err := tx.Raw("SELECT value->'reserved_names' FROM sys_config WHERE type='user' AND key='registration' FOR SHARE").Row().Scan(&raw); err != nil {
		return err
	}
	var reserved []string
	if err := json.Unmarshal(raw, &reserved); err != nil {
		return err
	}
	for _, entry := range reserved {
		if strings.EqualFold(strings.TrimSpace(entry), strings.TrimSpace(name)) {
			return ErrReservedName
		}
	}
	return nil
}
func registrationRole(tx *gorm.DB) (int64, error) {
	return registrationRoleFor(tx, RegisterEnabled)
}
func registrationRoleFor(tx *gorm.DB, key string) (int64, error) {
	var role int64
	field := "email_enabled"
	if key == SMSRegisterEnabled {
		field = "sms_enabled"
	}
	r := tx.Raw(`SELECT r.id FROM sys_config c JOIN sys_role r ON r.code=c.value->>'default_role'
 WHERE c.type='user' AND c.key='registration' AND c.value->'enabled'='true'::jsonb AND c.value->?::text='true'::jsonb
 AND r.code<>'SUPER_ADMIN' AND r.status='ENABLED'
 AND EXISTS(SELECT 1 FROM sys_setup_state WHERE id=1 AND initialized_at IS NOT NULL)
 AND NOT EXISTS(SELECT 1 FROM sys_role_permission WHERE role_id=r.id)
 FOR SHARE OF c,r`, field).Scan(&role)
	if r.Error != nil {
		return 0, r.Error
	}
	if role == 0 {
		return 0, ErrRegistrationClosed
	}
	return role, nil
}

func (u Users) RegistrationAvailable(ctx context.Context) (bool, error) {
	if !u.MailAvailable(ctx) {
		return false, nil
	}
	_, err := registrationRole(u.DB.WithContext(ctx))
	if errors.Is(err, ErrRegistrationClosed) {
		return false, nil
	}
	return err == nil, err
}

func challenge(purpose, email string, user auth.Account) verification.Challenge {
	return verification.Challenge{Purpose: purpose, Destination: email, Subject: fmt.Sprintf("%d:%d:%d", user.ID, user.SessionVersion, user.Version)}
}

func recoveryUser(tx *gorm.DB, email string) (auth.Account, error) {
	var user auth.Account
	r := tx.Raw(`SELECT id,session_version,version FROM sys_user WHERE email_verified AND lower(email)=?
 AND status='ENABLED' AND activation_code_hash IS NULL`, email).Scan(&user)
	return user, r.Error
}

func (u Users) SendCode(ctx context.Context, p Parameters, purpose, raw, ip string, actor auth.Account) (int64, error) {
	if !u.MailAvailable(ctx) {
		return 0, ErrMailUnavailable
	}
	email, err := normalizeEmail(raw)
	if err != nil {
		return 0, err
	}
	db := u.DB.WithContext(ctx)
	var action string
	switch purpose {
	case Register:
		if _, err = registrationRole(db); err != nil {
			return 0, err
		}
		action = "注册账号"
	case Recover:
		actor, err = recoveryUser(db, email)
		if err != nil {
			return 0, err
		}
		action = "重置密码"
	case PasswordChange:
		if actor.ID == 0 || !actor.EmailVerified || !strings.EqualFold(email, actor.Email) {
			return 0, verification.ErrInvalid
		}
		action = "修改登录密码"
	case Bind:
		if actor.ID == 0 {
			return 0, auth.ErrSession
		}
		action = "绑定邮箱"
	default:
		return 0, verification.ErrInvalid
	}
	if purpose != Recover && purpose != PasswordChange {
		if err = checkDomain(db, email); err != nil {
			return 0, err
		}
	}
	timing, err := p.settings.Get(ctx, verificationGroup)
	if err != nil {
		return 0, err
	}
	ttl, interval := timing.TTL, timing.Interval
	err = u.Codes.Issue(ctx, challenge(purpose, email, actor), ip, ttl, interval, func(code string) error {
		// Unknown recipients have the same response and rate limits.
		if purpose == Recover && actor.ID == 0 {
			return nil
		}
		if err := u.sendMail(ctx, delivery.Message{To: email, Subject: "Zelior · " + action, Text: fmt.Sprintf("您正在%s，验证码为 %s，%d 秒内有效。请勿转发，如非本人操作请忽略。", action, code, ttl)}); err != nil {
			return ErrMailUnavailable
		}
		return nil
	})
	return interval, err
}

func (u Users) ChangePassword(ctx context.Context, actor auth.Account, requestID, current, next, code string) error {
	start := time.Now()
	db := u.DB.WithContext(ctx)
	var user auth.Account
	if err := db.Table("sys_user").Select("password_hash").Where("id=? AND version=? AND session_version=?", actor.ID, actor.Version, actor.SessionVersion).Take(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return auth.ErrSession
		}
		return err
	}
	if !user.MatchesPassword(current) {
		return auth.ErrCredentials
	}
	if actor.Email == "" || !actor.EmailVerified {
		return verification.ErrInvalid
	}
	email := strings.ToLower(actor.Email)
	if err := u.Codes.Consume(ctx, challenge(PasswordChange, email, actor), code); err != nil {
		return err
	}
	hash := auth.HashPassword(next)
	return db.Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		if err := auth.CheckAccount(tx, actor); err != nil {
			return err
		}
		update := tx.Exec(`UPDATE sys_user SET password_hash=?,session_version=session_version+1,version=version+1,updated_at=now()
 WHERE id=? AND session_version=? AND version=? AND status='ENABLED' AND email_verified AND lower(email)=?`, hash, actor.ID, actor.SessionVersion, actor.Version, email)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return auth.ErrSession
		}
		return auditWrite(tx, requestID, actor.ID, PasswordUpdate, "USER", actor.ID, start)
	})
}

func emailConflict(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && (pg.ConstraintName == "sys_user_verified_email_idx" || pg.ConstraintName == "sys_user_username_key") {
		return ErrEmailConflict
	}
	return err
}

func (u Users) RegisterAccount(ctx context.Context, requestID, username, raw, code, password string) error {
	start := time.Now()
	email, err := normalizeEmail(raw)
	if err != nil {
		return err
	}
	if username == "" || strings.Contains(username, "@") || strings.ContainsFunc(username, unicode.IsControl) {
		return ErrEmailConflict
	}
	db := u.DB.WithContext(ctx)
	if ok, err := u.RegistrationAvailable(ctx); err != nil {
		return err
	} else if !ok {
		return ErrRegistrationClosed
	}
	if err = checkDomain(db, email); err != nil {
		return err
	}
	if err = checkReservedName(db, username); err != nil {
		return err
	}
	if err = u.Codes.Consume(ctx, challenge(Register, email, auth.Account{}), code); err != nil {
		return err
	}
	hash := auth.HashPassword(password)
	return emailConflict(db.Transaction(func(tx *gorm.DB) error {
		if err := lockPolicyShared(tx); err != nil {
			return err
		}
		role, err := registrationRole(tx)
		if err != nil {
			return err
		}
		if err = checkReservedName(tx, username); err != nil {
			return err
		}
		if err = checkDomain(tx, email); err != nil {
			return err
		}
		var id int64
		if err = tx.Raw(`INSERT INTO sys_user(username,display_name,email,email_verified,password_hash)
 VALUES(?,?,?,true,?) RETURNING id`, username, username, email, hash).Row().Scan(&id); err != nil {
			return err
		}
		if err = tx.Exec("INSERT INTO sys_user_role(user_id,role_id) VALUES(?,?)", id, role).Error; err != nil {
			return err
		}
		return auditWrite(tx, requestID, id, "account:register", "USER", id, start)
	}))
}

func (u Users) RecoverPassword(ctx context.Context, requestID, raw, code, password string) error {
	start := time.Now()
	if !u.MailAvailable(ctx) {
		return ErrMailUnavailable
	}
	email, err := normalizeEmail(raw)
	if err != nil {
		return err
	}
	db := u.DB.WithContext(ctx)
	user, err := recoveryUser(db, email)
	if err != nil {
		return err
	}
	if err = u.Codes.Consume(ctx, challenge(Recover, email, user), code); err != nil {
		return err
	}
	if user.ID == 0 {
		return verification.ErrInvalid
	}
	hash := auth.HashPassword(password)
	return db.Transaction(func(tx *gorm.DB) error {
		r := tx.Exec(`UPDATE sys_user SET password_hash=?,session_version=session_version+1,version=version+1,updated_at=now()
 WHERE id=? AND version=? AND session_version=? AND email_verified AND lower(email)=? AND status='ENABLED' AND activation_code_hash IS NULL`, hash, user.ID, user.Version, user.SessionVersion, email)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return verification.ErrInvalid
		}
		return auditWrite(tx, requestID, user.ID, "account:recover", "USER", user.ID, start)
	})
}
