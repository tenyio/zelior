package httpapi

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"testing"
	"time"

	"zelior/internal/auth"
	"zelior/internal/core/cache"
	"zelior/internal/system"
)

func TestWorkspaceLayouts(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	request := f.requester(t)
	const path = "/api/v1/me/workspace"
	read := func(token string) system.WorkspaceLayouts {
		t.Helper()
		response := request("GET", path, nil, token, 200)
		var result struct{ Data system.WorkspaceLayouts }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Data
	}
	expect := func(layout system.DeviceLayout, version int64, ids ...string) {
		t.Helper()
		var actual []string
		for _, w := range layout.Widgets {
			actual = append(actual, w.ID)
		}
		if layout.Version != version || layout.Widgets == nil || !slices.Equal(actual, ids) {
			t.Fatalf("layout %+v want version %d and %v", layout, version, ids)
		}
	}
	change := func(v int, items ...system.WorkspaceWidget) map[string]any {
		if items == nil {
			items = []system.WorkspaceWidget{}
		}
		return map[string]any{"version": v, "widgets": items}
	}
	type widget = system.WorkspaceWidget
	desktop := func(version int, items ...widget) map[string]any {
		return map[string]any{"desktop": change(version, items...)}
	}
	request("GET", path, nil, "", 401)
	expect(read(admin).Desktop, 0, "users", "roles", "attachments", "logs", "shortcuts", "activity")
	expect(read(member).Mobile, 0, "users", "shortcuts", "activity")
	var other struct{ Data auth.LoginResult }
	response := request("POST", "/api/v1/auth/login", map[string]string{"username": "operator", "password": f.operatorPassword}, "", 200)
	if err := json.Unmarshal(response.Body.Bytes(), &other); err != nil || other.Data.Token == "" {
		t.Fatal("second login failed")
	}
	second := other.Data.Token
	for _, id := range []string{"roles", "attachments", "logs", "monitor"} {
		request("PATCH", path, desktop(0, widget{ID: id}), member, 403)
	}
	request("PATCH", path, desktop(0, widget{ID: "shortcuts", Hidden: []string{"open-applications"}}), member, 403)
	for _, bad := range []map[string]any{
		{}, {"desktop": map[string]any{"widgets": []widget{}}}, {"desktop": map[string]any{"version": 0}},
		desktop(0, widget{ID: "unknown"}), desktop(0, widget{ID: "users"}, widget{ID: "users"}), desktop(0, widget{ID: "users", Limit: 10}),
		desktop(0, widget{ID: "shortcuts", Height: 999}), {"mobile": change(0, widget{ID: "users", Span: 2})},
	} {
		request("PATCH", path, bad, member, 400)
	}

	request("PATCH", path, desktop(0, widget{ID: "shortcuts", Hidden: []string{"users"}}, widget{ID: "users", Span: 4, Height: 150}), member, 200)
	saved := read(second)
	expect(saved.Desktop, 1, "shortcuts", "users")
	expect(saved.Tablet, 0, "users", "shortcuts", "activity")
	request("PATCH", path, map[string]any{"tablet": change(0, widget{ID: "monitor"})}, member, 403)
	request("PATCH", path, map[string]any{"tablet": change(0, widget{ID: "activity", Limit: 3}, widget{ID: "users", Span: 3})}, second, 200)
	expect(read(member).Tablet, 1, "activity", "users")
	expect(read(admin).Tablet, 0, "users", "roles", "attachments", "logs", "shortcuts", "activity")
	expect(saved.Mobile, 0, "users", "shortcuts", "activity")
	if saved.Desktop.Widgets[1].Height != 150 || saved.Desktop.Widgets[1].Span != 4 || !slices.Equal(saved.Desktop.Widgets[0].Hidden, []string{"users"}) {
		t.Fatal("widget configuration was lost")
	}
	request("PATCH", path, map[string]any{"mobile": change(0, widget{ID: "users", Span: 3})}, second, 200)
	expect(read(member).Mobile, 1, "users")
	request("PATCH", path, desktop(0), second, 409)
	request("PATCH", path, map[string]any{"desktop": change(1), "tablet": change(1), "mobile": change(0)}, member, 409)
	expect(read(second).Tablet, 1, "activity", "users")
	request("PATCH", path, map[string]any{"tablet": change(0)}, member, 409)
	expect(read(second).Desktop, 1, "shortcuts", "users")
	request("PATCH", path, desktop(1), member, 200)
	expect(read(second).Desktop, 2)
	expect(read(second).Mobile, 1, "users")
	expect(read(admin).Desktop, 0, "users", "roles", "attachments", "logs", "shortcuts", "activity")
	request("PATCH", path, map[string]any{"desktop": change(0, widget{ID: "monitor"}), "mobile": change(0, widget{ID: "activity", Limit: 3})}, admin, 200)
	expect(read(admin).Desktop, 1, "monitor")
	request("PATCH", path, desktop(1, widget{ID: "users"}, widget{ID: "roles"}, widget{ID: "attachments"}, widget{ID: "logs"}, widget{ID: "shortcuts"}, widget{ID: "activity"}, widget{ID: "monitor"}), admin, 200)
	expect(read(admin).Desktop, 2, "users", "roles", "attachments", "logs", "shortcuts", "activity", "monitor")
	expect(read(admin).Mobile, 1, "activity")

	var role string
	if err := f.db.Raw("SELECT id FROM sys_role WHERE code='reader'").Row().Scan(&role); err != nil {
		t.Fatal(err)
	}
	setReader := func(v int, restricted bool, codes ...string) {
		request("PUT", "/api/v1/roles/"+role+"/permissions", map[string]any{"version": v, "disallow_console": restricted, "permission_codes": codes}, admin, 200)
	}
	f.grantCreator(t, system.RoleList)
	setReader(1, false, system.UserList, system.OperationLogList)
	request("PATCH", path, desktop(2, widget{ID: "users"}, widget{ID: "roles"}, widget{ID: "activity", Limit: 10}, widget{ID: "shortcuts", Hidden: []string{"users"}}), member, 200)
	expect(read(second).Desktop, 3, "users", "roles", "activity", "shortcuts")
	setReader(2, true, system.UserList, system.OperationLogList)
	filtered := read(second)
	expect(filtered.Desktop, 3, "roles", "activity", "shortcuts")
	if len(filtered.Desktop.Widgets[2].Hidden) != 0 {
		t.Fatal("revoked page leaked through shortcuts")
	}
	expect(filtered.Mobile, 1)
	request("PATCH", path, desktop(3, widget{ID: "logs"}), second, 403)
	request("PATCH", path, desktop(3, widget{ID: "shortcuts"}, widget{ID: "activity"}), second, 200)
	setReader(3, false, system.UserList, system.OperationLogList)
	restored := read(member)
	expect(restored.Desktop, 4, "users", "shortcuts", "activity")
	if !slices.Equal(restored.Desktop.Widgets[1].Hidden, []string{"users"}) {
		t.Fatal("hidden shortcut was lost")
	}
	var creator string
	if err := f.db.Raw("SELECT id FROM sys_role WHERE code='creator'").Row().Scan(&creator); err != nil {
		t.Fatal(err)
	}
	request("PUT", "/api/v1/roles/"+creator+"/permissions", map[string]any{"version": 1, "permission_codes": []string{system.UserCreate}}, admin, 200)
	setReader(4, true, system.UserList)
	request("GET", path, nil, member, 403)
	request("PATCH", path, desktop(4), second, 403)
	request("GET", "/api/v1/me", nil, member, 200)
	var success, conflicts int
	if err := f.db.Raw("SELECT count(*) FILTER (WHERE result='SUCCESS'), count(*) FILTER (WHERE error_code='VERSION_CONFLICT') FROM sys_operation_log WHERE operation_code=? AND target_id=actor_id", system.WorkspaceUpdate).Row().Scan(&success, &conflicts); err != nil || success != 8 || conflicts != 3 {
		t.Fatalf("workspace audits: %d success %d conflicts %v", success, conflicts, err)
	}
}

