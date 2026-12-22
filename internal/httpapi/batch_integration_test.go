package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"zelior/internal/system"
)

func TestBatchOperations(t *testing.T) {
	f, admin := newAdminFixture(t)
	operator := f.loginOperator(t)
	request := f.requester(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := f.db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int, sql string, args ...any) {
		t.Helper()
		var n int
		if err := f.db.Raw(sql, args...).Row().Scan(&n); err != nil || n != want {
			t.Fatalf("%s got %d, want %d: %v", sql, n, want, err)
		}
	}
	rows := func(query string) []batchItem {
		t.Helper()
		var items []batchItem
		if err := f.db.Raw(query).Scan(&items).Error; err != nil || len(items) == 0 {
			t.Fatalf("%s: %v", query, err)
		}
		return items
	}
	status := func(resource, token, value string, items []batchItem, expected int) string {
		t.Helper()
		r := request(http.MethodPost, "/api/v1/"+resource+"/batch-status", batchStatusRequest{Items: items, Status: value}, token, expected)
		return r.Header().Get("X-Request-ID")
	}
	remove := func(resource, token string, items []batchItem, expected int) {
		t.Helper()
		request(http.MethodPost, "/api/v1/"+resource+"/batch-delete", batchDeleteRequest{Items: items}, token, expected)
	}

	exec("INSERT INTO sys_user(username,display_name,password_hash) VALUES ('bulk1','一',''),('bulk2','二','')")
	const query = "SELECT id,version FROM sys_user WHERE username LIKE 'bulk%' ORDER BY id"
	users := rows(query)
	if len(users) != 2 {
		t.Fatal(users)
	}
	status("users", operator, "DISABLED", users, 403)
	remove("users", operator, users, 403)
	remove("users", admin, []batchItem{users[0], users[0]}, 400)
	status("users", admin, "UNKNOWN", users, 400)
	remove("users", admin, []batchItem{}, 400)
	many := make([]batchItem, 101)
	for i := range many {
		many[i] = batchItem{ID: strconv.Itoa(i + 1), Version: 1}
	}
	remove("users", admin, many, 400)
	req := httptest.NewRequest("POST", "/api/v1/users/batch-delete", bytes.NewBufferString("{}"))
	req.Header.Set("Authorization", "Bearer "+admin)
	req.Header.Set("Origin", "https://untrusted.invalid")
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	f.router.ServeHTTP(response, req)
	if response.Code != 403 {
		t.Fatalf("cross-origin batch %d", response.Code)
	}
	stale := users[1]
	stale.Version++
	failed := status("users", admin, "DISABLED", []batchItem{users[0], stale}, 409)
	check(2, "SELECT count(*) FROM sys_user WHERE username LIKE 'bulk%' AND version=1 AND status='ENABLED'")
	check(0, "SELECT count(*) FROM sys_operation_log WHERE request_id=? AND result='SUCCESS'", failed)
	check(1, "SELECT count(*) FROM sys_operation_log WHERE request_id=? AND error_code='VERSION_CONFLICT'", failed)
	f.grantCreator(t, system.UserUpdate)
	success := status("users", operator, "DISABLED", users, 204)
	check(2, "SELECT count(*) FROM sys_operation_log WHERE request_id=? AND result='SUCCESS' AND operation_code='system:user:update'", success)
	check(2, "SELECT count(*) FROM sys_user WHERE username LIKE 'bulk%' AND version=2 AND status='DISABLED'")
	status("users", operator, "DISABLED", rows(query), 204)
	check(2, "SELECT count(*) FROM sys_user WHERE username LIKE 'bulk%' AND version=2")
	status("users", admin, "ENABLED", rows(query), 204)
	remove("users", admin, users, 409)
	remove("users", admin, rows(query), 204)
	check(0, "SELECT count(*) FROM sys_user WHERE username LIKE 'bulk%'")
	admins := rows("SELECT id,version FROM sys_user WHERE username='admin'")
	status("users", operator, "DISABLED", admins, 403)
	status("users", admin, "DISABLED", admins, 409)
	remove("users", admin, admins, 403)
	status("users", admin, "DISABLED", rows("SELECT id,version FROM sys_user WHERE username='operator'"), 204)
	status("users", admin, "ENABLED", rows("SELECT id,version FROM sys_user WHERE username='operator'"), 204)
	request("GET", "/api/v1/me/permissions", nil, operator, 401)
	// The old session must stay invalid even after reactivation.
	operator = loginBatchOperator(t, f)
	builtIn := rows("SELECT id,version FROM sys_role WHERE code='SUPER_ADMIN'")
	status("roles", admin, "DISABLED", builtIn, 403)
	remove("roles", admin, builtIn, 403)
	exec("INSERT INTO sys_role(code,name) VALUES ('bulk_a','批量甲'),('bulk_b','批量乙')")
	const roleSQL = "SELECT id,version FROM sys_role WHERE code LIKE 'bulk%'"
	status("roles", operator, "DISABLED", rows(roleSQL), 403)
	status("roles", admin, "DISABLED", rows(roleSQL), 204)
	exec("INSERT INTO sys_role_permission(role_id,permission_code) SELECT id,'system:parameter:delete' FROM sys_role WHERE code='bulk_b'")
	f.grantCreator(t, system.RoleUpdate)
	status("roles", operator, "ENABLED", rows(roleSQL), 403)
	check(2, "SELECT count(*) FROM sys_role WHERE code LIKE 'bulk%' AND status='DISABLED'")
	status("roles", admin, "ENABLED", rows(roleSQL), 204)
	remove("roles", admin, rows(roleSQL), 204)

	exec("INSERT INTO sys_dict_type(code,name) VALUES ('bulk_type','批量测试')")
	exec("INSERT INTO sys_dict_item(type_id,value,label) SELECT id,'a','甲' FROM sys_dict_type WHERE code='bulk_type'")
	const dictSQL = "SELECT id,version FROM sys_dict_type WHERE code='bulk_type'"
	dict := rows(dictSQL)
	path := "dict-types/" + dict[0].ID + "/items"
	const itemSQL = "SELECT i.id,i.version FROM sys_dict_item i JOIN sys_dict_type d ON i.type_id=d.id WHERE d.code='bulk_type'"
	if v, err := f.dictionaries.Options(t.Context(), "bulk_type"); err != nil || len(v) != 1 {
		t.Fatal(err, v)
	}
	status(path, admin, "DISABLED", rows(itemSQL), 204)
	if v, err := f.dictionaries.Options(t.Context(), "bulk_type"); err != nil || len(v) != 0 {
		t.Fatal(err, v)
	}
	status("dict-types", admin, "DISABLED", dict, 204)
	remove("dict-types", admin, rows(dictSQL), 409)
	remove(path, admin, rows(itemSQL), 204)
	remove("dict-types", admin, rows(dictSQL), 204)
	exec("INSERT INTO sys_parameter(key,value_type,value) VALUES('bulk.key','STRING','one')")
	const paramSQL = "SELECT id,version FROM sys_parameter WHERE key='bulk.key'"
	remove("parameters", admin, append(rows(paramSQL), rows("SELECT (m.value->>'id')::bigint AS id,(m.value->>'version')::bigint AS version FROM sys_config c CROSS JOIN LATERAL jsonb_each(c.parameter_meta) m LIMIT 1")...), 404)
	remove("parameters", admin, rows(paramSQL), 204)
	status("jobs", admin, "DISABLED", rows("SELECT id,version FROM sys_job"), 204)
	check(0, "SELECT count(*) FROM sys_job WHERE enabled OR next_run_at IS NOT NULL")
	status("jobs", admin, "ENABLED", rows("SELECT id,version FROM sys_job"), 204)
	check(0, "SELECT count(*) FROM sys_job WHERE NOT enabled OR next_run_at IS NULL")
	exec("INSERT INTO open_application(name,enabled) VALUES ('batch_app',true)")
	const appSQL = "SELECT id,version FROM open_application WHERE name='batch_app'"
	status("open-applications", operator, "DISABLED", rows(appSQL), 403)
	status("open-applications", admin, "DISABLED", rows(appSQL), 204)
	check(1, "SELECT count(*) FROM open_application WHERE name='batch_app' AND NOT enabled")
	remove("open-applications", admin, rows(appSQL), 204)
}

