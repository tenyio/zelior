package openplatform

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"regexp"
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

const (
	FlowLifetime    = 10 * time.Minute
	BrowserLifetime = 8 * time.Hour
	accessLifetime  = 5 * time.Minute
	codeLifetime    = 2 * time.Minute
	refreshIdle     = 7 * 24 * time.Hour
	grantLifetime   = 30 * 24 * time.Hour
)

type ProtocolError string

func (e ProtocolError) Error() string { return string(e) }

const (
	InvalidRequest      ProtocolError = "invalid_request"
	InvalidClient       ProtocolError = "invalid_client"
	InvalidScope        ProtocolError = "invalid_scope"
	InvalidGrant        ProtocolError = "invalid_grant"
	ConsentRequired     ProtocolError = "consent_required"
	InvalidToken        ProtocolError = "invalid_token"
	UnsupportedGrant    ProtocolError = "unsupported_grant_type"
	UnsupportedResponse ProtocolError = "unsupported_response_type"
)

type Provider struct {
	Registry
	OnAuditCommitted func(context.Context)
	Issuer           string
	Redis            *redis.Client
	Prefix           string
	key              *rsa.PrivateKey
	keyID            string
	keys             []map[string]string
}

// Protocol audits can commit during GET or before a later protocol error.
func (p *Provider) auditCommitted(ctx context.Context) {
	if p.OnAuditCommitted != nil {
		p.OnAuditCommitted(ctx)
	}
}

func NewProvider(registry Registry, store *redis.Client, prefix, issuer, keyFile, previousFile string) (*Provider, error) {
	if !validOrigin(issuer, registry.Development) {
		return nil, errors.New("open_platform.issuer must be an HTTPS origin (loopback HTTP allowed in development)")
	}
	pem, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, errors.New("cannot read open platform signing key file")
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	if err != nil || key.N.BitLen() < 2048 {
		return nil, errors.New("open platform signing key must be an RSA private key of at least 2048 bits")
	}
	current := publicJWK(&key.PublicKey)
	p := &Provider{Registry: registry, Issuer: issuer, Redis: store, Prefix: prefix, key: key, keyID: current["kid"], keys: []map[string]string{current}}
	if previousFile != "" {
		pem, err := os.ReadFile(previousFile)
		if err != nil {
			return nil, errors.New("cannot read previous open platform public key file")
		}
		old, err := jwt.ParseRSAPublicKeyFromPEM(pem)
		if err != nil || old.N.BitLen() < 2048 {
			return nil, errors.New("previous open platform key must be an RSA public key of at least 2048 bits")
		}
		previous := publicJWK(old)
		if previous["kid"] != p.keyID {
			p.keys = append(p.keys, previous)
		}
	}
	return p, nil
}

func publicJWK(key *rsa.PublicKey) map[string]string {
	encode := base64.RawURLEncoding.EncodeToString
	return map[string]string{
		"kty": "RSA", "alg": "RS256", "use": "sig", "kid": encode(x509KeyDigest(key)),
		"n": encode(key.N.Bytes()), "e": encode(big.NewInt(int64(key.E)).Bytes()),
	}
}

func x509KeyDigest(key *rsa.PublicKey) []byte {
	sum := sha256.Sum256(x509.MarshalPKCS1PublicKey(key))
	return sum[:]
}

