package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"zelior/internal/system"
)

func TestNotificationCredentialRecovery(t *testing.T) {
	f, admin := newAdminFixture(t)
	ctx := t.Context()
	actor, _, err := f.service.Authenticate(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	// Populate the same database as an installation with a dedicated key.
	old := system.Users{DB: f.db}
	if err = old.Storage.ConfigurePolicies("AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", nil); err != nil {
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
		t.Fatal("dedicated key failed")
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
	req("POST", base+"/email/test", map[string]int{"version": 2}, admin, 503)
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
	if err := restarted.Storage.ConfigurePolicies("", f.service.Key); err != nil {
		t.Fatal(err)
	}
	n, err := restarted.Notifications(ctx, actor)
	if err != nil || !restarted.MailAvailable(ctx) || n.Email.SecretUnavailable || n.SMS.SecretUnavailable || n.Email.Version != 3 || n.SMS.Version != 3 {
		t.Fatal("restarted notifications", err)
	}
}