// Exercise both directions of the permission boundary using the same live
// session. Changing a grant must affect the very next batch request.
func TestBatchPermissionsAndRollback(t *testing.T) {
	f, admin := newAdminFixture(t)
	operator := f.loginOperator(t)
	request := f.requester(t)
	exec := func(sql string) {
		t.Helper()
		if err := f.db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO sys_user(username,display_name,password_hash) VALUES ('pair1','甲',''),('pair2','乙','')")
	exec("INSERT INTO sys_role(code,name) VALUES ('pair1','甲'),('pair2','乙')")
	exec("INSERT INTO sys_dict_type(code,name) VALUES ('pair1','甲'),('pair2','乙')")
	exec("INSERT INTO sys_dict_item(type_id,value,label) SELECT id,v,v FROM sys_dict_type CROSS JOIN (VALUES ('one'),('two')) AS a(v) WHERE code='pair1'")
	exec("INSERT INTO sys_parameter(key,value_type,value) VALUES('pair.1','STRING','a'),('pair.2','STRING','b')")
	exec("INSERT INTO open_application(name,enabled) VALUES ('pair1',true),('pair2',true)")
	var parent string
	if err := f.db.Raw("SELECT id FROM sys_dict_type WHERE code='pair1'").Row().Scan(&parent); err != nil {
		t.Fatal(err)
	}
	type resource struct {
		path, source              string
		status, delete, adminOnly bool
	}
	resources := []resource{
		{"users", "sys_user WHERE username LIKE 'pair%'", true, true, false},
		{"roles", "sys_role WHERE code LIKE 'pair%'", true, true, false},
		{"dict-types/" + parent + "/items", "sys_dict_item WHERE type_id=" + parent, true, true, false},
		{"dict-types", "sys_dict_type WHERE code LIKE 'pair%'", true, true, false},
		{"jobs", "sys_job WHERE code IN ('audit.login.cleanup','audit.operation.cleanup')", true, false, false},
		{"parameters", "sys_parameter WHERE key LIKE 'pair.%'", false, true, false},
		{"open-applications", "open_application WHERE name LIKE 'pair%'", true, true, true},
	}
	items := func(r resource, count int) []batchItem {
		t.Helper()
		var rows []batchItem
		if err := f.db.Raw("SELECT id,version FROM " + r.source + " ORDER BY id").Scan(&rows).Error; err != nil || len(rows) != count {
			t.Fatalf("%s: expected %d rows, got %v: %v", r.path, count, rows, err)
		}
		return rows
	}
	post := func(r resource, token string, rows []batchItem, status string, want int) {
		t.Helper()
		path := "/api/v1/" + r.path
		if status != "" {
			request("POST", path+"/batch-status", batchStatusRequest{Items: rows, Status: status}, token, want)
		} else {
			request("POST", path+"/batch-delete", batchDeleteRequest{Items: rows}, token, want)
		}
	}
	for _, r := range resources {
		pair := items(r, 2)
		if r.status {
			post(r, operator, pair, "DISABLED", 403)
		}
		if r.delete {
			post(r, operator, pair, "", 403)
		}
	}
	f.grantCreator(t, system.UserUpdate, system.RoleUpdate, system.DictionaryUpdate, system.JobUpdate, system.ParameterUpdate)
	for _, r := range resources {
		pair := items(r, 2)
		if r.delete {
			post(r, operator, pair, "", 403)
		}
		if !r.status {
			continue
		}
		token := operator
		if r.adminOnly {
			post(r, operator, pair, "DISABLED", 403)
			token = admin
		}
		post(r, token, pair, "DISABLED", 204)
		post(r, token, items(r, 2), "ENABLED", 204)
	}
	exec("DELETE FROM sys_role_permission WHERE role_id=(SELECT id FROM sys_role WHERE code='creator')")
	f.grantCreator(t, system.UserDelete, system.RoleDelete, system.DictionaryDelete, system.ParameterDelete)
	for _, r := range resources {
		pair := items(r, 2)
		if r.status {
			post(r, operator, pair, "DISABLED", 403)
		}
		if !r.delete {
			continue
		}
		token := operator
		if r.adminOnly {
			post(r, operator, pair, "", 403)
			token = admin
		}
		stale := slices.Clone(pair)
		stale[1].Version++
		post(r, token, stale, "", 409)
		if !slices.Equal(items(r, 2), pair) {
			t.Fatalf("%s: stale deletion changed rows", r.path)
		}
		post(r, token, pair, "", 204)
		items(r, 0)
	}
}

func loginBatchOperator(t *testing.T, f *integrationFixture) string {
	t.Helper()
	r := f.requester(t)("POST", "/api/v1/auth/login", map[string]string{"username": "operator", "password": f.operatorPassword}, "", 200)
	var login struct{ Data struct{ Token string } }
	if err := json.Unmarshal(r.Body.Bytes(), &login); err != nil || login.Data.Token == "" {
		t.Fatal("missing login token")
	}
	return login.Data.Token
}
