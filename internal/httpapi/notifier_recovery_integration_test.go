package httpapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"zelior/internal/system"
	"zelior/internal/verification"
)

func TestNotificationCredentialRecovery(t *testing.T) {
	f, admin := newAdminFixture(t)
	ctx := t.Context()
	actor, _, err := f.service.Authenticate(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	// Start with credentials encrypted before the application secret changed.
	old := system.Users{DB: f.db}
	if err = old.Storage.ConfigureCredentials([]byte(strings.Repeat("a", 32))); err != nil {
		t.Fatal(err)
	}
	email := system.NotifierInput{Notifier: system.Notifier{Version: 1, Enabled: true, Host: "smtp.example.test", Port: 465, Mode: "tls", From: "test@example.test", Username: "test"}, Secret: "sample-password"}
	sms := system.NotifierInput{Notifier: system.Notifier{Version: 1, Enabled: true, Provider: "aliyun", Region: "cn-hangzhou", Signature: "示例", Template: "SMS_123", Length: 6, TTL: 300}, AccessID: "sample-id", Secret: "sample-sms"}
	if err = old.SaveNotifier(ctx, actor, "old-email", "email", email); err != nil {
		t.Fatal(err)
	}
	if err = old.SaveNotifier(ctx, actor, "old-sms", "sms", sms); err != nil {
		t.Fatal(err)
	}
	if !old.MailAvailable(ctx) {
		t.Fatal("initial credential setup failed")
	}

	const base = "/api/v1/settings/notifications"
	req := f.requester(t)
	check := func(emailMissing, smsMissing bool) {
		t.Helper()
		var out struct{ Data system.NotificationSettings }
		body := req("GET", base, nil, admin, 200).Body
		if err := json.Unmarshal(body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		n := out.Data
		if strings.Contains(body.String(), "sample-") || !n.CanStoreKeys || !n.Email.HasSecret || !n.SMS.HasSecret || n.Email.SecretUnavailable != emailMissing || n.SMS.SecretUnavailable != smsMissing || n.Email.Host != email.Host || n.SMS.Template != sms.Template {
			t.Fatal("unexpected credential status or configuration")
		}
	}
	check(true, true)
	email.Version, sms.Version = 2, 2
	email.Secret = ""
	req("PUT", base+"/email", email, admin, 503)
	f.checkNotifierAudit(t, req("POST", base+"/email/test", map[string]int{"version": 2}, admin, 503), "FAILURE")
	phone := req("POST", "/api/v1/me/phone-code", map[string]string{"phone": "13800000019"}, f.loginOperator(t), 503)
	if strings.Contains(phone.Body.String(), "密钥") || strings.Contains(phone.Body.String(), "凭据") {
		t.Fatal("personal phone verification returned administrator instructions")
	}
	check(true, true)
	email.Secret = "sample-new-password"
	req("PUT", base+"/email", email, admin, 204)
	check(false, true)
	req("PUT", base+"/sms", sms, admin, 204)
	check(false, false)
	var count int
	if err := f.db.Raw(`SELECT count(*) FROM sys_config c JOIN sys_secret s ON s.name=c.secret_ref
		WHERE c.type='notification' AND s.ciphertext LIKE 'derived-v1:%'
		AND c.value::text NOT LIKE '%sample-%' AND NOT (c.value::jsonb ?| array['secret_unavailable','has_secret'])`).Row().Scan(&count); err != nil || count != 2 {
		t.Fatal("derived credentials or config fields", err)
	}
	restarted := system.Users{DB: f.db}
	if err := restarted.Storage.ConfigureCredentials(f.service.Key); err != nil {
		t.Fatal(err)
	}
	n, err := restarted.Notifications(ctx, actor)
	if err != nil || !restarted.MailAvailable(ctx) || n.Email.SecretUnavailable || n.SMS.SecretUnavailable || n.Email.Version != 3 || n.SMS.Version != 3 {
		t.Fatal("restarted notifications", err)
	}
	restarted.Codes = verification.Service{Redis: f.client, Secret: f.service.Key, Prefix: f.prefix}
	var received int
	restarted.SMSDelivery = func(_ context.Context, number, code string) error {
		if number != "+8613800000019" || len(code) != sms.Length {
			t.Fatal("unexpected SMS recipient or code length")
		}
		received++
		return nil
	}
	if err := restarted.TestNotifier(ctx, actor, "restart-sms", "sms", "13800000019", "127.0.0.1", n.SMS.Version); err != nil || received != 1 {
		t.Fatal("restarted SMS test", err)
	}
}
