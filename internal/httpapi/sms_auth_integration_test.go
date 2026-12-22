package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"zelior/internal/auth"
	"zelior/internal/system"
)

const (
	smsSendPath     = "/api/v1/auth/sms-code"
	smsLoginPath    = "/api/v1/auth/sms-login"
	smsRegisterPath = "/api/v1/auth/sms-register"
	smsChannelPath  = "/api/v1/settings/notifications/sms"
)

func (f *integrationFixture) smsSwitch(t *testing.T, token, key string, on bool, status int) {
	t.Helper()
	var version int64
	if err := f.db.Raw("SELECT (parameter_meta->?::text->>'version')::bigint FROM sys_config WHERE jsonb_exists(parameter_meta,?)", key, key).Row().Scan(&version); err != nil {
		t.Fatal(err)
	}
	f.requester(t)("PUT", "/api/v1/settings/parameters", map[string]any{"changes": []map[string]any{{"key": key, "version": version, "value": fmt.Sprint(on)}}}, token, status)
}
func (f *integrationFixture) configureSMS(t *testing.T, admin string, version, length int, enabled bool) {
	t.Helper()
	f.requester(t)("PUT", smsChannelPath, map[string]any{"version": version, "enabled": enabled, "provider": "aliyun", "region": "cn-hangzhou", "signature": "示例", "template": "SMS_123", "length": length, "ttl": 300, "access_id": "sample-id", "secret": "sample-secret"}, admin, 204)
}
func (f *integrationFixture) smsOptions(t *testing.T, login, register bool) {
	t.Helper()
	raw := f.requester(t)("GET", "/api/v1/auth/email-options", nil, "", 200)
	var out struct{ Data emailOptions }
	if err := json.Unmarshal(raw.Body.Bytes(), &out); err != nil || out.Data.SMS.Login != login || out.Data.SMS.Registration != register || out.Data.Registration || strings.Contains(raw.Body.String(), "sample-") {
		t.Fatalf("options login=%t register=%t: %s", login, register, raw.Body)
	}
}
func (f *integrationFixture) expireVerification(t *testing.T, prefix string) {
	t.Helper()
	keys, err := f.client.Keys(t.Context(), f.prefix+":verification:"+prefix+":*").Result()
	if err != nil || len(keys) == 0 {
		t.Fatalf("no %s keys: %v", prefix, err)
	}
	if err = f.client.Del(t.Context(), keys...).Err(); err != nil {
		t.Fatal(err)
	}
}
func (f *integrationFixture) requestSMS(t *testing.T, phone, purpose string, status int) string {
	t.Helper()
	f.smsCode = ""
	f.requester(t)("POST", smsSendPath, map[string]string{"phone": phone, "purpose": purpose}, "", status)
	return f.smsCode
}
func TestSMSAccounts(t *testing.T) {
	f, admin := newAdminFixture(t)
	req := f.requester(t)
	operator := f.loginOperator(t)
	f.grantCreator(t, system.ParameterUpdate, system.ParameterList)
	const number = "13800000111"
	const phone = "+86 138-0000-0111"
	for _, key := range []string{system.SMSLoginEnabled, system.SMSRegisterEnabled} {
		f.smsSwitch(t, operator, key, true, 403)
	}
	f.smsOptions(t, false, false)
	f.smsSwitch(t, admin, system.SMSRegisterEnabled, true, 200)
	f.smsSwitch(t, admin, system.RegistrationOpen, true, 200)
	f.smsOptions(t, false, false)
	f.requestSMS(t, number, "register", 403)
	f.configureSMS(t, admin, 1, 4, true)
	f.smsOptions(t, false, true)
	f.requestSMS(t, number, "login", 403)
	f.requestSMS(t, "not-a-phone", "register", 400)
	code := f.requestSMS(t, phone, "register", 200)
	if len(code) != 4 {
		t.Fatal("registration code length")
	}
	f.requestSMS(t, number, "register", 429)
	data := map[string]string{"username": "smsuser", "phone": number, "password": "demo-registered-password", "code": code}
	data["username"] = "Root"
	req("POST", smsRegisterPath, data, "", 400)
	data["username"] = "smsuser"
	req("POST", smsRegisterPath, data, "", 204)
	req("POST", smsRegisterPath, data, "", 400)
	var role string
	if err := f.db.Raw("SELECT r.code FROM sys_user u JOIN sys_user_role ur ON ur.user_id=u.id JOIN sys_role r ON r.id=ur.role_id WHERE u.username='smsuser' AND u.verified_phone='+8613800000111' AND NOT u.email_verified").Row().Scan(&role); err != nil || role != "REGISTERED_USER" {
		t.Fatal(role, err)
	}
	login := map[string]string{"phone": phone, "code": code}
	req("POST", smsLoginPath, login, "", 403)
	req("POST", "/api/v1/auth/login", map[string]string{"username": "smsuser", "password": data["password"]}, "", 200)
	f.smsSwitch(t, admin, system.SMSLoginEnabled, true, 200)
	f.smsOptions(t, true, true)
	f.expireVerification(t, "wait")
	data["username"] = "duplicate"
	data["code"] = f.requestSMS(t, number, "register", 200)
	req("POST", smsRegisterPath, data, "", 409)
	f.smsSwitch(t, admin, system.SMSRegisterEnabled, false, 200)
	f.smsOptions(t, true, false)
	f.requestSMS(t, phone, "register", 403)
	req("POST", smsRegisterPath, data, "", 403)
	f.expireVerification(t, "wait")
	login["code"] = f.requestSMS(t, number, "login", 200)
	if len(login["code"]) != 4 {
		t.Fatal("login code length")
	}
	response := req("POST", smsLoginPath, login, "", 200)
	var out struct{ Data auth.LoginResult }
	if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil || out.Data.Token == "" {
		t.Fatal("missing session")
	}
	token := out.Data.Token
	profile := req("GET", "/api/v1/me", nil, token, 200)
	if !strings.Contains(profile.Body.String(), `"phone_verified":true`) || strings.Contains(profile.Body.String(), "verified_phone") {
		t.Fatal("phone verification state")
	}
	if f.readAccess(t, token).CanAccessConsole {
		t.Fatal("SMS registration granted console access")
	}
	req("GET", "/api/v1/parameters", nil, token, 403)
	req("POST", smsLoginPath, login, "", 400)
	req("POST", smsLoginPath, login, "", 429)
	var success int
	if err := f.db.Raw("SELECT count(*) FROM sys_login_log WHERE username='smsuser' AND result='SUCCESS'").Row().Scan(&success); err != nil || success != 2 {
		t.Fatal("login audit", success, err)
	}
	f.smsSwitch(t, admin, system.SMSLoginEnabled, false, 200)
	f.smsOptions(t, false, false)
	req("GET", "/api/v1/me", nil, token, 200)
	req("POST", "/api/v1/auth/logout", nil, token, 204)
	req("GET", "/api/v1/me", nil, token, 401)
}

