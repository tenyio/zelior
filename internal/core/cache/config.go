package cache

import (
	"context"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

type Store[T any] interface {
	Read(ctx context.Context, key string, valid func(T) bool, load func(context.Context) (T, error)) (T, error)
	Invalidate(key string)
}

// Backend is selected once at startup and shared by the business caches.
// The zero value selects process-local memory.
type Backend struct {
	Redis  *redis.Client
	Prefix string
	Log    *slog.Logger
}

type CacheConfig[T any] struct {
	Backend         Backend
	Namespace       string
	TTL             time.Duration
	CleanupInterval time.Duration
	// Clone isolates mutable values returned by the memory backend.
	Clone func(T) T
}

func (cfg CacheConfig[T]) Setup(ctx context.Context) Store[T] {
	if cfg.TTL <= 0 {
		cfg.TTL = defaultTTL
	}
	if cfg.Backend.Redis == nil {
		return cfg.setupMemory(ctx)
	}
	log := cfg.Backend.Log
	if log == nil {
		log = slog.Default()
	}
	return &redisStore[T]{
		client: cfg.Backend.Redis,
		prefix: cfg.Backend.Prefix + ":cache:" + cfg.Namespace + ":",
		ttl:    cfg.TTL,
		log:    log,
	}
}
