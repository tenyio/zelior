package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"zelior/internal/core/cache"
	"zelior/internal/settings"
	"zelior/internal/system"
)

func TestSettingsAndCustomParameterIsolation(t *testing.T) {
	f, admin := newAdminFixture(t)
	user := f.loginOperator(t)
	f.grantCreator(t, system.ParameterList, system.ParameterRead, system.ParameterUpdate, system.ParameterCreate, system.ParameterDelete)
	req := f.requester(t)
	ctx := t.Context()
	backend := cache.Backend{Redis: f.client, Prefix: f.prefix}
	peer := system.NewSettingsService(ctx, f.db, backend)
	const path = "/api/v1/settings/parameters"
	for _, endpoint := range []string{"parameters", "themes/home", "themes/console", "themes/brand", "attachments", "notifications"} {
		req("GET", "/api/v1/settings/"+endpoint, nil, user, 403)
	}
	var response struct{ Data []system.BuiltinSetting }
	if err := json.Unmarshal(req("GET", path, nil, admin, 200).Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	fields := map[string]system.BuiltinSetting{}
	for _, field := range response.Data {
		fields[field.Key] = field
	}
	ttl := fields[system.CodeTTL]
	legacy := fmt.Sprintf("/api/v1/parameters/%d", ttl.ID)
	check := func(want int64) {
		t.Helper()
		timing, err := peer.Verification(ctx)
		if err != nil || timing.TTL != want || timing.Interval != 60 {
			t.Fatalf("verification timing %+v, %v", timing, err)
		}
	}
	check(300)
	patch := map[string]any{"version": ttl.Version, "value": "480"}
	for _, actor := range []string{user, admin} {
		req("GET", legacy, nil, actor, 404)
		req("PATCH", legacy, patch, actor, 404)
		req("DELETE", legacy+"?version=1", nil, actor, 404)
		req("POST", "/api/v1/parameters", map[string]any{"key": ttl.Key, "value_type": "INTEGER", "value": "480"}, actor, 400)
		var page struct {
			Total int
			Data  []system.Parameter
		}
		if err := json.Unmarshal(req("GET", "/api/v1/parameters", nil, actor, 200).Body.Bytes(), &page); err != nil || page.Total != 0 || len(page.Data) != 0 {
			t.Fatal("settings exposed as parameters", err)
		}
	}
	update := map[string]any{"changes": []map[string]any{{"key": ttl.Key, "version": ttl.Version, "value": "480"}}}
	req("PUT", path, update, user, 403)
	check(300)
	req("PUT", path, update, admin, 200)
	check(480)
	loads := peer.SettingsCacheStats().Loads
	// Check both a no-op save and a partial update rolled back on conflict.
	change := func(key, value string, version int64) system.SettingChange {
		return system.SettingChange{Key: key, Value: &value, Version: version}
	}
	req("PUT", path, map[string]any{"changes": []system.SettingChange{change(ttl.Key, "480", ttl.Version+1)}}, admin, 200)
	req("PUT", path, map[string]any{"changes": []system.SettingChange{
		change(ttl.Key, "600", ttl.Version+1), change(system.CodeInterval, "90", fields[system.CodeInterval].Version+1),
	}}, admin, 409)
	check(480)
	if peer.SettingsCacheStats().Loads != loads {
		t.Fatal("no-op save or rollback evicted the shared cache")
	}
	// Reconstruct without the shared cache to prove persisted state after rollback.
	fresh := system.NewSettingsService(ctx, f.db, cache.Backend{})
	timing, err := fresh.Verification(ctx)
	if err != nil || timing.TTL != 480 || timing.Interval != 60 {
		t.Fatalf("fresh timing %+v, %v", timing, err)
	}
	req("PUT", path, map[string]any{"changes": []system.SettingChange{change(ttl.Key, "600", ttl.Version+1)}}, admin, 200)
	check(600)
	var count int64
	if err := f.db.Table("sys_operation_log").
		Where("operation_code = ? AND target_type = 'CONFIG' AND target_id = ? AND result = 'SUCCESS'", system.SettingsUpdate, ttl.ID).
		Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("expected two committed settings audits, got %d, %v", count, err)
	}
}

