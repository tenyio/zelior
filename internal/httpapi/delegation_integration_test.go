package httpapi

import (
	"encoding/json"
	"testing"

	"zelior/internal/auth"
	"zelior/internal/system"
)

// A page grant only opens its list. Detail links, commands and batch endpoints
// still require their own grants, even if the browser omits their controls.
func TestConsolePageOnlyActions(t *testing.T) {
	f, _ := newAdminFixture(t)
	actor := f.loginOperator(t)
	for _, p := range auth.Permissions() {
		if p.Page && !p.SuperAdminOnly && p.Code != system.UserList {
			f.grantCreator(t, p.Code)
		}
	}
	request := f.requester(t)
	const api = "/api/v1/"
	for _, path := range []string{"users", "roles", "parameters", "dict-types", "dict-types/1/items", "operation-logs", "login-logs", "jobs", "system/monitor"} {
		request("GET", api+path, nil, actor, 200)
	}
	for _, path := range []string{"users/2", "users/2/roles", "roles/2", "roles/2/permissions", "parameters/1", "dict-types/1", "dict-types/1/items/1", "operation-logs/1", "login-logs/1", "jobs/1/runs", "open-applications"} {
		request("GET", api+path, nil, actor, 403)
	}
	for _, tc := range []struct {
		method, path string
		body         map[string]any
	}{
		{"POST", "users", map[string]any{"username": "testuser", "display_name": "Test"}},
		{"PATCH", "users/2", map[string]any{"version": 1, "display_name": "Test"}},
		{"PUT", "users/2/roles", map[string]any{"version": 1, "role_ids": []string{}}},
		{"POST", "users/2/reset-password", map[string]any{"version": 1}},
		{"POST", "roles", map[string]any{"code": "testrole", "name": "Test"}},
		{"PATCH", "roles/2", map[string]any{"version": 1, "name": "Test"}},
		{"PUT", "roles/2/permissions", map[string]any{"version": 1, "permission_codes": []string{}}},
		{"POST", "parameters", map[string]any{"key": "test.key", "value_type": "STRING", "value": "test"}},
		{"PATCH", "parameters/1", map[string]any{"version": 1, "value": "test"}},
		{"POST", "dict-types", map[string]any{"code": "test_type", "name": "Test"}},
		{"PATCH", "dict-types/1", map[string]any{"version": 1, "name": "Test"}},
		{"POST", "dict-types/1/items", map[string]any{"value": "demo", "label": "Test"}},
		{"PATCH", "dict-types/1/items/1", map[string]any{"version": 1, "label": "Test"}},
		{"PATCH", "jobs/1", map[string]any{"version": 1, "enabled": false, "cron": "0 3 * * *"}},
	} {
		request(tc.method, api+tc.path, tc.body, actor, 403)
	}
	request("POST", api+"jobs/1/run", nil, actor, 403)
	for _, path := range []string{"users", "roles", "parameters", "dict-types", "dict-types/1/items", "open-applications"} {
		request("DELETE", api+path+"/1?version=1", nil, actor, 403)
		request("POST", api+path+"/batch-delete", map[string]any{"items": []batchItem{{ID: "1", Version: 1}}}, actor, 403)
	}
	for _, path := range []string{"users", "roles", "dict-types", "dict-types/1/items", "jobs", "open-applications"} {
		request("POST", api+path+"/batch-status", map[string]any{"status": "DISABLED", "items": []batchItem{{ID: "1", Version: 1}}}, actor, 403)
	}
}

