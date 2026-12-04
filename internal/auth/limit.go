package auth

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"zelior/internal/rediskey"
)

type LoginLimiter struct {
	Redis        *redis.Client
	Prefix       string
	Window       time.Duration
	AccountLimit int
	IPLimit      int
}

// Reserve counts IP requests and holds an account slot while password verification runs.
func (l LoginLimiter) Reserve(ctx context.Context, ip, username string) (string, int, error) {
	now := time.Now()
	start := now.Truncate(l.Window)
	remaining := int((start.Add(l.Window).Sub(now) + time.Second - time.Nanosecond) / time.Second)
	ipKey, accountKey := rediskey.LoginLimit(l.Prefix, ip, username, start)
	allowed, err := reserveLogin.Run(ctx, l.Redis, []string{ipKey, accountKey}, l.IPLimit, l.AccountLimit, remaining).Int()
	if err != nil || allowed == 0 {
		return "", remaining, err
	}
	return accountKey, 0, nil
}

// Release returns the pending slot after success or an infrastructure error.
func (l LoginLimiter) Release(ctx context.Context, key string) error {
	return releaseLogin.Run(ctx, l.Redis, []string{key}).Err()
}

// ClearAccount clears earlier failures after ownership has been verified.
func (l LoginLimiter) ClearAccount(ctx context.Context, username string) error {
	_, accountKey := rediskey.LoginLimit(l.Prefix, "", username, time.Now().Truncate(l.Window))
	return l.Redis.Del(ctx, accountKey).Err()
}

var reserveLogin = redis.NewScript(`
local ip = tonumber(redis.call('GET', KEYS[1]) or '0')
if ip >= tonumber(ARGV[1]) then return 0 end
if redis.call('INCR', KEYS[1]) == 1 then redis.call('EXPIRE', KEYS[1], ARGV[3]) end
local account = tonumber(redis.call('GET', KEYS[2]) or '0')
if account >= tonumber(ARGV[2]) then return 0 end
if redis.call('INCR', KEYS[2]) == 1 then redis.call('EXPIRE', KEYS[2], ARGV[3]) end
return 1
`)

var releaseLogin = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then redis.call('DECR', KEYS[1]) end
return 1
`)
