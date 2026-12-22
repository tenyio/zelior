package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorm.io/gorm"
	"zelior/internal/openplatform"
)

func testOpenApplicationCascade(t *testing.T, db *gorm.DB,
	request func(string, string, any, string, int) *httptest.ResponseRecorder, admin, operator string,
) {
	t.Helper()
	const base = "/api/v1/open-applications"
	createApp := func(name string) openplatform.Application {
		t.Helper()
		var app struct{ Data openplatform.Application }
		response := request(http.MethodPost, base, openplatform.ApplicationInput{Name: name, Enabled: true}, admin, http.StatusOK)
		if err := json.Unmarshal(response.Body.Bytes(), &app); err != nil {
			t.Fatal(err)
		}
		return app.Data
	}
	seed := func(app openplatform.Application, name string) (openplatform.ClientResult, string) {
		t.Helper()
		response := request(http.MethodPost, fmt.Sprintf("%s/%d/clients", base, app.ID), openplatform.ClientInput{
			Name: name, Kind: "DESKTOP", Enabled: true, RedirectURIs: []string{"http://127.0.0.1/callback"}, Scopes: []string{"openid"},
		}, admin, http.StatusOK)
		var client struct{ Data openplatform.ClientResult }
		if err := json.Unmarshal(response.Body.Bytes(), &client); err != nil {
			t.Fatal(err)
		}
		raw := rand.Text()
		hash := sha256.Sum256([]byte(raw))
		id := client.Data.ID
		fixtures := []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO open_subject (user_id, subject) SELECT id, 'cascade-subject' FROM sys_user WHERE username = 'admin'
				ON CONFLICT (user_id) DO NOTHING`, nil},
			{`INSERT INTO open_consent (user_id, client_id, scopes) SELECT id, ?, 'openid' FROM sys_user WHERE username = 'admin'`, []any{id}},
			{`WITH created_grant AS (
				INSERT INTO open_grant (client_id, user_id, session_version, scopes, expires_at)
				SELECT ?, id, session_version, 'openid', now() + interval '1 hour' FROM sys_user WHERE username = 'admin'
				RETURNING id
			)
			INSERT INTO open_token (digest, grant_id, kind, expires_at)
			SELECT ?, id, 'access', now() + interval '1 hour' FROM created_grant
			UNION ALL SELECT ?, id, 'refresh', now() + interval '1 hour' FROM created_grant`, []any{id, base64.RawURLEncoding.EncodeToString(hash[:]), "refresh-" + raw}},
		}
		for _, fixture := range fixtures {
			if err := db.Exec(fixture.sql, fixture.args...).Error; err != nil {
				t.Fatal(err)
			}
		}
		return client.Data, raw
	}
	target := createApp("Cascade target")
	control := createApp("Cascade control")
	_, doomed := seed(target, "Desktop")
	_, unrelated := seed(control, "Desktop")
	client, removed := seed(control, "Second desktop")
	provider := &openplatform.Provider{Registry: openplatform.Registry{DB: db}}
	t.Run("delete one client", func(t *testing.T) {
		clientPath := fmt.Sprintf("%s/%d/clients/%d", base, control.ID, client.ID)
		remove := clientPath + "?version=1"
		request(http.MethodDelete, clientPath, nil, admin, 400)
		request(http.MethodDelete, remove, nil, "", 401)
		request(http.MethodDelete, remove, nil, operator, 403)
		request(http.MethodDelete, fmt.Sprintf("%s/%d/clients/%d?version=1", base, target.ID, client.ID), nil, admin, 404)
		request(http.MethodDelete, clientPath+"?version=2", nil, admin, 409)
		if err := db.Exec(`ALTER TABLE sys_operation_log ADD CONSTRAINT reject_client_delete
			CHECK (operation_code <> 'open:client:delete' OR result <> 'SUCCESS') NOT VALID`).Error; err != nil {
			t.Fatal(err)
		}
		request(http.MethodDelete, remove, nil, admin, 503)
		if _, err := provider.UserInfo(t.Context(), removed, ""); err != nil {
			t.Fatalf("failed audit did not roll back deletion: %v", err)
		}
		if err := db.Exec("ALTER TABLE sys_operation_log DROP CONSTRAINT reject_client_delete").Error; err != nil {
			t.Fatal(err)
		}
		request(http.MethodDelete, remove, nil, admin, 204)
		request(http.MethodDelete, remove, nil, admin, 404)
		if _, err := provider.UserInfo(t.Context(), removed, ""); !errors.Is(err, openplatform.InvalidToken) {
			t.Fatalf("deleted client's token survived: %v", err)
		}
		if _, err := provider.UserInfo(t.Context(), unrelated, ""); err != nil {
			t.Fatalf("sibling client stopped working: %v", err)
		}
		var version int64
		if err := db.Table("open_application").Select("version").Where("id=?", control.ID).Row().Scan(&version); err != nil || version != 4 {
			t.Fatalf("parent version: %d, %v", version, err)
		}
		for result, want := range map[string]int64{"SUCCESS": 1, "FAILURE": 6} {
			var count int64
			if err := db.Table("sys_operation_log").Where("operation_code = ? AND target_type = 'OPEN_CLIENT' AND target_id = ? AND result = ?",
				openplatform.DeleteClientOperation, client.ID, result).Count(&count).Error; err != nil || count != want {
				t.Fatalf("client deletion %s audit: %d, want %d: %v", result, count, want, err)
			}
		}
	})
	if _, err := provider.UserInfo(t.Context(), doomed, ""); err != nil {
		t.Fatalf("target token should initially work: %v", err)
	}
	path := fmt.Sprintf("%s/%d", base, target.ID)
	request(http.MethodDelete, path+"?version=2", nil, operator, http.StatusForbidden)
	request(http.MethodDelete, path+"?version=1", nil, admin, http.StatusConflict)
	request(http.MethodDelete, path+"?version=2", nil, admin, http.StatusNoContent)
	request(http.MethodDelete, path+"?version=2", nil, admin, http.StatusNotFound)
	if _, err := provider.UserInfo(t.Context(), doomed, ""); !errors.Is(err, openplatform.InvalidToken) {
		t.Fatalf("deleted application's access token remained usable: %v", err)
	}
	if _, err := provider.UserInfo(t.Context(), unrelated, ""); err != nil {
		t.Fatalf("unrelated application token stopped working: %v", err)
	}
	for table, expected := range map[string]int64{
		"open_application": 1, "open_client": 1, "open_consent": 1,
		"open_grant": 1, "open_token": 2, "open_subject": 1,
	} {
		var count int64
		if err := db.Table(table).Count(&count).Error; err != nil || count != expected {
			t.Fatalf("%s has %d rows, expected %d: %v", table, count, expected, err)
		}
	}
	var logged int64
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND target_id = ? AND result = 'SUCCESS'",
		openplatform.DeleteApplicationOperation, target.ID).Count(&logged).Error; err != nil || logged != 1 {
		t.Fatalf("expected one successful deletion audit, got %d: %v", logged, err)
	}
}

func TestOpenApplicationCascade(t *testing.T) {
	f, token := newAdminFixture(t)
	testOpenApplicationCascade(t, f.db, f.requester(t), token, f.loginOperator(t))
}
