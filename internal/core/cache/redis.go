package cache

import (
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
