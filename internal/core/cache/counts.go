package cache

import (
	"context"
	"crypto/rand"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Counts reserves missing generations before the caller opens its read
// transaction. Unlike Cache.Get, the loader must share the authorization snapshot.
type Counts struct {
	backend Backend
	prefix  string
	values  map[string]int64
	markers map[string]string
}

const countTTL = 30 * time.Second

func (b Backend) ReadCounts(ctx context.Context, namespace string, names []string) Counts {
	c := Counts{backend: b, prefix: b.Prefix + ":cache:" + namespace + ":", values: make(map[string]int64), markers: make(map[string]string)}
	if b.Redis == nil {
		return c
	}
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	pipe := b.Redis.Pipeline()
	reads := make(map[string]*redis.Cmd, len(names))
	for _, name := range names {
		reads[name] = readExpiring.Eval(ctx, pipe, []string{c.prefix + name}, countTTL.Milliseconds(), markerPrefix+rand.Text())
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return c
	}
	for name, cmd := range reads {
		raw, err := cmd.Text()
		if err != nil {
			continue
		}
		if strings.HasPrefix(raw, markerPrefix) {
			c.markers[name] = raw
		} else if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n >= 0 {
			c.values[name] = n
		}
	}
	return c
}

func (c Counts) Get(name string) (int64, bool) { n, ok := c.values[name]; return n, ok }

func (c Counts) Publish(ctx context.Context, totals map[string]int64) {
	if len(c.markers) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	pipe := c.backend.Redis.Pipeline()
	for name, marker := range c.markers {
		if n, ok := totals[name]; ok {
			publish.Eval(ctx, pipe, []string{c.prefix + name}, marker, countTTL.Milliseconds(), n)
		}
	}
	if pipe.Len() > 0 {
		_, _ = pipe.Exec(ctx)
	}
}

func (b Backend) InvalidateCounts(ctx context.Context, namespace string, names ...string) {
	if b.Redis == nil || len(names) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), redisTimeout)
	defer cancel()
	keys := make([]string, 0, len(names))
	for _, name := range names {
		keys = append(keys, b.Prefix+":cache:"+namespace+":"+name)
	}
	if err := b.Redis.Del(ctx, keys...).Err(); err != nil && b.Log != nil {
		b.Log.Warn("count cache invalidation failed", "namespace", namespace, "error", err)
	}
}
