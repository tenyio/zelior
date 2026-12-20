// Package cache provides bounded cache-aside reads for non-authoritative data.
package cache

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"sync"
	"time"
)

var (
	ErrLoaderPanic = errors.New("cache loader panicked")
	ErrInvalid     = errors.New("invalid cache value")
	ErrBusy        = errors.New("cache load capacity exhausted")
)

// Config is bound once at startup. Key must uniquely encode every dimension of
// the result. Load runs with the service lifetime, never a caller's transaction.
type Config[K comparable, V any] struct {
	Namespace string
	Key       func(K) string
	Load      func(context.Context, K) (V, error)
	Validate  func(K, V) bool
	// Declare immutable values explicitly, or provide a deep copy.
	Immutable                    bool
	Clone                        func(V) V
	TTL, Jitter, CleanupInterval time.Duration
	MaxEntries, MaxLoads         int
	// Only this sentinel may be cached as absent. Disabled by default.
	NotFound    error
	NegativeTTL time.Duration
}

type flightKey struct{ key, marker string }
type result[V any] struct {
	value V
	err   error
}
type flight[V any] struct {
	done chan struct{}
	result[V]
}
type item[V any] struct {
	result[V]
	expires time.Time
}

type remoteStore[K comparable, V any] interface {
	recheck(context.Context, K, string, string) (result[V], bool)
	lookup(context.Context, K, string) (result[V], string, bool)
	fill(context.Context, string, string, result[V], time.Time)
	invalidate(context.Context, []string) error
}

type Cache[K comparable, V any] struct {
	cfg     Config[K, V]
	life    context.Context
	remote  remoteStore[K, V]
	mu      sync.Mutex
	items   map[string]item[V]
	flights map[flightKey]*flight[V]
	slots   chan struct{}
	stats   counters
}

// MustLocal rejects inconsistent programmer-supplied contracts at construction.
func MustLocal[K comparable, V any](ctx context.Context, cfg Config[K, V]) *Cache[K, V] {
	c := newCache(ctx, cfg)
	c.items = make(map[string]item[V])
	go c.cleanup()
	return c
}

func newCache[K comparable, V any](ctx context.Context, cfg Config[K, V]) *Cache[K, V] {
	if cfg.TTL == 0 {
		cfg.TTL = defaultTTL
	}
	if cfg.CleanupInterval == 0 {
		cfg.CleanupInterval = defaultCleanupInterval
	}
	if cfg.MaxEntries == 0 {
		cfg.MaxEntries = 1024
	}
	if cfg.MaxLoads == 0 {
		cfg.MaxLoads = 32
	}
	switch {
	case ctx == nil || strings.TrimSpace(cfg.Namespace) == "" || strings.Contains(cfg.Namespace, ":"):
		panic("cache: service context and namespace without colon required")
	case cfg.Key == nil || cfg.Load == nil || cfg.Validate == nil:
		panic("cache: key, loader and validator required")
	case cfg.Immutable == (cfg.Clone != nil):
		panic("cache: specify exactly one of Immutable or Clone")
	case cfg.TTL < time.Millisecond || cfg.Jitter < 0 || cfg.Jitter > cfg.TTL-time.Millisecond:
		panic("cache: TTL after jitter must be at least one millisecond")
	case cfg.CleanupInterval < 0 || cfg.MaxEntries < 1 || cfg.MaxLoads < 1:
		panic("cache: invalid cleanup or capacity limits")
	case cfg.NegativeTTL != 0 && (cfg.NotFound == nil || cfg.NegativeTTL < time.Millisecond || cfg.NegativeTTL > cfg.TTL):
		panic("cache: negative TTL requires a not-found error and must be within TTL")
	}
	return &Cache[K, V]{life: ctx, cfg: cfg, flights: make(map[flightKey]*flight[V]), slots: make(chan struct{}, cfg.MaxLoads)}
}

func (c *Cache[K, V]) unpack(r result[V]) (V, error) {
	if r.err != nil {
		var zero V
		return zero, r.err
	}
	if c.cfg.Clone != nil {
		return c.cfg.Clone(r.value), nil
	}
	return r.value, nil
}

