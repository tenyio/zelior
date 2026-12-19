package httpapi

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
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

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"zelior/internal/auth"
	"zelior/internal/requestlog"
	"zelior/internal/system"
)

func TestAuthenticationFlow(t *testing.T) {
	f := newIntegrationFixture(t)
	db, client, prefix, router, service := f.db, f.client, f.prefix, f.router, f.service
	parameterStore := f.parameters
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
	const accountMenus = "/api/v1/me/menus"
	request(http.MethodGet, accountMenus, nil, "", http.StatusUnauthorized)
	readMenus := func(token string) auth.MenuAccess { return f.readMenus(t, token) }
	managementCatalog := func(menu auth.Menu) bool {
		return menu.Kind == "CATALOG" && menu.ParentID == nil && menu.Title == "系统管理"
	}
	access := readMenus(token)
	catalogIndex := slices.IndexFunc(access.Menus, managementCatalog)
	if !access.IsSuperAdmin || catalogIndex < 0 || !slices.Contains(access.Permissions, system.RoleGrant) {
		t.Fatalf("super administrator menu access: %+v", access)
	}
	for _, group := range []struct {
		title  string
		routes []string
	}{
		{"系统管理", []string{"/users", "/roles", "/menus"}},
		{"系统配置", []string{"/parameters", "/dict-types"}},
		{"运维审计", []string{"/operation-logs", "/login-logs", "/monitor"}},
	} {
		index := slices.IndexFunc(access.Menus, func(menu auth.Menu) bool {
			return menu.Kind == "CATALOG" && menu.ParentID == nil && menu.Title == group.title
		})
		if index < 0 {
			t.Fatalf("missing catalog %s", group.title)
		}
		for _, route := range group.routes {
			if !slices.ContainsFunc(access.Menus, func(menu auth.Menu) bool {
				return menu.Kind == "PAGE" && menu.ParentID != nil && *menu.ParentID == access.Menus[index].ID &&
					menu.RoutePath != nil && *menu.RoutePath == route
			}) {
				t.Fatalf("expected %s under %s", route, group.title)
			}
		}
	}
	catalogID := access.Menus[catalogIndex].ID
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
	request(http.MethodPost, "/api/v1/me/password", map[string]string{"current_password": oldPassword, "new_password": newPassword}, token, http.StatusNoContent)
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
	if access := readMenus(operator); access.IsSuperAdmin || len(access.Menus) != 2 ||
		!slices.ContainsFunc(access.Menus, managementCatalog) ||
		!slices.ContainsFunc(access.Menus, func(menu auth.Menu) bool {
			return menu.Kind == "PAGE" && menu.ParentID != nil && *menu.ParentID == catalogID &&
				menu.PermissionCode != nil && *menu.PermissionCode == system.UserList
		}) || !slices.Equal(access.Permissions, []string{system.UserList}) {
		t.Fatalf("list grant should expose the seeded page and its catalog: %+v", access)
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
	if unset := request(http.MethodPost, "/api/v1/users", newUser, operator, http.StatusConflict); !strings.Contains(unset.Body.String(), "INITIAL_PASSWORD_UNSET") {
		t.Fatalf("expected missing initial password error: %s", unset.Body)
	}
	var initialParameter system.Parameter
	if err := db.Table("sys_parameter").Where("key = ?", system.InitialPasswordKey).Take(&initialParameter).Error; err != nil || !initialParameter.Required {
		t.Fatalf("expected required initial password parameter: %v", err)
	}
	initialParameterPath := fmt.Sprintf("/api/v1/parameters/%d", initialParameter.ID)
	setInitialPassword := func(version int, password string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return request(http.MethodPatch, initialParameterPath, map[string]any{"version": version, "value": password}, token, status)
	}
	assertInitialPasswordRedacted := func(response *httptest.ResponseRecorder) {
		t.Helper()
		var result struct{ Data system.Parameter }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || !result.Data.Sensitive || !result.Data.Configured || result.Data.Value != "" {
			t.Fatal("initial password response must include only configuration state")
		}
	}
	setInitialPassword(1, "short", http.StatusBadRequest)
	firstInitial := rand.Text()[:12]
	assertInitialPasswordRedacted(setInitialPassword(1, firstInitial, http.StatusOK))
	assertInitialPasswordRedacted(request(http.MethodGet, initialParameterPath, nil, token, http.StatusOK))
	if err := parameterStore.Warm(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := client.Get(t.Context(), prefix+":cache:parameter:"+system.InitialPasswordKey).Err(); !errors.Is(err, redis.Nil) {
		t.Fatalf("initial password generated a cache entry: %v", err)
	}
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
	activate := func(code, initial, next string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return request(http.MethodPost, "/api/v1/auth/activate", map[string]string{
			"username": "new-user", "code": code, "initial_password": initial, "new_password": next,
		}, "", status)
	}
	newLogin := map[string]string{"username": "new-user", "password": firstInitial}
	request(http.MethodPost, "/api/v1/auth/login", newLogin, "", http.StatusUnauthorized)
	personal := rand.Text()
	firstCode := createdAccount.Data.Activation.Code
	activate(rand.Text(), firstInitial, personal, http.StatusUnauthorized)
	activate(firstCode, personal, personal, http.StatusUnauthorized)
	activate(firstCode, firstInitial, firstInitial, http.StatusBadRequest)
	activate(firstCode, firstInitial, personal, http.StatusNoContent)
	activate(firstCode, firstInitial, personal, http.StatusUnauthorized)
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
	if err := db.Exec(`UPDATE sys_menu SET status = 'DISABLED' WHERE permission_code = 'system:user:create'`).Error; err != nil {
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

	resetPassword := rand.Text()[:12]
	assertInitialPasswordRedacted(setInitialPassword(2, resetPassword, http.StatusOK))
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
	request(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "new-user", "password": resetPassword}, "", http.StatusUnauthorized)
	nextPersonal := rand.Text()
	activate(firstCode, resetPassword, nextPersonal, http.StatusUnauthorized)
	if err := db.Exec(`UPDATE sys_user SET activation_expires_at = now() - interval '1 second' WHERE id = ?`, result.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	activate(issued.Data.Code, resetPassword, nextPersonal, http.StatusUnauthorized)
	if err := db.Exec(`UPDATE sys_user SET activation_expires_at = now() + interval '1 hour' WHERE id = ?`, result.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	activate(issued.Data.Code, resetPassword, nextPersonal, http.StatusNoContent)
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
	conflict = request(http.MethodDelete, newUserPath+"?version=3", nil, operator, http.StatusConflict)
	if !strings.Contains(conflict.Body.String(), "VERSION_CONFLICT") {
		t.Fatalf("expected stale delete version rejection: %s", conflict.Body)
	}
	request(http.MethodDelete, newUserPath+"?version=7", nil, operator, http.StatusNoContent)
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
	if err := db.Table("sys_role_menu").Where("role_id = ?", roleResponse.Data.ID).Count(&roleGrants).Error; err != nil || roleGrants != 0 {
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
	if err := db.Exec(`INSERT INTO sys_role_menu (role_id, menu_id)
		SELECT ?, id FROM sys_menu WHERE permission_code = ?`, roleResponse.Data.ID, system.RoleRead).Error; err != nil {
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
	if err := db.Table("sys_role_menu").Where("role_id = ?", roleResponse.Data.ID).Count(&roleGrants).Error; err != nil || roleGrants != 0 {
		t.Fatalf("wanted removed role grants, got %d: %v", roleGrants, err)
	}
	if err := db.Table("sys_user_role").Where("role_id = ?", roleResponse.Data.ID).Count(&roleGrants).Error; err != nil || roleGrants != 0 {
		t.Fatalf("wanted removed user role links, got %d: %v", roleGrants, err)
	}
	if err := db.Table("sys_menu").Where("permission_code = ?", system.RoleRead).Count(&roleGrants).Error; err != nil || roleGrants != 1 {
		t.Fatalf("wanted the granted menu to remain, got %d: %v", roleGrants, err)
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
	if access := readMenus(operator); len(access.Menus) != 0 || len(access.Permissions) != 0 {
		t.Fatalf("menu access after revoking all roles: %+v", access)
	}
	var grantAudits int64
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND target_id = ? AND result = 'SUCCESS'", system.UserGrant, operatorID).Count(&grantAudits).Error; err != nil || grantAudits != 3 {
		t.Fatalf("wanted three role assignment audits, got %d: %v", grantAudits, err)
	}

	menusPath := "/api/v1/roles/" + readerID + "/menus"
	saveMenus := func(path string, version int, ids []string, actor string, expected int) {
		t.Helper()
		request(http.MethodPut, path, map[string]any{"version": version, "menu_ids": ids}, actor, expected)
	}
	request(http.MethodGet, menusPath, nil, operator, http.StatusForbidden)
	request(http.MethodGet, superRolePath+"/menus", nil, token, http.StatusForbidden)
	saveMenus(superRolePath+"/menus", 1, []string{}, token, http.StatusForbidden)
	menuSelection := request(http.MethodGet, menusPath, nil, token, http.StatusOK)
	var menuResult struct{ Data system.RoleMenuSelection }
	if err := json.Unmarshal(menuSelection.Body.Bytes(), &menuResult); err != nil || menuResult.Data.Version != 1 {
		t.Fatalf("unexpected role menu selection: %s", menuSelection.Body)
	}
	var listMenu, readMenu string
	for _, menu := range menuResult.Data.Menus {
		if menu.PermissionCode == nil {
			continue
		}
		switch *menu.PermissionCode {
		case system.UserList:
			if !menu.Assigned || !menu.Enabled {
				t.Fatalf("existing menu assignment was not preserved: %+v", menu)
			}
			listMenu = strconv.FormatInt(menu.ID, 10)
		case system.RoleRead:
			if menu.Assigned || !menu.Grantable || menu.ParentID == nil {
				t.Fatalf("expected a grantable operation under the role page: %+v", menu)
			}
			readMenu = strconv.FormatInt(menu.ID, 10)
		}
	}
	var disabledMenu string
	if err := db.Raw(`SELECT id::text FROM sys_menu WHERE permission_code = ?`, system.UserCreate).Row().Scan(&disabledMenu); err != nil {
		t.Fatal(err)
	}
	grantCreator(system.RoleGrant)
	saveRoles(rolesPath, afterCascade+3, []string{creatorID, readerID}, token, http.StatusOK)
	menuSelection = request(http.MethodGet, menusPath, nil, operator, http.StatusOK)
	if err := json.Unmarshal(menuSelection.Body.Bytes(), &menuResult); err != nil ||
		!slices.ContainsFunc(menuResult.Data.Menus, func(menu system.RoleMenuOption) bool {
			return strconv.FormatInt(menu.ID, 10) == listMenu && menu.Grantable
		}) ||
		!slices.ContainsFunc(menuResult.Data.Menus, func(menu system.RoleMenuOption) bool {
			return strconv.FormatInt(menu.ID, 10) == readMenu && !menu.Grantable
		}) {
		t.Fatalf("unexpected grantable menus for delegated operator: %s", menuSelection.Body)
	}
	request(http.MethodGet, superRolePath, nil, operator, http.StatusForbidden)
	saveMenus(menusPath, 1, []string{listMenu, listMenu}, token, http.StatusBadRequest)
	saveMenus(menusPath, 1, []string{"9223372036854775807"}, token, http.StatusNotFound)
	saveMenus(menusPath, 1, []string{listMenu, disabledMenu}, token, http.StatusConflict)
	saveMenus(menusPath, 1, []string{listMenu, readMenu}, operator, http.StatusForbidden)
	saveMenus(menusPath, 1, []string{listMenu, readMenu}, token, http.StatusOK)
	request(http.MethodGet, superRolePath, nil, operator, http.StatusOK)
	if access := readMenus(operator); !slices.Contains(access.Permissions, system.RoleRead) {
		t.Fatalf("new menu grant was missing: %+v", access)
	}
	saveMenus(menusPath, 1, []string{}, token, http.StatusConflict)
	saveMenus(menusPath, 2, []string{readMenu, listMenu}, token, http.StatusOK)
	saveMenus(menusPath, 2, []string{}, token, http.StatusOK)
	request(http.MethodGet, superRolePath, nil, operator, http.StatusForbidden)
	if access := readMenus(operator); slices.Contains(access.Permissions, system.RoleRead) {
		t.Fatalf("revoked permission appeared in menu access: %+v", access)
	}
	if err := db.Table("sys_operation_log").Where("operation_code = ? AND target_type = 'ROLE' AND result = 'SUCCESS'", system.RoleGrant).Count(&grantAudits).Error; err != nil || grantAudits != 2 {
		t.Fatalf("wanted two menu assignment audits, got %d: %v", grantAudits, err)
	}
	var pageID string
	if err := db.Raw(`WITH parent AS (
		INSERT INTO sys_menu (kind, title, permission_code) VALUES ('CATALOG', '测试目录', 'test:catalog') RETURNING id
	)
	INSERT INTO sys_menu (parent_id, kind, title, route_path, permission_code)
	SELECT id, 'PAGE', '测试页面', '/test', 'test:page' FROM parent RETURNING id::text`).Row().Scan(&pageID); err != nil {
		t.Fatal(err)
	}
	saveMenus(menusPath, 3, []string{pageID}, token, http.StatusOK)
	access = readMenus(operator)
	hasTestPage := func(menu auth.Menu) bool { return strconv.FormatInt(menu.ID, 10) == pageID && menu.ParentID != nil }
	hasTestCatalog := func(menu auth.Menu) bool { return menu.PermissionCode != nil && *menu.PermissionCode == "test:catalog" }
	if !slices.ContainsFunc(access.Menus, hasTestPage) || !slices.ContainsFunc(access.Menus, hasTestCatalog) ||
		!slices.Contains(access.Permissions, "test:page") || slices.Contains(access.Permissions, "test:catalog") {
		t.Fatalf("display ancestry does not grant ancestor permissions: %+v", access)
	}
	if err := db.Exec(`UPDATE sys_menu SET status = 'DISABLED' WHERE permission_code = 'test:catalog'`).Error; err != nil {
		t.Fatal(err)
	}
	access = readMenus(operator)
	if slices.ContainsFunc(access.Menus, hasTestPage) || slices.Contains(access.Permissions, "test:page") {
		t.Fatalf("page below disabled ancestor appeared in menu access: %+v", access)
	}
	const menusAPI = "/api/v1/menus"
	request(http.MethodGet, menusAPI+"/tree", nil, "", http.StatusUnauthorized)
	request(http.MethodGet, menusAPI+"/tree", nil, operator, http.StatusForbidden)
	grantCreator(system.MenuList)
	request(http.MethodGet, menusAPI+"/tree", nil, operator, http.StatusOK)
	catalogInput := map[string]any{"kind": "CATALOG", "title": "报表目录", "icon": "folder", "icon_color": "#2563EB"}
	request(http.MethodPost, menusAPI, catalogInput, operator, http.StatusForbidden)
	createMenu := func(input map[string]any) system.Menu {
		t.Helper()
		response := request(http.MethodPost, menusAPI, input, token, http.StatusCreated)
		var result struct{ Data system.Menu }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Data.ID < 1 || result.Data.Version != 1 {
			t.Fatalf("unexpected menu creation response: %s", response.Body)
		}
		return result.Data
	}
	menuPath := func(menu system.Menu) string { return fmt.Sprintf("%s/%d", menusAPI, menu.ID) }
	idString := func(menu system.Menu) string { return strconv.FormatInt(menu.ID, 10) }
	catalog := createMenu(catalogInput)
	if catalog.Icon == nil || *catalog.Icon != "folder" || catalog.IconColor == nil || *catalog.IconColor != "#2563EB" {
		t.Fatalf("expected the created catalog icon: %+v", catalog)
	}
	nested := createMenu(map[string]any{"kind": "CATALOG", "title": "报表分组", "parent_id": idString(catalog)})
	if nested.ParentID == nil || *nested.ParentID != catalog.ID {
		t.Fatalf("unexpected parent of created menu: %+v", nested)
	}
	request(http.MethodPatch, menuPath(catalog), map[string]any{"version": 1, "parent_id": idString(nested)}, token, http.StatusBadRequest)
	request(http.MethodDelete, menuPath(catalog)+"?version=2", nil, token, http.StatusConflict)
	request(http.MethodGet, menuPath(catalog), nil, operator, http.StatusForbidden)
	grantCreator(system.MenuRead)
	request(http.MethodGet, menuPath(catalog), nil, operator, http.StatusOK)
	request(http.MethodPatch, menuPath(nested), map[string]any{"version": 1, "permission_code": "test:changed"}, token, http.StatusBadRequest)
	request(http.MethodPatch, menuPath(nested), map[string]any{"version": 1, "title": "报表分组更新", "parent_id": nil}, token, http.StatusOK)
	request(http.MethodPatch, menuPath(nested), map[string]any{"version": 1, "sort_order": 2}, token, http.StatusConflict)
	request(http.MethodPost, menusAPI, map[string]any{"kind": "PAGE", "title": "外部页面", "route_path": "//example.com"}, token, http.StatusBadRequest)
	menuPage := createMenu(map[string]any{"kind": "PAGE", "title": "报表页面", "route_path": "/reports", "parent_id": idString(nested)})
	historyPage := createMenu(map[string]any{"kind": "PAGE", "title": "历史报表", "route_path": "#reports/history", "parent_id": idString(nested)})
	if menuPage.RoutePath == nil || *menuPage.RoutePath != "/reports" ||
		historyPage.RoutePath == nil || *historyPage.RoutePath != "/reports/history" {
		t.Fatalf("unexpected canonical menu paths: %+v, %+v", menuPage, historyPage)
	}
	buttonInput := map[string]any{"kind": "BUTTON", "title": "导出报表", "permission_code": "test:export"}
	request(http.MethodPost, menusAPI, buttonInput, token, http.StatusBadRequest)
	buttonInput["parent_id"] = idString(menuPage)
	menuButton := createMenu(buttonInput)
	request(http.MethodPost, menusAPI, buttonInput, token, http.StatusConflict)
	saveMenus(menusPath, 4, []string{idString(nested), idString(menuButton)}, token, http.StatusOK)
	if !slices.Contains(readMenus(operator).Permissions, "test:export") {
		t.Fatal("new menu button was not grantable")
	}
	request(http.MethodPatch, menuPath(menuPage), map[string]any{"version": 1, "status": "DISABLED"}, token, http.StatusOK)
	if slices.Contains(readMenus(operator).Permissions, "test:export") {
		t.Fatal("disabling a menu page left its button active")
	}
	request(http.MethodPatch, menuPath(menuPage), map[string]any{"version": 2, "status": "ENABLED"}, token, http.StatusOK)
	if !slices.Contains(readMenus(operator).Permissions, "test:export") {
		t.Fatal("re-enabling the menu did not restore its grant")
	}
	request(http.MethodDelete, menuPath(nested)+"?version=2", nil, operator, http.StatusForbidden)
	deletedTree := request(http.MethodDelete, menuPath(nested)+"?version=2", nil, token, http.StatusNoContent)
	for _, menu := range []system.Menu{nested, menuPage, historyPage, menuButton} {
		request(http.MethodGet, menuPath(menu), nil, token, http.StatusNotFound)
	}
	var remainingLinks, roleVersion, deleteAudits int64
	if err := db.Table("sys_role_menu").Where("role_id = ?", readerID).Count(&remainingLinks).Error; err != nil || remainingLinks != 0 {
		t.Fatalf("expected the role's two menu bindings to be deleted, remaining=%d: %v", remainingLinks, err)
	}
	if err := db.Raw(`SELECT version FROM sys_role WHERE id = ?`, readerID).Row().Scan(&roleVersion); err != nil || roleVersion != 6 {
		t.Fatalf("expected the retained role to advance one version, version=%d: %v", roleVersion, err)
	}
	if err := db.Table("sys_operation_log").Where("request_id = ? AND operation_code = ? AND target_id = ? AND result = 'SUCCESS'",
		deletedTree.Header().Get("X-Request-ID"), system.MenuDelete, nested.ID).Count(&deleteAudits).Error; err != nil || deleteAudits != 1 {
		t.Fatalf("expected a cascade deletion audit, count=%d: %v", deleteAudits, err)
	}
	access = readMenus(operator)
	if slices.Contains(access.Permissions, "test:export") || !slices.Contains(access.Permissions, system.MenuList) {
		t.Fatalf("unexpected permissions after cascade deletion: %+v", access)
	}
	var seededMenuID, seededMenuVersion int64
	if err := db.Raw(`SELECT id, version FROM sys_menu WHERE permission_code = ?`, system.MenuList).Row().Scan(&seededMenuID, &seededMenuVersion); err != nil {
		t.Fatal(err)
	}
	request(http.MethodDelete, fmt.Sprintf("%s/%d?version=%d", menusAPI, seededMenuID, seededMenuVersion), nil, token, http.StatusForbidden)
	protectedParent := request(http.MethodDelete, fmt.Sprintf("%s/%d?version=1", menusAPI, catalogID), nil, token, http.StatusForbidden)
	if !strings.Contains(protectedParent.Body.String(), "BUILT_IN_MENU_PROTECTED") {
		t.Fatalf("expected built-in descendant to protect the entire subtree: %s", protectedParent.Body)
	}
	request(http.MethodGet, fmt.Sprintf("%s/%d", menusAPI, seededMenuID), nil, token, http.StatusOK)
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
		failed.ErrorCode == nil || *failed.ErrorCode != "VERSION_CONFLICT" || failed.Result != "FAILURE" || strings.Contains(logResponse.Body.String(), resetPassword) {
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
			strings.Contains(response.Body.String(), resetPassword) || strings.Contains(response.Body.String(), "token") {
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
	for _, target := range []string{"//example.com", "javascript:alert(1)", "https://user:secret@example.com", "https://"} {
		request(http.MethodPost, menusAPI, map[string]any{"kind": "PAGE", "title": "非法地址", "open_mode": "IFRAME", "target_url": target}, token, http.StatusBadRequest)
	}
	frame := createMenu(map[string]any{"kind": "PAGE", "title": "外部报表", "open_mode": "IFRAME", "target_url": "https://example.com/report?year=2026"})
	if frame.OpenMode != "IFRAME" || frame.TargetURL == nil || *frame.TargetURL != "https://example.com/report?year=2026" || frame.RoutePath != nil {
		t.Fatalf("unexpected embedded page destination: %+v", frame)
	}
	request(http.MethodPatch, fmt.Sprintf("%s/%d", menusAPI, seededMenuID), map[string]any{
		"version": seededMenuVersion, "open_mode": "NEW_WINDOW", "target_url": "https://example.com/",
	}, token, http.StatusBadRequest)
	frameVisible := func(menu auth.Menu) bool { return menu.ID == frame.ID }
	if slices.ContainsFunc(readMenus(operator).Menus, frameVisible) {
		t.Fatal("ungranted embedded page was visible")
	}
	scopedRoleResponse := request(http.MethodPost, "/api/v1/roles",
		map[string]string{"code": "FRAME_SCOPE", "name": "外部入口授权"}, token, http.StatusCreated)
	var scopedRole struct{ Data system.Role }
	if err := json.Unmarshal(scopedRoleResponse.Body.Bytes(), &scopedRole); err != nil || scopedRole.Data.ID < 1 {
		t.Fatalf("unexpected scoped role: %s", scopedRoleResponse.Body)
	}
	scopedRoleID := strconv.FormatInt(scopedRole.Data.ID, 10)
	scopedRolePath := "/api/v1/roles/" + scopedRoleID
	saveMenus(scopedRolePath+"/menus", 1, []string{idString(frame)}, token, http.StatusOK)
	scopedUserResponse := request(http.MethodPost, "/api/v1/users",
		map[string]string{"username": "frame-user", "display_name": "外部入口用户"}, token, http.StatusCreated)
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

	saveMenus(menusPath, 6, []string{idString(frame)}, operator, http.StatusForbidden)
	saveMenus(menusPath, 6, []string{idString(frame)}, token, http.StatusOK)
	request(http.MethodPatch, scopedRolePath, enableScopedRole, operator, http.StatusOK)
	savePassword(scopedUserPath, 2, operator, http.StatusOK)
	if !slices.ContainsFunc(readMenus(operator).Menus, func(menu auth.Menu) bool {
		return frameVisible(menu) && menu.OpenMode == "IFRAME" && menu.TargetURL != nil && *menu.TargetURL == *frame.TargetURL
	}) {
		t.Fatal("granted embedded page destination was missing")
	}
	request(http.MethodPatch, menuPath(frame), map[string]any{
		"version": 1, "open_mode": "NEW_WINDOW", "target_url": "http://localhost:3000/dashboard",
	}, token, http.StatusOK)
	if !slices.ContainsFunc(readMenus(operator).Menus, func(menu auth.Menu) bool {
		return frameVisible(menu) && menu.OpenMode == "NEW_WINDOW" && menu.TargetURL != nil && *menu.TargetURL == "http://localhost:3000/dashboard"
	}) {
		t.Fatal("new-window destination did not replace the iframe configuration")
	}
	request(http.MethodPatch, menuPath(frame), map[string]any{
		"version": 2, "open_mode": "INTERNAL", "route_path": "/reports",
	}, token, http.StatusOK)
	if !slices.ContainsFunc(readMenus(operator).Menus, func(menu auth.Menu) bool {
		return frameVisible(menu) && menu.OpenMode == "INTERNAL" && menu.TargetURL == nil && menu.RoutePath != nil && *menu.RoutePath == "/reports"
	}) {
		t.Fatal("internal mode did not clear the external target")
	}
	request(http.MethodPatch, menuPath(catalog), map[string]any{"version": 1, "icon": "<svg>"}, token, http.StatusBadRequest)
	request(http.MethodPatch, menuPath(catalog), map[string]any{"version": 1, "icon_color": "red"}, token, http.StatusBadRequest)
	request(http.MethodPatch, menuPath(catalog), map[string]any{"version": 1, "icon": "chart-bar", "icon_color": "#16A34A"}, token, http.StatusOK)
	if !slices.ContainsFunc(readMenus(token).Menus, func(menu auth.Menu) bool {
		return menu.ID == catalog.ID && menu.Icon != nil && *menu.Icon == "chart-bar" &&
			menu.IconColor != nil && *menu.IconColor == "#16A34A"
	}) {
		t.Fatal("updated icon was missing from navigation")
	}
	request(http.MethodPatch, menuPath(catalog), map[string]any{"version": 2, "icon": nil}, token, http.StatusOK)
	if !slices.ContainsFunc(readMenus(token).Menus, func(menu auth.Menu) bool {
		return menu.ID == catalog.ID && menu.Icon == nil && menu.IconColor == nil
	}) {
		t.Fatal("resetting the icon did not restore the default")
	}
	request(http.MethodPatch, menuPath(catalog), map[string]any{"version": 3, "icon_color": "#16A34A"}, token, http.StatusBadRequest)
	bulkMenus := make([]string, 0, 1600)
	if err := db.Raw(`INSERT INTO sys_menu (kind, title)
		SELECT 'CATALOG', '批量授权 ' || n FROM generate_series(1, 1600) n RETURNING id::text`).Scan(&bulkMenus).Error; err != nil {
		t.Fatal(err)
	}
	saveMenus(scopedRolePath+"/menus", 4, bulkMenus, token, http.StatusOK)
	var bulkCount int64
	if err := db.Table("sys_role_menu").Where("role_id = ?", scopedRole.Data.ID).Count(&bulkCount).Error; err != nil || bulkCount != int64(len(bulkMenus)) {
		t.Fatalf("bulk assignment count = %d, want %d: %v", bulkCount, len(bulkMenus), err)
	}
	oversized := request(http.MethodPut, scopedRolePath+"/menus",
		map[string]any{"version": 5, "menu_ids": []string{strings.Repeat("1", maxAssignmentBody)}}, token, http.StatusRequestEntityTooLarge)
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

	profileInput := map[string]string{"display_name": "  值班操作员  "}
	request(http.MethodPatch, "/api/v1/me", profileInput, "", http.StatusUnauthorized)
	request(http.MethodPatch, "/api/v1/me", map[string]string{"display_name": "  "}, operator, http.StatusBadRequest)
	request(http.MethodPatch, "/api/v1/me", map[string]string{"display_name": "测试", "username": "renamed"}, operator, http.StatusBadRequest)
	request(http.MethodPatch, "/api/v1/me", map[string]any{"display_name": "测试", "profile_links": []string{"javascript:alert(1)"}}, operator, http.StatusBadRequest)
	profileUpdate := request(http.MethodPatch, "/api/v1/me", map[string]any{
		"display_name":  profileInput["display_name"],
		"bio":           "  值班及交接  ",
		"profile_links": []string{"https://example.com/notes"},
	}, operator, http.StatusOK)
	profileGet := request(http.MethodGet, "/api/v1/me", nil, operator, http.StatusOK)
	for _, result := range []*httptest.ResponseRecorder{profileUpdate, profileGet} {
		var profile struct{ Data auth.Account }
		if err := json.Unmarshal(result.Body.Bytes(), &profile); err != nil ||
			profile.Data.Version < 1 || profile.Data.Username != "operator" || profile.Data.DisplayName != "值班操作员" ||
			profile.Data.Bio != "值班及交接" || !slices.Equal(profile.Data.ProfileLinks, []string{"https://example.com/notes"}) {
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
		"email": "", "current_password": f.operatorPassword, "birthday": "", "phone_number": "", "location": "",
	}, operator, http.StatusOK)
	var clearedProfile struct{ Data auth.Account }
	if err := json.Unmarshal(cleared.Body.Bytes(), &clearedProfile); err != nil ||
		clearedProfile.Data.Version != contact.Data.Version+1 || clearedProfile.Data.ID != contact.Data.ID ||
		clearedProfile.Data.Username != contact.Data.Username || clearedProfile.Data.DisplayName != contact.Data.DisplayName ||
		clearedProfile.Data.Bio != contact.Data.Bio || !slices.Equal(clearedProfile.Data.ProfileLinks, contact.Data.ProfileLinks) ||
		clearedProfile.Data.Email != "" || clearedProfile.Data.Birthday != "" || clearedProfile.Data.PhoneNumber != "" || clearedProfile.Data.Location != "" {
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
	if !readMenus(token).IsSuperAdmin || readMenus(operator).IsSuperAdmin {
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
	disabled := request(http.MethodPost, "/api/v1/auth/login", map[string]string{"username": "disabled-account", "password": resetPassword}, "", http.StatusUnauthorized)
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
