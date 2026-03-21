package domain

import "time"

type Skill struct {
	ID                uint      `gorm:"primaryKey" json:"id"`
	Name              string    `gorm:"size:200;not null" json:"name"`
	Label             string    `gorm:"size:200" json:"label"`
	Slug              string    `gorm:"size:120;uniqueIndex;not null" json:"slug"`
	Description       string    `gorm:"type:text;not null" json:"description"`
	Version           string    `gorm:"size:64;not null" json:"version"`
	PackageURL        string    `gorm:"type:text;not null" json:"package_url"`
	StorageKey        string    `gorm:"size:255" json:"storage_key"`
	ChecksumSHA256    string    `gorm:"size:128" json:"checksum_sha256"`
	UpdateManifestURL string    `gorm:"type:text;not null" json:"update_manifest_url"`
	HomepageURL       string    `gorm:"type:text" json:"homepage_url"`
	Tags              []string  `gorm:"-" json:"tags"`
	Mode              string    `gorm:"size:32;not null;default:'generic'" json:"mode"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (Skill) TableName() string {
	return "skills"
}

type SkillManifest struct {
	Slug           string `json:"slug"`
	Version        string `json:"version"`
	PackageURL     string `json:"package_url"`
	ChecksumSHA256 string `json:"checksum_sha256,omitempty"`
}

type SkillInput struct {
	Name              string   `json:"name" binding:"required"`
	Label             string   `json:"label"`
	Slug              string   `json:"slug" binding:"required"`
	Description       string   `json:"description" binding:"required"`
	Version           string   `json:"version" binding:"required"`
	PackageURL        string   `json:"package_url" binding:"required"`
	StorageKey        string   `json:"storage_key"`
	ChecksumSHA256    string   `json:"checksum_sha256"`
	UpdateManifestURL string   `json:"update_manifest_url" binding:"required"`
	HomepageURL       string   `json:"homepage_url"`
	Tags              []string `json:"tags"`
	Mode              string   `json:"mode"`
}

type SkillUploadInput struct {
	Version     string   `form:"version" binding:"required"`
	HomepageURL string   `form:"homepage_url"`
	Tags        []string `form:"tags[]"`
	Mode        string   `form:"mode"`
	Label       string   `form:"label"`
}

type SkillListResult struct {
	Items  []Skill `json:"items"`
	Total  int64   `json:"total"`
	Limit  int     `json:"limit"`
	Offset int     `json:"offset"`
}

type Tag struct {
	ID        uint   `gorm:"primaryKey"`
	Name      string `gorm:"size:120;uniqueIndex;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Tag) TableName() string {
	return "tags"
}

type SkillTag struct {
	SkillID uint `gorm:"primaryKey;index:idx_skill_tags_skill_id"`
	TagID   uint `gorm:"primaryKey;index:idx_skill_tags_tag_id"`
}

func (SkillTag) TableName() string {
	return "skill_tags"
}