func (c *Cache[K, V]) Get(ctx context.Context, k K) (V, error) {
	var zero V
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if err := c.life.Err(); err != nil {
		return zero, err
	}
	id := flightKey{key: c.cfg.Key(k)}
	start := time.Now()
	if c.remote != nil {
		r, marker, hit := c.remote.lookup(ctx, k, id.key)
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if hit {
			c.stats.hits.Add(1)
			// Redis decoded a private value for this caller.
			return r.value, r.err
		}
		id.marker = marker
	}
	c.mu.Lock()
	if c.remote == nil {
		if v, ok := c.items[id.key]; ok {
			if time.Now().Before(v.expires) {
				c.mu.Unlock()
				c.stats.hits.Add(1)
				return c.unpack(v.result)
			}
			delete(c.items, id.key)
		}
	}
	c.stats.misses.Add(1)
	f := c.flights[id]
	if f == nil {
		select {
		case c.slots <- struct{}{}:
		default:
			c.mu.Unlock()
			c.stats.rejected.Add(1)
			return zero, ErrBusy
		}
		f = &flight[V]{done: make(chan struct{})}
		c.flights[id] = f
		go c.load(k, id, f, start)
	} else {
		c.stats.shared.Add(1)
	}
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case <-c.life.Done():
		return zero, c.life.Err()
	case <-f.done:
		return c.unpack(f.result)
	}
}

func (c *Cache[K, V]) load(k K, id flightKey, f *flight[V], start time.Time) {
	// The goroutine is outside HTTP recovery. A faulty loader must not
	// terminate the process or strand every waiter and capacity slot.
	defer func() {
		if recover() != nil {
			c.stats.errors.Add(1)
			c.complete(id, f, result[V]{err: ErrLoaderPanic}, time.Time{})
		}
	}()
	ctx, cancel := context.WithTimeout(c.life, loadTimeout)
	defer cancel()
	if c.remote != nil {
		if r, ok := c.remote.recheck(ctx, k, id.key, id.marker); ok {
			c.complete(id, f, r, time.Time{})
			return
		}
	}
	began := time.Now()
	c.stats.loads.Add(1)
	value, err := c.cfg.Load(ctx, k)
	c.stats.duration.Add(uint64(time.Since(began)))
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	ttl := c.cfg.TTL
	if c.cfg.Jitter > 0 {
		ttl -= rand.N(c.cfg.Jitter)
	}
	if err == nil && !c.cfg.Validate(k, value) {
		err = ErrInvalid
	}
	if err != nil {
		var zero V
		value = zero
		ttl = 0
		if c.cfg.NotFound != nil && errors.Is(err, c.cfg.NotFound) {
			err = c.cfg.NotFound
			ttl = c.cfg.NegativeTTL
		} else {
			c.stats.errors.Add(1)
		}
	} else if c.cfg.Clone != nil {
		value = c.cfg.Clone(value)
	}
	r := result[V]{value, err}
	expires := start.Add(ttl)
	if c.remote != nil {
		c.remote.fill(ctx, id.key, id.marker, r, expires)
	}
	c.complete(id, f, r, expires)
}

func (c *Cache[K, V]) complete(id flightKey, f *flight[V], r result[V], expires time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// Invalidation detaches the old flight. It can finish for existing
	// waiters but cannot publish or remove a newer flight.
	if c.flights[id] == f {
		delete(c.flights, id)
		if c.remote == nil && time.Now().Before(expires) {
			if len(c.items) >= c.cfg.MaxEntries {
				for key := range c.items {
					delete(c.items, key)
					break
				}
				c.stats.evictions.Add(1)
			}
			c.items[id.key] = item[V]{r, expires}
		}
	}
	f.result = r
	<-c.slots
	close(f.done)
}

// Invalidate runs after commit even if the request was canceled.
func (c *Cache[K, V]) Invalidate(ctx context.Context, k K) error {
	return c.InvalidateMany(ctx, []K{k})
}

// InvalidateMany detaches every affected key after one committed transaction.
func (c *Cache[K, V]) InvalidateMany(ctx context.Context, changed []K) error {
	if len(changed) == 0 {
		return nil
	}
	keys := make([]string, len(changed))
	for i, k := range changed {
		keys[i] = c.cfg.Key(k)
	}
	if c.remote != nil {
		return c.remote.invalidate(context.WithoutCancel(ctx), keys)
	}
	c.mu.Lock()
	for _, key := range keys {
		delete(c.items, key)
		delete(c.flights, flightKey{key: key})
	}
	c.mu.Unlock()
	return nil
}

func (c *Cache[K, V]) cleanup() {
	ticker := time.NewTicker(c.cfg.CleanupInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.life.Done():
			return
		case now := <-ticker.C:
			c.mu.Lock()
			for key, v := range c.items {
				if !now.Before(v.expires) {
					delete(c.items, key)
				}
			}
			c.mu.Unlock()
		}
	}
}
