package httpapi

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"zelior/internal/auth"
	"zelior/internal/openplatform"
	"zelior/internal/rediskey"
)

func openTestKey(t testing.TB) (string, *rsa.PublicKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(t.TempDir(), "oidc.pem")
	encoded := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(keyFile, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	return keyFile, &key.PublicKey
}

func testOpenAuthorizationCodeRedis(t *testing.T, db *gorm.DB, cache *redis.Client, prefix string,
	request func(string, string, any, string, int) *httptest.ResponseRecorder, admin string, deleteClient bool,
) {
	t.Helper()
	ctx := t.Context()
	keyFile, _ := openTestKey(t)
	provider, err := openplatform.NewProvider(openplatform.Registry{DB: db, Development: true},
		cache, prefix, "http://127.0.0.1:8090", keyFile, "")
	if err != nil {
		t.Fatal(err)
	}
	const base = "/api/v1/open-applications"
	var app struct{ Data openplatform.Application }
	response := request(http.MethodPost, base, openplatform.ApplicationInput{Name: "Redis code fixture", Enabled: true}, admin, http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &app); err != nil {
		t.Fatal(err)
	}
	appPath := fmt.Sprintf("%s/%d", base, app.Data.ID)
	var client struct{ Data openplatform.ClientResult }
	response = request(http.MethodPost, appPath+"/clients", openplatform.ClientInput{
		Name: "Desktop", Kind: "DESKTOP", Enabled: true, RedirectURIs: []string{"http://127.0.0.1/callback"}, Scopes: []string{"openid", "profile"},
	}, admin, http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &client); err != nil {
		t.Fatal(err)
	}
	var actor auth.Account
	if err := db.Table("sys_user").Select("id", "session_version").Where("username = 'admin'").Take(&actor).Error; err != nil {
		t.Fatal(err)
	}
	verifier := rand.Text() + rand.Text()
	input := openplatform.AuthorizeInput{
		ClientID: client.Data.ClientID, RedirectURI: "http://127.0.0.1:51000/callback",
		Scope: "openid profile", Nonce: rand.Text(), Challenge: codeHash(verifier),
	}
	flow := openplatform.Flow{Request: input, ClientVersion: client.Data.Version}
	audit := openplatform.Audit{Actor: actor, RequestID: "redis-code-fixture"}
	code, err := provider.Complete(ctx, audit, flow, openplatform.ApproveConsent)
	if err != nil {
		t.Fatal(err)
	}
	redisKey := rediskey.OpenCode(prefix, codeHash(code))
	data, err := cache.Get(ctx, redisKey).Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if ttl, err := cache.PTTL(ctx, redisKey).Result(); err != nil || ttl <= 0 || ttl > 2*time.Minute {
		t.Fatalf("invalid code TTL: %s, %v", ttl, err)
	}
	tokenInput := openplatform.TokenInput{ClientID: input.ClientID, GrantType: "authorization_code",
		Code: code, RedirectURI: input.RedirectURI, Verifier: rand.Text() + rand.Text()}
	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		t.Fatal(err)
	}
	registerOpenProtocol(router, openProtocol{provider: provider, apiLimiter: auth.APILimiter{
		Redis: cache, Prefix: prefix, Window: time.Minute, IPLimit: 20, UserRouteLimit: 1,
	}})
	tokenRequest := func(source string, form url.Values, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
		req.RemoteAddr = source
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("token request returned %d, want %d: %s", response.Code, status, response.Body)
		}
		return response
	}
	form := url.Values{"client_id": {input.ClientID}, "grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {input.RedirectURI}, "code_verifier": {tokenInput.Verifier}}
	const firstSource, secondSource, thirdSource = "192.0.2.1:10001", "192.0.2.2:10002", "192.0.2.3:10003"
	if response := tokenRequest(firstSource, form, http.StatusBadRequest); !strings.Contains(response.Body.String(), "invalid_grant") {
		t.Fatal("invalid verifier did not return invalid_grant")
	}
	tokenRequest(firstSource, form, http.StatusTooManyRequests)
	sharedKey := rediskey.OpenClientLimit(prefix, input.ClientID, "/oauth/token")
	if err := cache.Get(ctx, sharedKey).Err(); !errors.Is(err, redis.Nil) {
		t.Fatalf("invalid request charged the shared quota: %v", err)
	}
	tokenInput.Verifier = verifier
	form.Set("code_verifier", verifier)
	var tokens openplatform.TokenResponse
	response = tokenRequest(secondSource, form, http.StatusOK)
	if err := json.Unmarshal(response.Body.Bytes(), &tokens); err != nil || tokens.IDToken == "" || tokens.RefreshToken == "" {
		t.Fatalf("valid redemption failed: %v", err)
	}
	if _, err := cache.Get(ctx, redisKey).Result(); !errors.Is(err, redis.Nil) {
		t.Fatalf("redeemed code still present in Redis: %v", err)
	}
	if err := cache.Set(ctx, redisKey, data, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cache.Del(ctx, redisKey).Err() }()
	if _, err := provider.Token(ctx, tokenInput, "", "replayed-redemption", nil); !errors.Is(err, openplatform.InvalidGrant) {
		t.Fatalf("restored Redis code could be redeemed again: %v", err)
	}
	var count int64
	if err := db.Table("open_grant").Where("client_id = ?", client.Data.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("expected one issued grant: %d, %v", count, err)
	}

	refreshForm := url.Values{"client_id": {input.ClientID}, "grant_type": {"refresh_token"}, "refresh_token": {tokens.RefreshToken}}
	if response := tokenRequest(thirdSource, refreshForm, http.StatusTooManyRequests); response.Header().Get("Retry-After") == "" {
		t.Fatal("shared quota rejection did not return Retry-After")
	}
	if err := cache.Del(ctx, sharedKey).Err(); err != nil {
		t.Fatal(err)
	}
	tokenRequest("192.0.2.4:10004", refreshForm, http.StatusOK)

	browser, err := provider.StartBrowser(ctx, actor, "")
	if err != nil {
		t.Fatal(err)
	}
	silentCode := func(scope, source string) string {
		t.Helper()
		query := url.Values{"client_id": {input.ClientID}, "redirect_uri": {input.RedirectURI}, "response_type": {"code"},
			"scope": {scope}, "state": {rand.Text()}, "nonce": {rand.Text()}, "prompt": {"none"},
			"code_challenge": {input.Challenge}, "code_challenge_method": {"S256"}}
		req := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+query.Encode(), nil)
		req.RemoteAddr = source
		req.AddCookie(&http.Cookie{Name: openSessionCookie, Value: browser})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		location, err := url.Parse(response.Header().Get("Location"))
		if err != nil || location.Query().Get("code") == "" {
			t.Fatalf("silent authorization failed for %q: %d, %s", scope, response.Code, response.Body)
		}
		return location.Query().Get("code")
	}
	narrow := tokenInput
	narrow.Code = silentCode("openid", firstSource)
	if result, err := provider.Token(ctx, narrow, "", "silent-narrow", nil); err != nil || result.Scope != "openid" {
		t.Fatalf("silent token did not honor the requested scope: %q, %v", result.Scope, err)
	}
	_ = silentCode("openid profile", secondSource)

	pending, err := provider.Complete(ctx, audit, flow, openplatform.ApproveConsent)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cache.Del(ctx, rediskey.OpenCode(prefix, codeHash(pending))).Err() }()
	request(http.MethodPut, appPath, openplatform.ApplicationInput{Name: app.Data.Name, Version: 2}, admin, http.StatusOK)
	request(http.MethodPut, appPath, openplatform.ApplicationInput{Name: app.Data.Name, Enabled: true, Version: 3}, admin, http.StatusOK)
	tokenInput.Code = pending
	if _, err := provider.Token(ctx, tokenInput, "", "old-client-version", nil); !errors.Is(err, openplatform.InvalidGrant) {
		t.Fatalf("pending code survived disabling and reenabling the application: %v", err)
	}

	flow.ClientVersion++
	pendingDeletion, err := provider.Complete(ctx, audit, flow, openplatform.ApproveConsent)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cache.Del(ctx, rediskey.OpenCode(prefix, codeHash(pendingDeletion))).Err() }()
	if deleteClient {
		request(http.MethodDelete, fmt.Sprintf("%s/clients/%d?version=2", appPath, client.Data.ID), nil, admin, http.StatusNoContent)
	} else {
		request(http.MethodDelete, appPath+"?version=4", nil, admin, http.StatusNoContent)
	}
	tokenInput.Code = pendingDeletion
	if _, err := provider.Token(ctx, tokenInput, "", "after-deletion", nil); !errors.Is(err, openplatform.InvalidClient) {
		t.Fatalf("pending Redis code survived deletion: %v", err)
	}
}

func codeHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestOpenAuthorizationCodeRedis(t *testing.T) {
	for _, target := range []string{"application", "client"} {
		t.Run(target, func(t *testing.T) {
			f, token := newAdminFixture(t)
			testOpenAuthorizationCodeRedis(t, f.db, f.client, f.prefix, f.requester(t), token, target == "client")
		})
	}
}