func TestWorkspaceStatistics(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	request := f.requester(t)
	const path = "/api/v1/me/workspace/stats"
	read := func(token, query string) system.WorkspaceStats {
		t.Helper()
		response := request("GET", path+query, nil, token, 200)
		var result struct{ Data system.WorkspaceStats }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Data == nil {
			t.Fatalf("stats: %s", response.Body)
		}
		return result.Data
	}
	ctx := t.Context()
	key := func(name string) string { return f.prefix + ":cache:workspace:" + name }
	check := func() {
		t.Helper()
		want := system.WorkspaceStats{}
		for k, q := range map[string]string{"users": "sys_user", "roles": "sys_role", "attachments": "site_attachment WHERE NOT is_avatar AND NOT s3_detached", "logs": "sys_operation_log"} {
			var n int64
			if err := f.db.Raw("SELECT count(*) FROM " + q).Row().Scan(&n); err != nil {
				t.Fatal(err)
			}
			want[k] = n
		}
		if got := read(admin, ""); !maps.Equal(got, want) {
			t.Fatalf("stats %v want %v", got, want)
		}
		for name, n := range want {
			cached, err := f.client.Get(ctx, key(name)).Int64()
			if err != nil || cached != n || f.client.TTL(ctx, key(name)).Val() <= 0 {
				t.Fatalf("redis %s=%d want %d: %v", name, cached, n, err)
			}
		}
		if got := read(member, ""); !maps.Equal(got, system.WorkspaceStats{"users": want["users"]}) {
			t.Fatalf("unexpected member stats %v", got)
		}
	}
	request("GET", path, nil, "", 401)
	request("GET", path+"?widgets=users,users", nil, admin, 400)
	request("GET", path+"?widgets=unknown", nil, admin, 400)
	check()
	if got := read(admin, "?widgets=attachments"); !maps.Equal(got, system.WorkspaceStats{"attachments": 0}) {
		t.Fatal(got)
	}
	if got := read(member, "?widgets=roles"); len(got) != 0 {
		t.Fatal(got)
	}
	// A warm read must not recount or extend cached totals.
	if err := f.client.Set(ctx, key("users"), 42, time.Second*20).Err(); err != nil {
		t.Fatal(err)
	}
	if got := read(member, ""); got["users"] != 42 {
		t.Fatal("cache miss", got)
	}
	user := map[string]string{"username": "test-stats", "display_name": "仪表盘"}
	request("POST", "/api/v1/users", user, admin, 201)
	if f.client.Exists(ctx, key("users"), key("logs")).Val() != 0 || f.client.Exists(ctx, key("roles"), key("attachments")).Val() != 2 {
		t.Fatal("unexpected invalidation scope")
	}
	check()
	request("POST", "/api/v1/users", user, admin, 409)
	check()
	request("POST", "/api/v1/roles", map[string]string{"code": "STATS", "name": "统计", "status": "DISABLED"}, admin, 201)
	check()
	var id string
	if err := f.db.Raw("SELECT id FROM sys_role WHERE code='STATS'").Row().Scan(&id); err != nil {
		t.Fatal(err)
	}
	request("POST", "/api/v1/roles/batch-delete", map[string]any{"items": []map[string]any{{"id": id, "version": 1}}}, admin, 204)
	check()
	file := f.uploadFile(t, admin, "/api/v1/attachments?policy_id=1", "stats.txt", []byte("stats"), 200)
	check()
	request("POST", "/api/v1/attachments/delete", map[string]any{"items": []map[string]any{{"id": strconv.FormatInt(file.ID, 10), "version": file.Version}}}, admin, 204)
	check()
	// An in-flight cold read may not refill a key invalidated after its snapshot.
	backend := cache.Backend{Redis: f.client, Prefix: f.prefix}
	backend.InvalidateCounts(ctx, "workspace", "users")
	old := backend.ReadCounts(ctx, "workspace", []string{"users"})
	backend.InvalidateCounts(ctx, "workspace", "users")
	old.Publish(ctx, map[string]int64{"users": 42})
	check()
}

func (f *integrationFixture) checkAttachmentCount(t *testing.T, token string, want int64) {
	t.Helper()
	var result struct{ Data system.WorkspaceStats }
	response := f.requester(t)("GET", "/api/v1/me/workspace/stats?widgets=attachments", nil, token, 200)
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || !maps.Equal(result.Data, system.WorkspaceStats{"attachments": want}) {
		t.Fatalf("expected %d visible attachments, got %s", want, response.Body)
	}
}
