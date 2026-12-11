// Package cache provides caching for PostgreSQL reads.
package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultTTL             = 30 * time.Second
	defaultCleanupInterval = time.Minute
	loadTimeout            = 3 * time.Second
)

type entry[T any] struct {
	value     T
	expiresAt time.Time
}

type Memory[T any] struct {
	items      sync.Map // string to *entry[T]
	clone      func(T) T
	ttl        time.Duration
	mu         sync.Mutex
	generation atomic.Uint64
}

func (cfg CacheConfig[T]) setupMemory(ctx context.Context) *Memory[T] {
	if cfg.CleanupInterval <= 0 {
		cfg.CleanupInterval = defaultCleanupInterval
	}
	cache := &Memory[T]{ttl: cfg.TTL, clone: cfg.Clone}
	go cache.runCleanup(ctx, cfg.CleanupInterval)
	return cache
}

func (c *Memory[T]) runCleanup(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := time.Now()
			c.items.Range(func(key, value any) bool {
				if !now.Before(value.(*entry[T]).expiresAt) {
					c.items.CompareAndDelete(key, value)
				}
				return ctx.Err() == nil
			})
		}
	}
}

// Invalidate must be called only after the source transaction commits.
func (c *Memory[T]) Invalidate(key string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation.Add(1)
	c.items.Delete(key)
}

func (c *Memory[T]) Read(ctx context.Context, key string, valid func(T) bool, load func(context.Context) (T, error)) (T, error) {
	if c == nil {
		return load(ctx)
	}
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	generation := c.generation.Load()
	start := time.Now()
	if raw, ok := c.items.Load(key); ok {
		item := raw.(*entry[T])
		if time.Now().Before(item.expiresAt) {
			return c.copy(item.value), nil
		}
		c.items.CompareAndDelete(key, item)
	}

	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	value, err := load(ctx)
	if err != nil || !valid(value) {
		return value, err
	}
	if err := ctx.Err(); err != nil {
		return value, err
	}
	snapshot := &entry[T]{value: c.copy(value), expiresAt: start.Add(c.ttl)}
	c.mu.Lock()
	defer c.mu.Unlock()
	// An invalidation during the load prevents stale data from repopulating the cache.
	if c.generation.Load() == generation && time.Now().Before(snapshot.expiresAt) {
		c.items.Store(key, snapshot)
	}
	return value, nil
}

func (c *Memory[T]) copy(value T) T {
	if c.clone != nil {
		return c.clone(value)
	}
	return value
}

// Warm loads source keys in bounded batches through the normal cache read path.
func Warm(ctx context.Context, next func(context.Context, int64) ([]WarmKey, error), read func(context.Context, string) error) error {
	var cursor int64
	var failures error
	for ctx.Err() == nil {
		keys, err := next(ctx, cursor)
		if err != nil || len(keys) == 0 {
			return errors.Join(failures, err)
		}
		for _, key := range keys {
			if err := ctx.Err(); err != nil {
				return errors.Join(failures, err)
			}
			if key.ID <= cursor {
				return errors.New("cache warmup keys are not ordered by ID")
			}
			cursor = key.ID
			if err := read(ctx, key.Key); err != nil && failures == nil {
				failures = err
			}
		}
	}
	return errors.Join(failures, ctx.Err())
}

type WarmKey struct {
	ID  int64
	Key string
}
