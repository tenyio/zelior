package cache

import (
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	redisTimeout = 500 * time.Millisecond
	markerPrefix = "!"
)

// Reserve a missing generation on the first read. A flight recheck passes
// no marker and must never create a new generation.
var readExpiring = redis.NewScript(`
local value = redis.call('GET', KEYS[1])
if value and redis.call('PTTL', KEYS[1]) == -1 then
    redis.call('DEL', KEYS[1])
    value = false
end
if not value and ARGV[1] then
    redis.call('PSETEX', KEYS[1], ARGV[1], ARGV[2])
    return ARGV[2]
end
return value
`)

// Replace a committed batch in one Redis operation and one timeout budget.
var invalidateBatch = redis.NewScript(`
for _, key in ipairs(KEYS) do
    redis.call('PSETEX', key, ARGV[1], ARGV[2])
end
return #KEYS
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
