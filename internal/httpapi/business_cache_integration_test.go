package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"zelior/internal/core/cache"
	"zelior/internal/system"
)

// Mutate through the HTTP router and read through a second application's
// caches. Management list endpoints query PostgreSQL and cannot prove a hit.
func TestBusinessCacheAcrossInstances(t *testing.T) {
	f, admin := newAdminFixture(t)
	ctx, req := t.Context(), f.requester(t)
	client := redis.NewClient(f.client.Options())
	defer client.Close()
	backend := cache.Backend{Redis: client, Prefix: f.prefix}
	settings := system.NewSettingsService(ctx, f.db, backend)
	params := system.NewParameters(ctx, f.db, backend)
	dicts := system.NewDictionaries(ctx, f.db, backend)
	entry := func(key string, marker bool) string {
		t.Helper()
		key = f.prefix + ":cache:" + key
		raw, err := client.Get(ctx, key).Result()
		ttl := client.PTTL(ctx, key).Val()
		if err != nil || ttl <= 0 || ttl > 30*time.Second || strings.HasPrefix(raw, "!") != marker {
			t.Fatalf("cache %s: marker=%t ttl=%s err=%v", key, marker, ttl, err)
		}
		return raw
	}
	const parameters = "/api/v1/parameters"
	const types = "/api/v1/dict-types"
	var items, kinds []batchItem
	for _, key := range []string{"cache_a", "cache_b"} {
		var param struct{ Data system.Parameter }
		if err := json.Unmarshal(req("POST", parameters, map[string]string{"key": key, "value_type": "STRING", "value": "before"}, admin, 201).Body.Bytes(), &param); err != nil {
			t.Fatal(err)
		}
		items = append(items, batchItem{ID: strconv.FormatInt(param.Data.ID, 10), Version: 1})
		var kind struct{ Data system.DictionaryType }
		if err := json.Unmarshal(req("POST", types, map[string]string{"code": key, "name": key}, admin, 201).Body.Bytes(), &kind); err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, batchItem{ID: strconv.FormatInt(kind.Data.ID, 10), Version: 1})
	}
	if err := f.settings.Warm(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.parameters.Warm(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.dictionaries.Warm(ctx); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"cache_a", "cache_b"} {
		if v, err := params.String(ctx, key); err != nil || v != "before" {
			t.Fatal(v, err)
		}
		if opts, err := dicts.Options(ctx, key); err != nil || opts == nil || len(opts) != 0 {
			t.Fatal(opts, err)
		}
	}
	if params.CacheStats().Loads != 0 || dicts.CacheStats().Loads != 0 {
		t.Fatal("warm cache was not shared")
	}
	const homePath = "/api/v1/settings/themes/home"
	const homeKey = "theme-config:home"
	const theme = `{"palette":"mint","portrait":"medium","navigation":true,"motion":true,"username":true,"bio":true,"links":true,"profile":true,"messages":true}`
	if settings.HomeTheme(ctx) != nil || settings.ThemeCacheStats().Loads != 0 {
		t.Fatal("missing home theme should be shared after warmup")
	}
	req("PUT", homePath, map[string]any{"version": 1, "value": json.RawMessage(theme)}, admin, 200)
	entry(homeKey, true)
	if home := settings.HomeTheme(ctx); home == nil || home.Enabled || home.Palette != "mint" {
		t.Fatalf("unexpected theme after first save: %+v", home)
	}
	previousTheme := entry(homeKey, false)
	req("PATCH", homePath, map[string]any{"version": 1, "enabled": true}, admin, 409)
	if entry(homeKey, false) != previousTheme {
		t.Fatal("stale write invalidated the active theme")
	}
	req("PATCH", homePath, map[string]any{"version": 2, "enabled": true}, admin, 200)
	entry(homeKey, true)
	if home := settings.HomeTheme(ctx); home == nil || !home.Enabled || home.Palette != "mint" {
		t.Fatalf("second instance missed switch change: %+v", home)
	}
	var count int64
	if err := f.db.Table("sys_config").Where("type='theme' AND version=2").Count(&count).Error; err != nil || count != 5 {
		t.Fatal("switch-only update rewrote theme groups", count, err)
	}
	path := parameters + "/" + items[0].ID
	const pkey = "parameter:cache_a"
	original := entry(pkey, false)
	redisKey := f.prefix + ":cache:" + pkey
	if err := client.PExpire(ctx, redisKey, 5*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	if v, err := params.String(ctx, "cache_a"); err != nil || v != "before" {
		t.Fatal(v, err)
	}
	if ttl := client.PTTL(ctx, redisKey).Val(); ttl <= 0 || ttl > 5*time.Second {
		t.Fatal("hit extended TTL", ttl)
	}
	if err := client.PExpire(ctx, redisKey, time.Millisecond).Err(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for client.Exists(ctx, redisKey).Val() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if v, err := params.String(ctx, "cache_a"); err != nil || v != "before" || params.CacheStats().Loads != 1 {
		t.Fatal("expired value was not reloaded", v, err)
	}

	req("PATCH", path, map[string]any{"version": 1, "description": "metadata only"}, admin, 200)
	if entry(pkey, false) != original {
		t.Fatal("description edit invalidated cached value")
	}
	req("PATCH", path, map[string]any{"version": 2, "value": "after"}, admin, 200)
	items[0].Version = 3
	entry(pkey, true)
	if v, err := params.String(ctx, "cache_a"); err != nil || v != "after" {
		t.Fatal(v, err)
	}
	if v, err := f.parameters.String(ctx, "cache_a"); err != nil || v != "after" {
		t.Fatal(v, err)
	}
	itemPath := types + "/" + kinds[0].ID + "/items"
	var row struct{ Data system.DictionaryItem }
	if err := json.Unmarshal(req("POST", itemPath, map[string]string{"value": "a", "label": "A"}, admin, 201).Body.Bytes(), &row); err != nil {
		t.Fatal(err)
	}
	checkLabel := func(label string) {
		t.Helper()
		entry("dict:cache_a", true)
		opts, err := dicts.Options(ctx, "cache_a")
		if err != nil || !slices.Equal(opts, []system.DictionaryOption{{Value: "a", Label: label}}) {
			t.Fatal(opts, err)
		}
	}
	checkLabel("A")
	req("PATCH", fmt.Sprintf("%s/%d", itemPath, row.Data.ID), map[string]any{"version": 1, "label": "B"}, admin, 200)
	checkLabel("B")
	optionsBefore := entry("dict:cache_a", false)
	rename := req("PATCH", types+"/"+kinds[0].ID, map[string]any{"version": 1, "name": "Renamed"}, admin, 200)
	kinds[0].Version++
	if entry("dict:cache_a", false) != optionsBefore {
		t.Fatal("dictionary rename invalidated options")
	}
	var audits int64
	if err := f.db.Table("sys_operation_log").Where("request_id=? AND operation_code=? AND result='SUCCESS'",
		rename.Header().Get("X-Request-ID"), system.DictionaryUpdate).Count(&audits).Error; err != nil || audits != 1 {
		t.Fatal("missing dictionary rename audit", audits, err)
	}
	stale := slices.Clone(items)
	stale[1].Version++
	req("POST", parameters+"/batch-delete", batchDeleteRequest{Items: stale}, admin, 409)
	entry(pkey, false)
	entry("parameter:cache_b", false)
	req("POST", parameters+"/batch-delete", batchDeleteRequest{Items: items}, admin, 204)
	req("POST", types+"/batch-status", batchStatusRequest{Items: kinds, Status: "DISABLED"}, admin, 204)
	for _, key := range []string{"cache_a", "cache_b"} {
		entry("parameter:"+key, true)
		entry("dict:"+key, true)
		if _, err := params.String(ctx, key); !errors.Is(err, system.ErrParameterNotFound) {
			t.Fatal("deleted parameter still cached", err)
		}
		if _, err := dicts.Options(ctx, key); !errors.Is(err, system.ErrDictionaryNotFound) {
			t.Fatal("disabled dictionary still cached", err)
		}
	}
	before := params.CacheStats().Loads
	if _, err := params.String(ctx, "cache_a"); !errors.Is(err, system.ErrParameterNotFound) || params.CacheStats().Loads != before {
		t.Fatal("missing parameter was unnecessarily reloaded", err)
	}
	if ttl := client.PTTL(ctx, redisKey).Val(); ttl <= 0 || ttl > 3*time.Second {
		t.Fatal("unexpected missing parameter TTL", ttl)
	}
	for i := range kinds {
		kinds[i].Version++
	}
	req("POST", types+"/batch-status", batchStatusRequest{Items: kinds, Status: "ENABLED"}, admin, 204)
	checkLabel("B")
	req("POST", parameters, map[string]string{"key": "cache_a", "value_type": "STRING", "value": "recreated"}, admin, 201)
	if v, err := params.String(ctx, "cache_a"); err != nil || v != "recreated" {
		t.Fatal(v, err)
	}
}
