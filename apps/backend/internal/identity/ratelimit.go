package identity

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

type LoginRateLimiter interface {
	Allow(context.Context, string, int64, time.Duration) (bool, time.Duration, error)
	Reset(context.Context, string) error
}

type RedisLoginRateLimiter struct {
	client *redis.Client
}

func NewRedisLoginRateLimiter(client *redis.Client) *RedisLoginRateLimiter {
	return &RedisLoginRateLimiter{client: client}
}

var loginRateScript = redis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
local ttl = redis.call('PTTL', KEYS[1])
return {count, ttl}
`)

func (limiter *RedisLoginRateLimiter) Allow(ctx context.Context, key string, limit int64, window time.Duration) (bool, time.Duration, error) {
	result, err := loginRateScript.Run(ctx, limiter.client, []string{"auth:rate:" + key}, window.Milliseconds()).Slice()
	if err != nil {
		return false, 0, err
	}
	count, _ := result[0].(int64)
	ttlMilliseconds, _ := result[1].(int64)
	return count <= limit, time.Duration(ttlMilliseconds) * time.Millisecond, nil
}

func (limiter *RedisLoginRateLimiter) Reset(ctx context.Context, key string) error {
	return limiter.client.Del(ctx, "auth:rate:"+key).Err()
}
