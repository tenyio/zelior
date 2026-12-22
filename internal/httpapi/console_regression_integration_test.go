package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"zelior/internal/auth"
	"zelior/internal/rediskey"
	"zelior/internal/system"
)

func TestConsoleMultiRoleRegression(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	request := f.requester(t)
	var reader, creator, registered, user string
	users, roles := system.UserList, system.RoleList
	if err := f.db.Raw(`SELECT
		(SELECT id FROM sys_role WHERE code='reader'),
		(SELECT id FROM sys_role WHERE code='creator'),
		(SELECT id FROM sys_role WHERE code='REGISTERED_USER'),
		(SELECT id FROM sys_user WHERE username='operator')`).Row().Scan(&reader, &creator, &registered, &user); err != nil {
		t.Fatal(err)
	}
	assign := func(version int, ids ...string) {
		t.Helper()
		request("PUT", "/api/v1/users/"+user+"/roles", map[string]any{"version": version, "role_ids": ids}, admin, 200)
	}
	grant := func(id string, version int, restricted bool, ids ...string) {
		t.Helper()
		request("PUT", "/api/v1/roles/"+id+"/permissions", map[string]any{"version": version, "permission_codes": ids, "disallow_console": restricted}, admin, 200)
	}
	verify := func(expected ...string) {
		t.Helper()
		access := f.readAccess(t, member)
		if access.IsSuperAdmin || access.CanAccessConsole != (len(expected) > 0) || !slices.Equal(access.Permissions, expected) {
			t.Fatalf("expected %v, got %+v", expected, access)
		}
		const stats = "/api/v1/me/workspace/stats"
		var totals struct{ Data system.WorkspaceStats }
		if !access.CanAccessConsole {
			request("GET", stats, nil, member, 403)
		} else if err := json.Unmarshal(request("GET", stats, nil, member, 200).Body.Bytes(), &totals); err != nil || len(totals.Data) != len(expected) {
			t.Fatalf("unexpected counts %v for %v", totals.Data, expected)
		}
		for path, permission := range map[string]string{"users": system.UserList, "roles": system.RoleList} {
			if _, ok := totals.Data[path]; ok != slices.Contains(expected, permission) {
				t.Fatalf("%s visibility mismatch for %v", path, expected)
			}
			status := 403
			if slices.Contains(expected, permission) {
				status = 200
			}
			request("GET", "/api/v1/"+path, nil, member, status)
		}
	}
	grant(creator, 1, false, users, roles)
	assign(1, reader, creator, registered)
	verify(system.RoleList, system.UserList)
	grant(reader, 1, true, users)
	verify(system.RoleList, system.UserList)
	grant(creator, 2, false, roles)
	verify(system.RoleList)
	request("PATCH", "/api/v1/roles/"+creator, map[string]any{"version": 3, "status": "DISABLED"}, admin, 200)
	verify()
	request("POST", "/api/v1/roles/batch-status", map[string]any{"status": "ENABLED", "items": []map[string]any{{"id": creator, "version": 4}}}, admin, 204)
	verify(system.RoleList)
	grant(reader, 2, false, users)
	verify(system.RoleList, system.UserList)
	assign(2, reader, registered)
	verify(system.UserList)
	assign(3, registered)
	verify()
	request("GET", "/api/v1/me", nil, member, 200)
	for _, path := range []string{"users/" + user, "users/" + user + "/roles", "roles/" + reader, "roles/" + reader + "/permissions", "parameters", "dict-types", "operation-logs", "login-logs", "system/monitor", "jobs", "open-applications"} {
		request("GET", "/api/v1/"+path, nil, member, 403)
	}
	request("PUT", "/api/v1/users/"+user+"/roles", map[string]any{"version": 4, "role_ids": []string{creator}}, member, 403)
	request("PUT", "/api/v1/roles/"+registered+"/permissions", map[string]any{"version": 1, "permission_codes": []string{users}, "disallow_console": false}, member, 403)
	for path, id := range map[string]string{"roles": reader, "users": user, "parameters": "1", "dict-types": "1", "open-applications": "1"} {
		request("POST", "/api/v1/"+path+"/batch-delete", map[string]any{"items": []map[string]any{{"id": id, "version": 1}}}, member, 403)
	}
	verify()
	request("GET", "/api/v1/menus", nil, admin, 404)
	request("GET", "/api/v1/roles/"+reader+"/menus", nil, admin, 404)
	// Old installations can have an application-management association.
	// It must be removable, but can never open the console or a management API.
	assign(4, creator, registered)
	f.grantCreator(t, "open:application:manage")
	request("PUT", "/api/v1/users/"+user+"/roles", map[string]any{"role_ids": []string{registered}, "version": 5}, member, 403)
	verify(system.RoleList)
	request("GET", "/api/v1/open-applications", nil, member, 403)
	var selection struct {
		Data system.RolePermissionSelection
	}
	result := request("GET", "/api/v1/roles/"+creator+"/permissions", nil, admin, 200)
	if err := json.Unmarshal(result.Body.Bytes(), &selection); err != nil || !slices.ContainsFunc(selection.Data.Permissions, func(m system.PermissionOption) bool {
		return m.SuperAdminOnly && m.Assigned && !m.Grantable && m.Code == "open:application:manage"
	}) {
		t.Fatal("reserved application permission presented as grantable")
	}
}

