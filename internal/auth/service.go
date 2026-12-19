package auth

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"zelior/internal/rediskey"
	"zelior/internal/requestlog"
)

var (
	ErrCredentials = errors.New("invalid credentials")
	ErrSession     = errors.New("invalid session")
	ErrInitialized = errors.New("already initialized")
)

type Service struct {
	DB       *gorm.DB
	Redis    *redis.Client
	Key      []byte
	Prefix   string
	Idle     time.Duration
	Lifetime time.Duration
}

type Account struct {
	ID                 int64    `json:"id,string"`
	Username           string   `json:"username"`
	DisplayName        string   `json:"display_name"`
	Version            int64    `json:"version"`
	Bio                string   `json:"bio,omitempty"`
	ProfileLinks       []string `json:"profile_links,omitempty" gorm:"serializer:json;type:jsonb"`
	Email              string   `json:"email,omitempty"`
	EmailVerified      bool     `json:"email_verified"`
	Birthday           string   `json:"birthday,omitempty" format:"date"`
	PhoneNumber        string   `json:"phone_number,omitempty"`
	Location           string   `json:"location,omitempty"`
	PasswordHash       string   `json:"-"`
	Status             string   `json:"-"`
	SessionVersion     int64    `json:"-"`
	ActivationRequired bool     `json:"-"`
}

const AccountProfileColumns = `id, username, display_name, version, session_version, status, bio,
	profile_links, email, email_verified, COALESCE(to_char(birthday, 'YYYY-MM-DD'), '') AS birthday, phone_number, location`

type SetupInput struct {
	Username    string `json:"username" binding:"required,max=64"`
	DisplayName string `json:"display_name" binding:"required,max=100"`
	Password    string `json:"password" binding:"required,min=10,max=128"`
}

func (s *Service) Initialized(ctx context.Context) (bool, error) {
	var initialized bool
	err := s.DB.WithContext(ctx).Raw(`SELECT initialized_at IS NOT NULL FROM sys_setup_state WHERE id = 1`).Row().Scan(&initialized)
	return initialized, err
}

func (s *Service) Setup(ctx context.Context, in SetupInput) error {
	initialized, err := s.Initialized(ctx)
	if err != nil {
		return err
	}
	if initialized {
		return ErrInitialized
	}
	passwordHash := HashPassword(in.Password)
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var initialized bool
		if err := tx.Raw(`SELECT initialized_at IS NOT NULL FROM sys_setup_state WHERE id = 1 FOR UPDATE`).Row().Scan(&initialized); err != nil {
			return err
		}
		if initialized {
			return ErrInitialized
		}
		var userID int64
		if err := tx.Raw(`INSERT INTO sys_user (username, display_name, password_hash) VALUES (?, ?, ?) RETURNING id`,
			in.Username, in.DisplayName, passwordHash).Row().Scan(&userID); err != nil {
			return err
		}
		result := tx.Exec(`INSERT INTO sys_user_role (user_id, role_id) SELECT ?, id FROM sys_role WHERE code = 'SUPER_ADMIN'`, userID)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errors.New("missing built-in administrator role")
		}
		return tx.Exec(`UPDATE sys_setup_state SET initialized_at = now() WHERE id = 1`).Error
	})
}

type LoginResult struct {
	Token     string    `json:"token"`
	TokenType string    `json:"token_type"`
	ExpiresAt time.Time `json:"expires_at"`
	UserID    int64     `json:"-"`
	Reason    string    `json:"-"`
}

type session struct {
	UserID  int64 `json:"user_id"`
	Version int64 `json:"version"`
}

