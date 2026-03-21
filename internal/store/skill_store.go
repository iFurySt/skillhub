package store

import (
	"context"
	"strings"

	"github.com/ifuryst/skillhub/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SkillStore interface {
	List(ctx context.Context, query string, tags []string, limit, offset int) ([]domain.Skill, int64, error)
	Create(ctx context.Context, skill *domain.Skill) error
	GetBySlug(ctx context.Context, slug string) (domain.Skill, error)
	UpdateBySlug(ctx context.Context, slug string, skill *domain.Skill) (domain.Skill, error)
	DeleteBySlug(ctx context.Context, slug string) error
}

type GormSkillStore struct {
	db *gorm.DB
}

func NewSkillStore(db *gorm.DB) *GormSkillStore {
	return &GormSkillStore{db: db}
}

func (s *GormSkillStore) List(ctx context.Context, query string, tags []string, limit, offset int) ([]domain.Skill, int64, error) {
	var (
		skills []domain.Skill
		total  int64
	)

	tx := s.baseListQuery(ctx, query, tags)
	countTx := s.baseListQuery(ctx, query, tags).Select("skills.id")
	if err := s.db.WithContext(ctx).Table("(?) AS filtered_skills", countTx).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	if err := tx.Order("skills.updated_at DESC").Limit(limit).Offset(offset).Find(&skills).Error; err != nil {
		return nil, 0, err
	}
	if err := s.attachTags(ctx, skills); err != nil {
		return nil, 0, err
	}
	return skills, total, nil
}

func (s *GormSkillStore) Create(ctx context.Context, skill *domain.Skill) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		record := cloneSkill(skill)
		record.Tags = nil
		if err := tx.Create(&record).Error; err != nil {
			return err
		}
		if err := upsertSkillTags(ctx, tx, record.ID, skill.Tags); err != nil {
			return err
		}
		skill.ID = record.ID
		skill.CreatedAt = record.CreatedAt
		skill.UpdatedAt = record.UpdatedAt
		skill.Tags = normalizeTags(skill.Tags)
		return nil
	})
}

func (s *GormSkillStore) GetBySlug(ctx context.Context, slug string) (domain.Skill, error) {
	var skill domain.Skill
	if err := s.db.WithContext(ctx).Where("slug = ?", slug).First(&skill).Error; err != nil {
		return domain.Skill{}, err
	}
	tags, err := s.loadSkillTags(ctx, []uint{skill.ID})
	if err != nil {
		return domain.Skill{}, err
	}
	skill.Tags = tags[skill.ID]
	return skill, nil
}

func (s *GormSkillStore) UpdateBySlug(ctx context.Context, slug string, skill *domain.Skill) (domain.Skill, error) {
	var updated domain.Skill
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing domain.Skill
		if err := tx.Where("slug = ?", slug).First(&existing).Error; err != nil {
			return err
		}
		updates := map[string]any{
			"name":                skill.Name,
			"label":               skill.Label,
			"description":         skill.Description,
			"version":             skill.Version,
			"package_url":         skill.PackageURL,
			"storage_key":         skill.StorageKey,
			"checksum_sha256":     skill.ChecksumSHA256,
			"update_manifest_url": skill.UpdateManifestURL,
			"homepage_url":        skill.HomepageURL,
			"mode":                skill.Mode,
		}
		if err := tx.Model(&domain.Skill{}).Where("slug = ?", slug).Updates(updates).Error; err != nil {
			return err
		}
		if err := upsertSkillTags(ctx, tx, existing.ID, skill.Tags); err != nil {
			return err
		}
		if err := tx.Where("slug = ?", slug).First(&updated).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return domain.Skill{}, err
	}
	tags, err := s.loadSkillTags(ctx, []uint{updated.ID})
	if err != nil {
		return domain.Skill{}, err
	}
	updated.Tags = tags[updated.ID]
	return updated, nil
}

func (s *GormSkillStore) DeleteBySlug(ctx context.Context, slug string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var skill domain.Skill
		if err := tx.Where("slug = ?", slug).First(&skill).Error; err != nil {
			return err
		}
		if err := tx.Where("skill_id = ?", skill.ID).Delete(&domain.SkillTag{}).Error; err != nil {
			return err
		}
		return tx.Delete(&skill).Error
	})
}

