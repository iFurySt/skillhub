package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ifuryst/skillhub/internal/cache"
	"github.com/ifuryst/skillhub/internal/domain"
	"github.com/ifuryst/skillhub/internal/skillmeta"
	"github.com/ifuryst/skillhub/internal/storage"
	"github.com/ifuryst/skillhub/internal/store"
	"gorm.io/gorm"
)

type SkillService struct {
	store         store.SkillStore
	cache         cache.Cache
	ttl           time.Duration
	storage       storage.Storage
	publicBaseURL string
	dbSQL         *sql.DB
}

func NewSkillService(store store.SkillStore, cacheStore cache.Cache, storageStore storage.Storage, dbSQL *sql.DB, publicBaseURL string, ttl time.Duration) *SkillService {
	if cacheStore == nil {
		cacheStore = cache.NewNopCache()
	}
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	return &SkillService{
		store:         store,
		cache:         cacheStore,
		ttl:           ttl,
		storage:       storageStore,
		dbSQL:         dbSQL,
		publicBaseURL: strings.TrimRight(publicBaseURL, "/"),
	}
}

func (s *SkillService) List(ctx context.Context, query string, tags []string, limit, offset int) (domain.SkillListResult, error) {
	normalizedTags := normalizeTags(tags)
	version, err := s.listVersion(ctx)
	if err != nil {
		return domain.SkillListResult{}, err
	}
	key := fmt.Sprintf("skills:list:%d:%s:%s:%d:%d", version, strings.TrimSpace(query), strings.Join(normalizedTags, "|"), limit, offset)
	var result domain.SkillListResult
	found, err := s.loadJSON(ctx, key, &result)
	if err != nil {
		return domain.SkillListResult{}, err
	}
	if found {
		return result, nil
	}
	items, total, err := s.store.List(ctx, query, normalizedTags, limit, offset)
	if err != nil {
		return domain.SkillListResult{}, err
	}
	result = domain.SkillListResult{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}
	_ = s.storeJSON(ctx, key, result)
	return result, nil
}

func (s *SkillService) Create(ctx context.Context, input domain.SkillInput) (domain.Skill, error) {
	skill := inputToSkill(input)
	if err := validateInput(skill); err != nil {
		return domain.Skill{}, err
	}
	if err := s.store.Create(ctx, &skill); err != nil {
		return domain.Skill{}, err
	}
	_ = s.invalidateSkillCache(ctx, skill.Slug)
	return skill, nil
}

func (s *SkillService) Get(ctx context.Context, slug string) (domain.Skill, error) {
	key := "skills:item:" + strings.TrimSpace(slug)
	var skill domain.Skill
	found, err := s.loadJSON(ctx, key, &skill)
	if err != nil {
		return domain.Skill{}, err
	}
	if found {
		return skill, nil
	}
	skill, err = s.store.GetBySlug(ctx, slug)
	if err != nil {
		return domain.Skill{}, err
	}
	_ = s.storeJSON(ctx, key, skill)
	return skill, nil
}

func (s *SkillService) Update(ctx context.Context, slug string, input domain.SkillInput) (domain.Skill, error) {
	skill := inputToSkill(input)
	if err := validateInput(skill); err != nil {
		return domain.Skill{}, err
	}
	updated, err := s.store.UpdateBySlug(ctx, slug, &skill)
	if err != nil {
		return domain.Skill{}, err
	}
	_ = s.invalidateSkillCache(ctx, slug)
	return updated, nil
}

func (s *SkillService) Delete(ctx context.Context, slug string) error {
	_, err := s.store.GetBySlug(ctx, slug)
	if err != nil {
		return err
	}
	if err := s.store.DeleteBySlug(ctx, slug); err != nil {
		return err
	}
	_ = s.invalidateSkillCache(ctx, slug)
	return nil
}

