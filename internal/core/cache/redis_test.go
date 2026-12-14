package cache

import (
	"context"
	"crypto/rand"
	"github.com/redis/go-redis/v9"
	"os"
	"testing"
)

func TestRedisCacheSharesInvalidation(t *testing.T) {
	addr := os.Getenv("ZELIOR_TEST_REDIS_ADDR")
	if addr == "" {
		t.Skip("isolated Redis required")
	}
	opts := redis.Options{Addr: addr, Password: os.Getenv("ZELIOR_TEST_REDIS_PASSWORD"), ContextTimeoutEnabled: true}
	a, b := redis.NewClient(&opts), redis.NewClient(&opts)
	defer a.Close()
	defer b.Close()
	prefix := "zelior-test-" + rand.Text()
	ctx := t.Context()
	defer a.Del(ctx, prefix+":cache:test:key")
	for _, tc := range []struct {
		name          string
		first, second *redis.Client
		want          string
	}{{"memory", nil, nil, "old"}, {"redis", a, b, "new"}} {
		t.Run(tc.name, func(t *testing.T) {
			source := "old"
			cfg := stringsConfig(func(context.Context, string) (string, error) { return source, nil })
			reader := MustNew(t.Context(), Backend{Redis: tc.first, Prefix: prefix}, cfg)
			writer := MustNew(t.Context(), Backend{Redis: tc.second, Prefix: prefix}, cfg)
			if v, err := reader.Get(ctx, "key"); err != nil || v != source {
				t.Fatal(v, err)
			}
			source = "new"
			if err := writer.Invalidate(ctx, "key"); err != nil {
				t.Fatal(err)
			}
			if v, err := reader.Get(ctx, "key"); err != nil || v != tc.want {
				t.Fatal(v, err)
			}
		})
	}
}
