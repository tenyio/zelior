package cache

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestLocalCacheInvalidation(t *testing.T) {
	local := (CacheConfig[[]string]{Clone: slices.Clone[[]string]}).Setup(t.Context()).(*Memory[[]string])
	const key = "test:cache:dict"
	valid := func(value []string) bool { return len(value) > 0 }
	source := []string{"current"}
	loads := 0
	load := func(context.Context) ([]string, error) {
		loads++
		return source, nil
	}

	first, err := local.Read(t.Context(), key, valid, load)
	if err != nil || len(first) != 1 {
		t.Fatalf("first read = %v, %v", first, err)
	}
	first[0] = "changed by caller"
	before, _ := local.items.Load(key)
	hit, err := local.Read(t.Context(), key, valid, load)
	if err != nil || len(hit) != 1 || hit[0] != "current" || loads != 1 {
		t.Fatalf("cache hit = %v, %v, source loads = %d", hit, err, loads)
	}
	after, _ := local.items.Load(key)
	if after != before || time.Until(after.(*entry[[]string]).expiresAt) > defaultTTL {
		t.Fatal("cache hit changed the fixed expiry")
	}
	hit[0] = "changed cached copy"
	again, err := local.Read(t.Context(), key, valid, load)
	if err != nil || again[0] != "current" || loads != 1 {
		t.Fatalf("cached copy was changed: %v, %v, source loads = %d", again, err, loads)
	}

	local.Invalidate(key)
	source = []string{"updated"}
	updated, err := local.Read(t.Context(), key, valid, load)
	if err != nil || len(updated) != 1 || updated[0] != "updated" || loads != 2 {
		t.Fatalf("after invalidation = %v, %v, source loads = %d", updated, err, loads)
	}
}

func TestLocalCacheDoesNotRefillAfterInvalidation(t *testing.T) {
	local := (CacheConfig[string]{}).Setup(t.Context())
	const key = "test:cache:parameter"
	valid := func(value string) bool { return value != "" }
	started, release := make(chan struct{}), make(chan struct{})
	loaded := make(chan error, 1)
	go func() {
		_, err := local.Read(t.Context(), key, valid, func(context.Context) (string, error) {
			close(started)
			<-release
			return "old", nil
		})
		loaded <- err
	}()
	<-started
	local.Invalidate(key)
	current := func(context.Context) (string, error) { return "new", nil }
	_, err := local.Read(t.Context(), key, valid, current)
	close(release)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-loaded; err != nil {
		t.Fatal(err)
	}
	if value, err := local.Read(t.Context(), key, valid, current); err != nil || value != "new" {
		t.Fatalf("in-flight load overwrote the current value: %q, %v", value, err)
	}
}

func TestMemoryExpiryAndCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		local := (CacheConfig[string]{TTL: 2 * time.Second, CleanupInterval: 5 * time.Second}).Setup(ctx).(*Memory[string])
		synctest.Wait()
		valid := func(value string) bool { return value != "" }
		loadOld := func(context.Context) (string, error) { return "old", nil }
		for _, key := range []string{"read-after-expiration", "cleanup"} {
			if _, err := local.Read(ctx, key, valid, loadOld); err != nil {
				t.Fatal(err)
			}
		}

		time.Sleep(2 * time.Second)
		if value, err := local.Read(ctx, "read-after-expiration", valid, func(context.Context) (string, error) {
			return "updated", nil
		}); err != nil || value != "updated" {
			t.Fatalf("expired read = %q, %v", value, err)
		}
		if _, ok := local.items.Load("cleanup"); !ok {
			t.Fatal("cleanup ran before its configured interval")
		}

		time.Sleep(3 * time.Second)
		synctest.Wait()
		if _, ok := local.items.Load("cleanup"); ok {
			t.Fatal("background cleanup retained an expired entry")
		}
	})
}
