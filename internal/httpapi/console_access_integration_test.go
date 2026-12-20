package httpapi

import (
	"testing"

	"zelior/internal/system"
)

func TestConsoleAccessByRole(t *testing.T) {
	f, admin := newAdminFixture(t)
	operator := f.loginOperator(t)
	request := f.requester(t)
	if !f.readAccess(t, admin).CanAccessConsole || !f.readAccess(t, operator).CanAccessConsole {
		t.Fatal("admin and operator with a page should have console access")
	}
	var id, page string
	if err := f.db.Raw(`SELECT role_id::text, permission_code FROM sys_role_permission rm JOIN sys_role r ON r.id=rm.role_id WHERE r.code='reader'`).Row().Scan(&id, &page); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/roles/" + id + "/permissions"
	grant := func(actor string, version int, restricted bool, status int) {
		t.Helper()
		request("PUT", path, map[string]any{"version": version, "permission_codes": []string{page}, "disallow_console": restricted}, actor, status)
	}
	grant(operator, 1, true, 403)
	grant(admin, 1, true, 200)
	grant(admin, 1, false, 409)
	// An old client replacing the same grants cannot implicitly undo a restriction.
	request("PUT", path, map[string]any{"version": 2, "permission_codes": []string{page}}, admin, 200)
	if access := f.readAccess(t, operator); access.CanAccessConsole || len(access.Permissions) != 0 {
		t.Fatalf("restricted role leaked grants: %+v", access)
	}
	request("GET", "/api/v1/users", nil, operator, 403)
	request("GET", "/api/v1/me", nil, operator, 200)

	f.grantCreator(t, system.RoleGrant)
	if f.readAccess(t, operator).CanAccessConsole {
		t.Fatal("button alone should not open console")
	}
	// Delegated grant permission cannot reactivate grants the operator lacks.
	grant(operator, 2, false, 403)
	f.grantCreator(t, system.RoleList)
	if !f.readAccess(t, operator).CanAccessConsole {
		t.Fatal("independent role should allow its page")
	}
	request("GET", "/api/v1/roles", nil, operator, 200)
	request("GET", "/api/v1/users", nil, operator, 403)
	grant(admin, 2, false, 200)
	request("GET", "/api/v1/users", nil, operator, 200)
	var successes int
	if err := f.db.Raw(`SELECT count(*) FROM sys_operation_log WHERE operation_code=? AND target_id=? AND result='SUCCESS'`, system.RoleGrant, id).Row().Scan(&successes); err != nil || successes != 2 {
		t.Fatalf("restriction audit count %d: %v", successes, err)
	}
}
