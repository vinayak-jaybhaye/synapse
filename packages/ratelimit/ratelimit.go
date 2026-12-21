// Package ratelimit provides a Redis-backed request allowance shared across replicas.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Policy allows an initial burst and replenishes one request each interval.
type Policy struct {
	Burst    int64
	Interval time.Duration
}

type Decision struct {
	Allowed    bool
	RetryAfter time.Duration
}

type Limiter interface {
	Allow(ctx context.Context, scope, subject string, policy Policy) (Decision, error)
}

type redisLimiter struct{ client *redis.Client }

func NewRedis(client *redis.Client) Limiter {
	return &redisLimiter{client: client}
}

// GCRA stores the next theoretical arrival time. Redis provides the time and
// atomically checks and advances the value, including across service instances.
// Idle keys expire as soon as their full allowance has been replenished.
var allowanceScript = redis.NewScript(`
local clock = redis.call('TIME')
local now = tonumber(clock[1]) * 1000 + math.floor(tonumber(clock[2]) / 1000)
local interval = tonumber(ARGV[1])
local burst = tonumber(ARGV[2])
local next = tonumber(redis.call('GET', KEYS[1])) or now
local earliest = next - (burst - 1) * interval
if now < earliest then
 return {0, earliest - now}
end
next = math.max(next, now) + interval
redis.call('SET', KEYS[1], string.format('%.0f', next), 'PX', next - now)
return {1, 0}
`)

func (l *redisLimiter) Allow(ctx context.Context, scope, subject string, policy Policy) (Decision, error) {
	if scope == "" || subject == "" || policy.Burst < 1 || policy.Interval < time.Millisecond {
		return Decision{}, fmt.Errorf("invalid rate limit policy or identity")
	}
	// A rate-limit key never contains the original email address, IP or other identity.
	hash := sha256.Sum256([]byte(subject))
	key := "rate:v1:" + scope + ":" + hex.EncodeToString(hash[:])
	values, err := allowanceScript.Run(ctx, l.client, []string{key}, policy.Interval.Milliseconds(), policy.Burst).Int64Slice()
	if err != nil {
		return Decision{}, err
	}
	if len(values) != 2 {
		return Decision{}, fmt.Errorf("invalid rate limit response")
	}
	return Decision{Allowed: values[0] == 1, RetryAfter: time.Duration(values[1]) * time.Millisecond}, nil
}
