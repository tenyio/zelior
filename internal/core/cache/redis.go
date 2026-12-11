package cache

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	redisTimeout = 500 * time.Millisecond
	markerPrefix = "!"
)

// Treat permanent entries left by older releases as misses.
var readExpiring = redis.NewScript(`
local value = redis.call('GET', KEYS[1])
if value and redis.call('PTTL', KEYS[1]) == -1 then
    redis.call('DEL', KEYS[1])
    return false
end
return value
`)

// Publish only while the marker seen before the database read is current.
var publish = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
    if ARGV[2] == '0' then
        return redis.call('DEL', KEYS[1])
    end
    return redis.call('PSETEX', KEYS[1], ARGV[2], ARGV[3])
end
return false
`)

type redisStore[T any] struct {
	client *redis.Client
	prefix string
	ttl    time.Duration
	log    *slog.Logger
}

func (c *redisStore[T]) Read(ctx context.Context, key string, valid func(T) bool, load func(context.Context) (T, error)) (T, error) {
	startedAt := time.Now()
	key = c.prefix + key
	lookup, cancel := context.WithTimeout(ctx, redisTimeout)
	raw, err := readExpiring.Run(lookup, c.client, []string{key}).Text()
	var marker string
	var reserved bool
	switch {
	case errors.Is(err, redis.Nil):
		candidate := markerPrefix + rand.Text()
		reserved, _ = c.client.SetNX(lookup, key, candidate, c.ttl).Result()
		if reserved {
			marker = candidate
		}
	case err == nil && strings.HasPrefix(raw, markerPrefix):
		marker = raw
	case err == nil:
		var value T
		if json.Unmarshal([]byte(raw), &value) == nil && valid(value) {
			cancel()
			return value, nil
		}
	}
	cancel()

	read, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()
	value, err := load(read)
	if marker == "" {
		return value, err
	}
	if err != nil || !valid(value) {
		if reserved && ctx.Err() == nil {
			c.store(ctx, key, marker, 0, nil)
		}
		return value, err
	}
	if read.Err() != nil {
		return value, read.Err()
	}
	data, err := json.Marshal(value)
	remaining := time.Until(startedAt.Add(c.ttl)).Milliseconds()
	if err == nil && remaining > 0 {
		c.store(read, key, marker, remaining, data)
	}
	return value, nil
}

func (c *redisStore[T]) store(ctx context.Context, key, marker string, milliseconds int64, data []byte) {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	_ = publish.Run(ctx, c.client, []string{key}, marker, milliseconds, data).Err()
}

func (c *redisStore[T]) Invalidate(key string) {
	// The source transaction has already committed, even if the request ended.
	ctx, cancel := context.WithTimeout(context.Background(), redisTimeout)
	defer cancel()
	err := c.client.Set(ctx, c.prefix+key, markerPrefix+rand.Text(), c.ttl).Err()
	if err != nil {
		c.log.Warn("business cache invalidation failed", "backend", "redis")
	}
}
