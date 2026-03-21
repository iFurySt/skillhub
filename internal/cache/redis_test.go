package cache

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/ifuryst/skillhub/internal/config"
)

func TestRedisCacheSingleMode(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer mr.Close()

	cacheStore, err := NewRedisCache(config.Config{
		RedisAddrs:     []string{mr.Addr()},
		RedisKeyPrefix: "skillhub:test:",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cacheStore.Close()

	ctx := context.Background()
	if err := cacheStore.Set(ctx, "foo", "bar", time.Minute); err != nil {
		t.Fatal(err)
	}
	value, err := cacheStore.Get(ctx, "foo")
	if err != nil {
		t.Fatal(err)
	}
	if value != "bar" {
		t.Fatalf("unexpected value: %s", value)
	}
}
