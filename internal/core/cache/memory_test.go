package cache

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestMemoryExpiryAndCleanup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		source := "old"
		cfg := stringsConfig(func(context.Context, string) (string, error) { return source, nil })
		cfg.TTL = 2 * time.Second
		cfg.CleanupInterval = 5 * time.Second
		c := MustLocal(ctx, cfg)
		for _, key := range []string{"read", "cleanup"} {
			if v, err := c.Get(ctx, key); err != nil || v != "old" {
				t.Fatal(v, err)
			}
		}
		source = "new"
		time.Sleep(time.Second)
		if v, err := c.Get(ctx, "read"); err != nil || v != "old" {
			t.Fatal(v, err)
		}
		time.Sleep(time.Second)
		if v, err := c.Get(ctx, "read"); err != nil || v != "new" {
			t.Fatal(v, err)
		}
		if _, ok := c.items["cleanup"]; !ok {
			t.Fatal("early cleanup")
		}
		time.Sleep(3 * time.Second)
		synctest.Wait()
		if len(c.items) != 0 {
			t.Fatal("expired entries retained")
		}
	})
}
