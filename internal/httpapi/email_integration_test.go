package httpapi

import (
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"zelior/internal/auth"
	"zelior/internal/verification"
)

func TestEmailAccounts(t *testing.T) {
	f, _ := newAdminFixture(t)
	req := f.requester(t)
	const send = "/api/v1/auth/email-code"
	const register = "/api/v1/auth/register"
	const recover = "/api/v1/auth/recover"
	const address = "example@qq.com"
	input := map[string]string{"email": address, "purpose": "register"}
	sql := func(query string, args ...any) {
		t.Helper()
		if err := f.db.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	enabled := func(v string) {
		sql("UPDATE sys_config SET value=jsonb_set(value,'{email_enabled}',?::jsonb) WHERE type='user' AND key='registration'", v)
	}
	req("POST", send, input, "", 403)
	enabled("true")
	req("POST", send, input, "", 403)
	sql("UPDATE sys_config SET value=jsonb_set(value,'{enabled}','true') WHERE type='user' AND key='registration'")
	req("POST", send, map[string]string{"email": "no@example.test", "purpose": "register"}, "", 400)
	req("POST", send, input, "", 200)
	req("POST", send, input, "", 429)
	data := map[string]string{"username": "example", "email": address, "code": f.mailbox.code(), "password": "long-password"}
	enabled("false")
	req("POST", register, data, "", 403)
	enabled("true")
	sql("UPDATE sys_config SET value=jsonb_set(value,'{default_role}',to_jsonb('SUPER_ADMIN'::text)) WHERE type='user' AND key='registration'")
	req("POST", register, data, "", 403)
	sql("UPDATE sys_config SET value=jsonb_set(value,'{default_role}',to_jsonb('REGISTERED_USER'::text)) WHERE type='user' AND key='registration'")
	sql("UPDATE sys_dict_type SET status='DISABLED' WHERE code='sys_email_domain'")
	req("POST", register, data, "", 400)
	sql("UPDATE sys_dict_type SET status='ENABLED' WHERE code='sys_email_domain'")
	data["username"] = "AdMiN"
	req("POST", register, data, "", 400)
	data["username"] = "example"
	req("POST", register, data, "", 204)
	req("POST", register, data, "", 400)
	var role string
	if err := f.db.Raw("SELECT r.code FROM sys_user_role ur JOIN sys_role r ON r.id=ur.role_id JOIN sys_user u ON u.id=ur.user_id WHERE u.email_verified AND u.email=?", address).Row().Scan(&role); err != nil || role != "REGISTERED_USER" {
		t.Fatal(role, err)
	}
	res := req("POST", "/api/v1/auth/login", map[string]string{"username": strings.ToUpper(address), "password": data["password"]}, "", 200)
	var login struct{ Data auth.LoginResult }
	if err := json.Unmarshal(res.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	req("PATCH", "/api/v1/me", map[string]string{"email": "new@qq.com", "current_password": data["password"]}, login.Data.Token, 400)
	req("PATCH", "/api/v1/me", map[string]string{"email": ""}, login.Data.Token, 400)
	enabled("false")
	keys, err := f.client.Keys(t.Context(), f.prefix+":verification:wait:*").Result()
	if err != nil || len(keys) != 1 {
		t.Fatal(err)
	}
	f.client.Del(t.Context(), keys...)
	input["purpose"] = "recover"
	req("POST", send, input, "", 200)
	data["code"] = f.mailbox.code()
	data["password"] = "new-long-password"
	req("POST", recover, data, "", 204)
	req("POST", recover, data, "", 400)
	req("GET", "/api/v1/me", nil, login.Data.Token, 401)
	req("POST", "/api/v1/auth/login", map[string]string{"username": "example", "password": data["password"]}, "", 200)
}

func TestVerificationConsumption(t *testing.T) {
	f := newIntegrationFixture(t)
	ctx := t.Context()
	s := verification.Service{Redis: f.client, Prefix: f.prefix, Secret: f.service.Key}
	c := verification.Challenge{Purpose: "bind", Destination: "user@qq.com", Subject: "1"}
	var code string
	issue := func() {
		t.Helper()
		if err := s.Issue(ctx, c, "test", 60, 30, func(v string) error { code = v; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	deliveryFailure := errors.New("delivery failed")
	if err := s.Issue(ctx, c, "test", 60, 30, func(v string) error { code = v; return deliveryFailure }); !errors.Is(err, deliveryFailure) {
		t.Fatal(err)
	}
	if s.Consume(ctx, c, code) != verification.ErrInvalid {
		t.Fatal("failed delivery left a usable code")
	}
	issue()
	other := c
	other.Subject = "2"
	if s.Consume(ctx, other, code) != verification.ErrInvalid {
		t.Fatal("cross-account use")
	}
	other = c
	other.Purpose = "recover"
	if s.Consume(ctx, other, code) != verification.ErrInvalid {
		t.Fatal("cross-purpose use")
	}
	for range 5 {
		if s.Consume(ctx, c, "xxxxxx") != verification.ErrInvalid {
			t.Fatal("invalid code accepted")
		}
	}
	if s.Consume(ctx, c, code) != verification.ErrInvalid {
		t.Fatal("attempt budget exceeded")
	}
	c.Destination = "another@qq.com"
	issue()
	keys, err := f.client.Keys(ctx, f.prefix+":verification:code:*").Result()
	if err != nil || len(keys) != 1 {
		t.Fatal(err)
	}
	if ttl, err := f.client.TTL(ctx, keys[0]).Result(); err != nil || ttl <= 0 || ttl > 60*time.Second {
		t.Fatal("bad verification ttl", ttl, err)
	}
	if err = f.client.Expire(ctx, keys[0], 0).Err(); err != nil {
		t.Fatal(err)
	}
	if s.Consume(ctx, c, code) != verification.ErrInvalid {
		t.Fatal("expired challenge accepted")
	}
	c.Destination = "concurrent@qq.com"
	issue()
	var success atomic.Int32
	done := make(chan struct{}, 16)
	for range 16 {
		go func() {
			if s.Consume(ctx, c, code) == nil {
				success.Add(1)
			}
			done <- struct{}{}
		}()
	}
	for range 16 {
		<-done
	}
	if success.Load() != 1 {
		t.Fatalf("consumed %d times", success.Load())
	}
}