func (p *Provider) Metadata() map[string]any {
	return map[string]any{
		"issuer": p.Issuer, "authorization_endpoint": p.Issuer + "/oauth/authorize",
		"token_endpoint": p.Issuer + "/oauth/token", "userinfo_endpoint": p.Issuer + "/oauth/userinfo",
		"jwks_uri": p.Issuer + "/oauth/jwks", "revocation_endpoint": p.Issuer + "/oauth/revoke",
		"response_types_supported": []string{"code"}, "response_modes_supported": []string{"query"},
		"subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported": []string{"S256"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported":      []string{"none", "client_secret_basic"},
		"revocation_endpoint_auth_methods_supported": []string{"none", "client_secret_basic"},
		"scopes_supported":                           supportedScopes,
		"claims_supported":                           []string{"sub", "iss", "aud", "exp", "iat", "nonce", "name", "preferred_username"},
		"request_parameter_supported":                false, "request_uri_parameter_supported": false,
	}
}

func (p *Provider) JWKS() map[string]any { return map[string]any{"keys": p.keys} }

type AuthorizeInput struct {
	ClientID, RedirectURI, ResponseType, Scope, State, Nonce, Challenge, Method, Prompt string
}

type Flow struct {
	Request              AuthorizeInput
	ClientVersion        int64
	BrowserDigest        string
	ConsentSessionDigest string
}

var pkcePattern = regexp.MustCompile(`^[a-zA-Z0-9._~-]{43,128}$`)

func (p *Provider) ValidateAuthorization(ctx context.Context, in AuthorizeInput) (Client, bool, error) {
	client, err := enabledClient(p.DB.WithContext(ctx), in.ClientID, false)
	if err != nil || !client.allowsRedirect(in.RedirectURI) {
		if err == nil {
			err = InvalidRequest
		}
		return Client{}, false, err
	}
	rawChallenge, err := base64.RawURLEncoding.Strict().DecodeString(in.Challenge)
	if in.Method != "S256" || err != nil || len(rawChallenge) != sha256.Size || !validOpaque(in.State, 1, 512) ||
		!validOpaque(in.Nonce, 1, 512) || len(in.Scope) > 100 ||
		!slices.Contains([]string{"", "none", "login", "consent"}, in.Prompt) {
		return client, false, InvalidRequest
	}
	if in.ResponseType != "code" {
		return client, true, UnsupportedResponse
	}
	scopes := strings.Fields(in.Scope)
	if !slices.Contains(scopes, "openid") || !approved(scopes, supportedScopes) || !approved(scopes, client.Scopes) {
		return client, true, InvalidScope
	}
	return client, true, nil
}

func approved(requested, approvedScopes []string) bool {
	return !slices.ContainsFunc(requested, func(scope string) bool { return !slices.Contains(approvedScopes, scope) })
}

func validOpaque(value string, minLength, maxLength int) bool {
	if len(value) < minLength || len(value) > maxLength {
		return false
	}
	return strings.IndexFunc(value, func(r rune) bool { return r < 33 || r > 126 }) < 0
}

func (p *Provider) flowKey(id string) string    { return rediskey.OpenFlow(p.Prefix, digest(id)) }
func (p *Provider) browserKey(id string) string { return rediskey.OpenBrowser(p.Prefix, digest(id)) }

func (p *Provider) StartFlow(ctx context.Context, in AuthorizeInput, client Client, browser, authenticatedSession string) (string, error) {
	id := rand.Text()
	flow := Flow{Request: in, ClientVersion: client.Version, BrowserDigest: digest(browser)}
	if authenticatedSession != "" {
		flow.ConsentSessionDigest = digest(authenticatedSession)
	}
	data, err := json.Marshal(flow)
	if err != nil {
		return "", err
	}
	return id, p.Redis.Set(ctx, p.flowKey(id), data, FlowLifetime).Err()
}

func (f Flow) CanConfirm(session string) bool {
	return session != "" && equal(f.ConsentSessionDigest, digest(session))
}

func (p *Provider) ReadFlow(ctx context.Context, id, browser string) (Flow, error) {
	if !validOpaque(id, 26, 26) || !validOpaque(browser, 26, 26) {
		return Flow{}, InvalidRequest
	}
	data, err := p.Redis.Get(ctx, p.flowKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return Flow{}, InvalidRequest
	}
	if err != nil {
		return Flow{}, err
	}
	var flow Flow
	if err := json.Unmarshal(data, &flow); err != nil {
		return Flow{}, err
	}
	if !equal(flow.BrowserDigest, digest(browser)) {
		return Flow{}, InvalidRequest
	}
	return flow, nil
}

func (p *Provider) ConsumeFlow(ctx context.Context, id string) error {
	count, err := p.Redis.Del(ctx, p.flowKey(id)).Result()
	if err == nil && count != 1 {
		return InvalidRequest
	}
	return err
}

type browserSession struct{ UserID, Version int64 }

func (p *Provider) StartBrowser(ctx context.Context, account auth.Account, previous string) (string, error) {
	id := rand.Text()
	data, err := json.Marshal(browserSession{account.ID, account.SessionVersion})
	if err != nil {
		return "", err
	}
	_, err = p.Redis.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, p.browserKey(id), data, BrowserLifetime)
		if previous != "" {
			pipe.Del(ctx, p.browserKey(previous))
		}
		return nil
	})
	return id, err
}

func (p *Provider) BrowserAccount(ctx context.Context, id string) (auth.Account, error) {
	if id == "" {
		return auth.Account{}, auth.ErrSession
	}
	data, err := p.Redis.Get(ctx, p.browserKey(id)).Bytes()
	if errors.Is(err, redis.Nil) {
		return auth.Account{}, auth.ErrSession
	}
	if err != nil {
		return auth.Account{}, err
	}
	var session browserSession
	if err := json.Unmarshal(data, &session); err != nil {
		return auth.Account{}, err
	}
	return activeAccount(p.DB.WithContext(ctx), session.UserID, session.Version, false)
}