func TestSMSAccountPolicies(t *testing.T) {
	f, admin := newAdminFixture(t)
	req := f.requester(t)
	member := f.loginOperator(t)
	f.seedProfileEmails(t)
	const number = "13900000001"
	sql := func(q string, args ...any) {
		t.Helper()
		if err := f.db.Exec(q, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	req("PATCH", "/api/v1/me", map[string]string{"phone_number": number}, member, 200)
	f.configureSMS(t, admin, 1, 8, true)
	f.smsSwitch(t, admin, system.SMSLoginEnabled, true, 200)
	f.smsSwitch(t, admin, system.SMSRegisterEnabled, true, 200)
	f.smsSwitch(t, admin, system.RegistrationOpen, true, 200)
	if code := f.requestSMS(t, number, "login", 200); code != "" {
		t.Fatal("unverified legacy contact received login code")
	}
	f.expireVerification(t, "wait")
	req("POST", "/api/v1/me/phone-code", map[string]string{"phone": number}, member, 204)
	if len(f.smsCode) != 8 {
		t.Fatal("binding code length")
	}
	req("PATCH", "/api/v1/me", map[string]string{"phone_number": number, "phone_code": f.smsCode}, member, 200)
	f.expireVerification(t, "wait")
	code := f.requestSMS(t, number, "login", 200)
	if len(code) != 8 {
		t.Fatal("same-number verification failed")
	}
	reg := map[string]string{"username": "trial", "phone": number, "code": code, "password": "test-registration"}
	req("POST", smsRegisterPath, reg, "", 400)
	req("PATCH", "/api/v1/me", map[string]string{"phone_number": number, "phone_code": code}, admin, 400)
	f.smsSwitch(t, admin, system.SMSLoginEnabled, false, 200)
	req("POST", smsLoginPath, map[string]string{"phone": number, "code": code}, "", 403)
	f.smsSwitch(t, admin, system.SMSLoginEnabled, true, 200)
	req("POST", smsLoginPath, map[string]string{"phone": number, "code": code}, "", 400)
	f.expireVerification(t, "wait")
	sql("UPDATE sys_user SET status='DISABLED' WHERE username='operator'")
	if f.requestSMS(t, number, "login", 200) != "" {
		t.Fatal("disabled user received SMS")
	}
	f.expireVerification(t, "wait")
	sql("UPDATE sys_user SET status='ENABLED',activation_code_hash='pending' WHERE username='operator'")
	if f.requestSMS(t, number, "login", 200) != "" {
		t.Fatal("pending user received SMS")
	}
	sql("UPDATE sys_config SET value=jsonb_set(value,'{default_role}',to_jsonb('SUPER_ADMIN'::text)) WHERE type='user' AND key='registration'")
	f.smsOptions(t, true, false)
	f.requestSMS(t, "13900000002", "register", 403)
	sql("UPDATE sys_config SET value=jsonb_set(value,'{default_role}',to_jsonb('REGISTERED_USER'::text)) WHERE type='user' AND key='registration'")
	reg["phone"] = "13900000002"
	reg["code"] = f.requestSMS(t, reg["phone"], "register", 200)
	f.expireVerification(t, "code")
	req("POST", smsRegisterPath, reg, "", 400)
	reg["phone"] = "13900000003"
	reg["code"] = f.requestSMS(t, reg["phone"], "register", 200)
	f.configureSMS(t, admin, 2, 8, false)
	f.smsOptions(t, false, false)
	req("POST", smsRegisterPath, reg, "", 403)
	f.configureSMS(t, admin, 3, 8, true)
	req("POST", smsRegisterPath, reg, "", 400)
}

func TestSMSRecovery(t *testing.T) {
	const (
		path  = "/api/v1/auth/sms-recover"
		phone = "13800000178"
		key   = system.SMSRecoverEnabled
	)
	f, admin := newAdminFixture(t)
	req := f.requester(t)
	member := f.loginOperator(t)
	f.seedProfileEmails(t)
	f.grantCreator(t, system.ParameterUpdate, system.ParameterList)
	f.smsSwitch(t, member, key, true, 403)
	options := func(enabled bool) {
		t.Helper()
		response := req("GET", "/api/v1/auth/email-options", nil, "", 200)
		var data struct{ Data emailOptions }
		if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil || data.Data.SMS.Recovery != enabled || data.Data.SMS.Login || data.Data.SMS.Registration || (enabled && data.Data.SMS.Length != 6) {
			t.Fatal(response.Body.String(), err)
		}
	}
	options(false)
	f.smsSwitch(t, admin, key, true, 200)
	options(false)
	f.requestSMS(t, phone, "recover", 403)
	f.configureSMS(t, admin, 1, 6, true)
	options(true)
	f.requestSMS(t, phone, "login", 403)
	f.requestSMS(t, phone, "register", 403)
	req("POST", "/api/v1/me/phone-code", map[string]string{"phone": phone}, member, 204)
	req("PATCH", "/api/v1/me", map[string]string{"phone_number": phone, "phone_code": f.smsCode}, member, 200)
	data := map[string]string{"phone": "+86 138-0000-0178", "password": "replacement-password", "code": f.smsCode}
	req("POST", path, data, "", 400)
	send := func() {
		t.Helper()
		f.expireVerification(t, "wait")
		data["code"] = f.requestSMS(t, phone, "recover", 200)
		if len(data["code"]) != 6 {
			t.Fatal("missing recovery code")
		}
	}
	send()
	f.requestSMS(t, data["phone"], "recover", 429)
	f.smsSwitch(t, admin, key, false, 200)
	options(false)
	req("POST", path, data, "", 403)
	f.smsSwitch(t, admin, key, true, 200)
	req("POST", path, data, "", 400)
	send()
	f.configureSMS(t, admin, 2, 6, false)
	options(false)
	req("POST", path, data, "", 403)
	f.configureSMS(t, admin, 3, 6, true)
	req("POST", path, data, "", 400)
	send()
	f.expireVerification(t, "code")
	req("POST", path, data, "", 400)
	f.smsSwitch(t, admin, system.SMSLoginEnabled, true, 200)
	f.expireVerification(t, "wait")
	data["code"] = f.requestSMS(t, phone, "login", 200)
	req("POST", path, data, "", 400)
	send()
	req("POST", smsLoginPath, map[string]string{"phone": phone, "code": data["code"]}, "", 400)
	f.smsSwitch(t, admin, system.SMSLoginEnabled, false, 200)
	req("POST", path, map[string]string{"phone": phone, "code": data["code"], "password": "short"}, "", 400)
	req("GET", "/api/v1/me", nil, member, 200)
	req("POST", path, data, "", 204)
	req("GET", "/api/v1/me", nil, member, 401)
	req("GET", "/api/v1/me", nil, admin, 200)
	req("POST", path, data, "", 400)
	// The fixture throttles the account after one failed login.
	login := map[string]string{"username": "operator", "password": data["password"]}
	req("POST", "/api/v1/auth/login", login, "", 200)
	login["password"] = f.operatorPassword
	req("POST", "/api/v1/auth/login", login, "", 401)
	var success, failures int
	err := f.db.Raw(`SELECT count(*) FILTER(WHERE result='SUCCESS' AND target_id=(SELECT id FROM sys_user WHERE username='operator')),count(*) FILTER(WHERE result='FAILURE' AND error_code='CODE_INVALID') FROM sys_operation_log WHERE operation_code='account:recover'`).Row().Scan(&success, &failures)
	if err != nil || success != 1 || failures < 1 {
		t.Fatal("recovery audit", success, failures, err)
	}
}

func TestSMSRecoveryEligibility(t *testing.T) {
	f, admin := newAdminFixture(t)
	f.loginOperator(t)
	f.configureSMS(t, admin, 1, 8, true)
	f.smsSwitch(t, admin, system.SMSRecoverEnabled, true, 200)
	const phone = "13900000068"
	sql := func(q string) {
		t.Helper()
		if err := f.db.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{
		"UPDATE sys_user SET phone_number='13900000068' WHERE username='operator'",
		"UPDATE sys_user SET verified_phone='+8613900000068',status='DISABLED' WHERE username='operator'",
		"UPDATE sys_user SET status='ENABLED',activation_code_hash='pending' WHERE username='operator'",
	} {
		sql(q)
		if code := f.requestSMS(t, phone, "recover", 200); code != "" {
			t.Fatal("ineligible recipient")
		}
		f.expireVerification(t, "wait")
	}
	sql("UPDATE sys_user SET activation_code_hash=NULL WHERE username='operator'")
	code := f.requestSMS(t, phone, "recover", 200)
	if len(code) != 8 {
		t.Fatal("recovery code length")
	}
	sql("UPDATE sys_user SET verified_phone='',phone_number='',version=version+1 WHERE username='operator'")
	f.requester(t)("POST", "/api/v1/auth/sms-recover", map[string]string{"phone": phone, "password": "replacement-password", "code": code}, "", 400)
	f.expireVerification(t, "wait")
	if f.requestSMS(t, phone, "recover", 200) != "" {
		t.Fatal("unknown number received recovery SMS")
	}
}
