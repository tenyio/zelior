// Package verification manages short-lived codes independently of transport.
package verification

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ErrLimited = errors.New("verification rate limit")
	ErrInvalid = errors.New("invalid or expired verification code")
)

type Service struct {
	Redis  *redis.Client
	Prefix string
	Secret []byte
}

// Subject binds a challenge to an account and its current credential generation.
type Challenge struct{ Purpose, Destination, Subject string }

func (s Service) digest(parts ...string) string {
	h := hmac.New(sha256.New, s.Secret)
	for _, part := range parts {
		fmt.Fprintf(h, "%d:%s", len(part), part)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
func (s Service) key(c Challenge) string {
	return s.Prefix + ":verification:code:" + s.digest("challenge", c.Purpose, c.Destination, c.Subject)
}

// Reserve before delivery. One recipient cooldown covers every purpose.
var issue = redis.NewScript(`
if redis.call('exists',KEYS[2])==1 then return 0 end
for i=3,5 do
 if tonumber(redis.call('get',KEYS[i]) or 0)>=tonumber(ARGV[i+1]) then return 0 end
end
for i=3,5 do
 if redis.call('incr',KEYS[i])==1 then redis.call('expire',KEYS[i],3600) end
end
redis.call('set',KEYS[2],ARGV[1],'EX',ARGV[3])
redis.call('hset',KEYS[1],'digest',ARGV[1],'remaining',5)
redis.call('expire',KEYS[1],ARGV[2])
return 1`)
var cancelIssue = redis.NewScript(`
if redis.call('hget',KEYS[1],'digest')==ARGV[1] then redis.call('del',KEYS[1]) end
if redis.call('get',KEYS[2])==ARGV[1] then redis.call('del',KEYS[2]) end`)

func (s Service) Issue(ctx context.Context, c Challenge, ip string, ttl, interval int64, deliver func(string) error) error {
	return s.IssueDigits(ctx, c, ip, ttl, interval, 6, deliver)
}
func (s Service) IssueDigits(ctx context.Context, c Challenge, ip string, ttl, interval int64, digits int, deliver func(string) error) error {
	if digits < 4 || digits > 8 || s.Redis == nil || deliver == nil || len(s.Secret) < 16 || c.Destination == "" || c.Purpose == "" || ttl < 1 || interval < 1 {
		return errors.New("invalid verification configuration")
	}
	n, err := rand.Int(rand.Reader, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil))
	if err != nil {
		return err
	}
	code := fmt.Sprintf("%0*d", digits, n)
	key := s.key(c)
	digest := s.digest("code", key, code)
	base := s.Prefix + ":verification:"
	recipient := s.digest("destination", c.Destination)
	keys := []string{key, base + "wait:" + recipient, base + "recipient:" + recipient, base + "ip:" + s.digest("source", ip), base + "total"}
	ok, err := issue.Run(ctx, s.Redis, keys, digest, ttl, interval, 10, 60, 1000).Int()
	if err != nil {
		return err
	}
	if ok != 1 {
		return ErrLimited
	}
	if err = deliver(code); err != nil {
		clean, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer stop()
		_ = cancelIssue.Run(clean, s.Redis, keys[:2], digest).Err()
	}
	return err
}

var consume = redis.NewScript(`
local digest=redis.call('hget',KEYS[1],'digest')
if not digest then return 0 end
if digest==ARGV[1] then redis.call('del',KEYS[1]) return 1 end
if redis.call('hincrby',KEYS[1],'remaining',-1)<=0 then redis.call('del',KEYS[1]) end
return 0`)

func (s Service) Consume(ctx context.Context, c Challenge, code string) error {
	return s.ConsumeDigits(ctx, c, code, 6)
}
func (s Service) ConsumeDigits(ctx context.Context, c Challenge, code string, digits int) error {
	if s.Redis == nil || len(s.Secret) < 16 || c.Destination == "" || c.Purpose == "" || digits < 4 || digits > 8 || len(code) != digits {
		return ErrInvalid
	}
	key := s.key(c)
	ok, err := consume.Run(ctx, s.Redis, []string{key}, s.digest("code", key, code)).Int()
	if err != nil {
		return err
	}
	if ok != 1 {
		return ErrInvalid
	}
	return nil
}
