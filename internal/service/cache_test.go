package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/ifuryst/skillhub/internal/cache"
	"github.com/ifuryst/skillhub/internal/domain"
)

type memoryCache struct {
	mu    sync.Mutex
	items map[string]string
}

func (m *memoryCache) Get(_ context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	value, ok := m.items[key]
	if !ok {
		return "", cache.ErrCacheMiss
	}
	return value, nil
}

func (m *memoryCache) Set(_ context.Context, key, value string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[key] = value
	return nil
}

func (m *memoryCache) Delete(_ context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, key := range keys {
		delete(m.items, key)
	}
	return nil
}

func (m *memoryCache) Increment(_ context.Context, key string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[key] = "1"
	return 1, nil
}

func (m *memoryCache) Health(_ context.Context) error { return nil }

func (m *memoryCache) Close() error { return nil }

func TestGetUsesCacheAfterFirstLoad(t *testing.T) {
	mem := &memoryStore{items: map[string]domain.Skill{
		"prompt-wizard": {
			Name:              "Prompt Wizard",
			Slug:              "prompt-wizard",
			Description:       "Generate prompts",
			Version:           "1.0.0",
			PackageURL:        "https://example.com/prompt.zip",
			UpdateManifestURL: "https://example.com/manifest.json",
			Mode:              "generic",
		},
	}}
	cacheStore := &memoryCache{items: map[string]string{}}
	svc := NewSkillService(mem, cacheStore, nil, nil, "http://127.0.0.1:8080", time.Minute)

	item, err := svc.Get(context.Background(), "prompt-wizard")
	if err != nil {
		t.Fatal(err)
	}
	if item.Slug != "prompt-wizard" {
		t.Fatalf("unexpected slug: %s", item.Slug)
	}

	delete(mem.items, "prompt-wizard")

	item, err = svc.Get(context.Background(), "prompt-wizard")
	if err != nil {
		t.Fatal(err)
	}
	if item.Slug != "prompt-wizard" {
		t.Fatalf("unexpected cached slug: %s", item.Slug)
	}
}
