package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ifuryst/skillhub/internal/cache"
	"github.com/ifuryst/skillhub/internal/domain"
	"github.com/ifuryst/skillhub/internal/service"
	"gorm.io/gorm"
)

type routerStore struct {
	items map[string]domain.Skill
}

func (m *routerStore) List(_ context.Context, query string, tags []string, _, _ int) ([]domain.Skill, int64, error) {
	out := make([]domain.Skill, 0, len(m.items))
	for _, item := range m.items {
		if query != "" && !strings.Contains(item.Slug, query) && !strings.Contains(item.Name, query) && !strings.Contains(item.Description, query) {
			continue
		}
		if len(tags) > 0 && !slices.Equal(tagIntersect(item.Tags, tags), tags) {
			continue
		}
		out = append(out, item)
	}
	return out, int64(len(out)), nil
}

func (m *routerStore) Create(_ context.Context, skill *domain.Skill) error {
	m.items[skill.Slug] = *skill
	return nil
}

func (m *routerStore) GetBySlug(_ context.Context, slug string) (domain.Skill, error) {
	item, ok := m.items[slug]
	if !ok {
		return domain.Skill{}, gorm.ErrRecordNotFound
	}
	return item, nil
}

func (m *routerStore) UpdateBySlug(_ context.Context, slug string, skill *domain.Skill) (domain.Skill, error) {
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

func (m *routerStore) DeleteBySlug(_ context.Context, slug string) error {
	delete(m.items, slug)
	return nil
}

func TestRouterSkillCRUD(t *testing.T) {
	router, err := NewRouter(service.NewSkillService(&routerStore{items: map[string]domain.Skill{}}, cache.NewNopCache(), nil, nil, "http://127.0.0.1:8080", time.Minute), AuthConfig{})
	if err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(domain.SkillInput{
		Name:              "Prompt Wizard",
		Slug:              "prompt-wizard",
		Description:       "Generate prompts",
		Version:           "1.0.0",
		PackageURL:        "https://example.com/prompt.zip",
		UpdateManifestURL: "https://example.com/manifest.json",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/skills", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("unexpected status: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/skills/prompt-wizard/manifest", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", rec.Code)
	}
}

func TestRouterListSkillByTag(t *testing.T) {
	router, err := NewRouter(service.NewSkillService(&routerStore{items: map[string]domain.Skill{
		"prompt-wizard": {Slug: "prompt-wizard", Name: "prompt-wizard", Description: "Generate prompts", Version: "1.0.0", PackageURL: "x", UpdateManifestURL: "y", Mode: "generic", Tags: []string{"ai", "prompt"}},
		"db-tuner":      {Slug: "db-tuner", Name: "db-tuner", Description: "Tune db", Version: "1.0.0", PackageURL: "x", UpdateManifestURL: "y", Mode: "generic", Tags: []string{"database", "ops"}},
	}}, cache.NewNopCache(), nil, nil, "http://127.0.0.1:8080", time.Minute), AuthConfig{})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/skills?tag=prompt", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", rec.Code)
	}
	var result domain.SkillListResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 || result.Items[0].Slug != "prompt-wizard" {
		t.Fatalf("unexpected result: %+v", result.Items)
	}
}

func TestRouterAuth(t *testing.T) {
	router, err := NewRouter(service.NewSkillService(&routerStore{items: map[string]domain.Skill{
		"prompt-wizard": {Slug: "prompt-wizard", Name: "prompt-wizard", Description: "Generate prompts", Version: "1.0.0", PackageURL: "x", UpdateManifestURL: "y", Mode: "generic"},
	}}, cache.NewNopCache(), nil, nil, "http://127.0.0.1:8080", time.Minute), AuthConfig{
		Enabled:     true,
		ReadTokens:  []string{"read-token"},
		WriteTokens: []string{"write-token"},
	})
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/skills", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/skills", nil)
	req.Header.Set("Authorization", "Bearer read-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected authorized GET, got %d", rec.Code)
	}

	body, _ := json.Marshal(domain.SkillInput{
		Name:              "Prompt Wizard",
		Slug:              "prompt-wizard",
		Description:       "Generate prompts",
		Version:           "1.0.1",
		PackageURL:        "https://example.com/prompt.zip",
		UpdateManifestURL: "https://example.com/manifest.json",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/skills", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer read-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected forbidden write, got %d", rec.Code)
	}
}

func tagIntersect(left, right []string) []string {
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
