package cache

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisReadThrough(t *testing.T) {
	addr := os.Getenv("ZELIOR_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("set ZELIOR_TEST_REDIS_ADDR to an isolated Redis instance")
	}
	opts := &redis.Options{Addr: addr, Password: os.Getenv("ZELIOR_TEST_REDIS_PASSWORD"), ContextTimeoutEnabled: true}
	client := redis.NewClient(opts)
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	prefix := "zelior-cache-test-" + rand.Text()
	cache := New(client, nil, prefix, DefaultTTL)
	valid := func(value string) bool { return value != "" }
	key := prefix + ":cache:parameter:test"
	source := func(context.Context) (string, error) { return "current", nil }

	if value, err := Read(ctx, cache, key, valid, source); err != nil || value != "current" {
		t.Fatalf("first read: %q %v", value, err)
	}
	wouldFail := func(context.Context) (string, error) { return "", errors.New("unexpected source call") }
	if value, err := Read(ctx, cache, key, valid, wouldFail); err != nil || value != "current" {
		t.Fatalf("cache hit: %q %v", value, err)
	}
	if ttl := client.PTTL(ctx, key).Val(); ttl <= 0 || ttl > DefaultTTL {
		t.Fatalf("invalid TTL: %v", ttl)
	}
	for _, badPayload := range []string{"{invalid", strings.Repeat("x", maxValueBytes+1)} {
		if err := client.Set(ctx, key, badPayload, time.Minute).Err(); err != nil {
			t.Fatal(err)
		}
		if value, err := Read(ctx, cache, key, valid, source); err != nil || value != "current" {
			t.Fatalf("invalid cached payload should use the source: %q %v", value, err)
		}
		if raw := client.Get(ctx, key).Val(); raw != `"current"` {
			t.Fatalf("invalid cached payload was not replaced, length=%d", len(raw))
		}
	}

	cache.Invalidate(ctx, key)
	loading := make(chan struct{})
	release := make(chan struct{})
	readDone := make(chan error, 1)
	go func() {
		_, err := Read(ctx, cache, key, valid, func(readCtx context.Context) (string, error) {
			close(loading)
			select {
			case <-release:
				return "old", nil
			case <-readCtx.Done():
				return "", readCtx.Err()
			}
		})
		readDone <- err
	}()
	select {
	case <-loading:
	case <-ctx.Done():
		t.Fatal("read did not reach the source")
	}
	cache.Invalidate(ctx, key)
	close(release)
	if err := <-readDone; err != nil {
		t.Fatal(err)
	}
	if err := client.Get(ctx, key).Err(); !errors.Is(err, redis.Nil) {
		t.Fatalf("a late read repopulated the invalidated key: %v", err)
	}

	persistent := New(client, nil, prefix, PersistentTTL)
	if err := persistent.Sync(ctx, key, func() (any, error) {
		if err := persistent.Sync(ctx, key, func() (any, error) { return "new", nil }); err != nil {
			t.Fatal(err)
		}
		return "old", nil
	}); err == nil {
		t.Fatal("a superseded synchronization still succeeded")
	}
	if value, err := Read(ctx, persistent, key, valid, wouldFail); err != nil || value != "new" {
		t.Fatalf("superseded synchronization replaced the newer value: %q %v", value, err)
	}
	if ttl := client.TTL(ctx, key).Val(); ttl != -1 {
		t.Fatalf("persistent key expiration = %v, want no expiration", ttl)
	}

	authKey := prefix + ":auth:session:example"
	if err := client.Set(ctx, authKey, "session", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	cache.Invalidate(ctx, authKey)
	if value := client.Get(ctx, authKey).Val(); value != "session" {
		t.Fatalf("cache modified an auth key")
	}

	unavailable := redis.NewClient(opts)
	_ = unavailable.Close()
	offline := New(unavailable, nil, prefix, DefaultTTL)
	if value, err := Read(ctx, offline, key, valid, source); err != nil || value != "current" {
		t.Fatalf("Redis failure did not fall back: %q %v", value, err)
	}
	if err := WarmRead(ctx, offline, key, valid, source); err == nil {
		t.Fatal("warmup should report a Redis failure even if the database can serve the value")
	}
	cache.Invalidate(ctx, key)
	if err := WarmRead(ctx, cache, key, valid, source); err != nil {
		t.Fatal(err)
	}
	if raw := client.Get(ctx, key).Val(); raw != `"current"` {
		t.Fatal("warmup did not publish the value")
	}
}