func (s *SkillService) Manifest(ctx context.Context, slug string) (domain.SkillManifest, error) {
	key := "skills:manifest:" + strings.TrimSpace(slug)
	var manifest domain.SkillManifest
	found, err := s.loadJSON(ctx, key, &manifest)
	if err != nil {
		return domain.SkillManifest{}, err
	}
	if found {
		return manifest, nil
	}
	skill, err := s.store.GetBySlug(ctx, slug)
	if err != nil {
		return domain.SkillManifest{}, err
	}
	manifest = domain.SkillManifest{
		Slug:           skill.Slug,
		Version:        skill.Version,
		PackageURL:     skill.PackageURL,
		ChecksumSHA256: skill.ChecksumSHA256,
	}
	_ = s.storeJSON(ctx, key, manifest)
	return manifest, nil
}

func (s *SkillService) Download(ctx context.Context, slug string) (io.ReadCloser, string, error) {
	skill, err := s.Get(ctx, slug)
	if err != nil {
		return nil, "", err
	}
	if skill.StorageKey != "" && s.storage != nil {
		reader, err := s.storage.GetObject(ctx, skill.StorageKey)
		if err != nil {
			return nil, "", err
		}
		return reader, "application/zip", nil
	}
	return nil, "", errors.New("package is not stored in managed storage")
}

func (s *SkillService) Upload(ctx context.Context, input domain.SkillUploadInput, archive []byte) (domain.Skill, error) {
	if len(archive) == 0 {
		return domain.Skill{}, errors.New("zip archive is required")
	}
	if s.storage == nil {
		return domain.Skill{}, errors.New("storage is not configured")
	}

	metadata, err := skillmeta.ParseSkillZip(archive)
	if err != nil {
		return domain.Skill{}, err
	}

	version := strings.TrimSpace(input.Version)
	if version == "" {
		return domain.Skill{}, errors.New("version is required")
	}
	mode := strings.ToLower(strings.TrimSpace(input.Mode))
	if mode == "" {
		mode = "generic"
	}
	label := strings.TrimSpace(input.Label)
	if label == "" {
		label = strings.TrimSpace(metadata.Label)
	}

	objectKey := skillmeta.StorageObjectKey(metadata.Name, version)
	if err := s.storage.PutObject(ctx, objectKey, bytes.NewReader(archive), int64(len(archive)), "application/zip"); err != nil {
		return domain.Skill{}, err
	}

	checksum := sha256Hex(archive)
	skill := domain.Skill{
		Name:              metadata.Name,
		Label:             label,
		Slug:              metadata.Name,
		Description:       metadata.Description,
		Version:           version,
		PackageURL:        s.packageURL(metadata.Name),
		StorageKey:        objectKey,
		ChecksumSHA256:    checksum,
		UpdateManifestURL: s.manifestURL(metadata.Name),
		HomepageURL:       strings.TrimSpace(input.HomepageURL),
		Tags:              normalizeTags(input.Tags),
		Mode:              mode,
	}
	if err := validateInput(skill); err != nil {
		return domain.Skill{}, err
	}

	if _, err := s.store.GetBySlug(ctx, skill.Slug); err != nil {
		if IsNotFound(err) {
			if err := s.store.Create(ctx, &skill); err != nil {
				return domain.Skill{}, err
			}
		} else {
			return domain.Skill{}, err
		}
	} else {
		skill, err = s.store.UpdateBySlug(ctx, skill.Slug, &skill)
		if err != nil {
			return domain.Skill{}, err
		}
	}

	_ = s.invalidateSkillCache(ctx, skill.Slug)
	return skill, nil
}

