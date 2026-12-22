package httpapi

import (
	"encoding/json"
	"fmt"
	"testing"

	"zelior/internal/core/cache"
	"zelior/internal/system"
)

func TestBuiltinSettings(t *testing.T) {
	f, admin := newAdminFixture(t)
	user := f.loginOperator(t)
	f.grantCreator(t, system.ParameterList, system.ParameterUpdate)
	req := f.requester(t)
	const path = "/api/v1/settings/parameters"
	req("GET", path, nil, user, 403)
	var result struct{ Data []system.BuiltinSetting }
	if err := json.Unmarshal(req("GET", path, nil, admin, 200).Body.Bytes(), &result); err != nil || len(result.Data) != 11 {
		t.Fatal(len(result.Data), err)
	}
	rows := map[string]system.BuiltinSetting{}
	for _, r := range result.Data {
		rows[r.Key] = r
	}
	change := func(key, value string) system.SettingChange {
		return system.SettingChange{Key: key, Value: &value, Version: rows[key].Version}
	}
	name, size := change(system.UIAppNameKey, "New Console"), change(system.UIDefaultPageSizeKey, "30")
	save := func(token string, status int, changes ...system.SettingChange) {
		t.Helper()
		req("PUT", path, map[string]any{"changes": changes}, token, status)
	}
	backend := cache.Backend{Redis: f.client, Prefix: f.prefix}
	settings := system.NewSettingsService(t.Context(), f.db, backend)

	check := func(name string, size int) {
		t.Helper()
		ui := settings.UISettings(t.Context())
		if ui.AppName != name || ui.DefaultPageSize != size {
			t.Fatalf("peer projection %+v", ui)
		}
	}
	check("Zelior", 10)
	save(user, 403, name, size)
	save(admin, 400, name, name)
	save(admin, 400, name, change(system.CodeTTL, "60"))
	save(admin, 400, name, change(system.UIDefaultPageSizeKey, "15"))
	stale := size
	stale.Version++
	save(admin, 409, name, stale)
	check("Zelior", 10)
	save(admin, 200, name, size)
	check("New Console", 30)
	save(admin, 409, name, size)
	legacy := fmt.Sprintf("/api/v1/parameters/%d", rows[name.Key].ID)
	req("PATCH", legacy, map[string]any{"value": "Old", "version": name.Version}, admin, 404)
	req("PATCH", legacy, map[string]any{"value": "New", "version": name.Version + 1}, admin, 404)
	save(admin, 200, system.SettingChange{Key: name.Key, Value: new("New"), Version: name.Version + 1})
	check("New", 30)
	if _, err := settings.Verification(t.Context()); err != nil {
		t.Fatal(err)
	}
	save(admin, 200, change(system.CodeTTL, "420"), change(system.CodeInterval, "75"))
	if v, err := settings.Verification(t.Context()); err != nil || v.TTL != 420 {
		t.Fatal(v, err)
	}
	save(admin, 200, change(system.ReservedNames, ""), change(system.SMSLoginEnabled, "true"), change(system.RegistrationOpen, "false"))
	var names string
	if err := f.db.Raw("SELECT value->'reserved_names' FROM sys_config WHERE type='user' AND key='registration'").Row().Scan(&names); err != nil || names != "[]" {
		t.Fatal(names, err)
	}
}
