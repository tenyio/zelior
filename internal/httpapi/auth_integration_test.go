package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"zelior/internal/auth"
	"zelior/internal/requestlog"
	"zelior/internal/system"
)

func TestAuthenticationFlow(t *testing.T) {
	f := newIntegrationFixture(t)
	db, client, prefix, router, service := f.db, f.client, f.prefix, f.router, f.service
	request := f.requester(t)
	const username = "admin"
	oldPassword := rand.Text()[:10]
	newPassword := rand.Text()[:10]
	setup := auth.SetupInput{Username: username, DisplayName: "管理员", Password: oldPassword}
	request(http.MethodGet, "/", nil, "", http.StatusNotFound)
	request(http.MethodGet, "/assets/app.js", nil, "", http.StatusNotFound)
	request(http.MethodGet, "/assets/style.css", nil, "", http.StatusNotFound)
	request(http.MethodGet, "/health/ready", nil, "", http.StatusOK)
	shortSetup := setup
	shortSetup.Password = oldPassword[:9]
	request(http.MethodPost, "/api/v1/setup", shortSetup, "", http.StatusBadRequest)
	request(http.MethodPost, "/api/v1/setup", setup, "", http.StatusCreated)
	request(http.MethodPost, "/api/v1/setup", setup, "", http.StatusConflict)
	login := func(password string) string {
		t.Helper()
		response := request(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": username, "password": password}, "", http.StatusOK)
		var result struct{ Data auth.LoginResult }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Data.Token == "" || result.Data.TokenType != "Bearer" {
			t.Fatalf("invalid login response: %v", err)
		}
		return result.Data.Token
	}
	token := login(oldPassword)
	for _, family := range []struct {
		part string
		ttl  time.Duration
	}{
		{"auth:session", 30 * time.Minute},
		{"auth:login-limit:ip", 15 * time.Minute},
		{"auth:login-limit:account", 15 * time.Minute},
	} {
		keys := client.Scan(t.Context(), 0, prefix+":"+family.part+":*", 0).Iterator()
		if !keys.Next(t.Context()) {
			t.Fatalf("Redis key missing for %s: %v", family.part, keys.Err())
		}
		if family.part == "auth:session" && strings.Contains(strings.TrimPrefix(keys.Val(), prefix+":auth:session:"), ":") {
			t.Fatal("expected the session ID directly after the session prefix")
		}
		ttl, err := client.PTTL(t.Context(), keys.Val()).Result()
		if err != nil || ttl <= 0 || ttl > family.ttl {
			t.Fatalf("unexpected Redis TTL for %s: %s (%v)", family.part, ttl, err)
		}
	}
	request(http.MethodGet, "/api/v1/me", nil, token, http.StatusOK)
	request(http.MethodGet, "/api/v1/me", nil, "", http.StatusUnauthorized)
	const accountAccess = "/api/v1/me/permissions"
	request(http.MethodGet, accountAccess, nil, "", http.StatusUnauthorized)
	readAccess := func(token string) auth.Access { return f.readAccess(t, token) }
	if access := readAccess(token); !access.IsSuperAdmin || !slices.Contains(access.Permissions, system.RoleGrant) {
		t.Fatal("missing super administrator access")
	}
	cookieOnly := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	cookieOnly.AddCookie(&http.Cookie{Name: "Admin-Token", Value: token})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, cookieOnly)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("cookie-only authentication: got %d, want 401", response.Code)
	}
	request(http.MethodPost, "/api/v1/auth/logout", nil, token, http.StatusNoContent)
	request(http.MethodGet, "/api/v1/me", nil, token, http.StatusUnauthorized)
	token = login(oldPassword)
	otherSession := login(oldPassword)
	request(http.MethodPost, "/api/v1/me/password", map[string]string{"current_password": oldPassword, "new_password": newPassword[:9]}, token, http.StatusBadRequest)
	request(http.MethodPost, "/api/v1/me/password", map[string]string{"current_password": oldPassword, "new_password": newPassword}, token, http.StatusBadRequest)
	if err := db.Exec("UPDATE sys_user SET email='admin@qq.com',email_verified=true WHERE username='admin'").Error; err != nil {
		t.Fatal(err)
	}
	request("POST", "/api/v1/me/email-code", map[string]string{"purpose": "change-password", "email": "admin@qq.com"}, token, 200)
	request(http.MethodPost, "/api/v1/me/password", map[string]string{"current_password": oldPassword, "new_password": newPassword, "email_code": f.mailbox.code()}, token, http.StatusNoContent)
	request(http.MethodGet, "/api/v1/me", nil, otherSession, http.StatusUnauthorized)
	token = login(newPassword)
	request(http.MethodGet, "/api/v1/me", nil, token, http.StatusOK)
	request(http.MethodGet, "/api/v1/orgs", nil, token, http.StatusNotFound)
	operator := f.loginOperator(t)
	t.Run("API quotas shared across routers", func(t *testing.T) {
		verifyAPILimits(t, service, client, prefix+"-api", token, operator)
	})
	t.Run("access logs include request timings", func(t *testing.T) {
		var logBuffer bytes.Buffer
		log := slog.New(slog.NewJSONHandler(&logBuffer, nil))
		loggedDB := db.Session(&gorm.Session{Logger: requestlog.DatabaseLogger()})
		loggedAuth := *service
		loggedAuth.DB = loggedDB
		loggedRouter, err := NewRouter(log, RouterOptions{}, Services{
			Auth:  &loggedAuth,
			Users: system.Users{DB: loggedDB},
			APILimiter: auth.APILimiter{
				Redis: client, Prefix: prefix + "-trace", Window: time.Minute, IPLimit: 10, UserRouteLimit: 10,
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		var operatorID int64
		if err := db.Raw("SELECT id FROM sys_user WHERE username = ?", "operator").Scan(&operatorID).Error; err != nil {
			t.Fatal(err)
		}
		requestPath := fmt.Sprintf("/api/v1/users/%d?private=trace-query-fixture", operatorID)
		req := httptest.NewRequest(http.MethodGet, requestPath, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-Request-ID", "trace-caller-fixture")
		res := httptest.NewRecorder()
		loggedRouter.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("expected protected user detail to succeed, got %d", res.Code)
		}
		for _, value := range []string{"trace-query-fixture", "trace-caller-fixture", token, "SELECT"} {
			if strings.Contains(logBuffer.String(), value) {
				t.Fatal("access log contains unapproved request or query data")
			}
		}
		var event struct {
			RequestID    string           `json:"request_id"`
			Route        string           `json:"route"`
			Status       int              `json:"status"`
			DBStatements int              `json:"db_statements"`
			DBErrors     *int             `json:"db_errors"`
			Stages       map[string]int64 `json:"stages"`
		}
		if err := json.Unmarshal(logBuffer.Bytes(), &event); err != nil || event.RequestID == "" ||
			event.RequestID != res.Header().Get("X-Request-ID") || event.Route != "/api/v1/users/:id" ||
			event.Status != http.StatusOK || event.DBStatements < 3 || event.DBErrors == nil || *event.DBErrors != 0 {
			t.Fatalf("unexpected access log timing event: %+v, err=%v", event, err)
		}
		for _, stage := range []string{"ingress_limit_ms", "authentication_ms", "user_limit_ms", "authorization_ms", "handler_ms"} {
			if _, ok := event.Stages[stage]; !ok {
				t.Errorf("missing timing stage %s", stage)
			}
		}
	})
	if access := readAccess(operator); access.IsSuperAdmin || !access.CanAccessConsole || !slices.Equal(access.Permissions, []string{system.UserList}) {
		t.Fatalf("unexpected operator permissions: %+v", access)
	}
	request(http.MethodGet, "/api/v1/users", nil, "", http.StatusUnauthorized)
	list := request(http.MethodGet, "/api/v1/users?username=ADMIN&status=ENABLED", nil, operator, http.StatusOK)
	var page struct {
		Data  []system.User
		Total int
	}
	if err := json.Unmarshal(list.Body.Bytes(), &page); err != nil || page.Total != 1 || len(page.Data) != 1 || page.Data[0].Username != username || page.Data[0].ID != 1 || !page.Data[0].IsSuperAdmin {
		t.Fatalf("unexpected seeded RBAC list: %s", list.Body)
	}
	detailPath := fmt.Sprintf("/api/v1/users/%d", page.Data[0].ID)
	request(http.MethodGet, detailPath, nil, operator, http.StatusForbidden)
	detail := request(http.MethodGet, detailPath, nil, token, http.StatusOK)
	var adminDetail struct{ Data system.User }
	if err := json.Unmarshal(detail.Body.Bytes(), &adminDetail); err != nil || !adminDetail.Data.IsSuperAdmin {
		t.Fatalf("expected super administrator marker: %s", detail.Body)
	}
	for _, field := range []string{"password", "session_version", "org_id"} {
		if strings.Contains(detail.Body.String(), field) {
			t.Fatalf("unexpected user response field %q", field)
		}
	}

	newUser := map[string]string{"username": "new-user", "display_name": "新用户"}
	request(http.MethodPost, "/api/v1/users", newUser, operator, http.StatusForbidden)
	grantCreator := func(codes ...string) { f.grantCreator(t, codes...) }
	grantCreator(system.UserCreate)
	invalid := map[string]string{"username": " ", "display_name": "新用户"}
	request(http.MethodPost, "/api/v1/users", invalid, operator, http.StatusBadRequest)
	yesNo := request(http.MethodGet, "/api/v1/dicts/sys_yes_no", nil, operator, http.StatusOK)
	var yesNoOptions struct{ Data []system.DictionaryOption }
	if err := json.Unmarshal(yesNo.Body.Bytes(), &yesNoOptions); err != nil || !slices.Equal(yesNoOptions.Data, []system.DictionaryOption{{Value: "true", Label: "是"}, {Value: "false", Label: "否"}}) {
		t.Fatalf("unexpected yes/no options: %s", yesNo.Body)
	}
	created := request(http.MethodPost, "/api/v1/users", newUser, operator, http.StatusCreated)
	var createdAccount struct{ Data system.CreatedUser }
	if err := json.Unmarshal(created.Body.Bytes(), &createdAccount); err != nil ||
		createdAccount.Data.Activation.Code == "" || !createdAccount.Data.ActivationRequired ||
		created.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("creation did not return a private activation code")
	}
	var result struct{ Data system.User }
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil || result.Data.ID < 1 ||
		result.Data.Username != "new-user" || result.Data.Status != "ENABLED" || result.Data.Version != 1 ||
		strings.Contains(created.Body.String(), "password") {
		t.Fatalf("unexpected new user response: %s", created.Body)
	}
	request(http.MethodPost, "/api/v1/users", newUser, operator, http.StatusConflict)
	request(http.MethodGet, "/api/v1/users?username=new-user", nil, operator, http.StatusOK)
	activate := func(code, next string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return request(http.MethodPost, "/api/v1/auth/activate", map[string]string{
			"username": "new-user", "code": code, "new_password": next,
		}, "", status)
	}
	newLogin := map[string]string{"username": "new-user", "password": rand.Text()}
	request(http.MethodPost, "/api/v1/auth/login", newLogin, "", http.StatusUnauthorized)
	personal := rand.Text()
	firstCode := createdAccount.Data.Activation.Code
	activate(rand.Text(), personal, http.StatusUnauthorized)
	activate(firstCode, "short", http.StatusBadRequest)
	activate(firstCode, personal, http.StatusNoContent)
	activate(firstCode, personal, http.StatusUnauthorized)
	newLogin["password"] = personal
	newSession := request(http.MethodPost, "/api/v1/auth/login", newLogin, "", http.StatusOK)
	var newCredentials struct{ Data auth.LoginResult }
	if err := json.Unmarshal(newSession.Body.Bytes(), &newCredentials); err != nil || newCredentials.Data.Token == "" {
		t.Fatal("missing new user session")
	}
	var createdLogs int64
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND result = ? AND target_id = ?",
		system.UserCreate, "SUCCESS", result.Data.ID).Count(&createdLogs).Error; err != nil || createdLogs != 1 {
		t.Fatalf("wanted one successful user creation audit, got %d: %v", createdLogs, err)
	}
	if err := db.Exec(`UPDATE sys_role SET status = 'DISABLED' WHERE code = 'reader'`).Error; err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, "/api/v1/users", nil, operator, http.StatusForbidden)
	if err := db.Exec("DELETE FROM sys_role_permission WHERE permission_code = 'system:user:create'").Error; err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, "/api/v1/users", newUser, operator, http.StatusForbidden)
	newUserPath := fmt.Sprintf("/api/v1/users/%d", result.Data.ID)
	rename := map[string]any{"version": 2, "display_name": "已更新"}
	request(http.MethodPatch, newUserPath, rename, operator, http.StatusForbidden)
	for _, path := range []string{detailPath, newUserPath} {
		rejected := request(http.MethodPatch, path, map[string]any{"version": 1, "username": "renamed", "display_name": "新名称"}, token, http.StatusBadRequest)
		if !strings.Contains(rejected.Body.String(), "USERNAME_IMMUTABLE") {
			t.Fatalf("expected immutable username: %s", rejected.Body)
		}
	}
	request(http.MethodPatch, newUserPath, map[string]any{"version": 1, "display_name": nil}, token, http.StatusBadRequest)
	request(http.MethodPatch, newUserPath, map[string]any{"version": 1}, token, http.StatusBadRequest)
	grantCreator(system.UserUpdate)
	request(http.MethodPatch, detailPath, rename, operator, http.StatusForbidden)
	disable := map[string]any{"version": 1, "status": "DISABLED"}
	conflict := request(http.MethodPatch, detailPath, disable, token, http.StatusConflict)
	if !strings.Contains(conflict.Body.String(), "LAST_ADMIN_REQUIRED") {
		t.Fatalf("expected last administrator protection: %s", conflict.Body)
	}
	updated := request(http.MethodPatch, newUserPath, rename, operator, http.StatusOK)
	if err := json.Unmarshal(updated.Body.Bytes(), &result); err != nil || result.Data.DisplayName != "已更新" || result.Data.Version != 3 {
		t.Fatalf("unexpected user patch response: %s", updated.Body)
	}
	request(http.MethodGet, "/api/v1/me", nil, newCredentials.Data.Token, http.StatusOK)
	conflict = request(http.MethodPatch, newUserPath, disable, operator, http.StatusConflict)
	if !strings.Contains(conflict.Body.String(), "VERSION_CONFLICT") {
		t.Fatalf("expected stale version rejection: %s", conflict.Body)
	}
	disable["version"] = 3
	request(http.MethodPatch, newUserPath, disable, operator, http.StatusOK)
	request(http.MethodGet, "/api/v1/me", nil, newCredentials.Data.Token, http.StatusUnauthorized)
	request(http.MethodPatch, newUserPath, map[string]any{"version": 4, "status": "ENABLED"}, operator, http.StatusOK)
	request(http.MethodGet, "/api/v1/me", nil, newCredentials.Data.Token, http.StatusUnauthorized)
	newSession = request(http.MethodPost, "/api/v1/auth/login", newLogin, "", http.StatusOK)
	if err := json.Unmarshal(newSession.Body.Bytes(), &newCredentials); err != nil {
		t.Fatal(err)
	}
	var updatedLogs int64
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND result = ? AND target_id = ?",
		system.UserUpdate, "SUCCESS", result.Data.ID).Count(&updatedLogs).Error; err != nil || updatedLogs != 3 {
		t.Fatalf("wanted three successful user update audits, got %d: %v", updatedLogs, err)
	}
	request(http.MethodDelete, newUserPath+"?version=4", nil, "", http.StatusUnauthorized)
	request(http.MethodDelete, newUserPath, nil, token, http.StatusBadRequest)
	request(http.MethodDelete, newUserPath+"?version=4", nil, operator, http.StatusForbidden)

	savePassword := func(path string, version int64, actor string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return request(http.MethodPost, path+"/reset-password", map[string]any{"version": version}, actor, status)
	}
	savePassword(newUserPath, 5, "", http.StatusUnauthorized)
	savePassword(newUserPath, 5, operator, http.StatusForbidden)
	grantCreator(system.UserResetPassword)
	savePassword(detailPath, adminDetail.Data.Version, operator, http.StatusForbidden)
	savePassword(detailPath, adminDetail.Data.Version, token, http.StatusBadRequest)
	resetConflict := savePassword(newUserPath, 3, operator, http.StatusConflict)
	if !strings.Contains(resetConflict.Body.String(), "VERSION_CONFLICT") {
		t.Fatalf("expected stale reset version rejection: %s", resetConflict.Body)
	}
	if err := db.Exec(`INSERT INTO sys_user_role (user_id, role_id) SELECT ?, id FROM sys_role WHERE code = 'reader'`, result.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	savePassword(newUserPath, 5, operator, http.StatusForbidden)
	request(http.MethodGet, "/api/v1/me", nil, newCredentials.Data.Token, http.StatusOK)
	if err := db.Exec(`DELETE FROM sys_user_role WHERE user_id = ?`, result.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	reset := savePassword(newUserPath, 5, operator, http.StatusOK)
	var issued struct{ Data system.UserActivation }
	if err := json.Unmarshal(reset.Body.Bytes(), &issued); err != nil || issued.Data.Code == "" || issued.Data.Code == firstCode {
		t.Fatal("reset did not return a distinct activation code")
	}
	request(http.MethodGet, "/api/v1/me", nil, newCredentials.Data.Token, http.StatusUnauthorized)
	request(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "new-user", "password": personal}, "", http.StatusUnauthorized)
	nextPersonal := rand.Text()
	activate(firstCode, nextPersonal, http.StatusUnauthorized)
	if err := db.Exec(`UPDATE sys_user SET activation_expires_at = now() - interval '1 second' WHERE id = ?`, result.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	activate(issued.Data.Code, nextPersonal, http.StatusUnauthorized)
	if err := db.Exec(`UPDATE sys_user SET activation_expires_at = now() + interval '1 hour' WHERE id = ?`, result.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	activate(issued.Data.Code, nextPersonal, http.StatusNoContent)
	newSession = request(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "new-user", "password": nextPersonal}, "", http.StatusOK)
	if err := json.Unmarshal(newSession.Body.Bytes(), &newCredentials); err != nil {
		t.Fatal(err)
	}
	request(http.MethodPost, "/api/v1/auth/login", newLogin, "", http.StatusUnauthorized)
	var passwordAudits int64
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND target_id = ? AND result = 'SUCCESS'",
		system.UserResetPassword, result.Data.ID).Count(&passwordAudits).Error; err != nil || passwordAudits != 1 {
		t.Fatalf("wanted one successful password reset audit, got %d: %v", passwordAudits, err)
	}

	grantCreator(system.UserDelete)
	for _, actor := range []string{token, operator} {
		rejected := request(http.MethodDelete, detailPath+"?version=1", nil, actor, http.StatusForbidden)
		if !strings.Contains(rejected.Body.String(), "ADMIN_DELETE_FORBIDDEN") {
			t.Fatalf("expected administrator deletion protection: %s", rejected.Body)
		}
	}
	if err := db.Exec(`INSERT INTO sys_user_role (user_id, role_id) SELECT ?, id FROM sys_role WHERE code = 'reader'`, result.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	// The disabled reader still holds permissions the operator cannot manage.
	request(http.MethodDelete, newUserPath+"?version=7", nil, operator, http.StatusForbidden)
	conflict = request(http.MethodDelete, newUserPath+"?version=3", nil, token, http.StatusConflict)
	if !strings.Contains(conflict.Body.String(), "VERSION_CONFLICT") {
		t.Fatalf("expected stale delete version rejection: %s", conflict.Body)
	}
	request(http.MethodDelete, newUserPath+"?version=7", nil, token, http.StatusNoContent)
	request(http.MethodGet, newUserPath, nil, token, http.StatusNotFound)
	request(http.MethodGet, "/api/v1/me", nil, newCredentials.Data.Token, http.StatusUnauthorized)
	var remainingRoles, deletedLogs int64
	if err := db.Table("sys_user_role").Where("user_id = ?", result.Data.ID).Count(&remainingRoles).Error; err != nil || remainingRoles != 0 {
		t.Fatalf("expected deleted user role links to be removed, got %d: %v", remainingRoles, err)
	}
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND result = ? AND target_id = ?",
		system.UserDelete, "SUCCESS", result.Data.ID).Count(&deletedLogs).Error; err != nil || deletedLogs != 1 {
		t.Fatalf("wanted one successful user deletion audit, got %d: %v", deletedLogs, err)
	}
	request(http.MethodGet, "/api/v1/roles", nil, "", http.StatusUnauthorized)
	request(http.MethodGet, "/api/v1/roles", nil, operator, http.StatusForbidden)
	request(http.MethodGet, "/api/v1/roles?page_size=101", nil, token, http.StatusBadRequest)
	newRole := map[string]string{"code": "AUDITOR", "name": "审计员", "status": "DISABLED"}
	request(http.MethodPost, "/api/v1/roles", newRole, operator, http.StatusForbidden)
	request(http.MethodPost, "/api/v1/roles", map[string]string{"code": " ", "name": "审计员"}, token, http.StatusBadRequest)
	grantCreator(system.RoleList, system.RoleCreate)
	createdRole := request(http.MethodPost, "/api/v1/roles", newRole, operator, http.StatusCreated)
	var roleResponse struct{ Data system.Role }
	if err := json.Unmarshal(createdRole.Body.Bytes(), &roleResponse); err != nil || roleResponse.Data.ID < 1 ||
		roleResponse.Data.Code != "AUDITOR" || roleResponse.Data.Status != "DISABLED" || roleResponse.Data.Version != 1 {
		t.Fatalf("unexpected created role: %s", createdRole.Body)
	}
	request(http.MethodPost, "/api/v1/roles", newRole, operator, http.StatusConflict)
	request(http.MethodPost, "/api/v1/roles", map[string]string{"code": "SUPER_ADMIN", "name": "重复超管"}, token, http.StatusConflict)
	rolePath := fmt.Sprintf("/api/v1/roles/%d", roleResponse.Data.ID)
	request(http.MethodGet, rolePath, nil, operator, http.StatusForbidden)
	request(http.MethodGet, rolePath, nil, token, http.StatusOK)
	roleList := request(http.MethodGet, "/api/v1/roles?keyword=auditor&status=DISABLED&page_size=1", nil, operator, http.StatusOK)
	var rolePage struct {
		Data  []system.Role
		Total int
	}
	if err := json.Unmarshal(roleList.Body.Bytes(), &rolePage); err != nil || rolePage.Total != 1 || len(rolePage.Data) != 1 || rolePage.Data[0].ID != roleResponse.Data.ID {
		t.Fatalf("unexpected filtered role page: %s", roleList.Body)
	}
	var roleGrants, roleAudits int64
	if err := db.Table("sys_role_permission").Where("role_id = ?", roleResponse.Data.ID).Count(&roleGrants).Error; err != nil || roleGrants != 0 {
		t.Fatalf("expected no inherited menu grants, got %d: %v", roleGrants, err)
	}
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND target_type = ? AND target_id = ? AND result = ?",
		system.RoleCreate, "ROLE", roleResponse.Data.ID, "SUCCESS").Count(&roleAudits).Error; err != nil || roleAudits != 1 {
		t.Fatalf("wanted one successful role creation audit, got %d: %v", roleAudits, err)
	}
	renameRole := map[string]any{"version": 1, "name": "审计角色"}
	request(http.MethodPatch, rolePath, renameRole, operator, http.StatusForbidden)
	request(http.MethodDelete, rolePath+"?version=1", nil, operator, http.StatusForbidden)
	request(http.MethodPatch, rolePath, map[string]any{"version": 1, "name": nil}, token, http.StatusBadRequest)
	request(http.MethodPatch, rolePath, map[string]any{"version": 1, "code": "NEW_CODE"}, token, http.StatusBadRequest)
	grantCreator(system.RoleUpdate, system.RoleDelete)
	var superRoleID int64
	if err := db.Raw(`SELECT id FROM sys_role WHERE code = 'SUPER_ADMIN'`).Row().Scan(&superRoleID); err != nil {
		t.Fatal(err)
	}
	superRolePath := fmt.Sprintf("/api/v1/roles/%d", superRoleID)
	request(http.MethodPatch, superRolePath, renameRole, token, http.StatusForbidden)
	request(http.MethodDelete, superRolePath+"?version=1", nil, token, http.StatusForbidden)
	renamedRole := request(http.MethodPatch, rolePath, renameRole, operator, http.StatusOK)
	if err := json.Unmarshal(renamedRole.Body.Bytes(), &roleResponse); err != nil || roleResponse.Data.Version != 2 ||
		roleResponse.Data.Name != "审计角色" || roleResponse.Data.Status != "DISABLED" {
		t.Fatalf("unexpected updated role: %s", renamedRole.Body)
	}
	request(http.MethodPatch, rolePath, renameRole, operator, http.StatusConflict)
	request(http.MethodDelete, rolePath+"?version=1", nil, operator, http.StatusConflict)
	if err := db.Exec("INSERT INTO sys_role_permission(role_id,permission_code) VALUES (?,?)", roleResponse.Data.ID, system.RoleRead).Error; err != nil {
		t.Fatal(err)
	}
	enableRole := map[string]any{"version": 2, "status": "ENABLED"}
	request(http.MethodPatch, rolePath, enableRole, operator, http.StatusForbidden)
	request(http.MethodPatch, rolePath, enableRole, token, http.StatusOK)
	if err := db.Exec(`INSERT INTO sys_user_role (user_id, role_id) SELECT id, ? FROM sys_user WHERE username = 'operator'`, roleResponse.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, rolePath, nil, operator, http.StatusOK)
	request(http.MethodPatch, rolePath, map[string]any{"version": 3, "status": "DISABLED"}, operator, http.StatusOK)
	request(http.MethodGet, rolePath, nil, operator, http.StatusForbidden)
	request(http.MethodPatch, rolePath, map[string]any{"version": 4, "status": "ENABLED"}, token, http.StatusOK)
	request(http.MethodDelete, rolePath+"?version=4", nil, operator, http.StatusConflict)
	request(http.MethodGet, rolePath, nil, operator, http.StatusOK)
	request(http.MethodDelete, rolePath+"?version=5", nil, operator, http.StatusNoContent)
	request(http.MethodGet, rolePath, nil, token, http.StatusNotFound)
	request(http.MethodGet, "/api/v1/me", nil, operator, http.StatusOK)
	request(http.MethodGet, superRolePath, nil, operator, http.StatusForbidden)
	if err := db.Table("sys_role_permission").Where("role_id = ?", roleResponse.Data.ID).Count(&roleGrants).Error; err != nil || roleGrants != 0 {
		t.Fatalf("wanted removed role grants, got %d: %v", roleGrants, err)
	}
	if err := db.Table("sys_user_role").Where("role_id = ?", roleResponse.Data.ID).Count(&roleGrants).Error; err != nil || roleGrants != 0 {
		t.Fatalf("wanted removed user role links, got %d: %v", roleGrants, err)
	}
	if err := db.Table("sys_operation_log").Where("operation_code IN ? AND target_type = ? AND target_id = ? AND result = ?",
		[]string{system.RoleUpdate, system.RoleDelete}, "ROLE", roleResponse.Data.ID, "SUCCESS").Count(&roleAudits).Error; err != nil || roleAudits != 5 {
		t.Fatalf("wanted five successful role mutation audits, got %d: %v", roleAudits, err)
	}

	// Use existing sessions to verify that adding and revoking a role takes effect immediately.
	var operatorID int64
	if err := db.Raw(`SELECT id FROM sys_user WHERE username = 'operator'`).Row().Scan(&operatorID); err != nil {
		t.Fatal(err)
	}
	rolesPath := fmt.Sprintf("/api/v1/users/%d/roles", operatorID)
	request(http.MethodGet, rolesPath, nil, operator, http.StatusForbidden)
	grantCreator(system.UserGrant)
	response = request(http.MethodGet, rolesPath, nil, operator, http.StatusOK)
	var selection struct{ Data system.UserRoleSelection }
	const afterCascade = 2
	if err := json.Unmarshal(response.Body.Bytes(), &selection); err != nil || len(selection.Data.Roles) != 3 || selection.Data.Version != afterCascade {
		t.Fatalf("expected enabled and already assigned roles: %s", response.Body)
	}
	var creatorID, readerID string
	for _, role := range selection.Data.Roles {
		if role.Code == "REGISTERED_USER" && !role.Assigned {
			continue
		}
		if !role.Assigned || role.Code == "SUPER_ADMIN" {
			t.Fatalf("unexpected selectable role: %+v", role)
		}
		switch role.Code {
		case "creator":
			creatorID = strconv.FormatInt(role.ID, 10)
		case "reader":
			readerID = strconv.FormatInt(role.ID, 10)
		}
	}
	saveRoles := func(path string, version int, roles []string, actor string, expected int) *httptest.ResponseRecorder {
		t.Helper()
		return request(http.MethodPut, path, map[string]any{"version": version, "role_ids": roles}, actor, expected)
	}
	saveRoles(rolesPath, afterCascade, nil, token, http.StatusBadRequest)
	saveRoles(rolesPath, afterCascade, []string{creatorID, creatorID}, token, http.StatusBadRequest)
	saveRoles(rolesPath, afterCascade, []string{"9223372036854775807"}, token, http.StatusNotFound)
	saveRoles(rolesPath, afterCascade, []string{strconv.FormatInt(superRoleID, 10)}, operator, http.StatusForbidden)
	adminRolesPath := detailPath + "/roles"
	assertAdminRolesProtected := func(response *httptest.ResponseRecorder) {
		t.Helper()
		if !strings.Contains(response.Body.String(), "ADMIN_ROLES_PROTECTED") {
			t.Fatalf("expected fixed administrator roles: %s", response.Body)
		}
	}
	assertAdminRolesProtected(request(http.MethodGet, adminRolesPath, nil, token, http.StatusForbidden))
	assertAdminRolesProtected(saveRoles(adminRolesPath, 1, []string{}, token, http.StatusForbidden))
	assertAdminRolesProtected(saveRoles(adminRolesPath, 1, []string{strconv.FormatInt(superRoleID, 10), creatorID}, token, http.StatusForbidden))
	saveRoles(rolesPath, afterCascade-1, []string{creatorID}, token, http.StatusConflict)
	saveRoles(rolesPath, afterCascade, []string{creatorID}, token, http.StatusOK)
	saveRoles(rolesPath, afterCascade+1, []string{creatorID, readerID}, token, http.StatusConflict)
	saveRoles(rolesPath, afterCascade, []string{creatorID}, token, http.StatusConflict)
	if err := db.Exec(`UPDATE sys_role SET status = 'ENABLED' WHERE code = 'reader'`).Error; err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, "/api/v1/users", nil, operator, http.StatusForbidden)
	saveRoles(rolesPath, afterCascade+1, []string{creatorID, readerID}, operator, http.StatusForbidden)
	saveRoles(rolesPath, afterCascade+1, []string{creatorID, readerID}, token, http.StatusOK)
	request(http.MethodGet, "/api/v1/users", nil, operator, http.StatusOK)
	saveRoles(rolesPath, afterCascade+2, []string{readerID, creatorID}, token, http.StatusOK)
	saveRoles(rolesPath, afterCascade+2, []string{}, token, http.StatusOK)
	request(http.MethodGet, "/api/v1/users", nil, operator, http.StatusForbidden)
	request(http.MethodGet, "/api/v1/me", nil, operator, http.StatusOK)
	if access := readAccess(operator); access.CanAccessConsole || len(access.Permissions) != 0 {
		t.Fatalf("menu access after revoking all roles: %+v", access)
	}
	var grantAudits int64
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND target_id = ? AND result = 'SUCCESS'", system.UserGrant, operatorID).Count(&grantAudits).Error; err != nil || grantAudits != 3 {
		t.Fatalf("wanted three role assignment audits, got %d: %v", grantAudits, err)
	}

	grantsPath := "/api/v1/roles/" + readerID + "/permissions"
	savePermissions := func(path string, version int, ids []string, actor string, expected int) {
		t.Helper()
		request(http.MethodPut, path, map[string]any{"version": version, "permission_codes": ids}, actor, expected)
	}
	request(http.MethodGet, grantsPath, nil, operator, http.StatusForbidden)
	request(http.MethodGet, superRolePath+"/permissions", nil, token, http.StatusForbidden)
	savePermissions(superRolePath+"/permissions", 1, []string{}, token, http.StatusForbidden)
	listCode, readCode := system.UserList, system.RoleRead
	grantCreator(system.RoleGrant)
	saveRoles(rolesPath, afterCascade+3, []string{creatorID, readerID}, token, http.StatusOK)
	permissionResponse := request(http.MethodGet, grantsPath, nil, operator, http.StatusOK)
	var sel struct {
		Data system.RolePermissionSelection
	}
	if err := json.Unmarshal(permissionResponse.Body.Bytes(), &sel); err != nil || sel.Data.Version != 1 ||
		!slices.ContainsFunc(sel.Data.Permissions, func(p system.PermissionOption) bool { return p.Code == listCode && p.Grantable && p.Assigned }) ||
		!slices.ContainsFunc(sel.Data.Permissions, func(p system.PermissionOption) bool { return p.Code == readCode && !p.Grantable && !p.Assigned }) {
		t.Fatalf("invalid permission scope: %s", permissionResponse.Body)
	}
	request(http.MethodGet, superRolePath, nil, operator, http.StatusForbidden)
	savePermissions(grantsPath, 1, []string{"unregistered"}, token, http.StatusBadRequest)
	savePermissions(grantsPath, 1, []string{"open:application:manage"}, token, http.StatusBadRequest)
	savePermissions(grantsPath, 1, []string{listCode, listCode}, token, http.StatusBadRequest)
	savePermissions(grantsPath, 1, []string{listCode, readCode}, operator, http.StatusForbidden)
	savePermissions(grantsPath, 1, []string{listCode, readCode}, token, http.StatusOK)
	request(http.MethodGet, superRolePath, nil, operator, http.StatusOK)
	if access := readAccess(operator); !slices.Contains(access.Permissions, system.RoleRead) {
		t.Fatalf("new menu grant was missing: %+v", access)
	}
	savePermissions(grantsPath, 1, []string{}, token, http.StatusConflict)
	savePermissions(grantsPath, 2, []string{readCode, listCode}, token, http.StatusOK)
	savePermissions(grantsPath, 2, []string{}, token, http.StatusOK)
	request(http.MethodGet, superRolePath, nil, operator, http.StatusForbidden)
	if access := readAccess(operator); slices.Contains(access.Permissions, system.RoleRead) {
		t.Fatalf("revoked permission appeared in menu access: %+v", access)
	}
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND target_type = 'ROLE' AND result = 'SUCCESS'", system.RoleGrant).Count(&grantAudits).Error; err != nil || grantAudits != 2 {
		t.Fatalf("wanted two menu assignment audits, got %d: %v", grantAudits, err)
	}
	const auditAPI = "/api/v1/operation-logs"
	request(http.MethodGet, auditAPI, nil, "", http.StatusUnauthorized)
	request(http.MethodGet, auditAPI, nil, operator, http.StatusForbidden)
	grantCreator(system.OperationLogList)
	request(http.MethodGet, auditAPI+"?from=invalid", nil, operator, http.StatusBadRequest)
	request(http.MethodGet, auditAPI+"?request_id=legacy-audit", nil, operator, http.StatusOK)
	query := url.Values{
		"actor": {"OPERATO"}, "operation_code": {system.UserResetPassword}, "result": {"FAILURE"},
		"request_id": {resetConflict.Header().Get("X-Request-ID")}, "page_size": {"1"},
		"from": {time.Now().Add(-time.Hour).Format(time.RFC3339)},
		"to":   {time.Now().Add(time.Hour).Format(time.RFC3339)},
	}
	logResponse := request(http.MethodGet, auditAPI+"?"+query.Encode(), nil, operator, http.StatusOK)
	var auditPage struct {
		Data  []system.OperationLog
		Total int
	}
	if err := json.Unmarshal(logResponse.Body.Bytes(), &auditPage); err != nil || auditPage.Total != 1 || len(auditPage.Data) != 1 {
		t.Fatalf("expected one filtered audit event: %s", logResponse.Body)
	}
	failed := auditPage.Data[0]
	if failed.ActorUsername == nil || *failed.ActorUsername != "operator" || failed.TargetID == nil || *failed.TargetID != result.Data.ID ||
		failed.ErrorCode == nil || *failed.ErrorCode != "VERSION_CONFLICT" || failed.Result != "FAILURE" || strings.Contains(logResponse.Body.String(), personal) {
		t.Fatalf("unexpected failed audit event: %s", logResponse.Body)
	}
	logPath := fmt.Sprintf("%s/%d", auditAPI, failed.ID)
	request(http.MethodGet, logPath, nil, operator, http.StatusForbidden)
	grantCreator(system.OperationLogRead)
	request(http.MethodGet, logPath, nil, operator, http.StatusOK)
	request(http.MethodGet, auditAPI+"/9223372036854775807", nil, operator, http.StatusNotFound)
	// A successful write is audited once and its target remains traceable after deletion.
	success := request(http.MethodGet, auditAPI+"?operation_code=system:user:reset-password&result=SUCCESS", nil, token, http.StatusOK)
	if err := json.Unmarshal(success.Body.Bytes(), &auditPage); err != nil || auditPage.Total != 1 {
		t.Fatalf("unexpected successful audit event: %s", success.Body)
	}
	const loginAuditAPI = "/api/v1/login-logs"
	request(http.MethodGet, loginAuditAPI, nil, "", http.StatusUnauthorized)
	request(http.MethodGet, loginAuditAPI, nil, operator, http.StatusForbidden)
	grantCreator(system.LoginLogList)
	request(http.MethodGet, loginAuditAPI+"?ip_address=invalid", nil, operator, http.StatusBadRequest)
	readLoginLog := func(event *httptest.ResponseRecorder, actor, result, username string) system.LoginLog {
		t.Helper()
		query := url.Values{
			"request_id": {event.Header().Get("X-Request-ID")}, "username": {strings.ToUpper(username)},
			"result": {result}, "ip_address": {"192.0.2.1"}, "page_size": {"1"},
			"from": {time.Now().Add(-time.Hour).Format(time.RFC3339)},
			"to":   {time.Now().Add(time.Hour).Format(time.RFC3339)},
		}
		response := request(http.MethodGet, loginAuditAPI+"?"+query.Encode(), nil, actor, http.StatusOK)
		var list struct {
			Data  []system.LoginLog
			Total int
		}
		if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || list.Total != 1 || len(list.Data) != 1 ||
			list.Data[0].Username != username || list.Data[0].Result != result ||
			strings.Contains(response.Body.String(), personal) || strings.Contains(response.Body.String(), "token") {
			t.Fatalf("unexpected login audit response: %s", response.Body)
		}
		return list.Data[0]
	}
	successLogin := readLoginLog(newSession, operator, "SUCCESS", "new-user")
	if successLogin.UserID == nil || successLogin.Reason != nil || successLogin.IPAddress == nil {
		t.Fatalf("unexpected successful login audit: %+v", successLogin)
	}
	loginLogPath := fmt.Sprintf("%s/%d", loginAuditAPI, successLogin.ID)
	request(http.MethodGet, loginLogPath, nil, operator, http.StatusForbidden)
	grantCreator(system.LoginLogRead)
	request(http.MethodGet, loginLogPath, nil, operator, http.StatusOK)
	scopedRoleResponse := request(http.MethodPost, "/api/v1/roles",
		map[string]string{"code": "DICT_SCOPE", "name": "字典授权"}, token, http.StatusCreated)
	var scopedRole struct{ Data system.Role }
	if err := json.Unmarshal(scopedRoleResponse.Body.Bytes(), &scopedRole); err != nil || scopedRole.Data.ID < 1 {
		t.Fatalf("unexpected scoped role: %s", scopedRoleResponse.Body)
	}
	scopedRoleID := strconv.FormatInt(scopedRole.Data.ID, 10)
	scopedRolePath := "/api/v1/roles/" + scopedRoleID
	savePermissions(scopedRolePath+"/permissions", 1, []string{system.DictionaryList}, token, http.StatusOK)
	scopedUserResponse := request(http.MethodPost, "/api/v1/users",
		map[string]string{"username": "dict-user", "display_name": "字典用户"}, token, http.StatusCreated)
	var scopedUser struct{ Data system.User }
	if err := json.Unmarshal(scopedUserResponse.Body.Bytes(), &scopedUser); err != nil || scopedUser.Data.ID < 1 {
		t.Fatalf("unexpected scoped user: %s", scopedUserResponse.Body)
	}
	scopedUserPath := fmt.Sprintf("/api/v1/users/%d", scopedUser.Data.ID)
	saveRoles(scopedUserPath+"/roles", 1, []string{scopedRoleID}, token, http.StatusOK)
	savePassword(scopedUserPath, 2, operator, http.StatusForbidden)
	request(http.MethodPatch, scopedRolePath, map[string]any{"version": 2, "status": "DISABLED"}, token, http.StatusOK)
	savePassword(scopedUserPath, 2, operator, http.StatusForbidden)
	enableScopedRole := map[string]any{"version": 3, "status": "ENABLED"}
	request(http.MethodPatch, scopedRolePath, enableScopedRole, operator, http.StatusForbidden)

	savePermissions(grantsPath, 3, []string{system.DictionaryList}, operator, http.StatusForbidden)
	savePermissions(grantsPath, 3, []string{system.DictionaryList}, token, http.StatusOK)
	request(http.MethodPatch, scopedRolePath, enableScopedRole, operator, http.StatusOK)
	savePassword(scopedUserPath, 2, operator, http.StatusOK)
	oversized := request(http.MethodPut, scopedRolePath+"/permissions",
		map[string]any{"version": 5, "permission_codes": []string{strings.Repeat("1", maxAssignmentBody)}}, token, http.StatusRequestEntityTooLarge)
	if !strings.Contains(oversized.Body.String(), "REQUEST_TOO_LARGE") {
		t.Fatalf("unexpected oversized response: %s", oversized.Body)
	}
	tooMany := make([]string, maxAssignmentIDs+1)
	for n := range tooMany {
		tooMany[n] = strconv.Itoa(n + 1)
	}
	countExceeded := saveRoles(scopedUserPath+"/roles", 3, tooMany, token, http.StatusBadRequest)
	if !strings.Contains(countExceeded.Body.String(), "TOO_MANY_ASSIGNMENTS") {
		t.Fatalf("unexpected assignment limit response: %s", countExceeded.Body)
	}

	request(http.MethodPatch, "/api/v1/me", map[string]string{"bio": "no address"}, operator, http.StatusBadRequest)
	f.seedProfileEmails(t)
	request(http.MethodPatch, "/api/v1/me", map[string]string{"display_name": " 管理员 "}, operator, http.StatusBadRequest)
	profileInput := map[string]string{"display_name": "  值班操作员  "}
	request(http.MethodPatch, "/api/v1/me", profileInput, "", http.StatusUnauthorized)
	request(http.MethodPatch, "/api/v1/me", map[string]string{"display_name": "  "}, operator, http.StatusBadRequest)
	request(http.MethodPatch, "/api/v1/me", map[string]string{"display_name": "测试", "username": "renamed"}, operator, http.StatusBadRequest)
	request(http.MethodPatch, "/api/v1/me", map[string]any{"display_name": "测试", "profile_links": []string{"javascript:alert(1)"}}, operator, http.StatusBadRequest)
	for _, icons := range [][]string{{}, {"<svg>"}, {"/files/missing.png"}} {
		request(http.MethodPatch, "/api/v1/me", map[string]any{"profile_links": []string{"https://example.com/notes"}, "profile_link_icons": icons}, operator, http.StatusBadRequest)
	}

	linkURLs, linkIcons := make([]string, 10), make([]string, 10)
	for i := range linkURLs {
		linkURLs[i] = fmt.Sprintf("https://example.com/%d", i)
	}
	linkIcons[9] = "brand-github"
	request(http.MethodPatch, "/api/v1/me", map[string]any{"profile_links": linkURLs, "profile_link_icons": linkIcons}, operator, http.StatusOK)
	request(http.MethodPatch, "/api/v1/me", map[string]any{"profile_links": append(linkURLs, "https://example.com/11")}, operator, http.StatusBadRequest)
	var linksAfterLimit struct{ Data auth.Account }
	if err := json.Unmarshal(request(http.MethodGet, "/api/v1/me", nil, operator, http.StatusOK).Body.Bytes(), &linksAfterLimit); err != nil || !slices.Equal(linksAfterLimit.Data.ProfileLinks, linkURLs) || !slices.Equal(linksAfterLimit.Data.ProfileLinkIcons, linkIcons) {
		t.Fatalf("expected ten ordered profile links and matching icons after rejected update: %v", err)
	}
	profileUpdate := request(http.MethodPatch, "/api/v1/me", map[string]any{
		"display_name":  profileInput["display_name"],
		"bio":           "  值班及交接  ",
		"profile_links": []string{"https://example.com/notes"}, "profile_link_icons": []string{"brand-github"},
	}, operator, http.StatusOK)
	profileGet := request(http.MethodGet, "/api/v1/me", nil, operator, http.StatusOK)
	for _, result := range []*httptest.ResponseRecorder{profileUpdate, profileGet} {
		var profile struct{ Data auth.Account }
		if err := json.Unmarshal(result.Body.Bytes(), &profile); err != nil ||
			profile.Data.Version < 1 || profile.Data.Username != "operator" || profile.Data.DisplayName != "值班操作员" ||
			!slices.Equal(profile.Data.ProfileLinkIcons, []string{"brand-github"}) || profile.Data.Bio != "值班及交接" || !slices.Equal(profile.Data.ProfileLinks, []string{"https://example.com/notes"}) {
			t.Fatalf("unexpected self-service profile: %s", result.Body)
		}
	}
	var profileAudits int64
	if err := db.Table("sys_operation_log").Where("request_id = ? AND operation_code = ? AND actor_id = target_id AND result = 'SUCCESS'",
		profileUpdate.Header().Get("X-Request-ID"), system.ProfileUpdate).Count(&profileAudits).Error; err != nil || profileAudits != 1 {
		t.Fatalf("expected one self-service profile audit, got %d: %v", profileAudits, err)
	}
	if unchanged := request(http.MethodPatch, "/api/v1/me", profileInput, operator, http.StatusOK); !bytes.Equal(unchanged.Body.Bytes(), profileGet.Body.Bytes()) {
		t.Fatalf("name-only updates must preserve existing profile fields: %s", unchanged.Body)
	}
	for _, invalid := range []map[string]string{
		{"email": "Test <person@example.com>"},
		{"birthday": "2001-02-29"},
		{"birthday": "9999-01-01"},
		{"phone_number": "123-abcd"},
	} {
		request(http.MethodPatch, "/api/v1/me", invalid, operator, http.StatusBadRequest)
	}
	for code, want := range map[string]system.DictionaryOption{
		system.ProfileEmailDomainDictionary: {Value: "qq.com", Label: "@qq.com"},
		system.ProfileLocationDictionary:    {Value: "32/3205/320583", Label: "昆山市"},
	} {
		response := request(http.MethodGet, "/api/v1/dicts/"+code, nil, operator, http.StatusOK)
		var options struct{ Data []system.DictionaryOption }
		if err := json.Unmarshal(response.Body.Bytes(), &options); err != nil || !slices.Contains(options.Data, want) {
			t.Fatalf("expected initialized choices for %s: %s", code, response.Body)
		}
		var cached []system.DictionaryOption
		data, err := client.Get(t.Context(), prefix+":cache:dict:"+code).Bytes()
		if err != nil || json.Unmarshal(data, &cached) != nil || !slices.Contains(cached, want) {
			t.Fatalf("expected shared Redis options for %s: %v", code, err)
		}
	}
	invalidEmail := request(http.MethodPatch, "/api/v1/me", map[string]string{"email": "operator@example.com", "current_password": f.operatorPassword}, operator, http.StatusBadRequest)
	var rejectedProfileAudits int64
	if err := db.Table("sys_operation_log").Where(`request_id = ? AND operation_code = ? AND actor_id = ?
		AND target_type = 'USER' AND target_id = ? AND result = 'FAILURE' AND error_code = 'PROFILE_EMAIL_DOMAIN_INVALID'`,
		invalidEmail.Header().Get("X-Request-ID"), system.ProfileUpdate, operatorID, operatorID).
		Count(&rejectedProfileAudits).Error; err != nil || rejectedProfileAudits != 1 {
		t.Fatalf("expected one failed profile audit targeting the operator, got %d: %v", rejectedProfileAudits, err)
	}
	for _, incomplete := range []string{"unknown-location", "31", "32/3205", "32/3205/110101"} {
		request(http.MethodPatch, "/api/v1/me", map[string]string{"location": incomplete}, operator, http.StatusBadRequest)
	}
	if err := db.Exec(`UPDATE sys_user SET location = '31' WHERE id = ?`, operatorID).Error; err != nil {
		t.Fatal(err)
	}
	legacy := request(http.MethodPatch, "/api/v1/me", profileInput, operator, http.StatusOK)
	if !strings.Contains(legacy.Body.String(), `"location":"31"`) {
		t.Fatal("changing unrelated fields must retain the previous province-level selection")
	}
	const legacyLocation = "jiangsu/3205/320583"
	if err := db.Exec(`INSERT INTO sys_dict_item (type_id, value, label)
		SELECT d.id, path.value, path.value FROM sys_dict_type d
		CROSS JOIN (VALUES ('jiangsu'), ('jiangsu/3205'), (?)) AS path(value)
		WHERE d.code = ?`, legacyLocation, system.ProfileLocationDictionary).Error; err != nil {
		t.Fatal(err)
	}
	rejection := request(http.MethodPatch, "/api/v1/me", map[string]string{"location": legacyLocation}, operator, http.StatusBadRequest)
	if !strings.Contains(rejection.Body.String(), "PROFILE_LOCATION_INVALID") {
		t.Fatalf("expected an enabled location with a nonnumeric province to be rejected: %s", rejection.Body)
	}
	if err := db.Exec(`UPDATE sys_user SET location = ? WHERE id = ?`, legacyLocation, operatorID).Error; err != nil {
		t.Fatal(err)
	}
	for _, kept := range []*httptest.ResponseRecorder{
		request(http.MethodGet, "/api/v1/me", nil, operator, http.StatusOK),
		request(http.MethodPatch, "/api/v1/me", map[string]string{"location": legacyLocation}, operator, http.StatusOK),
	} {
		if !strings.Contains(kept.Body.String(), `"location":"`+legacyLocation+`"`) {
			t.Fatalf("expected an existing location to remain readable and unchanged: %s", kept.Body)
		}
	}
	request("POST", "/api/v1/me/email-code", map[string]string{"email": "operator@qq.com"}, operator, 200)
	firstUpdate := request(http.MethodPatch, "/api/v1/me", map[string]string{"email": "  operator@QQ.COM  ", "email_code": f.mailbox.code(), "current_password": f.operatorPassword, "location": "32/3205/320583"}, operator, http.StatusOK)
	secondUpdate := request(http.MethodPatch, "/api/v1/me", map[string]string{
		"birthday": "2000-02-29", "phone_number": "+86 138-0000-0000",
	}, operator, http.StatusOK)
	var first, second struct{ Data auth.Account }
	if err := json.Unmarshal(firstUpdate.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(secondUpdate.Body.Bytes(), &second); err != nil ||
		second.Data.Version != first.Data.Version+1 || second.Data.Email != first.Data.Email ||
		second.Data.Location != first.Data.Location || second.Data.PhoneNumber != "+86 138-0000-0000" {
		t.Fatalf("newer profile response must include both saves: %s: %v", secondUpdate.Body, err)
	}
	var contact struct{ Data auth.Account }
	contactGet := request(http.MethodGet, "/api/v1/me", nil, operator, http.StatusOK)
	if err := json.Unmarshal(contactGet.Body.Bytes(), &contact); err != nil || contact.Data.Email != "operator@qq.com" ||
		contact.Data.Location != "32/3205/320583" || contact.Data.Birthday != "2000-02-29" ||
		contact.Data.PhoneNumber != "+86 138-0000-0000" || contact.Data.DisplayName != "值班操作员" ||
		contact.Data.Version != second.Data.Version {
		t.Fatalf("contact updates must persist without changing unrelated fields: %s", contactGet.Body)
	}
	otherProfile := request(http.MethodGet, "/api/v1/me", nil, token, http.StatusOK)
	adminView := request(http.MethodGet, "/api/v1/users/"+strconv.FormatInt(operatorID, 10), nil, token, http.StatusOK)
	for _, response := range []*httptest.ResponseRecorder{otherProfile, adminView} {
		if strings.Contains(response.Body.String(), "operator@qq.com") || strings.Contains(response.Body.String(), "2000-02-29") ||
			strings.Contains(response.Body.String(), "+86 138-0000-0000") || strings.Contains(response.Body.String(), "32/3205/320583") {
			t.Fatal("account contact details leaked outside the owner's profile")
		}
	}
	if err := db.Exec(`UPDATE sys_dict_item i SET status = 'DISABLED'
		FROM sys_dict_type d WHERE d.id = i.type_id AND ((d.code = ? AND i.value = 'qq.com') OR
		(d.code = ? AND i.value = '11'))`, system.ProfileEmailDomainDictionary, system.ProfileLocationDictionary).Error; err != nil {
		t.Fatal(err)
	}
	request(http.MethodPatch, "/api/v1/me", map[string]string{"email": "new@qq.com", "current_password": f.operatorPassword}, operator, http.StatusBadRequest)
	request(http.MethodPatch, "/api/v1/me", map[string]string{"location": "11/1101/110101"}, operator, http.StatusBadRequest)
	preserved := request(http.MethodPatch, "/api/v1/me", profileInput, operator, http.StatusOK)
	if !bytes.Equal(preserved.Body.Bytes(), contactGet.Body.Bytes()) {
		t.Fatal("saving unrelated fields must preserve an existing address with a disabled domain")
	}
	cleared := request(http.MethodPatch, "/api/v1/me", map[string]string{
		"email": "", "current_password": f.operatorPassword}, operator, http.StatusBadRequest)
	if !strings.Contains(cleared.Body.String(), "PROFILE_REQUIRED") {
		t.Fatal(cleared.Body)
	}
	cleared = request(http.MethodPatch, "/api/v1/me", map[string]string{"birthday": "", "phone_number": "", "location": ""}, operator, http.StatusOK)
	var clearedProfile struct{ Data auth.Account }
	if err := json.Unmarshal(cleared.Body.Bytes(), &clearedProfile); err != nil ||
		clearedProfile.Data.Version != contact.Data.Version+1 || clearedProfile.Data.ID != contact.Data.ID ||
		clearedProfile.Data.Username != contact.Data.Username || clearedProfile.Data.DisplayName != contact.Data.DisplayName ||
		clearedProfile.Data.Bio != contact.Data.Bio || !slices.Equal(clearedProfile.Data.ProfileLinks, contact.Data.ProfileLinks) ||
		clearedProfile.Data.Email != contact.Data.Email || clearedProfile.Data.Birthday != "" || clearedProfile.Data.PhoneNumber != "" || clearedProfile.Data.Location != "" {
		t.Fatalf("clearing optional contact information must preserve unrelated fields: %s", cleared.Body)
	}

	available := request(http.MethodGet, rolesPath, nil, token, http.StatusOK)
	if strings.Contains(available.Body.String(), "SUPER_ADMIN") {
		t.Fatal("reserved role appeared in the setup administrator's assignment list")
	}
	var assignment struct{ Data system.UserRoleSelection }
	if err := json.Unmarshal(available.Body.Bytes(), &assignment); err != nil {
		t.Fatal(err)
	}
	rejected := saveRoles(rolesPath, int(assignment.Data.Version), []string{strconv.FormatInt(superRoleID, 10), creatorID}, token, http.StatusForbidden)
	if !strings.Contains(rejected.Body.String(), "ADMIN_ROLE_RESERVED") {
		t.Fatalf("expected reserved role error: %s", rejected.Body)
	}
	if !readAccess(token).IsSuperAdmin || readAccess(operator).IsSuperAdmin {
		t.Fatal("the setup account must remain the only super administrator")
	}
	if err := db.Exec(`INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?)`, operatorID, superRoleID).Error; err == nil {
		t.Fatal("the database accepted a second super administrator")
	}
	wrong := map[string]string{"username": username, "password": oldPassword}
	wrongResponse := request(http.MethodPost, "/api/v1/auth/login", wrong, "", http.StatusUnauthorized)
	throttled := request(http.MethodPost, "/api/v1/auth/login", wrong, "", http.StatusTooManyRequests)
	unknown := request(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "absent-account", "password": oldPassword}, "", http.StatusUnauthorized)
	request(http.MethodPost, "/api/v1/users", map[string]string{"username": "disabled-account", "display_name": "停用账号", "status": "DISABLED"}, token, http.StatusCreated)
	disabled := request(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "disabled-account", "password": personal}, "", http.StatusUnauthorized)
	for _, item := range []struct {
		response                 *httptest.ResponseRecorder
		username, result, reason string
		hasUser                  bool
	}{
		{wrongResponse, username, "FAILURE", "WRONG_PASSWORD", true},
		{throttled, username, "RATE_LIMITED", "RATE_LIMITED", false},
		{unknown, "absent-account", "FAILURE", "UNKNOWN_ACCOUNT", false},
		{disabled, "disabled-account", "FAILURE", "ACCOUNT_DISABLED", true},
	} {
		event := readLoginLog(item.response, token, item.result, item.username)
		if event.Reason == nil || *event.Reason != item.reason || (event.UserID != nil) != item.hasUser {
			t.Fatalf("unexpected reason or identity for %s login: %+v", item.reason, event)
		}
	}
	if wrongResponse.Body.String() == "" || !strings.Contains(wrongResponse.Body.String(), "INVALID_CREDENTIALS") ||
		!strings.Contains(unknown.Body.String(), "INVALID_CREDENTIALS") || !strings.Contains(disabled.Body.String(), "INVALID_CREDENTIALS") {
		t.Fatal("public login errors exposed different credential failure categories")
	}
}
