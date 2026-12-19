package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"zelior/internal/system"
)

func TestEmailActivation(t *testing.T) {
	f, admin := newAdminFixture(t)
	request := f.requester(t)
	r := request("POST", "/api/v1/users", map[string]string{
		"username": "invited", "display_name": "Invited", "invite_email": "invite@qq.com",
	}, admin, 201)
	var response struct{ Data system.CreatedUser }
	if err := json.Unmarshal(r.Body.Bytes(), &response); err != nil || response.Data.Activation.Delivery != "sent" || response.Data.Activation.Code != "" {
		t.Fatal("expected delivery receipt without a code")
	}
	_, tail, _ := strings.Cut(f.mailbox.last.Text, "一次性激活码：")
	code, _, ok := strings.Cut(tail, "。")
	if !ok || len(code) < 26 || strings.Contains(r.Body.String(), code) || f.mailbox.last.To != "invite@qq.com" {
		t.Fatal("invalid private invitation")
	}
	var digest, password string
	if err := f.db.Raw("SELECT activation_code_hash,password_hash FROM sys_user WHERE username='invited'").Row().Scan(&digest, &password); err != nil || len(digest) != 64 || digest == code || password != "" {
		t.Fatal("unexpected stored activation credentials", err)
	}
	payload := map[string]string{"username": "invited", "code": code, "new_password": rand.Text()}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan int, 2)
	for range 2 {
		go func() {
			req := httptest.NewRequest("POST", "/api/v1/auth/activate", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			f.router.ServeHTTP(rec, req)
			results <- rec.Code
		}()
	}
	first, second := <-results, <-results
	if !(first == 204 && second == 401 || first == 401 && second == 204) {
		t.Fatalf("concurrent activation returned %d and %d", first, second)
	}
	var success, failure int
	if err := f.db.Raw(`SELECT count(*) FILTER(WHERE result='SUCCESS' AND actor_id=target_id AND target_id=?),
 count(*) FILTER(WHERE result='FAILURE' AND error_code='INVALID_ACTIVATION') FROM sys_operation_log WHERE operation_code=?`, response.Data.ID, system.AccountActivate).Row().Scan(&success, &failure); err != nil || success != 1 || failure != 1 {
		t.Fatalf("activation audits %d/%d: %v", success, failure, err)
	}
	request("POST", "/api/v1/auth/login", map[string]string{"username": "invited", "password": payload["new_password"]}, "", 200)
}
