package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"zelior/internal/auth"
	"zelior/internal/system"
)

func TestParameters(t *testing.T) {
	f, token := newAdminFixture(t)
	operator := f.loginOperator(t)
	request := f.requester(t)
	db, parameterStore := f.db, f.parameters
	const parameterAPI = "/api/v1/parameters"
	const menuAPI = "/api/v1/me/menus"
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
	if !slices.ContainsFunc(f.readMenus(t, operator).Menus, func(row auth.Menu) bool {
		return row.PermissionCode != nil && *row.PermissionCode == system.ParameterList && row.RoutePath != nil && *row.RoutePath == "/parameters"
	}) {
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
	if _, err := p.String(ctx, system.InitialPasswordKey); !errors.Is(err, system.ErrParameterFields) {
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