func (s *Service) Login(ctx context.Context, username, password string) (LoginResult, error) {
	defer requestlog.Record(ctx, requestlog.Authentication, time.Now())
	user, result, err := s.CheckCredentials(ctx, username, password)
	if err != nil {
		return result, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	expires := now.Add(s.Lifetime)
	sid := rand.Text()
	claims := jwt.RegisteredClaims{
		Issuer: "zelior", Audience: jwt.ClaimStrings{"zelior-admin"}, ID: sid,
		Subject: strconv.FormatInt(user.ID, 10), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(expires),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, browserClaims{RegisteredClaims: claims, SessionID: sid}).SignedString(s.Key)
	if err != nil {
		return result, err
	}
	data, err := json.Marshal(session{UserID: user.ID, Version: user.SessionVersion})
	if err != nil {
		return result, err
	}
	if err := s.Redis.Set(ctx, rediskey.Session(s.Prefix, sid), data, min(s.Idle, time.Until(expires))).Err(); err != nil {
		return result, err
	}
	result.Token, result.TokenType, result.ExpiresAt = token, "Bearer", expires
	return result, nil
}

// CheckCredentials verifies a local account without issuing an admin session.
func (s *Service) CheckCredentials(ctx context.Context, username, password string) (Account, LoginResult, error) {
	var user Account
	query := s.DB.WithContext(ctx).Table("sys_user").Select("*, activation_code_hash IS NOT NULL AS activation_required")
	if strings.Contains(username, "@") {
		// Existing literal usernames take priority over email aliases.
		query = query.Where(`username = ? OR (email_verified AND lower(email) = ?
 AND NOT EXISTS (SELECT 1 FROM sys_user WHERE username = ?))`, username, strings.ToLower(username), username)
	} else {
		query = query.Where("username = ?", username)
	}
	query = query.Take(&user)
	if errors.Is(query.Error, gorm.ErrRecordNotFound) {
		// Keep the password work comparable for unknown and known usernames.
		_ = HashPassword(password)
		return Account{}, LoginResult{Reason: "UNKNOWN_ACCOUNT"}, ErrCredentials
	}
	if query.Error != nil {
		return Account{}, LoginResult{}, query.Error
	}
	result := LoginResult{UserID: user.ID}
	if user.ActivationRequired {
		_ = HashPassword(password)
		result.Reason = "ACTIVATION_REQUIRED"
		if user.Status != "ENABLED" {
			result.Reason = "ACCOUNT_DISABLED"
		}
		return Account{}, result, ErrCredentials
	}
	if !passwordMatches(user.PasswordHash, password) {
		result.Reason = "WRONG_PASSWORD"
		return Account{}, result, ErrCredentials
	}
	if user.Status != "ENABLED" {
		result.Reason = "ACCOUNT_DISABLED"
		return Account{}, result, ErrCredentials
	}
	return user, result, nil
}

type browserClaims struct {
	jwt.RegisteredClaims
	SessionID string `json:"sid"`
}

func (s *Service) Authenticate(ctx context.Context, raw string) (Account, string, error) {
	defer requestlog.Record(ctx, requestlog.Authentication, time.Now())
	claims := new(browserClaims)
	_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return s.Key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("zelior"), jwt.WithAudience("zelior-admin"), jwt.WithExpirationRequired())
	if err != nil || claims.SessionID == "" {
		return Account{}, "", ErrSession
	}
	var stored session
	key := rediskey.Session(s.Prefix, claims.SessionID)
	data, err := s.Redis.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return Account{}, "", ErrSession
	}
	if err != nil {
		return Account{}, "", err
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		return Account{}, "", err
	}
	if claims.Subject != strconv.FormatInt(stored.UserID, 10) {
		return Account{}, "", ErrSession
	}
	var user Account
	err = s.DB.WithContext(ctx).Table("sys_user").
		Select(AccountProfileColumns+", activation_code_hash IS NOT NULL AS activation_required").
		Take(&user, stored.UserID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Account{}, "", ErrSession
	}
	if err != nil {
		return Account{}, "", err
	}
	if user.Status != "ENABLED" || user.ActivationRequired || user.SessionVersion != stored.Version {
		return Account{}, "", ErrSession
	}
	// EXPIRE only extends an existing session, so a concurrent logout cannot recreate it.
	ttl := min(s.Idle, time.Until(claims.ExpiresAt.Time))
	if ttl <= 0 {
		return Account{}, "", ErrSession
	}
	alive, err := s.Redis.PExpire(ctx, key, ttl).Result()
	if err != nil {
		return Account{}, "", err
	}
	if !alive {
		return Account{}, "", ErrSession
	}
	return user, claims.SessionID, nil
}

func (s *Service) Logout(ctx context.Context, sid string) error {
	return s.Redis.Del(ctx, rediskey.Session(s.Prefix, sid)).Err()
}

func (s *Service) ChangePassword(ctx context.Context, account Account, current, next string) error {
	var user Account
	if err := s.DB.WithContext(ctx).Table("sys_user").Select("id", "password_hash").Take(&user, account.ID).Error; err != nil {
		return err
	}
	if !passwordMatches(user.PasswordHash, current) {
		return ErrCredentials
	}
	result := s.DB.WithContext(ctx).Exec(`UPDATE sys_user SET password_hash = ?, session_version = session_version + 1,
		version = version + 1, updated_at = now() WHERE id = ? AND session_version = ? AND status = 'ENABLED'`,
		HashPassword(next), account.ID, account.SessionVersion)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrSession
	}
	return nil
}
