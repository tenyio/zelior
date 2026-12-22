package openplatform

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"zelior/internal/auth"
	"zelior/internal/rediskey"
)

const redisCodePrefix = "oc_"

var (
	clauseUpdate = clause.Locking{Strength: "UPDATE"}
	clauseShare  = clause.Locking{Strength: "SHARE"}
)

type TokenInput struct {
	ClientID, Secret, GrantType, Code, RedirectURI, Verifier, RefreshToken string
	Basic                                                                  bool
}

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	IDToken      string `json:"id_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
}

type authorizationCode struct {
	ClientID, UserID, SessionVersion, ClientVersion int64
	RedirectURI, Scopes, Nonce, Challenge           string
	ExpiresAt                                       time.Time
}

type grant struct {
	ID, ClientID, UserID, SessionVersion int64
	Scopes                               string
	ExpiresAt                            time.Time
	CodeDigest                           *string
}

type storedToken struct {
	Kind      string
	Used      bool
	ExpiresAt time.Time
}

func absent(err, fallback error) error {
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, gorm.ErrRecordNotFound) {
		return fallback
	}
	return err
}

func (p *Provider) authenticatedClient(tx *gorm.DB, in TokenInput, origin string) (Client, error) {
	client, err := enabledClient(tx, in.ClientID, true)
	if err != nil {
		return Client{}, err
	}
	if client.Kind == "WEB" {
		if !in.Basic || origin != "" || !equal(client.SecretDigest, digest(in.Secret)) {
			return Client{}, InvalidClient
		}
	} else if in.Basic || in.Secret != "" {
		return Client{}, InvalidClient
	}
	if !client.allowsOrigin(origin) {
		return Client{}, InvalidClient
	}
	return client, nil
}

func (c Client) allowsOrigin(origin string) bool {
	if c.Kind == "SPA" {
		return origin == "" || slices.Contains(c.Origins, origin)
	}
	return origin == ""
}

func (p *Provider) AllowOrigin(ctx context.Context, origin string) (bool, error) {
	if !validOrigin(origin, p.Development) {
		return false, nil
	}
	var allowed bool
	err := p.DB.WithContext(ctx).Raw(`SELECT EXISTS (SELECT 1 FROM open_client c JOIN open_application a ON a.id = c.application_id
		WHERE c.enabled AND a.enabled AND c.kind = 'SPA' AND c.origins @> jsonb_build_array(?::text))`, origin).Row().Scan(&allowed)
	return allowed, err
}

// TokenQuota reserves shared quota for a validated exchange before issuing tokens.
type TokenQuota func(ctx context.Context, clientID string) error

func (p *Provider) Token(ctx context.Context, in TokenInput, origin, requestID string, quota TokenQuota) (TokenResponse, error) {
	var result TokenResponse
	var reused bool
	err := p.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		client, err := p.authenticatedClient(tx, in, origin)
		if err != nil {
			return err
		}
		switch in.GrantType {
		case "authorization_code":
			result, err = p.exchangeCode(tx, client, in, quota)
		case "refresh_token":
			result, reused, err = p.refresh(tx, client, in.RefreshToken, requestID, quota)
		default:
			err = UnsupportedGrant
		}
		return err
	})
	if err == nil && reused {
		p.auditCommitted(ctx)
		err = InvalidGrant
	}
	if err == nil && in.GrantType == "authorization_code" {
		// The committed grant prevents replay even if Redis loses this deletion.
		_ = p.Redis.Del(ctx, rediskey.OpenCode(p.Prefix, digest(in.Code))).Err()
	}
	return result, err
}

func (p *Provider) exchangeCode(tx *gorm.DB, client Client, in TokenInput, quota TokenQuota) (TokenResponse, error) {
	if !strings.HasPrefix(in.Code, redisCodePrefix) || !validOpaque(in.Code, 20, 128) ||
		!pkcePattern.MatchString(in.Verifier) || !client.allowsRedirect(in.RedirectURI) {
		return TokenResponse{}, InvalidGrant
	}
	hash := digest(in.Code)
	code, err := p.readCode(tx.Statement.Context, hash)
	if err != nil {
		return TokenResponse{}, err
	}
	if code.ClientID != client.ID || !code.ExpiresAt.After(time.Now()) ||
		code.RedirectURI != in.RedirectURI || !equal(code.Challenge, digest(in.Verifier)) || code.ClientVersion != client.Version ||
		!approved(strings.Fields(code.Scopes), supportedScopes) {
		return TokenResponse{}, InvalidGrant
	}
	if _, err := activeAccount(tx, code.UserID, code.SessionVersion, true); err != nil {
		if errors.Is(err, auth.ErrSession) {
			err = InvalidGrant
		}
		return TokenResponse{}, err
	}
	g := grant{ClientID: client.ID, UserID: code.UserID, SessionVersion: code.SessionVersion, Scopes: code.Scopes,
		ExpiresAt: time.Now().UTC().Add(grantLifetime), CodeDigest: &hash}
	if client.Kind == "SPA" {
		g.ExpiresAt = time.Now().UTC().Add(accessLifetime)
	}
	if !code.ExpiresAt.After(time.Now()) {
		return TokenResponse{}, InvalidGrant
	}
	created := tx.Table("open_grant").Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "code_digest"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Neq{Column: "code_digest", Value: nil}}},
		DoNothing:   true,
	}).Create(&g)
	if created.Error != nil {
		return TokenResponse{}, created.Error
	}
	if created.RowsAffected != 1 {
		return TokenResponse{}, InvalidGrant
	}
	if quota != nil {
		if err := quota(tx.Statement.Context, client.ClientID); err != nil {
			return TokenResponse{}, err
		}
	}
	result, err := issueTokens(tx, g, client.Kind != "SPA")
	if err != nil {
		return TokenResponse{}, err
	}
	result.IDToken, err = p.signIDToken(tx, client.ClientID, g.UserID, code.Nonce)
	return result, err
}

func (p *Provider) readCode(ctx context.Context, hash string) (authorizationCode, error) {
	var code authorizationCode
	data, err := p.Redis.Get(ctx, rediskey.OpenCode(p.Prefix, hash)).Bytes()
	if errors.Is(err, redis.Nil) {
		return code, InvalidGrant
	}
	if err != nil {
		return code, err
	}
	err = json.Unmarshal(data, &code)
	return code, err
}

func (p *Provider) signIDToken(tx *gorm.DB, client string, userID int64, nonce string) (string, error) {
	if err := tx.Exec("INSERT INTO open_subject (user_id, subject) VALUES (?, ?) ON CONFLICT (user_id) DO NOTHING",
		userID, rand.Text()).Error; err != nil {
		return "", err
	}
	var subject string
	if err := tx.Raw("SELECT subject FROM open_subject WHERE user_id = ?", userID).Row().Scan(&subject); err != nil {
		return "", err
	}
	now := time.Now().UTC()
	claims := struct {
		jwt.RegisteredClaims
		Nonce string `json:"nonce"`
	}{jwt.RegisteredClaims{Issuer: p.Issuer, Subject: subject, Audience: jwt.ClaimStrings{client},
		IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(accessLifetime))}, nonce}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = p.keyID
	return token.SignedString(p.key)
}

func issueTokens(tx *gorm.DB, g grant, refresh bool) (TokenResponse, error) {
	now := time.Now().UTC()
	accessExpiry := now.Add(accessLifetime)
	if g.ExpiresAt.Before(accessExpiry) {
		accessExpiry = g.ExpiresAt
	}
	result := TokenResponse{
		AccessToken: rand.Text(), TokenType: "Bearer", Scope: g.Scopes, ExpiresIn: int(accessExpiry.Sub(now).Round(time.Second) / time.Second),
	}
	if err := storeToken(tx, result.AccessToken, g.ID, "access", accessExpiry); err != nil {
		return TokenResponse{}, err
	}
	if refresh {
		result.RefreshToken = rand.Text()
		expiry := now.Add(refreshIdle)
		if g.ExpiresAt.Before(expiry) {
			expiry = g.ExpiresAt
		}
		if err := storeToken(tx, result.RefreshToken, g.ID, "refresh", expiry); err != nil {
			return TokenResponse{}, err
		}
	}
	return result, nil
}

func storeToken(tx *gorm.DB, raw string, grantID int64, kind string, expiry time.Time) error {
	return tx.Exec("INSERT INTO open_token (digest, grant_id, kind, expires_at) VALUES (?, ?, ?, ?)",
		digest(raw), grantID, kind, expiry).Error
}

func (p *Provider) refresh(tx *gorm.DB, client Client, raw, requestID string, quota TokenQuota) (TokenResponse, bool, error) {
	if client.Kind == "SPA" || !validOpaque(raw, 20, 128) {
		return TokenResponse{}, false, InvalidGrant
	}
	hash := digest(raw)
	g, err := findTokenGrant(tx, client.ID, hash, "refresh", false)
	if err != nil {
		return TokenResponse{}, false, err
	}
	if !approved(strings.Fields(g.Scopes), supportedScopes) {
		return TokenResponse{}, false, InvalidGrant
	}
	user, err := activeAccount(tx, g.UserID, g.SessionVersion, true)
	if errors.Is(err, auth.ErrSession) {
		err = InvalidGrant
	}
	if err != nil {
		return TokenResponse{}, false, err
	}
	g, err = findTokenGrant(tx, client.ID, hash, "refresh", true)
	if err != nil {
		return TokenResponse{}, false, err
	}
	var token storedToken
	if err := tx.Table("open_token").Where("digest = ?", hash).Take(&token).Error; err != nil {
		return TokenResponse{}, false, absent(err, InvalidGrant)
	}
	if token.Used {
		return TokenResponse{}, true, revokeGrant(tx, Audit{Actor: user, RequestID: requestID}, g.ID, "open:grant:reuse")
	}
	if !token.ExpiresAt.After(time.Now()) {
		return TokenResponse{}, false, InvalidGrant
	}
	if quota != nil {
		if err := quota(tx.Statement.Context, client.ClientID); err != nil {
			return TokenResponse{}, false, err
		}
	}
	if err := tx.Exec("UPDATE open_token SET used = true WHERE digest = ?", hash).Error; err != nil {
		return TokenResponse{}, false, err
	}
	result, err := issueTokens(tx, g, true)
	return result, false, err
}

func findTokenGrant(tx *gorm.DB, clientID int64, hash, kind string, lock bool) (grant, error) {
	var g grant
	query := `SELECT g.id, g.client_id, g.user_id, g.session_version, g.scopes, g.expires_at
		FROM open_grant g JOIN open_token t ON t.grant_id = g.id WHERE t.digest = ? AND t.kind = ?
		AND g.client_id = ? AND NOT g.revoked AND g.expires_at > now()`
	if lock {
		query += " FOR UPDATE OF g"
	}
	result := tx.Raw(query, hash, kind, clientID).Scan(&g)
	if result.Error != nil {
		return grant{}, result.Error
	}
	if result.RowsAffected != 1 {
		return grant{}, InvalidGrant
	}
	return g, nil
}

func revokeGrant(tx *gorm.DB, audit Audit, grantID int64, operation string) error {
	if err := tx.Exec("UPDATE open_grant SET revoked = true WHERE id = ?", grantID).Error; err != nil {
		return err
	}
	return record(tx, audit, operation, "OPEN_GRANT", grantID)
}

func (p *Provider) Revoke(ctx context.Context, in TokenInput, origin, raw, requestID string) error {
	var audited bool
	err := p.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		client, err := p.authenticatedClient(tx, in, origin)
		if err != nil {
			return err
		}
		if !validOpaque(raw, 20, 128) {
			return nil
		}
		hash := digest(raw)
		g, err := findTokenGrant(tx, client.ID, hash, "refresh", true)
		if err == nil {
			audited = true
			return revokeGrant(tx, Audit{Actor: auth.Account{ID: g.UserID}, RequestID: requestID}, g.ID, RevokeGrantOperation)
		}
		if !errors.Is(err, InvalidGrant) {
			return err
		}
		g, err = findTokenGrant(tx, client.ID, hash, "access", true)
		if errors.Is(err, InvalidGrant) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM open_token WHERE digest = ?", hash).Error; err != nil {
			return err
		}
		audited = true
		return record(tx, Audit{Actor: auth.Account{ID: g.UserID}, RequestID: requestID}, "open:access:revoke", "OPEN_GRANT", g.ID)
	})
	if err == nil && audited {
		p.auditCommitted(ctx)
	}
	return err
}

type tokenIdentity struct {
	GrantedScopes, Subject, Username, DisplayName string
	UserID, SessionVersion                        int64
	Client
}

func (p *Provider) identity(tx *gorm.DB, raw, origin string) (tokenIdentity, error) {
	if !validOpaque(raw, 20, 128) {
		return tokenIdentity{}, InvalidToken
	}
	var identity tokenIdentity
	result := tx.Raw(`SELECT c.*, g.scopes AS granted_scopes, g.user_id, g.session_version, s.subject, u.username, u.display_name
		FROM open_token t JOIN open_grant g ON g.id = t.grant_id JOIN open_subject s ON s.user_id = g.user_id
		JOIN sys_user u ON u.id = g.user_id JOIN open_client c ON c.id = g.client_id
		JOIN open_application a ON a.id = c.application_id
		WHERE t.digest = ? AND t.kind = 'access' AND t.expires_at > now() AND g.expires_at > now()
		AND NOT g.revoked AND c.enabled AND a.enabled AND u.status = 'ENABLED' AND u.activation_code_hash IS NULL
		AND u.session_version = g.session_version`, digest(raw)).Scan(&identity)
	if result.Error != nil {
		return tokenIdentity{}, result.Error
	}
	if result.RowsAffected != 1 || !identity.Client.allowsOrigin(origin) {
		return tokenIdentity{}, InvalidToken
	}
	return identity, nil
}

type UserInfo struct {
	Subject           string `json:"sub"`
	Name              string `json:"name,omitempty"`
	PreferredUsername string `json:"preferred_username,omitempty"`
}

func (p *Provider) UserInfo(ctx context.Context, raw, origin string) (UserInfo, error) {
	identity, err := p.identity(p.DB.WithContext(ctx), raw, origin)
	if err != nil {
		return UserInfo{}, err
	}
	user := UserInfo{Subject: identity.Subject}
	if slices.Contains(strings.Fields(identity.GrantedScopes), "profile") {
		user.Name, user.PreferredUsername = identity.DisplayName, identity.Username
	}
	return user, nil
}

func (p *Provider) Cleanup(ctx context.Context) error {
	return p.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, query := range []string{
			"DELETE FROM open_token WHERE digest IN (SELECT digest FROM open_token WHERE kind = 'access' AND expires_at <= now() LIMIT 1000)",
			"DELETE FROM open_grant WHERE id IN (SELECT id FROM open_grant WHERE expires_at <= now() LIMIT 1000)",
		} {
			if err := tx.Exec(query).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