func (p *Provider) HasConsent(ctx context.Context, user int64, client Client, scope string) (bool, error) {
	return hasConsent(p.DB.WithContext(ctx), user, client.ID, scope)
}

func hasConsent(tx *gorm.DB, user, clientID int64, scope string) (bool, error) {
	var saved string
	err := tx.Raw("SELECT COALESCE((SELECT scopes FROM open_consent WHERE user_id = ? AND client_id = ?), '')",
		user, clientID).Row().Scan(&saved)
	return err == nil && approved(strings.Fields(scope), strings.Fields(saved)), err
}

type ConsentDecision int

const (
	DenyConsent ConsentDecision = iota
	ApproveConsent
	ReuseConsent
)

func (p *Provider) Complete(ctx context.Context, audit Audit, flow Flow, decision ConsentDecision) (string, error) {
	in := flow.Request
	var code authorizationCode
	err := p.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		client, err := enabledClient(tx, in.ClientID, true)
		if err != nil {
			return err
		}
		if client.Version != flow.ClientVersion || !client.allowsRedirect(in.RedirectURI) ||
			!approved(strings.Fields(in.Scope), supportedScopes) || !approved(strings.Fields(in.Scope), client.Scopes) {
			return InvalidRequest
		}
		if _, err := activeAccount(tx, audit.Actor.ID, audit.Actor.SessionVersion, true); err != nil {
			return err
		}
		switch decision {
		case DenyConsent:
			return record(tx, audit, "open:authorization:deny", "OPEN_CLIENT", client.ID)
		case ApproveConsent:
			if err := tx.Exec(`INSERT INTO open_consent (user_id, client_id, scopes) VALUES (?, ?, ?)
				ON CONFLICT (user_id, client_id) DO UPDATE SET scopes = EXCLUDED.scopes`, audit.Actor.ID, client.ID, in.Scope).Error; err != nil {
				return err
			}
		case ReuseConsent:
			consent, err := hasConsent(tx, audit.Actor.ID, client.ID, in.Scope)
			if err != nil {
				return err
			}
			if !consent {
				return ConsentRequired
			}
		default:
			return InvalidRequest
		}
		code = authorizationCode{
			ClientID: client.ID, ClientVersion: client.Version,
			UserID: audit.Actor.ID, SessionVersion: audit.Actor.SessionVersion,
			RedirectURI: in.RedirectURI, Scopes: in.Scope, Nonce: in.Nonce, Challenge: in.Challenge,
		}
		return record(tx, audit, "open:authorization:allow", "OPEN_CLIENT", client.ID)
	})
	if err == nil {
		p.auditCommitted(ctx)
	}
	if err != nil || decision == DenyConsent {
		return "", err
	}
	code.ExpiresAt = time.Now().UTC().Add(codeLifetime)
	raw := redisCodePrefix + rand.Text()
	data, err := json.Marshal(code)
	if err != nil {
		return "", err
	}
	if err := p.Redis.Set(ctx, rediskey.OpenCode(p.Prefix, digest(raw)), data, codeLifetime).Err(); err != nil {
		return "", err
	}
	return raw, nil
}

func enabledClient(tx *gorm.DB, clientID string, lock bool) (Client, error) {
	if !validOpaque(clientID, 1, 80) {
		return Client{}, InvalidClient
	}
	q := tx.Model(&Client{}).Select("open_client.*, a.name AS app_name").
		Joins("JOIN open_application a ON a.id = open_client.application_id").
		Where("open_client.client_id = ? AND open_client.enabled AND a.enabled", clientID)
	if lock {
		var appID int64
		if err := tx.Raw(`SELECT a.id FROM open_application a JOIN open_client c ON c.application_id = a.id
			WHERE a.enabled AND c.client_id = ? FOR SHARE OF a`, clientID).Row().Scan(&appID); err != nil {
			return Client{}, absent(err, InvalidClient)
		}
		q = q.Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "open_client"}}).
			Where("open_client.application_id = ?", appID)
	}
	var client Client
	err := q.Take(&client).Error
	return client, absent(err, InvalidClient)
}

func activeAccount(tx *gorm.DB, id, version int64, lock bool) (auth.Account, error) {
	q := tx.Table("sys_user").Select("id", "username", "display_name", "session_version").
		Where("status = 'ENABLED' AND activation_code_hash IS NULL AND session_version = ?", version)
	if lock {
		q = q.Clauses(clauseShare)
	}
	var user auth.Account
	err := q.Take(&user, id).Error
	return user, absent(err, auth.ErrSession)
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
