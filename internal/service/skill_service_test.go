package service

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ifuryst/skillhub/internal/cache"
	"github.com/ifuryst/skillhub/internal/domain"
	"gorm.io/gorm"
)

type memoryStore struct {
	items map[string]domain.Skill
}

func (m *memoryStore) List(_ context.Context, query string, tags []string, _, _ int) ([]domain.Skill, int64, error) {
	out := make([]domain.Skill, 0, len(m.items))
	for _, item := range m.items {
		if query != "" && !strings.Contains(item.Slug, query) && !strings.Contains(item.Name, query) && !strings.Contains(item.Description, query) {
			continue
		}
		if len(tags) > 0 && !slices.Equal(intersect(item.Tags, tags), tags) {
			continue
		}
		out = append(out, item)
	}
	return out, int64(len(out)), nil
}

func (m *memoryStore) Create(_ context.Context, skill *domain.Skill) error {
	m.items[skill.Slug] = *skill
	return nil
}

func (m *memoryStore) GetBySlug(_ context.Context, slug string) (domain.Skill, error) {
	item, ok := m.items[slug]
	if !ok {
		return domain.Skill{}, gorm.ErrRecordNotFound
	}
	return item, nil
}

func (m *memoryStore) UpdateBySlug(_ context.Context, slug string, skill *domain.Skill) (domain.Skill, error) {
	item, ok := m.items[slug]
	if !ok {
		return domain.Skill{}, gorm.ErrRecordNotFound
	}
	item.Name = skill.Name
	item.Label = skill.Label
	item.Description = skill.Description
	item.Version = skill.Version
	item.PackageURL = skill.PackageURL
	item.StorageKey = skill.StorageKey
	item.ChecksumSHA256 = skill.ChecksumSHA256
	item.UpdateManifestURL = skill.UpdateManifestURL
	item.HomepageURL = skill.HomepageURL
	item.Mode = skill.Mode
	item.Tags = append([]string(nil), skill.Tags...)
	m.items[slug] = item
	return item, nil
}

func (m *memoryStore) DeleteBySlug(_ context.Context, slug string) error {
	delete(m.items, slug)
	return nil
}

func TestCreateSkill(t *testing.T) {
	svc := NewSkillService(&memoryStore{items: map[string]domain.Skill{}}, cache.NewNopCache(), nil, nil, "http://127.0.0.1:8080", time.Minute)
	created, err := svc.Create(context.Background(), domain.SkillInput{
		Name:              "Prompt Wizard",
		Slug:              "prompt-wizard",
		Description:       "Generate prompts",
		Version:           "1.0.0",
		PackageURL:        "https://example.com/prompt.zip",
		UpdateManifestURL: "https://example.com/manifest.json",
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.Mode != "generic" {
		t.Fatalf("expected generic mode, got %s", created.Mode)
	}
}

func TestListSkillByTags(t *testing.T) {
	svc := NewSkillService(&memoryStore{items: map[string]domain.Skill{
		"prompt-wizard": {Slug: "prompt-wizard", Name: "prompt-wizard", Description: "Generate prompts", Version: "1.0.0", PackageURL: "x", UpdateManifestURL: "y", Mode: "generic", Tags: []string{"ai", "prompt"}},
		"db-tuner":      {Slug: "db-tuner", Name: "db-tuner", Description: "Tune DB", Version: "1.0.0", PackageURL: "x", UpdateManifestURL: "y", Mode: "generic", Tags: []string{"database", "ops"}},
	}}, cache.NewNopCache(), nil, nil, "http://127.0.0.1:8080", time.Minute)

	result, err := svc.List(context.Background(), "", []string{"prompt"}, 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 || result.Items[0].Slug != "prompt-wizard" {
		t.Fatalf("unexpected result: %+v", result.Items)
	}
}

func intersect(left, right []string) []string {
	set := map[string]struct{}{}
	for _, item := range left {
		set[item] = struct{}{}
	}
	out := make([]string, 0, len(right))
	for _, item := range right {
		if _, ok := set[item]; ok {
			out = append(out, item)
		}
	}
	return out
}
