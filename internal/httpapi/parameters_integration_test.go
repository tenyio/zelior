package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"zelior/internal/system"
)

func TestParameters(t *testing.T) {
	f, token := newAdminFixture(t)
	operator := f.loginOperator(t)
	request := f.requester(t)
	db, parameterStore := f.db, f.parameters
	const parameterAPI = "/api/v1/parameters"
	const menuAPI = "/api/v1/me/permissions"
	checkUISettings := func(want system.UISettings) {
		t.Helper()
		response := request(http.MethodGet, menuAPI, nil, operator, http.StatusOK)
		var payload struct {
			Data struct {
				UISettings system.UISettings `json:"ui_settings"`
			}
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || payload.Data.UISettings != want {
			t.Fatalf("menu UI settings = %+v, want %+v: %v", payload.Data.UISettings, want, err)
		}
	}
	request(http.MethodGet, menuAPI, nil, "", http.StatusUnauthorized)
	checkUISettings(system.UISettings{AppName: "Zelior", DefaultPageSize: 10})
	for _, setting := range []struct{ key, invalid, value string }{
		{system.UIAppNameKey, "\n", "研发管理平台"},
		{system.UIDefaultPageSizeKey, "15", "30"},
	} {
		save := func(actor, value string, status int) {
			request("PUT", "/api/v1/settings/parameters", map[string]any{"changes": []map[string]any{{"key": setting.key, "version": 1, "value": value}}}, actor, status)
		}
		save(operator, setting.value, 403)
		save(token, setting.invalid, 400)
		save(token, setting.value, 200)
	}
	checkUISettings(system.UISettings{AppName: "研发管理平台", DefaultPageSize: 30})
	request(http.MethodGet, parameterAPI, nil, "", http.StatusUnauthorized)
	request(http.MethodGet, parameterAPI, nil, operator, http.StatusForbidden)
	request(http.MethodGet, parameterAPI+"?value_type=UNKNOWN", nil, token, http.StatusBadRequest)
	for _, input := range []map[string]string{
		{"key": "Bad.Key", "value_type": "STRING", "value": ""},
		{"key": "app.invalid", "value_type": "INTEGER", "value": "9223372036854775808"},
		{"key": "app.invalid", "value_type": "BOOLEAN", "value": "yes"},
		{"key": "app.invalid", "value_type": "JSON", "value": "{broken}"},
	} {
		request(http.MethodPost, parameterAPI, input, token, http.StatusBadRequest)
	}
	createParameter := map[string]string{"key": "app.page_size", "value_type": "INTEGER", "value": "20", "description": "分页大小"}
	request(http.MethodPost, parameterAPI, createParameter, operator, http.StatusForbidden)
	createdParameter := request(http.MethodPost, parameterAPI, createParameter, token, http.StatusCreated)
	var parameter struct{ Data system.Parameter }
	if err := json.Unmarshal(createdParameter.Body.Bytes(), &parameter); err != nil || parameter.Data.ID < 1 ||
		parameter.Data.Version != 1 || parameter.Data.Value != "20" || parameter.Data.ValueType != "INTEGER" {
		t.Fatalf("unexpected created parameter: %s", createdParameter.Body)
	}
	request(http.MethodPost, parameterAPI, createParameter, token, http.StatusConflict)
	request(http.MethodPost, parameterAPI, map[string]string{"key": "app.empty", "value_type": "STRING", "value": ""}, token, http.StatusCreated)
	f.grantCreator(t, system.ParameterList)
	if !slices.Contains(f.readAccess(t, operator).Permissions, system.ParameterList) {
		t.Fatal("granted parameters page was missing")
	}
	parameterList := request(http.MethodGet, parameterAPI+"?keyword=app.page_size&value_type=INTEGER&page_size=1", nil, operator, http.StatusOK)
	if !strings.Contains(parameterList.Body.String(), `"total":1`) {
		t.Fatalf("expected filtered parameter: %s", parameterList.Body)
	}
	parameterPath := fmt.Sprintf("%s/%d", parameterAPI, parameter.Data.ID)
	request(http.MethodGet, parameterPath, nil, operator, http.StatusForbidden)
	updateParameter := map[string]any{"version": 1, "value": "30"}
	request(http.MethodPatch, parameterPath, updateParameter, operator, http.StatusForbidden)
	request(http.MethodDelete, parameterPath+"?version=1", nil, operator, http.StatusForbidden)
	f.grantCreator(t, system.ParameterRead, system.ParameterUpdate)
	request(http.MethodGet, parameterPath, nil, operator, http.StatusOK)
	if err := parameterStore.Warm(t.Context()); err != nil {
		t.Fatal(err)
	}
	if value, _, err := parameterStore.Value(t.Context(), "app.page_size"); err != nil || value != "20" {
		t.Fatalf("unexpected warmed parameter: %q %v", value, err)
	}
	request(http.MethodPatch, parameterPath, map[string]any{"version": 1, "value": nil}, operator, http.StatusBadRequest)
	request(http.MethodPatch, parameterPath, map[string]any{"version": 1, "value_type": "JSON"}, operator, http.StatusBadRequest)
	request(http.MethodPatch, parameterPath, updateParameter, operator, http.StatusOK)
	request(http.MethodPatch, parameterPath, updateParameter, operator, http.StatusConflict)
	if value, kind, err := parameterStore.Value(t.Context(), "app.page_size"); err != nil || value != "30" || kind != "INTEGER" {
		t.Fatalf("runtime did not read the current parameter, value=%q type=%q: %v", value, kind, err)
	}
	request(http.MethodDelete, parameterPath+"?version=1", nil, token, http.StatusConflict)
	request(http.MethodDelete, parameterPath+"?version=2", nil, token, http.StatusNoContent)
	request(http.MethodGet, parameterPath, nil, token, http.StatusNotFound)
	if _, _, err := parameterStore.Value(t.Context(), "app.page_size"); !errors.Is(err, system.ErrParameterNotFound) {
		t.Fatalf("deleted parameter was still available: %v", err)
	}
	var parameterAudits int64
	if err := db.Table("sys_operation_log").Where("target_type = 'PARAMETER' AND target_id = ? AND result = 'SUCCESS'", parameter.Data.ID).
		Count(&parameterAudits).Error; err != nil || parameterAudits != 3 {
		t.Fatalf("want three parameter mutation audits, got %d: %v", parameterAudits, err)
	}
}

func TestTypedParameters(t *testing.T) {
	f := newIntegrationFixture(t)
	p, ctx := f.parameters, t.Context()
	if err := f.db.Exec(`INSERT INTO sys_parameter (key,value_type,value) VALUES ('test.enabled','BOOLEAN','true'),('test.json','JSON','{"items":[1]}')`).Error; err != nil {
		t.Fatal(err)
	}
	if ok, err := p.Bool(ctx, "test.enabled"); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := p.String(ctx, "test.enabled"); !errors.Is(err, system.ErrParameterValue) {
		t.Fatal(err)
	}
	for range 2 {
		v, err := system.ReadJSON[map[string][]int](ctx, p, "test.json")
		if err != nil || !slices.Equal(v["items"], []int{1}) {
			t.Fatal(v, err)
		}
		v["items"][0] = 2
	}
	if _, err := system.ReadJSON[int](ctx, p, "test.json"); err == nil {
		t.Fatal("incompatible JSON decoded")
	}
	if _, err := p.Int(ctx, "test.missing"); !errors.Is(err, system.ErrParameterNotFound) {
		t.Fatal(err)
	}
	if s := p.CacheStats(); s.Hits < 2 || s.Loads != 3 {
		t.Fatal(s)
	}
}

func TestConsoleThemes(t *testing.T) {
	f, admin := newAdminFixture(t)
	operator := f.loginOperator(t)
	f.grantCreator(t, system.ParameterList, system.ParameterCreate, system.ParameterUpdate, system.ParameterDelete)
	request := f.requester(t)
	const path = "/api/v1/settings/themes/console"
	const value = `{"console":{"appearance":"dark","light":"graphite","dark":"custom-sky","allow_appearance":false,"allow_theme":true},"personal":{"appearance":"light","light":"default","dark":"default","allow_appearance":true,"allow_theme":true},"custom":[{"id":"custom-sky","name":"天蓝","base":"flexoki","light":"#123456","dark":"#abcdef"}]}`
	check := func(want string) {
		t.Helper()
		public := request(http.MethodGet, "/api/v1/setup/status", nil, "", http.StatusOK)
		var bootstrap struct{ Data setupState }
		if err := json.Unmarshal(public.Body.Bytes(), &bootstrap); err != nil || !bootstrap.Data.Initialized {
			t.Fatalf("invalid bootstrap: %s", public.Body)
		}
		authTheme := bootstrap.Data.Theme
		if want == "" {
			if authTheme != nil {
				t.Fatalf("unexpected public theme: %s", public.Body)
			}
		} else if authTheme == nil || authTheme.Appearance != want || authTheme.AllowAppearance || authTheme.Light.Base != "graphite" || authTheme.Dark.Base != "flexoki" || authTheme.Dark.Color != "#abcdef" {
			t.Fatalf("invalid public theme: %s", public.Body)
		}
		for _, private := range []string{"custom-sky", "天蓝", "personal", "#123456", "app_name", "allow_theme"} {
			if strings.Contains(public.Body.String(), private) {
				t.Fatalf("unexpected public theme field %s", private)
			}
		}
		response := request(http.MethodGet, "/api/v1/me/permissions", nil, operator, http.StatusOK)
		var body struct {
			Data struct {
				Settings system.UISettings `json:"ui_settings"`
			}
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		theme := body.Data.Settings.Theme
		if want == "" && theme == nil {
			return
		}
		if theme == nil || theme.Console.Appearance != want || theme.Console.AllowAppearance == nil || *theme.Console.AllowAppearance || len(theme.Custom) != 1 || theme.Custom[0].ID != theme.Console.Dark {
			t.Fatalf("unexpected theme settings: %+v", theme)
		}
	}
	check("")
	request("GET", path, nil, operator, 403)
	request("POST", "/api/v1/parameters", map[string]string{"key": system.UIThemeKey, "value_type": "JSON", "value": value}, admin, 400)
	request("PUT", path, map[string]any{"version": 0, "value": json.RawMessage(value)}, operator, 403)
	request("PUT", path, map[string]any{"version": 0, "value": json.RawMessage(value)}, admin, 200)
	check("dark")
	change := map[string]any{"version": 1, "value": json.RawMessage(strings.Replace(value, "dark", "system", 1))}
	request("PUT", path, change, operator, 403)
	for _, invalid := range []string{
		strings.Replace(value, "custom-sky", "custom-missing", 1),
		strings.Replace(value, "#abcdef", "url(https://example.org)", 1),
		strings.Replace(value, "false", "null", 1),
		strings.Replace(value, "flexoki", "custom-sky", 1),
		strings.Replace(value, "dark", "unknown", 1),
		strings.Replace(value, "天蓝", `天蓝","css":"x`, 1),
	} {
		request("PUT", path, map[string]any{"version": 1, "value": json.RawMessage(invalid)}, admin, http.StatusBadRequest)
	}
	request("PUT", path, change, admin, http.StatusOK)
	request("PUT", path, change, admin, http.StatusConflict)
	check("system")
	request("GET", path, nil, admin, 200)
}

func TestHomeTheme(t *testing.T) {
	f, admin := newAdminFixture(t)
	operator := f.loginOperator(t)
	f.grantCreator(t, system.ParameterList, system.ParameterCreate, system.ParameterUpdate, system.ParameterDelete)
	req := f.requester(t)
	const path = "/api/v1/settings/themes/home"
	const value = `{"palette":"mint","portrait":"large","navigation":false,"designer":"Zelior","motion":false,"username":false,"bio":true,"links":false,"profile":false,"messages":true}`
	check := func(want string) {
		t.Helper()
		response := req("GET", "/api/v1/public/navigation", nil, "", 200)
		var body struct {
			Data  []system.MenuEntry `json:"data"`
			Theme json.RawMessage    `json:"home_theme"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Data == nil || string(body.Theme) != want || strings.Contains(response.Body.String(), "private description") {
			t.Fatalf("homepage projection: %s", response.Body)
		}
		for _, token := range []string{admin, operator} {
			menu := req("GET", "/api/v1/me/permissions", nil, token, 200)
			var payload struct{ Data accountAccess }
			expected := token == admin && strings.Contains(want, `"enabled":true`)
			if err := json.Unmarshal(menu.Body.Bytes(), &payload); err != nil || payload.Data.UISettings.HomeEnabled != expected {
				t.Fatalf("homepage menu flag = %t, want %t: %v", payload.Data.UISettings.HomeEnabled, expected, err)
			}
		}
	}
	check("")
	req("GET", path, nil, operator, 403)
	req("GET", path, nil, admin, 200)
	req("PATCH", path, map[string]any{"version": 1, "enabled": true}, admin, 400)
	input := map[string]string{"key": system.HomeThemeKey, "value_type": "JSON", "value": value}
	req("POST", "/api/v1/parameters", input, operator, 400)
	req("POST", "/api/v1/parameters", input, admin, 400)
	req("PUT", path, map[string]any{"version": 1, "value": json.RawMessage(value)}, admin, 200)
	check(value)
	next := strings.TrimSuffix(strings.Replace(value, "mint", "cloud", 1), "}") + `,"stellar":"239deg 29% 54%","satellite":"203.45deg 40.09% 57.45%","colorful":true,"avatar_breathing":true,"footer":[{"text":"Guide","url":"/guide","icon":"/files/2026/12/guide.png"}],"shortcuts":[{"text":"Source","url":"https://example.org","icon":"brand-github"},{"text":"Docs","url":"/guide","icon":"/files/2026/12/guide.png"},{"text":"Auto","url":"/"}],"extension":{"css":"body{}","js":"void 0","header":"Hello","footer":"Docs"}}`
	next = strings.Replace(next, `{"palette"`, `{"enabled":true,"palette"`, 1)
	change := map[string]any{"version": 2, "value": json.RawMessage(next)}
	req("PUT", path, change, operator, 403)
	for _, bad := range []string{
		strings.Replace(value, `"mint"`, `"mint","extension":null`, 1),
		strings.Replace(value, `"mint"`, `"mint","extension":{"css":null}`, 1),
		strings.Replace(value, `"mint"`, `"mint","shortcuts":null`, 1),
		strings.Replace(value, `"mint"`, `"mint","footer":null`, 1),
		strings.Replace(value, `"mint"`, `"mint","footer":[{"text":"Docs","url":null}]`, 1),
		strings.Replace(next, `"enabled":true`, `"Enabled":true`, 1),
		strings.Replace(next, "body{}", `\u0000`, 1),
		strings.Replace(next, `"enabled":true`, `"enabled":"true"`, 1),
		strings.Replace(next, `"enabled":true`, `"enabled":null`, 1),
		strings.Replace(value, "mint", "other", 1),
		strings.Replace(value, "large", "huge", 1),
		strings.Replace(next, `"avatar_breathing":true`, `"avatar_breathing":"yes"`, 1),
		strings.Replace(next, `"icon":"brand-github"`, `"icon":"//example.org/bad.png"`, 1),
		strings.Replace(value, `"mint"`, `"mint","shortcuts":[{"text":"bad","url":""}]`, 1),
		strings.Replace(value, `"mint"`, `"mint","stellar":"360deg 110% 50%"`, 1),
		strings.Replace(value, `"mint"`, `"mint","satellite":"red"`, 1),
		strings.Replace(value, `"mint"`, `"mint","footer":[{"text":"abc","url":"javascript:bad"}]`, 1),
		strings.Replace(value, `"mint"`, `"mint","footer":[{"text":"abc","icon":"<svg>"}]`, 1),
		strings.Replace(value, `"mint"`, `"mint","footer":[{"text":"abc","icon":"//example.org/a.png"}]`, 1),
		strings.Replace(value, `"mint"`, `"mint","footer":[{"text":"abc","icon":"/api/v1/users"}]`, 1),
		strings.Replace(value, "Zelior", strings.Repeat("x", 41), 1),
		strings.Replace(value, "Zelior", `bad\nname`, 1),
		strings.Replace(value, `"navigation":false,`, "", 1),
		strings.Replace(value, "true", "null", 1),
		strings.Replace(value, `"links":false,`, "", 1),
		strings.Replace(value, `"mint"`, `"mint","css":"other"`, 1),
	} {
		req("PUT", path, map[string]any{"version": 2, "value": json.RawMessage(bad)}, admin, 400)
	}
	check(value)
	req("PUT", path, change, admin, 200)
	req("PUT", path, change, admin, 409)
	check(next)
	legacy := strings.Replace(next, `"navigation":false,"designer":"Zelior"`, `"hills":false,"icons":true`, 1)
	req("PUT", path, map[string]any{"version": 3, "value": json.RawMessage(legacy)}, admin, 200)
	check(strings.Replace(next, `"navigation":false,"designer":"Zelior"`, `"navigation":true,"designer":""`, 1))
	disabled := strings.Replace(next, `"enabled":true`, `"enabled":false`, 1)
	req("PUT", path, map[string]any{"version": 4, "value": json.RawMessage(disabled)}, admin, 200)
	check(strings.Replace(next, `"enabled":true,`, "", 1))
	large := strings.Replace(next, "body{}", strings.Repeat("x", 8192), 1)
	req("PUT", path, map[string]any{"version": 5, "value": json.RawMessage(large)}, admin, 200)
	check(large)
	req("PUT", path, map[string]any{"version": 6, "value": json.RawMessage(value)}, admin, 200)
	check(value)
	// A failed success audit must roll back both the switch and all theme parts.
	if err := f.db.Exec(`ALTER TABLE sys_operation_log ADD CONSTRAINT reject_config_audit
		CHECK (target_type <> 'CONFIG' OR result <> 'SUCCESS') NOT VALID`).Error; err != nil {
		t.Fatal(err)
	}
	req("PUT", path, map[string]any{"version": 7, "value": json.RawMessage(next)}, admin, 503)
	req("PATCH", path, map[string]any{"version": 7, "enabled": true}, admin, 503)
	saved := req("GET", path, nil, admin, 200)
	var result struct{ Data system.ThemeConfig }
	if err := json.Unmarshal(saved.Body.Bytes(), &result); err != nil || result.Data.Version != 7 || !strings.Contains(string(result.Data.Value), `"enabled":false`) {
		t.Fatalf("audit rollback: %s", saved.Body)
	}
	check(value)
}

func TestHomeThemeSwitchAtBodyLimit(t *testing.T) {
	f, admin := newAdminFixture(t)
	operator := f.loginOperator(t)
	f.grantCreator(t, system.ParameterList, system.ParameterUpdate)
	req := f.requester(t)
	const path = "/api/v1/settings/themes/home"
	doc := map[string]any{
		"enabled": true, "palette": "mint", "portrait": "medium", "navigation": true,
		"motion": true, "username": true, "bio": true, "links": true, "profile": true, "messages": true,
		"extension": map[string]string{"css": ""},
	}
	input := map[string]any{"version": 1, "value": doc}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	css := strings.Repeat("x", 128*1024-len(raw))
	doc["extension"] = map[string]string{"css": css + "x"}
	req("PUT", path, input, admin, 413)
	doc["extension"] = map[string]string{"css": css}
	req("PUT", path, input, admin, 200)
	update := map[string]any{"version": 2, "enabled": false}
	req("PATCH", path, update, operator, 403)
	req("PATCH", path, map[string]any{"version": 2, "enabled": nil}, admin, 400)
	var before, after struct{ Data accountAccess }
	const permissions = "/api/v1/me/permissions"
	if err := json.Unmarshal(req("GET", permissions, nil, admin, 200).Body.Bytes(), &before); err != nil || !before.Data.UISettings.HomeEnabled {
		t.Fatal("missing initial homepage route", err)
	}
	changed := f.service.AccessEvents.Next()
	req("PATCH", path, update, admin, 200)
	select {
	case <-changed:
	default:
		t.Fatal("homepage switch did not notify permission watchers")
	}
	if err := json.Unmarshal(req("GET", permissions+"?watch="+before.Data.Revision, nil, admin, 200).Body.Bytes(), &after); err != nil || after.Data.UISettings.HomeEnabled || after.Data.Revision == before.Data.Revision {
		t.Fatal("stale homepage route", err)
	}
	req("PATCH", path, update, admin, 409)
	for _, enabled := range []bool{false, true} {
		if enabled {
			req("PATCH", path, map[string]any{"version": 3, "enabled": true}, admin, 200)
		}
		theme := f.settings.HomeTheme(t.Context())
		if theme == nil || theme.Enabled != enabled || theme.Extension == nil || theme.Extension.CSS != css {
			t.Fatal("switch lost theme data")
		}
	}
}

func TestLegacyThemeOptionalNulls(t *testing.T) {
	f, admin := newAdminFixture(t)
	const path = "/api/v1/settings/themes/home"
	const legacy = `{"palette":"mint","portrait":"medium","navigation":true,"motion":true,"username":true,"bio":true,"links":true,"profile":true,"messages":true,"extension":{"css":null,"header":"kept"},"footer":[{"text":"Docs","url":null}],"shortcuts":null}`
	if err := f.db.Exec(`INSERT INTO sys_config(type,key,value,version)
		SELECT type,key,value,8 FROM split_theme_config('home',?::jsonb) WHERE type='theme'`, legacy).Error; err != nil {
		t.Fatal(err)
	}
	req := f.requester(t)
	var result struct{ Data system.ThemeConfig }
	if err := json.Unmarshal(req("GET", path, nil, admin, 200).Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	got := string(result.Data.Value)
	if result.Data.Version != 8 || strings.Contains(got, ":null") || !strings.Contains(got, `"header":"kept"`) || !strings.Contains(got, `"text":"Docs"`) {
		t.Fatal(got)
	}
	req("PUT", path, result.Data, admin, 200)
}