func (s *SkillService) Health(ctx context.Context) map[string]any {
	result := map[string]any{
		"status": "ok",
	}

	dbStatus := map[string]any{"status": "disabled"}
	if s.dbSQL != nil {
		if err := s.dbSQL.PingContext(ctx); err != nil {
			dbStatus["status"] = "down"
			dbStatus["error"] = err.Error()
			result["status"] = "degraded"
		} else {
			dbStatus["status"] = "up"
		}
	}
	result["db"] = dbStatus

	redisStatus := map[string]any{"status": "disabled"}
	if s.cache != nil {
		if _, ok := s.cache.(*cache.NopCache); ok {
			result["redis"] = redisStatus
		} else if err := s.cache.Health(ctx); err != nil {
			redisStatus["status"] = "down"
			redisStatus["error"] = err.Error()
			result["status"] = "degraded"
			result["redis"] = redisStatus
		} else {
			redisStatus["status"] = "up"
			result["redis"] = redisStatus
		}
	} else {
		result["redis"] = redisStatus
	}

	storageStatus := map[string]any{"status": "disabled"}
	if s.storage != nil {
		if err := s.storage.Health(ctx); err != nil {
			storageStatus["status"] = "down"
			storageStatus["error"] = err.Error()
			result["status"] = "degraded"
		} else {
			storageStatus["status"] = "up"
		}
	}
	result["storage"] = storageStatus

	return result
}

func inputToSkill(input domain.SkillInput) domain.Skill {
	mode := strings.TrimSpace(input.Mode)
	if mode == "" {
		mode = "generic"
	}
	return domain.Skill{
		Name:              strings.TrimSpace(input.Name),
		Label:             strings.TrimSpace(input.Label),
		Slug:              strings.TrimSpace(input.Slug),
		Description:       strings.TrimSpace(input.Description),
		Version:           strings.TrimSpace(input.Version),
		PackageURL:        strings.TrimSpace(input.PackageURL),
		StorageKey:        strings.TrimSpace(input.StorageKey),
		ChecksumSHA256:    strings.TrimSpace(input.ChecksumSHA256),
		UpdateManifestURL: strings.TrimSpace(input.UpdateManifestURL),
		HomepageURL:       strings.TrimSpace(input.HomepageURL),
		Tags:              normalizeTags(input.Tags),
		Mode:              strings.ToLower(mode),
	}
}

func validateInput(skill domain.Skill) error {
	if skill.Name == "" || skill.Slug == "" || skill.Description == "" || skill.Version == "" || skill.PackageURL == "" || skill.UpdateManifestURL == "" {
		return errors.New("missing required skill fields")
	}
	if skill.Mode == "" {
		return errors.New("mode is required")
	}
	return nil
}

func IsNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

func (s *SkillService) loadJSON(ctx context.Context, key string, out any) (bool, error) {
	value, err := s.cache.Get(ctx, key)
	if err != nil {
		if errors.Is(err, cache.ErrCacheMiss) {
			return false, nil
		}
		return false, nil
	}
	if err := json.Unmarshal([]byte(value), out); err != nil {
		_ = s.cache.Delete(ctx, key)
		return false, nil
	}
	return true, nil
}

func (s *SkillService) storeJSON(ctx context.Context, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.cache.Set(ctx, key, string(data), s.ttl)
}

func (s *SkillService) invalidateSkillCache(ctx context.Context, slug string) error {
	if err := s.cache.Delete(ctx, "skills:item:"+slug, "skills:manifest:"+slug); err != nil {
		return err
	}
	_, err := s.cache.Increment(ctx, "skills:list:version")
	return err
}

func (s *SkillService) listVersion(ctx context.Context) (int64, error) {
	value, err := s.cache.Get(ctx, "skills:list:version")
	if err != nil {
		if errors.Is(err, cache.ErrCacheMiss) {
			return 0, nil
		}
		return 0, nil
	}
	parsed, parseErr := strconv.ParseInt(value, 10, 64)
	if parseErr != nil {
		return 0, nil
	}
	return parsed, nil
}

func (s *SkillService) manifestURL(slug string) string {
	return s.publicBaseURL + "/api/v1/skills/" + slug + "/manifest"
}

func (s *SkillService) packageURL(slug string) string {
	return s.publicBaseURL + "/api/v1/skills/" + slug + "/archive"
}

func normalizeTags(tags []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	sort.Strings(out)
	return out
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
