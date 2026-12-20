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

// Compare before repairing a malformed entry. A concurrent fill or invalidation
// always wins. Every reader of the same empty generation gets the same marker.
var reserve = redis.NewScript(`
local current = redis.call('GET',KEYS[1])
if not current or current==ARGV[1] then
 redis.call('PSETEX',KEYS[1],ARGV[2],ARGV[3])
 return ARGV[3]
end
return current
`)

const absent = "-"

type shared[K comparable, V any] struct {
	client *redis.Client
	prefix string
	log    *slog.Logger
	cfg    Config[K, V]
	stats  *counters
}

// MustNew binds one namespace to one loader and data format at startup.
func MustNew[K comparable, V any](ctx context.Context, b Backend, cfg Config[K, V]) *Cache[K, V] {
	if b.Redis == nil {
		return MustLocal(ctx, cfg)
	}
	c := newCache(ctx, cfg)
	if b.Log == nil {
		b.Log = slog.Default()
	}
	c.remote = &shared[K, V]{client: b.Redis, prefix: b.Prefix + ":cache:" + cfg.Namespace + ":", log: b.Log, cfg: c.cfg, stats: &c.stats}
	return c
}

func (s *shared[K, V]) decode(k K, raw string) (result[V], bool) {
	var v V
	if raw == absent && s.cfg.NegativeTTL > 0 {
		return result[V]{err: s.cfg.NotFound}, true
	}
	if json.Unmarshal([]byte(raw), &v) == nil && s.cfg.Validate(k, v) {
		return result[V]{value: v}, true
	}
	return result[V]{}, false
}

func (s *shared[K, V]) lookup(ctx context.Context, k K, key string) (result[V], string, bool) {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	keys := []string{s.prefix + key}
	ttl := s.cfg.TTL.Milliseconds()
	raw, err := readExpiring.Run(ctx, s.client, keys, ttl, markerPrefix+rand.Text()).Text()
	for attempt := 0; err == nil && attempt < 2; attempt++ {
		if strings.HasPrefix(raw, markerPrefix) {
			return result[V]{}, raw, false
		}
		if r, ok := s.decode(k, raw); ok {
			return r, "", true
		}
		if attempt == 0 {
			raw, err = reserve.Run(ctx, s.client, keys, raw, ttl, markerPrefix+rand.Text()).Text()
		}
	}
	// No trustworthy generation. Do not join or publish a pre-invalidation read.
	s.stats.backend.Add(1)
	return result[V]{}, rand.Text(), false
}

// A delayed lookup can observe a marker before a previous flight completes
// and reach the local coordinator afterwards. Recheck only on the miss path.
func (s *shared[K, V]) recheck(ctx context.Context, k K, key, marker string) (result[V], bool) {
	if !strings.HasPrefix(marker, markerPrefix) {
		return result[V]{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	raw, err := readExpiring.Run(ctx, s.client, []string{s.prefix + key}).Text()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			s.stats.backend.Add(1)
		}
		return result[V]{}, false
	}
	if strings.HasPrefix(raw, markerPrefix) {
		return result[V]{}, false
	}
	return s.decode(k, raw)
}

func (s *shared[K, V]) fill(ctx context.Context, key, marker string, r result[V], expires time.Time) {
	if !strings.HasPrefix(marker, markerPrefix) {
		return
	}
	var data []byte
	if r.err == nil {
		var err error
		data, err = json.Marshal(r.value)
		if err != nil {
			s.stats.backend.Add(1)
			return
		}
	} else if s.cfg.NegativeTTL > 0 && errors.Is(r.err, s.cfg.NotFound) {
		data = []byte(absent)
	}
	ttl := time.Until(expires).Milliseconds()
	if ttl < 1 || data == nil {
		ttl = 0
	}
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	err := publish.Run(ctx, s.client, []string{s.prefix + key}, marker, ttl, data).Err()
	if err != nil && !errors.Is(err, redis.Nil) {
		s.stats.backend.Add(1)
	}
}

func (s *shared[K, V]) invalidate(ctx context.Context, keys []string) error {
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	for i, key := range keys {
		keys[i] = s.prefix + key
	}
	marker := markerPrefix + rand.Text()
	var err error
	if len(keys) == 1 {
		err = s.client.Set(ctx, keys[0], marker, s.cfg.TTL).Err()
	} else {
		err = invalidateBatch.Run(ctx, s.client, keys, s.cfg.TTL.Milliseconds(), marker).Err()
	}
	if err != nil {
		s.stats.invalidations.Add(1)
		s.log.Warn("business cache invalidation failed", "backend", "redis", "namespace", s.cfg.Namespace)
	}
	return err
}
