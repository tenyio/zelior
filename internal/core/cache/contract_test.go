package cache

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func stringsConfig(load func(context.Context, string) (string, error)) Config[string, string] {
	return Config[string, string]{Namespace: "test", Key: func(k string) string { return k }, Immutable: true, Validate: func(_, v string) bool { return v != "" }, Load: load}
}

func TestConcurrentContract(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		life, stop := context.WithCancel(t.Context())
		defer stop()
		var calls atomic.Int32
		c := MustLocal(life, stringsConfig(func(ctx context.Context, k string) (string, error) {
			calls.Add(1)
			time.Sleep(10 * time.Millisecond)
			return k, ctx.Err()
		}))
		for _, phase := range []string{"cold", "expired", "invalidated"} {
			if phase == "expired" {
				time.Sleep(31 * time.Second)
			}
			if phase == "invalidated" {
				c.Invalidate(life, "k")
			}
			calls.Store(0)
			var wg sync.WaitGroup
			for range 100 {
				wg.Go(func() {
					if v, err := c.Get(life, "k"); err != nil || v != "k" {
						t.Errorf("%q %v", v, err)
					}
				})
			}
			wg.Wait()
			if calls.Load() != 1 {
				t.Fatal(phase, calls.Load())
			}
		}
		if s := c.Stats(); s.Loads != 3 || s.SharedLoads != 297 {
			t.Fatal(s)
		}
	})
}

func TestFlightIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		life, stop := context.WithCancel(t.Context())
		defer stop()
		release := make(chan struct{})
		var first atomic.Bool
		cfg := stringsConfig(func(ctx context.Context, k string) (string, error) {
			if k == "x" && !first.Swap(true) {
				<-release
				return "old", nil
			}
			return "new", nil
		})
		cfg.MaxLoads = 2
		c := MustLocal(life, cfg)
		for range 2 {
			ctx, cancel := context.WithCancel(life)
			go func() {
				if _, err := c.Get(ctx, "x"); !errors.Is(err, context.Canceled) {
					t.Error(err)
				}
			}()
			synctest.Wait()
			cancel()
			synctest.Wait()
		}
		if v, err := c.Get(life, "y"); err != nil || v != "new" {
			t.Fatal(v, err)
		}
		c.Invalidate(life, "x")
		if v, err := c.Get(life, "x"); err != nil || v != "new" {
			t.Fatal(v, err)
		}
		close(release)
		synctest.Wait()
		if v, err := c.Get(life, "x"); err != nil || v != "new" || c.Stats().Loads != 3 {
			t.Fatal(v, err, c.Stats())
		}
	})
}

func TestLimitsAndAbsence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		life, stop := context.WithCancel(t.Context())
		defer stop()
		missing := errors.New("missing")
		cfg := stringsConfig(func(ctx context.Context, k string) (string, error) {
			switch k {
			case "missing":
				return "", missing
			case "timeout":
				<-ctx.Done()
				return "", ctx.Err()
			default:
				return k, nil
			}
		})
		cfg.MaxEntries = 1
		cfg.MaxLoads = 1
		cfg.NotFound = missing
		cfg.NegativeTTL = time.Second
		cfg.CleanupInterval = time.Minute
		c := MustLocal(life, cfg)
		for range 2 {
			if _, err := c.Get(life, "missing"); err != missing {
				t.Fatal(err)
			}
		}
		time.Sleep(time.Second)
		c.Get(life, "missing")
		if s := c.Stats(); s.Hits != 1 || s.Loads != 2 {
			t.Fatal(s)
		}
		c.Get(life, "ok")
		if c.Stats().Evictions != 1 {
			t.Fatal(c.Stats())
		}
		go func() {
			if _, err := c.Get(life, "timeout"); err != context.DeadlineExceeded {
				t.Error(err)
			}
		}()
		synctest.Wait()
		if _, err := c.Get(life, "busy"); err != ErrBusy {
			t.Fatal(err)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if len(c.items) != 0 || len(c.flights) != 0 {
			t.Fatal("leaked keys")
		}
		for range 2 {
			if _, err := c.Get(life, ""); err != ErrInvalid {
				t.Fatal(err)
			}
		}
		if c.Stats().LoadErrors != 3 {
			t.Fatal(c.Stats())
		}
	})
}

func TestClone(t *testing.T) {
	source := []string{"original"}
	c := MustLocal(t.Context(), Config[string, []string]{Namespace: "list", Key: func(k string) string { return k }, Clone: slices.Clone[[]string], Load: func(context.Context, string) ([]string, error) { return source, nil }, Validate: func(_ string, v []string) bool { return v != nil }})
	for range 3 {
		v, err := c.Get(t.Context(), "key")
		if err != nil || v[0] != "original" {
			t.Fatal(v, err)
		}
		v[0] = "changed"
	}
	if source[0] != "original" || c.Stats().Loads != 1 {
		t.Fatal(source, c.Stats())
	}
}

func TestLoadPanicReleasesWaiters(t *testing.T) {
	cfg := stringsConfig(func(_ context.Context, k string) (string, error) {
		if k == "bad" {
			panic("loader failed")
		}
		return k, nil
	})
	cfg.MaxLoads = 1
	c := MustLocal(t.Context(), cfg)
	if _, err := c.Get(t.Context(), "bad"); err != ErrLoaderPanic {
		t.Fatal(err)
	}
	if v, err := c.Get(t.Context(), "ok"); err != nil || v != "ok" {
		t.Fatal(v, err)
	}
}

func TestTTLAndWarmupTradeoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		for _, tc := range []struct {
			ttl  time.Duration
			warm bool
			want uint64
		}{
			{30 * time.Second, false, 20}, {30 * time.Second, true, 21}, {5 * time.Minute, false, 2}, {5 * time.Minute, true, 3},
		} {
			cfg := stringsConfig(func(_ context.Context, key string) (string, error) { return key, nil })
			cfg.TTL = tc.ttl
			c := MustLocal(ctx, cfg)
			if tc.warm {
				c.Get(ctx, "k")
			}
			time.Sleep(time.Minute)
			for range 600 {
				if _, err := c.Get(ctx, "k"); err != nil {
					t.Fatal(err)
				}
				time.Sleep(time.Second)
			}
			if n := c.Stats().Loads; n != tc.want {
				t.Fatal(tc, n)
			}
		}
	})
}
