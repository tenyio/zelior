package cache

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisCacheSharesInvalidation(t *testing.T) {
	addr := os.Getenv("ZELIOR_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set ZELIOR_TEST_REDIS_ADDR to an isolated Redis")
	}
	options := redis.Options{Addr: addr, Password: os.Getenv("ZELIOR_TEST_REDIS_PASSWORD"), ContextTimeoutEnabled: true}
	firstClient, secondClient := redis.NewClient(&options), redis.NewClient(&options)
	t.Cleanup(func() { _ = secondClient.Close(); _ = firstClient.Close() })
	prefix := "zelior-test-" + rand.Text()
	t.Cleanup(func() {
		ctx, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		_ = firstClient.Del(ctx, prefix+":cache:parameter:key", prefix+":cache:parameter:missing", prefix+":cache:parameter:legacy").Err()
	})
	cfg := CacheConfig[string]{Namespace: "parameter", Backend: Backend{Redis: firstClient, Prefix: prefix}}
	first := cfg.Setup(t.Context())
	cfg.Backend.Redis = secondClient
	second := cfg.Setup(t.Context())
	valid := func(value string) bool { return value != "" }
	legacyKey := prefix + ":cache:parameter:legacy"
	if err := firstClient.Set(t.Context(), legacyKey, `"stale"`, 0).Err(); err != nil {
		t.Fatal(err)
	}
	if value, err := first.Read(t.Context(), "legacy", valid, func(context.Context) (string, error) { return "fresh", nil }); err != nil || value != "fresh" {
		t.Fatalf("legacy key was not reloaded: %q, %v", value, err)
	}
	if ttl, err := firstClient.PTTL(t.Context(), legacyKey).Result(); err != nil || ttl <= 0 || ttl > defaultTTL {
		t.Fatalf("reloaded value TTL = %v, %v", ttl, err)
	}
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		_, _ = first.Read(t.Context(), "key", valid, func(context.Context) (string, error) {
			close(started)
			<-release
			return "old", nil
		})
	}()
	<-started
	second.Invalidate("key")
	close(release)
	<-finished

	value, err := second.Read(t.Context(), "key", valid, func(context.Context) (string, error) { return "new", nil })
	if err != nil || value != "new" {
		t.Fatalf("old load repopulated the shared cache: %q, %v", value, err)
	}
	value, err = first.Read(t.Context(), "key", valid, func(context.Context) (string, error) {
		return "", errors.New("unexpected database read")
	})
	if err != nil || value != "new" {
		t.Fatalf("second instance did not see the cached value: %q, %v", value, err)
	}
	if ttl, err := firstClient.PTTL(t.Context(), prefix+":cache:parameter:key").Result(); err != nil || ttl <= 0 || ttl > defaultTTL {
		t.Fatalf("value TTL = %v, %v", ttl, err)
	}
	_, _ = first.Read(t.Context(), "missing", valid, func(context.Context) (string, error) { return "", nil })
	if err := firstClient.Get(t.Context(), prefix+":cache:parameter:missing").Err(); !errors.Is(err, redis.Nil) {
		t.Fatalf("missing value left a cache entry: %v", err)
	}
}
