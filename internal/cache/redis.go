package cache

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ifuryst/skillhub/internal/config"
	"github.com/redis/go-redis/v9"
)

type RedisCache struct {
	client redis.UniversalClient
	prefix string
}

func NewRedisCache(cfg config.Config) (*RedisCache, error) {
	options := &redis.UniversalOptions{
		Addrs:      cfg.RedisAddrs,
		MasterName: cfg.RedisMaster,
		Username:   cfg.RedisUsername,
		Password:   cfg.RedisPassword,
		DB:         cfg.RedisDB,
	}

	client := redis.NewUniversalClient(options)
	var lastErr error
	for range 30 {
		if err := client.Ping(context.Background()).Err(); err == nil {
			lastErr = nil
			break
		} else {
			lastErr = err
			time.Sleep(2 * time.Second)
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}

	return &RedisCache{
		client: client,
		prefix: cfg.RedisKeyPrefix,
	}, nil
}

func (r *RedisCache) Get(ctx context.Context, key string) (string, error) {
	value, err := r.client.Get(ctx, r.withPrefix(key)).Result()
	if errors.Is(err, redis.Nil) {
		return "", ErrCacheMiss
	}
	return value, err
}

func (r *RedisCache) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return r.client.Set(ctx, r.withPrefix(key), value, ttl).Err()
}

func (r *RedisCache) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	for _, key := range keys {
		if err := r.client.Del(ctx, r.withPrefix(key)).Err(); err != nil {
			return err
		}
	}
	return nil
}

func (r *RedisCache) Increment(ctx context.Context, key string) (int64, error) {
	return r.client.Incr(ctx, r.withPrefix(key)).Result()
}

func (r *RedisCache) Health(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

func (r *RedisCache) Close() error {
	return r.client.Close()
}

func (r *RedisCache) withPrefix(key string) string {
	key = strings.TrimSpace(key)
	if r.prefix == "" {
		return key
	}
	return r.prefix + key
}
