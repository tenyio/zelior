package httpapi

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"zelior/internal/auth"
	"zelior/internal/core/cache"
	"zelior/internal/openplatform"
	"zelior/internal/system"
)

type webLoginFixture struct {
	issuer, callback string
	client           openplatform.ClientResult
	key              *rsa.PublicKey
}

// Use distinct HTTP listeners for the issuer and the relying party.
func newWebLoginFixture(t *testing.T, f *integrationFixture, admin, callback string) webLoginFixture {
	t.Helper()
	issuer := httptest.NewUnstartedServer(nil)
	t.Cleanup(issuer.Close)
	origin := "http://" + issuer.Listener.Addr().String()
	file, key := openTestKey(t)
	registry := openplatform.Registry{DB: f.db, Development: true}
	provider, err := openplatform.NewProvider(registry, f.client, f.prefix, origin, file, "")
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(slog.New(slog.NewTextHandler(io.Discard, nil)), RouterOptions{PublicOrigin: origin}, Services{
		Auth: f.service, Users: system.Users{DB: f.db, Development: true, Stats: cache.Backend{Redis: f.client, Prefix: f.prefix}}, Storage: f.storage, OpenProvider: provider, OpenRegistry: registry,
		LoginLimiter: auth.LoginLimiter{Redis: f.client, Prefix: f.prefix, Window: time.Minute, AccountLimit: 5, IPLimit: 60},
		APILimiter:   auth.APILimiter{Redis: f.client, Prefix: f.prefix, Window: time.Minute, IPLimit: 120, UserRouteLimit: 60},
	})
	if err != nil {
		t.Fatal(err)
	}
	issuer.Config.Handler = router
	issuer.Start()
	req := f.requester(t)
	const base = "/api/v1/open-applications"
	var app struct{ Data openplatform.Application }
	res := req("POST", base, openplatform.ApplicationInput{Name: "Tenyon Demo", Enabled: true}, admin, 200)
	if err := json.Unmarshal(res.Body.Bytes(), &app); err != nil {
		t.Fatal(err)
	}
	var client struct{ Data openplatform.ClientResult }
	res = req("POST", fmt.Sprintf("%s/%d/clients", base, app.Data.ID), openplatform.ClientInput{
		Name: "Web Console", Kind: "WEB", Enabled: true, RedirectURIs: []string{callback}, Scopes: []string{"openid", "profile"},
	}, admin, 200)
	if err := json.Unmarshal(res.Body.Bytes(), &client); err != nil || client.Data.ClientSecret == "" {
		t.Fatal("web client registration failed", err)
	}
	return webLoginFixture{origin, callback, client.Data, key}
}

type webLoginRequest struct {
	state, nonce, verifier, scope string
}

func (w webLoginFixture) start(scope, prompt string) (webLoginRequest, string) {
	attempt := webLoginRequest{rand.Text(), rand.Text(), rand.Text() + rand.Text(), scope}
	q := url.Values{"client_id": {w.client.ClientID}, "redirect_uri": {w.callback}, "response_type": {"code"}, "scope": {scope},
		"state": {attempt.state}, "nonce": {attempt.nonce}, "code_challenge": {codeHash(attempt.verifier)}, "code_challenge_method": {"S256"}}
	if prompt != "" {
		q.Set("prompt", prompt)
	}
	return attempt, w.issuer + "/oauth/authorize?" + q.Encode()
}

