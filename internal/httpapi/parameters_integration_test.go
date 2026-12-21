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
		var row system.Parameter
		if err := db.Table("sys_parameter").Where("key = ?", setting.key).Take(&row).Error; err != nil || !row.Required {
			t.Fatalf("required seed %s missing: %v", setting.key, err)
		}
		path := fmt.Sprintf("%s/%d", parameterAPI, row.ID)
		request(http.MethodPatch, path, map[string]any{"version": 1, "value": setting.value}, operator, http.StatusForbidden)
		request(http.MethodPatch, path, map[string]any{"version": 1, "value": setting.invalid}, token, http.StatusBadRequest)
		request(http.MethodDelete, path+"?version=1", nil, token, http.StatusConflict)
		request(http.MethodPatch, path, map[string]any{"version": 1, "value": setting.value}, token, http.StatusOK)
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
	if err := db.Exec("UPDATE sys_parameter SET required = true WHERE id = ?", parameter.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
	requiredParameter := request(http.MethodDelete, parameterPath+"?version=2", nil, token, http.StatusConflict)
	if !strings.Contains(requiredParameter.Body.String(), "PARAMETER_REQUIRED") {
		t.Fatalf("expected required parameter protection: %s", requiredParameter.Body)
	}
	if err := db.Exec("UPDATE sys_parameter SET required = false WHERE id = ?", parameter.Data.ID).Error; err != nil {
		t.Fatal(err)
	}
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
	const path = "/api/v1/parameters"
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
	create := map[string]string{"key": system.UIThemeKey, "value_type": "JSON", "value": value}
	request(http.MethodPost, path, create, operator, http.StatusForbidden)
	response := request(http.MethodPost, path, create, admin, http.StatusCreated)
	var result struct{ Data system.Parameter }
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	check("dark")
	item := fmt.Sprintf("%s/%d", path, result.Data.ID)
	change := map[string]any{"version": 1, "value": strings.Replace(value, "dark", "system", 1)}
	request(http.MethodPatch, item, change, operator, http.StatusForbidden)
	request(http.MethodDelete, item+"?version=1", nil, operator, http.StatusForbidden)
	for _, invalid := range []string{
		strings.Replace(value, "custom-sky", "custom-missing", 1),
		strings.Replace(value, "#abcdef", "url(https://example.org)", 1),
		strings.Replace(value, "false", "null", 1),
		strings.Replace(value, "flexoki", "custom-sky", 1),
		strings.Replace(value, "dark", "unknown", 1),
		strings.Replace(value, "天蓝", `天蓝","css":"x`, 1),
	} {
		request(http.MethodPatch, item, map[string]any{"version": 1, "value": invalid}, admin, http.StatusBadRequest)
	}
	request(http.MethodPatch, item, change, admin, http.StatusOK)
	request(http.MethodPatch, item, change, admin, http.StatusConflict)
	check("system")
	request(http.MethodDelete, item+"?version=2", nil, admin, http.StatusNoContent)
	check("")
}

func TestHomeTheme(t *testing.T) {
	f, admin := newAdminFixture(t)
	operator := f.loginOperator(t)
	f.grantCreator(t, system.ParameterList, system.ParameterCreate, system.ParameterUpdate, system.ParameterDelete)
	req := f.requester(t)
	const path = "/api/v1/parameters"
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
	}
	check("")
	input := map[string]string{"key": system.HomeThemeKey, "value_type": "JSON", "value": value, "description": "private description"}
	req("POST", path, input, operator, 403)
	created := req("POST", path, input, admin, 201)
	var result struct{ Data system.Parameter }
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	item := fmt.Sprintf("%s/%d", path, result.Data.ID)
	check(value)
	next := strings.TrimSuffix(strings.Replace(value, "mint", "cloud", 1), "}") + `,"stellar":"239deg 29% 54%","satellite":"203.45deg 40.09% 57.45%","colorful":true,"avatar_breathing":true,"footer":[{"text":"Guide","url":"/guide","icon":"/files/2026/12/guide.png"}],"shortcuts":[{"text":"Source","url":"https://example.org","icon":"brand-github"},{"text":"Docs","url":"/guide","icon":"/files/2026/12/guide.png"},{"text":"Auto","url":"/"}],"extension":{"css":"body{}","js":"void 0","header":"Hello","footer":"Docs"}}`
	next = strings.Replace(next, `{"palette"`, `{"enabled":true,"palette"`, 1)
	change := map[string]any{"version": 1, "value": next}
	req("PATCH", item, change, operator, 403)
	req("DELETE", item+"?version=1", nil, operator, 403)
	for _, bad := range []string{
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
		req("PATCH", item, map[string]any{"version": 1, "value": bad}, admin, 400)
	}
	check(value)
	req("PATCH", item, change, admin, 200)
	req("PATCH", item, change, admin, 409)
	check(next)
	legacy := strings.Replace(next, `"navigation":false,"designer":"Zelior"`, `"hills":false,"icons":true`, 1)
	req("PATCH", item, map[string]any{"version": 2, "value": legacy}, admin, 200)
	check(strings.Replace(next, `"navigation":false,"designer":"Zelior"`, `"navigation":true,"designer":""`, 1))
	disabled := strings.Replace(next, `"enabled":true`, `"enabled":false`, 1)
	req("PATCH", item, map[string]any{"version": 3, "value": disabled}, admin, 200)
	check(strings.Replace(next, `"enabled":true,`, "", 1))
	req("DELETE", item+"?version=4", nil, admin, 204)
	check("")
}
