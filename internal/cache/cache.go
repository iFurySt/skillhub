package cache

import (
	"context"
	"time"
)

type Cache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Delete(ctx context.Context, keys ...string) error
	Increment(ctx context.Context, key string) (int64, error)
	Health(ctx context.Context) error
	Close() error
}

type NopCache struct{}

func NewNopCache() *NopCache {
	return &NopCache{}
}

func (n *NopCache) Get(_ context.Context, _ string) (string, error) {
	return "", ErrCacheMiss
}

func (n *NopCache) Set(_ context.Context, _, _ string, _ time.Duration) error {
	return nil
}

func (n *NopCache) Delete(_ context.Context, _ ...string) error {
	return nil
}

func (n *NopCache) Increment(_ context.Context, _ string) (int64, error) {
	return 0, nil
}

func (n *NopCache) Health(_ context.Context) error {
	return nil
}

func (n *NopCache) Close() error {
	return nil
}
