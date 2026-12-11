package auth

import (
	"context"
	"net/netip"
	"time"

	"github.com/redis/go-redis/v9"

	"zelior/internal/rediskey"
)

type APILimiter struct {
	Redis          redis.Scripter
	Prefix         string
	Window         time.Duration
	IPLimit        int
	UserRouteLimit int
}

// CheckIP returns the remaining wait in seconds when the source quota is exhausted.
func (l APILimiter) CheckIP(ctx context.Context, ip string) (int, error) {
	if l.IPLimit == 0 {
		return 0, nil
	}
	return l.check(ctx, rediskey.APILimitIP(l.Prefix, canonicalIP(ip)), l.IPLimit)
}

func (l APILimiter) CheckOpenClientSource(ctx context.Context, client, route, ip string) (int, error) {
	if l.UserRouteLimit == 0 {
		return 0, nil
	}
	return l.check(ctx, rediskey.OpenClientSourceLimit(l.Prefix, client, route, canonicalIP(ip)), l.UserRouteLimit)
}

func canonicalIP(ip string) string {
	if addr, err := netip.ParseAddr(ip); err == nil {
		return addr.WithZone("").Unmap().String()
	}
	return ip
}

func (l APILimiter) CheckOpenClient(ctx context.Context, client, route string) (int, error) {
	if l.UserRouteLimit == 0 {
		return 0, nil
	}
	return l.check(ctx, rediskey.OpenClientLimit(l.Prefix, client, route), l.UserRouteLimit)
}

// CheckUserRoute uses Gin's route template so all resource IDs share one quota.
func (l APILimiter) CheckUserRoute(ctx context.Context, userID int64, method, route string) (int, error) {
	if l.UserRouteLimit == 0 {
		return 0, nil
	}
	return l.check(ctx, rediskey.APILimitUserRoute(l.Prefix, userID, method, route), l.UserRouteLimit)
}

func (l APILimiter) check(ctx context.Context, key string, limit int) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	wait, err := reserveAPI.Run(ctx, l.Redis, []string{key}, limit, l.Window.Milliseconds()).Int64()
	if err != nil {
		return 0, err
	}
	return int((wait + 999) / 1000), nil
}

// The first request starts a window using Redis expiry. Other instances reuse
// that same counter and deadline without relying on synchronized host clocks.
var reserveAPI = redis.NewScript(`
local current = redis.call('GET', KEYS[1])
if not current then
  redis.call('SET', KEYS[1], 1, 'PX', ARGV[2])
  return 0
end
local ttl = redis.call('PTTL', KEYS[1])
if ttl == -1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[2])
  ttl = tonumber(ARGV[2])
end
if tonumber(current) >= tonumber(ARGV[1]) then return math.max(ttl, 1) end
redis.call('INCR', KEYS[1])
return 0
`)