func TestDelegatedManagementScope(t *testing.T) {
	f, admin := newAdminFixture(t)
	actor := f.loginOperator(t)
	f.grantCreator(t, system.UserGrant, system.UserUpdate, system.UserDelete, system.UserResetPassword, system.RoleList, system.RoleGrant, system.RoleUpdate, system.RoleDelete)
	request := f.requester(t)
	for _, sql := range []string{
		"INSERT INTO sys_role(code,name) VALUES ('limited','Limited'),('senior','Senior')",
		"INSERT INTO sys_user(username,display_name,password_hash) VALUES ('junior','Junior','unused'),('manager','Manager','unused')",
		"INSERT INTO sys_role_permission(role_id,permission_code) SELECT id,'system:user:list' FROM sys_role WHERE code='limited'",
		"INSERT INTO sys_role_permission(role_id,permission_code) SELECT id,'system:job:run' FROM sys_role WHERE code='senior'",
		"INSERT INTO sys_user_role(user_id,role_id) SELECT u.id,r.id FROM sys_user u CROSS JOIN sys_role r WHERE u.username='manager' AND r.code='senior'",
	} {
		if err := f.db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	var junior, manager, limited, senior, operator, reader, creator string
	if err := f.db.Raw(`SELECT (SELECT id FROM sys_user WHERE username='junior'),(SELECT id FROM sys_user WHERE username='manager'),
 (SELECT id FROM sys_role WHERE code='limited'),(SELECT id FROM sys_role WHERE code='senior'),
 (SELECT id FROM sys_user WHERE username='operator'),(SELECT id FROM sys_role WHERE code='reader'),
 (SELECT id FROM sys_role WHERE code='creator')`).Row().Scan(&junior, &manager, &limited, &senior, &operator, &reader, &creator); err != nil {
		t.Fatal(err)
	}
	const users = "/api/v1/users/"
	const roles = "/api/v1/roles/"
	assignment := func(ids ...string) any { return map[string]any{"version": 1, "role_ids": ids} }
	permissions := func(codes ...string) any { return map[string]any{"version": 1, "permission_codes": codes} }
	batch := func(a, b string) any {
		return map[string]any{"items": []map[string]any{{"id": a, "version": 1}, {"id": b, "version": 1}}}
	}
	deny := func(method, path string, body any) {
		t.Helper()
		res := request(method, path, body, actor, 403)
		var count int
		err := f.db.Raw("SELECT count(*) FROM sys_operation_log WHERE request_id=? AND actor_id=? AND result='FAILURE' AND error_code='FORBIDDEN'", res.Header().Get("X-Request-ID"), operator).Row().Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("missing denial audit for %s %s: %d %v", method, path, count, err)
		}
	}
	var options struct{ Data system.UserRoleSelection }
	if err := json.Unmarshal(request("GET", users+junior+"/roles", nil, actor, 200).Body.Bytes(), &options); err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{}
	for _, role := range options.Data.Roles {
		allowed[role.Code] = role.Grantable
	}
	if seniorAllowed, present := allowed["senior"]; !present || seniorAllowed || !allowed["limited"] || options.Data.OutsideScope {
		t.Fatalf("incorrect delegation options: %v", allowed)
	}
	for _, path := range []string{users + manager + "/roles", roles + senior + "/permissions"} {
		var result struct {
			Data struct {
				OutsideScope bool `json:"outside_scope"`
			}
		}
		if err := json.Unmarshal(request("GET", path, nil, actor, 200).Body.Bytes(), &result); err != nil || !result.Data.OutsideScope {
			t.Fatalf("unprotected selection %s: %v", path, err)
		}
	}
	deny("PUT", users+operator+"/roles", assignment(reader, creator, senior))
	deny("PUT", users+junior+"/roles", assignment(limited, senior))
	deny("PUT", roles+creator+"/permissions", permissions(system.JobExecute))
	deny("PUT", users+manager+"/roles", assignment(limited))
	deny("PUT", roles+senior+"/permissions", permissions(system.UserList))
	deny("PUT", roles+senior+"/permissions", map[string]any{"version": 1, "permission_codes": []string{system.JobExecute}, "disallow_console": true})
	deny("PATCH", roles+senior, map[string]any{"version": 1, "status": "DISABLED"})
	deny("PATCH", users+manager, map[string]any{"version": 1, "status": "DISABLED"})
	deny("POST", users+manager+"/reset-password", map[string]any{"version": 1})
	deny("POST", users+"batch-delete", batch(junior, manager))
	deny("POST", roles+"batch-delete", batch(limited, senior))
	for _, pair := range []struct{ path, a, b string }{{users, junior, manager}, {roles, limited, senior}} {
		deny("POST", pair.path+"batch-status", map[string]any{"status": "DISABLED", "items": []batchItem{{ID: pair.a, Version: 1}, {ID: pair.b, Version: 1}}})
	}
	deny("DELETE", users+manager+"?version=1", nil)
	deny("DELETE", roles+senior+"?version=1", nil)
	var count int
	if err := f.db.Raw("SELECT count(*) FROM sys_operation_log WHERE result='SUCCESS' AND actor_id=?", operator).Row().Scan(&count); err != nil || count != 0 {
		t.Fatalf("unexpected success audit %d %v", count, err)
	}
	request("PUT", users+junior+"/roles", assignment(limited), actor, 200)
	request("PUT", roles+limited+"/permissions", permissions(system.UserList, system.RoleList), actor, 200)
	request("PATCH", roles+senior, map[string]any{"version": 1, "status": "DISABLED"}, admin, 200)
	deny("PUT", users+manager+"/roles", assignment(limited))
	deny("PUT", roles+senior+"/permissions", map[string]any{"version": 2, "permission_codes": []string{}})
	deny("POST", users+manager+"/reset-password", map[string]any{"version": 1})
	var selection struct{ Data system.UserRoleSelection }
	result := request("GET", users+junior+"/roles", nil, actor, 200)
	if err := json.Unmarshal(result.Body.Bytes(), &selection); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, option := range selection.Data.Roles {
		if option.Code == "limited" && option.Grantable && option.Assigned {
			found = true
		}
		if option.Code == "senior" || option.Code == "SUPER_ADMIN" {
			t.Fatal("unexpected role option")
		}
	}
	if !found {
		t.Fatal("missing grantable role")
	}
	f.grantCreator(t, system.JobExecute)
	request("PATCH", roles+senior, map[string]any{"version": 2, "status": "ENABLED"}, actor, 200)
	request("PUT", users+manager+"/roles", assignment(limited), actor, 200)
}