func (s *GormSkillStore) baseListQuery(ctx context.Context, query string, tags []string) *gorm.DB {
	tx := s.db.WithContext(ctx).Model(&domain.Skill{}).Distinct("skills.*")
	if query = strings.TrimSpace(query); query != "" {
		pattern := "%" + query + "%"
		tx = tx.Joins("LEFT JOIN skill_tags qst ON qst.skill_id = skills.id").
			Joins("LEFT JOIN tags qt ON qt.id = qst.tag_id").
			Where("skills.name LIKE ? OR skills.label LIKE ? OR skills.slug LIKE ? OR skills.description LIKE ? OR qt.name LIKE ?", pattern, pattern, pattern, pattern, pattern)
	}
	if len(tags) > 0 {
		tx = tx.Joins("JOIN skill_tags st ON st.skill_id = skills.id").
			Joins("JOIN tags t ON t.id = st.tag_id").
			Where("t.name IN ?", normalizeTags(tags)).
			Group("skills.id").
			Having("COUNT(DISTINCT t.name) = ?", len(normalizeTags(tags)))
	}
	return tx
}

func (s *GormSkillStore) attachTags(ctx context.Context, skills []domain.Skill) error {
	if len(skills) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(skills))
	for i := range skills {
		ids = append(ids, skills[i].ID)
		skills[i].Tags = nil
	}
	tagMap, err := s.loadSkillTags(ctx, ids)
	if err != nil {
		return err
	}
	for i := range skills {
		skills[i].Tags = tagMap[skills[i].ID]
	}
	return nil
}

func (s *GormSkillStore) loadSkillTags(ctx context.Context, ids []uint) (map[uint][]string, error) {
	type tagRow struct {
		SkillID uint
		Name    string
	}
	var rows []tagRow
	err := s.db.WithContext(ctx).
		Table("skill_tags").
		Select("skill_tags.skill_id, tags.name").
		Joins("JOIN tags ON tags.id = skill_tags.tag_id").
		Where("skill_tags.skill_id IN ?", ids).
		Order("tags.name ASC").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	tagMap := make(map[uint][]string, len(ids))
	for _, row := range rows {
		tagMap[row.SkillID] = append(tagMap[row.SkillID], row.Name)
	}
	return tagMap, nil
}

func upsertSkillTags(ctx context.Context, tx *gorm.DB, skillID uint, tags []string) error {
	normalized := normalizeTags(tags)
	if err := tx.WithContext(ctx).Where("skill_id = ?", skillID).Delete(&domain.SkillTag{}).Error; err != nil {
		return err
	}
	if len(normalized) == 0 {
		return nil
	}

	records := make([]domain.Tag, 0, len(normalized))
	for _, tag := range normalized {
		records = append(records, domain.Tag{Name: tag})
	}
	if err := tx.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoNothing: true,
	}).Create(&records).Error; err != nil {
		return err
	}

	var tagRows []domain.Tag
	if err := tx.WithContext(ctx).Where("name IN ?", normalized).Find(&tagRows).Error; err != nil {
		return err
	}
	joins := make([]domain.SkillTag, 0, len(tagRows))
	for _, tag := range tagRows {
		joins = append(joins, domain.SkillTag{SkillID: skillID, TagID: tag.ID})
	}
	if len(joins) == 0 {
		return nil
	}
	return tx.WithContext(ctx).Create(&joins).Error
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
	return out
}

func cloneSkill(skill *domain.Skill) domain.Skill {
	return domain.Skill{
		ID:                skill.ID,
		Name:              skill.Name,
		Label:             skill.Label,
		Slug:              skill.Slug,
		Description:       skill.Description,
		Version:           skill.Version,
		PackageURL:        skill.PackageURL,
		StorageKey:        skill.StorageKey,
		ChecksumSHA256:    skill.ChecksumSHA256,
		UpdateManifestURL: skill.UpdateManifestURL,
		HomepageURL:       skill.HomepageURL,
		Mode:              skill.Mode,
		CreatedAt:         skill.CreatedAt,
		UpdatedAt:         skill.UpdatedAt,
	}
}