// A reader waiting on a writer must see the credentials and version from the
// same save, even when the channel previously had no secret reference.
func TestSettingsChannelSnapshot(t *testing.T) {
	f, admin := newAdminFixture(t)
	req := f.requester(t)
	const path = "/api/v1/settings/notifications/email"
	req("PUT", path, map[string]any{"version": 1, "enabled": true, "mode": "tls", "host": "smtp.example.test", "port": 465, "from": "me@example.test", "username": "me", "secret": "test-only"}, admin, 204)
	channel, encrypted, err := settings.In(f.db).Notification("email", settings.Snapshot)
	if err != nil || encrypted == "" {
		t.Fatal("missing test credentials", err)
	}
	req("PUT", path, map[string]any{"version": 2, "enabled": false, "clear_secret": true}, admin, 204)
	writer := f.db.WithContext(t.Context()).Begin()
	defer writer.Rollback()
	if err := settings.In(writer).SaveNotification("email", 3, channel, encrypted); err != nil {
		t.Fatal(err)
	}
	reader := f.db.WithContext(t.Context()).Begin()
	var pid int
	if err := reader.Raw("SELECT pg_backend_pid()").Row().Scan(&pid); err != nil {
		reader.Rollback()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		got, raw, err := settings.In(reader).Notification("email", settings.Shared)
		reader.Rollback()
		if err == nil && (got.Version != 4 || !got.HasSecret || raw != encrypted) {
			err = fmt.Errorf("mixed notification snapshot at version %d", got.Version)
		}
		done <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var waiting bool
		if err := writer.Raw("SELECT pg_backend_pid()=ANY(pg_blocking_pids(?))", pid).Row().Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-done:
			t.Fatal("reader did not wait for configuration lock", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("reader lock timeout")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := writer.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSiteBrand(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	req := f.requester(t)
	const path = "/api/v1/settings/themes/brand"
	peer := system.NewSettingsService(t.Context(), f.db, cache.Backend{Redis: f.client, Prefix: f.prefix})
	if peer.Brand(t.Context()) != nil {
		t.Fatal("unexpected brand settings")
	}
	var brand = system.BrandSettings{LoginLogo: "/files/logo.png", ConsoleLogo: "https://example.com/logo.svg", ConsoleDark: "/files/dark.png", CompactLogo: "/files/small.png", CompactDark: "/files/night.png", LogoSize: 88, ShowFooter: true, Footer: "<span>控制台页脚</span>"}
	save := func(user string, version int, value system.BrandSettings, status int) {
		t.Helper()
		req("PUT", path, map[string]any{"version": version, "value": value}, user, status)
	}
	check := func(want system.BrandSettings, version int) {
		t.Helper()
		var result struct {
			Data struct {
				Version int
				Value   system.BrandSettings
			}
		}
		if err := json.Unmarshal(req("GET", path, nil, admin, 200).Body.Bytes(), &result); err != nil || result.Data.Version != version || result.Data.Value != want {
			t.Fatalf("read brand: %+v", result)
		}
		var permissions struct{ Data accountAccess }
		if err := json.Unmarshal(req("GET", "/api/v1/me/permissions", nil, member, 200).Body.Bytes(), &permissions); err != nil || permissions.Data.UISettings.Brand == nil || *permissions.Data.UISettings.Brand != want {
			t.Fatal("console branding not refreshed")
		}
		public := req("GET", "/api/v1/setup/status", nil, "", 200).Body
		var state struct{ Data setupState }
		if err := json.Unmarshal(public.Bytes(), &state); err != nil || state.Data.LoginLogo != want.LoginLogo || strings.Contains(public.String(), "console_logo") || strings.Contains(public.String(), "footer") {
			t.Fatalf("public projection: %s", public)
		}
		if got := peer.Brand(t.Context()); got == nil || *got != want {
			t.Fatal("stale peer cache")
		}
	}
	save(member, 0, brand, 403)
	for _, url := range []string{"//example.org/logo", "javascript:bad", "data:image/png,stuff", "https://user@example.com/a", "#link"} {
		bad := brand
		bad.LoginLogo = url
		save(admin, 0, bad, 400)
	}
	bad := brand
	bad.LogoSize = 101
	save(admin, 0, bad, 400)
	bad = brand
	bad.Footer = strings.Repeat("x", 4097)
	save(admin, 0, bad, 400)
	save(admin, 0, brand, 200)
	check(brand, 1)
	save(admin, 0, brand, 409)
	save(admin, 1, brand, 200)
	check(brand, 1)
	var count int64
	if err := f.db.Raw("SELECT count(*) FROM sys_config c JOIN sys_operation_log l ON c.id=l.target_id WHERE c.type='site' AND c.key='brand' AND l.target_type='CONFIG' AND l.result='SUCCESS'").Row().Scan(&count); err != nil || count != 1 {
		t.Fatalf("brand audit count %d", count)
	}
	cleared := system.BrandSettings{LogoSize: 100}
	save(admin, 1, cleared, 200)
	check(cleared, 2)
}

func TestPublicSiteInfo(t *testing.T) {
	f, admin := newAdminFixture(t)
	member := f.loginOperator(t)
	req := f.requester(t)
	const path = "/api/v1/settings/themes/site"
	peer := system.NewSettingsService(t.Context(), f.db, cache.Backend{Redis: f.client, Prefix: f.prefix})
	info := system.SiteInfo{Title: "我的站点", Subtitle: "开发者主页", Logo: "/files/day.png", DarkLogo: "https://example.org/night.png", Favicon: "/files/favicon.ico"}
	save := func(token string, version int, value any, status int) {
		t.Helper()
		req("PUT", path, map[string]any{"version": version, "value": value}, token, status)
	}
	check := func(want system.SiteInfo, version int) {
		t.Helper()
		var result struct {
			Data struct {
				Version int
				Value   system.SiteInfo
			}
		}
		if err := json.Unmarshal(req("GET", path, nil, admin, 200).Body.Bytes(), &result); err != nil || result.Data.Version != version || result.Data.Value != want {
			t.Fatalf("bad site config: %+v", result)
		}
		var public struct{ Data setupState }
		var access struct{ Data accountAccess }
		if err := json.Unmarshal(req("GET", "/api/v1/setup/status", nil, "", 200).Body.Bytes(), &public); err != nil || public.Data.Site == nil || *public.Data.Site != want {
			t.Fatal("stale public site")
		}
		if err := json.Unmarshal(req("GET", "/api/v1/me/permissions", nil, member, 200).Body.Bytes(), &access); err != nil || access.Data.UISettings.Site == nil || *access.Data.UISettings.Site != want {
			t.Fatal("stale account site")
		}
		if got := peer.SiteInfo(t.Context()); got == nil || *got != want || peer.Brand(t.Context()) != nil {
			t.Fatal("site cache or scope mismatch")
		}
	}
	if peer.SiteInfo(t.Context()) != nil {
		t.Fatal("unexpected defaults")
	}
	req("GET", path, nil, member, 403)
	save(member, 0, info, 403)
	for _, bad := range []any{system.SiteInfo{Title: "  "}, system.SiteInfo{Title: strings.Repeat("测", 81)}, system.SiteInfo{Title: "a", Subtitle: strings.Repeat("x", 161)}, system.SiteInfo{Title: "a", Logo: "//example.com"}, system.SiteInfo{Title: "a", DarkLogo: "javascript:bad"}, system.SiteInfo{Title: "a", Favicon: "data:image/png,foo"}, map[string]any{"title": "a", "footer": "x"}} {
		save(admin, 0, bad, 400)
	}
	save(admin, 0, info, 200)
	save(admin, 0, info, 409)
	save(admin, 1, info, 200)
	check(info, 1)
	cleared := system.SiteInfo{Title: "新标题"}
	save(admin, 1, cleared, 200)
	check(cleared, 2)
}
