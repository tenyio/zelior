package httpapi

import (
	"encoding/json"
	"strconv"
	"testing"

	"zelior/internal/auth"
	"zelior/internal/system"
)

func TestMessages(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	request := f.requester(t)
	const path = "/api/v1/me/messages"
	list := func(token, query string) system.Inbox {
		t.Helper()
		var resp struct{ Data system.Inbox }
		if err := json.Unmarshal(request("GET", path+query, nil, token, 200).Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp.Data
	}
	request("GET", path, nil, "", 401)
	request("GET", path+"?status=unknown", nil, admin, 400)
	request("GET", path+"?page_size=0", nil, admin, 400)
	for _, input := range []map[string]string{{}, {"id": "1", "through_id": "1"}, {"id": "-1"}} {
		request("PATCH", path+"/read", input, admin, 400)
	}
	mine := list(member, "?status=unread")
	if mine.Unread != 1 || len(mine.Items) != 1 || mine.Items[0].ReadAt != nil || mine.Items[0].Body == "" {
		t.Fatalf("login message: %+v", mine)
	}
	id := strconv.FormatInt(mine.Items[0].ID, 10)
	if got := list(admin, "?selected="+id); got.Unread != 1 || got.Selected != nil {
		t.Fatal("unexpected inbox")
	}
	request("PATCH", path+"/read", map[string]string{"id": id}, admin, 404)
	if err := f.db.Exec("DELETE FROM sys_user_role WHERE user_id=(SELECT id FROM sys_user WHERE username='operator')").Error; err != nil {
		t.Fatal(err)
	}
	request("GET", "/api/v1/me/workspace", nil, member, 403)
	request("PATCH", path+"/read", map[string]string{"id": id}, member, 204)
	if got := list(member, "?status=unread&selected="+id); got.Total != 0 || got.Selected == nil || got.Selected.ReadAt == nil {
		t.Fatal("should still display opened message")
	}
	login := func() string {
		var other struct{ Data auth.LoginResult }
		response := request("POST", "/api/v1/auth/login", map[string]string{"username": "operator", "password": f.operatorPassword}, "", 200)
		if err := json.Unmarshal(response.Body.Bytes(), &other); err != nil {
			t.Fatal(err)
		}
		return other.Data.Token
	}
	second := login()
	latest := list(second, "?status=unread")
	if latest.Unread != 1 || latest.Items[0].ID <= mine.Items[0].ID {
		t.Fatal("read state not shared")
	}
	login()
	request("PATCH", path+"/read", map[string]string{"through_id": strconv.FormatInt(latest.LatestID, 10)}, member, 204)
	if got := list(second, "?status=read&page_size=1&page=2"); got.Total != 2 || got.Unread != 1 || len(got.Items) != 1 || got.Items[0].ID != mine.Items[0].ID {
		t.Fatalf("read pagination: %+v", got)
	}
	if list(admin, "").Unread != 1 {
		t.Fatal("read all crossed accounts")
	}
	var success, failed int
	if err := f.db.Raw("SELECT count(*) FILTER (WHERE result='SUCCESS'),count(*) FILTER (WHERE result='FAILURE') FROM sys_operation_log WHERE operation_code=?", system.MessageRead).Row().Scan(&success, &failed); err != nil || success != 2 || failed == 0 {
		t.Fatalf("message audits: %d %d %v", success, failed, err)
	}
	if err := f.db.Exec("DELETE FROM sys_login_log WHERE id=(SELECT login_log_id FROM sys_message WHERE id=?)", mine.Items[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if got := list(member, "?selected="+id); got.Total != 2 || got.Selected != nil {
		t.Fatal("login reminder outlived login record")
	}
	remaining := list(member, "")
	ids := []string{strconv.FormatInt(remaining.Items[0].ID, 10), strconv.FormatInt(remaining.Items[1].ID, 10)}
	foreign := strconv.FormatInt(list(admin, "").Items[0].ID, 10)
	batch := func(values ...string) map[string][]string { return map[string][]string{"ids": values} }
	request("PATCH", path+"/unread", map[string]string{"through_id": foreign}, member, 400)
	request("PATCH", path+"/read", batch(ids[0], ids[0]), member, 400)
	request("DELETE", path, batch(ids[0], foreign), member, 404)
	request("PATCH", path+"/unread", batch(ids[1], foreign), member, 404)
	if got := list(second, ""); got.Read != 1 || got.Unread != 1 || got.Total != 2 {
		t.Fatal("partial change after rollback")
	}
	request("PATCH", path+"/read", batch(ids...), member, 204)
	if got := list(second, "?status=unread"); got.Read != 2 || got.Total != 0 || got.Unread != 0 {
		t.Fatal("wrong read counts")
	}
	request("PATCH", path+"/unread", batch(ids...), member, 204)
	if got := list(second, "?status=read"); got.Read != 0 || got.Total != 0 || got.Unread != 2 {
		t.Fatal("wrong unread counts")
	}
	request("DELETE", path, batch(ids...), member, 204)
	if list(second, "").Total != 0 || list(admin, "").Total != 1 {
		t.Fatal("delete crossed accounts")
	}
	var events int
	if err := f.db.Raw("SELECT count(*) FROM sys_login_log WHERE username='operator' AND result='SUCCESS'").Row().Scan(&events); err != nil || events != 2 {
		t.Fatal("deleting messages changed login history", err)
	}
	if err := f.db.Raw("SELECT count(*) FROM sys_operation_log WHERE operation_code IN (?,?) AND result='SUCCESS' AND target_id=actor_id", system.MessageUnread, system.MessageDelete).Row().Scan(&events); err != nil || events != 2 {
		t.Fatal("missing message audits", err)
	}
}
