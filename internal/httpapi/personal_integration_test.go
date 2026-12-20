package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"zelior/internal/auth"
	"zelior/internal/system"
)

func TestPersonalDevices(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	req := f.requester(t)
	const prefs = "/api/v1/me/notifications"
	const devices = "/api/v1/me/devices"
	const messages = "/api/v1/me/messages"
	if err := f.db.Exec("UPDATE sys_user SET email='op@qq.com',email_verified=true WHERE username='operator'").Error; err != nil {
		t.Fatal(err)
	}
	var config struct{ Data system.Preferences }
	if err := json.Unmarshal(req("GET", prefs, nil, member, 200).Body.Bytes(), &config); err != nil || !config.Data.EmailAvailable || !config.Data.LoginInbox || config.Data.LoginEmail {
		t.Fatalf("defaults %+v %v", config, err)
	}
	var marker *http.Cookie
	login := func(agent, ip string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"username": "operator", "password": f.operatorPassword})
		r := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(body))
		r.RemoteAddr = ip + ":12345"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("User-Agent", agent)
		if marker != nil {
			r.AddCookie(marker)
		}
		w := httptest.NewRecorder()
		f.router.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal("device login", w.Code)
		}
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == deviceCookie {
				marker = cookie
			}
		}
		if marker == nil || !marker.HttpOnly || marker.MaxAge != 8640000 {
			t.Fatal("missing device marker")
		}
		var result struct{ Data auth.LoginResult }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data.Token
	}
	count := func(want int64) {
		t.Helper()
		var out struct{ Data system.Inbox }
		if err := json.Unmarshal(req("GET", messages, nil, member, 200).Body.Bytes(), &out); err != nil || out.Data.Total != want {
			t.Fatalf("messages %d want %d %v", out.Data.Total, want, err)
		}
	}
	list := func() []system.LoginDevice {
		t.Helper()
		var out struct{ Data []system.LoginDevice }
		raw := req("GET", devices, nil, member, 200).Body.Bytes()
		if err := json.Unmarshal(raw, &out); err != nil || bytes.Contains(raw, []byte("session_id")) || len(out.Data) == 0 || !out.Data[0].Current {
			t.Fatalf("bad devices: %s", raw)
		}
		return out.Data
	}
	count(1)
	first := login("Windows Chrome/130", "192.0.2.5")
	count(2)
	req("POST", "/api/v1/auth/logout", nil, first, 204)
	second := login("Windows Chrome/130", "192.0.2.6")
	count(2)
	third := login("Windows Chrome/131", "192.0.2.6")
	count(3)
	req("GET", "/api/v1/me", nil, second, 401)
	rows := list()
	if len(rows) != 2 || rows[1].Browser != "Chrome" || rows[1].IPAddress != "192.0.2.6" {
		t.Fatalf("unexpected devices %+v", rows)
	}
	revoke := func(index, status int, token string) {
		req("DELETE", devices+"/"+strconv.FormatInt(rows[index].ID, 10), map[string]any{}, token, status)
	}
	revoke(0, 404, member)
	revoke(1, 404, admin)
	req("GET", "/api/v1/me", nil, third, 200)
	revoke(1, 204, member)
	req("GET", "/api/v1/me", nil, third, 401)
	if len(list()) != 1 {
		t.Fatal("device still active")
	}
	login("Windows Chrome/131", "192.0.2.6")
	count(4)
	p := system.PreferenceInput{LoginEmail: true, PasswordInbox: true}
	req("PUT", prefs, p, member, 204)
	req("PUT", prefs, p, member, 409)
	req("PUT", prefs, p, admin, 400)
	marker = nil
	login("Macintosh Safari/17", "192.0.2.7")
	count(4)
	if f.mailbox.last.To != "op@qq.com" {
		t.Fatal("test mailbox did not receive new device alert")
	}
	req("GET", devices, nil, "", 401)
}
