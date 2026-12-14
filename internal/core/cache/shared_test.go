package cache

import (
	"context"
	"crypto/rand"
	"errors"
	"github.com/redis/go-redis/v9"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSharedFallback(t *testing.T) {
	client := redis.NewClient(&redis.Options{})
	client.Close()
	c := MustNew(t.Context(), Backend{Redis: client}, stringsConfig(func(context.Context, string) (string, error) { return "source", nil }))
	for range 2 {
		if v, err := c.Get(t.Context(), "key"); err != nil || v != "source" {
			t.Fatal(v, err)
		}
	}
	if err := c.Invalidate(t.Context(), "key"); err == nil {
		t.Fatal("missing failure")
	}
	if s := c.Stats(); s.BackendErrors != 2 || s.InvalidationErrors != 1 || s.Loads != 2 {
		t.Fatal(s)
	}
}

func TestSharedContract(t *testing.T) {
	addr := os.Getenv("ZELIOR_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("isolated Redis required")
	}
	opts := redis.Options{Addr: addr, Password: os.Getenv("ZELIOR_TEST_REDIS_PASSWORD"), ContextTimeoutEnabled: true}
	a, b := redis.NewClient(&opts), redis.NewClient(&opts)
	defer a.Close()
	defer b.Close()
	ctx := t.Context()
	prefix := "zelior-test-" + rand.Text()
	key := prefix + ":cache:test:"
	defer func() {
		if err := a.Del(ctx, key+"x", key+"missing", key+"burst", key+"absent").Err(); err != nil {
			t.Error(err)
		}
	}()
	started, release := make(chan struct{}), make(chan struct{})
	var first atomic.Bool
	missing := errors.New("missing")
	cfg := stringsConfig(func(ctx context.Context, k string) (string, error) {
		if k == "x" && !first.Swap(true) {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return "", ctx.Err()
			}
			return "old", nil
		}
		if k == "missing" || k == "absent" {
			return "", missing
		}
		if k == "burst" {
			time.Sleep(25 * time.Millisecond)
		}
		return "new", nil
	})
	reader := MustNew(ctx, Backend{Redis: a, Prefix: prefix}, cfg)
	writer := MustNew(ctx, Backend{Redis: b, Prefix: prefix}, cfg)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if v, err := reader.Get(ctx, "x"); err != nil || v != "old" {
			t.Error(v, err)
		}
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("load did not start")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := writer.Invalidate(canceled, "x"); err != nil {
		t.Fatal(err)
	}
	check := func(c *Cache[string, string]) {
		t.Helper()
		if v, err := c.Get(ctx, "x"); err != nil || v != "new" {
			t.Fatal(v, err)
		}
	}
	check(reader)
	close(release)
	<-done
	check(writer)
	if writer.Stats().Loads != 0 {
		t.Fatal("late fill replaced value")
	}
	for _, row := range []struct {
		value string
		ttl   time.Duration
	}{{"broken", time.Minute}, {`"old"`, 0}} {
		if err := a.Set(ctx, key+"x", row.value, row.ttl).Err(); err != nil {
			t.Fatal(err)
		}
		check(reader)
		check(writer)
		if writer.Stats().Loads != 0 {
			t.Fatal("failed to repair")
		}
		ttl, err := a.PTTL(ctx, key+"x").Result()
		if err != nil || ttl <= 0 || ttl > defaultTTL {
			t.Fatal(ttl, err)
		}
	}
	if _, err := reader.Get(ctx, "missing"); err != missing {
		t.Fatal(err)
	}
	if err := a.Get(ctx, key+"missing").Err(); !errors.Is(err, redis.Nil) {
		t.Fatal(err)
	}
	cfg.NegativeTTL = time.Second
	cfg.NotFound = missing
	negative := MustNew(ctx, Backend{Redis: a, Prefix: prefix}, cfg)
	for range 2 {
		if _, err := negative.Get(ctx, "absent"); err != missing {
			t.Fatal(err)
		}
	}
	if negative.Stats().Loads != 1 {
		t.Fatal(negative.Stats())
	}
	var wg sync.WaitGroup
	before := reader.Stats().Loads
	for range 100 {
		wg.Go(func() {
			if v, err := reader.Get(ctx, "burst"); err != nil || v != "new" {
				t.Error(v, err)
			}
		})
	}
	wg.Wait()
	if reader.Stats().Loads != before+1 {
		t.Fatal(reader.Stats())
	}
}