func (w webLoginFixture) exchange(a webLoginRequest, q url.Values) (openplatform.UserInfo, error) {
	var user openplatform.UserInfo
	if q.Get("state") != a.state || q.Get("error") != "" || q.Get("code") == "" {
		return user, fmt.Errorf("unexpected authorization result")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	form := url.Values{"grant_type": {"authorization_code"}, "redirect_uri": {w.callback}, "code": {q.Get("code")}, "code_verifier": {a.verifier}}
	req, err := http.NewRequest("POST", w.issuer+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return user, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(w.client.ClientID, w.client.ClientSecret)
	res, err := client.Do(req)
	if err != nil {
		return user, err
	}
	defer res.Body.Close()
	var tokens openplatform.TokenResponse
	if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&tokens) != nil || tokens.Scope != a.scope || tokens.AccessToken == "" {
		return user, fmt.Errorf("token exchange failed: %d", res.StatusCode)
	}
	claims := jwt.MapClaims{}
	_, err = jwt.ParseWithClaims(tokens.IDToken, claims, func(*jwt.Token) (any, error) { return w.key, nil },
		jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(w.issuer), jwt.WithAudience(w.client.ClientID), jwt.WithExpirationRequired())
	if err != nil || claims["nonce"] != a.nonce {
		return user, fmt.Errorf("unexpected ID token")
	}
	req, err = http.NewRequest("GET", w.issuer+"/oauth/userinfo", nil)
	if err != nil {
		return user, err
	}
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	info, err := client.Do(req)
	if err != nil {
		return user, err
	}
	defer info.Body.Close()
	if info.StatusCode != 200 || json.NewDecoder(info.Body).Decode(&user) != nil || user.Subject == "" || user.Subject != claims["sub"] {
		return user, fmt.Errorf("unexpected UserInfo response: %d", info.StatusCode)
	}
	return user, nil
}

func TestWebAuthorizationRoundTrip(t *testing.T) {
	f, admin := newAdminFixture(t)
	f.loginOperator(t)
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer app.Close()
	// Read before and after each operation so the prior total is cached.
	reqStats := f.requester(t)
	checkLogs := func() {
		t.Helper()
		res := reqStats("GET", "/api/v1/me/workspace/stats?widgets=logs", nil, admin, 200)
		var got struct{ Data system.WorkspaceStats }
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		var want int64
		if err := f.db.Table("sys_operation_log").Count(&want).Error; err != nil {
			t.Fatal(err)
		}
		cached, err := f.client.Get(t.Context(), f.prefix+":cache:workspace:logs").Int64()
		if err != nil || got.Data["logs"] != want || cached != want {
			t.Fatalf("logs %v, cached %d, want %d: %v", got.Data, cached, want, err)
		}
	}
	checkLogs()
	web := newWebLoginFixture(t, f, admin, app.URL+"/callback")
	checkLogs()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	browser := &http.Client{Jar: jar, Timeout: 8 * time.Second}
	flowField := regexp.MustCompile(`name="flow" value="([^"]+)"`)
	var flow string
	var callback url.Values
	page := func(address, action string, status int) string {
		t.Helper()
		var res *http.Response
		var err error
		if action == "" {
			res, err = browser.Get(address)
		} else {
			form := url.Values{"flow": {flow}, "action": {action}}
			if action == "login" {
				form.Set("username", "operator")
				form.Set("password", f.operatorPassword)
			}
			req, e := http.NewRequest("POST", web.issuer+"/oauth/authorize", strings.NewReader(form.Encode()))
			if e != nil {
				t.Fatal(e)
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", web.issuer)
			res, err = browser.Do(req)
		}
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("action %q: got %d want %d", action, res.StatusCode, status)
		}
		if status == 204 {
			if res.Request.URL.Host != app.Listener.Addr().String() || res.Request.URL.Path != "/callback" {
				t.Fatal("browser did not reach the registered callback")
			}
			callback = res.Request.URL.Query()
			return ""
		}
		body, err := io.ReadAll(res.Body)
		match := flowField.FindSubmatch(body)
		if err != nil || match == nil || !strings.Contains(string(body), "Tenyon Demo") {
			t.Fatal("missing application or form")
		}
		flow = string(match[1])
		return string(body)
	}
	var subject string
	for i, step := range []struct{ scope, prompt, action string }{
		{"openid", "", "deny"},
		{"openid", "none", "consent_required"},
		{"openid", "", "allow"},
		{"openid profile", "", "allow"},
		{"openid profile", "none", ""},
		{"openid profile", "consent", "deny"},
	} {
		a, address := web.start(step.scope, step.prompt)
		if step.prompt == "none" {
			page(address, "", 204)
		} else {
			body := page(address, "", 200)
			if i == 0 {
				if !strings.Contains(body, `value="login"`) {
					t.Fatal("missing login")
				}
				body = page("", "login", 200)
			}
			if !strings.Contains(body, "@operator") || !strings.Contains(body, app.URL) || strings.Contains(body, "读取个人资料") != strings.Contains(step.scope, "profile") {
				t.Fatal("incorrect consent details")
			}
			page("", step.action, 204)
		}
		checkLogs()
		q := callback
		if q.Get("state") != a.state {
			t.Fatal("state changed in callback")
		}
		if step.action == "deny" || step.action == "consent_required" {
			want := "access_denied"
			if step.prompt == "none" {
				want = "consent_required"
			}
			if q.Get("error") != want || q.Has("code") {
				t.Fatalf("expected %s without code", want)
			}
			continue
		}
		user, err := web.exchange(a, q)
		if err != nil {
			t.Fatal(err)
		}
		if subject != "" && subject != user.Subject {
			t.Fatal("subject changed")
		}
		subject = user.Subject
		if step.scope == "openid" && (user.Name != "" || user.PreferredUsername != "") {
			t.Fatal("unexpected profile")
		}
		if step.scope == "openid profile" && (user.Name != "操作员" || user.PreferredUsername != "operator") {
			t.Fatal("missing profile")
		}
	}
}
