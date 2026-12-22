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
	AccessEvents *AccessEvents
	DB           *gorm.DB
	Redis        *redis.Client
	Key          []byte
	Prefix       string
	Idle         time.Duration
	Lifetime     time.Duration
}

type Account struct {
	DeviceID           int64    `json:"-" gorm:"->"`
	Avatar             string   `json:"avatar,omitempty"`
	ID                 int64    `json:"id,string"`
	Username           string   `json:"username"`
	DisplayName        string   `json:"display_name"`
	Version            int64    `json:"version"`
	Bio                string   `json:"bio,omitempty"`
	ProfileLinkIcons   []string `json:"profile_link_icons,omitempty" gorm:"serializer:json;type:jsonb"`
	ProfileLinks       []string `json:"profile_links,omitempty" gorm:"serializer:json;type:jsonb"`
	Email              string   `json:"email,omitempty"`
	EmailVerified      bool     `json:"email_verified"`
	Birthday           string   `json:"birthday,omitempty" format:"date"`
	VerifiedPhone      string   `json:"-"`
	PhoneVerified      bool     `json:"phone_verified"`
	PhoneNumber        string   `json:"phone_number,omitempty"`
	Location           string   `json:"location,omitempty"`
	PasswordHash       string   `json:"-"`
	Status             string   `json:"-"`
	SessionVersion     int64    `json:"-"`
	ActivationRequired bool     `json:"-"`
}

const AccountAvatarColumn = "COALESCE((SELECT f.public_path FROM site_user_avatar v JOIN site_attachment f ON f.id=v.attachment_id WHERE v.user_id=sys_user.id),'') AS avatar"
const AccountProfileColumns = `id, username, display_name, version, session_version, status, bio,
	profile_links, profile_link_icons, email, email_verified, COALESCE(to_char(birthday, 'YYYY-MM-DD'), '') AS birthday, phone_number, verified_phone, verified_phone<>'' AS phone_verified, location, ` + AccountAvatarColumn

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
	SessionID string    `json:"-"`
	Token     string    `json:"token"`
	TokenType string    `json:"token_type"`
	ExpiresAt time.Time `json:"expires_at"`
	UserID    int64     `json:"-"`
	Reason    string    `json:"-"`
}

type session struct {
	LastSeen int64 `json:"last_seen"`
	UserID   int64 `json:"user_id"`
	Version  int64 `json:"version"`
}

func (s *Service) Login(ctx context.Context, username, password string) (LoginResult, error) {
	defer requestlog.Record(ctx, requestlog.Authentication, time.Now())
	user, result, err := s.CheckCredentials(ctx, username, password)
	if err != nil {
		return result, err
	}
	return s.IssueSession(ctx, user)
}

// IssueSession starts a browser session only after the caller authenticated the account.
func (s *Service) IssueSession(ctx context.Context, user Account) (LoginResult, error) {
	result := LoginResult{UserID: user.ID}
	if user.ID <= 0 || user.Status != "ENABLED" || user.ActivationRequired {
		return result, ErrCredentials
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
	data, err := json.Marshal(session{UserID: user.ID, Version: user.SessionVersion, LastSeen: now.Unix()})
	if err != nil {
		return result, err
	}
	if err := s.Redis.Set(ctx, rediskey.Session(s.Prefix, sid), data, min(s.Idle, time.Until(expires))).Err(); err != nil {
		return result, err
	}
	if err := s.registerDevice(ctx, user, sid, now, expires); err != nil {
		_ = s.Logout(context.WithoutCancel(ctx), sid)
		return result, err
	}
	result.SessionID = sid
	result.Token, result.TokenType, result.ExpiresAt = token, "Bearer", expires
	return result, nil
}

// CheckCredentials verifies a local account without issuing an admin session.
func (s *Service) CheckCredentials(ctx context.Context, username, password string) (Account, LoginResult, error) {
	var user Account
	query := s.DB.WithContext(ctx).Table("sys_user").Select("*, " + AccountAvatarColumn + ", activation_code_hash IS NOT NULL AS activation_required")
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
	return s.authenticate(ctx, raw, true)
}

// ObserveSession checks an idle page without keeping the session alive.
func (s *Service) ObserveSession(ctx context.Context, raw string) (Account, string, error) {
	return s.authenticate(ctx, raw, false)
}

func (s *Service) authenticate(ctx context.Context, raw string, renew bool) (Account, string, error) {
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
		Select(AccountProfileColumns+", activation_code_hash IS NOT NULL AS activation_required, COALESCE((SELECT CASE WHEN revoked_at IS NULL THEN id ELSE -1 END FROM sys_login_device WHERE session_id=? AND user_id=sys_user.id),0) AS device_id", claims.SessionID).
		Take(&user, stored.UserID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return Account{}, "", ErrSession
	}
	if err != nil {
		return Account{}, "", err
	}
	if user.DeviceID < 0 || user.Status != "ENABLED" || user.ActivationRequired || user.SessionVersion != stored.Version {
		return Account{}, "", ErrSession
	}
	// Only renew an existing Redis key. A concurrent logout must not recreate a session.
	ttl := min(s.Idle, time.Until(claims.ExpiresAt.Time))
	if ttl <= 0 {
		return Account{}, "", ErrSession
	}
	if !renew {
		return user, claims.SessionID, nil
	}
	if user.DeviceID == 0 && claims.IssuedAt != nil {
		// Adopt pre-upgrade sessions on their next interactive request.
		if err := s.registerDevice(ctx, user, claims.SessionID, claims.IssuedAt.Time, claims.ExpiresAt.Time); err != nil {
			return Account{}, "", err
		}
	}
	stored.LastSeen = time.Now().Unix()
	updated, err := json.Marshal(stored)
	if err != nil {
		return Account{}, "", err
	}
	alive, err := s.Redis.SetXX(ctx, key, updated, ttl).Result()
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
