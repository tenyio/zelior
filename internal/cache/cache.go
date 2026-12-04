// Package cache implements optional Redis-backed caching for PostgreSQL reads.
package cache

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	DefaultTTL    = 5 * time.Minute
	PersistentTTL = -1
	redisTimeout  = 200 * time.Millisecond
	loadTimeout   = 3 * time.Second
	generationTTL = time.Minute
	maxValueBytes = 256 * 1024
)

type Cache struct {
	redis       redis.Scripter
	log         *slog.Logger
	ttl         time.Duration
	prefix      string
	lastWarning atomic.Int64
}

func New(client redis.Scripter, log *slog.Logger, prefix string, ttl time.Duration) *Cache {
	if ttl <= 0 && ttl != PersistentTTL {
		ttl = DefaultTTL
	}
	return &Cache{redis: client, log: log, ttl: ttl, prefix: prefix + ":cache:"}
}

// Read returns the underlying store result when Redis is unavailable.
// A fill can only publish against the generation observed before loading.
func Read[T any](ctx context.Context, cache *Cache, key string, valid func(T) bool, load func(context.Context) (T, error)) (T, error) {
	return read(ctx, cache, key, valid, load, false)
}

// WarmRead uses the same cache fill as Read and reports Redis failures to the
// warmup job. Values outside the cache limits still remain in the source store.
func WarmRead[T any](ctx context.Context, cache *Cache, key string, valid func(T) bool, load func(context.Context) (T, error)) error {
	_, err := read(ctx, cache, key, valid, load, true)
	return err
}

func read[T any](ctx context.Context, cache *Cache, key string, valid func(T) bool, load func(context.Context) (T, error), warming bool) (T, error) {
	var zero T
	if cache == nil || !cache.validKey(key) {
		if warming {
			return zero, errors.New("invalid business cache configuration")
		}
		return load(ctx)
	}
	loadCtx, cancelLoad := context.WithTimeout(ctx, loadTimeout)
	defer cancelLoad()
	keys := cache.redisKeys(key)
	probeCtx, cancel := context.WithTimeout(loadCtx, redisTimeout)
	probe, err := readScript.Run(probeCtx, cache.redis, keys,
		maxValueBytes, rand.Text(), generationTTL.Milliseconds()).StringSlice()
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			cache.warn("read")
		}
		if warming {
			return zero, err
		}
		return load(loadCtx)
	}
	if len(probe) != 2 {
		cache.warn("read")
		if warming {
			return zero, errors.New("invalid business cache probe result")
		}
		return load(loadCtx)
	}
	if probe[0] != "" {
		var value T
		if err := json.Unmarshal([]byte(probe[0]), &value); err != nil {
			cache.warn("decode")
		} else if valid(value) {
			return value, nil
		} else {
			cache.warn("validate")
		}
	}

	value, err := load(loadCtx)
	if err != nil {
		return value, err
	}
	if err := loadCtx.Err(); err != nil {
		if warming {
			return value, err
		}
		return value, nil
	}
	if !valid(value) {
		return value, nil
	}
	encoded, err := json.Marshal(value)
	if err != nil || len(encoded) > maxValueBytes {
		cache.warn("encode")
		return value, nil
	}
	fillCtx, cancel := context.WithTimeout(loadCtx, redisTimeout)
	defer cancel()
	if err := fillScript.Run(fillCtx, cache.redis, keys, probe[1], encoded, cache.ttl.Milliseconds()).Err(); err != nil {
		if ctx.Err() == nil {
			cache.warn("fill")
		}
		if warming {
			return value, err
		}
	}
	return value, nil
}

// Invalidate should be called only after the source transaction commits.
func (c *Cache) Invalidate(ctx context.Context, key string) {
	if err := c.Sync(ctx, key, func() (any, error) { return nil, nil }); err != nil && c != nil {
		c.warn("invalidate")
	}
}

// Sync publishes a source snapshot, or removes the key for a nil value.
// Claim before reading so a delayed Redis command cannot overwrite a newer claim.
func (c *Cache) Sync(ctx context.Context, key string, load func() (any, error)) error {
	if c == nil || !c.validKey(key) {
		return errors.New("invalid business cache configuration")
	}
	keys := c.redisKeys(key)
	generation := rand.Text()
	claimCtx, cancel := context.WithTimeout(ctx, redisTimeout)
	err := claimScript.Run(claimCtx, c.redis, keys, generation, generationTTL.Milliseconds()).Err()
	cancel()
	if err != nil {
		return err
	}
	value, err := load()
	if err != nil {
		return err
	}
	var payload []byte
	if value != nil {
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if len(encoded) <= maxValueBytes {
			payload = encoded
		}
	}
	publishCtx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	replaced, err := replaceScript.Run(publishCtx, c.redis, keys, generation, rand.Text(),
		generationTTL.Milliseconds(), payload, c.ttl.Milliseconds()).Int()
	if err == nil && replaced == 0 {
		return errors.New("business cache generation changed")
	}
	return err
}

func (c *Cache) warn(operation string) {
	if c.log == nil {
		return
	}
	if operation != "invalidate" {
		now, previous := time.Now().Unix(), c.lastWarning.Load()
		if now-previous < 10 || !c.lastWarning.CompareAndSwap(previous, now) {
			return
		}
	}
	c.log.Warn("business cache operation failed", "operation", operation)
}

func (c *Cache) validKey(key string) bool {
	return strings.HasPrefix(key, c.prefix) && !strings.HasPrefix(key, c.prefix+"fill:")
}

func (c *Cache) redisKeys(key string) []string {
	// A bounded number of shared generations avoids growing Redis on arbitrary cache misses.
	digest := sha256.Sum256([]byte(key))
	return []string{key, fmt.Sprintf("%sfill:%02x", c.prefix, digest[0])}
}

var readScript = redis.NewScript(`
local generation = redis.call('GET', KEYS[2])
if not generation then
    generation = ARGV[2]
    redis.call('SET', KEYS[2], generation, 'PX', ARGV[3])
end
local length = redis.pcall('STRLEN', KEYS[1])
if type(length) ~= 'number' or length == 0 or length > tonumber(ARGV[1]) then return {'', generation} end
return {redis.call('GET', KEYS[1]), generation}
`)

var fillScript = redis.NewScript(`
if redis.call('GET', KEYS[2]) ~= ARGV[1] then return 0 end
if tonumber(ARGV[3]) > 0 then
    redis.call('SET', KEYS[1], ARGV[2], 'PX', ARGV[3])
else
    redis.call('SET', KEYS[1], ARGV[2])
end
return 1
`)

var claimScript = redis.NewScript(`
redis.call('SET', KEYS[2], ARGV[1], 'PX', ARGV[2])
return 1
`)

var replaceScript = redis.NewScript(`
if redis.call('GET', KEYS[2]) ~= ARGV[1] then return 0 end
redis.call('SET', KEYS[2], ARGV[2], 'PX', ARGV[3])
if ARGV[4] == '' then
    redis.call('DEL', KEYS[1])
elseif tonumber(ARGV[5]) > 0 then
    redis.call('SET', KEYS[1], ARGV[4], 'PX', ARGV[5])
else
    redis.call('SET', KEYS[1], ARGV[4])
end
return 1
`)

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