func TestConsoleNotificationAcrossInstances(t *testing.T) {
	f, _ := newAdminFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	other := *f.service
	other.AccessEvents = auth.NewAccessEvents()
	done := make(chan struct{})
	go func() { defer close(done); other.ListenAccessChanges(ctx) }()
	defer func() { cancel(); <-done }()
	channel := rediskey.AccessChanges(f.prefix)
	for {
		subs, err := f.client.PubSubNumSub(ctx, channel).Result()
		if err != nil {
			t.Fatal(err)
		}
		if subs[channel] > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	event := other.AccessEvents.Next()
	f.service.NotifyAccessChanges(ctx)
	select {
	case <-event:
	case <-ctx.Done():
		t.Fatal("other instance was not notified")
	}
}

func TestConsoleWatchDoesNotRenewSession(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	request := f.requester(t)
	var current struct{ Data accountAccess }
	if err := json.Unmarshal(request("GET", "/api/v1/me/permissions", nil, member, 200).Body.Bytes(), &current); err != nil || current.Data.Revision == "" {
		t.Fatalf("initial revision: %v", err)
	}
	var reader string
	if err := f.db.Raw("SELECT id FROM sys_role WHERE code='reader'").Row().Scan(&reader); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	_, sid, err := f.service.Authenticate(ctx, member)
	if err != nil {
		t.Fatal(err)
	}
	key := rediskey.Session(f.prefix, sid)
	if err := f.client.Expire(ctx, key, time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	request("GET", "/api/v1/me/workspace/stats", nil, admin, 200)
	watch := "/api/v1/me/permissions?watch=" + current.Data.Revision
	request("GET", watch, nil, "", 401)
	req := httptest.NewRequestWithContext(ctx, "GET", watch, nil)
	req.Header.Set("Authorization", "Bearer "+member)
	recorder := httptest.NewRecorder()
	complete := make(chan struct{})
	go func() { defer close(complete); f.router.ServeHTTP(recorder, req) }()
	select {
	case <-complete:
		t.Fatal("unchanged watch returned early")
	case <-time.After(75 * time.Millisecond):
	}
	request("PATCH", "/api/v1/roles/"+reader, map[string]any{"version": 1, "status": "DISABLED"}, admin, 200)
	select {
	case <-complete:
	case <-ctx.Done():
		t.Fatal("permission watch was not notified")
	}
	var next struct{ Data accountAccess }
	if err := json.Unmarshal(recorder.Body.Bytes(), &next); err != nil || recorder.Code != 200 || next.Data.Revision == current.Data.Revision || next.Data.CanAccessConsole || len(next.Data.Permissions) > 0 {
		t.Fatalf("unexpected watch response: %s", recorder.Body)
	}
	if ttl, err := f.client.PTTL(ctx, key).Result(); err != nil || ttl <= 0 || ttl > time.Minute {
		t.Fatalf("watch extended session to %v: %v", ttl, err)
	}
	request("GET", "/api/v1/me/workspace/stats", nil, member, 403)
	request("POST", "/api/v1/auth/logout", nil, member, 204)
	request("GET", watch, nil, member, 401)
}
